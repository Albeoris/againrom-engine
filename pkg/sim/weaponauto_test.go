package sim

import "testing"

func weaponChoiceFight(t *testing.T) (*World, [2]WeaponRange) {
	t.Helper()
	w := hlWorld(t, 19, acEnemies(t), []SpellRule{hlArrow()}, acsUnit(1, SelfSlot, 2, 100), acsUnit(2, 2, 5, 100))
	w.SetRules(w.Rules().WithWeaponSets())
	e := &w.entities[0]
	e.MaxMana, e.Mana, e.Humanoid, e.ScanRange = 0, 0, true, 12
	e.HP, e.MaxHP = 100, 100
	e.HasAttackTarget, e.AttackTarget, e.AttackTargetKind = true, 2, AttackTargetUnit
	return w, [2]WeaponRange{{Reach: 1, AttackType: 1}, {Reach: 6, AttackType: 5}}
}

func TestWeaponChoiceDistanceAndPlayerOrder(t *testing.T) {
	w, pair := weaponChoiceFight(t)
	r := WeaponRule{Mode: 1}
	try := func(expected bool) {
		t.Helper()
		if _, change := w.WeaponChoice(1, r, WeaponMemory{}, pair); change != expected {
			t.Fatalf("change=%v, want %v", change, expected)
		}
	}
	before := w.Hash()
	try(true)
	if w.Hash() != before {
		t.Fatal("weapon planning changed the world")
	}
	e := &w.entities[0]
	e.PendingOrder.Kind = PendingRelease
	try(false)
	e.PendingOrder.Kind = PendingNone
	e.AttackPhase = AttackCharging
	try(false)
	e.AttackPhase = AttackRelaxing
	try(true)
	e.AttackPhase = AttackReady
	w.entities[1].X = 3
	try(false)
	r.UsingReserve = true
	try(true)
	w.entities[1].X = 5
	try(false)
	pair[0], pair[1] = pair[1], pair[0]
	try(true)
	r.UsingReserve = false
	pair[0] = pair[1]
	try(false)
	r.Mode = 0
	r.Magic = 1
	r.BelowPercent = 80
	e.HP = 10
	try(false)
}

func TestWeaponChoiceThresholdAndHold(t *testing.T) {
	w, pair := weaponChoiceFight(t)
	r := WeaponRule{Mode: 2, BelowPercent: 40}
	var m WeaponMemory
	for _, step := range []struct {
		hp     int32
		second bool
	}{{40, false}, {39, true}, {40, true}, {49, true}, {50, false}} {
		w.entities[0].HP = step.hp
		var change bool
		m, change = w.WeaponChoice(1, r, m, pair)
		if change {
			r.UsingReserve = !r.UsingReserve
		}
		if r.UsingReserve != step.second {
			t.Fatalf("HP %d selected second=%t", step.hp, r.UsingReserve)
		}
		for range SpellThreatTicks {
			m.Advance()
		}
	}
	w.entities[0].HP = 12
	m.Hold()
	for range 2 * SpellThreatTicks {
		var change bool
		m, change = w.WeaponChoice(1, r, m, pair)
		if change {
			t.Fatal("manual selection lost during combat")
		}
		m.Advance()
	}
	w.entities[0].HasAttackTarget = false
	for range SpellThreatTicks {
		m.Advance()
	}
	w.entities[0].HasAttackTarget = true
	if _, change := w.WeaponChoice(1, r, m, pair); !change {
		t.Fatal("manual override survived the next fight")
	}
}

func TestWeaponChoiceOpponentAndFlyer(t *testing.T) {
	w, pair := weaponChoiceFight(t)
	e, foe := &w.entities[0], &w.entities[1]
	r := WeaponRule{Mode: 1}
	e.HasAttackTarget = false
	foe.HasAttackTarget, foe.AttackTarget, foe.AttackTargetKind = true, 1, AttackTargetUnit
	if _, change := w.WeaponChoice(1, r, WeaponMemory{}, pair); !change {
		t.Fatal("idle fighter ignored a visible attacker")
	}
	e.HasTarget = true
	if _, change := w.WeaponChoice(1, r, WeaponMemory{}, pair); change {
		t.Fatal("fighter interrupted movement")
	}
	e.HasTarget = false
	w.game.blow = secondGameBlow
	foe.X, foe.Domain = 3, DomainAir
	if _, change := w.WeaponChoice(1, r, WeaponMemory{}, pair); !change {
		t.Fatal("melee chosen against a flyer")
	}
}

func TestWeaponChoiceSpellWithoutMage(t *testing.T) {
	w, pair := weaponChoiceFight(t)
	w.entities[0].HasAttackTarget = false
	r := WeaponRule{Mode: 2, Magic: 2}
	arrow := hlArrow()
	arrow.School = 1
	w.deliveries = []spellDelivery{w.pointDelivery(1, 0, arrow, 0)}
	if _, change := w.WeaponChoice(1, r, WeaponMemory{}, pair); !change {
		t.Fatal("visible hostile projectile ignored")
	}
	r.Magic = 5
	if _, change := w.WeaponChoice(1, r, WeaponMemory{}, pair); change {
		t.Fatal("fire projectile triggered earth rule")
	}
	w.deliveries = nil
	obs := &castObs{}
	w.castObservation = obs
	before := w.Hash()
	w.noteSpellThreat(1, 0, arrow)
	w.noteSpellThreat(0, 0, arrow)
	if w.Hash() != before || len(obs.spellThreats) != 1 || obs.spellThreats[0] != (SpellImpact{Target: 1, School: 1}) {
		t.Fatalf("hostile hit changed ward history or failed to report %+v", obs.spellThreats)
	}
	r.Magic = 1
	var m WeaponMemory
	m.Threats[4] = SpellThreatTicks
	if _, change := w.WeaponChoice(1, r, m, pair); !change {
		t.Fatal("any school ignored astral")
	}
	for range SpellThreatTicks {
		m.Advance()
	}
	if _, change := w.WeaponChoice(1, r, m, pair); change {
		t.Fatal("expired impact triggered a switch")
	}
}

func TestWeaponChoiceKeepsBowForAdjacentAirTarget(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w, pair := weaponChoiceFight(t)
		setTestGame(w, second)
		w.entities[1].X, w.entities[1].Domain = 3, DomainAir
		for _, r := range []WeaponRule{{Mode: 1, UsingReserve: true}, {Mode: 2, UsingReserve: true}} {
			if _, change := w.WeaponChoice(1, r, WeaponMemory{}, pair); change {
				t.Fatal("selected sword against a flyer")
			}
			pair[0], pair[1] = pair[1], pair[0]
			r.UsingReserve = false
			r.BelowPercent = 60
			w.entities[0].HP = 50
			if _, change := w.WeaponChoice(1, r, WeaponMemory{}, pair); change {
				t.Fatal("emergency took an unusable weapon")
			}
			pair[0], pair[1] = pair[1], pair[0]
		}
	})
}

func TestWeaponChoiceRequiresWeaponSets(t *testing.T) {
	w, pair := weaponChoiceFight(t)
	w.SetRules(Rules{})
	r := WeaponRule{Mode: 1}
	if memory, change := w.WeaponChoice(1, r, WeaponMemory{}, pair); change || memory != (WeaponMemory{}) {
		t.Fatal("inert weapon settings produced an automatic change")
	}
}
