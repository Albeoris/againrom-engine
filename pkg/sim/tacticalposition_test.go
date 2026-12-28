package sim

import "testing"

func formationBattle(t *testing.T, second bool, mode uint8) *World {
	t.Helper()
	heal, arrow := gameHealRule(second), hlArrow()
	c := spMage(1, 12, 15, 30, 200, 200, acsMask(1, heal.ID))
	c.Owner, c.Humanoid, c.ScanRange = SelfSlot, true, 12
	f := spEnt(2, 20, 15)
	f.Owner, f.Humanoid, f.HP, f.HealthRegenPeriod = SelfSlot, true, 20, 120
	enemy := escapeEnemy(3, 12, 11, 10)
	heal.MaxRange, arrow.MaxRange = 4, 5
	w := spellPowerGameWorld(t, second, 5, []SpellRule{arrow, heal}, acEnemies(t), nil, c, f, enemy)
	w.SeatHuman(SelfSlot)
	enableBookSpells(t, w, heal.ID, arrow.ID)
	w.applyCommands([]Command{ConfigureTactic(1, 0, 15, mode)}, nil)
	return w
}

func TestTacticalPositionRescuesFighter(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w := formationBattle(t, second, 2)
		for range 60 {
			Step(w, nil)
			c := &w.entities[0]
			if c.CastHistory.LastSpell != 0 {
				if c.CastHistory.LastSpell != w.healSpell() || c.CastHistory.LastTarget != 2 || c.X <= 12 {
					t.Fatalf("first action from (%d,%d) was spell %d at %d", c.X, c.Y, c.CastHistory.LastSpell, c.CastHistory.LastTarget)
				}
				return
			}
		}
		t.Fatal("mage did not reach and heal the fighter")
	})
}

func TestConfigureTacticEscortDistance(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w := formationBattle(t, second, 0)
		w.applyCommands([]Command{ConfigureTactic(2, 0, 16, 6)}, nil)
		w.commandDefend([]int{1}, 1)
		e := &w.entities[1]
		if e.EscortRange != 6 {
			t.Fatalf("fighter kept distance %d, want 6", e.EscortRange)
		}
		w.applyCommands([]Command{ConfigureTactic(2, 0, 16, 1)}, nil)
		if e.EscortRange != 1 || !e.HasEscortTarget || e.EscortTarget != 1 || w.savedOrder(e.ID).Raw[0x70] != 1 {
			t.Fatal("editing the active order lost the charge or saved range")
		}
		w.applyCommands([]Command{ConfigureTactic(2, 0, 16, 0)}, nil)
		if e.EscortRange != escortRangeDefault {
			t.Fatal("reset failed to restore the normal distance")
		}
	})
}

func TestTacticalPositionGuardrails(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, tc := range []struct {
			name   string
			mode   uint8
			change func(*World)
			walk   bool
		}{
			{"stationary", PositionStationary, nil, false},
			{"aid", PositionAssist, nil, true},
			{"hold", PositionManeuver, func(w *World) { w.commandStance([]int{0}, OrderStandGround) }, false},
			{"guard", PositionManeuver, func(w *World) { w.commandStance([]int{0}, OrderGuard) }, false},
			{"defend charge", PositionManeuver, func(w *World) { w.commandDefend([]int{0}, 2) }, true},
			{"move", PositionManeuver, func(w *World) { w.applyCommands([]Command{MoveTo(1, CellPoint{10, 15})}, nil) }, false},
			{"focus attack", PositionManeuver, func(w *World) { w.applyCommands([]Command{Attack(1, 3)}, nil) }, false},
			{"no need", PositionAssist, func(w *World) { w.entities[1].HP = 100 }, false},
			{"reserved", PositionAssist, func(w *World) { w.entities[0].AutoSpells[w.healSpell()-1].Reserve = 200 }, false},
			{"critical self", PositionAssist, func(w *World) { w.entities[0].HP, w.entities[0].HealthRegenPeriod = 10, 100 }, false},
			{"too far", PositionAssist, func(w *World) { w.entities[1].X = 31 }, false},
			{"in range", PositionManeuver, func(w *World) { w.entities[1].X = 14 }, false},
			{"attack available", PositionManeuver, func(w *World) { w.entities[1].HP = 100 }, false},
			{"no chase", PositionAssist, func(w *World) { w.entities[1].HP, w.entities[2].X = 100, 20 }, false},
			{"advance for attack", PositionManeuver, func(w *World) { w.entities[1].HP, w.entities[2].X = 100, 20 }, true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				w := formationBattle(t, second, tc.mode)
				if tc.change != nil {
					tc.change(w)
				}
				step := w.stepAutoCast(0, false)
				if step.ok != tc.walk {
					t.Fatalf("planned move %+v want %v", step, tc.walk)
				}
			})
		}
	})
}

func TestConfigureTacticEscortSpacing(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w := asWorld(t, second, laFighter(1, SelfSlot, 7, 20, 20), laFighter(2, SelfSlot, 8, 21, 20))
		w.SetRules(w.Rules().WithPartyTactics())
		w.SeatHuman(SelfSlot)
		w.entities[1].Humanoid = true
		w.commandDefend([]int{1}, 1)
		w.applyCommands([]Command{ConfigureTactic(2, 0, 16, 1)}, nil)
		w.armDefend(1)
		if w.entities[1].HasTarget {
			t.Fatal("defender moved away from its requested adjacent cell")
		}
		w.applyCommands([]Command{ConfigureTactic(2, 0, 16, 6)}, nil)
		w.armDefend(1)
		if e := w.entities[1]; !e.HasTarget || e.TargetX != 22 {
			t.Fatalf("defender should have started backing away to six cells, got (%d,%d) walk=%v", e.TargetX, e.TargetY, e.HasTarget)
		}
		asRun(w, 16*scriptCycle)
		if e := w.entities[1]; e.HasTarget || e.X != 26 || e.EscortRange != 6 || !e.HasEscortTarget {
			t.Fatalf("defender failed to hold distance at (%d,%d) walk=%v range=%d", e.X, e.Y, e.HasTarget, e.EscortRange)
		}
		w.applyCommands([]Command{ConfigureTactic(2, 0, 16, 2)}, nil)
		asRun(w, 16*scriptCycle)
		if e := w.entities[1]; e.HasTarget || cellOf(&e).chebyshevTo(cellOf(&w.entities[0])) != 2 || e.EscortRange != 2 || !e.HasEscortTarget {
			t.Fatalf("defender failed to close up at (%d,%d) walk=%v range=%d", e.X, e.Y, e.HasTarget, e.EscortRange)
		}
	})
}

func TestTacticalPositionStepsAreRevocable(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w := formationBattle(t, second, PositionAssist)
		w.entities[0].Speed = 10
		for range 24 {
			Step(w, nil)
			if w.entities[0].stepping() {
				break
			}
		}
		if c := w.entities[0]; !c.stepping() || c.HasTarget || c.Mana != c.MaxMana || c.CastHistory.Serial != 0 {
			t.Fatalf("first step booked an action at %d,%d walking=%v mana %d", c.X, c.Y, c.HasTarget, c.Mana)
		}
		var cold World
		cold.SetRules(w.Rules())
		if err := cold.RestoreSession(nstForm(t, w), w.SessionWords()); err != nil {
			t.Fatal(err)
		}
		for _, game := range []*World{w, &cold} {
			Step(game, []Command{MoveTo(1, CellPoint{10, 15})})
			for range 4*int(game.entities[0].TransitTotal) + 30 {
				c := game.entities[0]
				if c.CastHistory.Serial != 0 || c.X == 10 && c.Y == 15 {
					break
				}
				Step(game, nil)
			}
			if c := game.entities[0]; c.X != 10 || c.Y != 15 || c.CastHistory.Serial != 0 {
				t.Fatalf("move interrupted at %d,%d by %d", c.X, c.Y, c.CastHistory.LastSpell)
			}
		}
		if cold.Hash() != w.Hash() {
			t.Fatal("movement diverged after restoring a stride")
		}
	})
}

func TestTacticalPositionInFormation(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w := formationBattle(t, second, PositionAssist)
		c := &w.entities[0]
		c.Speed = 20
		for _, id := range []uint16{1, w.healSpell()} {
			c.Tactics.Spells[id-1].Priority = 1
		}
		Step(w, []Command{GroupSwarmTo(1, CellPoint{18, 13}, 1), GroupSwarmTo(2, CellPoint{18, 13}, 1)})
		for range 100 {
			if c.CastHistory.Serial != 0 {
				break
			}
			Step(w, nil)
		}
		if c.CastHistory.LastSpell != w.healSpell() || c.CastHistory.LastTarget != 2 || c.CommandGroup != w.entities[1].CommandGroup {
			t.Fatalf("formation mage at %d,%d, first spell %d at %d, group %d vs %d, fighter at %d,%d", c.X, c.Y, c.CastHistory.LastSpell, c.CastHistory.LastTarget, c.CommandGroup, w.entities[1].CommandGroup, w.entities[1].X, w.entities[1].Y)
		}
	})
}

func TestTacticalPositionSafeRoute(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w := formationBattle(t, second, PositionAssist)
		danger := func(y int32) spellDelivery {
			return spellDelivery{HasCaster: true, Caster: 3, Rule: areaBall(), AtCell: true, X: 14, Y: y, Remaining: 64, FromX: 12, FromY: 11}
		}
		w.deliveries = []spellDelivery{danger(15)}
		s := w.stepAutoCast(0, false)
		if !s.ok || s.at.x == 13 || s.at.y == 15 {
			t.Fatalf("no detour around incoming blast %+v", s)
		}
		for y := int32(3); y <= 27; y += 3 {
			w.deliveries = append(w.deliveries, danger(y))
		}
		if s := w.stepAutoCast(0, false); s.ok || w.entities[0].CastHistory.LastSpell != 1 {
			t.Fatalf("walked through blast or stalled instead of casting %+v", s)
		}
	})
}

func TestTacticalPositionRechecksNeeds(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w := formationBattle(t, second, PositionManeuver)
		Step(w, nil)
		w.entities[1].HP = 100
		at := cellOf(&w.entities[0])
		Step(w, nil)
		if c := w.entities[0]; cellOf(&c) != at || c.CastHistory.LastSpell != 1 {
			t.Fatalf("continued toward healed ally, at %d,%d spell %d", c.X, c.Y, c.CastHistory.LastSpell)
		}
	})
}

func TestTacticalPositionEscortAid(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, distance := range []uint8{1, 9} {
			w := formationBattle(t, second, PositionAssist)
			if distance == 1 {
				w.entities[1].X = 15
			}
			w.applyCommands([]Command{ConfigureTactic(1, 0, 16, distance), GroupDefend(1, 2, 1)}, nil)
			w.armDefend(0)
			for range 100 {
				Step(w, nil)
				if w.entities[0].CastHistory.LastSpell != 0 {
					break
				}
			}
			c := w.entities[0]
			if c.CastHistory.LastSpell != w.healSpell() || c.CastHistory.LastTarget != 2 || c.EscortRange != distance || !c.HasEscortTarget || c.EscortTarget != 2 || distance == 1 && c.X != 12 {
				t.Fatalf("distance %d, mage at %d,%d, escort %d, first cast %d at %d", distance, c.X, c.Y, c.EscortTarget, c.CastHistory.LastSpell, c.CastHistory.LastTarget)
			}
		}
	})
}

func TestConfigureTacticEscortBlockedSpacing(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		blocker := laFighter(3, SelfSlot, 9, 26, 20)
		w := asWorld(t, second, laFighter(1, SelfSlot, 7, 20, 20), laFighter(2, SelfSlot, 8, 21, 20), blocker)
		w.SetRules(w.Rules().WithPartyTactics())
		w.SeatHuman(SelfSlot)
		w.entities[1].Humanoid = true
		w.applyCommands([]Command{ConfigureTactic(2, 0, 16, 6), GroupDefend(2, 1, 1)}, nil)
		asRun(w, 16*scriptCycle)
		if e := w.entities[1]; e.HasTarget || !e.HasEscortTarget || cellOf(&e) == cellOf(&blocker) || cellOf(&e).chebyshevTo(cellOf(&w.entities[0])) != 6 {
			t.Fatalf("blocked formation at %d,%d target %d,%d", e.X, e.Y, e.TargetX, e.TargetY)
		}
	})
}

func TestTacticalPositionAvoidsArchers(t *testing.T) {
	w := formationBattle(t, false, PositionAssist)
	w.SeatHuman(2)
	archer := &w.entities[2]
	archer.X, archer.Y, archer.Reach = 19, 14, 5
	if step := w.stepAutoCast(0, false); step.ok {
		t.Fatalf("mage would enter known bow range: %+v", step)
	}
}
