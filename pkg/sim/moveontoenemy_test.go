package sim

import "testing"

// moveOntoEnemyWorld is an open field with the player's hero at (4,5) and a
// hostile at (12,5), in the game the profile names.
func moveOntoEnemyWorld(t *testing.T, second bool, foeOwner uint32, foeX, foeY int32) *World {
	t.Helper()
	hero := engFighterOne(1, SelfSlot, 4, 5)
	hero.HP, hero.MaxHP = 2000, 2000
	foe := engFighterOne(2, foeOwner, foeX, foeY)
	foe.HP, foe.MaxHP = 2000, 2000
	foe.DamageBase = 0
	foe.ScanRange = 0
	rel := engRel(t, [3]uint32{SelfSlot, 3, 1}, [3]uint32{3, SelfSlot, 1})
	var s *Script
	if second {
		s = secondGameScript(t, nil, nil, nil)
	}
	w, err := NewRelatedWorld(1, engBounds, ModeCanonical, Terrain{}, []Entity{hero, foe}, s, rel)
	if err != nil {
		t.Fatalf("NewRelatedWorld: %v", err)
	}
	wakeGroups(w)
	return w
}

// walkToHeldGoal orders the hero to (9,5) and sends the unit at (9,6) onto it,
// then steps w for ticks and reports the hero's and the unit's state after each.
func walkToHeldGoal(t *testing.T, w *World, ticks int, each func(k int, hero, other Entity)) {
	t.Helper()
	Step(w, []Command{MoveTo(1, CellPoint{X: 9, Y: 5})})
	Step(w, []Command{MoveTo(2, CellPoint{X: 9, Y: 5})})
	for k := 0; k < ticks; k++ {
		Step(w, nil)
		each(k, laEnt(t, w, 1), laEnt(t, w, 2))
	}
}

// A player's walk whose goal an enemy takes on the way ends beside the enemy in
// the stand order, and the hero strikes it (the move order is gone).
func TestWalkGoalTakenByEnemyBecomesStand(t *testing.T) {
	for _, second := range []bool{false, true} {
		w := moveOntoEnemyWorld(t, second, 3, 9, 6)
		stood, struck := -1, -1
		walkToHeldGoal(t, w, 60, func(k int, h, f Entity) {
			if f.X != 9 || f.Y != 5 {
				return
			}
			if stood < 0 && !h.HasTarget {
				stood = k
				if h.ActorState != actorStateAcquire || h.X != 8 || h.Y != 5 {
					t.Fatalf("second=%v tick %d: hero at (%d,%d) state %#x; want the stand beside the enemy at (8,5)", second, k, h.X, h.Y, h.ActorState)
				}
			}
			if struck < 0 && f.HP < 2000 {
				struck = k
			}
		})
		if stood < 0 || stood > 5 {
			t.Errorf("second=%v: the move order ended at tick %d; want within 5 ticks of the unit's arrival", second, stood)
		}
		if struck < 0 || struck > 40 {
			t.Errorf("second=%v: the hero struck at tick %d; want within the stand order's own reach rules", second, struck)
		}
	}
}

func TestWalkGoalHeldByFriendKeepsWalking(t *testing.T) {
	for _, second := range []bool{false, true} {
		w := moveOntoEnemyWorld(t, second, SelfSlot, 9, 6)
		walkToHeldGoal(t, w, 30, func(k int, h, f Entity) {
			if f.X == 9 && f.Y == 5 && (k > 3 && k < 12 && !h.HasTarget || h.HasAttackTarget || f.HP < 2000) {
				t.Fatalf("second=%v tick %d: hero target %v victim %v; a friendly goal must not start a fight or end the walk before the stall count does", second, k, h.HasTarget, h.HasAttackTarget)
			}
		})
	}
}

func TestWalkGoalHeldByFriendEndsBesideIt(t *testing.T) {
	for _, second := range []bool{false, true} {
		w := moveOntoEnemyWorld(t, second, SelfSlot, 9, 6)
		w.SetRules(w.Rules().WithPartyTactics())
		walkToHeldGoal(t, w, 3*scriptCycle, func(k int, h, f Entity) {
			if f.X != 9 || f.Y != 5 || h.HasAttackTarget || f.HP < 2000 {
				t.Fatalf("second=%v tick %d: holder at %d,%d, victim %v, health %d", second, k, f.X, f.Y, h.HasAttackTarget, f.HP)
			}
			if k > 4 && (h.HasTarget || h.X != 8 || h.Y != 5 || w.shortOfMove(0)) {
				t.Fatalf("second=%v tick %d: walk %v at %d,%d, short %v", second, k, h.HasTarget, h.X, h.Y, w.shortOfMove(0))
			}
		})
	}
}

func TestBlockedMarchReleasesPoisonedMage(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		heal := gameHealRule(second)
		poison := SpellRule{ID: [2]uint16{8, 6}[boolAnswer(second)], School: 2, Area: true, EffectMode: EffectContinuous, EffectKind: EffectHealth}
		to := CellPoint{15, 14}
		for _, order := range []Command{MoveTo(1, to), GroupMoveTo(1, to, 1), GroupSwarmTo(1, to, 1)} {
			mage := spMage(1, 15, 15, 30, 100, 100, acsMask(heal.ID))
			mage.Owner, mage.Humanoid, mage.HP, mage.HealthRegenPeriod = SelfSlot, true, 30, 100
			w := spellPowerGameWorld(t, second, 5, []SpellRule{heal, poison}, Relations{}, nil, mage, asFighter(2, SelfSlot, to.X, to.Y))
			w.SeatHuman(SelfSlot)
			enableBookSpells(t, w, heal.ID)
			w.attached = []ActiveEffect{{Target: 1, Spell: poison.ID, Kind: EffectHealth, Mode: EffectContinuous, Magnitude: -3, Remaining: 80}}
			Step(w, []Command{order})
			Step(w, nil)
			if c := w.entities[0]; c.HasTarget || w.shortOfMove(0) || c.CastHistory.LastSpell != heal.ID || c.CastHistory.LastTarget != 1 {
				t.Fatalf("order %d: target %v, stall %d, short %v, spell %d at %d", order.Kind, c.HasTarget, c.Stall, w.shortOfMove(0), c.CastHistory.LastSpell, c.CastHistory.LastTarget)
			}
			asRun(w, 2*scriptCycle)
			if c := w.entities[0]; c.HP <= mage.HP || c.X != mage.X || c.Y != mage.Y || c.HasTarget {
				t.Fatalf("order %d: mage at %d,%d health %d, walk %v", order.Kind, c.X, c.Y, c.HP, c.HasTarget)
			}
		}
	})
}

func TestBlockedMarchWaitsForPassingAlly(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w := moveOntoEnemyWorld(t, second, SelfSlot, 5, 5)
		w.SetRules(w.Rules().WithPartyTactics())
		w.entities[1].Speed = 30
		Step(w, []Command{MoveTo(1, CellPoint{5, 5}), MoveTo(2, CellPoint{5, 6})})
		asRun(w, 2*scriptCycle)
		if c := w.entities[0]; c.X != 5 || c.Y != 5 || c.HasTarget {
			t.Fatalf("walker at %d,%d, moving %v", c.X, c.Y, c.HasTarget)
		}
	})
}

func TestBlockedMarchDoesNotEndTheGroupMove(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		a, b := engFighterOne(1, SelfSlot, 15, 15), engFighterOne(2, SelfSlot, 17, 15)
		w := asWorld(t, second, a, b, engFighterOne(3, SelfSlot, 15, 14))
		w.SetRules(w.Rules().WithPartyTactics())
		to := CellPoint{16, 14}
		Step(w, []Command{GroupMoveTo(1, to, 1), GroupMoveTo(2, to, 1)})
		asRun(w, 2*scriptCycle)
		if a, b := w.entities[0], w.entities[1]; a.HasTarget || b.HasTarget || a.X != 15 || a.Y != 15 || b.X != 17 || b.Y != 14 || a.CommandGroup != b.CommandGroup {
			t.Fatalf("first %d,%d group %d, second %d,%d group %d", a.X, a.Y, a.CommandGroup, b.X, b.Y, b.CommandGroup)
		}
		Step(w, []Command{MoveTo(1, CellPoint{14, 15})})
		asRun(w, scriptCycle)
		if a := w.entities[0]; a.X != 14 || a.Y != 15 {
			t.Fatalf("next move ended at %d,%d", a.X, a.Y)
		}
	})
}

func TestBlockedMarchEndsAfterFailedGroupRetry(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		ents := append([]Entity{engFighterOne(1, SelfSlot, 2, 2)}, boxedRing()...)
		w, err := NewRelatedWorld(1, boxedBounds, ModeCanonical, Terrain{}, ents, gameProfileScript(t, second), Relations{})
		if err != nil {
			t.Fatal(err)
		}
		w.SetRules(w.Rules().WithPartyTactics())
		Step(w, []Command{MoveTo(1, CellPoint{4, 2})})
		asRun(w, stallLimit-1)
		if w.entities[0].HasTarget || !w.shortOfMove(0) {
			t.Fatal("expected to wait for the group retry")
		}
		var cold World
		cold.SetRules(w.Rules())
		if err := cold.RestoreSession(nstForm(t, w), w.SessionWords()); err != nil {
			t.Fatal(err)
		}
		for _, game := range []*World{w, &cold} {
			asRun(game, 4*scriptCycle)
			if game.entities[0].HasTarget || game.shortOfMove(0) || !game.walkLatched(0) {
				t.Fatalf("still retrying at tick %d, latch %v", game.tick, game.walkLatched(0))
			}
		}
		if w.Hash() != cold.Hash() {
			t.Fatal("restored march diverged")
		}
	})
}

// A hero not yet beside the held cell keeps walking toward it.
func TestWalkGoalHeldFarAwayKeepsWalking(t *testing.T) {
	for _, second := range []bool{false, true} {
		w := moveOntoEnemyWorld(t, second, 3, 12, 5)
		Step(w, []Command{MoveTo(1, CellPoint{X: 12, Y: 5})})
		for k := 0; k < 2; k++ {
			Step(w, nil)
		}
		h := laEnt(t, w, 1)
		if !h.HasTarget || h.X <= 4 || h.HasAttackTarget {
			t.Errorf("second=%v: hero at (%d,%d) target %v victim %v; want it still walking", second, h.X, h.Y, h.HasTarget, h.HasAttackTarget)
		}
	}
}
