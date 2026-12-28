package ui

import (
	"slices"
	"strconv"
)

const spellPriority = 5

type tacticChoice struct {
	labelWord, hintWord string
}

type tacticField struct {
	name                string
	mage, spell         uint8
	manualOffset        uint8
	labelWord, hintWord string
	spellLabelWord      string
	choices             []tacticChoice
}

var (
	tacticTarget = tacticField{name: "target", mage: 1, spell: 1, labelWord: "autocast.target", choices: []tacticChoice{
		{labelWord: "autocast.auto", hintWord: "autocast.target_hint"},
		{labelWord: "autocast.threat_self", hintWord: "autocast.threat_self_hint"},
		{labelWord: "autocast.threat_mages", hintWord: "autocast.threat_mages_hint"},
		{labelWord: "autocast.strongest", hintWord: "autocast.strongest_hint"},
		{labelWord: "autocast.lowest", hintWord: "autocast.lowest_hint"},
		{labelWord: "autocast.wounded", hintWord: "autocast.wounded_hint"},
		{labelWord: "autocast.casters", hintWord: "autocast.casters_hint"},
		{labelWord: "autocast.ranged", hintWord: "autocast.ranged_hint"},
		{labelWord: "autocast.crowd", hintWord: "autocast.crowd_hint"},
		{labelWord: "autocast.focus", hintWord: "autocast.focus_hint"},
	}}
	tacticStyle = tacticField{name: "style", mage: 2, labelWord: "autocast.style", choices: []tacticChoice{
		{labelWord: "autocast.balanced", hintWord: "autocast.style_hint"},
		{labelWord: "autocast.maximum", hintWord: "autocast.maximum_hint"},
		{labelWord: "autocast.training", hintWord: "autocast.training_hint"},
		{labelWord: "autocast.economy", hintWord: "autocast.economy_hint"},
	}}
	tacticPosition = tacticField{name: "position", mage: 15, labelWord: "autocast.position", choices: []tacticChoice{
		{labelWord: "autocast.position_here", hintWord: "autocast.position_here_hint"},
		{labelWord: "autocast.position_allies", hintWord: "autocast.position_allies_hint"},
		{labelWord: "autocast.position_maneuver", hintWord: "autocast.position_maneuver_hint"},
	}}
	tacticEscort = tacticField{name: "escort", mage: 16, labelWord: "autocast.escort", hintWord: "autocast.escort_hint"}
	tacticSafety = tacticField{name: "safety", mage: 3, spell: 2, labelWord: "autocast.safety", choices: []tacticChoice{
		{labelWord: "autocast.strict", hintWord: "autocast.safety_hint"},
		{labelWord: "autocast.measured", hintWord: "autocast.measured_hint"},
		{labelWord: "autocast.high_risk", hintWord: "autocast.high_risk_hint"},
	}}
	tacticLead = tacticField{name: "lead", mage: 4, spell: 3, labelWord: "autocast.lead", choices: []tacticChoice{
		{labelWord: "autocast.auto", hintWord: "autocast.lead_hint"},
		{labelWord: "autocast.no", hintWord: "autocast.no_lead_hint"},
		{labelWord: "autocast.aggressive", hintWord: "autocast.long_lead_hint"},
	}}
	tacticCombos = tacticField{name: "combos", mage: 11, spell: 6, labelWord: "autocast.combos", choices: []tacticChoice{
		{labelWord: "autocast.yes", hintWord: "autocast.combos_hint"},
		{labelWord: "autocast.no", hintWord: "autocast.no_combos_hint"},
	}}
	tacticHiding = tacticField{name: "hiding", mage: 14, labelWord: "autocast.hiding", spellLabelWord: "autocast.hidden_mage", choices: []tacticChoice{
		{labelWord: "autocast.normal_combat", hintWord: "autocast.normal_combat_hint"},
		{labelWord: "autocast.preserve_hiding", hintWord: "autocast.preserve_hiding_hint"},
	}}
	tacticHidingTarget = tacticField{name: "hide-target", spell: 7, labelWord: "autocast.hide_target", choices: []tacticChoice{
		{labelWord: "autocast.hide_allies", hintWord: "autocast.hide_allies_hint"},
		{labelWord: "autocast.hide_self", hintWord: "autocast.hide_self_hint"},
		{labelWord: "autocast.hide_mages", hintWord: "autocast.hide_mages_hint"},
	}}
	tacticHidingDanger = tacticField{name: "hide-danger", spell: 8, labelWord: "autocast.hide_when", choices: []tacticChoice{
		{labelWord: "autocast.always", hintWord: "autocast.hide_always_hint"},
		{labelWord: "autocast.hide_danger", hintWord: "autocast.hide_danger_hint"},
	}}
	tacticMinimum   = tacticField{name: "minimum", spell: 4, labelWord: "autocast.minimum", hintWord: "autocast.minimum_hint"}
	tacticSacrifice = tacticField{name: "minimum", spell: 4, labelWord: "autocast.minimum", hintWord: "autocast.sacrifice_minimum_hint"}
	tacticBlock     = tacticField{name: "minimum", spell: 4, labelWord: "autocast.block", hintWord: "autocast.block_hint"}
	mageFields      = []tacticField{
		tacticStyle, tacticTarget, tacticPosition, tacticEscort, tacticSafety, tacticLead, tacticCombos,
		{name: "heal-reserve", mage: 10, labelWord: "autocast.heal_reserve", choices: []tacticChoice{
			{labelWord: "autocast.one_heal", hintWord: "autocast.heal_reserve_hint"},
			{labelWord: "autocast.no", hintWord: "autocast.no_heal_reserve_hint"},
		}},
		tacticHiding,
	}
	balancedMageFields = mageFieldsWithMargin(12)
	trainingMageFields = mageFieldsWithMargin(13)
	riskFields         = []tacticField{
		{name: "risk", mage: 5, labelWord: "autocast.risk", hintWord: "autocast.risk_hint"},
		{name: "floor", mage: 6, labelWord: "autocast.floor", hintWord: "autocast.floor_hint"},
		{name: "gate", mage: 9, labelWord: "autocast.gate", choices: []tacticChoice{
			{labelWord: "autocast.either", hintWord: "autocast.gate_hint"},
			{labelWord: "autocast.both", hintWord: "autocast.both_hint"},
			{labelWord: "autocast.only_resist", hintWord: "autocast.only_resist_hint"},
			{labelWord: "autocast.only_health", hintWord: "autocast.only_health_hint"},
		}},
		{name: "resist", mage: 7, labelWord: "autocast.resist", hintWord: "autocast.resist_hint"},
		{name: "health", mage: 8, labelWord: "autocast.ally_health", hintWord: "autocast.ally_health_hint"},
	}
)

func mageFieldsWithMargin(field uint8) []tacticField {
	margin := tacticField{name: "margin", mage: field, manualOffset: 1, labelWord: "autocast.margin", hintWord: "autocast.margin_hint"}
	return slices.Insert(slices.Clip(mageFields), 1, margin)
}

func tacticalFields(page int, e *SpellEntry, mages []MageAutocast) []tacticField {
	switch page {
	case autoMage:
		style := mages[0].Values[tacticStyle.mage-1]
		if slices.ContainsFunc(mages[1:], func(m MageAutocast) bool { return m.Values[tacticStyle.mage-1] != style }) {
			return mageFields
		}
		switch style {
		case 0:
			return balancedMageFields
		case 2:
			return trainingMageFields
		}
		return mageFields
	case autoRisk:
		return riskFields
	}
	var fields []tacticField
	if e.AutoSacrifice {
		return []tacticField{tacticSacrifice}
	}
	if e.AutoHiding {
		fields = append(fields, tacticHidingTarget, tacticHidingDanger)
		if len(mages) != 0 {
			field := tacticHiding
			field.labelWord = field.spellLabelWord
			fields = append(fields, field)
		}
	}
	if e.AutoAttack {
		fields = append(fields, tacticTarget)
	}
	if e.AutoArea {
		minimum := tacticMinimum
		if e.AutoWall {
			minimum = tacticBlock
		} else {
			fields = append(fields, tacticSafety)
		}
		fields = append(fields, minimum)
	}
	if e.AutoLead {
		fields = append(fields, tacticLead)
	}
	if e.AutoOverlap {
		fields = append(fields, tacticCombos)
	}
	off := tacticChoice{labelWord: "autocast.no", hintWord: "autocast.on_move_off_hint"}
	on := tacticChoice{labelWord: "autocast.yes", hintWord: "autocast.on_move_hint"}
	if e.AutoTeleport {
		on = tacticChoice{labelWord: "autocast.yes", hintWord: "autocast.on_move_teleport_hint"}
	} else if e.AutoWall {
		off = tacticChoice{labelWord: "autocast.no", hintWord: "autocast.on_move_wall_off_hint"}
		on = tacticChoice{labelWord: "autocast.yes", hintWord: "autocast.on_move_wall_hint"}
	}
	return append(fields, tacticField{name: "on-move", spell: 9, labelWord: "autocast.on_move", choices: []tacticChoice{off, on}})
}

func (p bookRulePanel) spellField(f tacticField) bool {
	return p.page == autoSpell && f.spell != 0
}

func (p bookRulePanel) inheritsMage(f tacticField) bool {
	return p.spellField(f) && f.mage != 0
}

func (p bookRulePanel) tacticValue(f tacticField) (value, resolved uint8, mixed bool) {
	if p.spellField(f) {
		holders := p.marked
		value = holders[0].Tactics[f.spell-1]
		mixed = slices.ContainsFunc(holders[1:], func(c BookAutocast) bool { return c.Tactics[f.spell-1] != value })
		return value, value, mixed
	}
	m := p.mages[0]
	value = m.Values[f.mage-1]
	resolved = m.Resolved[f.mage-1]
	mixed = slices.ContainsFunc(p.mages[1:], func(c MageAutocast) bool {
		return c.Values[f.mage-1] != value || c.Resolved[f.mage-1] != resolved
	})
	return value, resolved, mixed
}

func (v *Viewer) tacticNumber(f tacticField, value, resolved uint8) string {
	label := strconv.Itoa(int(resolved))
	if f.mage != tacticEscort.mage {
		label += "%"
	}
	if value == 0 {
		label = v.word("autocast.auto") + " " + label
	}
	return label
}

func (v *Viewer) tacticText(p bookRulePanel, f tacticField) (string, string) {
	value, resolved, mixed := p.tacticValue(f)
	var label string
	hint := f.hintWord
	switch {
	case len(f.choices) == 0 && p.spellField(f):
		label = strconv.Itoa(int(value))
		if value == 0 {
			label = v.word("autocast.auto")
		}
	case len(f.choices) == 0:
		label = v.tacticNumber(f, value, resolved)
	case p.inheritsMage(f) && value == 0:
		label = v.word("autocast.inherit")
		hint = "autocast.inherit_hint"
		if len(v.mageSettings) == 1 {
			resolved := v.mageSettings[0].Values[f.mage-1]
			hint = f.choices[resolved].hintWord
			label = v.word(f.choices[resolved].labelWord) + " " + v.word("autocast.inherited")
		}
	default:
		if p.inheritsMage(f) {
			value--
		}
		hint = f.choices[value].hintWord
		label = v.word(f.choices[value].labelWord)
	}
	if mixed {
		label += "*"
	}
	return label, hint
}

func (f tacticField) adjust(resolved uint8, step int, shift bool) uint8 {
	if step == 0 {
		return 0
	}
	floor, limit := 0, 100
	if f.mage == tacticEscort.mage {
		floor, limit = 1, 10
	} else if f.spell != 0 {
		limit = 20
	}
	if shift {
		step *= 10
	}
	return uint8(min(limit, max(floor, int(resolved)+step))) + f.manualOffset
}

func (v *Viewer) editTactic(p bookRulePanel, id int, shift bool) {
	if v.tacticSink == nil {
		return
	}
	if id == autoReset {
		for _, m := range p.mages {
			if p.page == autoRisk {
				for _, field := range riskFields {
					if m.Values[field.mage-1] != 0 {
						v.tacticSink(m.Owner, 0, field.mage, 0)
					}
				}
			} else {
				v.tacticSink(m.Owner, 0, 0, 0)
			}
		}
		return
	}
	f := p.fields[(id-autoFields)/4]
	value, resolved, _ := p.tacticValue(f)
	part := (id - autoFields) % 4
	step := 1
	if part == 1 {
		step = -1
	}
	if size := len(f.choices); size > 0 {
		if p.inheritsMage(f) {
			size++
		}
		value = uint8((int(value) + step + size) % size)
	} else {
		value = f.adjust(resolved, part-2, shift)
	}
	if p.spellField(f) {
		for _, c := range p.marked {
			if c.Tactics[f.spell-1] != value {
				v.tacticSink(c.Owner, p.entry.ID, f.spell, value)
			}
		}
		return
	}
	for _, c := range p.mages {
		if c.Values[f.mage-1] != value {
			v.tacticSink(c.Owner, 0, f.mage, value)
		}
	}
}

var castReasonWords = []string{
	"autocast.reason_heal", "autocast.reason_ward", "autocast.reason_control", "autocast.reason_finish",
	"autocast.reason_damage", "autocast.reason_crowd", "autocast.reason_blind", "autocast.reason_rotate",
	"autocast.reason_support", "autocast.reason_economy", "autocast.reason_threat", "autocast.reason_escape",
}

func (v *Viewer) lastCastHint() string {
	if len(v.mageSettings) != 1 {
		return ""
	}
	m := v.mageSettings[0]
	if m.Reason == 0 || int(m.Reason) > len(castReasonWords) {
		return ""
	}
	hint := "#" + v.word("autocast.last") + " " + m.LastSpell + "#" + v.word(castReasonWords[m.Reason-1])
	if e, ok := v.entityByID(m.LastTarget); ok && len(v.visiblePanelSelection([]MapEntity{e})) != 0 && e.Name != "" {
		hint += "#" + v.word("autocast.target") + " " + e.Name
	}
	if m.Estimate > 0 {
		hint += "#" + v.word("autocast.estimate") + " " + strconv.Itoa(int(m.Estimate))
	}
	return hint
}
