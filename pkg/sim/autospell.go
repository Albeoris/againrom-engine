package sim

import (
	"iter"
	"math/bits"
)

// A zero rule inherits the player's policy. An explicit disabled rule keeps
// its parameters and excludes the spell from automatic support.
type AutoSpellRule struct {
	Reserve                  uint16
	Priority                 uint8
	EmergencyHP              uint8
	Enabled, Percent, Always bool
	FinishHeal               bool
	AggressiveTeleport       bool
}

type AutoSpellSettings [BookIDs]AutoSpellRule

const (
	SpellThreatTicks    = 32
	autoSpellEnabled    = 1 << 27
	autoSpellPercent    = 1 << 28
	autoSpellAlways     = 1 << 29
	autoSpellFinish     = 1 << 30
	autoSpellAggressive = 1 << 31
	autoSpellEdit       = 1 << 26
)

func (r AutoSpellRule) valid() bool {
	return r == (AutoSpellRule{}) || r.Priority >= 1 && r.Priority <= 9 && r.EmergencyHP <= 100 && (!r.Percent || r.Reserve <= 100)
}

func (s AutoSpellSettings) Valid() bool {
	for _, r := range s {
		if !r.valid() {
			return false
		}
	}
	return true
}

func (r AutoSpellRule) flags() uint32 {
	var b uint32
	if r.Enabled {
		b |= autoSpellEnabled
	}
	if r.Percent {
		b |= autoSpellPercent
	}
	if r.Always {
		b |= autoSpellAlways
	}
	if r.FinishHeal {
		b |= autoSpellFinish
	}
	if r.AggressiveTeleport {
		b |= autoSpellAggressive
	}
	return b
}

func (r AutoSpellRule) Bits() uint32 {
	if !r.valid() {
		return 1 << 31
	}
	return uint32(r.Reserve) | uint32(r.Priority)<<16 | uint32(r.EmergencyHP)<<20 | r.flags()
}

func autoSpellFields(reserve uint16, priority, emergency uint8, bits uint32) AutoSpellRule {
	return AutoSpellRule{
		Reserve: reserve, Priority: priority, EmergencyHP: emergency,
		Enabled: bits&autoSpellEnabled != 0, Percent: bits&autoSpellPercent != 0, Always: bits&autoSpellAlways != 0,
		FinishHeal: bits&autoSpellFinish != 0, AggressiveTeleport: bits&autoSpellAggressive != 0,
	}
}

func AutoSpellRuleFromBits(bits uint32) (AutoSpellRule, bool) {
	r := autoSpellFields(uint16(bits), uint8(bits>>16)&15, uint8(bits>>20)&127, bits)
	return r, r.valid()
}

func (s *AutoSpellSettings) rule(id uint16) AutoSpellRule {
	if id == 0 || id > BookIDs {
		return AutoSpellRule{}
	}
	return s[id-1]
}

func (s AutoSpellSettings) Primary() uint16 {
	var best uint16
	for i, r := range s {
		if r.Enabled && (best == 0 || r.Priority < s[best-1].Priority) {
			best = uint16(i + 1)
		}
	}
	return best
}

func (e *Entity) AutoSpellEnabled(id uint16) bool {
	return id != 0 && (e.AutoSpell == id || e.AutoSpells.rule(id).Enabled)
}

func (e *Entity) AutoSpellConfigured(id uint16) bool {
	return id != 0 && (e.AutoSpell == id || e.AutoSpells.rule(id).Priority != 0)
}

func (w *World) autoSpellSetting(e *Entity, id uint16) AutoSpellRule {
	if !w.rules.PartyTactics() {
		return AutoSpellRule{}
	}
	return e.AutoSpells.rule(id)
}

// Idle and escort support must respect book overrides.
func (w *World) inheritsAutoSpell(ci int, id uint16) bool {
	if !w.rules.PartyTactics() {
		return true
	}
	e := &w.entities[ci]
	if e.AutoSpells.rule(id).Priority != 0 {
		return w.computerControlledUnit(*e)
	}
	s := e.Tactics.spell(id)
	return e.AutoSpell != id || s.HidingTarget == hideAllies && s.HidingDanger == 0 || w.computerControlledUnit(*e)
}

func IsElementalProtection(spell SpellRule) bool {
	return spell.EffectKind >= EffectProtectionFire && spell.EffectKind <= EffectProtectionEarth
}

func (e *Entity) AutoSpellRule(spell SpellRule) AutoSpellRule {
	if r := e.AutoSpells.rule(spell.ID); r.Priority != 0 {
		return r
	}
	r := AutoSpellRule{Enabled: e.AutoSpellEnabled(spell.ID), Priority: 5}
	switch {
	case TacticalSacrifice(spell):
		r.Priority = 9
	case spell.runsArm(teleportArm):
		r.Priority, r.EmergencyHP = 1, escapeThreshold
	case spell.Restorative:
		r.Priority, r.EmergencyHP, r.FinishHeal = 1, 50, true
		if r.Enabled {
			r.EmergencyHP = 100
		}
	case IsElementalProtection(spell):
		r.Priority = 2
		r.Always = r.Enabled
	case spell.Defensive:
		r.Priority = 3
	case !spell.Damaging:
		r.Priority = 4
	}
	return r
}

// ApplyAutocast is shared by the command dispatcher and paused book previews.
func (e *Entity) ApplyAutocast(w *World, c Command) bool {
	if c.Kind != KindAutocast || e.ID != c.Entity || c.Y != 0 && !w.rules.PartyTactics() {
		return false
	}
	if c.Y&^0xffff == autoTacticEdit {
		return e.applyTactic(w, c)
	}
	if c.Y == 0 {
		e.AutoSpells = AutoSpellSettings{}
		e.AutoSpell = 0
		if c.X > 0 && c.X <= 0xffff {
			e.AutoSpell = uint16(c.X)
		}
		return true
	}
	r := autoSpellFields(c.Spell, uint8(c.Y>>8), uint8(c.Y), uint32(c.Y))
	if c.X < 1 || c.X > BookIDs || !r.valid() || uint32(c.Y)&^0xffff != autoSpellEdit|r.flags() {
		return false
	}
	if r.Priority != 0 {
		spell, known := w.bookSpell(*e, uint32(c.X))
		if !known || !CastsUnbidden(spell) || r.AggressiveTeleport && !spell.runsArm(teleportArm) {
			return false
		}
	}
	if old := e.AutoSpell; old > 0 && old <= BookIDs && e.AutoSpells.rule(old).Priority == 0 && old != uint16(c.X) {
		if spell, known := w.bookSpell(*e, uint32(old)); known && autoCastable(spell) && CastsUnbidden(spell) {
			e.AutoSpells[old-1] = e.AutoSpellRule(spell)
		}
	}
	if r.Priority == 0 {
		e.Tactics.Spells[c.X-1] = SpellTactics{}
	}
	e.AutoSpells[c.X-1] = r
	e.AutoSpell = e.AutoSpells.Primary()
	return true
}

// Iterate only enabled slots, by priority then table id. The book, attack
// reach and the single selection in a native save agree on this order.
func (w *World) armedBook(e *Entity) iter.Seq[SpellRule] {
	return func(yield func(SpellRule) bool) {
		if e.AutoSpell == 0 {
			return
		}
		if w.autoSpellSetting(e, e.AutoSpell).Priority == 0 {
			if spell, ok := w.bookSpell(*e, uint32(e.AutoSpell)); ok && autoCastable(spell) {
				yield(spell)
			}
			return
		}
		var byPriority [10]uint32
		for i, r := range e.AutoSpells {
			if r.Enabled && r.Priority > 0 && int(r.Priority) < len(byPriority) {
				byPriority[r.Priority] |= 1 << (i + 1)
			}
		}
		for _, ids := range byPriority {
			for ; ids != 0; ids &= ids - 1 {
				id := uint32(bits.TrailingZeros32(ids))
				spell, ok := w.bookSpell(*e, id)
				if ok && CastsUnbidden(spell) && e.AutoSpells[id-1].affords(e, spell) && !yield(spell) {
					return
				}
			}
		}
	}
}

func (r AutoSpellRule) affords(e *Entity, spell SpellRule) bool {
	after := int64(e.Mana) - int64(spell.ManaCost)
	if r.Percent {
		return after*100 >= int64(max(e.MaxMana, 0))*int64(r.Reserve)
	}
	return after >= int64(r.Reserve)
}

func (r AutoSpellRule) urgentHeal(t *Entity) bool {
	return int64(t.HP)*100 < int64(t.MaxHP)*int64(r.EmergencyHP)
}

func (r AutoSpellRule) needsHeal(t *Entity, minimum int64) bool {
	if int16(t.HealthRegenPeriod) == 0 || minimum <= 0 {
		return false
	}
	if r.urgentHeal(t) {
		return true
	}
	missing := int64(t.MaxHP) - int64(t.HP)
	if r.FinishHeal {
		return missing <= minimum
	}
	return missing >= minimum
}

func (e *Entity) ageSpellThreat() {
	for i, ticks := range e.SpellThreat {
		if ticks > 0 {
			e.SpellThreat[i]--
		}
	}
}

func (w *World) noteSpellThreat(ci, ti int, spell SpellRule) {
	if spell.School < 1 || spell.School > 5 || !goesAtFoes(spell) || ci < 0 || ti < 0 || ci >= len(w.entities) || ti >= len(w.entities) {
		return
	}
	source, t := &w.entities[ci], &w.entities[ti]
	if source.Owner == t.Owner || !w.hostileTo(source, t) && !w.hostileTo(t, source) {
		return
	}
	if o := w.castObservation; o != nil && w.playerControlledUnit(*t) && !isMage(*t) {
		o.spellThreats = append(o.spellThreats, SpellImpact{Target: t.ID, School: spell.School})
	}
	if !w.rules.PartyTactics() || int(spell.School) > len(t.SpellThreat) {
		return
	}
	element := spell.School - 1
	for _, ward := range w.spells {
		if ward.EffectKind != EffectProtectionFire+EffectKind(element) {
			continue
		}
		for i := range w.entities {
			e := &w.entities[i]
			if e.AutoSpell == 0 || e.OffMap || !e.Alive() {
				continue
			}
			if r := e.AutoSpells.rule(ward.ID); r.Enabled && !r.Always && w.ownOrAllied(e, t) {
				t.SpellThreat[element] = SpellThreatTicks
				return
			}
		}
	}
}

func (p *castPlanner) elementalThreat(ti int, ward SpellRule) bool {
	element := uint8(ward.EffectKind - EffectProtectionFire)
	return p.w.entities[ti].SpellThreat[element] > 0 || p.w.incomingThreat(p.ci, ti, element+1, &p.sight) ||
		ward.EffectKind == EffectProtectionWater && p.poisonThreat(ti)
}

func (p *castPlanner) poisonThreat(ti int) bool {
	w := p.w
	t := &w.entities[ti]
	first, _ := effectIndex(w.attached, t.ID, 0)
	for i := first; i < len(w.attached) && w.attached[i].Target == t.ID; i++ {
		e := &w.attached[i]
		if !e.pulsePending() || !areaRow(w.spellArm(e.Spell)).poison {
			continue
		}
		water, _ := p.protection(ti, 2)
		if poisonDamage(e.Magnitude, int32(water)) > 0 {
			return true
		}
	}
	if t.Domain == DomainAir {
		return false
	}
	harmful := func(rule SpellRule, power int32, source int) bool {
		if !areaRow(rule.arm()).poison || rule.EffectMode&EffectContinuous == 0 || !w.areaHitAllowed(source, rule, *t) {
			return false
		}
		_, damage, _ := p.areaPayload(rule, power, ti, source, unknownHitPoints)
		return damage > 0
	}
	for _, d := range p.pending {
		if d.rule.Area && footprintHits(d.cells, CellPoint{t.X, t.Y}, t.TokenSize) > 0 && w.autoChoiceSees(p.ci, d.source, &p.sight) && harmful(d.rule, d.power, d.source) {
			return true
		}
	}
	return p.cloudThreat(ti, func(rule SpellRule, layer CellEffect) bool {
		source := -1
		if layer.HasCaster {
			source = indexOfEntity(w.entities, layer.Caster)
		}
		return harmful(rule, int32(layer.Power), source)
	})
}

func (w *World) incomingThreat(ci, ti int, school uint8, sight *autoChoiceSight) bool {
	t := &w.entities[ti]
	return w.incomingSpell(t.ID, func(id EntityID, spell SpellRule) bool {
		if spell.School == 0 || spell.School > 5 || school != 0 && spell.School != school || !goesAtFoes(spell) {
			return false
		}
		i := indexOfEntity(w.entities, id)
		return i >= 0 && w.entities[i].Owner != t.Owner && (w.hostileTo(&w.entities[i], t) || w.hostileTo(t, &w.entities[i])) && w.autoChoiceSees(ci, i, sight)
	})
}

func (w *World) autoSpellCovered(caster *Entity, target EntityID, spell SpellRule) bool {
	if spell.Area || spell.Damaging {
		return false
	}
	if goesAtFoes(spell) {
		if _, active := effectIndex(w.attached, target, spell.ID); active {
			return true
		}
	}
	return w.incomingSpell(target, func(id EntityID, other SpellRule) bool {
		i := indexOfEntity(w.entities, id)
		return other.ID == spell.ID && i >= 0 && w.ownOrAllied(caster, &w.entities[i])
	})
}

func (w *World) incomingSpell(target EntityID, match func(EntityID, SpellRule) bool) bool {
	for _, c := range w.bookCasts {
		if f := c.flight(); c.Phase == bookCharging && !f.AtCell && f.Target == target {
			if spell, ok := w.findSpell(uint32(f.Spell)); ok && match(c.Caster, spell) {
				return true
			}
		}
	}
	for _, d := range w.deliveries {
		if d.HasCaster && !d.AtCell && d.TargetKind == AttackTargetUnit && d.Target == target && match(d.Caster, d.Rule) {
			return true
		}
	}
	return false
}
