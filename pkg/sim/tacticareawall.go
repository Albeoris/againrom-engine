package sim

import "slices"

const wallRadius = 12
const wallSpan = wallRadius*2 + 1
const wallGuardSteps = 8

type wallMover struct {
	domain Domain
	size   uint8
}

type wallDistances struct {
	start CellPoint
	step  [wallSpan * wallSpan]uint8
}

func (d *wallDistances) index(x, y int32) int {
	dx, dy := x-d.start.X+wallRadius, y-d.start.Y+wallRadius
	if dx < 0 || dy < 0 || dx >= wallSpan || dy >= wallSpan {
		return -1
	}
	return int(dy*wallSpan + dx)
}

func (d *wallDistances) distance(at CellPoint) int {
	if i := d.index(at.X, at.Y); i >= 0 && d.step[i] != 0 {
		return int(d.step[i] - 1)
	}
	return wallSpan
}

func (p *castPlanner) wallRoutes(mover wallMover, cells []uint16) *wallDistances {
	m := &p.w.entities[p.ci]
	field := &wallDistances{start: CellPoint{m.X, m.Y}}
	var blocked [wallSpan * wallSpan]bool
	side := min(mover.size, wallSpan)
	for _, key := range cells {
		x, y := keyCell(key)
		eachFootprintCell(side, 0, 0, edgeKeepAll, func(dx, dy int32) bool {
			if j := field.index(x-dx, y-dy); j >= 0 {
				blocked[j] = true
			}
			return true
		})
	}
	var queue [wallSpan * wallSpan]CellPoint
	n := 0
	push := func(x, y int32, step uint8) {
		j := field.index(x, y)
		if j >= 0 && !blocked[j] && field.step[j] == 0 && p.w.terrainOpenSize(mover.domain, mover.size, x, y) {
			field.step[j] = step
			queue[n] = CellPoint{x, y}
			n++
		}
	}
	eachFootprintCell(side, 0, 0, edgeKeepAll, func(dx, dy int32) bool {
		push(m.X-dx, m.Y-dy, 1)
		return true
	})
	for i := 0; i < n; i++ {
		at := queue[i]
		next := field.step[field.index(at.X, at.Y)] + 1
		if next > wallSpan {
			continue
		}
		for _, dir := range stepOf {
			push(at.X+dir[0], at.Y+dir[1], next)
		}
	}
	return field
}

func (p *castPlanner) approachField(mover wallMover) *wallDistances {
	a := &p.area
	if a.routes == nil {
		a.routes = make(map[wallMover]*wallDistances)
		for _, d := range p.pending {
			if areaArmBlocks(d.rule.arm()) {
				a.pendingWalls = append(a.pendingWalls, d.cells...)
			}
		}
	}
	if a.routes[mover] == nil {
		a.routes[mover] = p.wallRoutes(mover, a.pendingWalls)
	}
	return a.routes[mover]
}

func (p *castPlanner) wallApproach(t *Entity, offer func(CellPoint)) {
	field := p.approachField(wallMover{t.Domain, t.TokenSize})
	at := CellPoint{t.X, t.Y}
	for d := field.distance(at); d > 2 && d < wallSpan; d-- {
		for _, dir := range stepOf {
			next := CellPoint{at.X + dir[0], at.Y + dir[1]}
			if field.distance(next) == d-1 {
				at = next
				offer(at)
				break
			}
		}
	}
}

func (p *castPlanner) scoreWall(at CellPoint, cells []uint16) areaRating {
	if len(cells) == 0 {
		return areaRating{}
	}
	eta := p.impactTime(p.area.rule, p.area.power, at)
	w := p.w
	for _, ti := range p.foes {
		v := &w.entities[ti]
		if v.Domain == DomainAir {
			continue
		}
		path := p.forecast(ti)
		if path.last > 0 {
			point := path.at(eta)
			cells = slices.DeleteFunc(cells, func(k uint16) bool {
				x, y := keyCell(k)
				return footprintsOverlap(point.X, point.Y, v.TokenSize, x, y, 1)
			})
		}
	}
	after := make(map[wallMover]*wallDistances)
	delay := func(ti int) (int, bool) {
		v := &w.entities[ti]
		mover := wallMover{v.Domain, v.TokenSize}
		before := p.approachField(mover)
		path := p.forecast(ti)
		next := path.at(eta)
		old := before.distance(next)
		if old >= wallSpan {
			return 0, false
		}
		if after[mover] == nil {
			after[mover] = p.wallRoutes(mover, append(cells, p.area.pendingWalls...))
		}
		dist := after[mover].distance(next)
		edge := int((cell{next.X, next.Y}).chebyshevTo(cell{before.start.X, before.start.Y}))
		detour := min(dist, 2*(wallRadius+1)-edge) - old
		return detour, old > 1 && old <= wallGuardSteps && detour >= wallGuardSteps
	}
	var result areaRating
	crossing := false
	for _, ti := range p.friends {
		v := &w.entities[ti]
		if v.Domain == DomainAir {
			continue
		}
		if ti < len(w.routes) && v.Owner == w.entities[p.ci].Owner {
			route := w.routes[ti]
			for _, step := range route[:min(wallGuardSteps, len(route))] {
				if footprintHits(cells, CellPoint{step.x, step.y}, v.TokenSize) == 0 {
					continue
				}
				if ti != p.ci || p.releasing || !w.hasMarchOrder(ti) {
					return areaRating{}
				}
				crossing = true
				break
			}
		}
		if ti != p.ci {
			if n, _ := delay(ti); n > 2 {
				return areaRating{}
			}
		}
	}
	c := &w.entities[p.ci]
	if !p.releasing && c.HasTarget && !c.HasAttackTarget && !crossing {
		return areaRating{}
	}
	for _, ti := range p.foes {
		v := &w.entities[ti]
		_, casting := p.foeCasts[ti]
		ranged := p.knowledge(ti) >= 3 && (v.Reach > 1 || isMage(*v))
		if v.Domain == DomainAir || p.hp(ti) <= 0 || casting || ranged {
			continue
		}
		if n, barrier := delay(ti); n >= 2 {
			prevented := int64(min(n, wallGuardSteps)) * 4 * damageScale
			result.score += prevented
			result.hits = append(result.hits, areaHit{unit: ti, score: prevented})
			result.barrier = result.barrier || barrier
		}
	}
	if crossing && !result.barrier {
		return areaRating{}
	}
	return result
}
