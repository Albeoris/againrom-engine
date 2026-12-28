package sim

import "testing"

func walkIntoEscape(t *testing.T, w *World, orders ...Command) Relocation {
	t.Helper()
	w.SeatHuman(2)
	w.entities[0].Speed = 10
	Step(w, orders)
	jump := waitForEscape(t, w)
	if jump.FromX != 8 || jump.FromY != 7 {
		t.Fatalf("escape before arrival: %+v", jump)
	}
	return jump
}

func waitForEscape(t *testing.T, w *World) Relocation {
	t.Helper()
	for range int(w.entities[0].CastWait) + 64 {
		for _, jump := range StepReported(w, nil).Relocations {
			if jump.Caster == 1 {
				return jump
			}
		}
	}
	c := w.entities[0]
	t.Fatalf("no automatic escape at (%d,%d), mana %d", c.X, c.Y, c.Mana)
	return Relocation{}
}

func TestTacticalEscapeHoldsAfterMove(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w := inGame(t, escapeBattle(t, escapeEnemy(2, 9, 7, 45)), second)
		enableBookSpells(t, w, 1)
		jump := walkIntoEscape(t, w, MoveTo(1, CellPoint{8, 7}))
		for range 64 {
			Step(w, nil)
		}
		if foe := w.entities[1]; foe.HP == foe.MaxHP {
			t.Fatal("mage did not attack from safety")
		}
		if c := w.entities[0]; c.X != jump.ToX || c.Y != jump.ToY {
			t.Fatalf("walked back into danger at (%d,%d) after %+v", c.X, c.Y, jump)
		}
		w.takeOffMap(1)
		for range 600 {
			Step(w, nil)
		}
		if c := w.entities[0]; c.X != jump.ToX || c.Y != jump.ToY {
			t.Fatalf("walked back to (%d,%d) after the fight", c.X, c.Y)
		}
		if g := w.savedGroupFor(1); g == nil || w.savedRoute(g) != orderStandGround {
			t.Fatal("escape did not replace the move with Stand Ground")
		}
	})
}

func TestTacticalEscapeHoldsAfterAttackMove(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w := inGame(t, escapeBattle(t, escapeEnemy(2, 13, 7, 45)), second)
		w.SeatHuman(2)
		mist := SpellRule{ID: 8, School: 2, MaxRange: 5, Area: true, Distribution: distributionDiamond, AreaDuration: 8, Radius: 2, EffectKind: EffectHealth, EffectMode: EffectContinuous, EffectMagnitude: -4, SpellDuration: 3}
		w.spells = append(w.spells, mist)
		w.entities[0].KnownSpells |= acsMask(mist.ID)
		w.entities[0].Speed = 10
		enableBookSpells(t, w, mist.ID)
		Step(w, []Command{GroupSwarmTo(1, CellPoint{14, 7}, 1)})
		if _, _, ok := nextCloud(w, mist.ID, 96); !ok {
			t.Fatal("no poison cloud on the attack move")
		}
		w.moveScriptedUnit(1, w.entities[0].X+1, w.entities[0].Y, nil)
		jump := waitForEscape(t, w)
		for range 64 {
			Step(w, nil)
			if c := w.entities[0]; c.X != jump.ToX || c.Y != jump.ToY || c.stepping() {
				t.Fatalf("resumed the attack move at (%d,%d) after %+v", c.X, c.Y, jump)
			}
		}
		if g := w.savedGroupFor(1); g == nil || w.savedRoute(g) != orderStandGround {
			t.Fatal("escape did not replace the attack move with Stand Ground")
		}
	})
}

func TestTacticalEscapeDefendsCoveringWarrior(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		guard := spEnt(3, 5, 7)
		guard.Owner, guard.Humanoid, guard.Speed = SelfSlot, true, 10
		w := inGame(t, escapeBattle(t, escapeEnemy(2, 9, 7, 45), guard), second)
		at := CellPoint{7, 7}
		jump := walkIntoEscape(t, w, GroupMoveTo(1, at, 1), GroupMoveTo(3, at, 1))
		c := w.entities[0]
		if jump.ToX >= w.entities[2].X || c.ActorState != actorStateDefend || !c.HasEscortTarget || c.EscortTarget != guard.ID {
			t.Fatalf("escape %+v left state %d, escort %t/%d", jump, c.ActorState, c.HasEscortTarget, c.EscortTarget)
		}
		if g := w.savedGroupFor(guard.ID); g == nil || w.savedRoute(g) != orderMove || c.CommandGroup == w.entities[2].CommandGroup {
			t.Fatal("escape replaced the warrior's own order")
		}
	})
}

func TestTacticalEscapeKeepsNewOrderThroughSave(t *testing.T) {
	for _, tc := range []struct {
		name  string
		order Command
	}{
		{"move", MoveTo(1, CellPoint{7, 7})},
		{"march", GroupMoveTo(1, CellPoint{3, 5}, 1)},
		{"attack move", GroupSwarmTo(1, CellPoint{3, 5}, 1)},
		{"spell", Cast(1, 2, 1)},
		{"stand", GroupStance(1, OrderStandGround, 1)},
		{"defend", GroupDefend(1, 5, 1)},
		{"attack", Attack(1, 2)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			guard, ally := spEnt(4, 9, 7), spEnt(5, 7, 10)
			guard.Owner, guard.Humanoid, ally.Owner = SelfSlot, true, SelfSlot
			w := escapeBattle(t, escapeEnemy(2, 6, 7, 45), escapeEnemy(3, 6, 6, 20), guard, ally)
			for i := range w.spells {
				if w.spells[i].runsArm(teleportArm) {
					w.spells[i].Delivery = 1
				}
			}
			if !w.autoCastOrdered(0) || w.bookCasts[0].X <= guard.X {
				t.Fatal("no escape behind the warrior")
			}
			Step(w, nil)
			if len(w.bookCasts) != 1 || !w.bookCasts[0].Paid {
				t.Fatal("expected a paid cast")
			}
			w.applyCommands([]Command{tc.order}, nil)
			group := w.entities[0].CommandGroup
			var back World
			back.SetRules(w.Rules())
			if err := back.UnmarshalBinary(nstForm(t, w)); err != nil || back.Hash() != w.Hash() {
				t.Fatal("escape order lost at restore", err)
			}
			if err := back.RestoreActions(actionCopy(t, w.Actions()), nil); err != nil {
				t.Fatal(err)
			}
			for range 16 {
				Step(w, nil)
				Step(&back, nil)
				if back.Hash() != w.Hash() {
					t.Fatal("escape order diverged")
				}
				if len(w.bookCasts) == 0 {
					break
				}
			}
			c := &w.entities[0]
			if c.X <= guard.X || c.CommandGroup != group || c.HasEscortTarget && c.EscortTarget == guard.ID {
				t.Fatalf("escape at (%d,%d) replaced group %d with %d, escort %d", c.X, c.Y, group, c.CommandGroup, c.EscortTarget)
			}
			switch tc.order.Kind {
			case KindCast:
				if !c.PendingOrder.IsCastRow() || c.PendingOrder.Target != 2 {
					t.Fatal("pending cast lost")
				}
			case KindMoveTo, KindGroupMoveTo:
				if !c.HasTarget || c.TargetX != tc.order.X || c.TargetY != tc.order.Y {
					t.Fatal("fresh move lost")
				}
			case KindGroupSwarmTo:
				if g, o := w.savedGroupFor(1), w.savedOrder(1); g == nil || w.savedRoute(g) != orderSwarm2 || o == nil || o.walkCell() != (cell{tc.order.X, tc.order.Y}) {
					t.Fatal("attack-move lost")
				}
			case KindGroupStance:
				if w.savedRoute(w.savedGroupFor(1)) != orderStandGround {
					t.Fatal("stand ground lost")
				}
			case KindGroupDefend:
				if !c.HasEscortTarget || c.EscortTarget != ally.ID {
					t.Fatal("defend lost")
				}
			case KindAttack:
				if !c.HasAttackTarget || c.AttackTarget != 2 {
					t.Fatal("attack lost")
				}
			}
		})
	}
}

func TestTacticalEscapeUsesCoverAtRelease(t *testing.T) {
	guard, replacement := spEnt(4, 9, 7), spEnt(5, 15, 15)
	guard.Owner, guard.Humanoid, replacement.Owner, replacement.Humanoid = SelfSlot, true, SelfSlot, true
	w := escapeBattle(t, escapeEnemy(2, 6, 7, 45), escapeEnemy(3, 6, 6, 20), guard, replacement)
	if !w.autoCastOrdered(0) || w.bookCasts[0].X <= guard.X {
		t.Fatal("no escape behind the original warrior")
	}
	w.takeOffMap(3)
	w.moveScriptedUnit(4, guard.X, guard.Y, nil)
	finishCellCast(w)
	if c := w.entities[0]; !c.HasEscortTarget || c.EscortTarget != replacement.ID {
		t.Fatal("did not defend the warrior at release")
	}
}

func TestTacticalEscapeOnlyChangesOrdersOnAnAutomaticLanding(t *testing.T) {
	guard := spEnt(4, 9, 7)
	guard.Owner, guard.Humanoid = SelfSlot, true
	w := escapeBattle(t, escapeEnemy(2, 6, 7, 45), escapeEnemy(3, 6, 6, 20), guard)
	if !w.autoCastOrdered(0) {
		t.Fatal("no escape")
	}
	w.takeOffMap(1)
	w.takeOffMap(2)
	finishCellCast(w)
	if c := w.entities[0]; c.X != 7 || c.Y != 7 || c.HasEscortTarget {
		t.Fatal("a cancelled escape changed the mage's orders")
	}
	w = escapeBattle(t, guard)
	runCellCast(w, 10, 7, 26)
	if c := w.entities[0]; c.X != 10 || c.Y != 7 || c.HasEscortTarget {
		t.Fatal("a manual teleport took a defensive order")
	}
}
