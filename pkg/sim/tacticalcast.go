package sim

import (
	"slices"

	"againrom/pkg/random"
)

type castChoice struct {
	command                        Command
	rule                           SpellRule
	target                         EntityID
	mode, priority, reason         uint8
	attack, lethal, blind, control bool
	barrier, rangedEscape          bool
	rank, score, focus             int64
	benefit, primary               int64
	distance                       int
}

func (w *World) healFloor(e *Entity) int64 {
	if e.Tactics.Mage.Reserve != 0 || !w.autoSpellSetting(e, e.AutoSpell).Enabled {
		return 0
	}
	for i, r := range e.AutoSpells {
		if !r.Enabled {
			continue
		}
		if heal, ok := w.bookSpell(*e, uint32(i+1)); ok && heal.Restorative && CastsUnbidden(heal) {
			return max(0, int64(heal.ManaCost))
		}
	}
	return 0
}

func (w *World) tacticalChoices(ci int, order []SpellRule, victim int) (*castPlanner, []castChoice) {
	return w.planCasts(ci, order, victim, nil)
}

func (w *World) planCasts(ci int, order []SpellRule, victim int, position *positionSearch) (*castPlanner, []castChoice) {
	c := &w.entities[ci]
	floor := w.healFloor(c)
	hidden := w.preserveHiding(ci)
	var reach int64
	for _, r := range order {
		reach = max(reach, w.castReachOf(*c, r)+int64(r.Radius)+12)
		if TacticalSacrifice(r) {
			reach = max(reach, sightRings)
		}
	}
	p := w.castView(ci, reach)
	p.position = position
	enemies := make([]tacticalEnemy, 0, len(p.foes))
	ordered := w.holdsOrderedVictim(*c)
	for _, i := range p.foes {
		if victim >= 0 && i != victim || ordered && (c.AttackTargetKind != AttackTargetUnit || w.entities[i].ID != c.AttackTarget) {
			continue
		}
		enemies = append(enemies, p.enemy(i))
	}
	var choices []castChoice
	jump, hide := -1, -1
	for _, rule := range order {
		if hidden && attacksFoes(rule) && !w.orderedSpellAttack(c, rule) {
			continue
		}
		r := c.AutoSpellRule(rule)
		if c.ActorState == actorStateSupport && (!r.Enabled || !rule.Restorative && !rule.Defensive && !rule.runsArm(teleportArm)) {
			continue
		}
		if !bookAffords(*c, rule) || !rule.Restorative && !TacticalSacrifice(rule) && int64(c.Mana)-int64(rule.ManaCost) < floor {
			continue
		}
		s := c.Tactics.spell(rule.ID)
		m := c.Tactics.Mage.WithSpell(s)
		offer := func(a castChoice, ok bool) {
			if !ok {
				return
			}
			if !a.setPriority(c) {
				if a.rangedEscape {
					jump = len(choices)
				} else if rule.runsArm(hidingArm) && a.target == c.ID && s.HidingDanger != 0 {
					hide = len(choices)
				}
			}
			choices = append(choices, a)
		}
		if TacticalSacrifice(rule) {
			if victim < 0 {
				offer(p.sacrificeChoice(rule))
			}
			continue
		}
		if rule.runsArm(teleportArm) {
			if victim < 0 && r.Enabled {
				offer(p.escapeChoice(rule, r))
			}
			continue
		}
		if !attacksFoes(rule) {
			if victim < 0 {
				offer(p.supportChoice(rule, r))
			}
			continue
		}
		_, power, refusal := w.bookCastRow(*c, uint32(rule.ID), rule.Area)
		if refusal != "" {
			continue
		}
		for _, e := range enemies {
			offer(p.attackChoice(rule, power, e, m, s))
			if victim >= 0 && len(choices) > 0 {
				return p, choices
			}
		}
	}
	if jump >= 0 && hide >= 0 {
		choices[hide].priority = choices[jump].priority
		choices[hide].score = choices[jump].score + 1
	}
	return p, choices
}

// Evaluate once on landing. A cast can delay the next step but cannot
// claim another turn until the mage has walked at least one more cell.
func (w *World) castOnMarch(i int) {
	e := &w.entities[i]
	if e.AutoSpell == 0 || !e.Alive() || e.OffMap || e.Transit != 0 || !w.usesTactics(e) || w.autoCastBars(i) || !w.hasMarchOrder(i) || !w.rom2ActivityMask().actorActive(e) {
		return
	}
	if !e.HasAttackTarget && (!e.HasTarget || i >= len(w.routes) || len(w.routes[i]) == 0) {
		return
	}
	if e.hasQueuedOrder() || w.orderStateAt(i).phase() != orderPhaseNone {
		return
	}
	order := w.autoCastOrder(i)
	allowed := func(rule SpellRule) bool {
		return e.Tactics.spell(rule.ID).OnMove != 0 && e.AutoSpellEnabled(rule.ID)
	}
	onMove := slices.ContainsFunc(order, allowed)
	if !onMove && (w.preserveHiding(i) || !slices.ContainsFunc(order, TacticalWall)) {
		return
	}
	// During acquisition on Attack Move an immediate defense can outrank
	// the emergency wall. On an ordinary walk only marked spells compete.
	if onMove || !e.HasAttackTarget {
		order = slices.DeleteFunc(order, func(rule SpellRule) bool {
			return !allowed(rule) && !TacticalWall(rule)
		})
	}
	p, choices := w.tacticalChoices(i, order, -1)
	if onMove {
		choices = slices.DeleteFunc(choices, func(a castChoice) bool {
			return !a.urgentWall() && !allowed(a.rule)
		})
	}
	p.castBest(choices, !onMove)
}

func (a castChoice) urgentWall() bool {
	return a.barrier && a.priority == 1
}

func (w *World) tacticalCast(ci int, order []SpellRule, move *castStep) bool {
	var position *positionSearch
	if move != nil && w.canPosition(ci) {
		position = &positionSearch{}
	}
	p, choices := w.planCasts(ci, order, -1, position)
	if position != nil {
		*move = position.choose(p, choices)
		if move.ok {
			return true
		}
	}
	return p.castBest(choices, false)
}

func (p *castPlanner) castBest(choices []castChoice, barrierOnly bool) bool {
	w, ci := p.w, p.ci
	for len(choices) > 0 {
		at, tried := p.selectCast(choices)
		a := choices[at]
		if barrierOnly && !a.urgentWall() {
			return false
		}
		if w.startUnbidden(ci, a.command, w.castOrder) {
			if a.urgentWall() && w.hasMarchOrder(ci) {
				w.commandStance([]int{ci}, OrderStandGround)
			}
			if a.rule.ID > 0 && a.rule.ID <= BookIDs {
				w.entities[ci].CastHistory.record(a, tried)
			}
			return true
		}
		choices = slices.Delete(choices, at, at+1)
	}
	return false
}

func (p *castPlanner) supportChoice(rule SpellRule, r AutoSpellRule) (castChoice, bool) {
	w := p.w
	id, ok := p.autoCastTarget(rule)
	if !ok {
		return castChoice{}, false
	}
	return p.supportFor(rule, r, indexOfEntity(w.entities, id)), true
}

func (p *castPlanner) supportFor(rule SpellRule, r AutoSpellRule, ti int) castChoice {
	w := p.w
	c, t := &w.entities[p.ci], &w.entities[ti]
	id := t.ID
	a := castChoice{rule: rule, target: id, command: Cast(c.ID, id, SpellID(rule.ID)), priority: 6, reason: CastSupport, score: 1}
	switch {
	case rule.Restorative:
		a.reason = CastHeal
		_, power, _ := w.bookCastRow(*c, uint32(rule.ID), false)
		lo, spread := w.payloadPair(p.ci, rule, power)
		a.benefit = min(int64(t.MaxHP)-int64(t.HP), lo+(spread+1)/2) * damageScale
		if r.urgentHeal(t) || t.Downed() {
			a.priority = 1
			a.score = 10000 + a.benefit/damageScale
		} else if !r.FinishHeal {
			a.priority = 3
		}
	case rule.runsArm(hidingArm) && c.Tactics.spell(rule.ID).HidingDanger != 0:
		a.priority, a.reason, a.score = 2, CastThreat, escapeScore
	case IsElementalProtection(rule):
		a.reason = CastWard
		if p.elementalThreat(ti, rule) {
			a.priority = 2
			a.score = 9000
		}
	case spellArmOf(rule.arm()).summon || spellArmOf(rule.arm()).controlSpirit:
		a.control = true
		a.priority = 5
		if len(p.foes) >= 3 && !slices.Contains(c.CastHistory.Order[:min(3, BookIDs)], uint8(rule.ID)) {
			a.priority = 4
			a.score = 2000
		}
	}
	return a
}

func (a *castChoice) setPriority(c *Entity) bool {
	r := c.AutoSpellRule(a.rule)
	if c.Tactics.spell(a.rule.ID).Priority == 0 && r.Enabled {
		a.priority = r.Priority
		return true
	}
	return false
}

func betterCast(a, b castChoice, maximum bool) bool {
	if a.priority != b.priority {
		return a.priority < b.priority
	}
	if a.mode == b.mode && a.rank != b.rank {
		return a.rank > b.rank
	}
	if maximum && a.control != b.control {
		return !a.control
	}
	if a.score != b.score {
		return a.score > b.score
	}
	if a.benefit != b.benefit {
		return a.benefit > b.benefit
	}
	if a.rule.ManaCost != b.rule.ManaCost {
		return a.rule.ManaCost < b.rule.ManaCost
	}
	if a.distance != b.distance {
		return a.distance < b.distance
	}
	if a.target != b.target {
		return a.target < b.target
	}
	return a.rule.ID < b.rule.ID
}

func (a castChoice) targetBid() castChoice {
	a.score += a.focus
	return a
}

func (p *castPlanner) selectCast(choices []castChoice) (int, uint32) {
	c := &p.w.entities[p.ci]
	h := &c.CastHistory
	maximum := c.Tactics.Mage.Style == StyleMaximum
	// Focus chooses the automatic damage target. Its bonus cannot displace
	// support or control, or change which spells qualify for rotation.
	const autoDamage = TargetFocus + 1
	var winners [autoDamage + 1]int
	for i, a := range choices {
		group := a.mode
		if group == TargetAutomatic && a.attack && !a.control {
			group = autoDamage
		}
		prev := winners[group]
		if prev == 0 || betterCast(a.targetBid(), choices[prev-1].targetBid(), maximum) {
			winners[group] = i + 1
		}
	}
	best := -1
	for _, winner := range winners {
		if winner > 0 && (best < 0 || betterCast(choices[winner-1], choices[best], maximum)) {
			best = winner - 1
		}
	}
	top := choices[best]
	if !top.attack || top.control {
		return best, h.Tried
	}
	if top.blind {
		return p.blindChoice(choices, best)
	}
	if c.Tactics.Mage.Style == StyleEconomy {
		return best, h.Tried
	}
	margin := int64(c.Tactics.Mage.rotationMargin(c.Tactics.Mage.Style))
	rank := p.rotationRank(top.rule)
	for i, a := range choices {
		if i == best || !a.attack || a.priority != top.priority || a.target != top.target || a.mode != top.mode || a.blind || a.control || a.lethal != top.lethal ||
			a.score*100 < top.score*(100-margin) || a.benefit*100 < top.benefit*(100-margin) {
			continue
		}
		if other := p.rotationRank(a.rule); other > rank {
			rank, best = other, i
		}
	}
	if choices[best].rule.ID != top.rule.ID {
		choices[best].reason = CastRotate
	}
	return best, h.Tried
}

func (p *castPlanner) blindChoice(choices []castChoice, best int) (int, uint32) {
	c := &p.w.entities[p.ci]
	h := &c.CastHistory
	top := choices[best]
	var mask uint32
	for _, a := range choices {
		if a.attack && a.blind && a.priority == top.priority && a.target == top.target && a.mode == top.mode {
			mask |= 1 << a.rule.ID
		}
	}
	tried := h.Tried
	if mask&^tried == 0 {
		tried = 0
	}
	mask &^= tried
	if others := mask &^ (1 << h.LastSpell); others != 0 {
		mask = others
	}
	// Shuffle without reading the stream used to resolve hits.
	rng := random.SplitMix64{State: (uint64(c.ID)<<32 | uint64(h.Serial)) ^ p.w.tick*0x9e3779b97f4a7c15 ^ uint64(top.target)}
	var n int32
	for i, a := range choices {
		if mask&(1<<a.rule.ID) == 0 || a.target != top.target {
			continue
		}
		if rng.Uniform(n) == 0 {
			best = i
		}
		n++
	}
	choices[best].reason = CastBlind
	choices[best].benefit = 0
	return best, tried | 1<<choices[best].rule.ID
}

func (p *castPlanner) rotationRank(rule SpellRule) int {
	c := &p.w.entities[p.ci]
	remaining := 0
	if c.Tactics.Mage.Style == StyleTraining {
		if rule.School == 0 || rule.School >= skillSlots {
			return 0
		}
		level := p.w.trainedSkill(p.ci, int32(rule.School))
		remaining = int(p.w.rules.SkillCap() - max(0, level))
		if remaining <= 0 {
			return 0
		}
	}
	school, spell := BookIDs, BookIDs
	for i, id := range c.CastHistory.Order {
		if id == 0 {
			break
		}
		if id == uint8(rule.ID) {
			spell = i
		}
		if school == BookIDs {
			if r, ok := p.w.findSpell(uint32(id)); ok && r.School == rule.School {
				school = i
			}
		}
	}
	return (remaining*(BookIDs+1)+school)*(BookIDs+1) + spell
}

func (h *AutoCastHistory) record(a castChoice, tried uint32) {
	h.Serial++
	h.Tried = tried
	h.LastSpell, h.LastTarget, h.Reason = a.rule.ID, a.target, a.reason
	h.Estimate = int32(min(max(0, a.benefit+damageScale/2)/damageScale, 1<<31-1))
	id := uint8(a.rule.ID)
	at := slices.Index(h.Order[:], id)
	if at < 0 {
		at = len(h.Order) - 1
	}
	copy(h.Order[1:], h.Order[:at])
	h.Order[0] = id
}
