package game

import (
	"slices"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
)

type weaponAutoState = sim.WeaponMemory

func (s *weaponSwapState) remember(id sim.EntityID, m weaponAutoState) {
	if m == (weaponAutoState{}) {
		delete(s.auto, id)
		return
	}
	if s.auto == nil {
		s.auto = make(map[sim.EntityID]weaponAutoState)
	}
	s.auto[id] = m
}

func (mw *mapWorld) holdWeaponChoice(id sim.EntityID) {
	s := &mw.weaponSwap
	if s.rules[id].Mode == 0 || !mw.weaponSetsEnabled() {
		return
	}
	m := s.auto[id]
	m.Hold()
	s.remember(id, m)
}

func (mw *mapWorld) noteWeaponThreats(report sim.Report) {
	s := &mw.weaponSwap
	if len(s.rules) == 0 || mw.mission == nil || !mw.weaponSetsEnabled() {
		return
	}
	for _, id := range mw.mission.ids {
		if m, ok := s.auto[id]; ok {
			m.Advance()
			s.remember(id, m)
		}
	}
	for _, hit := range report.SpellThreats {
		id := hit.Target
		r := s.rules[id]
		if r.Mode == 0 || r.Magic == 0 || !mw.playerMayManage(id, false) {
			continue
		}
		m := s.auto[id]
		if hit.School > 0 && int(hit.School) <= len(m.Threats) {
			m.Threats[hit.School-1] = sim.SpellThreatTicks
			s.remember(id, m)
		}
	}
}

func (mw *mapWorld) planWeaponOrders(pendingOnly bool) {
	s := &mw.weaponSwap
	if mw.stopped || mw.mission == nil || len(s.rules) == 0 || !mw.weaponSetsEnabled() {
		return
	}
	for _, id := range mw.mission.ids {
		r := s.rules[id]
		if r.Mode == 0 || s.swapping(id) {
			continue
		}
		at := -1
		for k, c := range mw.pending {
			if c.Entity == id && !(k < len(mw.pendingIgnored) && mw.pendingIgnored[k]) {
				at = k
			}
		}
		var pending []sim.Command
		if at >= 0 {
			if mw.pending[at].Kind != sim.KindAttack || mw.inventoryOrderPending(id) {
				continue
			}
			pending = mw.pending[at : at+1]
		} else if pendingOnly || slices.ContainsFunc(mw.ordersNotCarried(), func(c sim.Command) bool { return c.Entity == id }) {
			continue
		}
		member, ok := mw.weaponUser(id)
		if !ok {
			continue
		}
		cur, spare := s.seen[id], s.previous[id]
		if cur.weapon.Empty() || spare.weapon.Empty() || sim.SameUnit(cur.weapon, spare.weapon, sim.UnitWorn) {
			continue
		}
		active := mapload.CurrentItemWeapon(cur.weapon, mw.invParty.table)
		reserve := mapload.CurrentItemWeapon(spare.weapon, mw.invParty.table)
		if active == nil || reserve == nil {
			continue
		}
		if r.UsingReserve {
			active, reserve = reserve, active
		}
		pair := [2]sim.WeaponRange{
			{Reach: active.Range, AttackType: active.AttackType, Ranged: active.Ranged()},
			{Reach: reserve.Range, AttackType: reserve.AttackType, Ranged: reserve.Ranged()},
		}
		m, change := mw.world.WeaponChoice(id, r, s.auto[id], pair, pending...)
		if !change {
			s.remember(id, m)
			continue
		}
		if !mw.canSwapWeapons(id, member, cur, spare) {
			continue
		}
		plan := weaponSwapPlan{id: id, want: spare, issued: ^uint64(0), automatic: true}
		if at >= 0 {
			cmd, ok := mw.nextSwapCommand(&plan)
			if !ok || cmd.Kind != sim.KindEquip || cmd.Y != 1 {
				continue
			}
			item, ok := mw.packItem(id, cmd.X, spare.weapon.Code)
			if !ok {
				continue
			}
			attack := mw.pending[at]
			plan.attack = &attack
			plan.issued = mw.world.Tick()
			mw.pending[at] = cmd.ForItem(item)
		}
		s.remember(id, m)
		s.plans = append(s.plans, plan)
	}
}

func (mw *mapWorld) canSwapWeapons(id sim.EntityID, member mapload.PartyMember, current, next heldPair) bool {
	if mw.packIndex(id, next.weapon) < 0 || !mw.swapWears(member, next.weapon, 1) || !current.weapon.SafeToSwap() || !next.weapon.SafeToSwap() {
		return false
	}
	if !next.shield.Empty() && (!mapload.WeaponAllowsShield(mapload.CodeOf(next.weapon), mw.invParty.table) || !mw.swapWears(member, next.shield, 2)) {
		return false
	}
	if sim.SameUnit(current.shield, next.shield, sim.UnitWorn) {
		return true
	}
	return current.shield.SafeToSwap() && next.shield.SafeToSwap() && (next.shield.Empty() || mw.packIndex(id, next.shield) >= 0)
}
