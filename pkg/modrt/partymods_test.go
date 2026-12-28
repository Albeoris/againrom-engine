package modrt

import (
	"path/filepath"
	"testing"

	"againrom/pkg/mod"
	"againrom/pkg/rules"
)

func TestPartyModProfiles(t *testing.T) {
	dir := filepath.Join("..", "..", "docs", "mods", "examples")
	ids := []string{"party-tactics", "weapon-sets", "clear-path", "weapon-practice"}
	for _, base := range []string{"rom1-ru", "rom2-ru", "rom1-en", "rom2-en"} {
		t.Run(base, func(t *testing.T) {
			load := func(which []string) Result {
				t.Helper()
				entries, err := mod.Resolve(dir, which)
				if err != nil {
					t.Fatal(err)
				}
				r, err := Load(entries, base, nil, Options{})
				if err != nil {
					t.Fatal(err)
				}
				return r
			}
			if !load(nil).Rules.IsDefault() {
				t.Fatal("empty list changed the rules")
			}
			flags := func(r rules.Rules) []bool {
				return []bool{r.PartyTactics(), r.WeaponSets(), r.ClearPath(), r.Listens(rules.AttackFinished)}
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
