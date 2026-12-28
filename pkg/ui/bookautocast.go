package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"strconv"
	"strings"
)

type AutocastRule struct {
	Reserve                  uint16
	Priority                 uint8
	EmergencyHP              uint8
	Enabled, Percent, Always bool
	FinishHeal               bool
	AggressiveTeleport       bool
}

type BookAutocast struct {
	Owner   uint32
	Rule    AutocastRule
	Inherit bool
	Tactics [9]uint8
}

type healthThreshold struct {
	labelWord, hintWord string
	minimum, fallback   int
}

func (e *SpellEntry) healthThreshold() healthThreshold {
	switch {
	case e.AutoHeal:
		return healthThreshold{labelWord: "autocast.health", hintWord: "autocast.health_hint"}
	case e.AutoTeleport || e.AutoHiding:
		word := "autocast.teleport_hint"
		if e.AutoHiding {
			word = "autocast.hide_threshold_hint"
		}
		return healthThreshold{labelWord: "autocast.teleport", hintWord: word, minimum: 1, fallback: 30}
	}
	return healthThreshold{}
}

func (h healthThreshold) percent(r AutocastRule, step int) uint8 {
	value := int(r.EmergencyHP)
	if value == 0 {
		value = h.fallback
	}
	return uint8(min(100, max(h.minimum, value+step)))
}

type MageAutocast struct {
	Owner            uint32
	Values, Resolved [16]uint8
	LastSpell        string
	LastTarget       uint32
	Reason           uint8
	Estimate         int32
}

func (v *Viewer) SetMageTactics(mages []MageAutocast) {
	v.mageSettings = mages
}

func (v *Viewer) SetTacticSink(fn func(owner, spell uint32, field, value uint8)) {
	v.tacticSink = fn
}

func (v *Viewer) closeAutocast() {
	v.autocastTab = 0
	v.autocastPress.Clear()
}

const (
	autoSurface = iota
	autoToggle
	autoSpell
	autoMage
	autoRisk
	autoReset
	autoManaLess
	autoManaMore
	autoUnits
	autoPriorityLess
	autoPriorityMore
	autoHealthLess
	autoHealthMore
	autoShield
	autoHealMode
	autoTeleportMode
	autoName
	autoSacrificeCost
	autoReserveLabel
	autoReserveValue
	autoPriorityLabel
	autoPriorityValue
	autoConditionLabel
	autoModeLabel
	autoHealthValue
	autoTabs
	autoFields
)

const autoPitch = 28

type bookRulePanel struct {
	controlLayout
	entry  *SpellEntry
	marked []BookAutocast
	mages  []MageAutocast
	page   int
	fields []tacticField
	health healthThreshold
}

func (p bookRulePanel) contains(at image.Point) bool {
	_, found := p.hit(at)
	return found
}

func (v *Viewer) autocastPanel() bookRulePanel {
	if !v.spellbookHeld || v.autocastSink == nil || v.itemCast != nil {
		return bookRulePanel{}
	}
	bar, cols, ok := v.spellbookBar()
	if !ok {
		return bookRulePanel{}
	}
	var entry *SpellEntry
	for i := range v.spellbook {
		e := &v.spellbook[i]
		if i < cols*bookRows && e.ID == v.selectedSpell && !e.ManualOnly && !e.Unavailable && len(e.AutoRules) != 0 {
			entry = e
			break
		}
	}
	mages := v.mageSettings
	if v.tacticSink == nil {
		mages = nil
	}
	if len(mages) == 0 && entry == nil {
		return bookRulePanel{}
	}
	return bookRuleLayout(bar, cols, entry, mages, v.autocastTab)
}

func bookRuleLayout(bar image.Rectangle, cols int, e *SpellEntry, mages []MageAutocast, page int) bookRulePanel {
	p := bookRulePanel{entry: e}
	if e != nil && e.Autocast {
		p.marked = e.AutoRules
		unmarked := func(c BookAutocast) bool { return !c.Rule.Enabled }
		if slices.ContainsFunc(p.marked, unmarked) {
			p.marked = slices.DeleteFunc(slices.Clone(p.marked), unmarked)
		}
	}
	if page == autoSpell && len(p.marked) == 0 || page != autoSpell && len(mages) == 0 {
		page = 0
	}
	p.page = page
	x := bar.Min.X + (bar.Dx()-bookBarW)/2
	top := bar.Min.Y
	var strip image.Rectangle
	wing := (bar.Dx() - bookAtlasW(cols)) / 2
	tab := func(id, index int) {
		at := image.Pt(x+44+index*132, top-autoPitch)
		if wing >= 140 {
			at = image.Pt(bar.Max.X-wing/2-64, bar.Min.Y+3+index*26)
		}
		r := image.Rectangle{Min: at, Max: at.Add(image.Pt(128, 24))}
		p.controlLayout = append(p.controlLayout, controlRow{id: id, rect: r})
		strip = strip.Union(r)
	}
	if e != nil {
		tab(autoToggle, 0)
		if len(p.marked) > 0 {
			tab(autoSpell, 1)
		}
	}
	if len(mages) != 0 {
		tab(autoMage, 2)
	}
	p.controlLayout = append(p.controlLayout, controlRow{id: autoTabs, rect: strip, Disabled: true})
	if page == 0 {
		return p
	}
	top = min(top, strip.Min.Y)
	p.mages = mages
	if page == autoSpell && e.AutoHiding {
		p.mages = slices.DeleteFunc(slices.Clone(mages), func(m MageAutocast) bool {
			return !slices.ContainsFunc(p.marked, func(c BookAutocast) bool { return c.Owner == m.Owner })
		})
	}
	p.fields = tacticalFields(page, e, p.mages)
	rows := 1 + len(p.fields)
	pitch, styleSpace := autoPitch, 0
	if page == autoMage {
		pitch = min(pitch, (top-22)/(1+len(balancedMageFields)))
		styleSpace = (len(balancedMageFields) - len(p.fields)) * pitch
	}
	mode := 0
	if page == autoSpell {
		rows++
		p.health = e.healthThreshold()
		if e.AutoHiding {
			if danger, _, mixed := p.tacticValue(tacticHidingDanger); mixed || danger == 0 {
				p.health = healthThreshold{}
			}
		}
		if p.health.labelWord != "" {
			rows++
		}
		if e.AutoTeleport {
			mode = autoTeleportMode
		} else if e.AutoProtection {
			mode = autoShield
		}
		if mode != 0 {
			rows++
		}
	}
	box := image.Rect(x, top-rows*pitch-styleSpace-22, x+bookBarW, top)
	if pitch < 22 || box.Min.Y < 0 {
		p.page = 0
		p.fields = nil
		return p
	}
	add := func(id, row, left, w int) {
		y := box.Min.Y + 13 + row*pitch
		if styleSpace > 0 && row > 1 {
			y += styleSpace * (row - 1) / (len(p.fields) - 1)
		}
		r := image.Rect(x+left, y, x+left+w, y+min(24, pitch-2))
		p.controlLayout = append(p.controlLayout, controlRow{id: id, rect: r})
	}
	add(autoReset, 0, 364, 72)
	if page == autoSpell {
		add(autoName, 0, 44, 312)
		if e.AutoSacrifice {
			add(autoSacrificeCost, 1, 44, 213)
		} else {
			add(autoReserveLabel, 1, 44, 81)
			add(autoManaLess, 1, 126, 23)
			add(autoReserveValue, 1, 149, 48)
			add(autoManaMore, 1, 197, 23)
			add(autoUnits, 1, 223, 34)
		}
		add(autoPriorityLabel, 1, 260, 80)
		add(autoPriorityLess, 1, 340, 23)
		add(autoPriorityValue, 1, 363, 50)
		add(autoPriorityMore, 1, 413, 23)
		if p.health.labelWord != "" {
			left := 44
			if e.AutoHeal {
				add(autoHealMode, 2, 44, 116)
				left = 164
			}
			add(autoConditionLabel, 2, left, 330-left)
			add(autoHealthLess, 2, 334, 24)
			add(autoHealthValue, 2, 358, 54)
			add(autoHealthMore, 2, 412, 24)
		}
		if mode != 0 {
			row := rows - len(p.fields) - 1
			add(autoModeLabel, row, 44, 190)
			add(mode, row, 242, 194)
		}
	} else {
		add(autoName, 0, 44, 168)
		add(autoRisk, 0, 216, 144)
	}
	for i := range p.fields {
		row := rows - len(p.fields) + i
		id := autoFields + i*4
		add(id, row, 44, 151)
		add(id+1, row, 198, 24)
		add(id+2, row, 225, 184)
		add(id+3, row, 412, 24)
	}
	p.controlLayout = append(p.controlLayout, controlRow{id: autoSurface, rect: box})
	return p
}

func (p bookRulePanel) controls() windowSpec {
	var s windowSpec
	for _, row := range p.controlLayout {
		if row.id >= autoToggle && row.id <= autoTeleportMode || row.id >= autoFields && (row.id-autoFields)%4 != 0 {
			s.Controls = append(s.Controls, controlSpec{ID: row.id, Rect: row.rect, PointerOnly: true, Double: true})
		}
	}
	return s
}

func (v *Viewer) settingsGesture(in appInput, press *windowRun, layout controlLayout, controls func() windowSpec, apply func(int)) bool {
	grab := press.held()
	if len(layout) == 0 {
		press.Clear()
		return grab
	}
	row, hit := layout.hit(image.Pt(in.CursorX, in.CursorY))
	if !grab && !hit {
		return false
	}
	s := controls()
	s.Sound = func(int) { v.PlayUISound(UISoundCommonControl) }
	if control, active := press.point(s, in, row.id, hit); active {
		apply(control)
	}
	if in.PrimaryReleased {
		v.held = false
		v.minimapGrab, v.paneCornerGrab = false, false
	}
	return true
}

func (v *Viewer) autocastGesture(in appInput) bool {
	p := v.autocastPanel()
	return v.settingsGesture(in, &v.autocastPress, p.controlLayout, p.controls, func(control int) {
		shift := in.ShiftHeld || in.Viewer.Shift
		switch {
		case control == autoMage || control == autoSpell:
			v.autocastTab = control
			if control == p.page || control == autoMage && p.page == autoRisk {
				v.autocastTab = 0
			}
		case control == autoRisk:
			v.autocastTab = autoRisk
			if p.page == autoRisk {
				v.autocastTab = autoMage
			}
		case control >= autoFields || control == autoReset && p.page != autoSpell:
			v.editTactic(p, control, shift)
		case p.entry != nil:
			e := *p.entry
			if control != autoReset && control != autoToggle {
				e.AutoRules = p.marked
			}
			v.editAutocast(e, control, shift)
		}
	})
}

func (v *Viewer) editAutocast(e SpellEntry, id int, shift bool) {
	if v.autocastSink == nil || len(e.AutoRules) == 0 {
		return
	}
	if id == autoToggle {
		v.toggleAutocast(e.ID)
		return
	}
	step := 1
	if shift && id != autoPriorityMore && id != autoPriorityLess {
		step = 10
	}
	if id == autoManaLess || id == autoPriorityLess || id == autoHealthLess {
		step = -step
	}
	base := e.AutoRules[0].Rule
	for _, c := range e.AutoRules {
		r := c.Rule
		switch id {
		case autoReset:
			r = AutocastRule{}
		case autoManaLess, autoManaMore:
			limit := 65535
			if base.Percent {
				limit = 100
			}
			r.Percent = base.Percent
			r.Reserve = uint16(min(limit, max(0, int(base.Reserve)+step)))
		case autoUnits:
			r.Percent = !base.Percent
			if r.Percent {
				r.Reserve = min(r.Reserve, 100)
			}
		case autoPriorityLess, autoPriorityMore:
			priority := int(base.Priority)
			if e.AutoRules[0].Tactics[spellPriority-1] != 0 {
				priority = 0
			}
			priority = (priority + step + 10) % 10
			automatic := uint8(0)
			if priority == 0 {
				automatic = 1
			} else {
				r.Priority = uint8(priority)
			}
			if v.tacticSink != nil && automatic != c.Tactics[spellPriority-1] {
				v.tacticSink(c.Owner, e.ID, spellPriority, automatic)
			}
		case autoHealthLess, autoHealthMore:
			r.EmergencyHP = e.healthThreshold().percent(base, step)
		case autoShield:
			r.Always = !base.Always
		case autoHealMode:
			r.FinishHeal = !base.FinishHeal
		case autoTeleportMode:
			r.AggressiveTeleport = !base.AggressiveTeleport
		}
		if r != c.Rule && !(id == autoReset && c.Inherit && c.Tactics == ([9]uint8{})) {
			v.autocastSink(c.Owner, e.ID, r)
		}
	}
}

func (v *Viewer) settingsDialog(box image.Rectangle, tabs ...image.Rectangle) Dialog {
	spec := Dialog{Box: box, Frames: []dialogFrame{}}
	if !box.Empty() {
		frame := panelFrame(box, spellbookFill, spellbookBorder)
		if v.dialogFrame.valid() && v.dialogFrame.fits(box) {
			frame = windowFrame(box, v.dialogFrame)
		}
		spec.Frames = append(spec.Frames, dialogFrame{Spec: frame, Body: true})
	}
	for _, rect := range tabs {
		if !rect.Empty() {
			spec.Frames = append(spec.Frames, dialogFrame{Spec: panelFrame(rect, spellbookFill, spellbookBorder), Body: true})
		}
	}
	return spec
}

func (v *Viewer) settingsLine(spec *Dialog, r image.Rectangle, label string, ink color.RGBA) {
	w, h := v.cardFont().Measure(label)
	at := r.Min.Add(image.Pt(max(0, (r.Dx()-w)/2), (r.Dy()-h)/2))
	spec.Lines = append(spec.Lines, dialogLine{Runs: []inkRun{{Text: label}}, At: at, Clip: r, Ink: ink, Shadow: 1})
}

func (v *Viewer) settingsButton(spec *Dialog, origin image.Point, layout controlLayout, control controlSpec, label string, press *windowRun, focus bool) {
	inside := v.hasCursor && layout.holds(control.ID, image.Pt(v.cursorX, v.cursorY))
	spec.Pushes = append(spec.Pushes, pushButton{Rect: control.Rect.Sub(origin), Label: label, Literal: true, Hover: inside, Inside: inside, Pressed: press.Pressed(control.ID), LabelRaise: max(1, v.cardFont().Height()/2), Focus: focus})
}

func (v *Viewer) autocastDialog(p bookRulePanel, origin image.Point) Dialog {
	spec := v.settingsDialog(p.rect(autoSurface).Sub(origin), p.rect(autoMage).Sub(origin), p.rect(autoSpell).Sub(origin), p.rect(autoToggle).Sub(origin))
	line := func(id int, label string, ink color.RGBA) {
		v.settingsLine(&spec, p.rect(id).Sub(origin), label, ink)
	}
	e := p.entry
	mixed := func(diff func(BookAutocast) bool) bool {
		return slices.ContainsFunc(p.marked[1:], diff)
	}
	star := func(s string, differs bool) string {
		if differs {
			return s + "*"
		}
		return s
	}
	toggle := v.word("autocast.off")
	if e != nil {
		first := e.AutoRules[0]
		if first.Inherit && !e.AutoSacrifice {
			toggle = v.word("autocast.default")
		} else if first.Rule.Enabled {
			toggle = v.word("autocast.on")
		}
		if slices.ContainsFunc(e.AutoRules[1:], func(c BookAutocast) bool {
			return c.Rule.Enabled != first.Rule.Enabled || !e.AutoSacrifice && c.Inherit != first.Inherit
		}) {
			toggle = v.word("autocast.mixed")
		}
	}
	labels := map[int]string{
		autoToggle: toggle, autoReset: v.word("autocast.reset"),
		autoSpell: v.word("autocast.spell"), autoMage: v.word("autocast.mage"), autoRisk: v.word("autocast.limits"),
		autoManaLess: "-", autoManaMore: "+", autoUnits: v.word("autocast.points"),
		autoPriorityLess: "<", autoPriorityMore: ">",
		autoHealthLess: "-", autoHealthMore: "+", autoShield: v.word("autocast.reactive"),
		autoHealMode: v.word("autocast.efficient"), autoTeleportMode: v.word("autocast.teleport_safe"),
	}
	switch p.page {
	case autoMage:
		line(autoName, labels[autoMage], spellbookSelected)
	case autoRisk:
		line(autoName, labels[autoRisk], spellbookSelected)
		labels[autoRisk] = v.word("autocast.back")
	case autoSpell:
		first := p.marked[0]
		base := first.Rule
		name, _, _ := strings.Cut(e.Name, " (")
		line(autoName, name, spellbookSelected)
		if e.AutoSacrifice {
			line(autoSacrificeCost, v.word("autocast.sacrifice_cost"), spellbookSelected)
		} else {
			line(autoReserveLabel, v.word("autocast.reserve"), spellbookText)
			line(autoReserveValue, star(strconv.Itoa(int(base.Reserve)), mixed(func(c BookAutocast) bool { return c.Rule.Reserve != base.Reserve })), spellbookSelected)
			if base.Percent {
				labels[autoUnits] = "%"
			}
			labels[autoUnits] = star(labels[autoUnits], mixed(func(c BookAutocast) bool { return c.Rule.Percent != base.Percent }))
		}
		line(autoPriorityLabel, v.word("autocast.priority"), spellbookText)
		line(autoPriorityValue, star(v.autocastPriority(first), mixed(func(c BookAutocast) bool { return v.autocastPriority(c) != v.autocastPriority(first) })), spellbookSelected)
		if e.AutoHeal {
			if base.FinishHeal {
				labels[autoHealMode] = v.word("autocast.finish")
			}
			labels[autoHealMode] = star(labels[autoHealMode], mixed(func(c BookAutocast) bool { return c.Rule.FinishHeal != base.FinishHeal }))
		}
		if p.health.labelWord != "" {
			percent := p.health.percent(base, 0)
			line(autoConditionLabel, v.word(p.health.labelWord), spellbookText)
			line(autoHealthValue, star(strconv.Itoa(int(percent))+"%", mixed(func(c BookAutocast) bool { return p.health.percent(c.Rule, 0) != percent })), spellbookSelected)
		}
		if e.AutoTeleport {
			line(autoModeLabel, v.word("autocast.teleport_mode"), spellbookText)
			if base.AggressiveTeleport {
				labels[autoTeleportMode] = v.word("autocast.teleport_aggressive")
			}
			labels[autoTeleportMode] = star(labels[autoTeleportMode], mixed(func(c BookAutocast) bool { return c.Rule.AggressiveTeleport != base.AggressiveTeleport }))
		} else if e.AutoProtection {
			line(autoModeLabel, v.word("autocast.protection"), spellbookText)
			if base.Always {
				labels[autoShield] = v.word("autocast.always")
			}
			labels[autoShield] = star(labels[autoShield], mixed(func(c BookAutocast) bool { return c.Rule.Always != base.Always }))
		}
	}
	for i, field := range p.fields {
		id := autoFields + i*4
		line(id, v.word(field.labelWord), spellbookText)
		labels[id+1], labels[id+3] = "<", ">"
		if len(field.choices) == 0 {
			labels[id+1], labels[id+3] = "-", "+"
		}
		labels[id+2], _ = v.tacticText(p, field)
	}
	for _, control := range p.controls().Controls {
		activeTab := control.ID == autoSpell && p.page == autoSpell || control.ID == autoMage && (p.page == autoMage || p.page == autoRisk)
		if activeTab {
			labels[control.ID] = v.word("autocast.collapse")
		}
		focus := activeTab || control.ID == autoToggle && len(p.marked) > 0
		v.settingsButton(&spec, origin, p.controlLayout, control, labels[control.ID], &v.autocastPress, focus)
	}
	return spec
}

func (v *Viewer) autocastPriority(c BookAutocast) string {
	if c.Tactics[spellPriority-1] != 0 {
		return v.word("autocast.auto")
	}
	return strconv.Itoa(int(c.Rule.Priority))
}

func (v *Viewer) autocastTooltip(p bookRulePanel) tooltipTarget {
	row, _ := p.hit(image.Pt(v.cursorX, v.cursorY))
	var first BookAutocast
	if len(p.marked) != 0 {
		first = p.marked[0]
	}
	r := first.Rule
	var hint string
	sacrifice := p.entry != nil && p.entry.AutoSacrifice
	spellHint := func() string {
		if sacrifice {
			return v.word("autocast.sacrifice_hint")
		}
		return v.word("autocast.spell_hint")
	}
	switch row.id {
	case autoToggle:
		hint = v.word("autocast.hint")
		if sacrifice {
			hint += "#" + spellHint()
		}
	case autoSacrificeCost:
		hint = v.word("autocast.sacrifice_cost") + "#" + v.word("autocast.sacrifice_cost_hint")
	case autoName:
		if p.page == autoRisk {
			hint = v.word("autocast.limits_hint")
		} else if p.page == autoSpell {
			hint = spellHint()
		} else {
			hint = v.word("autocast.mage_hint")
		}
		hint += v.lastCastHint()
	case autoMage:
		hint = v.word("autocast.mage_hint")
		if p.page == autoMage || p.page == autoRisk {
			hint = v.word("autocast.collapse_hint")
		}
		hint += v.lastCastHint()
	case autoSpell:
		hint = spellHint()
		if p.page == autoSpell {
			hint = v.word("autocast.collapse_hint")
		}
		hint += v.lastCastHint()
	case autoRisk:
		hint = v.word("autocast.limits_hint")
		if p.page == autoRisk {
			hint = v.word("autocast.back_hint")
		}
	case autoReset:
		hint = v.word("autocast.spell_reset_hint")
		if p.page == autoRisk {
			hint = v.word("autocast.risk_reset_hint")
		} else if p.page == autoMage {
			hint = v.word("autocast.mage_reset_hint")
		}
	case autoUnits:
		hint = v.word("autocast.units_hint")
	case autoReserveLabel, autoReserveValue, autoManaLess, autoManaMore:
		units := " " + v.word("autocast.points")
		if r.Percent {
			units = "%"
		}
		hint = v.word("autocast.reserve") + " " + strconv.Itoa(int(r.Reserve)) + units + "#" + v.word("autocast.reserve_hint")
	case autoPriorityLabel, autoPriorityValue, autoPriorityLess, autoPriorityMore:
		hint = v.word("autocast.priority") + " " + v.autocastPriority(first) + "#"
		if sacrifice {
			hint += v.word("autocast.sacrifice_priority_hint")
		} else if first.Tactics[spellPriority-1] != 0 {
			hint += v.word("autocast.priority_hint")
		} else {
			hint += v.word("autocast.fixed_priority_hint")
		}
	case autoConditionLabel, autoHealthValue, autoHealMode, autoHealthLess, autoHealthMore:
		if p.entry.AutoHeal {
			hint = v.word("autocast.efficient_hint")
			if r.FinishHeal {
				hint = v.word("autocast.finish_hint")
			}
			hint += "#"
		}
		hint += v.word(p.health.labelWord) + " " + strconv.Itoa(int(p.health.percent(r, 0))) + "%#" + v.word(p.health.hintWord)
	case autoModeLabel, autoTeleportMode, autoShield:
		if p.entry.AutoTeleport {
			hint = v.word("autocast.teleport_safe_hint")
			if r.AggressiveTeleport {
				hint = v.word("autocast.teleport_aggressive_hint")
			}
			hint += "#" + v.word("autocast.teleport_landing_hint")
		} else if r.Always {
			hint = v.word("autocast.always_hint")
		} else {
			hint = v.word("autocast.protection_hint")
			if p.entry.AutoPoisonWard {
				hint += "#" + v.word("autocast.poison_ward_hint")
			}
		}
	}
	if row.id >= autoFields {
		field := p.fields[(row.id-autoFields)/4]
		label, effect := v.tacticText(p, field)
		hint = v.word(field.labelWord) + " - " + label + "#" + v.word(effect)
		if len(field.choices) == 0 {
			hint += "#" + v.word("autocast.step_hint")
		} else if p.inheritsMage(field) {
			if first.Tactics[field.spell-1] != 0 {
				hint += "#" + v.word("autocast.override_hint")
			} else if len(v.mageSettings) == 1 {
				hint += "#" + v.word("autocast.inherit_hint")
			}
		}
	}
	if hint == "" {
		return tooltipTarget{}
	}
	if len(v.mageSettings) > 1 || p.entry != nil && len(p.entry.AutoRules) > 1 {
		if row.id == autoToggle || row.id == autoSpell || p.page == autoSpell && row.id != autoMage {
			hint += "#" + v.word("autocast.spell_group_hint")
		} else {
			hint += "#" + v.word("autocast.group_hint")
		}
	}
	return tooltipTarget{tooltipSpell, fmt.Sprintf("autocast/%d/%d/%d", v.selectedSpell, p.page, row.id), tooltipLines(hint), v.cardFont()}
}
