package sim

import (
	"cmp"
	"slices"
)

const escapeThreshold = 30
const escapeScore = 9000

type escapeFoe struct {
	pos, next      CellPoint
	size           uint8
	reach          int
	damage         int64
	aimed, closing bool
}

type escapeZone struct {
	cells  []uint16
	damage int64
	until  int
}

type escapeGuard struct {
	CellPoint
	id EntityID
}

type escapeMap struct {
	hiding, blocked bool
	ticks           int
	hazards         []plannedImpact
	foes            []escapeFoe
	guards          []escapeGuard
	zones           []escapeZone
	formation       []CellPoint
	size            uint8
}

func (p *castPlanner) escapeThreats(rule SpellRule) escapeMap {
	view := escapeMap{hiding: rule.runsArm(hidingArm), blocked: p.w.runeStopsCast(p.ci, rule)}
	if view.blocked {
		return view
	}
	view.foes = make([]escapeFoe, len(p.foes))
	if !p.releasing {
		view.ticks = int(castWindupTicks(p.w.entities[p.ci]))
	}
	if view.hiding {
		c := &p.w.entities[p.ci]
		view.ticks += p.w.flightDelay(c, rule, CellPoint{c.X, c.Y})
	}
	for i, ti := range p.foes {
		t := &p.w.entities[ti]
		foe := &view.foes[i]
		foe.pos, foe.size = CellPoint{t.X, t.Y}, t.TokenSize
		if view.hiding || t.stepping() {
			path := p.visiblePath(ti, 0)
			foe.pos = path.at(view.ticks)
			foe.next = path.at(view.ticks + SpellThreatTicks)
		}
	}
	if !view.hiding {
		p.escapeZones(&view)
	}
	return view
}

type dangerEstimate struct {
	home          escapeSite
	threat        CellPoint
	loss, minimum int64
	detected      bool
}

// Only remainders fit a safe cross product with HP.
func compareDanger(loss int64, hp int32, otherLoss int64, otherHP int32) int {
	a, b := int64(hp), int64(otherHP)
	if order := cmp.Compare(loss/a, otherLoss/b); order != 0 {
		return order
	}
	return cmp.Compare(loss%a*b, otherLoss%b*a)
}

func (p *castPlanner) dangerAt(view *escapeMap, patient int, r AutoSpellRule) dangerEstimate {
	w := p.w
	c := &w.entities[patient]
	covered := !view.hiding && w.preserveHiding(patient)
	view.size = c.TokenSize
	from := CellPoint{c.X, c.Y}
	if view.hiding && patient != p.ci && c.stepping() {
		path := p.visiblePath(patient, 0)
		from = path.at(view.ticks)
	}
	for i, ti := range p.foes {
		t := &w.entities[ti]
		attacking := t.HasAttackTarget && t.AttackTargetKind == AttackTargetUnit
		charging := t.AttackPhase == AttackCharging && attacking
		aimed := charging && t.AttackTarget == c.ID
		foe := &view.foes[i]
		if view.hiding {
			if w.perceives(perception{purpose: perceiveDetection, observer: ti, from: cell{foe.pos.X, foe.pos.Y}, at: cell{from.X, from.Y}}) {
				return dangerEstimate{detected: true}
			}
			aimed = attacking && t.AttackTarget == c.ID
		} else if covered {
			aimed = attacking && t.AttackTarget == c.ID && !t.HasBodyTarget && !w.invisibleToActor(ti, patient)
		}
		foe.reach, foe.aimed = 1, aimed
		if p.knowledge(ti) >= 3 {
			foe.reach = int(t.Reach)
			foe.damage = averagePrimaryBlow(t, c) + protectedBlow(int64(t.SecondBase)+(int64(t.SecondSpread)+1)/2, c.Protection[1])
			if d := t.SecondaryDamage; uint(d.Selector) < uint(len(c.Protection)) {
				foe.damage += protectedBlow(int64(d.Base)+(int64(d.Spread)+1)/2, c.Protection[d.Selector])
			}
			foe.damage *= damageScale
		} else {
			// Unknown attackers count by visible contact or wind-up, never hidden rolls.
			foe.damage = int64(c.MaxHP) * 15
			if aimed && (!covered || charging || edgeDistance(t, c) <= 1) {
				foe.reach = int(edgeDistance(t, c))
				foe.damage *= 2
			}
		}
		if view.hiding {
			next := int(edgeDistanceCells(from.X, from.Y, c.TokenSize, foe.next.X, foe.next.Y, foe.size))
			foe.closing = next < int(edgeDistance(t, c)) && next <= foe.reach
			if attacking && !aimed {
				foe.damage = 0
			}
		} else if charging && !aimed {
			foe.damage /= 2
		}
	}
	view.zones = view.zones[:0]
	for i := range view.hazards {
		d := &view.hazards[i]
		rule, source, cells, power, until := d.rule, d.source, d.cells, d.power, d.remaining
		if !rule.Area || len(cells) == 0 || !w.areaHitAllowed(source, rule, *c) {
			continue
		}
		if areaArmBlocks(rule.arm()) {
			view.zones = append(view.zones, escapeZone{cells: cells, until: until})
			continue
		}
		_, damage, _ := p.areaPayload(rule, power, patient, source, unknownHitPoints)
		if areaModeFor(rule) == areaModeCloud {
			if c.Domain == DomainAir {
				continue
			}
			damage *= int64(min(3, 1+until/cloudPulseTicks))
		}
		if damage > 0 {
			view.zones = append(view.zones, escapeZone{cells, damage, until})
		}
	}
	home, threat := view.exposure(from, covered)
	if home.loss == 0 {
		threat = from
	}
	limit := r.EmergencyHP
	if limit == 0 {
		limit = escapeThreshold
	}
	minimum := int64(c.HP) * int64(limit)
	// A paid wind-up can outlast the enemy's swing. Still require a safer landing.
	if p.releasing {
		minimum = 1
	}
	var hazard int64
	if !covered || home.loss > 0 {
		hazard, _ = view.zoneLoss(from, view.ticks)
	}
	return dangerEstimate{home: home, threat: threat, loss: home.loss + hazard, minimum: minimum}
}

func (p *castPlanner) hidingBenefit(view *escapeMap, patient int, r AutoSpellRule, reactive bool) (dangerEstimate, bool) {
	w := p.w
	t := &w.entities[patient]
	keep := w.preservesHidingFor(&w.entities[p.ci], t)
	if view.blocked || !t.InLife(LifeStanding) || t.HasAttackTarget && !keep {
		return dangerEstimate{}, false
	}
	if patient != p.ci && len(w.bookCasts) != 0 {
		if state := w.orderState(t); state.charging() {
			cast := w.bookCasts[state.bookAt]
			f := cast.flight()
			if castReveals(t.ID, f.Target, f.AtCell) && (!cast.Unbidden || !keep) {
				return dangerEstimate{}, false
			}
		}
	}
	danger := p.dangerAt(view, patient, r)
	return danger, !danger.detected && (!reactive || danger.loss >= danger.minimum)
}

func (p *castPlanner) escapeZones(view *escapeMap) {
	w := p.w
	for _, layer := range p.fields() {
		if layer.Mode != areaModeCloud || layer.Remaining == 0 {
			continue
		}
		rule, ok := w.findSpell(uint32(layer.Spell))
		if !ok {
			continue
		}
		source := -1
		if layer.HasCaster {
			source = indexOfEntity(w.entities, layer.Caster)
		}
		var cells []uint16
		for _, pos := range layer.ShownCells() {
			cells = append(cells, cellKey(pos[0], pos[1]))
		}
		view.hazards = append(view.hazards, plannedImpact{rule: rule, power: int32(layer.Power), source: source, cells: cells, remaining: int(layer.Remaining)})
	}
	incoming := func(d plannedImpact) {
		if !d.rule.Area {
			return
		}
		until := d.remaining
		if d.charging {
			until += w.flightDelay(&w.entities[d.source], d.rule, d.at)
		}
		if areaModeFor(d.rule) == areaModeCloud {
			until += int(spellDurationOf(w.spellRow(), w.rules, d.rule, d.power, durationArea))
		}
		if d.cells == nil {
			d.cells = p.areaCells(d.rule, d.power, d.from, d.at)
		}
		d.remaining = until
		view.hazards = append(view.hazards, d)
	}
	for _, d := range p.pending {
		incoming(d)
	}
	for _, d := range w.deliveries {
		if !d.AtCell || !d.Rule.Area || !d.HasCaster {
			continue
		}
		if i, seen := p.hostileDelivery(d); seen {
			incoming(plannedImpact{rule: d.Rule, power: d.Power, source: i, from: CellPoint{d.FromX, d.FromY}, at: CellPoint{d.X, d.Y}, remaining: int(d.Remaining)})
		}
	}
	for _, i := range p.foes {
		charge, ok := p.foeCasts[i]
		f := charge.flight()
		if !ok || !f.AtCell {
			continue
		}
		if rule, ok := w.findSpell(uint32(f.Spell)); ok && rule.Area {
			t := &w.entities[i]
			incoming(plannedImpact{rule: rule, source: i, from: CellPoint{t.X, t.Y}, at: CellPoint{f.X, f.Y}, remaining: int(charge.Remaining), charging: true})
		}
	}
}

type escapeSite struct {
	at                                   CellPoint
	guard                                EntityID
	loss, prevented, ranged              int64
	rangedEscape                         bool
	gap, cover, support, ticks, distance int
}

func (v *escapeMap) exposure(at CellPoint, covered bool) (escapeSite, CellPoint) {
	site := escapeSite{at: at, gap: 5, support: 6}
	var origin CellPoint
	var worst int64
	for _, f := range v.foes {
		d := int(edgeDistanceCells(at.X, at.Y, v.size, f.pos.X, f.pos.Y, f.size))
		if f.damage <= 0 || covered && !f.aimed {
			continue
		}
		gap := d - f.reach
		if f.closing || gap <= 0 && (f.aimed || d <= 1 || !v.hiding && f.reach <= 2) {
			site.loss += f.damage
			if d > 1 && f.aimed {
				site.ranged += f.damage
			}
			if f.damage > worst {
				origin, worst = f.pos, f.damage
			}
		}
		site.gap = min(site.gap, max(0, gap))
	}
	return site, origin
}

func (v *escapeMap) zoneLoss(at CellPoint, ticks int) (loss int64, unsafe bool) {
	for _, z := range v.zones {
		if z.until > ticks && footprintHits(z.cells, at, v.size) != 0 {
			loss += z.damage
			unsafe = true
		}
	}
	return loss, unsafe
}

func (v *escapeMap) supportAt(site *escapeSite, threat CellPoint) {
	for _, a := range v.formation {
		d := int((cell{site.at.X, site.at.Y}).chebyshevTo(cell{a.X, a.Y}))
		site.support = min(site.support, d)
	}
	for _, g := range v.guards {
		dx, dy := site.at.X-g.X, site.at.Y-g.Y
		d := max(dx, -dx, dy, -dy)
		if d < 1 || d > 3 {
			continue
		}
		x, y := g.X-threat.X, g.Y-threat.Y
		dot, cross := x*dx+y*dy, x*dy-y*dx
		if cover := 4 - int(d); dot > 0 && 2*max(cross, -cross) <= dot && cover > site.cover {
			site.cover, site.guard = cover, g.id
		}
	}
}

func (s escapeSite) compareSafety(b escapeSite) int {
	return cmp.Or(
		cmp.Compare(s.loss, b.loss),
		cmp.Compare(b.prevented, s.prevented),
		cmp.Compare(min(b.gap, 2), min(s.gap, 2)),
		cmp.Compare(b.cover, s.cover),
		cmp.Compare(b.gap, s.gap),
		cmp.Compare(s.support, b.support),
		cmp.Compare(s.ticks, b.ticks),
		cmp.Compare(s.distance, b.distance),
	)
}

func (p castPlanner) fightingLanding(jump SpellRule, view *escapeMap, sites []escapeSite) (escapeSite, bool) {
	w := p.w
	c := w.entities[p.ci]
	if !w.bookAlreadyPaid(c.ID, jump.ID) {
		debitBook(&c, jump)
	}
	p.landing, p.releasing = &c, false
	type shot struct {
		rule    SpellRule
		power   int32
		reach   int64
		targets []int
	}
	ordered := w.holdsOrderedVictim(c)
	var shots []shot
	for r := range w.armedAttacks(&c) {
		if !r.dealsSpellDamage() || r.ID == 0 || r.ID > BookIDs {
			continue
		}
		if r.Area && int(c.Tactics.Spells[r.ID-1].MinTargets) > len(p.foes) {
			continue
		}
		_, power, refusal := w.bookCastRow(c, uint32(r.ID), r.Area)
		if refusal != "" {
			continue
		}
		s := shot{rule: r, power: power, reach: spellRangeOf(w.rules, r, power, rangeCast)}
		for i, ti := range p.foes {
			t := &w.entities[ti]
			if ordered && t.ID != c.AttackTarget || !p.attackAdmits(r, ti) {
				continue
			}
			var damage int64
			if r.Area {
				if areaModeFor(r) == areaModeCloud && t.Domain == DomainAir || !w.areaHitAllowed(p.ci, r, *t) {
					continue
				}
				_, damage, _ = p.areaPayload(r, power, ti, p.ci, p.hp(ti))
			} else {
				_, damage, _ = p.damage(r, power, ti)
			}
			if damage > 0 {
				s.targets = append(s.targets, i)
			}
		}
		if len(s.targets) != 0 {
			shots = append(shots, s)
		}
	}
	if len(shots) == 0 {
		return escapeSite{}, false
	}
	slices.SortStableFunc(sites, escapeSite.compareSafety)
	for _, site := range sites {
		c.X, c.Y = site.at.X, site.at.Y
		p.area = areaSearch{}
		for _, s := range shots {
			for _, i := range s.targets {
				ti := p.foes[i]
				if !w.castChoiceReaches(&c, &w.entities[ti], view.foes[i].pos, s.reach) {
					continue
				}
				if !s.rule.Area {
					return site, true
				}
				settings := c.Tactics.Spells[s.rule.ID-1]
				if _, ok := p.planArea(s.rule, s.power, ti, c.Tactics.Mage.WithSpell(settings), settings.MinTargets); ok {
					return site, true
				}
			}
		}
	}
	return escapeSite{}, false
}

func (p *castPlanner) escapeChoice(rule SpellRule, r AutoSpellRule) (castChoice, bool) {
	best, ok := p.escapeLanding(rule, r)
	if !ok {
		return castChoice{}, false
	}
	c := &p.w.entities[p.ci]
	a := castChoice{rule: rule, target: c.ID, command: CastAt(c.ID, SpellID(rule.ID), best.at), reason: CastEscape, priority: 1, benefit: best.prevented, distance: best.distance}
	a.rangedEscape = best.rangedEscape
	a.score = escapeScore + best.prevented/damageScale
	if best.prevented+best.loss >= int64(c.HP)*damageScale {
		a.score += 10000
	}
	return a, true
}

func (p *castPlanner) escapeDanger(rule SpellRule, r AutoSpellRule) (escapeMap, dangerEstimate, bool) {
	view := p.escapeThreats(rule)
	if view.blocked {
		return view, dangerEstimate{}, false
	}
	danger := p.dangerAt(&view, p.ci, r)
	return view, danger, danger.loss >= danger.minimum
}

func (p *castPlanner) escapeLanding(rule SpellRule, r AutoSpellRule) (escapeSite, bool) {
	w := p.w
	c := &w.entities[p.ci]
	view, danger, threatened := p.escapeDanger(rule, r)
	if !threatened {
		return escapeSite{}, false
	}
	for _, i := range p.friends {
		a := &w.entities[i]
		if i == p.ci || !a.Alive() || !w.ownOrAllied(c, a) {
			continue
		}
		path := p.visiblePath(i, 0)
		at := path.at(view.ticks)
		view.formation = append(view.formation, at)
		if a.Humanoid && !isMage(*a) {
			view.guards = append(view.guards, escapeGuard{at, a.ID})
		}
	}
	from := danger.home.at
	open := tickRouteScratch(w)
	defer releaseRouteScratch(open)
	reach := int32(min(w.castReachOf(*c, rule), int64(max(w.bounds.Width, w.bounds.Height))))
	var best escapeSite
	var fighting []escapeSite
	for y := max(0, c.Y-reach); y <= min(w.bounds.Height-1, c.Y+reach); y++ {
		for x := max(0, c.X-reach); x <= min(w.bounds.Width-1, c.X+reach); x++ {
			if c.holdsDestination(x, y) || !w.perceives(perception{purpose: perceiveCast, set: p.sight.set, atCell: true, at: cell{x, y}}) || !w.placementOpenOn(open, p.ci, x, y) {
				continue
			}
			at := CellPoint{x, y}
			eta := p.impactTime(rule, 0, at)
			if _, unsafe := view.zoneLoss(at, eta); unsafe {
				continue
			}
			site, _ := view.exposure(at, false)
			loss, _ := view.zoneLoss(from, eta)
			site.prevented = danger.home.loss + loss - site.loss
			if site.prevented < danger.minimum || site.loss >= int64(c.HP)*damageScale {
				continue
			}
			site.rangedEscape = danger.home.ranged == danger.home.loss && loss == 0
			site.ticks = eta
			site.distance = int(cellOf(c).chebyshevTo(cell{x, y}))
			view.supportAt(&site, danger.threat)
			if r.AggressiveTeleport && c.ActorState != actorStateSupport && site.gap > 0 && site.loss == 0 {
				fighting = append(fighting, site)
			}
			if best.prevented == 0 || site.compareSafety(best) < 0 {
				best = site
			}
		}
	}
	if len(fighting) > 0 {
		if site, ok := p.fightingLanding(rule, &view, fighting); ok {
			return site, true
		}
	}
	return best, best.prevented != 0
}

func (w *World) chargingEscape(i int) *bookCast {
	if !w.rules.PartyTactics() || len(w.bookCasts) == 0 {
		return nil
	}
	s := w.orderStateAt(i)
	if !s.charging() || !s.cell {
		return nil
	}
	c := &w.bookCasts[s.bookAt]
	if c.Unbidden {
		if rule, ok := w.findSpell(uint32(c.Spell)); ok && rule.runsArm(teleportArm) {
			return c
		}
	}
	return nil
}

func (w *World) escapeOrderWaiting(i int) bool {
	c := w.chargingEscape(i)
	return c != nil && c.OrderChanged
}

func (w *World) hasMarchOrder(i int) bool {
	g := w.savedGroupFor(w.entities[i].ID)
	if g == nil {
		return false
	}
	route := w.savedRoute(g)
	return route == orderMove || route == orderSwarm2
}

func (w *World) afterEscape(i int, site escapeSite) {
	e := &w.entities[i]
	if e.X != site.at.X || e.Y != site.at.Y || e.hasQueuedOrder() {
		return
	}
	if site.cover > 0 {
		w.commandDefend([]int{i}, site.guard)
		return
	}
	if w.hasMarchOrder(i) {
		w.commandStance([]int{i}, OrderStandGround)
	}
}
