package sim

import "slices"

type plannedImpact struct {
	rule      SpellRule
	power     int32
	from, at  CellPoint
	cells     []uint16
	target    EntityID
	source    int
	remaining int
	charging  bool
}

type castPlanner struct {
	w             *World
	ci            int
	landing       *Entity
	position      *positionSearch
	releasing     bool
	foes, friends []int
	pending       []plannedImpact
	sight         autoChoiceSight
	area          areaSearch
	cards         map[int]int
	left, risk    map[int]int
	foeCasts      map[int]bookCast
	rays          []int
}

func (p *castPlanner) caster() *Entity {
	if p.landing != nil {
		return p.landing
	}
	return &p.w.entities[p.ci]
}

func (w *World) castView(ci int, reach int64) *castPlanner {
	return w.planView(ci, reach, false)
}

func (w *World) releaseView(ci int, reach int64) *castPlanner {
	return w.planView(ci, reach, true)
}

func (w *World) planView(ci int, reach int64, releasing bool) *castPlanner {
	p := &castPlanner{w: w, ci: ci, releasing: releasing, cards: make(map[int]int), left: make(map[int]int), risk: make(map[int]int), foeCasts: make(map[int]bookCast)}
	c := &w.entities[ci]
	for ti := range w.entities {
		e := &w.entities[ti]
		if e.OffMap || !e.Alive() && !e.Downed() || cellOf(c).chebyshevTo(cellOf(e)) > reach+int64(footprintSide(e.TokenSize)) {
			continue
		}
		if !w.autoChoiceSees(ci, ti, &p.sight) {
			continue
		}
		p.cards[ti] = w.CardKnowledge(c.Owner, *e)
		if e.Owner != c.Owner && w.hostileTo(c, e) {
			if e.Alive() {
				p.foes = append(p.foes, ti)
			}
		} else {
			p.friends = append(p.friends, ti)
		}
	}
	for _, cast := range w.bookCasts {
		if cast.Phase != bookCharging || releasing && cast.Caster == c.ID {
			continue
		}
		i := indexOfEntity(w.entities, cast.Caster)
		if i < 0 {
			continue
		}
		source := &w.entities[i]
		f := cast.flight()
		if !w.ownOrAllied(c, source) {
			if _, ok := p.cards[i]; ok && w.hostileTo(c, source) {
				p.foeCasts[i] = cast
			}
			continue
		}
		rule, power, refusal := w.bookCastRow(*source, uint32(f.Spell), f.AtCell)
		if refusal != "" || !goesAtFoes(rule) {
			continue
		}
		at := CellPoint{f.X, f.Y}
		if rule.Area && !f.AtCell {
			ti := indexOfEntity(w.entities, f.Target)
			if ti < 0 || !w.autoChoiceSees(ci, ti, &p.sight) {
				continue
			}
			at.X, at.Y = w.unitAimCell(&w.entities[ti])
		}
		p.addImpact(plannedImpact{rule: rule, power: power, source: i, from: CellPoint{source.X, source.Y}, at: at, target: f.Target, remaining: int(cast.Remaining), charging: true})
	}
	for _, d := range w.deliveries {
		if !d.HasCaster || !goesAtFoes(d.Rule) || !d.AtCell && d.TargetKind != AttackTargetUnit {
			continue
		}
		i := indexOfEntity(w.entities, d.Caster)
		if i >= 0 && w.ownOrAllied(c, &w.entities[i]) {
			p.addImpact(plannedImpact{rule: d.Rule, power: d.Power, source: i, from: CellPoint{d.FromX, d.FromY}, at: CellPoint{d.X, d.Y}, target: d.Target, remaining: int(d.Remaining)})
		}
	}
	return p
}

func (p *castPlanner) addImpact(d plannedImpact) {
	if d.rule.Area {
		d.cells = p.areaCells(d.rule, d.power, d.from, d.at)
	}
	p.pending = append(p.pending, d)
}

func (p *castPlanner) knowledge(ti int) int {
	if n, ok := p.cards[ti]; ok {
		return n
	}
	return p.w.CardKnowledge(p.w.entities[p.ci].Owner, p.w.entities[ti])
}

func (p *castPlanner) protection(ti int, school uint8) (int16, bool) {
	if school == 0 || school > 5 {
		return 0, true
	}
	if p.knowledge(ti) < 6 {
		return 0, false
	}
	return int16(p.w.entities[ti].Protection[school-1]), true
}

const unknownHitPoints = 1 << 30

func (p *castPlanner) hp(ti int) int {
	if hp, ok := p.left[ti]; ok {
		return hp
	}
	if p.knowledge(ti) < 1 {
		return unknownHitPoints
	}
	w := p.w
	e := &w.entities[ti]
	hp := max(0, int(e.HP))
	if e.Owner != w.entities[p.ci].Owner && w.hostileTo(&w.entities[p.ci], e) {
		for _, d := range p.pending {
			protection, known := p.protection(ti, d.rule.School)
			if !known || !d.rule.Damaging && !spellArmOf(d.rule.arm()).drain {
				continue
			}
			if d.rule.Area {
				if areaModeFor(d.rule) != areaModeBlast || footprintSide(e.TokenSize) != 1 || e.Transit != 0 || !slices.Contains(d.cells, cellKey(e.X, e.Y)) || !w.areaHitAllowed(d.source, d.rule, *e) {
					continue
				}
			} else if d.target != e.ID {
				continue
			}
			low, _, _ := p.impactEstimate(d.source, d.rule, d.power, protection, hp)
			hp -= low
		}
	}
	if p.left != nil {
		p.left[ti] = hp
	}
	return hp
}

func (p *castPlanner) fields() []CellEffect {
	if p.area.layers == nil {
		p.area.layers = p.w.CellEffects()
	}
	return p.area.layers
}

func (p *castPlanner) hostileDelivery(d spellDelivery) (int, bool) {
	i := indexOfEntity(p.w.entities, d.Caster)
	return i, i >= 0 && p.w.hostileTo(&p.w.entities[p.ci], &p.w.entities[i]) && p.w.autoChoiceSees(p.ci, i, &p.sight)
}

func (p *castPlanner) cloudThreat(ti int, harmful func(SpellRule, CellEffect) bool) bool {
	w := p.w
	e := &w.entities[ti]
	if e.Domain == DomainAir {
		return false
	}
	for _, layer := range p.fields() {
		if layer.Mode != areaModeCloud || layer.Remaining == 0 || len(layer.Cells) == 0 {
			continue
		}
		if layer.Reach > 0 && cellOf(e).chebyshevTo(cell{layer.X, layer.Y}) > int64(layer.Reach)+int64(footprintSide(e.TokenSize))-2 {
			continue
		}
		rule, ok := w.findSpell(uint32(layer.Spell))
		if !ok || !rule.Damaging && !areaRow(rule.arm()).poison {
			continue
		}
		for _, pos := range layer.ShownCells() {
			if entityCoversCell(e, pos[0], pos[1]) {
				if harmful(rule, layer) {
					return true
				}
				break
			}
		}
	}
	return false
}

func (p *castPlanner) exposed(ti int) bool {
	w := p.w
	e := &w.entities[ti]
	if p.cloudThreat(ti, func(rule SpellRule, _ CellEffect) bool {
		resist, known := p.protection(ti, rule.School)
		return !known || resist < 100
	}) {
		return true
	}
	for _, d := range w.deliveries {
		if !d.Rule.Damaging && !areaRow(d.Rule.arm()).poison && !spellArmOf(d.Rule.arm()).drain {
			continue
		}
		si := -1
		if d.HasCaster {
			var seen bool
			si, seen = p.hostileDelivery(d)
			if si >= 0 && !seen {
				continue
			}
		}
		if d.Rule.Area {
			cells := p.areaCells(d.Rule, d.Power, CellPoint{d.FromX, d.FromY}, CellPoint{d.X, d.Y})
			if w.areaHitAllowed(si, d.Rule, *e) && p.areaTouches(d.Rule, cells, ti) {
				return true
			}
		} else if !d.AtCell && d.TargetKind == AttackTargetUnit && d.Target == e.ID {
			return true
		}
	}
	return false
}

func (p *castPlanner) reserved(ti int) int {
	if total, ok := p.risk[ti]; ok {
		return total
	}
	w := p.w
	e := &w.entities[ti]
	total := 0
	for _, d := range p.pending {
		if d.rule.Area && w.areaHitAllowed(d.source, d.rule, *e) && p.areaTouches(d.rule, d.cells, ti) {
			total += p.areaWorst(d.rule, d.power, d.cells, ti, d.source)
		}
	}
	if p.exposed(ti) {
		total = int(e.HP)
	}
	if p.risk != nil {
		p.risk[ti] = total
	}
	return total
}

const damageScale = 100

// Compare means in hundredths of HP. Guaranteed hits and worst cases stay in whole HP.
func forecastDamage(lo, hi int64, hp int, amount func(int64) int64) (low int, mean int64, high int) {
	capDamage := func(v int64) int64 {
		return min(int64(hp), max(0, amount(v)))
	}
	hi = max(lo, hi)
	low, high = int(capDamage(lo)), int(capDamage(hi))
	if low == high {
		return low, int64(low) * damageScale, high
	}
	span := hi - lo + 1
	samples := min(span, 64)
	var sum int64
	for j := int64(0); j < samples; j++ {
		sum += capDamage(lo + (2*j+1)*span/(2*samples))
	}
	return low, (sum*damageScale + samples/2) / samples, high
}

func (p *castPlanner) impactEstimate(ci int, rule SpellRule, power int32, protection int16, hp int) (int, int64, int) {
	lo, spread := p.w.payloadPair(ci, rule, power)
	if spellArmOf(rule.arm()).drain && !rule.Damaging {
		return forecastDamage(minimumHeal(lo), lo+spread, hp, func(v int64) int64 {
			return p.w.spellRow().drainAfter(v, int32(protection))
		})
	}
	return forecastDamage(lo, lo+spread, hp, func(v int64) int64 {
		return ResistedSpellDamage(v, protection)
	})
}

func (p *castPlanner) damage(rule SpellRule, power int32, ti int) (int, int64, int) {
	protection, _ := p.protection(ti, rule.School)
	return p.impactEstimate(p.ci, rule, power, protection, p.hp(ti))
}

func (p *castPlanner) rayCandidates() []int {
	if p.rays == nil {
		group := p.w.groupCandidates(p.w.castGroup(p.ci), false)
		p.rays = make([]int, 0, len(group))
		for _, ti := range group {
			if _, visible := p.cards[ti]; visible && p.w.entities[ti].Alive() {
				p.rays = append(p.rays, ti)
			}
		}
	}
	return p.rays
}
