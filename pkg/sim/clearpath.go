package sim

import "encoding/binary"

// A body strike changes only the victim of the current wind-up. The combat
// order and any order queued behind it keep their own targets.
const bodyStrikeFormVersion byte = 183

func (e *Entity) validBodyStrike() bool {
	if !e.HasBodyTarget {
		return e.BodyTarget == 0
	}
	return e.HasAttackTarget && e.AttackTargetKind == AttackTargetUnit && e.AttackPhase == AttackCharging && e.BodyTarget != e.ID && e.BodyTarget != e.AttackTarget
}

var bodyStrikeRows = entityFact{
	version: bodyStrikeFormVersion,
	what:    "body strike",
	size:    entityIndexLen + 4,
	held:    func(w *World, i int) bool { return w.entities[i].HasBodyTarget },
	put: func(e *Entity, b []byte) []byte {
		return binary.LittleEndian.AppendUint32(b, uint32(e.BodyTarget))
	},
	take: func(w *World, e *Entity, row []byte) bool {
		e.BodyTarget, e.HasBodyTarget = EntityID(binary.LittleEndian.Uint32(row)), true
		return e.validBodyStrike() && indexOfEntity(w.entities, e.BodyTarget) >= 0
	},
}.section()

type pathBody struct {
	index   int
	ticks   uint64
	edge    uint64
	squares [2]cell
	count   int
	side    uint8
}

func (b *pathBody) covers(c cell, side uint8) bool {
	for _, a := range b.squares[:b.count] {
		if footprintsOverlap(c.x, c.y, side, a.x, a.y, b.side) {
			return true
		}
	}
	return false
}

type clearSearch struct {
	actor, victim *Entity
	cells         map[cell]*pathBody
	speed         int32
	edge          uint64
	bodies        []pathBody
	rated         bool
}

func (p *clearSearch) reached(item costItem) bool {
	at := item.c
	return edgeDistanceCells(at.x, at.y, p.actor.TokenSize, p.victim.X, p.victim.Y, p.victim.TokenSize) <= p.actor.Reach
}

// The low bit breaks equal arrival times in favour of leaving all bodies
// alone. A footprint incurs the cost only on entry, even for large units.
func (p *clearSearch) arrival(w *World, from costItem, to cell) (uint64, bool) {
	step := int32(1)
	if p.rated {
		_, step = w.stepRateFor(p.actor.Domain, p.speed, from.c, to, false)
		if step <= 1 {
			return 0, false
		}
	}
	cost := from.cost
	p.edge++
	ok := eachFootprintCell(p.actor.TokenSize, to.x, to.y, edgeKeepAll, func(x, y int32) bool {
		b := p.cells[cell{x, y}]
		if b == nil || b.edge == p.edge || b.covers(from.c, p.actor.TokenSize) {
			return true
		}
		b.edge = p.edge
		t := &w.entities[b.index]
		if b.ticks != 0 && edgeDistanceCells(from.c.x, from.c.y, p.actor.TokenSize, t.X, t.Y, t.TokenSize) > p.actor.Reach {
			return false
		}
		cost = max(cost+2*b.ticks, 2*(uint64(t.Dwell)+1)|(cost&1))
		if b.ticks != 0 {
			cost |= 1
		}
		return true
	})
	return cost + 2*uint64(step), ok
}

func (w *World) canClearBody(i, bi int) bool {
	a, b := &w.entities[i], &w.entities[bi]
	return b.Restorable() && counted(b) && a.Domain.layer() == b.Domain.layer() && !w.invisibleToActor(i, bi) && !w.targetVetoed(i, bi) && !w.refusesFlyerBlow(i, *b)
}

func (w *World) clearingTime(i, bi int) uint64 {
	a, b := &w.entities[i], &w.entities[bi]
	damage := averagePrimaryBlow(a, b)
	threshold := min(int64(autoHitRoll), int64(b.Defence)-int64(a.ToHit)+1)
	if a.AlwaysHits {
		threshold = hitRollFloor
	}
	const rolls = hitRollSpan + 1
	hits := hitRollFloor + rolls - max(threshold, hitRollFloor)
	second := protectedBlow(int64(a.SecondBase)+(int64(a.SecondSpread)+1)/2, b.Protection[1])
	extra := a.SecondaryDamage
	if extra.Base != 0 || extra.Spread != 0 {
		rollHits := min(int64(rolls), max(int64(0), hitRollFloor+rolls+int64(a.ToHit)-int64(b.Defence)-1))
		if a.DamageBase == 0 && a.DamageSpread == 0 {
			rollHits = rolls
		}
		extraDamage := protectedBlow(int64(extra.Base)+(int64(extra.Spread)+1)/2, b.Protection[extra.Selector])
		second += extraDamage/rolls*rollHits + extraDamage%rolls*rollHits/rolls
	}
	if second > 0 {
		damage = damage*hits/rolls + second
		hits = rolls
	}
	if damage <= 0 {
		return 0
	}
	need := int64(b.HP) - int64(decayBonesHP)
	swings := ((need+damage-1)/damage*rolls + hits - 1) / hits
	recovery := RecoverySteps(uint8(relaxTicks(*a) + w.humanoidPenalty(i) + (relaxJitter+1)/2))
	return uint64(swings * (w.windUpTicks(*a, 0) + int64(recovery) + 2))
}

func (w *World) pursueThroughBodies(s *routeScratch, i, ti int, held bool) bool {
	a, t := &w.entities[i], &w.entities[ti]
	if !t.Alive() || a.Reach == 0 || !w.computerControlledUnit(*a) || w.strikeWithheld(i) || w.edgeInReach(*a, *t) {
		return false
	}
	if _, cast := w.weaponSpell(*a); cast {
		return false
	}
	p := clearSearch{actor: a, victim: t}
	relevant := false
	for j := range w.entities {
		b := &w.entities[j]
		var time uint64
		switch {
		case w.canClearBody(i, j):
			time = w.clearingTime(i, j)
			if time == 0 {
				continue
			}
		case b.Dying() && !b.OrdinaryTargetable() && !b.OffMap && b.Domain.layer() == a.Domain.layer():
			// A finished body may still hold its cell until teardown.
		default:
			continue
		}
		squares, n := w.footprintSquares(j)
		body := pathBody{index: j, ticks: time, squares: squares, count: n, side: b.TokenSize}
		p.bodies = append(p.bodies, body)
		if !relevant {
			relevant = edgeDistance(a, b) <= 2
			for _, at := range w.routes[i] {
				if body.covers(at, a.TokenSize) {
					relevant = true
					break
				}
			}
		}
	}
	// An exact search cannot step onto an occupied goal. Keep using
	// the reach test for its final approach after the last body clears.
	if !relevant && w.mode != ModeOptimised {
		return false
	}
	p.cells = make(map[cell]*pathBody)
	for j := range p.bodies {
		b := &p.bodies[j]
		for _, c := range b.squares[:b.count] {
			eachFootprintCell(b.side, c.x, c.y, edgeClipTo(w.bounds), func(x, y int32) bool {
				p.cells[cell{x, y}] = b
				return true
			})
		}
	}
	mover := w.groupRateEntity(*a)
	p.rated, p.speed = rated(mover), moverSpeed(mover)
	s.reset()
	s.clearing = &p
	next, ok := w.floodCosts(s, i, unitRelation, window{centre: cellOf(a), half: noWindow}, cellOf(a), costSearch{visit: p.reached, arrival: p.arrival})
	s.clearing = nil
	if !ok {
		return false
	}
	for _, b := range p.bodies {
		if !b.covers(next, a.TokenSize) {
			continue
		}
		v := w.entities[b.index]
		if (b.ticks != 0 && !w.blowInReach(*a, v)) || !w.restAt(s, i) {
			return false
		}
		a.Pursuit = PursuitSearch{}
		if b.ticks != 0 {
			a.BodyTarget, a.HasBodyTarget = v.ID, true
		}
		return true
	}
	a.Pursuit.Passes++
	a.Walk.list(next)
	if w.advanceStep(s, i, next, held) == stepTaken {
		a.Walk = WalkRefresh{Age: a.Walk.Age}
	}
	return true
}
