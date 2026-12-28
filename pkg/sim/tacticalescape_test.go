package sim

import "testing"

func escapeBattle(t *testing.T, enemies ...Entity) *World {
	t.Helper()
	jump := SpellRule{ID: 26, School: 5, ManaCost: 60, MaxRange: 6, Defensive: true}
	fire := SpellRule{ID: 3, School: 1, MaxRange: 7, Area: true, Damaging: true, DamageMin: 20, DamageMax: 20, Radius: 2, AreaDuration: 15, AreaHits: AreaHitsAll, Distribution: distributionWall}
	c := spMage(1, 7, 7, 30, 200, 200, acsMask(26, 6, 1))
	c.Owner, c.Humanoid, c.ScanRange = SelfSlot, true, 10
	w := hlWorld(t, 12, acEnemies(t), []SpellRule{hlArrow(), areaBall(), fire, hlHeal(), hidingRule(false), jump}, append([]Entity{c}, enemies...)...)
	w.SeatHuman(SelfSlot)
	enableBookSpells(t, w, jump.ID)
	return w
}

func escapeEnemy(id EntityID, x, y, damage int32) Entity {
	e := spEnt(id, x, y)
	e.Owner, e.Reach, e.DamageBase = 2, 1, damage
	return e
}

func TestTacticalEscapeFightsFromTheLanding(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, tc := range []struct {
			name                      string
			aggressive, prepaid, area bool
			immune                    bool
			reserve                   uint16
			minimum                   uint8
			wantShot                  bool
		}{
			{name: "default"},
			{name: "attack", aggressive: true, reserve: 137, wantShot: true},
			{name: "paid", aggressive: true, prepaid: true, reserve: 137, wantShot: true},
			{name: "reserve", aggressive: true, reserve: 138},
			{name: "immune", aggressive: true, immune: true},
			{name: "blast", aggressive: true, area: true, wantShot: true},
			{name: "not enough targets", aggressive: true, area: true, minimum: 2},
		} {
			t.Run(tc.name, func(t *testing.T) {
				w := inGame(t, escapeBattle(t, escapeEnemy(2, 6, 7, 45)), second)
				w.SeatHuman(2)
				c := &w.entities[0]
				attack := uint16(1)
				if tc.immune {
					w.entities[1].Protection[0] = 100
				}
				if tc.area {
					attack = 2
					c.KnownSpells |= acsMask(attack)
				}
				for i, spell := range w.spells {
					if spell.ID == attack {
						w.spells[i].MaxRange = 3
					}
					if tc.prepaid && spell.runsArm(teleportArm) {
						w.spells[i].Delivery = 1
					}
				}
				enableBookSpells(t, w, attack)
				c.AutoSpells[attack-1].Reserve = tc.reserve
				c.Tactics.Spells[attack-1].MinTargets = tc.minimum
				setting := c.AutoSpells[25]
				if setting.AggressiveTeleport {
					t.Fatal("new spell mark did not default to safety")
				}
				setting.AggressiveTeleport = tc.aggressive
				before := w.Hash()
				w.applyCommands([]Command{ConfigureAutocast(c.ID, 26, setting)}, nil)
				if (before != w.Hash()) != tc.aggressive || c.AutoSpells[25] != setting {
					t.Fatal("teleport mode missing from order or hash")
				}
				if !w.autoCastOrdered(0) || w.bookCasts[0].Spell != 26 {
					t.Fatal("no escape")
				}
				jump := w.bookCasts[0]
				finishCellCast(w)
				d := edgeDistance(c, &w.entities[1])
				if c.Mana != 140 || c.X != jump.X || c.Y != jump.Y || d <= 1 || (d <= 3) != tc.wantShot {
					t.Fatalf("planned (%d,%d), landed at (%d,%d), enemy distance %d, mana %d", jump.X, jump.Y, c.X, c.Y, d, c.Mana)
				}
				if tc.wantShot {
					for range 64 {
						Step(w, nil)
					}
					if foe := w.entities[1]; foe.HP == foe.MaxHP || c.X != jump.X || c.Y != jump.Y {
						t.Fatalf("no attack from landing, HP %d, mage (%d,%d)", foe.HP, c.X, c.Y)
					}
				}
			})
		}
	})
}

func TestTacticalEscapeThresholdAndReserve(t *testing.T) {
	for _, tc := range []struct {
		name                   string
		hp, damage, absorption int32
		limit                  uint8
		reserve                uint16
		want                   bool
	}{
		{"minor", 100, 29, 0, 30, 0, false},
		{"exact", 100, 30, 0, 30, 0, true},
		{"wounded", 50, 15, 0, 30, 0, true},
		{"armour", 100, 45, 16, 30, 0, false},
		{"custom", 100, 39, 0, 40, 0, false},
		{"zero means default", 100, 29, 0, 0, 0, false},
		{"mana", 100, 100, 0, 30, 141, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := escapeBattle(t, escapeEnemy(2, 6, 7, tc.damage))
			w.SeatHuman(2)
			c := &w.entities[0]
			c.HP, c.Absorption = tc.hp, tc.absorption
			r := &c.AutoSpells[25]
			if r.Priority != 1 || r.EmergencyHP != 30 {
				t.Fatal("wrong book defaults")
			}
			r.EmergencyHP, r.Reserve = tc.limit, tc.reserve
			w.stepAutoCast(0, false)
			if c.AutoSpell != 26 || (len(w.bookCasts) > 0) != tc.want {
				t.Fatalf("selection %d, casts %v", c.AutoSpell, w.bookCasts)
			}
		})
	}
}

func TestTacticalEscapeSeeksCoverAndRechecksLanding(t *testing.T) {
	guard := spEnt(4, 9, 7)
	guard.Owner, guard.Humanoid = SelfSlot, true
	w := escapeBattle(t, escapeEnemy(2, 6, 7, 17), escapeEnemy(3, 6, 8, 15), guard)
	w.SeatHuman(2)
	enableBookSpells(t, w, 1)
	if !w.autoCastOrdered(0) || len(w.bookCasts) != 1 {
		t.Fatal("no escape")
	}
	cast := w.bookCasts[0]
	if !cast.Unbidden || !cast.AtCell || cast.Spell != 26 || cast.X <= guard.X || cast.X > guard.X+3 || cast.Y < 6 || cast.Y > 8 {
		t.Fatalf("expected a landing behind the warrior, got %+v", cast)
	}
	w.entities[3].X, w.entities[3].Y = cast.X, cast.Y
	for range 10 {
		Step(w, nil)
	}
	c := &w.entities[0]
	if c.X == 7 && c.Y == 7 || c.X == cast.X && c.Y == cast.Y || c.Mana != 140 {
		t.Fatalf("did not take a free fallback, position (%d,%d), mana %d", c.X, c.Y, c.Mana)
	}
}

func TestTacticalEscapeRequiresAnImprovement(t *testing.T) {
	archer := escapeEnemy(2, 5, 7, 80)
	archer.Reach, archer.AttackPhase, archer.HasAttackTarget, archer.AttackTarget = 30, AttackCharging, true, 1
	archer.AttackTargetKind = AttackTargetUnit
	w := escapeBattle(t, archer)
	w.SeatHuman(2)
	if w.autoCastOrdered(0) {
		t.Fatal("jump inside the same attack range")
	}
	w.entities[1].Reach = 4
	if !w.autoCastOrdered(0) || edgeDistanceCells(5, 7, 1, w.bookCasts[0].X, w.bookCasts[0].Y, 1) <= 4 {
		t.Fatal("did not leave bow range")
	}
}

func TestTacticalEscapeFixedImpactOnly(t *testing.T) {
	for _, tc := range []struct {
		cell   bool
		delay  uint16
		resist int32
		want   bool
	}{{false, 20, 0, false}, {true, 2, 0, false}, {true, 20, 100, false}, {true, 20, 0, true}} {
		w := escapeBattle(t, escapeEnemy(2, 2, 7, 10))
		c := &w.entities[0]
		c.HP, c.Protection[0] = 50, tc.resist
		rule := areaBall()
		if !tc.cell {
			rule = hlArrow()
			rule.DamageMin, rule.DamageMax = 80, 80
		}
		w.deliveries = []spellDelivery{{HasCaster: true, Caster: 2, FromX: 2, FromY: 7, X: 7, Y: 7, AtCell: tc.cell, Target: 1, TargetKind: AttackTargetUnit, Rule: rule, Remaining: tc.delay}}
		if !w.autoCastOrdered(0) || (w.bookCasts[0].Spell == 26) != tc.want {
			t.Errorf("impact %+v, casts %+v", tc, w.bookCasts)
		}
	}
}

func TestTacticalEscapeSurvivesWindupSave(t *testing.T) {
	w := escapeBattle(t, escapeEnemy(2, 6, 7, 45), escapeEnemy(3, 6, 6, 20))
	w.entities[0].AutoSpells[25].AggressiveTeleport = true
	if !w.autoCastOrdered(0) || w.entities[0].CastHistory.Reason != CastEscape {
		t.Fatal("automatic escape was not recorded")
	}
	var back World
	back.SetRules(w.Rules())
	if err := back.UnmarshalBinary(nstForm(t, w)); err != nil || back.Hash() != w.Hash() {
		t.Fatal("escape lost at restore", err)
	}
	for i := range 16 {
		Step(w, nil)
		Step(&back, nil)
		if back.Hash() != w.Hash() {
			t.Fatalf("escape diverged at tick %d", i)
		}
	}
	c := w.entities[0]
	if c.X == 7 && c.Y == 7 || c.Mana != 140 {
		t.Fatalf("expected one successful jump, got (%d,%d), mana %d", c.X, c.Y, c.Mana)
	}
}

func TestTacticalEscapeAvoidsFieldsAndHonoursImmunity(t *testing.T) {
	for _, resist := range []int32{0, 100} {
		w := escapeBattle(t)
		c := &w.entities[0]
		c.Protection[0] = resist
		w.effects = []cellEffect{{Key: cellKey(7, 7), Spell: 3, Mode: areaModeCloud, Remaining: 64, Cells: []uint16{cellKey(7, 7), cellKey(6, 7), cellKey(8, 7)}}}
		if w.autoCastOrdered(0) != (resist == 0) {
			t.Errorf("resistance %d, casts %v", resist, w.bookCasts)
		} else if resist == 0 {
			f := w.bookCasts[0]
			if f.Y == 7 && f.X >= 6 && f.X <= 8 {
				t.Fatalf("jump into fire %+v", f)
			}
		}
	}
}

func TestTacticalEscapeUnknownContactAndMovement(t *testing.T) {
	w := escapeBattle(t, escapeEnemy(2, 6, 7, 999))
	w.entities[1].Owner = 3
	w.relations.Set(SelfSlot, 3, relationHostile)
	if w.autoCastOrdered(0) {
		t.Fatal("used unknown damage")
	}
	w.entities[0].HP = 45
	w.entities[0].HasTarget = true
	w.stepAutoCast(0, false)
	if len(w.bookCasts) > 0 {
		t.Fatal("escape replaced the ordered walk")
	}
	w.entities[0].HasTarget = false
	w.entities[1].DamageBase = 0
	if !w.autoCastOrdered(0) || w.bookCasts[0].Spell != 26 {
		t.Fatal("ignored unknown contact on a wounded caster")
	}
}
