package game

import (
	"image"
	"slices"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

type weaponRule = sim.WeaponRule

func (s *weaponSwapState) setRule(id sim.EntityID, r weaponRule) {
	if s.rules == nil {
		s.rules = make(map[sim.EntityID]weaponRule)
	}
	s.rules[id] = r
}

func (mw *mapWorld) weaponSetsEnabled() bool {
	return mw != nil && mw.world != nil && mw.world.Rules().WeaponSets()
}

func (mw *mapWorld) weaponUser(id sim.EntityID) (mapload.PartyMember, bool) {
	member, ok := mw.swapMember(id)
	return member, ok && !member.Mage && mw.weaponSetsEnabled()
}

func (mw *mapWorld) weaponPanel(raw uint32) (ui.WeaponPanel, bool) {
	id := sim.EntityID(raw)
	if _, ok := mw.weaponUser(id); !ok {
		return ui.WeaponPanel{}, false
	}
	s := &mw.weaponSwap
	if !s.panelValid || s.panelID != id {
		worn, ok := mw.world.EquippedItems(id)
		if !ok {
			return ui.WeaponPanel{}, false
		}
		r := s.rules[id]
		cur := heldPair{weapon: worn[0], shield: worn[1]}
		spare := s.previous[id]
		panel := ui.WeaponPanel{First: mw.weaponPair(cur), Second: mw.weaponPair(spare), ActiveSecond: r.UsingReserve, Mode: r.Mode, Magic: r.Magic, HP: r.BelowPercent}
		if r.UsingReserve {
			panel.First, panel.Second = panel.Second, panel.First
		}
		s.panelID, s.panel, s.panelValid = id, panel, true
	}
	panel := s.panel
	if e, ok := mw.entity(id); ok && mw.world.Rules().PartyTactics() {
		m := mw.autocastShown(e).Tactics.Mage
		panel.PreserveHiding = m.PreserveHiding
		panel.EscortDistance, panel.ResolvedDistance = m.EscortDistance, m.ResolvedValues()[15]
	}
	return panel, true
}

func (mw *mapWorld) weaponPair(p heldPair) ui.WeaponPair {
	var pair ui.WeaponPair
	if mw.invIconCache == nil {
		mw.invIconCache = make(map[data.ItemCode]*image.RGBA)
	}
	icon := func(it sim.ItemInstance) *image.RGBA {
		if it.Empty() {
			return nil
		}
		face := mapload.ItemFace(mw.invParty.table, it)
		img, _ := itemIcon(mw.archive(), mw.invParty.table, face, mw.invIconCache)
		return img
	}
	pair.Weapon, pair.Shield = icon(p.weapon), icon(p.shield)
	if !p.weapon.Empty() {
		pair.TwoHanded = !mapload.WeaponAllowsShield(mapload.CodeOf(p.weapon), mw.invParty.table)
		pair.Name = itemName(mapload.ItemFace(mw.invParty.table, p.weapon), mw.invParty.table)
	}
	return pair
}

func cycleChoice[T comparable](choices []T, cur T, back bool) T {
	i := slices.Index(choices, cur)
	if back {
		i += len(choices) - 1
	} else {
		i++
	}
	return choices[i%len(choices)]
}

func (mw *mapWorld) chooseWeapon(raw uint32, action ui.WeaponAction) {
	id := sim.EntityID(raw)
	m, ok := mw.weaponUser(id)
	if !ok {
		return
	}
	mw.observeWeapons()
	s := &mw.weaponSwap
	r := s.rules[id]
	spare := s.previous[id]
	switch action {
	case ui.WeaponSwitch:
		if spare.weapon.Empty() {
			return
		}
		s.setRule(id, r)
		mw.swapWeapons([]uint32{raw})
		return
	case ui.WeaponModePrev, ui.WeaponModeNext:
		r.Mode = cycleChoice([]uint8{0, 1, 2}, r.Mode, action == ui.WeaponModePrev)
	case ui.WeaponMagicPrev, ui.WeaponMagicNext:
		r.Magic = cycleChoice([]uint8{0, 1, 2, 3, 4, 5}, r.Magic, action == ui.WeaponMagicPrev)
	case ui.WeaponHPPrev, ui.WeaponHPNext:
		r.BelowPercent = cycleChoice([]uint8{0, 25, 40, 50, 75}, r.BelowPercent, action == ui.WeaponHPPrev)
	case ui.WeaponReverse:
		if spare.weapon.Empty() {
			return
		}
		r.UsingReserve = !r.UsingReserve
	case ui.WeaponNext, ui.WeaponPrev, ui.ShieldNext, ui.ShieldPrev:
		if mw.inventoryOrderPending(id) || s.swapping(id) {
			return
		}
		shield := action == ui.ShieldNext || action == ui.ShieldPrev
		back := action == ui.WeaponPrev || action == ui.ShieldPrev
		if shield {
			if spare.weapon.Empty() || !mapload.WeaponAllowsShield(mapload.CodeOf(spare.weapon), mw.invParty.table) {
				return
			}
			spare.shield = mw.cycleWeapon(id, m, 2, spare.shield, back)
		} else {
			spare.weapon = mw.cycleWeapon(id, m, 1, spare.weapon, back)
			if spare.weapon.Empty() || !mapload.WeaponAllowsShield(mapload.CodeOf(spare.weapon), mw.invParty.table) {
				spare.shield = sim.ItemInstance{}
			}
		}
		if spare.weapon.Empty() {
			delete(s.previous, id)
			r.UsingReserve = false
		} else {
			s.previous[id] = spare
		}
	default:
		return
	}
	s.panelValid = false
	s.setRule(id, r)
	delete(s.auto, id)
}

func (s *weaponSwapState) swapping(id sim.EntityID) bool {
	return slices.ContainsFunc(s.plans, func(p weaponSwapPlan) bool { return p.id == id })
}

func (mw *mapWorld) cycleWeapon(id sim.EntityID, m mapload.PartyMember, slot int, cur sim.ItemInstance, back bool) sim.ItemInstance {
	items := []sim.ItemInstance{{}}
	if shield := mw.weaponSwap.seen[id].shield; slot == 2 && !shield.Empty() {
		items = append(items, shield)
	}
	stacks, _ := mw.world.CarriedStacks(id)
	worn := mw.weaponSwap.seen[id].weapon
	for _, st := range stacks {
		it := st.ItemInstance
		if st.Count == 0 || it.Empty() || !mw.swapWears(m, it, slot) || slot == 1 && sim.SameUnit(worn, it, sim.UnitWorn) {
			continue
		}
		if !slices.ContainsFunc(items, func(other sim.ItemInstance) bool { return sim.SameUnit(other, it, sim.UnitWorn) }) {
			items = append(items, it)
		}
	}
	n := slices.IndexFunc(items, func(it sim.ItemInstance) bool { return sim.SameUnit(cur, it, sim.UnitWorn) })
	n = max(0, n)
	if back {
		n += len(items) - 1
	} else {
		n++
	}
	return items[n%len(items)]
}

func (mw *mapWorld) prepareWeaponOrders() {
	if len(mw.weaponSwap.rules) == 0 || !mw.weaponSetsEnabled() {
		return
	}
	mw.planWeaponOrders(false)
	mw.advanceWeaponSwaps()
}

func (mw *mapWorld) observeHands(id sim.EntityID, old, cur heldPair, had bool) {
	s := &mw.weaponSwap
	s.seen[id] = cur
	if s.panelID == id {
		s.panelValid = false
	}
	if !had {
		return
	}
	r, pinned := s.rules[id]
	pinned = pinned && mw.weaponSetsEnabled()
	if pinned && !s.swapping(id) {
		mw.holdWeaponChoice(id)
	}
	if sim.SameUnit(old.weapon, cur.weapon, sim.UnitWorn) {
		return
	}
	// The new reach takes effect after the equip step. Keep the attack on the ordinary command queue.
	for i := range s.plans {
		p := &s.plans[i]
		if p.id != id || p.attack == nil || !sim.SameUnit(cur.weapon, p.want.weapon, sim.UnitWorn) {
			continue
		}
		newer := func(c sim.Command) bool { return c.Entity == id && !sim.CommandClassOf(c.Kind).ChangesInventory }
		if !slices.ContainsFunc(mw.ordersNotCarried(), newer) {
			mw.queueListed(*p.attack)
		}
		p.attack = nil
	}
	if !old.weapon.Empty() && (!pinned || s.previous[id].weapon.Empty() || sim.SameUnit(cur.weapon, s.previous[id].weapon, sim.UnitWorn)) {
		s.previous[id] = old
		if pinned {
			r.UsingReserve = !r.UsingReserve
			s.setRule(id, r)
		}
	}
}

func (mw *mapWorld) checkReserve(id sim.EntityID, cur heldPair) {
	s := &mw.weaponSwap
	spare, ok := s.previous[id]
	if !ok {
		return
	}
	if mw.packIndex(id, spare.weapon) < 0 {
		delete(s.previous, id)
		delete(s.auto, id)
		if r, set := s.rules[id]; set {
			r.UsingReserve = false
			s.setRule(id, r)
		}
	} else if !spare.shield.Empty() && !sim.SameUnit(cur.shield, spare.shield, sim.UnitWorn) && mw.packIndex(id, spare.shield) < 0 {
		spare.shield = sim.ItemInstance{}
		s.previous[id] = spare
	} else {
		return
	}
	if s.panelID == id {
		s.panelValid = false
	}
}
