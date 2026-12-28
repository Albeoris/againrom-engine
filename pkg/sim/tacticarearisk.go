package sim

import "slices"

func (p *castPlanner) areaPayload(rule SpellRule, power int32, ti, source, hp int) (low int, mean int64, high int) {
	w := p.w
	arm := areaRow(rule.arm())
	if arm.poison {
		r, _ := p.protection(ti, 2)
		m := poisonMagnitudeUnder(w.spellRow(), w.rules, rule, power, 1)
		loss := int(max(0, poisonDamage(m, int32(r))))
		return loss, int64(loss) * damageScale, loss
	}
	if !rule.Damaging {
		return 0, 0, 0
	}
	if arm.footprint {
		rule, power = w.areaBodyRule(rule, w.entities[ti].TokenSize, power)
	}
	r, _ := p.protection(ti, rule.School)
	return p.impactEstimate(source, rule, power, r, hp)
}

func (p *castPlanner) cloudPulses(rule SpellRule, power int32) int {
	life := spellDurationOf(p.w.spellRow(), p.w.rules, rule, power, durationArea)
	return (int(life) + cloudPulseTicks - 2) / cloudPulseTicks
}

func (p *castPlanner) areaWorst(rule SpellRule, power int32, cells []uint16, ti, source int) int {
	w := p.w
	v := &w.entities[ti]
	_, _, high := p.areaPayload(rule, power, ti, source, unknownHitPoints)
	side := int(footprintSide(v.TokenSize))
	contacts := min(len(cells), side*side)
	switch areaModeFor(rule) {
	case areaModeCloud:
		pulses := p.cloudPulses(rule, power)
		if areaRow(rule.arm()).poison {
			duration := spellDurationOf(w.spellRow(), w.rules, rule, power, durationEffect)
			return high * (int(duration)/8 + pulses*3)
		}
		contacts *= pulses
	case areaModeRing:
		if ringStageDraws(rule.arm()) {
			contacts = ringStageCount(rule.arm())
		} else if v.stepping() {
			contacts *= ringStageCount(rule.arm())
		}
	}
	return contacts * high
}

func (p *castPlanner) allyRisk(rule SpellRule, power int32, cells []uint16, ti int, settings MageTactics) (int, bool) {
	w := p.w
	v := &w.entities[ti]
	if !rule.Damaging && !areaRow(rule.arm()).poison {
		return 0, false
	}
	protection, known := p.protection(ti, rule.School)
	if !known || p.knowledge(ti) < 1 {
		return 0, false
	}
	worst := p.areaWorst(rule, power, cells, ti, p.ci)
	if worst == 0 {
		return 0, true
	}
	caster := &w.entities[p.ci]
	if settings.Safety == 0 || !w.ownOrAllied(caster, v) || v.MaxHP <= 0 {
		return 0, false
	}
	for _, fi := range p.friends {
		f := &w.entities[fi]
		if f.HasEscortTarget && f.EscortTarget == v.ID && f.Owner == caster.Owner {
			return 0, false
		}
	}
	hp, total := int64(v.HP), int64(v.MaxHP)
	incoming := int64(worst) + int64(p.reserved(ti))
	for _, effect := range w.attached {
		if effect.Target == v.ID && effect.Mode&EffectContinuous != 0 && areaRow(w.spellArm(effect.Spell)).poison {
			water, ok := p.protection(ti, 2)
			if !ok {
				return 0, false
			}
			incoming += max(0, poisonDamage(effect.Magnitude, int32(water))) * int64(effect.Remaining/8)
		}
	}
	if incoming >= hp || incoming*100 > hp*int64(settings.Risk) || (hp-incoming)*100 < total*int64(settings.Floor) {
		return 0, false
	}
	resist := protection >= int16(settings.Resist)
	healthy := hp*100 >= total*int64(settings.Health)
	accepted := resist || healthy
	switch settings.Gate {
	case 1:
		accepted = resist && healthy
	case 2:
		accepted = resist
	case 3:
		accepted = healthy
	}
	return worst, accepted
}

func (w *World) safeAreaRelease(ci int, rule SpellRule, power int32, at CellPoint) bool {
	if !TacticalArea(rule) || rule.ID == 0 || rule.ID > BookIDs {
		return true
	}
	c := &w.entities[ci]
	reach := cellOf(c).chebyshevTo(cell{at.X, at.Y}) + max(5, int64(rule.Radius)) + 12
	p := w.releaseView(ci, reach)
	m := c.Tactics.Mage.WithSpell(c.Tactics.Spells[rule.ID-1])
	p.area = areaSearch{rule: rule, power: power, settings: m, paths: make(map[int]areaPath)}
	cells := p.areaCells(rule, power, CellPoint{c.X, c.Y}, at)
	if TacticalWall(rule) {
		rating := p.scoreWall(at, cells)
		return rating.score > 0 && len(rating.hits) >= int(c.Tactics.Spells[rule.ID-1].MinTargets)
	}
	_, ok := p.areaSafe(cells, p.impactTime(rule, power, at))
	return ok
}

func (p *castPlanner) areaSafe(cells []uint16, eta int) (benefit int64, ok bool) {
	w := p.w
	a := &p.area
	rule, power := a.rule, a.power
	if len(cells) == 0 {
		return 0, false
	}
	mode := areaModeFor(rule)
	horizon := eta
	if mode != areaModeBlast {
		horizon += min(96, int(spellDurationOf(w.spellRow(), w.rules, rule, power, durationArea)))
	}
	for _, ti := range p.friends {
		v := &w.entities[ti]
		if mode == areaModeCloud && v.Domain == DomainAir {
			continue
		}
		path := p.forecast(ti)
		if !path.touches(cells, v.TokenSize, horizon) || !w.areaHitAllowed(p.ci, rule, *v) {
			continue
		}
		if TacticalSacrifice(rule) && (ti == p.ci || p.sacrificeExposed(ti, eta)) {
			return 0, false
		}
		cost, ok := p.allyRisk(rule, power, cells, ti, a.settings)
		if !ok {
			return 0, false
		}
		benefit -= int64(cost) * damageScale
		if !p.releasing && a.settings.Combos == 0 && TacticalOverlap(rule) && !areaRow(rule.arm()).attaches {
			benefit += p.overlapCost(rule, power, cells, ti, path.at(eta), eta)
		}
	}
	if rule.Damaging && mode != areaModeCloud && len(w.structureSlots) > 0 {
		caster := w.entities[p.ci].Owner
		for _, k := range cells {
			if si, ok := w.structureSlots[k]; ok && si >= 0 {
				s := &w.structures[si]
				if s.MaxHealth > 0 && (caster == s.Owner || !w.relations.Hostile(caster, s.Owner)) {
					return 0, false
				}
			}
		}
	}
	return benefit, true
}

func (p *castPlanner) scoreArea(at CellPoint, cells []uint16) areaRating {
	w := p.w
	a := &p.area
	rule, power := a.rule, a.power
	eta := p.impactTime(rule, power, at)
	benefit, ok := p.areaSafe(cells, eta)
	if !ok {
		return areaRating{}
	}
	result := areaRating{score: benefit}
	mode := areaModeFor(rule)
	for _, ti := range p.foes {
		t := &w.entities[ti]
		if mode == areaModeCloud && t.Domain == DomainAir {
			continue
		}
		path := p.forecast(ti)
		if a.settings.Lead == 1 {
			path.last = 0
		}
		point := path.at(eta)
		hits := footprintHits(cells, point, t.TokenSize)
		if hits == 0 && (mode != areaModeCloud || path.last == 0) || !w.areaHitAllowed(p.ci, rule, *t) || !spellTargetable(*t, rule) {
			continue
		}
		limit := p.hp(ti)
		if limit <= 0 {
			continue
		}
		low, mean, _ := p.areaPayload(rule, power, ti, p.ci, limit)
		amount := mean * int64(hits)
		switch mode {
		case areaModeCloud:
			amount = p.cloudValue(rule, power, ti, cells, path, eta, mean)
		case areaModeRing:
			if ringStageDraws(rule.arm()) {
				amount = amount * int64(ringStageCount(rule.arm())) / ((meteorStormSpan + 1) * (meteorStormSpan + 1))
			}
		}
		if amount <= 0 {
			continue
		}
		amount = min(amount, int64(limit)*damageScale)
		lethal := mode == areaModeBlast && path.last == 0 && low*hits >= limit
		result.hits = append(result.hits, areaHit{unit: ti, score: amount, lethal: lethal})
		result.score += amount
		if a.settings.Combos == 0 && TacticalOverlap(rule) {
			result.score -= p.overlapCost(rule, power, cells, ti, point, eta)
		}
	}
	return result
}

func (p *castPlanner) cloudValue(rule SpellRule, power int32, ti int, cells []uint16, path areaPath, eta int, mean int64) int64 {
	w := p.w
	arm := areaRow(rule.arm())
	t := &w.entities[ti]
	pulses := p.cloudPulses(rule, power)
	contacts := 0
	for i := 0; i < min(4, pulses); i++ {
		contacts += footprintHits(cells, path.at(eta+i*cloudPulseTicks), t.TokenSize)
	}
	if contacts == 0 {
		return 0
	}
	if arm.attaches {
		if w.HasEffectSpell(t.ID, rule.ID) {
			return 0
		}
		if !arm.poison {
			return int64(8+min(4, contacts)*2) * damageScale
		}
		duration := spellDurationOf(w.spellRow(), w.rules, rule, power, durationEffect)
		contacts = min(8, int(duration)/8+2*(contacts-1))
		if !w.spellRow().second(rule).skipsFirstHealth {
			contacts++
		}
	}
	return mean * int64(contacts)
}

func (p *castPlanner) overlapCost(rule SpellRule, power int32, cells []uint16, ti int, at CellPoint, eta int) int64 {
	w := p.w
	if areaModeFor(rule) == areaModeBlast && !w.blastHasPositiveSpread(cellEffect{Power: uint16(power)}, rule) {
		return 0
	}
	v := &w.entities[ti]
	hostile := w.hostileTo(&w.entities[p.ci], v)
	overlaps := func(x, y int32) bool {
		return footprintsOverlap(at.X, at.Y, v.TokenSize, x, y, 1) && containsKey(cells, cellKey(x, y))
	}
	var cost int64
	count := func(old SpellRule, strength int32, remaining int) {
		if remaining <= 0 || !areaLayerConflict(rule.arm(), old.arm()) || !hostile && rule.arm() == old.arm() {
			return
		}
		if areaRow(old.arm()).attaches && w.HasEffectSpell(v.ID, old.ID) {
			return
		}
		_, avg, _ := p.areaPayload(old, strength, ti, -1, p.hp(ti))
		if !old.Damaging && !areaRow(old.arm()).poison {
			avg = 4 * damageScale
		}
		pulses := min(4, (remaining+cloudPulseTicks-1)/cloudPulseTicks)
		if areaRow(old.arm()).poison {
			pulses *= 2
		}
		cost += min(int64(p.hp(ti))*damageScale, int64(pulses)*avg)
	}
	for _, d := range p.pending {
		if !d.rule.Area || !areaLayerConflict(rule.arm(), d.rule.arm()) {
			continue
		}
		if !slices.ContainsFunc(d.cells, func(k uint16) bool {
			return overlaps(keyCell(k))
		}) {
			continue
		}
		if d.rule.ID == rule.ID && areaModeFor(rule) == areaModeCloud {
			if hostile {
				return unknownHitPoints * damageScale
			}
			continue
		}
		count(d.rule, d.power, int(spellDurationOf(w.spellRow(), w.rules, d.rule, d.power, durationArea)))
	}
	for _, layer := range p.fields() {
		if layer.Mode != areaModeCloud || int(layer.Remaining) <= eta {
			continue
		}
		for _, pos := range layer.Cells {
			if overlaps(pos[0], pos[1]) {
				if old, ok := w.findSpell(uint32(layer.Spell)); ok {
					count(old, int32(layer.Power), int(layer.Remaining)-eta)
				}
				break
			}
		}
	}
	return cost
}
