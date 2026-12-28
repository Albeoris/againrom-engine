package sim

import "testing"

func sacrificeBattle(t *testing.T, known bool, actors ...Entity) *World {
	t.Helper()
	mage := spMage(1, 15, 15, 30, 50, 50, acsMask(4, 6, 1))
	mage.Owner, mage.Humanoid = SelfSlot, true
	rule := SpellRule{ID: 4, School: 1, Area: true, Distribution: distributionStaged, Radius: 2, Delivery: 1, Complication: 30}
	w := spellPowerGameWorld(t, false, 5, []SpellRule{hlArrow(), rule, hlHeal(), hidingRule(false), {ID: 8, School: 2, Area: true, EffectMode: EffectContinuous, EffectKind: EffectHealth}}, acEnemies(t), nil, append([]Entity{mage}, actors...)...)
	w.SeatHuman(SelfSlot)
	if known {
		w.SeatHuman(2)
	}
	enableBookSpells(t, w, rule.ID)
	return w
}

func TestTacticalSacrificeFinishesBothRings(t *testing.T) {
	a, b := spEnt(2, 15, 16), spEnt(3, 17, 16)
	a.Owner, b.Owner = 2, 2
	w := sacrificeBattle(t, true, a, b)
	before := w.Hash()
	if _, choices := w.tacticalChoices(0, w.autoCastOrder(0), -1); len(choices) != 1 || choices[0].target != 1 || choices[0].benefit != 200*damageScale || w.Hash() != before {
		t.Fatalf("unsafe or missing prediction %+v", choices)
	}
	if !w.autoCastOrdered(0) || len(w.bookCasts) != 1 || !w.bookCasts[0].Unbidden || w.bookCasts[0].Target != 1 || w.bookCasts[0].AtCell {
		t.Fatal("expected an automatic self cast")
	}
	for range 24 {
		Step(w, nil)
		if w.entities[2].Dead() {
			break
		}
	}
	c := &w.entities[0]
	if !w.entities[1].Dead() || !w.entities[2].Dead() || c.HP != 1 || c.Mana != 0 || c.CastHistory.LastSpell != 4 {
		t.Fatalf("after the explosion HP %d/%d/%d mana %d history %+v", c.HP, w.entities[1].HP, w.entities[2].HP, c.Mana, c.CastHistory)
	}
}

func TestTacticalSacrificeCertainty(t *testing.T) {
	for _, tc := range []struct {
		name        string
		known, want bool
		change      func(*World, *Entity, *Entity)
	}{
		{"unknown target", false, false, nil},
		{"zero HP would leave it downed", true, false, func(w *World, c, foe *Entity) {
			foe.HP, foe.MaxHP = 150, 150
		}},
		{"minimum kills", true, true, func(w *World, c, foe *Entity) {
			foe.HP, foe.MaxHP = 149, 149
		}},
		{"regen within the blast", true, false, func(w *World, c, foe *Entity) {
			foe.HP, foe.MaxHP, foe.HealthRegenPeriod = 149, 180, 60
		}},
		{"fire resistant", true, false, func(w *World, c, foe *Entity) {
			foe.Protection[0] = 50
		}},
		{"immune", true, false, func(w *World, c, foe *Entity) {
			foe.Protection[0] = 100
		}},
		{"undying", true, false, func(w *World, c, foe *Entity) {
			foe.Undying = true
		}},
		{"moving", true, false, func(w *World, c, foe *Entity) {
			foe.Transit = 2
		}},
		{"between waves", true, false, func(w *World, c, foe *Entity) {
			foe.X, foe.Y = 17, 17
		}},
		{"queued command", true, false, func(w *World, c, foe *Entity) {
			c.PendingOrder = PendingOrder{Kind: PendingActorCast}
		}},
		{"reserve", true, false, func(w *World, c, foe *Entity) {
			c.AutoSpells[3].Reserve = 1
		}},
		{"two required", true, false, func(w *World, c, foe *Entity) {
			c.Tactics.Spells[3].MinTargets = 2
		}},
		{"legacy mark", true, false, func(w *World, c, foe *Entity) {
			c.AutoSpells = AutoSpellSettings{}
		}},
		{"health loss", true, false, func(w *World, c, foe *Entity) {
			c.HealthRegeneration = -120
		}},
		{"quick attack", true, false, func(w *World, c, foe *Entity) {
			foe.AttackCharge = 2
		}},
		{"defeated before attack", true, true, func(w *World, c, foe *Entity) {
			foe.AttackCharge = 60
		}},
		{"spell from a vanished source", true, false, func(w *World, c, foe *Entity) {
			w.deliveries = []spellDelivery{{Target: 1, Rule: hlArrow(), Remaining: 9}}
		}},
		{"health on loan", true, false, func(w *World, c, foe *Entity) {
			w.attached = []ActiveEffect{{Target: 1, Kind: EffectHealth, Magnitude: 10, Remaining: 4}}
		}},
		{"poison", true, false, func(w *World, c, foe *Entity) {
			w.attached = []ActiveEffect{{Target: 1, Spell: 8, Kind: EffectHealth, Mode: EffectContinuous, Magnitude: -30, Remaining: 8}}
		}},
		{"flying bolt", true, false, func(w *World, c, foe *Entity) {
			w.deliveries = []spellDelivery{{HasCaster: true, Caster: 2, Target: 1, Rule: hlArrow(), Remaining: 22}}
		}},
		{"incoming blast", true, false, func(w *World, c, foe *Entity) {
			w.deliveries = []spellDelivery{{HasCaster: true, Caster: 2, AtCell: true, X: 15, Y: 15, Rule: areaBall(), Remaining: 22}}
		}},
		{"own burning area", true, false, func(w *World, c, foe *Entity) {
			w.spells = append(w.spells, SpellRule{ID: 16, School: 1, Area: true, Damaging: true, AreaDuration: 10, Radius: 1})
			w.effects = []cellEffect{{Key: cellKey(15, 15), Spell: 16, Mode: areaModeCloud, Remaining: 5, Cells: []uint16{cellKey(15, 15)}}}
		}},
		{"another ring", true, false, func(w *World, c, foe *Entity) {
			w.effects = []cellEffect{{Key: cellKey(15, 14), Spell: 4, Mode: areaModeRing, Remaining: 5}}
		}},
		{"tower", true, false, func(w *World, c, foe *Entity) {
			w.buildingCasters = []BuildingCaster{{X: 15, Y: 12, Owner: 2, Reach: 4, Spell: 1}}
		}},
		{"loaded hit", true, false, func(w *World, c, foe *Entity) {
			foe.HasAttackTarget, foe.AttackTarget, foe.AttackPhase, foe.AttackCountdown = true, 1, AttackCharging, 2
		}},
		{"damage cap", true, false, func(w *World, c, foe *Entity) {
			c.MaxHP, c.HP = 222, 222
			foe.MaxHP, foe.HP = 256, 256
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := sacrificeBattle(t, tc.known, escapeEnemy(2, 15, 16, 30))
			if tc.change != nil {
				tc.change(w, &w.entities[0], &w.entities[1])
			}
			id, _, ok := acsFirst(w)
			if cast := ok && id == 4; cast != tc.want {
				t.Fatalf("spell %d started %v, want sacrifice %v", id, ok, tc.want)
			}
		})
	}
}

func TestTacticalSacrificeIgnoresHealReserve(t *testing.T) {
	for _, mana := range []int32{50, 5} {
		w := sacrificeBattle(t, true, escapeEnemy(2, 15, 16, 30))
		c := &w.entities[0]
		c.Mana = mana
		enableBookSpells(t, w, hlHeal().ID)
		if mana < hlHeal().ManaCost {
			enableBookSpells(t, w, hlArrow().ID)
		}
		if w.healFloor(c) != int64(hlHeal().ManaCost) {
			t.Fatal("expected a reserve for one Heal")
		}
		if id, _, started := acsFirst(w); !started || id != 4 {
			t.Fatalf("with %d mana, started %v spell %d", mana, started, id)
		}
	}
}

func TestTacticalSacrificeBystanders(t *testing.T) {
	for _, tc := range []struct {
		name   string
		owner  uint32
		x, y   int32
		resist int32
		safety uint8
		want   bool
	}{
		{"second enemy outside", 2, 15, 19, 0, 0, false},
		{"second enemy in corner", 2, 17, 17, 0, 0, false},
		{"second immune", 2, 17, 15, 100, 0, false},
		{"friend in inner ring", SelfSlot, 14, 15, 0, 2, false},
		{"friend in outer ring", SelfSlot, 13, 16, 0, 2, false},
		{"neutral in outer ring", 0, 15, 17, 0, 2, false},
		{"neutral in corner", 0, 17, 17, 0, 0, true},
		{"immune friend", SelfSlot, 14, 15, 100, 0, true},
		{"protected friend under strict rules", SelfSlot, 14, 15, 95, 0, false},
		{"protected friend with allowance", SelfSlot, 14, 15, 95, 2, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := spEnt(3, tc.x, tc.y)
			a.Owner, a.Protection[0] = tc.owner, tc.resist
			w := sacrificeBattle(t, true, escapeEnemy(2, 15, 16, 30), a)
			w.entities[0].Tactics.Mage.Safety = tc.safety
			id, _, ok := acsFirst(w)
			if cast := ok && id == 4; cast != tc.want {
				t.Fatalf("spell %d started %v, want sacrifice %v", id, ok, tc.want)
			}
		})
	}
}

func TestTacticalSacrificeRechecksAndRespectsManualOrders(t *testing.T) {
	for _, manual := range []bool{false, true} {
		a := spEnt(3, 19, 15)
		a.Owner = SelfSlot
		w := sacrificeBattle(t, true, escapeEnemy(2, 15, 16, 30), a)
		if manual {
			if !w.castOrder(0, Cast(1, 1, 4)) {
				t.Fatal("manual cast did not start")
			}
		} else if !w.autoCastOrdered(0) {
			t.Fatal("no automatic cast")
		}
		w.entities[2].X = 16
		if _, refusal := w.releaseBookAim(0, w.bookCasts[0]); (refusal == "") != manual {
			t.Fatalf("friend entered ring, manual %v refusal %q", manual, refusal)
		}
		for range 24 {
			Step(w, nil)
		}
		if spent := w.entities[0].HP == 1 && w.entities[0].Mana == 0; spent != manual {
			t.Fatalf("manual %v, spent both pools %v", manual, spent)
		}
	}
}

func TestTacticalSacrificePriority(t *testing.T) {
	for _, tc := range []struct {
		fixed, safe bool
		want        uint16
	}{{false, true, 1}, {true, true, 4}, {true, false, 1}} {
		e := escapeEnemy(2, 15, 16, 30)
		if !tc.safe {
			e.HP, e.MaxHP = 200, 200
		}
		w := sacrificeBattle(t, true, e)
		enableBookSpells(t, w, 1)
		w.entities[0].Tactics.Spells[0].Priority = 1
		if tc.fixed {
			w.entities[0].AutoSpells[3].Priority = 1
		} else {
			w.entities[0].Tactics.Spells[3].Priority = 1
		}
		if id, _, ok := acsFirst(w); !ok || id != tc.want {
			t.Fatalf("fixed %v, safe %v got %d want %d", tc.fixed, tc.safe, id, tc.want)
		}
	}
}

func TestTacticalSacrificeKeepsHiding(t *testing.T) {
	w := sacrificeBattle(t, true, escapeEnemy(2, 15, 16, 30))
	w.applyCommands([]Command{ConfigureTactic(1, 0, 14, 1)}, nil)
	hideMage(t, w)
	if w.autoCastOrdered(0) || !w.invisible(0) {
		t.Fatal("automatic sacrifice bypassed Stay hidden")
	}
}

func TestTacticalSacrificeOnlyOneCaster(t *testing.T) {
	other := spMage(3, 17, 15, 30, 50, 50, acsMask(4))
	other.Owner, other.Humanoid, other.Protection[0] = SelfSlot, true, 100
	w := sacrificeBattle(t, true, escapeEnemy(2, 16, 15, 30), other)
	w.entities[0].Protection[0] = 100
	w.applyCommands([]Command{ConfigureAutocast(3, 4, AutoSpellRule{Enabled: true, Priority: 1})}, nil)
	if !w.autoCastOrdered(0) || w.autoCastOrdered(2) {
		t.Fatal("expected one sacrifice for a shared target")
	}
}

func TestTacticalSacrificeNewThreatDuringPreparation(t *testing.T) {
	w := sacrificeBattle(t, true, escapeEnemy(2, 15, 16, 30))
	Step(w, nil)
	if len(w.bookCasts) != 1 || !w.orderStateAt(0).charging() {
		t.Fatal("no automatic cast")
	}
	var loaded World
	loaded.SetRules(w.Rules())
	if err := loaded.RestoreSession(nstForm(t, w), w.SessionWords()); err != nil {
		t.Fatal(err)
	}
	for _, game := range []*World{w, &loaded} {
		if !game.bookCasts[0].Unbidden {
			t.Fatal("lost the automatic cast flag")
		}
		if _, refusal := game.releaseBookAim(0, game.bookCasts[0]); refusal != "" {
			t.Fatal(refusal)
		}
		game.entities[0].setCurrentHealth(50)
		if _, refusal := game.releaseBookAim(0, game.bookCasts[0]); refusal == "" {
			t.Fatal("caster lost HP but the damage forecast was not updated")
		}
	}
}
