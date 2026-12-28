package sim

import "testing"

// A cast at another unit or at a cell leaves the caster's invisibility a
// remainder of one tick (MAGIC-CAST-003); a cast at oneself leaves it alone.
func TestCastAtAnotherTargetLeavesInvisibilityOneTick(t *testing.T) {
	for _, second := range []bool{false, true} {
		name := map[bool]string{false: "first", true: "second"}[second]
		mk := func(t *testing.T) (*World, SpellRule) {
			t.Helper()
			hide := SpellRule{ID: 15, Arm: InvisibilitySpellArm(), TargetsUnit: true, Defensive: true, Delivery: 1}
			bolt := SpellRule{ID: 1, ManaCost: 2, MaxRange: 10, TargetsUnit: true, Damaging: true,
				DamageMin: 3, DamageMax: 3, Delivery: 1}
			rows := []SpellRule{bolt, hide}
			if second {
				hide.ID = 12
				rows = []SpellRule{secondRow(bolt), secondRow(hide)}
			}
			caster := effectMage(1, 2, 2, 1<<rows[0].ID)
			caster.AttackCharge = 8
			w := spWorld(t, 1, rows, caster, spEnt(2, 4, 2))
			if second {
				w.rom2, w.game = &rom2ScriptState{}, newGameProfile(ScriptROM2)
			}
			if !w.attachEffect(1, 1, rows[1], EffectInvisible, 1, 30, EffectDuration) || !w.invisible(0) {
				t.Fatal("invisibility did not attach")
			}
			return w, rows[0]
		}
		remaining := func(w *World) (uint16, bool) {
			for _, e := range w.attached {
				if e.Target == 1 && e.Spell == w.hidingSpell() {
					return e.Remaining, true
				}
			}
			return 0, false
		}
		admit := func(w *World, rule SpellRule, c bookCast) {
			c.Caster, c.Spell = 1, rule.ID
			w.bookCasts = []bookCast{c}
			w.admitBookPayment(0, rule)
		}
		t.Run(name+"/unit", func(t *testing.T) {
			w, bolt := mk(t)
			if !w.castSpell(0, 2, uint32(bolt.ID), nil) {
				t.Fatal("cast refused")
			}
			if r, ok := remaining(w); !ok || r != 1 {
				t.Fatalf("remaining=%d present=%v, want 1", r, ok)
			}
			stepEffects(w)
			if _, ok := remaining(w); ok {
				t.Fatal("invisibility survived the next tick")
			}
		})
		t.Run(name+"/admission-unit", func(t *testing.T) {
			w, bolt := mk(t)
			admit(w, bolt, bookCast{Target: 2})
			if r, ok := remaining(w); !ok || r != 1 {
				t.Fatalf("remaining=%d present=%v, want 1", r, ok)
			}
		})
		t.Run(name+"/cell", func(t *testing.T) {
			w, bolt := mk(t)
			admit(w, bolt, bookCast{Target: 1, AtCell: true, X: 5, Y: 5})
			if r, ok := remaining(w); !ok || r != 1 {
				t.Fatalf("remaining=%d present=%v, want 1", r, ok)
			}
			stepEffects(w)
			if _, ok := remaining(w); ok {
				t.Fatal("invisibility survived the next tick")
			}
		})
		t.Run(name+"/self", func(t *testing.T) {
			w, bolt := mk(t)
			admit(w, bolt, bookCast{Target: 1})
			if r, ok := remaining(w); !ok || r != 30 {
				t.Fatalf("remaining=%d present=%v, want unchanged 30", r, ok)
			}
		})
	}
}

func hideMage(t *testing.T, w *World) {
	t.Helper()
	if w.hidingSpell() == ArmNone || !w.attachEffect(1, 2, SpellRule{ID: w.hidingSpell()}, EffectInvisible, 1, 60, EffectDuration) || !w.invisible(0) {
		t.Fatal("missing invisibility")
	}
}

func TestTacticalHidingKeepsTheCasterOutOfCombat(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, protect := range []bool{false, true} {
			w, _ := staffDuel(t, second, 8)
			enableBookSpells(t, w, 1)
			if protect {
				w.applyCommands([]Command{ConfigureTactic(1, 0, 14, 1)}, nil)
			}
			hideMage(t, w)
			if _, _, began := acsFirst(w); began == protect {
				t.Fatalf("preserve %t, automatic attack %t", protect, began)
			}
			if protect {
				Step(w, []Command{Attack(1, 2)})
				for range 40 {
					Step(w, nil)
					if !w.invisible(0) {
						break
					}
				}
				if w.invisible(0) || w.entities[0].CastHistory.LastSpell != 1 {
					t.Fatal("explicit attack failed to use the armed spell")
				}
			}
		}
	})
}

func TestTacticalHidingAllowsOnlySafeSupport(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, marked := range []bool{false, true} {
			w := inGame(t, acsWorld(t, Relations{}, AutoCastMaximum|AutoCastOwn, acsMask(6), 0, acsUnit(2, SelfSlot, 4, 1)), second)
			w.SetRules(w.Rules().WithPartyTactics())
			w.SeatHuman(SelfSlot)
			w.applyCommands([]Command{ConfigureTactic(1, 0, 14, 1)}, nil)
			if marked {
				enableBookSpells(t, w, 6)
			}
			hideMage(t, w)
			if _, _, started := acsFirst(w); started || w.idleHealArm(0) || w.escortHeal(0, 1) {
				t.Fatal("attempted an automatic heal on another unit")
			}
			w.entities[0].HP, w.entities[0].HealthRegenPeriod = 22, 100
			if spell, patient, started := acsFirst(w); !started || spell != 6 || patient != 1 {
				t.Fatalf("marked %t, selected %d on %d instead of self heal", marked, spell, patient)
			}
			for range 24 {
				if stepBooks(w, nil)[1] {
					break
				}
			}
			if !w.invisible(0) || w.entities[0].HP <= 22 || w.entities[1].HP > 1 {
				t.Fatalf("marked %t invisible %t hp %d ally %d", marked, w.invisible(0), w.entities[0].HP, w.entities[1].HP)
			}
		}
	})
}

func TestTacticalHidingChecksCellCastsAndExpiry(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w := inGame(t, escapeBattle(t, escapeEnemy(2, 6, 7, 45)), second)
		w.SeatHuman(2)
		w.applyCommands([]Command{ConfigureTactic(1, 0, 14, 1)}, nil)
		hideMage(t, w)
		w.stepAutoCast(0, false)
		if len(w.bookCasts) != 0 {
			t.Fatal("automatic Teleport broke hiding")
		}
		w.endHidingNextUpdate(1)
		stepEffects(w)
		if spell, _, started := acsFirst(w); !started || spell != 26 {
			t.Fatalf("automatic Teleport did not resume, hidden %t spell %d", w.invisible(0), spell)
		}
	})
}

func TestTacticalHidingEscapesAnAttacker(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, tc := range []struct {
			name                      string
			distance, reach, detector uint8
			victim                    EntityID
			damage                    int32
			reserve                   uint16
			field, invisible, want    bool
		}{
			{name: "melee", distance: 1, reach: 1, detector: 1, victim: 1, damage: 30, want: true},
			{name: "archer", distance: 3, reach: 4, detector: 3, victim: 1, damage: 45, want: true},
			{name: "lost sight", distance: 3, reach: 4, detector: 2, victim: 1, damage: 45},
			{name: "other victim", distance: 1, reach: 1, detector: 1, victim: 3, damage: 45},
			{name: "not yet in reach", distance: 2, reach: 1, detector: 2, victim: 1, damage: 45},
			{name: "below threshold", distance: 1, reach: 1, detector: 1, victim: 1, damage: 29},
			{name: "reserve", distance: 1, reach: 1, detector: 1, victim: 1, damage: 45, reserve: 141},
			{name: "unseen", distance: 1, reach: 1, detector: 1, victim: 1, damage: 45, invisible: true},
			{name: "fire alone", distance: 1, reach: 1, detector: 1, field: true},
			{name: "no safer landing", distance: 1, reach: 30, detector: 1, victim: 1, damage: 45},
		} {
			t.Run(tc.name, func(t *testing.T) {
				enemy := escapeEnemy(2, 7-int32(tc.distance), 7, tc.damage)
				enemy.Reach, enemy.ScanRange, enemy.SeeInvisible = tc.reach, 9, tc.detector
				guard := spEnt(3, 9, 7)
				guard.Owner, guard.Humanoid = SelfSlot, true
				w := inGame(t, escapeBattle(t, enemy, guard), second)
				w.SeatHuman(2)
				c, e := &w.entities[0], &w.entities[1]
				c.Tactics.Mage.PreserveHiding = 1
				c.AutoSpells[25].Reserve = tc.reserve
				hideMage(t, w)
				if tc.invisible && !w.attachEffect(2, 2, SpellRule{ID: w.hidingSpell()}, EffectInvisible, 1, 60, EffectDuration) {
					t.Fatal("could not hide attacker")
				}
				if tc.field {
					w.effects = []cellEffect{{Key: cellKey(7, 7), Spell: 3, Mode: areaModeCloud, Remaining: 64, Cells: []uint16{cellKey(7, 7)}}}
				}
				if tc.victim != 0 {
					e.AttackPhase, e.HasAttackTarget, e.AttackTargetKind, e.AttackTarget = AttackCharging, true, AttackTargetUnit, tc.victim
				}
				w.stepAutoCast(0, false)
				if got := w.chargingEscape(0) != nil; got != tc.want {
					t.Fatalf("escape %t, want %t", got, tc.want)
				}
				if !tc.want && (!w.invisible(0) || c.Mana != 200) {
					t.Fatal("needlessly broke hiding")
				}
			})
		}
	})
}

func TestTacticalHidingEscapesThroughWindup(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, paid := range []bool{false, true} {
			enemy := escapeEnemy(2, 6, 7, 40)
			enemy.ScanRange, enemy.SeeInvisible, enemy.AttackCharge, enemy.AttackRelax = 8, 1, 2, 4
			guard := spEnt(3, 9, 7)
			guard.Owner, guard.Humanoid = SelfSlot, true
			w := inGame(t, escapeBattle(t, enemy, guard), second)
			w.SeatHuman(2)
			c := &w.entities[0]
			c.Tactics.Mage.PreserveHiding = 1
			hideMage(t, w)
			if paid {
				for i := range w.spells {
					if w.spells[i].runsArm(teleportArm) {
						w.spells[i].Delivery = 1
					}
				}
			}
			Step(w, []Command{Attack(2, 1)})
			jump := waitForEscape(t, w)
			Step(w, nil)
			if jump.ToX <= guard.X || paid && w.invisible(0) || c.Mana != 140 || !c.HasEscortTarget || c.EscortTarget != guard.ID {
				t.Fatalf("paid %t: escape %+v, hidden %t, mana %d, escort %d", paid, jump, w.invisible(0), c.Mana, c.EscortTarget)
			}
		}
	})
}

func TestTacticalHidingCancelsAnUnpaidEscape(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		enemy := escapeEnemy(2, 6, 7, 45)
		enemy.ScanRange, enemy.SeeInvisible = 8, 1
		w := inGame(t, escapeBattle(t, enemy), second)
		w.SeatHuman(2)
		c, e := &w.entities[0], &w.entities[1]
		c.Tactics.Mage.PreserveHiding = 1
		hideMage(t, w)
		e.AttackPhase, e.HasAttackTarget, e.AttackTargetKind, e.AttackTarget = AttackCharging, true, AttackTargetUnit, c.ID
		if !w.autoCastOrdered(0) || w.chargingEscape(0) == nil {
			t.Fatal("expected a defensive Teleport")
		}
		e.clearAttack()
		if _, refusal := w.releaseBookAim(0, *w.chargingEscape(0)); refusal == "" {
			t.Fatal("an idle enemy caused a jump at release")
		}
		stepBooks(w, nil)
		if !w.invisible(0) || c.Mana != 200 || w.chargingEscape(0) != nil {
			t.Fatal("did not cancel the escape when the attack stopped")
		}
	})
}

func TestTacticalHidingCoversWindupAndManualCast(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, mode := range []string{"manual", "unpaid", "paid"} {
			manual := mode == "manual"
			arrow := hlArrow()
			if mode == "paid" {
				arrow.Delivery = 1
			}
			mage := spMage(1, 2, 2, 30, 60, 60, acsMask(1))
			mage.Owner, mage.Humanoid, mage.Facing, mage.AttackCharge = SelfSlot, true, 64, 10
			w := spellPowerGameWorld(t, second, 1, []SpellRule{arrow, hidingRule(second)}, acEnemies(t), nil, mage, acsUnit(2, 2, 5, 100))
			w.SetRules(w.Rules().WithPartyTactics())
			w.SeatHuman(SelfSlot)
			w.applyCommands([]Command{ConfigureTactic(1, 0, 14, 1)}, nil)
			if manual {
				hideMage(t, w)
				Step(w, []Command{Cast(1, 2, 1)})
			} else {
				enableBookSpells(t, w, 1)
				if _, _, started := acsFirst(w); !started {
					t.Fatal("no automatic wind-up")
				}
				if mode == "paid" && !w.bookCasts[0].Paid {
					t.Fatal("expected prepaid attack")
				}
				hideMage(t, w)
				var back World
				back.SetRules(w.Rules())
				if err := back.UnmarshalBinary(nstForm(t, w)); err != nil || back.Hash() != w.Hash() {
					t.Fatal(mode, "hidden cast failed to round trip", err)
				}
				back.SeatHuman(SelfSlot)
				if !back.preserveHiding(0) || len(back.bookCasts) != 1 || !back.bookCasts[0].Unbidden {
					t.Fatalf("%s, lost hidden cast, spell %d, effects %+v, cast %+v", mode, back.hidingSpell(), back.attached, back.bookCasts)
				}
				w = &back
			}
			for range 30 {
				Step(w, nil)
			}
			if w.invisible(0) == manual || (w.entities[1].HP < 100) != manual {
				t.Fatalf("%s, hidden %t, target HP %d", mode, w.invisible(0), w.entities[1].HP)
			}
		}
	})
}

func TestTacticalHidingCancelsAHealApproach(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w, _ := secondHealWorld(t, second)
		w.SetRules(w.Rules().WithPartyTactics())
		w.SeatHuman(2)
		c := &w.entities[1]
		c.X, c.Y, c.Mana, c.MaxMana = 32, 30, 100, 100
		c.Tactics.Mage.PreserveHiding = 1
		if !w.escortHeal(1, 0) || !w.orderStateAt(1).approaching() {
			t.Fatal("missing approach to the wounded escort target")
		}
		if !w.attachEffect(c.ID, 1, SpellRule{ID: w.hidingSpell()}, EffectInvisible, 1, 60, EffectDuration) {
			t.Fatal("failed to hide defender")
		}
		stepBooks(w, nil)
		if len(w.bookCasts) != 0 || !w.invisible(1) || c.HasTarget || !c.HasEscortTarget || c.EscortTarget != 1 || c.Mana != 100 {
			t.Fatal("expected a hidden defender without a pending heal")
		}
	})
}

func hidingParty(t *testing.T, second bool, scope, danger uint8, enemies ...Entity) (*World, SpellRule) {
	t.Helper()
	hide := hidingRule(second)
	hide.MaxRange, hide.SpellDuration, hide.EffectDuration, hide.ManaCost = 8, 60, 60, 5
	c := spMage(1, 4, 5, 40, 200, 200, acsMask(hide.ID, 1))
	a := spEnt(2, 6, 5)
	m := spMage(3, 10, 5, 40, 200, 200, acsMask(hide.ID))
	c.Owner, a.Owner, m.Owner = SelfSlot, SelfSlot, SelfSlot
	c.Humanoid, a.Humanoid, m.Humanoid = true, true, true
	w := spellPowerGameWorld(t, second, 1, []SpellRule{hlArrow(), hide}, acEnemies(t), nil, append([]Entity{c, a, m}, enemies...)...)
	w.SeatHuman(SelfSlot)
	w.SeatHuman(2)
	enableBookSpells(t, w, hide.ID)
	w.applyCommands([]Command{ConfigureTactic(1, SpellID(hide.ID), 7, scope), ConfigureTactic(1, SpellID(hide.ID), 8, danger)}, nil)
	return w, hide
}

func TestTacticalHidingRecipients(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, tc := range []struct {
			scope uint8
			want  EntityID
		}{{0, 2}, {1, 0}, {2, 3}} {
			w, hide := hidingParty(t, second, tc.scope, 0)
			if id, ok := w.autoCastTarget(0, hide); !ok || id != 1 {
				t.Fatalf("scope %d did not include caster, target %d", tc.scope, id)
			}
			hideMage(t, w)
			if _, id, ok := acsFirst(w); ok != (tc.want != 0) || id != tc.want {
				t.Fatalf("scope %d, target %d want %d", tc.scope, id, tc.want)
			}
		}
	})
}

func TestTacticalHidingDanger(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, tc := range []struct {
			name              string
			scope, limit      uint8
			hp, damage, other int32
			want              EntityID
		}{
			{"safe", 0, 0, 100, 0, 0, 0},
			{"below", 0, 0, 100, 29, 0, 0},
			{"threshold", 0, 0, 100, 30, 0, 2},
			{"current health", 0, 0, 50, 15, 0, 2},
			{"custom limit", 0, 31, 100, 30, 0, 0},
			{"self only", 1, 0, 100, 50, 60, 0},
			{"mages only", 2, 0, 100, 80, 31, 3},
			{"greater share", 0, 0, 50, 20, 32, 2},
			{"farther", 0, 0, 100, 40, 55, 3},
			{"equal share", 0, 0, 50, 20, 40, 2},
		} {
			t.Run(tc.name, func(t *testing.T) {
				w, hide := hidingParty(t, second, tc.scope, 1, escapeEnemy(4, 6, 6, tc.damage), escapeEnemy(5, 10, 6, tc.other))
				w.entities[1].HP = tc.hp
				w.entities[0].AutoSpells[hide.ID-1].EmergencyHP = tc.limit
				if id, ok := w.autoCastTarget(0, hide); ok != (tc.want != 0) || id != tc.want {
					t.Fatalf("direct target %d want %d", id, tc.want)
				}
				if spell, id, ok := acsFirst(w); ok != (tc.want != 0) || id != tc.want || ok && spell != hide.ID {
					t.Fatalf("automatic spell %d target %d want %d", spell, id, tc.want)
				}
			})
		}
	})
}

func TestTacticalHidingDangerSelectsByPatient(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w, hide := hidingParty(t, second, 0, 1, escapeEnemy(4, 6, 6, 40), escapeEnemy(5, 10, 6, 40))
		c, fighter, ally := &w.entities[0], &w.entities[1], &w.entities[2]
		fighter.Absorption = 11
		if id, ok := w.autoCastTarget(0, hide); !ok || id != 3 {
			t.Fatalf("ignored the fighter's armour, chose %d", id)
		}
		fighter.Absorption, ally.HP = 0, 99
		arm := c.AutoSpells[hide.ID-1]
		w.applyCommands([]Command{ConfigureAutocast(3, SpellID(hide.ID), arm), ConfigureTactic(3, SpellID(hide.ID), 8, 1), ConfigureTactic(1, SpellID(hide.ID), 5, 1)}, nil)
		_, options := w.tacticalChoices(0, w.autoCastOrder(0), -1)
		if len(options) != 1 || options[0].priority != 2 || options[0].reason != CastThreat {
			t.Fatalf("missing urgent protection, choices %v", options)
		}
		if _, id, ok := acsFirst(w); !ok || id != 3 {
			t.Fatalf("first cast should protect the mage at greater risk, got %d", id)
		}
		if !w.autoCastOrdered(2) || len(w.bookCasts) != 2 || w.bookCasts[1].Target != 2 {
			t.Fatalf("second cast should protect the uncovered fighter, got %v", w.bookCasts)
		}
	})
}

func TestTacticalHidingDangerUsesVisibleThreats(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w, hide := hidingParty(t, second, 0, 1, escapeEnemy(4, 6, 6, 999))
		foe := &w.entities[3]
		foe.Owner = 3
		w.relations.Set(SelfSlot, 3, relationHostile)
		if _, ok := w.autoCastTarget(0, hide); ok {
			t.Fatal("used unknown damage")
		}
		w.entities[1].HP = 50
		if id, ok := w.autoCastTarget(0, hide); !ok || id != 2 {
			t.Fatal("ignored visible contact on a wounded ally")
		}
		if !w.attachEffect(4, 4, hide, EffectInvisible, 1, 60, EffectDuration) {
			t.Fatal("failed to hide the attacker")
		}
		if _, ok := w.autoCastTarget(0, hide); ok {
			t.Fatal("reacted to an invisible attacker")
		}
	})
}

func TestTacticalHidingDangerRespectsBookAndManualOrders(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w, hide := hidingParty(t, second, 1, 1, escapeEnemy(4, 4, 6, 45))
		spell := SpellID(hide.ID)
		w.entities[0].AutoSpells[hide.ID-1].Reserve = 200
		if _, _, began := acsFirst(w); began {
			t.Fatal("danger bypassed reserve")
		}
		w.applyCommands([]Command{Autocast(1, spell)}, nil)
		if w.inheritsAutoSpell(0, hide.ID) {
			t.Fatal("idle support can bypass configured single selection")
		}
		if id, ok := w.autoCastTarget(0, hide); !ok || id != 1 {
			t.Fatal("ignored threat to caster")
		}
		w.entities[3].X = 6
		if _, _, began := acsFirst(w); began {
			t.Fatal("automatic cast on endangered fighter in self-only mode")
		}
		Step(w, []Command{Cast(1, 3, spell)})
		for tick := 0; tick < 24 && !w.invisible(2); tick++ {
			Step(w, nil)
		}
		if !w.invisible(2) {
			t.Fatalf("manual cast on safe ally was refused, mana %d casts %v", w.entities[0].Mana, w.bookCasts)
		}
	})
}

func TestTacticalHidingDangerAimedShotAndArea(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		archer := escapeEnemy(4, 8, 8, 50)
		archer.Reach, archer.AttackPhase, archer.HasAttackTarget = 8, AttackCharging, true
		archer.AttackTargetKind, archer.AttackTarget = AttackTargetUnit, 3
		w, hide := hidingParty(t, second, 0, 1, archer)
		if id, ok := w.autoCastTarget(0, hide); !ok || id != 3 {
			t.Fatalf("missed shot aimed at mage, chose %d", id)
		}
		w.entities[3].AttackPhase = AttackReady
		if id, ok := w.autoCastTarget(0, hide); !ok || id != 3 {
			t.Fatal("ignored the next shot between attacks")
		}
		w.entities[3].clearActiveAttack()
		w.entities[1].HP = 50
		w.deliveries = []spellDelivery{{HasCaster: true, Caster: 4, FromX: 8, FromY: 8, X: 6, Y: 5, AtCell: true, Rule: areaBall(), Remaining: 20}}
		if id, ok := w.autoCastTarget(0, hide); ok {
			t.Fatalf("hiding cannot dodge an area impact, chose %d", id)
		}
		w.entities[1].Protection[0] = 100
		if id, ok := w.autoCastTarget(0, hide); ok {
			t.Fatalf("ignored immunity, chose %d", id)
		}
	})
}

func TestTacticalHidingRequiresBreakingSight(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, tc := range []struct {
			name                       string
			y                          int32
			detector                   uint8
			shot, moving, always, want bool
		}{
			{name: "melee", y: 6, detector: 1},
			{name: "always in contact", y: 6, detector: 1, always: true},
			{name: "outside detection", y: 9, detector: 3, shot: true, want: true},
			{name: "archer detects at boundary", y: 9, detector: 4, shot: true},
			{name: "idle at distance", y: 9, detector: 1},
			{name: "approaching", y: 9, detector: 1, moving: true, want: true},
			{name: "too late at release", y: 7, detector: 1, moving: true},
			{name: "sees through spell at release", y: 9, detector: 3, moving: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				enemy := escapeEnemy(4, 4, tc.y, 45)
				enemy.SeeInvisible = tc.detector
				w, hide := hidingParty(t, second, 1, 1, enemy)
				e := &w.entities[3]
				if tc.always {
					w.entities[0].Tactics.Spells[hide.ID-1].HidingDanger = 0
				}
				if tc.shot || tc.moving {
					e.HasAttackTarget, e.AttackTargetKind, e.AttackTarget = true, AttackTargetUnit, 1
				}
				if tc.shot {
					e.Reach, e.AttackPhase = 6, AttackCharging
				}
				if tc.moving {
					e.Transit, e.TransitTotal = 6, 8
					e.Stride = NativeStride{Present: true, FromX: 4, FromY: tc.y, ToX: 4, ToY: tc.y - 1, StepY: -32, Rate: 32}
				}
				before := w.Hash()
				if id, ok := w.autoCastTarget(0, hide); ok != tc.want || ok && id != 1 || before != w.Hash() {
					t.Fatalf("automatic target %d present %t, want %t", id, ok, tc.want)
				}
				if _, _, began := acsFirst(w); began != tc.want {
					t.Fatalf("cast started %t, want %t", began, tc.want)
				}
			})
		}
	})
}

func TestTacticalHidingKeepsTheGroupBeforeSelf(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w, hide := hidingParty(t, second, 0, 0)
		w.applyCommands([]Command{ConfigureTactic(1, 0, 14, 1)}, nil)
		for _, id := range []EntityID{2, 3, 1} {
			if got, ok := w.autoCastTarget(0, hide); !ok || got != id {
				t.Fatalf("selected %d, want %d", got, id)
			}
			if !w.attachEffect(id, 1, hide, EffectInvisible, 1, 60, EffectDuration) {
				t.Fatal("effect refused")
			}
		}
		if _, ok := w.autoCastTarget(0, hide); ok {
			t.Fatal("broke hiding for a duplicate cast")
		}
	})
}

func TestTacticalHidingRespectsAttackOrders(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w, hide := hidingParty(t, second, 0, 0, escapeEnemy(4, 6, 9, 45))
		w.applyCommands([]Command{ConfigureTactic(1, 0, 14, 1), Attack(2, 4)}, nil)
		if !w.holdsOrderedVictim(w.entities[1]) {
			t.Fatal("missing explicit attack")
		}
		if id, ok := w.autoCastTarget(0, hide); !ok || id != 3 {
			t.Fatalf("should skip the fighter with an order, selected %d", id)
		}
	})
}

func TestTacticalHidingRechecksDetectionOnRelease(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, manual := range []bool{false, true} {
			w, hide := hidingParty(t, second, 1, 0, escapeEnemy(4, 4, 9, 45))
			if manual {
				if !w.castOrder(0, Cast(1, 1, SpellID(hide.ID))) {
					t.Fatal("manual cast did not start")
				}
			} else if !w.autoCastOrdered(0) {
				t.Fatal("automatic cast did not start")
			}
			w.entities[3].SeeInvisible = 4
			if _, refusal := w.releaseBookAim(0, w.bookCasts[0]); (refusal == "") != manual {
				t.Fatalf("manual %t, release refusal %q", manual, refusal)
			}
		}
	})
}

func TestTacticalHidingAndTeleport(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, mode := range []string{"contact", "archer", "detector", "fixed jump", "mixed"} {
			t.Run(mode, func(t *testing.T) {
				e := escapeEnemy(4, 4, 9, 45)
				e.SeeInvisible, e.Reach, e.AttackPhase, e.HasAttackTarget, e.AttackTarget = 1, 4, AttackCharging, true, 1
				e.AttackTargetKind = AttackTargetUnit
				if mode == "contact" {
					e.Y, e.Reach = 6, 1
				}
				if mode == "detector" {
					e.SeeInvisible = 4
				}
				w, hide := hidingParty(t, second, 1, 1, e)
				if mode == "mixed" {
					w.deliveries = []spellDelivery{{HasCaster: true, Caster: 4, FromX: 4, FromY: 9, X: 4, Y: 5, AtCell: true, Rule: areaBall(), Remaining: 20}}
				}
				jump := SpellRule{ID: 26, School: 5, ManaCost: 60, MaxRange: 6, Defensive: true}
				if second {
					jump.ID = 23
					jump = secondRow(jump)
				}
				w.spells = append(w.spells, jump)
				c := &w.entities[0]
				c.KnownSpells |= acsMask(jump.ID)
				enableBookSpells(t, w, jump.ID)
				if mode != "fixed jump" {
					c.Tactics.Spells[jump.ID-1].Priority = 1
				}
				c.Tactics.Spells[hide.ID-1].Priority = 1
				want := jump.ID
				if mode == "archer" {
					want = hide.ID
				}
				if id, _, ok := acsFirst(w); !ok || id != want {
					t.Fatalf("chose %d, want %d", id, want)
				}
			})
		}
	})
}

func TestTacticalHidingBreaksPursuit(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, radius := range []uint8{1, 8} {
			pursuer := escapeEnemy(4, 4, 11, 45)
			pursuer.SeeInvisible, pursuer.ScanRange, pursuer.Speed, pursuer.Facing = radius, 10, 21, 0
			pursuer.AlwaysHits, pursuer.AttackCharge, pursuer.AttackRelax = true, 4, 3
			w, hide := hidingParty(t, second, 1, 1, pursuer)
			c, foe := &w.entities[0], &w.entities[3]
			wakeGroups(w)
			Step(w, []Command{ConfigureTactic(1, 0, 14, 1), Attack(4, 1)})
			approached, lost := false, false
			for range 100 {
				Step(w, nil)
				if foe.HasAttackTarget && foe.AttackTarget == c.ID && foe.Y < 11 {
					approached = true
				}
				if w.invisible(0) && (!foe.HasAttackTarget || foe.AttackTarget != c.ID) {
					lost = true
					break
				}
				if c.HP < c.MaxHP {
					break
				}
			}
			if !approached || radius == 1 && (!lost || c.HP != c.MaxHP) || radius == 8 && (lost || c.HP == c.MaxHP || c.CastHistory.LastSpell == hide.ID) {
				t.Fatalf("detector %d approached %t lost %t, position (%d,%d), HP %d, last cast %d mana %d", radius, approached, lost, foe.X, foe.Y, c.HP, c.CastHistory.LastSpell, c.Mana)
			}
		}
	})
}

func TestTacticalHidingCoversAnAllyChargingAnAutomaticCast(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w, hide := hidingParty(t, second, 0, 0, escapeEnemy(4, 4, 9, 45))
		w.applyCommands([]Command{ConfigureAutocast(1, SpellID(hide.ID), AutoSpellRule{}), ConfigureTactic(3, 0, 14, 1)}, nil)
		enableBookSpells(t, w, 1)
		w.entities[0].AttackCharge = 20
		if !w.castOrder(2, Cast(3, 1, SpellID(hide.ID))) || !w.autoCastOrdered(0) {
			t.Fatal("expected allied invisibility and an attack winding up")
		}
		for range 32 {
			Step(w, nil)
		}
		if w.entities[3].HP != 100 || !w.invisible(0) {
			t.Fatalf("the automatic spell broke hiding, hp %d invisible %t", w.entities[3].HP, w.invisible(0))
		}
	})
}
