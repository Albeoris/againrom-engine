package sim

import "testing"

func hasteMarch(t *testing.T, second bool, onMove uint8) (*World, SpellRule) {
	t.Helper()
	r := SpellRule{ID: [2]uint16{24, 21}[boolAnswer(second)], School: 4, ManaCost: 4, MaxRange: 6, TargetsUnit: true, Defensive: true, SpellDuration: 4, EffectKind: EffectSpeed, EffectMode: EffectDuration, EffectMagnitude: 6}
	heal := gameHealRule(second)
	c := spMage(1, 3, 10, 30, 200, 200, acsMask(r.ID, heal.ID))
	c.Owner, c.Humanoid, c.Speed, c.HP, c.HealthRegenPeriod = SelfSlot, true, 12, 20, 200
	c.AttackRelax = 5
	w := spellPowerGameWorld(t, second, 5, []SpellRule{r, heal}, Relations{}, nil, c)
	w.SeatHuman(SelfSlot)
	enableBookSpells(t, w, heal.ID, r.ID)
	w.applyCommands([]Command{ConfigureTactic(1, SpellID(r.ID), 9, onMove)}, nil)
	return w, r
}

func TestTacticalCastOnMove(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		to := CellPoint{21, 10}
		for _, order := range []Command{MoveTo(1, to), GroupMoveTo(1, to, 1), GroupSwarmTo(1, to, 1)} {
			for _, enabled := range []uint8{0, 1} {
				w, haste := hasteMarch(t, second, enabled)
				Step(w, []Command{order})
				c := &w.entities[0]
				var last uint32
				var previous cell
				var faster bool
				for steps := 0; steps < 1000 && (c.X != to.X || c.Y != to.Y); steps++ {
					if serial := c.CastHistory.Serial; serial != last {
						if enabled == 0 || c.CastHistory.LastSpell != haste.ID || c.CastHistory.LastTarget != c.ID || c.Transit != 0 || !c.HasTarget || c.TargetX != to.X || c.TargetY != to.Y || c.X == 3 || previous == cellOf(c) {
							t.Fatalf("order %d, on move %d: unexpected cast at %d,%d, transit %d, destination %d,%d, history %+v", order.Kind, enabled, c.X, c.Y, c.Transit, c.TargetX, c.TargetY, c.CastHistory)
						}
						last, previous = serial, cellOf(c)
					}
					faster = faster || c.OwnSpeed() > 12
					Step(w, nil)
				}
				if c.X != to.X || c.Y != to.Y || enabled != 0 && (last < 2 || !faster) || enabled == 0 && (last != 0 || faster) {
					t.Fatalf("order %d, on move %d: at %d,%d, casts %d, faster %v", order.Kind, enabled, c.X, c.Y, last, faster)
				}
			}
		}
	})
}

func TestTacticalCastOnMoveInstantStep(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w, haste := hasteMarch(t, second, 1)
		c := &w.entities[0]
		c.Speed = 0
		Step(w, []Command{MoveTo(1, CellPoint{21, 10})})
		for range 20 {
			if w.orderStateAt(0).charging() {
				break
			}
			Step(w, nil)
		}
		if c.X <= 3 || c.X >= 21 || c.Transit != 0 || !c.HasTarget || c.CastHistory.LastSpell != haste.ID || c.CastHistory.LastTarget != c.ID {
			t.Fatalf("instant step at %d,%d, transit %d, destination %t, history %+v", c.X, c.Y, c.Transit, c.HasTarget, c.CastHistory)
		}
	})
}

func TestTacticalCastOnMoveRestrictions(t *testing.T) {
	w := sacrificeBattle(t, true)
	if w.entities[0].ApplyAutocast(w, ConfigureTactic(1, 4, 9, 1)) {
		t.Fatal("Fire Sacrifice requires a stationary caster")
	}
	eachGame(t, func(t *testing.T, second bool) {
		w, haste := hasteMarch(t, second, 1)
		c := &w.entities[0]
		c.AutoSpells[haste.ID-1].Reserve = uint16(c.Mana)
		to := CellPoint{15, 10}
		Step(w, []Command{MoveTo(1, to)})
		for steps := 0; steps < 500 && c.X != to.X; steps++ {
			Step(w, nil)
		}
		if c.X != to.X || c.Y != to.Y || c.CastHistory.Serial != 0 {
			t.Fatalf("reserve was ignored or walk stalled at %d,%d, history %+v", c.X, c.Y, c.CastHistory)
		}
	})
}

func TestTacticalCastOnMoveRedirect(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w, haste := hasteMarch(t, second, 1)
		Step(w, []Command{MoveTo(1, CellPoint{21, 10})})
		for range 100 {
			if w.orderStateAt(0).charging() {
				break
			}
			Step(w, nil)
		}
		c := &w.entities[0]
		if !w.orderStateAt(0).charging() || c.CastHistory.LastSpell != haste.ID {
			t.Fatal("no haste during the walk")
		}
		var cold World
		cold.SetRules(w.Rules())
		if err := cold.RestoreSession(nstForm(t, w), w.SessionWords()); err != nil {
			t.Fatal(err)
		}
		for _, game := range []*World{w, &cold} {
			to := CellPoint{4, 20}
			Step(game, []Command{ConfigureTactic(1, SpellID(haste.ID), 9, 0), MoveTo(1, to)})
			c := &game.entities[0]
			for range 500 {
				if c.X == to.X && c.Y == to.Y {
					break
				}
				Step(game, nil)
			}
			if c.X != to.X || c.Y != to.Y || c.CastHistory.Serial != 1 {
				t.Fatalf("redirected to %d,%d: at %d,%d, history %+v", to.X, to.Y, c.X, c.Y, c.CastHistory)
			}
		}
		if w.Hash() != cold.Hash() {
			t.Fatal("redirect after restore diverged")
		}
	})
}
