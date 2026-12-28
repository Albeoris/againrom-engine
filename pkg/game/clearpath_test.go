package game

import (
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

func TestClearPathCurrentSAVDuringWindup(t *testing.T) {
	f := castOrderFront(t)
	actors := f.live.world.Entities()
	a := sim.Entity{ID: 3, Owner: 2, TypeID: 1, X: 13, Y: 10, HP: 100, MaxHP: 100, TokenSize: 1, Speed: 10, Facing: 192, ScanRange: 15, Reach: 1, AttackCharge: 4, AttackRelax: 3, DamageBase: 14, AlwaysHits: true, HasAttackTarget: true, AttackTarget: 1, ActorState: 3, HasBodyTarget: true, BodyTarget: 2, AttackPhase: sim.AttackCharging, AttackCountdown: 2}
	actors[1].Owner, actors[1].HP, actors[1].Decay, actors[1].Dwell = 2, 0, sim.DecayFallen, 5
	w, err := sim.NewSpelledWorld(1, f.live.world.Bounds(), sim.ModeCanonical, nil, append(actors, a), nil, mapload.SpellRules(f.Table))
	if err != nil {
		t.Fatal(err)
	}
	startFixtureWorld(t, f, w)
	w.SetRules(w.Rules().WithClearPath())
	raw, _, _ := saveCurrentEffect(t, f)
	for _, on := range []bool{false, true} {
		cold := openCurrentEffectSave(t, f, raw)
		world := cold.live.world
		if on {
			world.SetRules(world.Rules().WithClearPath())
		}
		v := pendingVictimEntity(t, world, 3)
		if !v.HasBodyTarget || v.BodyTarget != 2 || v.AttackTarget != 1 || world.Rules().ClearPath() != on {
			t.Fatal("lost order or launch setting")
		}
		for range 2 {
			sim.Step(world, nil)
		}
		if b := pendingVictimEntity(t, world, 2); (b.HP < 0) != on {
			t.Fatalf("enabled %t, health %d", on, b.HP)
		}
	}
}
