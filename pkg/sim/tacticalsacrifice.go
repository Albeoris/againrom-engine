package sim

func (p *castPlanner) sacrificeChoice(rule SpellRule) (castChoice, bool) {
	w := p.w
	c := &w.entities[p.ci]
	r := c.AutoSpells.rule(rule.ID)
	s := c.Tactics.spell(rule.ID)
	if !r.Enabled || r.Reserve != 0 || !CastsUnbidden(rule) || !w.playerControlledSlot(c.Owner) || w.preserveHiding(p.ci) {
		return castChoice{}, false
	}
	minimum := max(1, int(s.MinTargets))
	if len(p.foes) < minimum || c.hasQueuedOrder() || c.HasTarget || w.orderState(c).step || !c.InLife(LifeStanding) || c.HP == 1 && c.Mana == 0 {
		return castChoice{}, false
	}
	rule, power, refusal := w.bookCastRow(*c, uint32(rule.ID), false)
	x, y := w.unitAimCell(c)
	if refusal != "" || w.areaLandingRefusal(rule, uint16(power), x, y) != "" {
		return castChoice{}, false
	}
	pools := *c
	if !w.bookAlreadyPaid(c.ID, rule.ID) {
		debitBook(&pools, rule)
	}
	base, spread := sacrificeDamage(pools, uint16(power))
	damage := rule.withAreaDamage(base, base+spread)
	at := CellPoint{x, y}
	cells := p.areaCells(rule, power, at, at)
	if len(cells) == 0 {
		return castChoice{}, false
	}
	eta := int(ringStageDelay(rule.arm())) + (ringStageCount(rule.arm())-1)*ringStageInterval
	if !p.releasing {
		eta += int(castWindupTicks(*c))
	}
	var kills int
	var benefit int64
	for _, ti := range p.foes {
		t := &w.entities[ti]
		if edgeDistance(c, t) > sightRings && !t.HasAttackTarget && !w.InReach(*t, *c) {
			continue
		}
		if !p.sacrificeKills(ti, damage, cells, eta) {
			return castChoice{}, false
		}
		kills++
		benefit += int64(t.HP) * damageScale
	}
	if kills < minimum || p.sacrificeExposed(p.ci, eta) {
		return castChoice{}, false
	}
	check := *p
	check.area = areaSearch{rule: damage, settings: c.Tactics.Mage.WithSpell(s), paths: make(map[int]areaPath)}
	if _, ok := check.areaSafe(cells, eta); !ok {
		return castChoice{}, false
	}
	return castChoice{command: Cast(c.ID, c.ID, SpellID(rule.ID)), target: c.ID, rule: rule, priority: 9, reason: CastFinish, lethal: true, benefit: benefit}, true
}

func (p *castPlanner) sacrificeKills(ti int, damage SpellRule, cells []uint16, eta int) bool {
	w := p.w
	c, t := &w.entities[p.ci], &w.entities[ti]
	if _, known := p.protection(ti, damage.School); !known || p.knowledge(ti) < 1 || !t.InLife(LifeStanding) || !w.spellActsOn(*t, damage) || !w.areaHitAllowed(p.ci, damage, *t) {
		return false
	}
	state := w.orderState(t)
	if state.step || t.HasTarget || state.charging() || state.scrollBegun() {
		return false
	}
	if t.strikeAhead() && int(t.AttackCountdown) <= eta {
		return false
	}
	if !t.swingBegun() && w.InReach(*t, *c) && w.windUpTicks(*t, w.rangedExtra(*t, *c)) <= int64(eta) {
		return false
	}
	if w.incomingSpell(t.ID, func(source EntityID, spell SpellRule) bool {
		i := indexOfEntity(w.entities, source)
		return (spell.Restorative || spell.EffectKind == EffectProtectionFire) && i >= 0 && w.autoChoiceSees(p.ci, i, &p.sight)
	}) {
		return false
	}
	hits := footprintHits(cells, CellPoint{t.X, t.Y}, t.TokenSize)
	if hits == 0 || p.pendingSacrifice(ti) {
		return false
	}
	low, _, _ := p.areaPayload(damage, 0, ti, p.ci, unknownHitPoints)
	hp := t.HP
	if hp < t.MaxHP && t.HealthRegenPeriod != 0 {
		rest := uint8(regenScale - 1)
		for i := 0; i < eta; i += healthRegenCycle {
			if t.CurrentProfileBasis == ProfileOriginalCurrent {
				regenerateCurrentPart(&hp, t.MaxHP, t.HealthRegenPeriod, &rest, 2, t.HealthRegeneration, 3, regenPart{})
			} else {
				regenerate(&hp, t.MaxHP, t.HealthRegenPeriod, &rest, 2, t.HealthRegeneration, 3, regenPart{})
			}
		}
		hp = max(t.HP, hp)
	}
	for _, effect := range w.attached {
		if effect.Target == t.ID && effect.Kind == EffectHealth && (effect.Magnitude > 0 && effect.pulsePending() || effect.Magnitude < 0 && effect.Mode&EffectContinuous == 0 && int(effect.Remaining) <= eta) {
			return false
		}
	}
	return LifeDead.Holds(int64(hp)-int64(low)*int64(hits), int64(t.MaxHP), t.Undying)
}

func (p *castPlanner) pendingSacrifice(ti int) bool {
	for _, d := range p.pending {
		if d.source != p.ci && TacticalSacrifice(d.rule) && p.areaTouches(d.rule, d.cells, ti) {
			return true
		}
	}
	return false
}

func (p *castPlanner) sacrificeExposed(ti, eta int) bool {
	w := p.w
	t := &w.entities[ti]
	if p.reserved(ti) > 0 || p.pendingSacrifice(ti) || p.poisonThreat(ti) || w.incomingThreat(p.ci, ti, 0, &p.sight) || t.HealthRegeneration < -regenPercent {
		return true
	}
	for _, effect := range w.attached {
		if effect.Target != t.ID {
			continue
		}
		if effect.Kind == EffectHealth && !areaRow(w.spellArm(effect.Spell)).poison && (effect.Magnitude < 0 && effect.pulsePending() || effect.Magnitude > 0 && effect.Mode&EffectContinuous == 0) {
			return true
		}
		if int(effect.Remaining) <= eta && (effect.Kind == EffectProtectionFire || effect.Kind == EffectProtectionWater || effect.Spell == w.blessingSpell() && w.sessionBlessed(ti)) {
			return true
		}
	}
	for _, tower := range w.buildingCasters {
		rule, ok := w.findSpell(uint32(tower.Spell))
		if ok && goesAtFoes(rule) && w.buildingCastTarget(tower, rule, ti) && w.perceives(perception{purpose: perceiveCast, set: p.sight.set, atCell: true, at: cell{int32(tower.X), int32(tower.Y)}}) {
			return true
		}
	}
	for _, field := range w.effects {
		if field.Mode != areaModeRing {
			continue
		}
		rule, ok := w.findSpell(uint32(field.Spell))
		if ok && p.areaTouches(rule, w.areaEnvelope(field, rule, nil), ti) {
			return true
		}
	}
	return false
}
