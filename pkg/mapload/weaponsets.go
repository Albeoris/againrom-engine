package mapload

import "againrom/pkg/sim"

type WeaponSets struct {
	Rule                             sim.WeaponRule
	Held, HeldShield, Weapon, Shield uint32
}

func (s WeaponSets) Valid() bool {
	return s.Rule.Valid() && (s.Weapon != 0 || s.Shield == 0 && !s.Rule.UsingReserve)
}
