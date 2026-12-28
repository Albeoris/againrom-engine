package game

import (
	"path/filepath"
	"strings"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/mod"
	"againrom/pkg/modrt"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func TestWeaponPracticePreviousSave(t *testing.T) {
	const legacy = `{"Version":1,"Values":{"1":{"WeaponPractice":[1,2,3,4,19]}},"Roster":[{"Policy":{"WeaponPractice":[5,6,7,8,9]}},{"Member":{"WeaponPractice":[10,11,12,13,14]}}]}`
	if _, err := decodeCurrentActions([]byte(legacy)); err != nil {
		t.Fatalf("old practice fields prevented LOAD: %v", err)
	}
	for _, bad := range []string{"null", "[1,2,3,4]", "[1,2,3,4,5,6]", "[null,0,0,0,0]", "[20,0,0,0,0]"} {
		if _, err := decodeCurrentActions([]byte(strings.Replace(legacy, "[1,2,3,4,19]", bad, 1))); err == nil {
			t.Fatalf("accepted practice remainder %s", bad)
		}
	}
}

func TestWeaponPracticeExample(t *testing.T) {
	entries, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"weapon-practice"})
	if err != nil {
		t.Fatal(err)
	}
	both, err := mod.Resolve(filepath.Join("..", "..", "docs", "mods", "examples"), []string{"practice", "weapon-practice"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := modrt.Load(both, "rom1-en", nil, modrt.Options{}); err == nil {
		t.Fatal("both practice mods would pay the same miss")
	}
	for _, game := range []struct {
		base    string
		dialect sim.ScriptDialect
	}{{"rom1-en", sim.ScriptROM1}, {"rom2-ru", sim.ScriptROM2}} {
		for _, tc := range []struct {
			name          string
			incoming, hit bool
			absorb        int32
			want          int32
		}{
			{"ordinary hit", false, true, 0, 27},
			{"miss", false, false, 0, 13},
			{"reduced miss value", false, false, 10, 11},
			{"enemy armour", false, false, 50, 0},
			{"stopped swing", false, true, 50, 0},
			{"enemy hit", true, true, 0, 1},
			{"enemy miss", true, false, 0, 1},
			{"absorbed enemy hit", true, true, 10, 1},
		} {
			t.Run(game.base+"/"+tc.name, func(t *testing.T) {
				var trace []string
				res, err := modrt.Load(entries, game.base, nil, modrt.Options{Report: func(s string) { t.Error(s) }, Trace: func(s string) { trace = append(trace, s) }})
				if err != nil {
					t.Fatal(err)
				}
				script, err := sim.NewExtendedScript(game.dialect, 100, nil, nil, nil)
				if err != nil {
					t.Fatal(err)
				}
				fighter := sim.Entity{ID: 1, Owner: sim.SelfSlot, TypeID: sim.HumanTypeID, Humanoid: true, GainsXP: true, HP: 100, MaxHP: 100, X: 4, Y: 4, MainSkill: 1, XPSlot: 1, Mind: 24, AttackCharge: 3, AttackRelax: 1, DamageBase: 50, Reach: 1, Defence: 500}
				foe := sim.Entity{ID: 2, Owner: 3, TypeID: 70, HP: 100, MaxHP: 100, XPValue: 100, X: 5, Y: 4, AttackCharge: 3, AttackRelax: 1, DamageBase: 10, Reach: 1, Defence: 500}
				attacker, target := &fighter, &foe
				if tc.incoming {
					attacker, target = target, attacker
				}
				if tc.hit {
					attacker.ToHit = 1000
				}
				target.Absorption = tc.absorb
				target.AttackCharge = 100
				w, err := sim.NewScriptedWorld(33, sim.Bounds{Width: 16, Height: 16}, sim.ModeCanonical, nil, []sim.Entity{fighter, foe}, script)
				if err != nil {
					t.Fatal(err)
				}
				w.SetMainHeroes([]sim.EntityID{fighter.ID})
				w.SetRules(res.Rules)
				cmds := []sim.Command{sim.Attack(attacker.ID, target.ID)}
				for range 64 {
					sim.Step(w, cmds)
					cmds = nil
					if len(trace) > 0 {
						break
					}
				}
				h, _ := w.Entity(fighter.ID)
				victim, _ := w.Entity(target.ID)
				hp := target.HP
				if tc.hit {
					hp -= attacker.DamageBase - tc.absorb
				}
				if len(trace) == 0 || h.SkillXP[1] != tc.want || victim.HP != hp || h.WeaponPractice != (sim.WeaponPractice{}) {
					t.Fatalf("got %d XP, target HP %d, want %d and %d, trace %v", h.SkillXP[1], victim.HP, tc.want, hp, trace)
				}
			})
		}
	}
}

func TestWeaponPracticeCurrentSAV(t *testing.T) {
	f := castOrderFront(t)
	actors := f.live.world.Entities()
	want := sim.WeaponPractice{9, 8, 7, 6, 5}
	actors[0].WeaponPractice = want
	w, err := sim.NewSpelledWorld(1, f.live.world.Bounds(), sim.ModeCanonical, nil, actors, nil, mapload.SpellRules(f.Table))
	if err != nil {
		t.Fatal(err)
	}
	startFixtureWorld(t, f, w)
	raw, _, _ := saveCurrentEffect(t, f)
	cold := openCurrentEffectSave(t, f, raw)
	e := pendingVictimEntity(t, cold.live.world, actors[0].ID)
	if e.WeaponPractice != want {
		t.Fatal("lost fractions on LOAD")
	}
}

func TestWeaponPracticeTownSAV(t *testing.T) {
	f := coldIdentityTown(t, identityTownSave(t))
	for i := range f.Carried {
		f.Carried[i].WeaponPractice = sim.WeaponPractice{uint8(i + 1), 19, 3, 5, 7}
	}
	cold := coldIdentityTown(t, exportTown(t, f))
	if len(cold.Carried) != 2 || len(f.Carried) != 2 {
		t.Fatal("expected a hero and a companion")
	}
	for i, got := range cold.Carried {
		if got.WeaponPractice != f.Carried[i].WeaponPractice {
			t.Fatalf("member %d has %v after town LOAD", i, got.WeaponPractice)
		}
	}
}

func TestReleaseWeaponPracticeSAV(t *testing.T) {
	f := autoCastLevelFront(t)
	app := autoCastLevelMission(t, f)
	t.Cleanup(app.StopAudio)
	w := f.live.world
	hero := f.live.mission.ids[0]
	want := sim.WeaponPractice{11, 0, 7, 1, 19}
	values := make(map[sim.EntityID]sim.ActorValues)
	for _, e := range w.EntityView() {
		if e.ID == hero {
			e.WeaponPractice = want
		}
		values[e.ID] = e.Values()
	}
	if err := w.RestoreCurrentContinuation(nil, values, w.Actions(), nil); err != nil {
		t.Fatal(err)
	}
	cold := autoCastColdLoad(t, exportSave(t, f), f.gameOptionValues(true)[ui.GameOptionAutoCast])
	if e, ok := cold.live.entity(hero); !ok || e.WeaponPractice != want {
		t.Fatalf("practice changed at cold LOAD, got %v", e.WeaponPractice)
	}
	state := cold.live.mission.state
	if next, message := cold.FinishMission(state.Number, state.Party, cold.live.world, state.Start.IDs); next < 0 {
		t.Fatal("mission return refused", message)
	}
	if carried := cold.NextParty(); len(carried) == 0 || carried[0].WeaponPractice != want {
		t.Fatal("weapon practice lost on return to town")
	}
}
