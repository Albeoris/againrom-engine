package sim

import "slices"

const positionRadius = 6
const assistRadius = 12

type castStep struct {
	at cell
	ok bool
}

type castGoal struct {
	rule  SpellRule
	power int32
	reach int64
	ti    int
	foe   tacticalEnemy
	aid   castChoice
}

// One flood prices all eligible casts. Commit only the first step so a
// new order or a change in the patient's health takes effect at the next cell.
type positionSearch struct {
	goals   []castGoal
	planner *castPlanner
	view    escapeMap
	ready   uint8
	first   castStep
	best    castChoice
	cost    uint64
	gap     int
	charge  *Entity
	spacing int64
	ideal   cell
	sites   map[cell]int
	limit   uint8
}

func (w *World) canPosition(ci int) bool {
	c := &w.entities[ci]
	if c.Tactics.Mage.Position == PositionStationary || !w.playerControlledUnit(*c) || c.HasEscortTarget && !w.defendingCaster(ci) || c.Retreat.Known || w.nativePatrol(ci) ||
		w.holdsOrderedVictim(*c) || w.holdsOrderedStructure(*c) || w.preserveHiding(ci) || c.Domain != DomainGround || !c.atLoadTurn() {
		return false
	}
	if group := w.savedGroupFor(c.ID); group != nil {
		switch w.savedRoute(group) {
		case orderStandGround:
			// A starting group can stand without a player Hold order.
			return !group.Authored
		case orderMove:
			return w.walkLatched(ci)
		case orderGuard, orderSwarm, orderRoam:
			return false
		}
	}
	return true
}

func (s *positionSearch) choose(p *castPlanner, choices []castChoice) castStep {
	w := p.w
	c := &w.entities[p.ci]
	s.ready = 10
	var firing bool
	for _, a := range choices {
		s.ready = min(s.ready, a.priority)
		firing = firing || a.attack
	}
	if s.ready == 1 || len(s.goals) == 0 {
		return castStep{}
	}
	s.limit = s.ready
	s.goals = slices.DeleteFunc(s.goals, func(g castGoal) bool {
		priority := g.aid.priority
		if g.aid.rule.ID == 0 {
			if firing || int(c.Tactics.spell(g.rule.ID).MinTargets) > len(p.foes) {
				return true
			}
			a := castChoice{rule: g.rule, priority: 2}
			a.setPriority(c)
			priority = a.priority
		}
		s.limit = min(s.limit, priority)
		return priority >= s.ready
	})
	if len(s.goals) == 0 {
		return castStep{}
	}
	radius := int32(positionRadius)
	for _, g := range s.goals {
		if g.aid.rule.ID != 0 {
			radius = assistRadius
			break
		}
	}
	return s.search(p, radius)
}

func (s *positionSearch) search(p *castPlanner, radius int32) castStep {
	w := p.w
	c := &w.entities[p.ci]
	s.planner = p
	s.sites = make(map[cell]int)
	s.view = p.escapeThreats(SpellRule{})
	p.dangerAt(&s.view, p.ci, AutoSpellRule{})
	start := cellOf(c)
	open := tickRouteScratch(w)
	defer releaseRouteScratch(open)
	w.floodCosts(open, p.ci, unitRelation, window{centre: start, half: radius}, start, costSearch{visit: s.reached, arrival: s.arrival})
	return s.first
}

func (s *positionSearch) safety(w *World, to cell) int {
	p := s.planner
	c := &w.entities[p.ci]
	at := CellPoint{to.x, to.y}
	if !w.perceives(perception{purpose: perceiveCast, set: p.sight.set, atCell: true, at: to}) || w.restingRune(c.Owner, at) {
		return -1
	}
	if _, unsafe := s.view.zoneLoss(at, 0); unsafe {
		return -1
	}
	site, _ := s.view.exposure(at, false)
	if site.loss != 0 {
		return -1
	}
	if site.gap == 0 {
		for _, f := range s.view.foes {
			if f.reach <= 2 || f.damage == 0 {
				continue
			}
			if int(edgeDistanceCells(c.X, c.Y, c.TokenSize, f.pos.X, f.pos.Y, f.size)) > f.reach && int(edgeDistanceCells(to.x, to.y, c.TokenSize, f.pos.X, f.pos.Y, f.size)) <= f.reach {
				return -1
			}
		}
	}
	return site.gap
}

func (s *positionSearch) arrival(w *World, from costItem, to cell) (uint64, bool) {
	gap, known := s.sites[to]
	if !known {
		gap = s.safety(w, to)
		s.sites[to] = gap
	}
	if gap < 0 {
		return 0, false
	}
	c := &w.entities[s.planner.ci]
	duration := int32(1)
	if rated(w.groupRateEntity(*c)) {
		_, duration = w.stepRate(*c, from.c, to, false)
		if duration <= 1 {
			return 0, false
		}
	}
	// A tick outweighs all diagonal tie breaks in the search window.
	cost := uint64(duration) * 1024
	if from.c.x != to.x && from.c.y != to.y {
		cost++
	}
	return from.cost + cost, true
}

func (s *positionSearch) reached(item costItem) bool {
	if s.first.ok && s.best.priority == s.limit && item.cost > s.cost {
		return true
	}
	if s.charge != nil {
		if item.c.chebyshevTo(cellOf(s.charge)) == s.spacing {
			offset := int(item.c.chebyshevTo(s.ideal))
			if !s.first.ok || offset < s.gap {
				s.first = castStep{item.first, true}
				s.cost, s.gap = item.cost, offset
			}
		}
		return false
	}
	p := *s.planner
	p.position = nil
	w := p.w
	c := w.entities[p.ci]
	c.X, c.Y = item.c.x, item.c.y
	p.landing = &c
	p.area = areaSearch{}
	gap := s.sites[item.c]
	near := item.c.chebyshevTo(cellOf(&w.entities[p.ci])) <= positionRadius
	for j := range s.goals {
		g := &s.goals[j]
		t := &w.entities[g.ti]
		if !w.withinCastReach(&c, t, g.reach, reachChoice) {
			continue
		}
		a := g.aid
		if a.rule.ID == 0 {
			if !near {
				continue
			}
			spell := c.Tactics.spell(g.rule.ID)
			var ok bool
			a, ok = p.attackChoice(g.rule, g.power, g.foe, c.Tactics.Mage.WithSpell(spell), spell)
			if !ok {
				continue
			}
			a.setPriority(&c)
		}
		if a.priority >= s.ready {
			continue
		}
		if !s.first.ok || a.priority < s.best.priority || a.priority == s.best.priority &&
			(item.cost < s.cost || item.cost == s.cost && (gap > s.gap || gap == s.gap && betterCast(a, s.best, c.Tactics.Mage.Style == StyleMaximum))) {
			s.first = castStep{at: item.first, ok: true}
			s.best, s.cost, s.gap = a, item.cost, gap
		}
	}
	return false
}
