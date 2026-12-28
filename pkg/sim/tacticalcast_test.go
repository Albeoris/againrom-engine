package sim

import "testing"

func TestTacticalRecheckBeforeAreaRelease(t *testing.T) {
	for _, manual := range []bool{false, true} {
		ball := areaBall()
		w := areaBattle(t, ball, []CellPoint{{8, 8}}, []CellPoint{{8, 5}}).w
		enableBookSpells(t, w, ball.ID)
		if manual {
			if !w.castOrder(0, CastAt(1, SpellID(ball.ID), CellPoint{8, 8})) {
				t.Fatal("manual cast did not start")
			}
		} else if !w.autoCastOrdered(0) {
			t.Fatal("no automatic cast")
		}
		if len(w.bookCasts) != 1 || !w.bookCasts[0].AtCell {
			t.Fatalf("cast refused without danger: %+v", w.bookCasts)
		}
		if _, refusal := w.releaseBookAim(0, w.bookCasts[0]); refusal != "" {
			t.Fatal(refusal)
		}
		w.entities[2].Y = 7
		if _, refusal := w.releaseBookAim(0, w.bookCasts[0]); (refusal == "") != manual {
			t.Errorf("ally entered the blast, manual %t, release allowed %t", manual, refusal == "")
		}
	}
}

func TestTacticalLegacySelectionRespectsMageSettings(t *testing.T) {
	w := tacticsWorld(t, acsUnit(2, 2, 3, 70), acsUnit(3, 2, 5, 15))
	w.SeatHuman(2)
	w.entities[0].AutoSpell = 1
	w.entities[0].AutoSpells = AutoSpellSettings{}
	w.entities[0].Tactics = AutoTactics{Mage: MageTactics{Target: TargetLowestHP}}
	if _, target, ok := acsFirst(w); !ok || target != 3 {
		t.Fatal("mage setting ignored after editing a single selection")
	}
}

func tacticsWorld(t *testing.T, targets ...Entity) *World {
	t.Helper()
	caster := spMage(1, 2, 2, 30, 100, 100, acsMask(1, 6, 13))
	caster.Owner, caster.Humanoid = SelfSlot, true
	bolt := hlArrow()
	bolt.ID, bolt.School, bolt.ManaCost = 13, 3, 7
	w := hlWorld(t, 21, acEnemies(t), []SpellRule{hlArrow(), bolt, hlHeal()}, append([]Entity{caster}, targets...)...)
	w.SeatHuman(SelfSlot)
	enableBookSpells(t, w, 1, 13)
	for _, id := range []SpellID{1, 13} {
		w.applyCommands([]Command{ConfigureTactic(1, id, 5, 1)}, nil)
	}
	return w
}

func TestTacticalKnownProtectionAndBlindChoice(t *testing.T) {
	enemy := acsUnit(2, 2, 5, 90)
	enemy.Protection[0] = 100
	w := tacticsWorld(t, enemy)
	w.SeatHuman(2)
	if id, _, ok := acsFirst(w); !ok || id != 13 {
		t.Fatalf("known fire immunity, spell %d", id)
	}
	a, b := tacticsWorld(t, enemy), tacticsWorld(t, enemy)
	b.entities[1].Protection = [5]int32{0, 0, 100}
	b.entities[1].HP = 1
	x, _, ok := acsFirst(a)
	y, _, other := acsFirst(b)
	if !ok || !other || x != y || a.entities[0].CastHistory.Reason != CastBlind {
		t.Fatalf("hidden stats affected blind choice: %d / %d", x, y)
	}
}

func TestTacticalTargets(t *testing.T) {
	friend := acsUnit(4, SelfSlot, 8, 100)
	friend.MaxMana = 40
	for _, tc := range []struct {
		mode uint8
		want EntityID
	}{{TargetThreatSelf, 2}, {TargetThreatMages, 3}, {TargetLowestHP, 2}, {TargetStrongest, 3}, {TargetMostWounded, 3}, {TargetCasters, 3}, {TargetRanged, 3}, {TargetFocus, 3}} {
		a, b := acsUnit(2, 2, 4, 30), acsUnit(3, 2, 7, 60)
		a.MaxHP = 40
		b.MaxHP, b.MaxMana, b.DamageBase, b.Reach = 120, 100, 32, 3
		if tc.mode == TargetRanged {
			b.MaxMana = 0
		}
		friend.HasAttackTarget, friend.AttackTarget, friend.AttackTargetKind = true, 3, AttackTargetUnit
		w := tacticsWorld(t, a, b, friend)
		w.SeatHuman(2)
		w.entities[0].Tactics.Mage.Target = tc.mode
		if _, id, ok := acsFirst(w); !ok || id != tc.want {
			t.Errorf("mode %d targeted %d, want %d", tc.mode, id, tc.want)
		}
	}
}

func TestTacticalUnknownHealthIsStrong(t *testing.T) {
	a, b := acsUnit(2, 2, 3, 30), acsUnit(3, 3, 6, 2)
	w := tacticsWorld(t, a, b)
	w.relations.Set(SelfSlot, 3, relationHostile)
	w.SeatHuman(2)
	w.entities[0].Tactics.Mage.Target = TargetStrongest
	if _, id, ok := acsFirst(w); !ok || id != 3 {
		t.Fatalf("unidentified enemy lost to weak known target: %d", id)
	}
}

func TestTacticalHealReserve(t *testing.T) {
	w := tacticsWorld(t, acsUnit(2, 2, 3, 90))
	enableBookSpells(t, w, 6)
	w.entities[0].Mana = 12
	if _, _, ok := acsFirst(w); ok {
		t.Fatal("automatic attack consumed the last heal")
	}
	w.entities[0].Tactics.Mage.Reserve = 1
	if _, _, ok := acsFirst(w); !ok {
		t.Fatal("reserve remained after disabling it")
	}
}

func TestTacticalCoordinationReservesOnlyGuaranteedHits(t *testing.T) {
	for _, tc := range []struct {
		hp   int32
		want EntityID
	}{{4, 3}, {7, 2}} {
		a, b := acsUnit(2, 2, 4, tc.hp), acsUnit(3, 2, 5, 80)
		ally := acsUnit(4, SelfSlot, 3, 100)
		ally.Mana, ally.MaxMana, ally.Mind, ally.KnownSpells = 50, 50, 30, acsMask(1)
		w := tacticsWorld(t, a, b, ally)
		w.SeatHuman(2)
		w.entities[0].Tactics.Mage.Target = TargetLowestHP
		if !w.castOrder(3, Cast(4, 2, 1)) {
			t.Fatal("ally could not start a cast")
		}
		w.autoCast(0)
		if i, ok := w.bookCastIndex(1); !ok || w.bookCasts[i].Target != tc.want {
			t.Errorf("target with %d HP and 4..8 incoming: casts %+v, want %d", tc.hp, w.bookCasts, tc.want)
		}
	}
}

func TestTacticalDefaultFinishesBeforeChippingAtAnotherTarget(t *testing.T) {
	w := tacticsWorld(t, acsUnit(2, 2, 4, 100), acsUnit(3, 2, 5, 3))
	w.SeatHuman(2)
	if _, id, ok := acsFirst(w); !ok || id != 3 {
		t.Fatal("automatic target choice missed a guaranteed finish")
	}
}

func TestTacticalRotationKeepsGuaranteedFinishes(t *testing.T) {
	w := tacticsWorld(t, acsUnit(2, 2, 4, 3))
	w.SeatHuman(2)
	w.entities[0].CastHistory.Order[0] = 1
	if id, _, ok := acsFirst(w); !ok || id != 13 {
		t.Fatal("two guaranteed finishes should still rotate")
	}
}

func TestTacticalRotationAndBlindBag(t *testing.T) {
	for _, known := range []bool{false, true} {
		var h AutoCastHistory
		for i := 0; i < 8; i++ {
			w := tacticsWorld(t, acsUnit(2, 2, 4, 100))
			if known {
				w.SeatHuman(2)
			}
			e := &w.entities[0]
			e.CastHistory = h
			before := w.rng.state
			id, _, ok := acsFirst(w)
			if !ok || id == h.LastSpell || w.rng.state != before || e.CastHistory.Serial != uint32(i+1) {
				t.Fatalf("known %t turn %d: before %+v after %+v", known, i, h, e.CastHistory)
			}
			h = e.CastHistory
		}
	}
}

func TestTacticalStyleAndSpellOverrides(t *testing.T) {
	for _, tc := range []struct {
		style uint8
		want  uint16
	}{{StyleMaximum, 13}, {StyleEconomy, 1}, {StyleTraining, 1}, {StyleBalanced, 13}} {
		w := tacticsWorld(t, acsUnit(2, 2, 5, 80))
		w.SeatHuman(2)
		e := &w.entities[0]
		e.Skill[3] = 9
		e.Tactics.Mage.Style = tc.style
		if id, _, ok := acsFirst(w); !ok || id != tc.want {
			t.Errorf("style %d: got %d, want %d", tc.style, id, tc.want)
		}
	}
	w := tacticsWorld(t, acsUnit(2, 2, 3, 50), acsUnit(3, 2, 6, 9))
	w.SeatHuman(2)
	w.entities[0].Tactics.Mage.Target = TargetThreatSelf
	w.entities[0].Tactics.Spells[0].Target = TargetLowestHP + 1
	w.entities[0].AutoSpells[12].Enabled = false
	if _, id, ok := acsFirst(w); !ok || id != 3 {
		t.Fatal("spell override did not supersede mage policy")
	}
}

func rotationChoice(w *World, score, benefit int64) castChoice {
	p := castPlanner{w: w}
	options := []castChoice{
		{attack: true, target: 2, rule: SpellRule{ID: 13, School: 3}, score: 100, benefit: 100},
		{attack: true, target: 2, rule: SpellRule{ID: 1, School: 1}, score: score, benefit: benefit},
	}
	i, _ := p.selectCast(options)
	return options[i]
}

func TestTacticalRotationUsesTheActiveStylesLossLimit(t *testing.T) {
	w := tacticsWorld(t, acsUnit(2, 2, 5, 80))
	e := &w.entities[0]
	e.Skill[3] = 9
	e.CastHistory.Order[0] = 13
	check := func(style uint8, score, benefit int64, want uint16) {
		t.Helper()
		w.applyCommands([]Command{ConfigureTactic(1, 0, 2, style)}, nil)
		if got := rotationChoice(w, score, benefit).rule.ID; got != want {
			t.Errorf("style %d at %d/%d chose %d, want %d", style, score, benefit, got, want)
		}
	}
	check(StyleBalanced, 90, 90, 1)
	check(StyleBalanced, 89, 90, 13)
	check(StyleTraining, 75, 75, 1)
	check(StyleTraining, 75, 74, 13)
	w.applyCommands([]Command{ConfigureTactic(1, 0, 12, 1), ConfigureTactic(1, 0, 13, 101)}, nil)
	check(StyleTraining, 1, 1, 1)
	check(StyleBalanced, 99, 99, 13)
	check(StyleBalanced, 100, 100, 1)
	check(StyleMaximum, 99, 99, 13)
	check(StyleEconomy, 99, 99, 13)
	w.applyCommands([]Command{ConfigureTactic(1, 0, 13, 31)}, nil)
	check(StyleTraining, 70, 70, 1)
	check(StyleTraining, 69, 70, 13)
	check(StyleTraining, 70, 69, 13)
	w.applyCommands([]Command{ConfigureTactic(1, 0, 13, 0)}, nil)
	check(StyleTraining, 74, 74, 13)
	check(StyleBalanced, 99, 99, 13)
	w.applyCommands([]Command{ConfigureTactic(1, 0, 0, 0)}, nil)
	check(StyleBalanced, 90, 90, 1)
	check(StyleTraining, 75, 75, 1)
}

func TestTacticalTrainingStopsAtSchoolCap(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w := inGame(t, tacticsWorld(t, acsUnit(2, 2, 5, 80)), second)
		c := &w.entities[0]
		c.Tactics.Mage.Style = StyleTraining
		c.CastHistory.Order[0] = 13
		c.Skill[3] = 100
		check := func(name string, damage int64, want uint16) {
			t.Helper()
			if a := rotationChoice(w, damage, damage); a.rule.ID != want || (a.reason == CastRotate) != (want == 1) {
				t.Errorf("%s: chose %d, reason %d, want %d", name, a.rule.ID, a.reason, want)
			}
		}
		c.Skill[1] = 99
		check("one level left", 75, 1)
		check("outside damage limit", 74, 13)
		c.Skill[1] = 100
		check("both capped", 75, 13)
		c.Tactics.Mage.TrainingLoss = 101
		check("full loss allowed", 1, 13)
		c.Tactics.Mage.Style = StyleBalanced
		check("balanced still rotates", 90, 1)
		c.Tactics.Mage.Style = StyleTraining
		w.equipment[0][11] = ItemInstance{Effects: []ItemEffect{{Kind: 33, Operand: 10}}}
		c.Skill[1] = 109
		check("base 99 with gear", 75, 1)
		c.Skill[1] = 110
		check("base 100 with gear", 75, 13)
		w.equipment[0][11] = ItemInstance{}
		c.NativeTraining = NativeTraining{Present: true, Levels: [skillSlots]int32{1: 100, 3: 100}}
		c.Skill[1] = 90
		check("debuff on a capped school", 75, 13)
		c.Skill[1] = 100
		w.SetRules(rulesWithCap(t, 150).WithPartyTactics())
		check("raised cap", 75, 1)
		c.NativeTraining.Levels[1], c.NativeTraining.Levels[3] = 150, 150
		check("both at raised cap", 75, 13)
	})
}

func TestTacticalTrainingKeepsBestCappedAttack(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		enemy := acsUnit(2, 2, 5, 90)
		enemy.Protection[0] = 10
		w := inGame(t, tacticsWorld(t, enemy), second)
		w.SeatHuman(2)
		c := &w.entities[0]
		c.Tactics.Mage.Style = StyleTraining
		c.Skill[1], c.Skill[3] = 100, 100
		c.CastHistory.Order[0] = 13
		if id, target, ok := acsFirst(w); !ok || id != 13 || target != 2 || c.CastHistory.Reason == CastRotate {
			t.Fatalf("capped attack %d at %d, reason %d", id, target, c.CastHistory.Reason)
		}
	})
}

func TestTacticalEmergencyAndSupportOrder(t *testing.T) {
	w := tacticsWorld(t, acsUnit(2, 2, 3, 4), acsUnit(3, SelfSlot, 5, 47))
	w.SeatHuman(2)
	enableBookSpells(t, w, 6)
	w.entities[0].Tactics.Spells[5].Priority = 1
	if id, target, ok := acsFirst(w); !ok || id != 6 || target != 3 {
		t.Fatalf("missed emergency patient: %d %d", id, target)
	}
	w = tacticsWorld(t, acsUnit(2, 2, 4, 100))
	w.entities[0].ActorState = actorStateSupport
	if _, _, ok := acsFirst(w); ok {
		t.Fatal("attacked while on support duty")
	}
}

func TestTacticalVisibleThreatAndOrder(t *testing.T) {
	a, b := acsUnit(2, 2, 3, 70), acsUnit(3, 2, 7, 70)
	w := tacticsWorld(t, a, b)
	foe := &w.entities[2]
	foe.HasAttackTarget, foe.AttackTarget, foe.AttackTargetKind, foe.AttackPhase = true, 1, AttackTargetUnit, AttackCharging
	w.entities[0].Tactics.Mage.Target = TargetThreatSelf
	if _, target, ok := acsFirst(w); !ok || target != 3 {
		t.Fatalf("ignored visible wind-up, chose %d", target)
	}
	w = tacticsWorld(t, a, b)
	w.applyCommands([]Command{Attack(1, 3)}, nil)
	w.entities[0].Tactics.Mage.Target = TargetThreatSelf
	if _, target, ok := acsFirst(w); !ok || target != 3 {
		t.Fatalf("overrode a player order, chose %d", target)
	}
}

func TestTacticalMaximumComparesFractionalExpectedDamage(t *testing.T) {
	for _, tc := range []struct {
		fire, air int32
		want      uint16
	}{
		{10, 0, 13},
		{96, 100, 1},
	} {
		victim := acsUnit(2, 2, 4, 100)
		victim.Protection[0], victim.Protection[2] = tc.fire, tc.air
		w := tacticsWorld(t, victim)
		w.SeatHuman(2)
		w.entities[0].Tactics.Mage.Style = StyleMaximum
		if id, _, ok := acsFirst(w); !ok || id != tc.want {
			t.Errorf("protection fire %d air %d got spell %d want %d", tc.fire, tc.air, id, tc.want)
		}
	}
}

func TestTacticalBlindRotationRespectsSpellTargetModes(t *testing.T) {
	w := tacticsWorld(t, acsUnit(2, 2, 3, 90), acsUnit(3, 2, 5, 10))
	c := &w.entities[0]
	c.Tactics.Mage.Target = TargetThreatSelf
	c.Tactics.Spells[12].Target = TargetMostWounded + 1
	c.CastHistory.LastSpell = 1
	id, target, ok := acsFirst(w)
	if !ok || id == 1 && target != 2 || id == 13 && target != 3 {
		t.Errorf("blind rotation bypassed a spell target preference: spell %d target %d", id, target)
	}
}

func TestTacticalPrismaticCountsOnlyGroupCandidates(t *testing.T) {
	scout := spEnt(4, 10, 2)
	scout.Owner, scout.ScanRange, scout.Group = SelfSlot, 5, 3
	w := prismaticWorld(t, 0, prismaticFoeAt(2, 2, 1), prismaticFoeAt(3, 10, 1), scout)
	w.entities[0].ScanRange = 2
	p := w.castView(0, 15)
	if len(p.foes) != 2 || len(w.groupCandidates(w.castGroup(0), false)) != 1 {
		t.Fatal("scout should see a second enemy outside the caster's group sight")
	}
	before := w.Hash()
	a, ok := p.attackChoice(prismaticTestRule, 0, p.enemy(1), MageTactics{}, SpellTactics{})
	if !ok || a.benefit != a.primary || before != w.Hash() {
		t.Errorf("prismatic estimate counted an ineligible ray or changed sight: %+v", a)
	}
}

func TestTacticalControlIsNotADamageRotationCandidate(t *testing.T) {
	w := tacticsWorld(t, acsUnit(2, 2, 3, 100))
	w.SeatHuman(2)
	p := w.castView(0, 12)
	e := p.enemy(1)
	e.mages = 70
	stone := SpellRule{ID: 20, School: 4, MaxRange: 7, TargetsUnit: true}
	control, ok := p.attackChoice(stone, 0, e, MageTactics{}, SpellTactics{})
	if !ok || control.reason != CastThreat {
		t.Fatal("expected a counter to an immediate threat")
	}
	arrow := hlArrow()
	arrow.DamageMin, arrow.DamageMax = 34, 34
	damage, ok := p.attackChoice(arrow, 0, e, MageTactics{}, SpellTactics{})
	if !ok || damage.priority != control.priority || damage.score >= control.score {
		t.Fatal("expected marginally lower damage priority score")
	}
	w.entities[0].CastHistory.Order[0] = 20
	if choice, _ := p.selectCast([]castChoice{control, damage}); choice != 0 {
		t.Fatal("a control cast was displaced by damage rotation")
	}
}

func TestTacticalStrengthIgnoresUnlistedAttackTimers(t *testing.T) {
	w := tacticsWorld(t, acsUnit(2, 2, 4, 100))
	p := w.castView(0, 12)
	p.cards[1] = 3
	tgt := &w.entities[1]
	tgt.DamageBase, tgt.AttackCharge, tgt.AttackRelax = 13, 1, 2
	before := p.enemy(1).strength
	tgt.AttackCharge, tgt.AttackRelax = 16, 20
	if p.enemy(1).strength != before {
		t.Fatal("hidden attack timing changed card-based strength")
	}
}

func TestTacticalSightFiltersThreatsBeforeRanking(t *testing.T) {
	a, b := acsUnit(2, 2, 3, 70), acsUnit(3, 2, 7, 70)
	b.HasAttackTarget, b.AttackTarget, b.AttackTargetKind, b.AttackPhase = true, 1, AttackTargetUnit, AttackCharging
	w := tacticsWorld(t, a, b)
	w.entities[0].ScanRange = 2
	w.entities[0].Tactics.Mage.Target = TargetThreatSelf
	if _, target, ok := acsFirst(w); !ok || target != 2 {
		t.Fatalf("unseen attack changed the choice: %d", target)
	}
}

func TestTacticalMaximumPrefersDamageToControlAndSummons(t *testing.T) {
	w := tacticsWorld(t, acsUnit(2, 2, 3, 100), acsUnit(3, 2, 5, 90), acsUnit(4, 2, 7, 80))
	w.SeatHuman(2)
	m := MageTactics{Style: StyleMaximum}
	w.entities[0].Tactics.Mage = m
	p := w.castView(0, 12)
	e := p.enemy(1)
	arrow, hit := p.attackChoice(hlArrow(), 0, e, m, SpellTactics{})
	stone, curse := p.attackChoice(SpellRule{ID: 20, School: 4, MaxRange: 7, TargetsUnit: true}, 0, e, m, SpellTactics{})
	summon, call := p.supportChoice(SpellRule{ID: 25, Arm: armSummon, MaxRange: 7, TargetsUnit: true}, AutoSpellRule{})
	if !hit || !curse || !call || arrow.priority != stone.priority || arrow.priority != summon.priority {
		t.Fatal("expected three eligible casts of the same priority")
	}
	for _, other := range []castChoice{stone, summon} {
		if selected, _ := p.selectCast([]castChoice{arrow, other}); selected != 0 {
			t.Errorf("maximum damage lost to spell %d", other.rule.ID)
		}
		other.priority--
		if selected, _ := p.selectCast([]castChoice{arrow, other}); selected != 1 {
			t.Error("overrode a higher priority")
		}
	}
}
