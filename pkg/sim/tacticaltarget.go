package sim

type tacticalEnemy struct {
	ti                    int
	self, mages           int
	pressure              int
	distance              int
	focus, caster, ranged bool
	strength              int64
	wounds, remaining     int64
	continuing            bool
}

func (p *castPlanner) enemy(ti int) tacticalEnemy {
	w := p.w
	c, t := p.caster(), &w.entities[ti]
	level := p.knowledge(ti)
	charge, casting := p.foeCasts[ti]
	cast := charge.flight()
	e := tacticalEnemy{ti: ti, distance: int(cellOf(c).chebyshevTo(cellOf(t))), caster: casting || isMage(*t)}
	e.wounds, e.remaining = p.visibleHealth(ti)
	e.continuing = c.CastHistory.LastSpell != 0 && c.CastHistory.LastTarget == t.ID
	if level >= 3 {
		e.ranged = t.Reach > 1 && !e.caster
		e.strength = 2*int64(t.DamageBase) + int64(t.DamageSpread)
	}
	if level == 0 {
		e.strength = 1 << 46
	} else {
		e.strength += int64(t.MaxHP) / 10
	}
	if e.caster {
		e.strength += 32
	}
	for _, i := range p.friends {
		ally := &w.entities[i]
		if !w.ownOrAllied(c, ally) {
			continue
		}
		if i != p.ci && ally.HasAttackTarget && ally.AttackTargetKind == AttackTargetUnit && ally.AttackTarget == t.ID {
			e.focus = true
		}
		if !isMage(*ally) {
			continue
		}
		dist := int(cellOf(t).chebyshevTo(cellOf(ally)))
		danger := max(1, 32-dist*3)
		if t.Transit != 0 {
			d := stepOf[t.Facing>>5]
			if (cell{t.X + d[0], t.Y + d[1]}).chebyshevTo(cellOf(ally)) < int64(dist) {
				danger += 5
			}
		}
		// Contact persists between swings. Explicit threat modes still track the wind-up.
		if t.AttackPhase == AttackCharging || t.AttackPhase == AttackCasting {
			if t.HasAttackTarget && t.AttackTargetKind == AttackTargetUnit && t.AttackTarget == ally.ID {
				danger += 48
				if dist > 1 && !e.caster {
					e.ranged = true
				}
			} else {
				danger /= 2
			}
		} else if dist <= 1 {
			e.pressure = max(e.pressure, danger+48)
		}
		if casting {
			rule, ok := w.findSpell(uint32(cast.Spell))
			if ok && goesAtFoes(rule) && (!cast.AtCell && cast.Target == ally.ID || cast.AtCell && (cell{cast.X, cast.Y}).chebyshevTo(cellOf(ally)) <= int64(rule.Radius)) {
				danger += 64
			}
		}
		if i == p.ci {
			e.self = danger
		}
		e.mages = max(e.mages, danger)
	}
	return e
}

const healthScale = 10000

func (p *castPlanner) visibleHealth(ti int) (wounds, remaining int64) {
	t := &p.w.entities[ti]
	hp, steps := int64(t.HP), int64(10)
	if p.knowledge(ti) >= 1 {
		hp, steps = int64(p.hp(ti)), healthScale
		remaining = hp * damageScale
	}
	left := hp * steps / max(1, int64(t.MaxHP))
	return (steps - min(steps, left)) * healthScale / steps, remaining
}

func (p *castPlanner) targetRank(e tacticalEnemy, mode uint8) int64 {
	switch mode {
	case TargetThreatSelf:
		return int64(e.self)
	case TargetThreatMages:
		return int64(e.mages)
	case TargetStrongest:
		return e.strength
	case TargetLowestHP:
		if p.knowledge(e.ti) >= 1 {
			return 1<<34 - int64(p.hp(e.ti))
		}
		fallthrough
	case TargetMostWounded:
		return e.wounds
	case TargetCasters:
		if e.caster {
			return 1
		}
	case TargetRanged:
		if e.ranged {
			return 1
		}
	case TargetFocus:
		if e.focus {
			return 1
		}
	}
	return 0
}

func (rule SpellRule) dealsSpellDamage() bool {
	return rule.Damaging || spellArmOf(rule.arm()).drain || areaRow(rule.arm()).poison
}

func (p *castPlanner) attackAdmits(rule SpellRule, ti int) bool {
	w := p.w
	t := &w.entities[ti]
	return w.autoCastArmAdmits(rule.arm(), *t) && spellTargetable(*t, rule) && !w.autoSpellCovered(p.caster(), t.ID, rule) && p.hp(ti) > 0
}

func (p *castPlanner) attackChoice(rule SpellRule, power int32, e tacticalEnemy, m MageTactics, s SpellTactics) (castChoice, bool) {
	w := p.w
	ti := e.ti
	c, t := p.caster(), &w.entities[ti]
	reach := spellRangeOf(w.rules, rule, power, rangeCast)
	if TacticalWall(rule) {
		reach += 6
	}
	if !w.withinCastReach(c, t, reach, reachChoice) {
		if p.position != nil && c.Tactics.Mage.Position == PositionManeuver && !c.HasEscortTarget && !TacticalWall(rule) &&
			w.withinCastReach(c, t, reach+positionRadius, reachChoice) && p.attackAdmits(rule, ti) {
			p.position.goals = append(p.position.goals, castGoal{rule: rule, power: power, reach: reach, ti: ti, foe: e})
		}
		return castChoice{}, false
	}
	arm := spellArmOf(rule.arm())
	a := castChoice{rule: rule, target: t.ID, mode: m.Target, attack: true, reason: CastDamage, priority: 4, distance: e.distance}
	a.command = Cast(c.ID, t.ID, SpellID(rule.ID))
	if !p.attackAdmits(rule, ti) {
		return a, false
	}
	_, known := p.protection(ti, rule.School)
	a.rank = p.targetRank(e, m.Target)
	a.blind = !known && rule.dealsSpellDamage()
	switch {
	case rule.Area:
		area, ok := p.planArea(rule, power, ti, m, s.MinTargets)
		if !ok {
			return a, false
		}
		a.command = CastAt(c.ID, SpellID(rule.ID), area.at)
		a.barrier = area.barrier
		a.benefit, a.primary, a.lethal = area.score, area.primaryScore, area.lethal && known
		if TacticalWall(rule) || !rule.Damaging && !areaRow(rule.arm()).poison {
			a.reason = CastControl
		} else if area.targets > 1 {
			a.reason = CastCrowd
		}
	case rule.Damaging || arm.drain:
		low, mean, _ := p.damage(rule, power, ti)
		a.primary, a.benefit = mean, mean
		a.lethal = known && low >= p.hp(ti)
		if arm.drain && m.Style != StyleMaximum {
			a.benefit += min(mean, max(0, int64(c.MaxHP)-int64(c.HP))*damageScale)
		}
		if arm.prismatic {
			for _, other := range w.prismaticPick(p.ci, ti, rule, power, p.rayCandidates()) {
				if other != ti && w.spellActsOn(w.entities[other], rule) {
					_, more, _ := p.damage(rule, power, other)
					a.benefit += more
					a.reason = CastCrowd
				}
			}
		}
	default:
		a.reason = CastControl
		a.benefit = int64(max(1, e.mages/2)) * damageScale
		if e.caster {
			a.benefit += 12 * damageScale
		}
		if arm.stoneCurse {
			res, _ := p.protection(ti, 4)
			a.benefit = a.benefit * max(0, 100-int64(res)) / 100
		}
		a.primary = a.benefit
	}
	if a.benefit <= 0 || a.primary <= 0 && (w.holdsOrderedVictim(*c) || m.Target != TargetAutomatic && m.Target != TargetCrowd) {
		return a, false
	}
	single := a.reason == CastDamage
	a.control = a.reason == CastControl
	a.score = a.benefit
	if m.Target != TargetAutomatic && m.Target != TargetCrowd {
		a.score = a.primary
	}
	if m.Style == StyleEconomy {
		a.reason = CastEconomy
	}
	if m.Target == TargetAutomatic && m.Style != StyleMaximum {
		threat := max(e.pressure, e.mages)
		a.score = a.score * int64(100+threat) / 100
		if threat >= 64 || a.control && threat >= 29 {
			a.priority, a.reason = 2, CastThreat
		}
	}
	if a.lethal && m.Target != TargetCrowd && m.Style != StyleMaximum {
		if m.Target == TargetAutomatic {
			a.score += finishValue
			if e.caster || e.mages >= 26 || e.focus {
				a.priority = min(a.priority, 3)
			}
		}
		a.reason = CastFinish
	}
	if m.Target == TargetAutomatic && m.Style != StyleMaximum && single && a.primary > 0 {
		a.focus = e.focusValue(a)
	}
	if m.Style == StyleEconomy {
		cost := max(1, int64(rule.ManaCost))
		a.score = a.score * 100 / cost
		a.focus = a.focus * 100 / cost
	}
	if a.barrier {
		a.priority, a.reason = 1, CastThreat
		a.score = min(a.score, escapeScore-1)
	}
	return a, true
}

const finishValue = 24 * damageScale

func (e tacticalEnemy) focusValue(a castChoice) int64 {
	wounds := e.wounds
	if e.remaining == 0 {
		wounds = max(0, wounds-healthScale/10)
	}
	progress := wounds * finishValue / healthScale
	if e.remaining > 0 && !a.lethal {
		progress += min(a.primary, e.remaining) * finishValue / e.remaining
	}
	if e.continuing {
		progress += progress / 10
	}
	return progress
}
