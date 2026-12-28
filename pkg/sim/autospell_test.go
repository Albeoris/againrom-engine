package sim

import "testing"

func enableBookSpells(t *testing.T, w *World, ids ...uint16) {
	t.Helper()
	w.SetRules(w.Rules().WithPartyTactics())
	e := &w.entities[0]
	for _, id := range ids {
		spell, ok := w.bookSpell(*e, uint32(id))
		if !ok {
			t.Fatalf("unknown spell %d", id)
		}
		r := e.AutoSpellRule(spell)
		r.Enabled = true
		w.applyCommands([]Command{ConfigureAutocast(e.ID, SpellID(id), r)}, nil)
		if !e.AutoSpellEnabled(id) {
			t.Fatalf("failed to enable %d", id)
		}
	}
}

func TestAutoSpellPriorityAndFallback(t *testing.T) {
	for _, tc := range []struct {
		hp           int32
		healPriority uint8
		want         uint16
	}{
		{60, 1, 6}, {98, 1, 1}, {60, 5, 1}, {60, 9, 1},
	} {
		w := acsWorld(t, acEnemies(t), AutoCastMaximum|AutoCastOwn, acsMask(1, 6), 0, acsUnit(2, SelfSlot, 3, tc.hp), acsUnit(3, 2, 5, 100))
		w.SetRules(w.Rules().WithPartyTactics())
		heal := AutoSpellRule{Enabled: true, Priority: tc.healPriority, EmergencyHP: 50}
		attack := AutoSpellRule{Enabled: true, Priority: 5}
		Step(w, []Command{ConfigureAutocast(1, 6, heal), ConfigureAutocast(1, 1, attack)})
		if len(w.bookCasts) != 1 || w.bookCasts[0].Spell != tc.want {
			t.Fatalf("HP %d priority %d: casts %+v, want %d", tc.hp, tc.healPriority, w.bookCasts, tc.want)
		}
		if e := &w.entities[0]; !e.AutoSpellEnabled(1) || !e.AutoSpellEnabled(6) || !w.armsDamage(*e) {
			t.Fatal("activating one spell cleared the other")
		}
	}
}

func TestAutoSpellHealThresholdAndNoDraw(t *testing.T) {
	for _, tc := range []struct {
		hp, maxHP    int32
		finish, want bool
	}{
		{100, 100, false, false}, {90, 100, false, false}, {89, 100, false, true},
		{10, 20, false, false}, {9, 19, false, true}, {90, 100, true, true}, {89, 100, true, true},
		{88, 100, true, false}, {50, 100, true, false}, {49, 100, true, true}, {100, 100, true, false},
	} {
		unit := acsUnit(2, SelfSlot, 3, tc.hp)
		unit.MaxHP = tc.maxHP
		w := acsWorld(t, Relations{}, AutoCastMaximum|AutoCastOwn, acsMask(6), 0, unit)
		w.SetRules(w.Rules().WithPartyTactics())
		r := AutoSpellRule{Enabled: true, Priority: 1, EmergencyHP: 50, FinishHeal: tc.finish}
		w.applyCommands([]Command{ConfigureAutocast(1, 6, r)}, nil)
		before := w.Hash()
		if id, ok := w.autoCastTarget(0, hlHeal()); ok != tc.want || ok && id != 2 || before != w.Hash() {
			t.Fatalf("HP %d/%d finish %v: got %d/%v, want eligible %v without consuming randomness", tc.hp, tc.maxHP, tc.finish, id, ok, tc.want)
		}
		if _, _, ok := acsFirst(w); ok != tc.want {
			t.Fatalf("idle or level policy bypassed healing threshold for %+v", tc)
		}
	}
}

func TestAutoSpellHealPrefersCriticalAllyAndSharesTheTarget(t *testing.T) {
	other := acsUnit(4, SelfSlot, 3, 100)
	other.Mana, other.MaxMana, other.Mind, other.KnownSpells, other.ScanRange = 50, 50, 30, acsMask(6), sightRings
	w := acsWorld(t, Relations{}, 0, acsMask(6), 0, acsUnit(2, SelfSlot, 4, 46), acsUnit(3, SelfSlot, 5, 40), other)
	e := &w.entities[0]
	e.HP, e.HealthRegenPeriod = 80, 100
	enableBookSpells(t, w, 6)
	w.applyCommands([]Command{ConfigureAutocast(4, 6, e.AutoSpells[5])}, nil)
	if spell, id, ok := acsFirst(w); !ok || id != 3 || spell != 6 {
		t.Fatalf("did not help the most wounded ally: %d %d %v", spell, id, ok)
	}
	if id, ok := w.autoCastTarget(3, hlHeal()); !ok || id != 2 {
		t.Fatalf("second caster ignored incoming Heal: %d %v", id, ok)
	}
}

func TestAutoSpellReservesAfterResolvedCost(t *testing.T) {
	for _, tc := range []struct {
		mana          int32
		reserve       uint16
		percent, want bool
	}{
		{37, 27, false, true}, {36, 27, false, false}, {40, 50, true, false}, {41, 50, true, true}, {9, 0, false, false},
	} {
		w := acsWorld(t, Relations{}, AutoCastMinimum|AutoCastOwn, acsMask(6), 0, acsUnit(2, SelfSlot, 3, 25))
		w.SetRules(w.Rules().WithPartyTactics())
		e := &w.entities[0]
		e.Mana, e.MaxMana = tc.mana, 61
		r := AutoSpellRule{Enabled: true, Priority: 1, Reserve: tc.reserve, Percent: tc.percent, EmergencyHP: 50}
		w.applyCommands([]Command{ConfigureAutocast(1, 6, r)}, nil)
		if _, _, ok := acsFirst(w); ok != tc.want {
			t.Fatalf("reserve %+v: started %v", tc, ok)
		}
	}
	w := acsWorld(t, acEnemies(t), 0, acsMask(1), 0, acsUnit(2, 2, 4, 100))
	w.SetRules(w.Rules().WithPartyTactics())
	e := &w.entities[0]
	e.Book.State = BookPresent
	e.Book.Slots[0] = BookSpell{Range: 7, ManaCost: 11}
	w.applyCommands([]Command{ConfigureAutocast(1, 1, AutoSpellRule{Enabled: true, Priority: 4, Reserve: 50})}, nil)
	if _, ok := w.attackSpell(*e); ok || len(w.autoCastOrder(0)) != 0 {
		t.Fatal("unaffordable instance still controls attack reach")
	}
	if !w.castOrder(0, Cast(1, 2, 1)) {
		t.Fatal("reserve blocked a manual cast")
	}
}

func TestAutoSpellApproachSkipsIneligibleLongRangeAttacks(t *testing.T) {
	for _, tc := range []struct {
		known, group bool
		wantClosed   bool
	}{
		{true, false, false},
		{false, false, true},
		{true, true, false},
	} {
		long, near := hlArrow(), hlArrow()
		if tc.group {
			long = areaBall()
		}
		near.ID, near.School, near.MaxRange = 13, 3, 2
		mage := acCaster(1, 2, 2, 50, acsMask(long.ID, near.ID), 0)
		mage.Owner, mage.Humanoid, mage.ScanRange = SelfSlot, true, 12
		target := acsUnit(2, 2, 8, 100)
		if !tc.group {
			target.Protection[0] = 100
		}
		w := hlWorld(t, 19, acEnemies(t), []SpellRule{long, near}, mage, target)
		w.SeatHuman(SelfSlot)
		if tc.known {
			w.SeatHuman(2)
		}
		enableBookSpells(t, w, long.ID, near.ID)
		if tc.group {
			w.entities[0].Tactics.Spells[long.ID-1].MinTargets = 2
		}
		w.applyCommands([]Command{Attack(1, 2)}, nil)
		before := w.Hash()
		if w.closedOn(0, 1) != tc.wantClosed || w.Hash() != before {
			t.Errorf("approach ignored actual cast eligibility for %+v", tc)
		}
	}
}

func TestAutoSpellApproachUsesTheNextAttackAfterACurse(t *testing.T) {
	curse := SpellRule{ID: 20, School: 4, ManaCost: 3, TargetsUnit: true, MaxRange: 9}
	arrow := hlArrow()
	arrow.MaxRange = 2
	mage := acCaster(1, 2, 2, 50, acsMask(1, 20), 0)
	mage.Owner, mage.Humanoid = SelfSlot, true
	mage.HasAttackTarget, mage.AttackTargetKind, mage.AttackTarget = true, AttackTargetUnit, 2
	w := hlWorld(t, 19, acEnemies(t), []SpellRule{arrow, curse}, mage, acsUnit(2, 2, 8, 100))
	enableBookSpells(t, w, 1, 20)
	if !w.closedOn(0, 1) {
		t.Fatal("the target should be in curse range")
	}
	w.deliveries = []spellDelivery{w.pointDelivery(0, 1, curse, 0)}
	if w.closedOn(0, 1) {
		t.Error("a curse on the way prevented approach into arrow range")
	}
	w.deliveries = nil
	w.attached = []ActiveEffect{{Target: 2, Spell: curse.ID, Remaining: 15}}
	if w.closedOn(0, 1) {
		t.Error("a standing curse prevented approach into arrow range")
	}
}

func TestAutoSpellWardOnlyProtectsTheAttackedUnit(t *testing.T) {
	for element := uint8(1); element <= 4; element++ {
		for _, area := range []bool{false, true} {
			ward := acsBuff([]uint16{5, 10, 16, 22}[element-1])
			ward.EffectKind = EffectProtectionFire + EffectKind(element-1)
			arrow := hlArrow()
			mage := acCaster(1, 2, 2, 50, acsMask(ward.ID), 0)
			mage.Owner, mage.Mind = SelfSlot, 60
			w := hlWorld(t, 19, acEnemies(t), []SpellRule{arrow, ward}, mage, acsUnit(2, SelfSlot, 3, 100), acsUnit(3, 2, 5, 100))
			enableBookSpells(t, w, ward.ID)
			arrow.School = element%4 + 1
			w.ordinaryEffect(2, 1, arrow, 0)
			if _, _, ok := acsFirst(w); ok {
				t.Fatal("wrong school triggered protection")
			}
			arrow.School = element
			if area {
				w.ordinaryAreaEffect(2, 1, arrow, 0)
			} else {
				w.ordinaryEffect(2, 1, arrow, 0)
			}
			if spell, id, ok := acsFirst(w); !ok || id != 2 || spell != ward.ID {
				t.Fatalf("school %d area %v: cast %d at %d (%v)", element, area, spell, id, ok)
			}
		}
	}
}

func waterWardParty(t *testing.T, second bool) (*World, SpellRule, SpellRule) {
	t.Helper()
	ward := acsBuff(10)
	ward.EffectKind = EffectProtectionWater
	mist := SpellRule{ID: 8, School: 2, MaxRange: 7, Area: true, Distribution: distributionDiamond, AreaDuration: 8, Radius: 1, EffectKind: EffectHealth, EffectMode: EffectContinuous, EffectMagnitude: -4, SpellDuration: 3}
	if second {
		mist.ID, ward.ID = 6, 8
		mist, ward = secondRow(mist), secondRow(ward)
	}
	mage := acCaster(1, 2, 2, 50, acsMask(ward.ID, mist.ID), 0)
	source := acCaster(3, 6, 4, 50, acsMask(mist.ID), 0)
	mage.Owner, source.Owner, mage.Mind = SelfSlot, SelfSlot, 60
	companion := acsUnit(2, SelfSlot, 5, 100)
	companion.Humanoid = true
	w := inGame(t, hlWorld(t, 19, acEnemies(t), []SpellRule{ward, mist}, mage, companion, source), second)
	w.SeatHuman(SelfSlot)
	enableBookSpells(t, w, ward.ID)
	return w, ward, mist
}

func TestAutoSpellWardAfterOwnPoisonCloud(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w, ward, mist := waterWardParty(t, second)
		Step(w, []Command{CastAt(1, SpellID(mist.ID), CellPoint{5, 2})})
		for range 64 {
			Step(w, nil)
			if _, ok := effectIndex(w.attached, 2, ward.ID); ok {
				if w.entities[1].Protection[1] <= 0 || w.entities[0].CastHistory.Reason != CastWard {
					t.Fatalf("water protection %d, cast reason %d", w.entities[1].Protection[1], w.entities[0].CastHistory.Reason)
				}
				return
			}
		}
		t.Fatalf("no ward after the mage cast poison on a companion, HP %d", w.entities[1].HP)
	})
}

func TestAutoSpellWardOnlyForHarmfulPoison(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, tc := range []struct {
			stage string
			want  bool
		}{
			{"charging", true}, {"flight", true}, {"ally", true}, {"field", true}, {"poisoned", true},
			{"spent", false}, {"immune", false}, {"healing", false}, {"air", false}, {"cleared", false},
			{"miss", false}, {"not own", false}, {"hidden", false}, {"reserve", false}, {"fire", false},
		} {
			t.Run(tc.stage, func(t *testing.T) {
				w, ward, mist := waterWardParty(t, second)
				switch tc.stage {
				case "charging":
					if !w.castOrder(2, CastAt(3, SpellID(mist.ID), CellPoint{5, 2})) {
						t.Fatal("companion did not start casting")
					}
				case "poisoned", "spent":
					if !w.attachEffect(2, 3, mist, EffectHealth, -4, 48, EffectContinuous) {
						t.Fatal("could not poison the companion")
					}
					if tc.stage == "spent" {
						w.attached[0].Remaining = 7
					}
				case "field", "cleared":
					if !w.landArea(mist, 0, 3, true, 6, 4, 5, 2, nil) {
						t.Fatal("could not lay the cloud")
					}
					if tc.stage == "cleared" {
						w.effects[0].Cells = nil
					}
				default:
					d := spellDelivery{Rule: mist, AtCell: true, Caster: 3, HasCaster: true, FromX: 6, FromY: 4, X: 5, Y: 2, Remaining: 10}
					switch tc.stage {
					case "ally":
						w.entities[1].Owner, w.entities[2].Owner = 2, 2
						w.relations.Set(SelfSlot, 2, relationLocked)
						w.relations.Set(2, SelfSlot, relationLocked)
					case "fire":
						w.effects = []cellEffect{{Key: cellKey(5, 2), Spell: 3, Mode: areaModeCloud, Remaining: 128, Cells: []uint16{cellKey(5, 2)}}}
					case "immune":
						w.entities[1].Protection[1] = 100
					case "healing":
						d.Rule.EffectMagnitude = 4
					case "air":
						w.entities[1].Domain = DomainAir
					case "miss":
						d.X = 9
					case "not own":
						d.Rule.AreaHits = AreaHitsNotOwn
					case "hidden":
						w.entities[2].Owner = 2
						w.entities[2].X = 15
						w.entities[0].ScanRange = 1
					case "reserve":
						w.entities[0].AutoSpells[ward.ID-1].Reserve = 50
					}
					w.deliveries = []spellDelivery{d}
				}
				w.autoCast(0)
				if i, ok := w.bookCastIndex(1); ok != tc.want || ok && (w.bookCasts[i].Target != 2 || w.bookCasts[i].Spell != ward.ID) {
					t.Fatalf("water ward wanted %t, casts %+v", tc.want, w.bookCasts)
				}
			})
		}
	})
}

func TestAutoSpellWardWindowAndAlways(t *testing.T) {
	w := acsWorld(t, acEnemies(t), AutoCastMaximum|AutoCastOwn, acsMask(5), 0, acsUnit(2, SelfSlot, 3, 100), acsUnit(3, 2, 5, 100))
	enableBookSpells(t, w, 5)
	ward := acsBuff(5)
	if _, _, ok := acsFirst(w); ok {
		t.Fatal("global support bypassed a reactive ward")
	}
	w.deliveries = []spellDelivery{w.pointDelivery(2, 1, hlArrow(), 0)}
	if id, ok := w.autoCastTarget(0, ward); !ok || id != 2 {
		t.Fatal("visible incoming spell did not trigger a response")
	}
	w.deliveries = nil
	w.ordinaryEffect(2, 1, hlArrow(), 0)
	for range SpellThreatTicks {
		w.entities[1].ageSpellThreat()
	}
	if _, ok := w.autoCastTarget(0, ward); ok {
		t.Fatal("expired hit triggered a response")
	}
	r := w.entities[0].AutoSpellRule(ward)
	r.Always = true
	w.applyCommands([]Command{ConfigureAutocast(1, 5, r)}, nil)
	if id, ok := w.autoCastTarget(0, ward); !ok || id != 1 {
		t.Fatal("always did not protect the caster")
	}
}

func TestAutoSpellEditPreservesOtherChoicesAndRejectsBadFields(t *testing.T) {
	w := acsWorld(t, Relations{}, AutoCastMinimum|AutoCastOwn, acsMask(1, 6), 1, acsUnit(2, SelfSlot, 3, 30))
	e := &w.entities[0]
	enableBookSpells(t, w, 6)
	if e.AutoSpell != 6 || !e.AutoSpellEnabled(1) {
		t.Fatal("second rule lost the historical selection")
	}
	r := e.AutoSpellRule(hlHeal())
	r.Enabled, r.Reserve = false, 37
	w.applyCommands([]Command{ConfigureAutocast(1, 6, r)}, nil)
	if e.AutoSpell != 1 || e.AutoSpellRule(hlHeal()) != r || !e.AutoSpellConfigured(6) {
		t.Fatal("disabled rule lost its parameters or affected another selection")
	}
	if _, _, ok := acsFirst(w); ok {
		t.Fatal("disabled Heal was chosen by automatic support")
	}
	before := w.Hash()
	for _, invalid := range []AutoSpellRule{{Enabled: true}, {Priority: 10}, {Priority: 1, Percent: true, Reserve: 101}, {Priority: 1, EmergencyHP: 128}} {
		w.applyCommands([]Command{ConfigureAutocast(1, 6, invalid)}, nil)
	}
	if before != w.Hash() {
		t.Fatal("invalid edits affected state")
	}
	w.applyCommands([]Command{ConfigureAutocast(1, 6, AutoSpellRule{})}, nil)
	if spell, _, ok := acsFirst(w); !ok || spell != 6 || e.AutoSpellConfigured(6) {
		t.Fatal("reset failed to restore the inherited heal")
	}
}

func TestAutoSpellMigrationKeepsLegacyTriggers(t *testing.T) {
	for _, spell := range []SpellRule{hlHeal(), acsBuff(5)} {
		w := acsWorld(t, Relations{}, 0, acsMask(1, spell.ID), spell.ID)
		e := &w.entities[0]
		preview := e.AutoSpellRule(spell)
		if !preview.Enabled || spell.Restorative && preview.EmergencyHP != 100 || !spell.Restorative && !preview.Always {
			t.Fatalf("legacy spell %d shown with the wrong trigger: %+v", spell.ID, preview)
		}
		enableBookSpells(t, w, 1)
		if e.AutoSpells.rule(spell.ID) != preview {
			t.Fatalf("another rule changed the trigger for %d", spell.ID)
		}
	}
}

func TestAutoSpellDefendRespectsTheBook(t *testing.T) {
	for _, second := range []bool{false, true} {
		w, heal := secondHealWorld(t, second)
		w.SetRules(w.Rules().WithPartyTactics())
		w.entities[0].Owner, w.entities[1].Owner = SelfSlot, SelfSlot
		w.entities[0].HealthRegenPeriod = 100
		w.ImportAutoHealing(SelfSlot, 0)
		r := AutoSpellRule{Enabled: true, Priority: 1, Reserve: uint16(w.entities[1].Mana), EmergencyHP: 50}
		w.applyCommands([]Command{ConfigureAutocast(2, SpellID(heal), r)}, nil)
		if w.escortHeal(1, 0) || w.autoCastOrdered(1) {
			t.Fatal("defender spent the reserve")
		}
		r.Reserve = 0
		w.applyCommands([]Command{ConfigureAutocast(2, SpellID(heal), r)}, nil)
		if !w.autoCastOrdered(1) || w.bookCasts[0].Target != 1 || uint32(w.bookCasts[0].Spell) != heal {
			t.Fatal("affordable configured heal did not reach the charge")
		}
	}
}

func TestAutoSpellBookSpansAllSlots(t *testing.T) {
	var spells []SpellRule
	for id := uint16(1); id <= BookIDs; id++ {
		spell := hlArrow()
		spell.ID, spell.Arm = id, ArmNone
		spells = append(spells, spell)
	}
	w := hlWorld(t, 3, Relations{}, spells, acCaster(1, 2, 2, 50, bookIDMask, 0))
	for id := uint16(BookIDs); id > 0; id-- {
		enableBookSpells(t, w, id)
	}
	order := w.autoCastOrder(0)
	if len(order) != BookIDs {
		t.Fatalf("enabled %d out of %d", len(order), BookIDs)
	}
	for i, spell := range order {
		if int(spell.ID) != i+1 {
			t.Fatal("equal priorities depend on activation order")
		}
	}
}

func TestBookTacticsRequireTheMod(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		arrow, bolt, teleport := hlArrow(), hlArrow(), SpellRule{ID: 26, Defensive: true}
		bolt.ID = 13
		if second {
			bolt.ID, teleport.ID = 10, 23
			arrow, bolt, teleport = secondRow(arrow), secondRow(bolt), secondRow(teleport)
		}
		caster := acCaster(1, 2, 2, 50, acsMask(1, bolt.ID), 1)
		caster.Owner = SelfSlot
		w := inGame(t, hlWorld(t, 19, acEnemies(t), []SpellRule{arrow, bolt}, caster, acsUnit(2, 2, 4, 100)), second)
		w.SeatHuman(SelfSlot)
		edit := ConfigureAutocast(1, SpellID(bolt.ID), AutoSpellRule{Enabled: true, Priority: 6})
		set := ConfigureTactic(1, 0, 14, 1)
		before := w.Hash()
		w.applyCommands([]Command{edit, set}, nil)
		if w.Hash() != before || w.CastsUnbidden(teleport) || !w.CastsUnbidden(arrow) {
			t.Fatal("vanilla accepted an extended book command or changed spell eligibility")
		}
		w.SetRules(w.Rules().WithPartyTactics())
		w.applyCommands([]Command{ConfigureAutocast(1, 1, AutoSpellRule{Enabled: true, Priority: 1, Reserve: 500}), edit, set}, nil)
		e := &w.entities[0]
		if !w.CastsUnbidden(teleport) || !w.usesTactics(e) || e.AutoSpell != 1 || !e.AutoSpells.rule(bolt.ID).Enabled || e.Tactics.Mage.PreserveHiding == 0 {
			t.Fatal("missing extended book choices with the mod")
		}
		var cold World
		if err := cold.UnmarshalBinary(nstForm(t, w)); err != nil {
			t.Fatal(err)
		}
		c := &cold.entities[0]
		if cold.usesTactics(c) || c.AutoSpells != e.AutoSpells || c.Tactics != e.Tactics {
			t.Fatal("a restored book must keep inactive settings without enabling them")
		}
		if !cold.autoCastOrdered(0) || len(cold.bookCasts) != 1 || cold.bookCasts[0].Spell != 1 || cold.bookCasts[0].Target != 2 {
			t.Fatalf("the ordinary spell inherited the reserve or the second mark: %+v", cold.bookCasts)
		}
		if !w.autoCastOrdered(0) || len(w.bookCasts) != 1 || w.bookCasts[0].Spell != bolt.ID {
			t.Fatalf("the active book failed to use the second mark: %+v", w.bookCasts)
		}
	})
}
