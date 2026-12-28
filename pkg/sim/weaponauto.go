package sim

type SpellImpact struct {
	Target EntityID
	School uint8
}

func (item ItemInstance) SafeToSwap() bool {
	if item.SourceEquipment.EffectsUnsupported {
		return false
	}
	if hp, mp := itemPoolDelta(item, true); hp != 0 || mp != 0 {
		return false
	}
	for _, effect := range item.Effects {
		switch effect.Kind {
		case 2, 5, 7, 10:
			if ItemEffectScalar(effect) != 0 {
				return false
			}
		}
	}
	return true
}

type WeaponRule struct {
	Mode, Magic, BelowPercent uint8
	UsingReserve              bool
}

func (r WeaponRule) Valid() bool {
	return r.Mode <= 2 && r.Magic <= 5 && r.BelowPercent <= 100
}

type WeaponRange struct {
	Reach, AttackType int32
	Ranged            bool
}

type WeaponMemory struct {
	Held, Low       bool
	Quiet, Cooldown uint8
	Threats         [5]uint8
}

const (
	weaponQuiet    = 16
	weaponCooldown = 8
)

func (m WeaponMemory) Valid() bool {
	for _, ticks := range m.Threats {
		if ticks > SpellThreatTicks {
			return false
		}
	}
	return m.Quiet <= weaponQuiet && m.Cooldown <= weaponCooldown
}

func (m *WeaponMemory) Hold() {
	m.Held, m.Quiet = true, weaponQuiet
}

func (m *WeaponMemory) Advance() {
	if m.Quiet > 0 {
		m.Quiet--
	}
	if m.Cooldown > 0 {
		m.Cooldown--
	}
	for i := range m.Threats {
		if m.Threats[i] > 0 {
			m.Threats[i]--
		}
	}
}

func (w *World) weaponThreat(i int, rule WeaponRule, m WeaponMemory, sight *autoChoiceSight) bool {
	if rule.Magic == 0 {
		return false
	}
	school := rule.Magic - 1
	for slot, ticks := range m.Threats {
		if ticks != 0 && (school == 0 || int(school) == slot+1) {
			return true
		}
	}
	return w.incomingThreat(i, i, school, sight)
}

func (w *World) weaponOpponent(i int, sight *autoChoiceSight) int {
	e := &w.entities[i]
	if e.HasAttackTarget {
		if e.AttackTargetKind == AttackTargetUnit {
			if ti := indexOfEntity(w.entities, e.AttackTarget); ti >= 0 && w.standingFoe(e.Owner, &w.entities[ti]) && w.autoChoiceSees(i, ti, sight) {
				return ti
			}
		}
		return -1
	}
	foes, _ := w.foeCandidates(foeSweep{owner: e.Owner, skip: func(_ int, t *Entity) bool {
		return !t.HasAttackTarget || t.AttackTargetKind != AttackTargetUnit || t.AttackTarget != e.ID
	}, keep: func(ti int, t *Entity) bool {
		return t.Alive() && w.autoChoiceSees(i, ti, sight)
	}})
	nearest := -1
	var distance uint8
	for _, ti := range foes {
		if d := w.targetEdgeDistance(*e, w.entities[ti]); nearest < 0 || d < distance {
			nearest, distance = ti, d
		}
	}
	return nearest
}

func (r WeaponRange) shoots() bool {
	return r.AttackType == flyerBlowAttackType || r.Ranged
}

// A flyer needs an admissible shot even at melee distance.
func (w *World) airWeapon(i, ti int, pair [2]WeaponRange) (second, required bool) {
	if ti < 0 || w.entities[ti].Domain != DomainAir {
		return false, false
	}
	bow := w.flyerNeedsBow(w.entities[i], w.entities[ti])
	usable := func(r WeaponRange) bool {
		return r.shoots() && (!bow || r.AttackType == flyerBlowAttackType) && w.candidateCostWithin(i, ti, orderNone, r.Reach) != scoreSeed
	}
	first, other := usable(pair[0]), usable(pair[1])
	return other, first != other
}

func (w *World) secondWeaponInReach(i, ti int, pair [2]WeaponRange) bool {
	a, t := w.entities[i], w.entities[ti]
	first, second := pair[0].shoots(), pair[1].shoots()
	if first == second {
		return false
	}
	melee := pair[0]
	if first {
		melee = pair[1]
	}
	a.Reach = uint8(max(1, min(255, melee.Reach)))
	return first == w.blowInReach(a, t)
}

func (w *World) WeaponChoice(id EntityID, rule WeaponRule, m WeaponMemory, pair [2]WeaponRange, pending ...Command) (WeaponMemory, bool) {
	i := indexOfEntity(w.entities, id)
	if i < 0 || rule.Mode == 0 || !rule.Valid() || !w.rules.WeaponSets() {
		return m, false
	}
	e := &w.entities[i]
	if !e.Alive() || e.OffMap || isMage(*e) {
		return m, false
	}
	if len(pending) > 0 {
		if len(pending) != 1 || pending[0].Kind != KindAttack || pending[0].Entity != id || m.Held && m.Quiet != 0 || w.stoneCursed(i) {
			return m, false
		}
		ti := indexOfEntity(w.entities, EntityID(uint32(pending[0].X)))
		second, required := w.airWeapon(i, ti, pair)
		if !required || second == rule.UsingReserve || !w.standingFoe(e.Owner, &w.entities[ti]) || w.invisibleToActor(i, ti) {
			return m, false
		}
		m.Held, m.Quiet, m.Cooldown = false, weaponQuiet, weaponCooldown
		return m, true
	}
	var sight autoChoiceSight
	ti := w.weaponOpponent(i, &sight)
	magic := w.weaponThreat(i, rule, m, &sight)
	active := ti >= 0 || magic
	if active {
		if m.Quiet == 0 {
			m.Held = false
		}
		m.Quiet = weaponQuiet
	}
	threshold := int(rule.BelowPercent)
	if m.Low {
		threshold = min(100, threshold+10)
	}
	m.Low = rule.BelowPercent != 0 && int64(e.HP)*100 < int64(e.MaxHP)*int64(threshold)
	if m.Held || underCommand(*e) || e.HasEscortTarget || e.Retreat.Known || w.shortOfMove(i) || w.usingStructure(id) || w.stoneCursed(i) || !w.autoOrderMoment(i, true) {
		return m, false
	}
	second, required := w.airWeapon(i, ti, pair)
	if !required {
		emergency := m.Low || magic
		if !emergency && (m.Cooldown != 0 || !active && m.Quiet != 0) {
			return m, false
		}
		second = emergency || rule.Mode == 1 && ti >= 0 && w.secondWeaponInReach(i, ti, pair)
	}
	if second == rule.UsingReserve {
		return m, false
	}
	m.Cooldown = weaponCooldown
	return m, true
}
