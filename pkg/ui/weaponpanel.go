package ui

import (
	"fmt"
	"image"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"
)

type WeaponPair struct {
	Weapon, Shield *image.RGBA
	Name           string
	TwoHanded      bool
}

type WeaponPanel struct {
	First, Second                    WeaponPair
	ActiveSecond                     bool
	Mode, Magic, HP                  uint8
	PreserveHiding                   uint8
	EscortDistance, ResolvedDistance uint8
}

type WeaponAction uint8

const (
	WeaponSwitch WeaponAction = iota + 1
	WeaponReverse
	WeaponNext
	WeaponPrev
	ShieldNext
	ShieldPrev
	WeaponModeNext
	WeaponModePrev
	WeaponMagicNext
	WeaponMagicPrev
	WeaponHPNext
	WeaponHPPrev
	weaponToggleHiding
	weaponEscortLess
	weaponEscortReset
	weaponEscortMore
)

type weaponChooser struct {
	read    func(uint32) (WeaponPanel, bool)
	apply   func(uint32, WeaponAction)
	open    bool
	press   windowRun
	pressed string
	img     *ebiten.Image
}

func (v *Viewer) SetWeaponPanel(read func(uint32) (WeaponPanel, bool), apply func(uint32, WeaponAction)) {
	v.weapons.close()
	v.weapons.read, v.weapons.apply = read, apply
}

func (w *weaponChooser) close() {
	w.open = false
	w.press.Clear()
}

type weaponControl struct {
	name, label, hint string
	action            WeaponAction
	pair              *WeaponPair
	focus             bool
}

type weaponLayout struct {
	controlSet[weaponControl]
	tab, box           image.Rectangle
	owner              uint32
	preserveHiding     uint8
	distance, resolved uint8
}

var (
	weaponModeWords       = [...]string{"weapons.manual", "weapons.range", "weapons.main"}
	weaponModeHintWords   = [...]string{"weapons.manual_hint", "weapons.range_hint", "weapons.main_hint"}
	weaponMagicWords      = [...]string{"autocast.no", "weapons.any", "load.mods.skill.fire", "load.mods.skill.water", "load.mods.skill.air", "load.mods.skill.earth"}
	weaponHidingHintWords = [...]string{"weapons.normal_combat_hint", "weapons.preserve_hiding_hint"}
)

func (v *Viewer) weaponBounds() (tab, box image.Rectangle, pitch int) {
	pane, ok := v.characterPaneRect()
	if !ok {
		return
	}
	tab = CharacterPaneCornerRect(pane, CharacterPaneBook)
	if !v.weapons.open {
		return
	}
	right, top := pane.Min.X-characterPaneSeamW, pane.Min.Y+12
	bottom := v.frameH
	if r, _, ok := v.packBar(); ok {
		bottom = r.Min.Y
	}
	if r, _, ok := v.spellbookBar(); ok {
		bottom = min(bottom, r.Min.Y)
	}
	const base = 172
	rows := 3
	if v.tacticSink != nil {
		rows += 2
	}
	pitch = min(autoPitch, (bottom-4-base)/rows)
	height := base + rows*pitch
	top = min(top, bottom-height-4)
	box = image.Rect(right-400, top, right, top+height)
	return
}

func (v *Viewer) weaponData() (WeaponPanel, bool) {
	if v.weapons.read == nil || v.weapons.apply == nil || v.frameW-sidebarWidth < bookBarW || !v.inventoryEligible() {
		return WeaponPanel{}, false
	}
	if e, ok := v.entityByID(v.invSubject.ID); !ok || e.Life == LifeDead || v.localOwner != 0 && e.Owner != v.localOwner {
		return WeaponPanel{}, false
	}
	return v.weapons.read(v.invSubject.ID)
}

func (v *Viewer) weaponPanelCaptures(at image.Point) bool {
	if v.weapons.read == nil {
		return false
	}
	_, hit := v.weaponLayout().hit(at)
	return hit
}

func weaponBody(box image.Rectangle, m WeaponPanel, pitch int) image.Rectangle {
	if !box.Empty() && m.Mode == 0 {
		box.Max.Y -= 2 * pitch
	}
	return box
}

func (v *Viewer) weaponLayout() weaponLayout {
	tab, box, pitch := v.weaponBounds()
	if tab.Empty() {
		return weaponLayout{}
	}
	m, ok := v.weaponData()
	if !ok {
		return weaponLayout{}
	}
	p := weaponLayout{tab: tab, box: weaponBody(box, m, pitch), owner: v.invSubject.ID, preserveHiding: min(m.PreserveHiding, 1), distance: m.EscortDistance, resolved: m.ResolvedDistance}
	p.add(weaponControl{name: "toggle", hint: v.word("weapons.show")}, tab, false)
	if box.Empty() {
		return p
	}
	p.controls[0].hint = v.word("weapons.hide")
	rect := func(x, y, w, h int) image.Rectangle {
		return image.Rect(x, y, x+w, y+h).Add(box.Min)
	}
	spare := m.Second
	if m.ActiveSecond {
		spare = m.First
	}
	empty := spare.Weapon == nil && spare.Name == ""
	for i, pair := range []*WeaponPair{&m.First, &m.Second} {
		x := 36 + i*168
		active := m.ActiveSecond == (i == 1)
		name := [2]string{"first", "second"}[i]
		number := [2]string{"I", "II"}[i]
		label, hint, action := v.word("weapons.take"), v.word("weapons.take_hint"), WeaponSwitch
		if active {
			label, hint, action = v.word("weapons.active"), v.word("weapons.active_hint"), 0
		} else if empty {
			label, hint, action = v.word("weapons.empty"), v.word("weapons.empty_hint"), 0
		}
		if pair.Name != "" {
			hint = pair.Name + "#" + hint
		}
		p.add(weaponControl{name: name, label: number + "  " + label, action: action, hint: hint, focus: active}, rect(x+8, 16, 144, 24), false)
		p.add(weaponControl{name: name + "-icons", pair: pair, action: action, hint: hint, focus: active}, rect(x, 42, 160, 80), false)
		if active {
			if empty {
				p.add(weaponControl{name: "choose", label: v.word("weapons.choose"), hint: v.word("weapons.empty_hint")}, rect(x, 125, 160, 24), false)
			} else {
				p.add(weaponControl{name: "reverse", label: v.word("weapons.reverse"), hint: v.word("weapons.reverse_hint"), action: WeaponReverse}, rect(x, 125, 160, 24), false)
			}
			continue
		}
		for j, adj := range []struct {
			name, hint string
			prev, next WeaponAction
		}{
			{"weapon", v.word("weapons.weapon_hint"), WeaponPrev, WeaponNext},
			{"shield", v.word("weapons.shield_hint"), ShieldPrev, ShieldNext},
		} {
			if j == 1 && (empty || spare.TwoHanded) {
				p.add(weaponControl{name: "no-shield", label: v.word("weapons.no_shield"), hint: v.word("weapons.no_shield_hint")}, rect(x+80, 125, 80, 24), false)
				continue
			}
			p.add(weaponControl{name: adj.name + "-", label: "<", hint: adj.hint, action: adj.prev}, rect(x+80*j, 125, 38, 24), false)
			p.add(weaponControl{name: adj.name + "+", label: ">", hint: adj.hint, action: adj.next}, rect(x+80*j+42, 125, 38, 24), false)
		}
	}
	y := 158
	field := func(name, label, value, hint string, prev, next WeaponAction) {
		hint = label + " - " + value + "#" + hint
		left, right, center := "<", ">", next
		if prev == weaponEscortLess {
			left, right, center = "-", "+", weaponEscortReset
		}
		p.add(weaponControl{name: name + "-label", label: label, hint: hint}, rect(36, y, 136, 24), false)
		p.add(weaponControl{name: name + "-", label: left, hint: hint, action: prev}, rect(174, y, 24, 24), false)
		p.add(weaponControl{name: name, label: value, hint: hint, action: center}, rect(201, y, 128, 24), false)
		p.add(weaponControl{name: name + "+", label: right, hint: hint, action: next}, rect(332, y, 24, 24), false)
		y += pitch
	}
	mode := min(m.Mode, 2)
	field("mode", v.word("weapons.mode"), v.word(weaponModeWords[mode]), v.word(weaponModeHintWords[mode]), WeaponModePrev, WeaponModeNext)
	if m.Mode != 0 {
		magic := weaponMagicWords[min(m.Magic, 5)]
		field("magic", v.word("weapons.magic"), v.word(magic), v.word("weapons.magic_hint"), WeaponMagicPrev, WeaponMagicNext)
		value := v.word("autocast.no")
		if m.HP != 0 {
			value = strconv.Itoa(int(m.HP)) + "%"
		}
		field("hp", v.word("weapons.hp"), value, v.word("weapons.hp_hint"), WeaponHPPrev, WeaponHPNext)
	}
	if v.tacticSink != nil {
		choice := tacticHiding.choices[p.preserveHiding]
		field(tacticHiding.name, v.word(tacticHiding.labelWord), v.word(choice.labelWord), v.word(weaponHidingHintWords[p.preserveHiding]), weaponToggleHiding, weaponToggleHiding)
		field(tacticEscort.name, v.word(tacticEscort.labelWord), v.tacticNumber(tacticEscort, p.distance, p.resolved), v.word(tacticEscort.hintWord)+"#"+v.word("autocast.step_hint"), weaponEscortLess, weaponEscortMore)
	}
	p.add(weaponControl{}, p.box, false)
	return p
}

func (p weaponLayout) window() windowSpec {
	var s windowSpec
	for _, row := range p.rows {
		c := p.controls[row.id]
		if c.action != 0 {
			s.Controls = append(s.Controls, controlSpec{ID: row.id, Rect: row.rect, PointerOnly: true, Double: true})
		}
	}
	return s
}

func (v *Viewer) weaponGesture(in appInput) bool {
	w := &v.weapons
	if w.read == nil {
		return false
	}
	if w.open && !v.inventoryEligible() {
		w.close()
	}
	if !w.open && !w.press.held() {
		return false
	}
	p := v.weaponLayout()
	c, hit := p.hit(image.Pt(in.CursorX, in.CursorY))
	if !w.press.held() && (!hit || c.name == "toggle") {
		return false
	}
	if in.PrimaryPressed {
		w.pressed = c.name
	}
	return v.settingsGesture(in, &w.press, p.rows, p.window, func(id int) {
		c := p.controls[id]
		if c.name != w.pressed {
			return
		}
		if c.action == weaponToggleHiding {
			if v.tacticSink != nil {
				v.tacticSink(p.owner, 0, tacticHiding.mage, 1-p.preserveHiding)
			}
			return
		}
		if c.action >= weaponEscortLess && c.action <= weaponEscortMore {
			value := tacticEscort.adjust(p.resolved, int(c.action)-int(weaponEscortReset), in.ShiftHeld || in.Viewer.Shift)
			if v.tacticSink != nil && value != p.distance {
				v.tacticSink(p.owner, 0, tacticEscort.mage, value)
			}
			return
		}
		w.apply(p.owner, c.action)
	})
}

func (v *Viewer) weaponPanelPresent() (*image.RGBA, image.Point, bool) {
	if !v.weapons.open {
		return nil, image.Point{}, false
	}
	p := v.weaponLayout()
	if p.box.Empty() {
		return nil, image.Point{}, false
	}
	bounds := p.box
	img := image.NewRGBA(image.Rectangle{Max: bounds.Size()})
	spec := v.settingsDialog(img.Bounds())
	for _, row := range p.rows {
		c := p.controls[row.id]
		if c.pair != nil || c.name == "" || c.name == "toggle" {
			continue
		}
		if c.action != 0 || c.focus {
			v.settingsButton(&spec, bounds.Min, p.rows, controlSpec{ID: row.id, Rect: row.rect}, c.label, &v.weapons.press, c.focus)
		} else {
			v.settingsLine(&spec, row.rect.Sub(bounds.Min), c.label, spellbookText)
		}
	}
	drawDialog(img, v.cardFont(), spec)
	var empty Dialog
	for _, row := range p.rows {
		c := p.controls[row.id]
		if c.pair == nil {
			continue
		}
		border := invCellBorder
		if c.focus || v.hasCursor && p.rows.holds(row.id, image.Pt(v.cursorX, v.cursorY)) {
			border = spellbookSelected
		}
		r := row.rect.Sub(bounds.Min)
		if c.pair.TwoHanded {
			drawInventoryCell(img, r, c.pair.Weapon, border)
			continue
		}
		for slot, pic := range []*image.RGBA{c.pair.Weapon, c.pair.Shield} {
			cell := image.Rectangle{Min: r.Min, Max: r.Min.Add(image.Pt(80, 80))}
			drawInventoryCell(img, cell, pic, border)
			if pic == nil {
				label := v.word("editor.equipment.slot.weapon")
				if slot == 1 {
					label = v.word("editor.equipment.slot.shield")
				}
				v.settingsLine(&empty, cell, label, invCellBorder)
			}
			r.Min.X += 80
		}
	}
	drawDialogLines(img, v.cardFont(), empty.Lines)
	return img, bounds.Min, true
}

func (v *Viewer) weaponTooltip(at image.Point) (tooltipTarget, bool) {
	p := v.weaponLayout()
	c, hit := p.hit(at)
	if !hit {
		return tooltipTarget{}, false
	}
	if c.hint == "" {
		return tooltipTarget{}, true
	}
	return tooltipTarget{tooltipText, fmt.Sprintf("weapons/%d/%s", p.owner, c.name), tooltipLines(c.hint), v.cardFont()}, true
}

func (a *App) HeadlessWeaponPoint(name string) (int, int, error) {
	v, err := a.headlessViewer()
	if err != nil {
		return 0, 0, err
	}
	p := v.weaponLayout()
	for _, row := range p.rows {
		if name != "" && p.controls[row.id].name == name {
			return headlessControlPoint(row.rect, v.place.WindowSize(), v.place.FrameToWindow, v.place.WindowToFrame, "headless weapon point")
		}
	}
	return 0, 0, fmt.Errorf("headless weapon point: control %q is not visible", name)
}
