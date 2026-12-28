package game

import (
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

func (mw *mapWorld) keepWeaponSets(carried []mapload.PartyMember) {
	if !mw.weaponSetsEnabled() {
		return
	}
	for i := range carried {
		p := &carried[i]
		p.WeaponSets = mapload.WeaponSets{}
		for j, id := range mw.mission.ids {
			if j >= len(mw.mission.party) || mw.mission.party[j].ID != p.ID {
				continue
			}
			rule, ok := mw.weaponSwap.rules[id]
			if ok {
				worn, _ := mw.world.EquippedItems(id)
				spare := mw.weaponSwap.previous[id]
				p.WeaponSets = mapload.WeaponSets{Rule: rule, Held: worn[0].EquipmentMark(), HeldShield: worn[1].EquipmentMark(), Weapon: spare.weapon.EquipmentMark(), Shield: spare.shield.EquipmentMark()}
			}
			break
		}
	}
}

func (mw *mapWorld) restorePartyWeapons() {
	for i, id := range mw.mission.ids {
		if i >= len(mw.mission.party) {
			break
		}
		sets := mw.mission.party[i].WeaponSets
		if sets == (mapload.WeaponSets{}) || !sets.Rule.Valid() {
			continue
		}
		if _, ok := mw.weaponUser(id); !ok {
			continue
		}
		var pair heldPair
		if sets.Weapon != 0 {
			worn, _ := mw.world.EquippedItems(id)
			if worn[0].EquipmentMark() == sets.Weapon {
				sets.Weapon, sets.Shield = sets.Held, sets.HeldShield
				sets.Rule.UsingReserve = !sets.Rule.UsingReserve
			}
			if worn[1].EquipmentMark() == sets.Shield {
				pair.shield = worn[1]
			}
			stacks, _ := mw.world.CarriedStacks(id)
			for _, st := range stacks {
				if st.Count == 0 {
					continue
				}
				mark := st.EquipmentMark()
				switch {
				case sets.Weapon != 0 && mark == sets.Weapon:
					pair.weapon = st.Instance()
				case sets.Shield != 0 && mark == sets.Shield:
					pair.shield = st.Instance()
				}
			}
		}
		if !pair.weapon.Empty() {
			if mw.weaponSwap.previous == nil {
				mw.weaponSwap.previous = make(map[sim.EntityID]heldPair)
			}
			mw.weaponSwap.previous[id] = pair
		} else {
			sets.Rule.UsingReserve = false
		}
		mw.weaponSwap.setRule(id, sets.Rule)
	}
}
