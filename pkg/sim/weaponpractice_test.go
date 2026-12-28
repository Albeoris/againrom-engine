package sim

import "testing"

func TestWeaponPracticeContinuation(t *testing.T) {
	fighter := cbFighter(1, 4, 4, 1, 1)
	fighter.WeaponPractice = WeaponPractice{1, 2, 3, 4, 19}
	w := cbWorld(t, 1, fighter)
	raw := nstForm(t, w)
	env, ok := readWrapper(raw, weaponPracticeFormVersion)
	if !ok {
		t.Fatal("missing weapon practice rows")
	}
	var cold World
	if err := cold.UnmarshalBinary(raw); err != nil {
		t.Fatal(err)
	}
	if cold.entities[0].WeaponPractice != fighter.WeaponPractice {
		t.Fatal("lost prior practice balance")
	}
	raw[env.start+entityIndexLen] = 20
	if err := cold.UnmarshalBinary(raw); err == nil || cold.entities[0].WeaponPractice != fighter.WeaponPractice {
		t.Fatal("accepted corrupt balance or mutated world")
	}
}
