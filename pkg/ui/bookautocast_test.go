package ui

import (
	"image"
	"slices"
	"strings"
	"testing"
	"time"
)

func clickAutocast(t *testing.T, a *App, name string) {
	t.Helper()
	x, y, err := a.HeadlessAutocastPoint(name)
	if err != nil {
		t.Fatal(err)
	}
	sbClick(a.flow.viewer, x, y)
}

func TestBookAutocastSettingsApplyOnlyTheChosenField(t *testing.T) {
	a, v := qolApp(t)
	v.sel = selection{1, 2}
	v.selectedSpell = 6
	entry := &v.spellbook[1]
	entry.AutoHeal, entry.Autocast = true, true
	entry.AutoRules = []BookAutocast{
		{Owner: 1, Rule: AutocastRule{Priority: 1, Enabled: true, Reserve: 95, Percent: true, EmergencyHP: 50}},
		{Owner: 2, Rule: AutocastRule{Priority: 3, Enabled: true, Reserve: 34, EmergencyHP: 60}},
	}
	var sent []BookAutocast
	v.SetAutocastSink(func(owner, spell uint32, rule AutocastRule) {
		if spell != entry.ID {
			t.Errorf("edited spell %d while selecting %d", spell, entry.ID)
		}
		sent = append(sent, BookAutocast{Owner: owner, Rule: rule})
	})
	if _, _, err := a.HeadlessAutocastPoint("mana+"); err == nil {
		t.Fatal("selecting a marked spell expanded the autocast settings")
	}
	clickAutocast(t, a, "spell")
	for _, control := range []struct {
		name   string
		change func(r *AutocastRule)
	}{
		{"priority+", func(r *AutocastRule) {
			r.Priority = 2
		}},
		{"hp-", func(r *AutocastRule) {
			r.EmergencyHP = 40
		}},
		{"mana+", func(r *AutocastRule) {
			r.Percent = true
			r.Reserve = 100
		}},
		{"heal", func(r *AutocastRule) {
			r.FinishHeal = true
		}},
		{"toggle", func(r *AutocastRule) {
			r.Enabled = false
		}},
		{"reset", func(r *AutocastRule) {
			*r = AutocastRule{}
		}},
	} {
		sent = nil
		x, y, err := a.HeadlessAutocastPoint(control.name)
		if err != nil {
			t.Fatal(err)
		}
		for _, pressed := range []bool{true, false} {
			orders, issued := v.command(appInput{CursorX: x, CursorY: y, PrimaryPressed: pressed, PrimaryReleased: !pressed, ShiftHeld: true})
			if issued || len(orders) != 0 || !v.spellbookHeld || v.selectedSpell != entry.ID {
				t.Fatalf("control %s reached the map or dropped the selected spell", control.name)
			}
		}
		want := slices.Clone(entry.AutoRules)
		for i := range want {
			control.change(&want[i].Rule)
		}
		if !slices.Equal(sent, want) {
			t.Fatalf("%s sent %+v, want %+v", control.name, sent, want)
		}
	}
}

func TestBookAutocastOnMove(t *testing.T) {
	a, v := qolApp(t)
	v.sel = selection{1, 2}
	e := &v.spellbook[0]
	v.selectedSpell = e.ID
	e.Autocast = true
	e.AutoRules = []BookAutocast{
		{Owner: 1, Rule: AutocastRule{Priority: 3}},
		{Owner: 2, Rule: AutocastRule{Priority: 3, Enabled: true}},
	}
	v.SetAutocastSink(func(uint32, uint32, AutocastRule) { t.Fatal("movement changed the spell mark") })
	var sent []uint8
	v.SetTacticSink(func(owner, spell uint32, field, value uint8) {
		if owner != 2 || spell != e.ID || field != 9 {
			t.Fatalf("changed owner %d, spell %d, field %d", owner, spell, field)
		}
		sent = append(sent, value)
		e.AutoRules[owner-1].Tactics[field-1] = value
	})
	clickAutocast(t, a, "spell")
	for _, step := range []struct {
		button, label, hint string
	}{
		{"on-move", "autocast.no", "autocast.on_move_off_hint"},
		{"on-move-", "autocast.yes", "autocast.on_move_hint"},
	} {
		x, y, err := a.HeadlessAutocastPoint("on-move")
		if err != nil {
			t.Fatal(err)
		}
		v.cursorX, v.cursorY = x, y
		hint := strings.Join(v.autocastTooltip(v.autocastPanel()).lines, "#")
		if !strings.Contains(hint, v.word(step.label)+"#"+v.word(step.hint)) {
			t.Fatalf("wrong movement setting or help %q", hint)
		}
		clickAutocast(t, a, step.button)
	}
	if !slices.Equal(sent, []uint8{1, 0}) {
		t.Fatalf("movement edits %v", sent)
	}
}

func TestBookAutocastTeleport(t *testing.T) {
	a, v := bookCloseApp(t)
	index := len(v.spellbook) - 1
	e := &v.spellbook[index]
	e.AutoTeleport = true
	base := AutocastRule{Priority: 3, Reserve: 20, Percent: true}
	e.AutoRules = []BookAutocast{{Owner: panelCasterID, Rule: base}}
	var sent []AutocastRule
	v.SetAutocastSink(func(owner, spell uint32, rule AutocastRule) {
		if owner != panelCasterID || spell != bookCloseTeleport {
			t.Fatalf("changed owner %d, spell %d", owner, spell)
		}
		sent = append(sent, rule)
	})
	x, y := sbEntryPoint(t, v, v.spellbook, index)
	v.command(appInput{CursorX: x, CursorY: y, SecondaryPressed: true})
	base.Enabled = true
	if !slices.Equal(sent, []AutocastRule{base}) || v.selectedSpell != bookCloseTeleport {
		t.Fatalf("right-click sent %+v and selected spell %d", sent, v.selectedSpell)
	}
	e.Autocast, e.AutoRules[0].Rule = true, base
	clickAutocast(t, a, "spell")
	p := v.autocastPanel()
	if !p.rect(autoHealMode).Empty() || !p.rect(autoShield).Empty() || len(p.fields) != 1 || p.fields[0].name != "on-move" {
		t.Fatal("teleport exposed healing, shield or attack controls")
	}
	for _, mode := range []struct {
		word       string
		aggressive bool
	}{
		{"autocast.teleport_safe", false},
		{"autocast.teleport_aggressive", true},
	} {
		p = v.autocastPanel()
		if !slices.ContainsFunc(v.autocastDialog(p, image.Point{}).Pushes, func(b pushButton) bool {
			return b.Rect == p.rect(autoTeleportMode) && b.Label == v.word(mode.word)
		}) {
			t.Fatalf("missing teleport mode %s", mode.word)
		}
		for _, control := range []int{autoModeLabel, autoTeleportMode} {
			v.cursorX, v.cursorY = p.rect(control).Min.X, p.rect(control).Min.Y
			hint := strings.Join(v.autocastTooltip(p).lines, "#")
			if !strings.Contains(hint, v.word(mode.word+"_hint")) || !strings.Contains(hint, v.word("autocast.teleport_landing_hint")) {
				t.Fatalf("control %d has wrong teleport mode help %q", control, hint)
			}
		}
		sent = nil
		clickAutocast(t, a, "teleport")
		want := base
		want.AggressiveTeleport = !mode.aggressive
		if !slices.Equal(sent, []AutocastRule{want}) {
			t.Fatalf("%s sent %+v, want %+v", mode.word, sent, want)
		}
		e.AutoRules[0].Rule = want
	}
	for _, control := range []int{autoConditionLabel, autoHealthValue, autoHealthLess, autoHealthMore} {
		v.cursorX, v.cursorY = p.rect(control).Min.X, p.rect(control).Min.Y
		hint := strings.Join(v.autocastTooltip(p).lines, "#")
		if !strings.Contains(hint, v.word("autocast.teleport")+" 30%") || !strings.Contains(hint, v.word("autocast.teleport_hint")) {
			t.Fatalf("control %d has wrong threshold help %q", control, hint)
		}
	}
	dialog := v.autocastDialog(p, image.Point{})
	if !slices.ContainsFunc(dialog.Lines, func(line dialogLine) bool {
		return line.Clip == p.rect(autoHealthValue) && line.Runs[0].Text == "30%"
	}) {
		t.Fatal("an unset teleport threshold did not display 30%")
	}
	sent = nil
	clickAutocast(t, a, "mana+")
	clickAutocast(t, a, "priority+")
	mana, priority := base, base
	mana.Reserve++
	priority.Priority++
	if !slices.Equal(sent, []AutocastRule{mana, priority}) {
		t.Fatalf("reserve or priority changed the teleport threshold: %+v", sent)
	}
	for _, tc := range []struct {
		name       string
		from, want uint8
		shift      bool
	}{
		{"hp+", 0, 31, false},
		{"hp-", 0, 20, true},
		{"hp-", 5, 1, true},
		{"hp+", 96, 100, true},
		{"hp-", 1, 1, false},
	} {
		sent = nil
		e.AutoRules[0].Rule.EmergencyHP = tc.from
		x, y, err := a.HeadlessAutocastPoint(tc.name)
		if err != nil {
			t.Fatal(err)
		}
		for _, pressed := range []bool{true, false} {
			v.command(appInput{CursorX: x, CursorY: y, PrimaryPressed: pressed, PrimaryReleased: !pressed, ShiftHeld: tc.shift})
		}
		var want []AutocastRule
		if tc.want != tc.from {
			r := base
			r.EmergencyHP = tc.want
			want = append(want, r)
		}
		if !slices.Equal(sent, want) {
			t.Errorf("%s from %d sent %+v, want %+v", tc.name, tc.from, sent, want)
		}
	}
	clickAutocast(t, a, "spell")
	if cursor, orders := clickEnemy(t, a, v); cursor != "cast" || len(orders) != 1 || orders[0].kind != orderKindCast || orders[0].spell != bookCloseTeleport || !orders[0].cell {
		t.Fatalf("marked teleport lost its manual ground cast: %q, %+v", cursor, orders)
	}
}

func TestBookAutocastKeyWithoutASelectionKeepsSettings(t *testing.T) {
	a, v := qolApp(t)
	v.SetEntities(qolEntities(1, 6, 0))
	v.sel = selection{1, 2}
	fire := AutocastRule{Priority: 5, Enabled: true, Reserve: 95, Percent: true}
	heal := AutocastRule{Priority: 1, Enabled: true, Reserve: 10, EmergencyHP: 45}
	v.spellbook[0].AutoRules = []BookAutocast{{Owner: 1, Rule: fire}, {Owner: 2, Inherit: true}}
	v.spellbook[1].AutoRules = []BookAutocast{{Owner: 1, Rule: heal}, {Owner: 2, Rule: heal}}
	type edit struct {
		owner, spell uint32
		rule         AutocastRule
	}
	var sent []edit
	v.SetAutocastSink(func(owner, spell uint32, rule AutocastRule) {
		sent = append(sent, edit{owner, spell, rule})
	})
	a.step(appInput{Autocast: true}, atAt)
	fire.Enabled, heal.Enabled = false, false
	if !slices.Equal(sent, []edit{{1, 1, fire}, {1, 6, heal}, {2, 6, heal}}) {
		t.Fatalf("Ctrl+A did not disable exactly the three marks with their settings: %+v", sent)
	}
	sent = nil
	v.spellbook[0].AutoRules = []BookAutocast{}
	v.toggleAutocast(1)
	if len(sent) != 0 {
		t.Fatalf("an empty editable selection fell back to the standalone book: %+v", sent)
	}
}

func TestBookAutocastUsesThePanelLatchAndTheBookResetGesture(t *testing.T) {
	a, v := qolApp(t)
	v.sel = selection{1}
	v.selectedSpell = 1
	entry := &v.spellbook[0]
	entry.AutoRules = []BookAutocast{{Owner: 1, Rule: AutocastRule{Priority: 2, Enabled: true}}}
	entry.Autocast, entry.AutoProtection = true, true
	var sent []AutocastRule
	v.SetAutocastSink(func(owner, spell uint32, rule AutocastRule) {
		if owner != 1 || spell != 1 {
			t.Fatalf("control changed owner %d, spell %d", owner, spell)
		}
		sent = append(sent, rule)
	})
	if _, _, err := a.HeadlessAutocastPoint("hp+"); err == nil {
		t.Fatal("health threshold on a protection")
	}
	clickAutocast(t, a, "spell")
	entry.AutoPoisonWard = true
	p := v.autocastPanel()
	for _, control := range []int{autoModeLabel, autoShield} {
		v.cursorX, v.cursorY = p.rect(control).Min.X, p.rect(control).Min.Y
		hint := strings.Join(v.autocastTooltip(p).lines, "#")
		if !strings.Contains(hint, v.word("autocast.poison_ward_hint")) {
			t.Fatalf("water protection control %d omitted poison help %q", control, hint)
		}
	}
	x, y, err := a.HeadlessAutocastPoint("protection")
	if err != nil {
		t.Fatal(err)
	}
	if !v.autocastPanel().holds(autoSurface, image.Pt(x, y)) || v.gameAreaAt(x, y) {
		t.Fatal("a protection control is on the map")
	}
	v.command(appInput{CursorX: x, CursorY: y, PrimaryPressed: true})
	v.command(appInput{CursorX: x, CursorY: 10, PrimaryReleased: true})
	if len(sent) != 0 || v.autocastPress.held() {
		t.Fatalf("a cancelled edit remained active or sent %+v", sent)
	}
	sbClick(v, x, y)
	want := entry.AutoRules[0].Rule
	want.Always = true
	if !slices.Equal(sent, []AutocastRule{want}) {
		t.Fatalf("protection change sent %+v", sent)
	}
	sx, sy := sbEntryPoint(t, v, v.spellbook, 0)
	v.command(appInput{CursorX: sx, CursorY: sy, SecondaryPressed: true, ShiftHeld: true})
	if !slices.Equal(sent, []AutocastRule{want, {}}) {
		t.Fatalf("Shift + right-click sent %+v", sent)
	}
	entry.ManualOnly = true
	if v.autocastPanel().entry != nil {
		t.Fatal("manual spell has autocast controls")
	}
}

func TestBookAutocastClearUsesPendingMarks(t *testing.T) {
	a, v := qolApp(t)
	v.sel = selection{1}
	e := &v.spellbook[0]
	e.AutoRules = []BookAutocast{{Owner: 1, Rule: AutocastRule{Priority: 3, Enabled: true, Reserve: 16}}}
	e.Autocast = true
	v.SetEntities(qolEntities(0, 0, 0))
	var sent []AutocastRule
	v.SetAutocastSink(func(owner, spell uint32, rule AutocastRule) {
		sent = append(sent, rule)
	})
	a.step(appInput{Autocast: true}, atAt)
	if !slices.Equal(sent, []AutocastRule{{Priority: 3, Reserve: 16}}) {
		t.Fatalf("Ctrl+A ignored a queued mark after a world refresh: %+v", sent)
	}
}

func TestBookTacticTabsAndSpellOverrides(t *testing.T) {
	a, v := qolApp(t)
	v.sel = selection{1, 2}
	v.SetAutocastSink(func(uint32, uint32, AutocastRule) { t.Fatal("tactical control toggled a spell") })
	v.SetMageTactics([]MageAutocast{{Owner: 1, Resolved: [16]uint8{4: 10}}, {Owner: 2, Values: [16]uint8{0: 2}}})
	type edit struct {
		owner, spell uint32
		field, value uint8
	}
	var sent []edit
	v.SetTacticSink(func(owner, spell uint32, field, value uint8) {
		sent = append(sent, edit{owner, spell, field, value})
	})
	entry := &v.spellbook[0]
	entry.AutoRules = []BookAutocast{{Owner: 1, Rule: AutocastRule{Priority: 5, Enabled: true}}}
	entry.Autocast, entry.AutoAttack, entry.AutoArea, entry.AutoLead, entry.AutoOverlap = true, true, true, true, true
	for _, name := range []string{"mage", "target+", "limits", "risk+"} {
		clickAutocast(t, a, name)
	}
	if !slices.Equal(sent, []edit{{1, 0, 1, 1}, {2, 0, 1, 1}, {1, 0, 5, 11}, {2, 0, 5, 11}}) {
		t.Fatalf("group settings without a selected spell sent %+v", sent)
	}
	sent = nil
	v.mageSettings[0].Values[4] = 11
	clickAutocast(t, a, "reset")
	if !slices.Equal(sent, []edit{{1, 0, 5, 0}}) {
		t.Fatalf("risk reset escaped its page: %+v", sent)
	}
	p := v.autocastPanel()
	dialog := v.autocastDialog(p, image.Point{})
	if !slices.ContainsFunc(dialog.Pushes, func(b pushButton) bool {
		return b.Rect == p.rect(autoRisk) && b.Label == v.word("autocast.back")
	}) {
		t.Fatal("risk limits do not show how to return to mage settings")
	}
	clickAutocast(t, a, "limits")
	if v.autocastPanel().page != autoMage {
		t.Fatal("back did not return to mage settings")
	}
	sent = nil
	x, y := sbEntryPoint(t, v, v.spellbook, 0)
	sbClick(v, x, y)
	clickAutocast(t, a, "spell")
	if _, _, err := a.HeadlessAutocastPoint("limits"); err == nil {
		t.Fatal("mage and spell pages overlapped")
	}
	for _, name := range []string{"target-", "safety+", "lead+", "minimum+", "combos-"} {
		clickAutocast(t, a, name)
	}
	if !slices.Equal(sent, []edit{{1, 1, 1, 10}, {1, 1, 2, 1}, {1, 1, 3, 1}, {1, 1, 4, 1}, {1, 1, 6, 2}}) {
		t.Fatalf("spell overrides sent %+v", sent)
	}
	clickAutocast(t, a, "spell")
	if _, _, err := a.HeadlessAutocastPoint("target+"); err == nil {
		t.Fatal("pressing the same tab twice left a setting visible")
	}
	clickAutocast(t, a, "mage")
	v.toggleHudPanel(hudPanelBook)
	v.toggleHudPanel(hudPanelBook)
	if v.autocastPanel().page != 0 {
		t.Fatal("reopening the book opened settings")
	}
}

func TestBookAutocastPositionAndEscortDistance(t *testing.T) {
	a, v := qolApp(t)
	v.sel = selection{1, 2}
	v.SetMageTactics([]MageAutocast{{Owner: 1, Resolved: [16]uint8{15: 3}}, {Owner: 2, Resolved: [16]uint8{15: 3}}})
	v.SetAutocastSink(func(uint32, uint32, AutocastRule) { t.Fatal("movement changed a spell") })
	var edits [][3]uint32
	v.SetTacticSink(func(owner, spell uint32, field, value uint8) {
		if spell != 0 || field < 15 || field > 16 {
			t.Fatalf("changed spell %d field %d", spell, field)
		}
		edits = append(edits, [3]uint32{owner, uint32(field), uint32(value)})
		m := &v.mageSettings[owner-1]
		m.Values[field-1], m.Resolved[field-1] = value, value
	})
	clickAutocast(t, a, "mage")
	for _, step := range []struct {
		button string
		value  uint32
		word   string
	}{
		{"position+", 1, "autocast.position_allies"},
		{"position", 2, "autocast.position_maneuver"},
		{"position+", 0, "autocast.position_here"},
		{"position-", 2, "autocast.position_maneuver"},
	} {
		edits = nil
		clickAutocast(t, a, step.button)
		if !slices.Equal(edits, [][3]uint32{{1, 15, step.value}, {2, 15, step.value}}) {
			t.Fatalf("%s sent %v", step.button, edits)
		}
		p := v.autocastPanel()
		index := slices.IndexFunc(p.fields, func(f tacticField) bool { return f.name == "position" })
		if index < 0 {
			t.Fatal("position disappeared")
		}
		if label, hint := v.tacticText(p, p.fields[index]); label != v.word(step.word) || hint != step.word+"_hint" {
			t.Fatalf("position %d shows %q and %q", step.value, label, hint)
		}
	}
	edits = nil
	clickAutocast(t, a, "escort+")
	clickAutocast(t, a, "escort")
	if !slices.Equal(edits, [][3]uint32{{1, 16, 4}, {2, 16, 4}, {1, 16, 0}, {2, 16, 0}}) {
		t.Fatalf("distance commands %v", edits)
	}
}

func TestBookAutocastSacrifice(t *testing.T) {
	a, v := qolApp(t)
	v.sel = selection{1}
	e := &v.spellbook[0]
	v.selectedSpell = e.ID
	e.Autocast, e.AutoSacrifice = true, true
	e.AutoRules = []BookAutocast{{Owner: 1, Rule: AutocastRule{Priority: 9, Enabled: true}, Tactics: [9]uint8{4: 1}}}
	var sent [][4]uint32
	v.SetTacticSink(func(owner, spell uint32, field, value uint8) {
		sent = append(sent, [4]uint32{owner, spell, uint32(field), uint32(value)})
	})
	v.SetAutocastSink(func(uint32, uint32, AutocastRule) { t.Fatal("minimum changed the spell mark") })
	clickAutocast(t, a, "spell")
	p := v.autocastPanel()
	if len(p.fields) != 1 || p.fields[0].name != "minimum" || p.rect(autoSacrificeCost).Empty() || !p.rect(autoManaMore).Empty() {
		t.Fatal("expected only the minimum, the cost warning and the priority")
	}
	for _, row := range []struct {
		id   int
		word string
	}{
		{autoToggle, "autocast.sacrifice_hint"},
		{autoSacrificeCost, "autocast.sacrifice_cost_hint"},
		{autoPriorityMore, "autocast.sacrifice_priority_hint"},
		{autoFields + 2, "autocast.sacrifice_minimum_hint"},
	} {
		v.cursorX, v.cursorY = p.rect(row.id).Min.X+1, p.rect(row.id).Min.Y+1
		if got := strings.Join(v.autocastTooltip(p).lines, "#"); !strings.Contains(got, v.word(row.word)) {
			t.Errorf("missing %s in %q", row.word, got)
		}
	}
	clickAutocast(t, a, "minimum+")
	if !slices.Equal(sent, [][4]uint32{{1, e.ID, 4, 1}}) {
		t.Fatalf("minimum commands %v", sent)
	}
}

func TestBookAutocastHidingUsesTheMagesSetting(t *testing.T) {
	a, v := qolApp(t)
	v.sel = selection{1, 2}
	v.SetAutocastSink(func(uint32, uint32, AutocastRule) { t.Fatal("hiding changed the spell mark") })
	v.SetMageTactics([]MageAutocast{{Owner: 1}, {Owner: 2}})
	var sent []uint32
	v.SetTacticSink(func(owner, spell uint32, field, value uint8) {
		if spell != 0 || field != 14 || value > 1 {
			t.Fatalf("hiding changed spell %d field %d to %d", spell, field, value)
		}
		m := &v.mageSettings[owner-1]
		m.Values[field-1], m.Resolved[field-1] = value, value
		sent = append(sent, owner)
	})
	clickAutocast(t, a, "mage")
	clickAutocast(t, a, "hiding+")
	if !slices.Equal(sent, []uint32{1, 2}) {
		t.Fatalf("hiding without selecting Invisibility changed %v", sent)
	}
	sent = nil
	e := &v.spellbook[0]
	e.Autocast, e.AutoHiding = true, true
	e.AutoRules = []BookAutocast{
		{Owner: 1, Rule: AutocastRule{Priority: 3}},
		{Owner: 2, Rule: AutocastRule{Priority: 3, Enabled: true}},
	}
	x, y := sbEntryPoint(t, v, v.spellbook, 0)
	sbClick(v, x, y)
	clickAutocast(t, a, "spell")
	check := func(want string) {
		t.Helper()
		p := v.autocastPanel()
		label, _ := v.tacticText(p, tacticHiding)
		if label != want {
			t.Fatalf("hiding on page %d reads %q, want %q", p.page, label, want)
		}
	}
	check(v.word("autocast.preserve_hiding"))
	clickAutocast(t, a, "hiding")
	if !slices.Equal(sent, []uint32{2}) {
		t.Fatalf("Invisibility settings changed %v", sent)
	}
	check(v.word("autocast.normal_combat"))
	clickAutocast(t, a, "mage")
	check(v.word("autocast.preserve_hiding") + "*")
}

func TestBookAutocastHidingRecipientsAndDanger(t *testing.T) {
	a, v := qolApp(t)
	v.sel = selection{1, 2, 3}
	e := &v.spellbook[0]
	v.selectedSpell = e.ID
	e.Autocast, e.AutoHiding = true, true
	e.AutoRules = []BookAutocast{
		{Owner: 1, Inherit: true},
		{Owner: 2, Rule: AutocastRule{Priority: 3, Enabled: true}},
		{Owner: 3, Rule: AutocastRule{Priority: 3, Enabled: true}},
	}
	v.SetMageTactics([]MageAutocast{{Owner: 1}, {Owner: 2}, {Owner: 3}})
	v.SetTacticSink(func(owner, spell uint32, field, value uint8) {
		if owner == 1 || spell != e.ID || field != 7 && field != 8 {
			t.Fatalf("unexpected edit to owner %d spell %d field %d", owner, spell, field)
		}
		e.AutoRules[owner-1].Tactics[field-1] = value
	})
	v.SetAutocastSink(func(owner, spell uint32, r AutocastRule) {
		if owner == 1 || spell != e.ID {
			t.Fatalf("unexpected edit to owner %d spell %d", owner, spell)
		}
		e.AutoRules[owner-1].Rule = r
	})
	clickAutocast(t, a, "spell")
	p := v.autocastPanel()
	if len(p.fields) != 4 || p.fields[3].name != "on-move" || !p.rect(autoHealthMore).Empty() {
		t.Fatal("expected recipient, timing, hidden mage and movement settings without a threshold")
	}
	for _, step := range []struct {
		button string
		label  string
	}{
		{"hide-target+", "autocast.hide_self"},
		{"hide-target+", "autocast.hide_mages"},
		{"hide-target+", "autocast.hide_allies"},
		{"hide-target-", "autocast.hide_mages"},
	} {
		clickAutocast(t, a, step.button)
		p = v.autocastPanel()
		if got, _ := v.tacticText(p, tacticHidingTarget); got != v.word(step.label) {
			t.Fatalf("%s showed %q, want %q", step.button, got, v.word(step.label))
		}
	}
	timing := p.rect(autoFields + 4 + 2)
	clickAutocast(t, a, "hide-danger")
	p = v.autocastPanel()
	if p.rect(autoHealthMore).Empty() || timing != p.rect(autoFields+4+2) {
		t.Fatal("danger mode hid the threshold or moved its timing button")
	}
	v.cursorX, v.cursorY = p.rect(autoHealthMore).Min.X, p.rect(autoHealthMore).Min.Y
	if hint := strings.Join(v.autocastTooltip(p).lines, "#"); !strings.Contains(hint, "30%") || !strings.Contains(hint, v.word("autocast.hide_threshold_hint")) {
		t.Fatalf("wrong danger threshold help %q", hint)
	}
	clickAutocast(t, a, "hp-")
	e.AutoRules[2].Rule.Enabled = false
	clickAutocast(t, a, "hide-danger+")
	e.AutoRules[2].Rule.Enabled = true
	p = v.autocastPanel()
	if got, _ := v.tacticText(p, tacticHidingDanger); got != v.word("autocast.always")+"*" || !p.rect(autoHealthMore).Empty() {
		t.Fatalf("mixed danger modes showed %q and threshold %v", got, p.rect(autoHealthMore))
	}
	clickAutocast(t, a, "hide-danger-")
	for _, c := range e.AutoRules[1:] {
		if c.Rule.EmergencyHP != 29 || c.Tactics != ([9]uint8{6: 2, 7: 1}) {
			t.Fatalf("marked caster lost Invisibility settings %+v", c)
		}
	}
}

func TestBookAutocastDamageMargin(t *testing.T) {
	a, v := qolApp(t)
	v.sel = selection{1}
	v.SetAutocastSink(func(uint32, uint32, AutocastRule) { t.Fatal("margin changed a spell") })
	v.SetMageTactics([]MageAutocast{{Owner: 1, Resolved: [16]uint8{11: 10, 12: 25}}})
	type edit struct {
		owner, spell uint32
		field, value uint8
	}
	var sent []edit
	v.SetTacticSink(func(owner, spell uint32, field, value uint8) {
		sent = append(sent, edit{owner, spell, field, value})
	})
	clickAutocast(t, a, "mage")
	check := func(name string, shift bool, want ...edit) {
		t.Helper()
		sent = nil
		x, y, err := a.HeadlessAutocastPoint(name)
		if err != nil {
			t.Fatal(err)
		}
		for _, pressed := range []bool{true, false} {
			orders, issued := v.command(appInput{CursorX: x, CursorY: y, PrimaryPressed: pressed, PrimaryReleased: !pressed, ShiftHeld: shift})
			if issued || len(orders) != 0 {
				t.Fatalf("%s reached the map", name)
			}
		}
		if !slices.Equal(sent, want) {
			t.Fatalf("%s sent %+v, want %+v", name, sent, want)
		}
	}
	margin := func(want string) {
		t.Helper()
		_, _, err := a.HeadlessAutocastPoint("margin")
		if want == "" {
			if err == nil {
				t.Fatal("margin visible without a common supported style")
			}
			return
		}
		if err != nil {
			t.Fatal(err)
		}
		p := v.autocastPanel()
		label, hint := v.tacticText(p, p.fields[1])
		if label != want || hint != "autocast.margin_hint" {
			t.Fatalf("got %q (%s), want margin %q", label, hint, want)
		}
	}
	m := &v.mageSettings[0]
	margin(v.word("autocast.auto") + " 10%")
	check("margin+", false, edit{1, 0, 12, 12})
	check("margin-", true, edit{1, 0, 12, 1})
	m.Values[11], m.Resolved[11] = 1, 0
	margin("0%")
	check("margin-", false)
	m.Values[1] = 1
	margin("")
	m.Values[1] = 2
	margin(v.word("autocast.auto") + " 25%")
	check("margin-", true, edit{1, 0, 13, 16})
	m.Values[12], m.Resolved[12] = 96, 95
	check("margin+", true, edit{1, 0, 13, 101})
	check("margin", false, edit{1, 0, 13, 0})
	m.Values[1] = 3
	margin("")
	m.Values[1] = 0
	margin("0%")
	check("reset", false, edit{1, 0, 0, 0})
	v.sel = selection{1, 2}
	v.SetMageTactics([]MageAutocast{*m, {Owner: 2, Values: [16]uint8{1: 2}}})
	margin("")
	v.mageSettings[1].Values[1] = 0
	margin("0%*")
	check("margin+", false, edit{1, 0, 12, 2}, edit{2, 0, 12, 2})
}

func TestBookAutocastLastCastHint(t *testing.T) {
	_, v := qolApp(t)
	m := MageAutocast{Owner: 1, LastSpell: "Wall", Reason: 3, LastTarget: 90}
	v.SetMageTactics([]MageAutocast{m})
	want := "#" + v.word("autocast.last") + " Wall#" + v.word("autocast.reason_control")
	if hint := v.lastCastHint(); hint != want {
		t.Fatalf("missing target or unscored cast produced %q, want %q", hint, want)
	}
	v.mageSettings[0].Estimate = 12
	want += "#" + v.word("autocast.estimate") + " 12"
	if hint := v.lastCastHint(); hint != want {
		t.Fatalf("expected impact produced %q, want %q", hint, want)
	}
	v.SetMageTactics([]MageAutocast{m, {Owner: 2}})
	if hint := v.lastCastHint(); hint != "" {
		t.Fatalf("used one mage's reason for the whole group: %q", hint)
	}
	v.SetMageTactics([]MageAutocast{{Owner: 1, LastSpell: "Teleport", Reason: 12}})
	if hint := v.lastCastHint(); !strings.HasSuffix(hint, "#"+v.word("autocast.reason_escape")) {
		t.Fatalf("missing teleport escape reason: %q", hint)
	}
}

func TestBookAutocastMixedGroupEditsOnlyMarkedCasters(t *testing.T) {
	a, v := qolApp(t)
	v.sel = selection{1, 2, 3}
	v.selectedSpell = 1
	e := &v.spellbook[0]
	e.Autocast, e.AutoAttack = true, true
	e.AutoRules = []BookAutocast{
		{Owner: 1, Inherit: true, Rule: AutocastRule{Priority: 5}},
		{Owner: 2, Rule: AutocastRule{Priority: 3, Enabled: true, Reserve: 18}, Tactics: [9]uint8{0: 4}},
		{Owner: 3, Rule: AutocastRule{Priority: 7, Reserve: 25}},
	}
	var rules []BookAutocast
	var tactics [][4]uint32
	v.SetAutocastSink(func(owner, spell uint32, r AutocastRule) {
		rules = append(rules, BookAutocast{Owner: owner, Rule: r})
	})
	v.SetTacticSink(func(owner, spell uint32, field, value uint8) {
		tactics = append(tactics, [4]uint32{owner, spell, uint32(field), uint32(value)})
	})
	clickAutocast(t, a, "spell")
	p := v.autocastPanel()
	if label, _ := v.tacticText(p, tacticTarget); label != v.word("autocast.strongest") {
		t.Errorf("displayed target %q from an inactive caster", label)
	}
	v.cursorX, v.cursorY = p.rect(autoManaMore).Min.X, p.rect(autoManaMore).Min.Y
	if hint := v.autocastTooltip(p); !strings.Contains(strings.Join(hint.lines, "#"), v.word("autocast.spell_group_hint")) {
		t.Error("mixed group did not explain which casters receive edits")
	}
	clickAutocast(t, a, "mana+")
	clickAutocast(t, a, "target+")
	want := e.AutoRules[1].Rule
	want.Reserve++
	if !slices.Equal(rules, []BookAutocast{{Owner: 2, Rule: want}}) || !slices.Equal(tactics, [][4]uint32{{2, 1, 1, 5}}) {
		t.Errorf("mixed group changed unmarked casters or used their settings, rules %+v, tactics %v", rules, tactics)
	}
	rules = nil
	clickAutocast(t, a, "toggle")
	if len(rules) != 3 || slices.ContainsFunc(rules, func(c BookAutocast) bool { return !c.Rule.Enabled }) {
		t.Errorf("group toggle omitted a caster: %+v", rules)
	}
	rules = nil
	clickAutocast(t, a, "reset")
	if !slices.Equal(rules, []BookAutocast{{Owner: 2}, {Owner: 3}}) {
		t.Errorf("reset did not clear both overrides: %+v", rules)
	}
}

func TestBookAutocastReleaseEndsMinimapDrag(t *testing.T) {
	_, book := qolApp(t)
	v := minimapViewer(t)
	v.font = book.font
	v.SetSpellbook(12, sbBook())
	v.SetMageTactics([]MageAutocast{{Owner: 12}})
	v.SetAutocastSink(func(uint32, uint32, AutocastRule) { t.Fatal("minimap drag toggled a rule") })
	v.SetTacticSink(func(uint32, uint32, uint8, uint8) { t.Fatal("minimap drag changed tactics") })
	x, y := minimapPixelFor(t, v, image.Pt(2, 2))
	minimapPress(v, x, y)
	r := v.autocastPanel().rect(autoMage)
	if !v.minimapGrab || r.Empty() {
		t.Fatal("expected a minimap drag with a visible mage tab")
	}
	minimapRelease(v, r.Min.X+1, r.Min.Y+1)
	if v.minimapGrab || v.autocastTab != 0 {
		t.Fatal("release over mage tab left the map captured or opened settings")
	}
}

func TestBookAutocastHelpFollowsEachValue(t *testing.T) {
	_, v := qolApp(t)
	v.SetAutocastSink(func(uint32, uint32, AutocastRule) {})
	v.SetTacticSink(func(uint32, uint32, uint8, uint8) {})
	v.SetMageTactics([]MageAutocast{{Owner: 1}})
	v.sel = selection{1}
	e := &v.spellbook[0]
	v.selectedSpell = e.ID
	e.Autocast, e.AutoAttack, e.AutoArea, e.AutoLead, e.AutoOverlap = true, true, true, true, true
	e.AutoRules = []BookAutocast{{Owner: 1, Rule: AutocastRule{Priority: 3, Enabled: true}}}
	v.frameW, v.frameH, v.hasCursor = 640, 480, true
	v.SetTooltipDelay(300)
	start := time.Unix(100, 0)
	hover := func(p bookRulePanel, id int) []string {
		t.Helper()
		rect := p.rect(id)
		x, y := rect.Min.X+rect.Dx()/2, rect.Min.Y+rect.Dy()/2
		v.cursorX, v.cursorY = x, y
		target := v.tooltipTarget()
		if !strings.HasPrefix(target.id, "autocast/") || len(target.lines) < 2 {
			t.Fatalf("page %d control %d has no help: %+v", p.page, id, target)
		}
		v.tooltip.observe(start, image.Pt(x, y), target.key(), false)
		v.tooltip.observe(start.Add(300*time.Millisecond), image.Pt(x, y), target.key(), false)
		pic, at, ok := v.tooltipPresent()
		if !ok || !pic.Bounds().Add(at).In(image.Rect(0, 0, v.frameW, v.frameH)) {
			t.Fatalf("page %d control %d popup does not fit", p.page, id)
		}
		return target.lines
	}
	check := func(page int) {
		v.autocastTab = page
		p := v.autocastPanel()
		if p.page != page || len(p.controlLayout) == 0 {
			t.Fatalf("missing page %d", page)
		}
		for _, row := range p.controlLayout {
			if row.id != autoSurface && row.id != autoTabs {
				hover(p, row.id)
			}
		}
		for _, field := range p.fields {
			if len(field.choices) == 0 {
				continue
			}
			seen := map[string]bool{}
			for j := range field.choices {
				if p.spellField(field) {
					value := uint8(j)
					if p.inheritsMage(field) {
						value++
					}
					e.AutoRules[0].Tactics[field.spell-1] = value
				} else {
					v.mageSettings[0].Values[field.mage-1] = uint8(j)
				}
				current := v.autocastPanel()
				i := slices.IndexFunc(current.fields, func(f tacticField) bool { return f.name == field.name })
				if i < 0 {
					t.Fatalf("missing field %s", field.name)
				}
				lines := hover(current, autoFields+i*4+2)
				effect := strings.Join(lines[1:], "#")
				if p.spellField(field) && field.mage == 0 && effect != v.word(field.choices[j].hintWord) {
					t.Errorf("spell-only field %s value %d shows the wrong help %q", field.name, j, effect)
				}
				if seen[effect] {
					t.Errorf("no distinct explanation for %s value %d", field.name, j)
				}
				seen[effect] = true
			}
		}
	}
	check(0)
	check(autoMage)
	check(autoRisk)
	check(autoSpell)
	e.AutoWall, e.AutoLead, e.AutoOverlap = true, false, false
	check(autoSpell)
	e.AutoAttack, e.AutoArea, e.AutoWall = false, false, false
	e.AutoHeal = true
	check(autoSpell)
	e.AutoHeal, e.AutoProtection = false, true
	check(autoSpell)
	e.AutoProtection, e.AutoTeleport = false, true
	check(autoSpell)
	e.AutoTeleport, e.AutoHiding = false, true
	check(autoSpell)
	e.AutoHiding, e.AutoSacrifice = false, true
	check(autoSpell)
}

func TestBookTacticControlsStayClearOfSpellCells(t *testing.T) {
	checkRows := func(p bookRulePanel, frame image.Point) {
		t.Helper()
		for i, row := range p.controlLayout {
			if row.id < autoFields {
				continue
			}
			if !row.rect.In(p.rect(autoSurface)) {
				t.Fatalf("field %d outside settings at %v", row.id, frame)
			}
			for _, other := range p.controlLayout[:i] {
				if other.id != autoSurface && row.rect.Overlaps(other.rect) {
					t.Fatalf("field %d overlaps %d at %v", row.id, other.id, frame)
				}
			}
		}
	}
	e := &SpellEntry{Autocast: true, AutoAttack: true, AutoArea: true, AutoOverlap: true, AutoLead: true, AutoRules: []BookAutocast{{Rule: AutocastRule{Enabled: true}}}}
	for _, frame := range []image.Point{{640, 480}, {800, 600}, {1024, 768}, {1280, 720}} {
		bar, cols, ok := bookBarRect(frame, 24)
		if !ok {
			t.Fatal("no bar", frame)
		}
		for _, page := range []int{0, autoMage, autoSpell, autoRisk} {
			p := bookRuleLayout(bar, cols, e, []MageAutocast{{}}, page)
			if p.page != page || page == 0 && frame.X >= 1024 && !p.rect(autoTabs).In(bar) {
				t.Fatalf("extra map space for closed settings or missing controls at %v, page %d", frame, page)
			}
			checkRows(p, frame)
			if page == autoMage {
				short := bookRuleLayout(bar, cols, e, []MageAutocast{{Values: [16]uint8{1: 1}}}, page)
				if len(p.fields) != 10 || p.fields[1].name != "margin" || len(short.fields) != 9 || short.rect(autoFields+2) != p.rect(autoFields+2) {
					t.Fatalf("combat style control moved or margin missing at %v", frame)
				}
				checkRows(short, frame)
			}
			for _, control := range p.controls().Controls {
				if !control.Rect.In(image.Rectangle{Max: frame}) {
					t.Fatalf("control %d at %v outside frame %v", control.ID, control.Rect, frame)
				}
				for _, cell := range bookCellRects(bar, cols) {
					if control.Rect.Overlaps(cell) {
						t.Fatalf("control %d covers spell at %v", control.ID, cell)
					}
				}
			}
		}
	}
}
