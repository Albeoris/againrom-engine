package sim

import "slices"

type areaPlan struct {
	at                  CellPoint
	targets             int
	score, primaryScore int64
	lethal              bool
	barrier             bool
}

type areaHit struct {
	unit   int
	score  int64
	lethal bool
}

type areaRating struct {
	score   int64
	hits    []areaHit
	barrier bool
}

type areaSearch struct {
	rule         SpellRule
	power        int32
	settings     MageTactics
	aims         map[CellPoint]areaRating
	paths        map[int]areaPath
	layers       []CellEffect
	routes       map[wallMover]*wallDistances
	pendingWalls []uint16
}

func (p *castPlanner) planArea(rule SpellRule, power int32, ti int, settings MageTactics, minimum uint8) (areaPlan, bool) {
	a := &p.area
	if a.rule != rule || a.power != power || a.settings != settings || a.aims == nil {
		*a = areaSearch{rule: rule, power: power, settings: settings, aims: make(map[CellPoint]areaRating), paths: make(map[int]areaPath)}
	}
	w := p.w
	c := p.caster()
	t := &w.entities[ti]
	from := CellPoint{c.X, c.Y}
	x, y := w.unitAimCell(t)
	origin := CellPoint{x, y}
	stone := areaArmBlocks(rule.arm())
	if stone && t.Domain == DomainAir {
		return areaPlan{}, false
	}
	if !stone && settings.Lead != 1 {
		path := p.forecast(ti)
		for range 2 {
			projected := path.at(p.impactTime(rule, power, origin))
			origin = CellPoint{projected.X + x - t.X, projected.Y + y - t.Y}
		}
	}
	reach := spellRangeOf(w.rules, rule, power, rangeCast)
	var best areaPlan
	var offset int64
	offer := func(at CellPoint) {
		if _, in := w.cellIndex(at.X, at.Y); !in || cellOf(c).chebyshevTo(cell{at.X, at.Y}) > reach {
			return
		}
		rating, ok := a.aims[at]
		if !ok {
			cells := p.areaCells(rule, power, from, at)
			if stone {
				rating = p.scoreWall(at, cells)
			} else {
				rating = p.scoreArea(at, cells)
			}
			a.aims[at] = rating
		}
		if len(rating.hits) < int(minimum) || rating.score <= 0 {
			return
		}
		d := (cell{origin.X, origin.Y}).chebyshevTo(cell{at.X, at.Y})
		for _, h := range rating.hits {
			if h.unit != ti {
				continue
			}
			better := rating.score > best.score || rating.score == best.score && d < offset
			if rating.barrier != best.barrier {
				better = rating.barrier
			}
			if better && w.areaLandingRefusal(rule, uint16(power), at.X, at.Y) == "" {
				best = areaPlan{at: at, score: rating.score, primaryScore: h.score, targets: len(rating.hits), lethal: h.lethal, barrier: rating.barrier}
				offset = d
			}
			break
		}
	}
	if stone {
		d := (cell{from.X, from.Y}).chebyshevTo(cell{origin.X, origin.Y})
		for i := int64(2); i < d && i <= reach; i++ {
			offer(CellPoint{from.X + int32(int64(origin.X-from.X)*i/d), from.Y + int32(int64(origin.Y-from.Y)*i/d)})
		}
		p.wallApproach(t, offer)
	} else {
		offer(origin)
		n := min(int32(rule.Radius), 2)
		if rule.Distribution == distributionWall {
			n = 2
		}
		for dy := -n; dy <= n; dy++ {
			for dx := -n; dx <= n; dx++ {
				offer(CellPoint{origin.X + dx, origin.Y + dy})
			}
		}
	}
	return best, best.score > 0
}

func (p *castPlanner) impactTime(rule SpellRule, power int32, at CellPoint) int {
	c := p.caster()
	ticks := 0
	if !p.releasing {
		ticks = int(castWindupTicks(*c))
		heading := cellHeading(c.X, c.Y, at.X, at.Y)
		if c.RotationSpeed > 0 && c.Facing != heading {
			_, turn := turnStep(c.Facing, heading, uint8(c.RotationSpeed), c.Turning())
			ticks += int(turn)
		}
	}
	ticks += p.w.flightDelay(c, rule, at)
	if areaModeFor(rule) == areaModeCloud && !areaArmBlocks(rule.arm()) {
		raw := int(spellDurationOf(p.w.spellRow(), p.w.rules, rule, power, durationArea)) - 1
		ticks += 1 + max(0, raw-1)%cloudPulseTicks
	}
	return ticks
}

func (w *World) flightDelay(c *Entity, rule SpellRule, at CellPoint) int {
	switch rule.Delivery {
	case 2:
		d := spellDelivery{Rule: rule, Caster: c.ID, HasCaster: true, FromX: c.X, FromY: c.Y, X: at.X, Y: at.Y, AtCell: true}
		return int(max(1, w.spellDeliveryRemaining(d))) + 1
	case 1:
		if areaModeFor(rule) != areaModeRing {
			return 1
		}
	}
	return 0
}

type areaPath struct {
	pos  [13]CellPoint
	time [13]int
	last int
}

func (b *areaPath) at(ticks int) CellPoint {
	for i := b.last; i > 0; i-- {
		if b.time[i] <= ticks {
			return b.pos[i]
		}
	}
	return b.pos[0]
}

func (p *castPlanner) forecast(ti int) areaPath {
	if path, ok := p.area.paths[ti]; ok {
		return path
	}
	path := p.visiblePath(ti, p.area.settings.Lead)
	p.area.paths[ti] = path
	return path
}

func (p *castPlanner) visiblePath(ti int, lead uint8) areaPath {
	path := areaPath{}
	if ti == p.ci && p.landing != nil {
		path.pos[0] = CellPoint{p.landing.X, p.landing.Y}
		return path
	}
	w := p.w
	v := &w.entities[ti]
	path.pos[0] = CellPoint{v.X, v.Y}
	if ti < len(w.routes) && v.Owner == w.entities[p.ci].Owner && len(w.routes[ti]) > 0 {
		from := cellOf(v)
		ticks := 0
		for _, next := range w.routes[ti] {
			if next == from {
				continue
			}
			if next.chebyshevTo(from) > 1 || path.last >= len(path.pos)-1 {
				break
			}
			_, duration := w.stepRate(*v, from, next, false)
			if !rated(*v) {
				duration = 1
			}
			if path.last == 0 && v.stepping() {
				duration = int32(v.Transit)
			}
			path.last++
			path.pos[path.last] = CellPoint{next.x, next.y}
			path.time[path.last] = ticks + int(duration)/2
			ticks += int(duration)
			from = next
		}
		if path.last > 0 {
			return path
		}
	}
	stride := v.Stride
	if m := w.motionFor(v.ID); m != nil && m.Current && m.Active {
		s, _, _, ok := m.strideOperands()
		if !ok {
			return path
		}
		stride = s
	} else if !v.stepping() {
		return path
	}
	dx, dy := int32(stride.StepX), int32(stride.StepY)
	if dx == 0 && dy == 0 {
		return path
	}
	fx, fy := w.savedProjectileTargetPoint(*v)
	friendly := w.ownOrAllied(&w.entities[p.ci], v)
	limit := 5
	if lead == 2 || friendly {
		limit = len(path.pos) - 1
	}
	blockers := p.friends
	if friendly {
		blockers = p.foes
	}
	for i := 1; i <= 96 && path.last < limit; i++ {
		fx, fy = fx+dx, fy+dy
		at := CellPoint{fx >> 8, fy >> 8}
		if at == path.pos[path.last] {
			continue
		}
		if !w.terrainOpenSize(v.Domain, v.TokenSize, at.X, at.Y) {
			break
		}
		for _, index := range blockers {
			b := &w.entities[index]
			if b.Domain.layer() == v.Domain.layer() && !b.stepping() && footprintsOverlap(at.X, at.Y, v.TokenSize, b.X, b.Y, b.TokenSize) {
				return path
			}
		}
		path.last++
		path.pos[path.last], path.time[path.last] = at, i
	}
	return path
}

func (p *castPlanner) skipVisibleOccupants(paint []uint16) []uint16 {
	return slices.DeleteFunc(paint, func(k uint16) bool {
		x, y := keyCell(k)
		for _, side := range [][]int{p.foes, p.friends} {
			for _, i := range side {
				v := &p.w.entities[i]
				if v.Domain != DomainAir && entityCoversCell(v, x, y) {
					return true
				}
			}
		}
		return false
	})
}

func (p *castPlanner) areaCells(rule SpellRule, power int32, from, at CellPoint) []uint16 {
	w := p.w
	e := cellEffect{Key: cellKey(at.X, at.Y), Spell: rule.ID, Power: uint16(power), Direction: areaDirection(from.X, from.Y, at.X, at.Y), Mode: areaModeFor(rule)}
	var paint []uint16
	if e.Mode == areaModeCloud {
		paint = w.cloudPaintCells(rule, at.X, at.Y, e.Direction, int32(rule.Radius), p.skipVisibleOccupants)
		if areaArmBlocks(rule.arm()) {
			return paint
		}
		if under, ok := areaArmYieldsTo(rule.arm()); ok {
			paint = slices.DeleteFunc(paint, func(k uint16) bool {
				if w.areaLayerPresent(k, under) {
					return true
				}
				for _, d := range p.pending {
					if d.rule.arm() == under && containsKey(d.cells, k) {
						return true
					}
				}
				return false
			})
		}
	}
	return w.areaEnvelope(e, rule, paint)
}

func footprintHits(cells []uint16, at CellPoint, size uint8) int {
	if size <= 1 {
		if containsKey(cells, cellKey(at.X, at.Y)) {
			return 1
		}
		return 0
	}
	n := 0
	for _, key := range cells {
		x, y := keyCell(key)
		if footprintsOverlap(at.X, at.Y, size, x, y, 1) {
			n++
		}
	}
	return n
}

func (p *castPlanner) areaTouches(rule SpellRule, cells []uint16, ti int) bool {
	v := &p.w.entities[ti]
	if areaModeFor(rule) == areaModeCloud && v.Domain == DomainAir {
		return false
	}
	path := p.visiblePath(ti, 2)
	return path.touches(cells, v.TokenSize, 32)
}

func (b *areaPath) touches(cells []uint16, size uint8, ticks int) bool {
	for i := 0; i <= b.last && b.time[i] <= ticks; i++ {
		if footprintHits(cells, b.pos[i], size) != 0 {
			return true
		}
	}
	return false
}
