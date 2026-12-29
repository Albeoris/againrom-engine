package modrt

import (
	"path/filepath"
	"slices"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/modui"
	"againrom/pkg/rules"
)

func TestPartyModProfiles(t *testing.T) {
	dir := filepath.Join("..", "..", "docs", "mods", "examples")
	ids := []string{"party-tactics", "weapon-sets", "clear-path", "weapon-practice"}
	for _, base := range []string{"rom1-ru", "rom2-ru", "rom1-en", "rom2-en"} {
		t.Run(base, func(t *testing.T) {
			from := func(root string, which []string) Result {
				t.Helper()
				entries, err := mod.Resolve(root, which)
				if err != nil {
					t.Fatal(err)
				}
				r, err := Load(entries, base, nil, Options{Report: func(s string) { t.Error(s) }})
				if err != nil {
					t.Fatal(err)
				}
				return r
			}
			load := func(which []string) Result { return from(dir, which) }
			if !load(nil).Rules.IsDefault() {
				t.Fatal("empty list changed the rules")
			}
			flags := func(r rules.Rules) []bool {
				return []bool{r.PartyTactics(), r.Listens(rules.Weapon), r.ClearPath(), r.Listens(rules.AttackFinished)}
			}
			all := load(ids)
			if len(all.Set.Marked().Record().Mods) != len(ids) {
				t.Fatal("a simulation mod is absent from the save mark")
			}
			for i, id := range ids {
				single := load([]string{id})
				if single.Rules.IsDefault() || single.Rules.Equal(all.Rules) || !flags(all.Rules)[i] || len(single.Set.Marked().Record().Mods) != 1 {
					t.Fatal(id, " lost its rule or mark")
				}
				for j, on := range flags(single.Rules) {
					if on != (i == j) {
						t.Fatalf("%s changed %s to %t", id, ids[j], on)
					}
				}
			}
			pair := load([]string{"weapon-sets", "weapon-practice"})
			if pair.Rules.Params().WeaponSets != 0 || !pair.Rules.Listens(rules.Weapon) || !pair.Rules.Listens(rules.AttackFinished) || pair.Rules.Listens(rules.Training) {
				t.Fatal("the two scripts must own weapon choice and practice independently")
			}
			checkFighterSets(t, pair)
			legacy := from(filepath.Join(filepath.Dir(dir), "legacy"), []string{"weapon-sets"})
			if !legacy.Rules.WeaponSets() || legacy.Rules.Listens(rules.Weapon) {
				t.Fatal("the old package must still enable the fork panel")
			}
			hands := load([]string{"hands"}).Rules.WithWeaponSets()
			if hands.WeaponSets() || hands.Params().WeaponSets != 1 {
				t.Fatal("a script must take control without erasing the configured weapon rule")
			}
			both, err := mod.Resolve(dir, []string{"hands", "weapon-sets"})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Load(both, base, nil, Options{}); err == nil {
				t.Fatal("two weapon panels were enabled")
			}
			demo := load([]string{"rotation"})
			if demo.Rules.Decision(rules.Casting).Decide == nil || demo.Rules.PartyTactics() {
				t.Fatal("the script example must work independently")
			}
		})
	}
}

func checkFighterSets(t *testing.T, pair Result) {
	t.Helper()
	fields := pair.Rules.LiveFields()
	values := make(map[string]int32)
	for _, field := range fields {
		values[field.Key] = field.Default
	}
	sword := rules.HandSet{Ready: true, Allowed: true, Reach: 1}
	bow := rules.HandSet{Ready: true, Allowed: true, Reach: 6}
	e := rules.Event{Hero: rules.Unit{ID: 1, HP: 100, MaxHP: 100}, Distance: 4, WeaponPhase: "attack", Held: sword, Sets: [2]rules.HandSet{sword, bow}}
	e.Read = func(i int32) int32 { return values[fields[i].Key] }
	decide := pair.Rules.Decision(rules.Weapon).Decide
	expect := func(name string, want int64) {
		t.Helper()
		e.Change = &rules.Change{}
		if got := decide(e, false); got != want {
			t.Fatalf("%s picked %d, want %d", name, got, want)
		}
		if e.Change.Set {
			values[fields[e.Change.Field].Key] = e.Change.Value
		}
	}
	expect("manual by default", 0)
	values["mode"] = 1
	expect("distant", 2)
	e.Distance = 1
	e.Held = bow
	expect("adjacent", 1)
	e.WeaponPhase = "idle"
	e.Sets = [2]rules.HandSet{bow, sword}
	expect("reversed sets", 2)
	e.Sets = [2]rules.HandSet{sword, bow}
	e.Held = sword
	values["mode"], values["magic"], values["low"] = 2, 1, 40
	e.Casting = true
	expect("visible caster", 2)
	e.Casting = false
	e.Hero.HP = 39
	expect("low health", 2)
	e.Held = bow
	e.Sets[1].Worn = true
	e.Hero.HP = 49
	expect("healing, keep II", 0)
	e.Hero.HP = 50
	expect("recovered", 1)
	e.WeaponPhase = "attack"
	e.Sets[1].Worn = false
	e.Sets[0].Allowed = false
	e.Held = e.Sets[0]
	expect("ordered flyer", 2)
	e.Sets[1].Ready = false
	expect("missing bow", 0)
	e.Sets[0], e.Sets[1] = bow, sword
	e.Sets[1].Allowed = false
	e.Hero.HP = 25
	expect("legality before health", 1)
	index := slices.IndexFunc(pair.Views, func(entry modui.Entry) bool { return entry.Mod == "weapon-sets" })
	if index < 0 || pair.Views[index].Hero != "fighter" || pair.Views[index].Place != "hero" || !pair.Views[index].Key {
		t.Fatal("no fighter window and shortcut", pair.Views)
	}
	page := pair.Views[index]
	view := modui.View{Snapshot: modui.Snapshot{HasHero: true, Hero: e.Hero, Live: make([]int32, len(fields))}}
	if _, err := page.Fill(view); err != nil {
		t.Fatal(err)
	}
	if action, err := page.Press(view, "swap", 0); err != nil || action.Kind != "swap" {
		t.Fatal("swap button", action, err)
	}
}
