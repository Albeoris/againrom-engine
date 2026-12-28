package sim

import "fmt"

const practiceDenominator = 20

// WeaponPractice preserves old save remainders. Combat scripts award whole XP.
type WeaponPractice [skillSlots - 1]uint8

func (p WeaponPractice) Valid() bool {
	for _, v := range p {
		if v >= practiceDenominator {
			return false
		}
	}
	return true
}

func (p *WeaponPractice) UnmarshalJSON(raw []byte) error {
	values, err := currentROM2Rows[*uint8](raw, len(p))
	if err != nil || len(values) != len(p) {
		return fmt.Errorf("sim: invalid weapon practice count")
	}
	var next WeaponPractice
	for i, v := range values {
		if v == nil || *v >= practiceDenominator {
			return fmt.Errorf("sim: invalid weapon practice at slot %d", i+1)
		}
		next[i] = *v
	}
	*p = next
	return nil
}

const weaponPracticeFormVersion byte = 184

var weaponPracticeRows = entityFact{
	version: weaponPracticeFormVersion,
	what:    "weapon practice",
	size:    entityIndexLen + len(WeaponPractice{}),
	held: func(w *World, i int) bool {
		return w.entities[i].WeaponPractice != (WeaponPractice{})
	},
	put: func(e *Entity, b []byte) []byte {
		return append(b, e.WeaponPractice[:]...)
	},
	take: func(_ *World, e *Entity, row []byte) bool {
		copy(e.WeaponPractice[:], row)
		return e.WeaponPractice.Valid() && e.WeaponPractice != (WeaponPractice{})
	},
}.section()
