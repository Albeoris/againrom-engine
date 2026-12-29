package sim

import "testing"

func blockedPass(t *testing.T, opening int, owner uint32, second bool) *World {
	t.Helper()
	a, b, v := cbEnt(1, 6, 8), cbEnt(2, 7, 8), cbEnt(3, 10, 8)
	a.Owner, b.Owner, v.Owner = 2, owner, SelfSlot
	a.Facing, a.Reach, a.Speed = 64, 1, 50
	a.ScanRange = 16
	a.AttackCharge, a.AttackRelax, a.AlwaysHits, a.DamageBase = 2, 3, true, 12
	a.HasAttackTarget, a.AttackTarget, a.ActorState = true, v.ID, 3
	b.HP, b.Decay, b.Dwell = 0, DecayFallen, 2
	grid := make([]byte, 16*16)
	for y := range 16 {
		if y != 8 && y != opening {
			grid[16*y+7] = 1
		}
	}
	var script *Script
	if second {
		script = secondGameScript(t, nil, nil, nil)
	}
	w, err := NewRelatedWorld(17, Bounds{Width: 16, Height: 16}, ModeCanonical, Terrain{Block: grid}, []Entity{a, b, v}, script, engRel(t, [3]uint32{2, SelfSlot, relationHostile}))
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestClearPathReturnsToOpponent(t *testing.T) {
	for _, second := range []bool{false, true} {
		for _, tc := range []struct {
			name    string
			owner   uint32
			opening int
			damage  int32
			dwell   uint16
			clear   bool
		}{
			{"wait for teardown", 2, -1, 12, 30, true},
			{"ally", 2, -1, 12, 2, true},
			{"another faction", 4, -1, 12, 2, true},
			{"enemy", SelfSlot, -1, 12, 2, true},
			{"several swings", 2, -1, 4, 2, true},
			{"detour", 2, 7, 1, 2, false},
			{"long detour", 2, 1, 12, 2, true},
			{"many hits", 2, 3, 1, 2, false},
			{"long fall", 2, 1, 12, 200, false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				w := blockedPass(t, tc.opening, tc.owner, second)
				w.entities[0].DamageBase = tc.damage
				w.entities[1].Dwell = tc.dwell
				w.SetRules(w.Rules().WithClearPath())
				struck := false
				for tick := range 600 {
					Step(w, nil)
					a := &w.entities[0]
					if a.HasBodyTarget {
						if a.BodyTarget != 2 || a.AttackTarget != 3 || !a.validBodyStrike() {
							t.Fatal("lost pursuit")
						}
						struck = true
					}
					if w.entities[2].HP < 100 {
						if struck != tc.clear || tc.clear && w.entities[1].OrdinaryTargetable() {
							t.Fatalf("tick %d, cleared %v, want %v", tick, struck, tc.clear)
						}
						return
					}
				}
				a := w.entities[0]
				t.Fatalf("no contact from %d,%d, struck %v, blocked at %d, victim %d", a.X, a.Y, struck, w.entities[1].HP, a.AttackTarget)
			})
		}
	}
}

func TestClearPathProtectsLivingAndUnrelatedUnits(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*World)
	}{
		{"default", nil},
		{"human", func(w *World) { w.entities[0].Owner = SelfSlot }},
		{"living", func(w *World) { w.entities[1] = cbEnt(2, 7, 8) }},
		{"no damage", func(w *World) { w.entities[0].DamageBase = 0 }},
		{"absorbed", func(w *World) { w.entities[0].AlwaysHits = false; w.entities[1].Absorption = 100 }},
		{"dead end", func(w *World) {
			for y := range 16 {
				w.grid[y*16+8] = 1
			}
		}},
		{"already in range", func(w *World) { w.entities[0].Reach = 5 }},
		{"other layer", func(w *World) { w.entities[1].Domain = DomainAir }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := blockedPass(t, -1, 2, false)
			if tc.change != nil {
				w.SetRules(w.Rules().WithClearPath())
				tc.change(w)
			}
			for range 24 {
				Step(w, nil)
				if w.entities[0].HasBodyTarget {
					t.Fatal("unwarranted strike")
				}
			}
		})
	}
}

func TestClearPathWindup(t *testing.T) {
	w := blockedPass(t, -1, 2, false)
	w.SetRules(w.Rules().WithClearPath())
	Step(w, nil)
	if !w.entities[0].HasBodyTarget {
		t.Fatal("no windup")
	}
	data := mustMarshal(t, w)
	for _, tc := range []string{"resume", "disabled", "revived", "other attacker"} {
		t.Run(tc, func(t *testing.T) {
			var cold World
			if err := cold.UnmarshalBinary(data); err != nil {
				t.Fatal(err)
			}
			if !cold.entities[0].HasBodyTarget || cold.Hash() != w.Hash() {
				t.Fatal("lost charging victim")
			}
			cold.entities[0].BodyTarget, cold.entities[0].HasBodyTarget = 0, false
			if err := cold.RestoreActions(actionCopy(t, w.Actions()), nil); err != nil {
				t.Fatal(err)
			}
			if cold.Hash() != w.Hash() {
				t.Fatal("lost action continuation")
			}
			if tc != "disabled" {
				cold.SetRules(cold.Rules().WithClearPath())
			} else {
				cold.SetRules(Rules{})
			}
			switch tc {
			case "revived":
				cold.entities[1] = cbEnt(2, 7, 8)
			case "other attacker":
				cold.entities[1].HP = decayBonesHP
			}
			before := cold.entities[1].HP
			for range 3 {
				Step(&cold, nil)
			}
			if (cold.entities[1].HP < before-1) != (tc == "resume") {
				t.Fatalf("health %d -> %d", before, cold.entities[1].HP)
			}
		})
	}
}

func TestClearPathMultipleBodiesAndSavedSlots(t *testing.T) {
	for _, mode := range []Mode{ModeCanonical, ModeOptimised} {
		w := blockedPass(t, -1, 2, false)
		for y := range 16 {
			w.grid[y*16+8] = w.grid[y*16+7]
		}
		actors := w.Entities()
		other := cbEnt(4, 8, 8)
		other.Owner, other.DyingTime = actors[1].Owner, 2
		w, err := NewRelatedWorld(17, w.Bounds(), mode, Terrain{Block: w.grid}, append(actors, other), nil, w.Relations())
		if err != nil {
			t.Fatal(err)
		}
		if err := w.ConstructSavedCellPlanes(CellPlaneStart{Base: &SavedCellPlanes{Costs: [11]byte{255, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10}}}); err != nil {
			t.Fatal(err)
		}
		w.SetRules(w.Rules().WithClearPath())
		seen := map[EntityID]bool{}
		cmds := []Command{Damage(other.ID, other.HP)}
		for range 200 {
			Step(w, cmds)
			cmds = nil
			a := w.entities[0]
			if a.HasBodyTarget {
				seen[a.BodyTarget] = true
			}
			if a.X >= 7 && w.entities[1].Restorable() || a.X >= 8 && w.entities[3].Restorable() {
				t.Fatalf("mode %d: at %d,%d, bodies %d,%d", mode, a.X, a.Y, w.entities[1].HP, w.entities[3].HP)
			}
			if w.entities[2].HP < 100 {
				break
			}
		}
		if !seen[2] || !seen[4] || w.entities[2].HP >= 100 {
			t.Fatalf("mode %d: struck %v, stopped at %d,%d, hp %d,%d", mode, seen, w.entities[0].X, w.entities[0].Y, w.entities[1].HP, w.entities[3].HP)
		}
	}
}
