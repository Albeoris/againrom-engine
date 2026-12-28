package sim

import "testing"

func gameHealRule(second bool) SpellRule {
	heal := hlHeal()
	heal.ID = [2]uint16{heal.ID, 24}[boolAnswer(second)]
	return heal
}

func TestManualCastKeepsDefend(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		heal := gameHealRule(second)
		ball := areaBall()
		ball.ManaCost = 8
		for _, tc := range []struct {
			name             string
			cast             Command
			hidden, approach bool
			next             []Command
			protect          EntityID
		}{
			{"heal charge", Cast(1, 2, SpellID(heal.ID)), false, false, nil, 2},
			{"hidden heal charge", Cast(1, 2, SpellID(heal.ID)), true, false, nil, 2},
			{"heal other", Cast(1, 3, SpellID(heal.ID)), false, true, nil, 2},
			{"point", CastAt(1, SpellID(ball.ID), CellPoint{8, 16}), false, false, nil, 2},
			{"distant point", CastAt(1, SpellID(ball.ID), CellPoint{24, 16}), false, true, nil, 2},
			{"new move", Cast(1, 2, SpellID(heal.ID)), false, false, []Command{MoveTo(1, CellPoint{8, 20})}, 0},
			{"new defend", Cast(1, 2, SpellID(heal.ID)), false, false, []Command{GroupDefend(1, 3, 1)}, 3},
		} {
			t.Run(tc.name, func(t *testing.T) {
				mage := spMage(1, 8, 12, 30, 100, 100, acsMask(heal.ID, ball.ID))
				mage.Owner, mage.Humanoid = SelfSlot, true
				charge, other := spEnt(2, 10, 12), spEnt(3, 22, 12)
				charge.Owner, other.Owner = SelfSlot, SelfSlot
				charge.HP, other.HP = 55, 55
				charge.HealthRegenPeriod, other.HealthRegenPeriod = 120, 120
				w := spellPowerGameWorld(t, second, 6, []SpellRule{ball, heal, hidingRule(second)}, Relations{}, nil, mage, charge, other)
				w.SetRules(w.Rules().WithPartyTactics())
				Step(w, []Command{ConfigureAutocast(1, SpellID(heal.ID), AutoSpellRule{Priority: 1}), ConfigureTactic(1, 0, 16, 4), GroupDefend(1, 2, 1)})
				member := w.entities[0].CommandGroup
				if !w.entities[0].HasEscortTarget || w.entities[0].EscortTarget != 2 {
					t.Fatal("defend order was refused")
				}
				if tc.hidden {
					w.applyCommands([]Command{ConfigureTactic(1, 0, 14, 1)}, nil)
					hideMage(t, w)
				}
				if why := w.manualCastRefusal(tc.cast); why != "" && !(tc.approach && isRangeRefusal(why)) {
					t.Fatal(why)
				}
				Step(w, []Command{tc.cast})
				approach := false
				for range 200 {
					s := w.orderStateAt(0)
					approach = approach || s.approaching()
					if s.charging() {
						break
					}
					Step(w, nil)
				}
				if e := w.entities[0]; !w.orderStateAt(0).charging() || approach != tc.approach || e.ActorState != actorStateDefend || !e.HasEscortTarget || e.EscortTarget != 2 || e.CommandGroup != member {
					t.Fatalf("wind-up %v approach %v state %d subject %d group %d want %d", w.orderStateAt(0).charging(), approach, e.ActorState, e.EscortTarget, e.CommandGroup, member)
				}
				var loaded World
				loaded.SetRules(w.Rules())
				if err := loaded.RestoreSession(nstForm(t, w), w.SessionWords()); err != nil {
					t.Fatal(err)
				}
				commands := tc.next
				released := 0
				for tick := range 200 {
					events := StepObserved(w, commands)
					released += len(events)
					Step(&loaded, commands)
					commands = nil
					if w.Hash() != loaded.Hash() {
						t.Fatalf("reload diverged at step %d", tick)
					}
					if len(events) > 0 {
						if tc.cast.Kind == KindCast && w.entities[tc.cast.X-1].HP <= charge.HP {
							t.Fatal("manual Heal had no effect")
						}
						if tc.protect == 2 {
							commands = []Command{MoveTo(2, CellPoint{18, 12})}
						}
					}
					if tick == 30 && tc.hidden && w.invisible(0) {
						t.Fatal("manual Heal should reveal the caster")
					}
				}
				e := &w.entities[0]
				if released != 1 {
					t.Fatalf("releases %d, mana %d", released, e.Mana)
				}
				if tc.protect == 0 {
					if e.HasEscortTarget || e.X != 8 || e.Y != 20 {
						t.Fatalf("move lost to defend, subject %d at %d,%d", e.EscortTarget, e.X, e.Y)
					}
					return
				}
				target := &w.entities[tc.protect-1]
				if e.ActorState != actorStateDefend || !e.HasEscortTarget || e.EscortTarget != target.ID || e.EscortRange != 4 || edgeDistance(e, target) > 4 || target.X < 18 {
					t.Fatalf("state %d subject %d range %d, defender at %d,%d and subject at %d,%d", e.ActorState, e.EscortTarget, e.EscortRange, e.X, e.Y, target.X, target.Y)
				}
			})
		}
	})
}
