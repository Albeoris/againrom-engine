package sim

import "testing"

func TestTacticalFocusDoesNotBiasGroupDamage(t *testing.T) {
	ball := areaBall()
	p := areaBattle(t, ball, []CellPoint{{8, 8}, {8, 7}}, nil)
	p.w.SeatHuman(2)
	p.w.entities[1].HP = 50
	for _, i := range p.foes {
		a, ok := p.attackChoice(ball, 0, p.enemy(i), MageTactics{}, SpellTactics{})
		if !ok || a.reason != CastCrowd || a.focus != 0 {
			t.Errorf("same blast, primary %d, reason %d, focus %d", i, a.reason, a.focus)
		}
	}
}

func TestTacticalFocusDistinguishesContactFromRangedRecovery(t *testing.T) {
	w := tacticsWorld(t, acsUnit(2, 2, 3, 100), acsUnit(3, 2, 6, 100))
	p := w.castView(0, 12)
	for _, i := range p.foes {
		e := &w.entities[i]
		e.HasAttackTarget, e.AttackTarget, e.AttackTargetKind = true, 1, AttackTargetUnit
		e.AttackPhase = AttackRelaxing
		a, ok := p.attackChoice(hlArrow(), 0, p.enemy(i), MageTactics{}, SpellTactics{})
		if !ok || (a.reason == CastThreat) != (i == 1) {
			t.Errorf("enemy %d in recovery, reason %d", i, a.reason)
		}
	}
}

func TestTacticalFocusAcrossAttackPhases(t *testing.T) {
	for _, style := range []uint8{StyleBalanced, StyleTraining, StyleEconomy} {
		for _, phase := range []AttackPhase{AttackReady, AttackCharging, AttackRelaxing, AttackBoundaryTwo} {
			wounded := acsUnit(3, 2, 2, 7)
			wounded.Y = 3
			w := tacticsWorld(t, acsUnit(2, 2, 3, 37), wounded, acsUnit(4, 2, 1, 50))
			w.entities[0].Tactics.Mage.Style = style
			for i := 1; i < len(w.entities); i++ {
				e := &w.entities[i]
				e.HasAttackTarget, e.AttackTarget, e.AttackTargetKind = true, 1, AttackTargetUnit
				e.MaxHP, e.AttackPhase = 50, AttackCharging
			}
			w.entities[2].AttackPhase = phase
			if _, got, ok := acsFirst(w); !ok || got != 3 {
				t.Errorf("style %d phase %d chose %d instead of the wounded attacker", style, phase, got)
			}
		}
	}
}

func TestTacticalFocusUsesOnlyVisibleHealth(t *testing.T) {
	for _, hp := range []int32{51, 59} {
		last := acsUnit(3, 2, 2, 55)
		last.Y = 3
		w := tacticsWorld(t, acsUnit(2, 2, 3, hp), last)
		e := &w.entities[0]
		e.CastHistory.LastSpell, e.CastHistory.LastTarget = 1, 3
		if _, target, ok := acsFirst(w); !ok || target != 3 {
			t.Errorf("HP %d within one visible band broke focus, target %d", hp, target)
		}
	}
}

func TestTacticalFocusDoesNotTreatAScratchAsAFullBand(t *testing.T) {
	w := tacticsWorld(t, acsUnit(2, 2, 5, 100), acsUnit(3, 2, 7, 99))
	e := &w.entities[0]
	e.CastHistory.LastSpell, e.CastHistory.LastTarget = 1, 3
	if _, target, ok := acsFirst(w); !ok || target != 2 {
		t.Fatal("slight damage outweighed a greater threat")
	}
}

func TestTacticalFocusWithKnownHPAndUnknownResistance(t *testing.T) {
	last := acsUnit(3, 2, 2, 1)
	last.Y = 3
	w := tacticsWorld(t, acsUnit(2, 2, 3, 15), last)
	p := w.castView(0, 12)
	var options []castChoice
	for _, i := range p.foes {
		p.cards[i] = 2
		w.entities[i].MaxHP = 50
		a, ok := p.attackChoice(hlArrow(), 0, p.enemy(i), MageTactics{}, SpellTactics{})
		if !ok || !a.blind || a.lethal {
			t.Fatal("a blind shot cannot guarantee a kill")
		}
		options = append(options, a)
	}
	if len(options) != 2 {
		t.Fatal("missing candidate")
	}
	at, _ := p.selectCast(options)
	if options[at].target != 3 {
		t.Fatal("a capped damage estimate cost the last hit")
	}
}

func TestTacticalFocusYieldsToOtherPolicies(t *testing.T) {
	for _, tc := range []struct {
		mode, style     uint8
		immune, ordered bool
	}{
		{style: StyleMaximum},
		{mode: TargetCrowd},
		{mode: TargetStrongest},
		{immune: true},
		{ordered: true},
	} {
		last := acsUnit(3, 2, 2, 1)
		last.MaxHP, last.Y = 50, 3
		if tc.immune {
			last.Protection = [5]int32{100, 0, 100}
		}
		w := tacticsWorld(t, acsUnit(2, 2, 3, 100), last)
		w.SeatHuman(2)
		c := &w.entities[0]
		c.Tactics.Mage.Target, c.Tactics.Mage.Style = tc.mode, tc.style
		c.CastHistory.LastSpell, c.CastHistory.LastTarget = 1, last.ID
		if tc.ordered {
			w.applyCommands([]Command{Attack(1, 2)}, nil)
		}
		if _, target, ok := acsFirst(w); !ok || target != 2 {
			t.Errorf("%+v ignored, target %d", tc, target)
		}
	}
}

func TestMoveBehindStrikePrecedesAutocast(t *testing.T) {
	for _, order := range []Command{MoveTo(1, CellPoint{2, 6}), GroupMoveTo(1, CellPoint{2, 6}, 1)} {
		w := tacticsWorld(t, acsUnit(2, 2, 3, 100))
		e := &w.entities[0]
		e.Reach, e.Speed = 1, 10
		e.HasAttackTarget, e.AttackTarget, e.AttackTargetKind = true, 2, AttackTargetUnit
		e.AttackPhase = AttackBoundaryOne
		Step(w, []Command{order})
		for n := 0; n < 180; n++ {
			e = &w.entities[0]
			if e.CastHistory.Serial != 0 {
				t.Fatalf("order %d overtaken at tick %d at (%d,%d), phase %d", order.Kind, n, e.X, e.Y, e.AttackPhase)
			}
			if e.X == 2 && e.Y == 6 {
				break
			}
			Step(w, nil)
		}
		if e.X != 2 || e.Y != 6 {
			t.Fatal("walk did not finish")
		}
	}
}

func TestNewMoveWhileCastingSupersedesOldArrival(t *testing.T) {
	w := tacticsWorld(t, acsUnit(2, 2, 3, 100))
	if _, _, ok := acsFirst(w); !ok {
		t.Fatal("no automatic cast")
	}
	w.setWalkClaim(1, walkClaim{Target: packedCell(6, 2), Claim: packedCell(2, 2), Arrived: true})
	w.applyCommands([]Command{GroupMoveTo(1, CellPoint{2, 6}, 1)}, nil)
	g := w.savedGroupFor(1)
	w.savedGroupMove(g.ID, 0, w.savedOrder(1))
	if e := &w.entities[0]; !e.HasTarget || e.TargetY != 6 {
		t.Fatal("previous arrival consumed the new walk during the cast")
	}
}

func TestAutocastWaitsForMoveRetry(t *testing.T) {
	w := tacticsWorld(t, acsUnit(2, 2, 3, 100))
	w.applyCommands([]Command{GroupMoveTo(1, CellPoint{2, 6}, 1)}, nil)
	w.clearOrder(0)
	w.stopWalkOrder(0, false)
	if !w.shortOfMove(0) || w.autoCastMoment(0) {
		t.Fatal("automatic cast overtook a move awaiting its group retry")
	}
	w.stopWalkOrder(0, true)
	if !w.autoCastMoment(0) {
		t.Fatal("completed move still holds the book")
	}
}
