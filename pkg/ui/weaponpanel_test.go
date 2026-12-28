package ui

import (
	"image"
	"image/color"
	"slices"
	"strings"
	"testing"
)

func weaponPanelApp(t *testing.T, model *WeaponPanel, actions *[]WeaponAction) *App {
	t.Helper()
	a := spellbookTestApp(t)
	mapAtScaleOne(a)
	v := a.flow.viewer
	v.SetEntities(sbEntities())
	v.SelectAlone(sbUnitID)
	v.SetInventorySubject(InventorySubject{ID: sbUnitID, Figure: image.NewRGBA(image.Rect(0, 0, 160, 240))})
	v.SetWeaponPanel(func(id uint32) (WeaponPanel, bool) {
		return *model, id == sbUnitID
	}, func(id uint32, action WeaponAction) {
		if id != sbUnitID {
			t.Fatalf("wrong fighter %d", id)
		}
		*actions = append(*actions, action)
	})
	return a
}

func weaponPanelClick(t *testing.T, a *App, name string) {
	t.Helper()
	x, y, err := a.HeadlessWeaponPoint(name)
	if err != nil {
		t.Fatal(err)
	}
	for _, edge := range []string{"press", "release"} {
		if err := a.HeadlessPointer(edge, x, y); err != nil {
			t.Fatal(err)
		}
	}
}

func TestWeaponPanelSelectsOneFighterAndOwnsTheGesture(t *testing.T) {
	var actions []WeaponAction
	model := WeaponPanel{First: WeaponPair{Name: "Sword"}, Second: WeaponPair{Name: "Bow"}}
	a := weaponPanelApp(t, &model, &actions)
	v := a.flow.viewer
	if _, _, err := a.HeadlessWeaponPoint("mode+"); err == nil {
		t.Fatal("panel starts open")
	}
	weaponPanelClick(t, a, "toggle")
	if _, _, err := a.HeadlessWeaponPoint("magic+"); err == nil {
		t.Fatal("manual mode has automatic conditions")
	}
	weaponPanelClick(t, a, "mode+")
	model.Mode = 1
	for _, name := range []string{"weapon+", "shield-", "first", "second", "reverse", "magic+", "hp-"} {
		weaponPanelClick(t, a, name)
	}
	model.ActiveSecond = true
	weaponPanelClick(t, a, "first")
	want := []WeaponAction{WeaponModeNext, WeaponNext, ShieldPrev, WeaponSwitch, WeaponReverse, WeaponMagicNext, WeaponHPPrev, WeaponSwitch}
	if !slices.Equal(actions, want) || v.held || !v.inventoryEligible() {
		t.Fatalf("received %v, want %v, held=%v selection=%v", actions, want, v.held, v.sel)
	}
	a.step(appInput{Escape: true}, a.headlessAt())
	if _, _, err := a.HeadlessWeaponPoint("mode+"); err == nil || a.Screen() != ScreenMap {
		t.Fatal("Escape should only close the panel")
	}
	v.sel = selection{sbUnitID, sbOtherID}
	if _, _, err := a.HeadlessWeaponPoint("toggle"); err == nil {
		t.Fatal("group selection exposed an individual fighter's settings")
	}
}

func TestWeaponPanelHidingBelongsToTheFighter(t *testing.T) {
	var actions []WeaponAction
	model := WeaponPanel{}
	a := weaponPanelApp(t, &model, &actions)
	v := a.flow.viewer
	var changes []uint8
	v.SetTacticSink(func(owner, spell uint32, field, value uint8) {
		if owner != sbUnitID || spell != 0 || field != 14 {
			t.Fatalf("changed owner %d spell %d field %d", owner, spell, field)
		}
		changes = append(changes, value)
		model.PreserveHiding = value
	})
	weaponPanelClick(t, a, "toggle")
	for _, step := range []struct {
		button string
		mode   uint8
		label  string
		hint   string
	}{
		{"hiding", 0, "autocast.normal_combat", "weapons.normal_combat_hint"},
		{"hiding-", 1, "autocast.preserve_hiding", "weapons.preserve_hiding_hint"},
		{"hiding+", 2, "autocast.normal_combat", "weapons.normal_combat_hint"},
	} {
		model.Mode = step.mode
		p := v.weaponLayout()
		if !slices.ContainsFunc(p.controls, func(c weaponControl) bool {
			return c.name == "hiding" && c.label == v.word(step.label) && strings.Contains(c.hint, v.word(step.hint))
		}) {
			t.Fatalf("mode %d lacks %s or its explanation", step.mode, step.label)
		}
		weaponPanelClick(t, a, step.button)
	}
	if !slices.Equal(changes, []uint8{1, 0, 1}) || len(actions) != 0 {
		t.Fatalf("received tactics %v and weapon actions %v", changes, actions)
	}
}

func TestWeaponPanelEscortDistance(t *testing.T) {
	var actions []WeaponAction
	model := WeaponPanel{PreserveHiding: 1, ResolvedDistance: 3}
	a := weaponPanelApp(t, &model, &actions)
	v := a.flow.viewer
	var changes []uint8
	v.SetTacticSink(func(owner, spell uint32, field, value uint8) {
		if owner != sbUnitID || spell != 0 || field != 16 {
			t.Fatalf("changed owner %d spell %d field %d", owner, spell, field)
		}
		changes = append(changes, value)
		model.EscortDistance, model.ResolvedDistance = value, value
	})
	weaponPanelClick(t, a, "toggle")
	for _, step := range []struct {
		button string
		label  string
		mode   uint8
	}{
		{"escort-", v.word("autocast.auto") + " 3", 0},
		{"escort-", "2", 1},
		{"escort-", "1", 2},
		{"escort", "1", 2},
	} {
		model.Mode = step.mode
		if !slices.ContainsFunc(v.weaponLayout().controls, func(c weaponControl) bool {
			return c.name == "escort" && c.label == step.label && strings.Contains(c.hint, v.word("autocast.escort_hint"))
		}) {
			t.Fatalf("expected distance %q with help", step.label)
		}
		weaponPanelClick(t, a, step.button)
	}
	if !slices.Equal(changes, []uint8{2, 1, 0}) || len(actions) != 0 {
		t.Fatalf("received tactics %v and weapon actions %v", changes, actions)
	}
}

func TestWeaponPanelReplacesOnlyTheSelectedFightersBookCorner(t *testing.T) {
	var actions []WeaponAction
	a := weaponPanelApp(t, &WeaponPanel{}, &actions)
	v := a.flow.viewer
	art := missionPaneArt()
	closed := color.RGBA{R: 192, G: 160, A: 255}
	open := color.RGBA{R: 255, G: 200, A: 255}
	art.WeaponsClosed, art.WeaponsOpen = solidPic(28, 32, closed), solidPic(28, 32, open)
	v.SetCharacterPaneArt(TownPane{}, TownPane{}, art)
	pane, _ := v.characterPaneRect()
	corner := CharacterPaneCornerRect(pane, CharacterPaneBook)
	middle := corner.Min.Add(corner.Max).Div(2)
	check := func(want color.RGBA) {
		t.Helper()
		pic, at, ok := v.panelPresent()
		if !ok || pic.RGBAAt(middle.X-at.X, middle.Y-at.Y) != want {
			t.Fatalf("wrong corner picture for %v, want %v", v.sel, want)
		}
	}
	book := v.hudShown(hudPanelBook)
	check(closed)
	weaponPanelClick(t, a, "toggle")
	check(open)
	if !v.weapons.open || v.hudShown(hudPanelBook) != book {
		t.Fatal("fighter corner did not exclusively toggle the weapon panel")
	}
	v.SelectAlone(sbOtherID)
	v.SetInventorySubject(InventorySubject{ID: sbOtherID})
	v.SetSpellbook(sbOtherID, sbBook())
	if _, _, err := a.HeadlessWeaponPoint("toggle"); err == nil || v.weapons.open {
		t.Fatal("the mage inherited the fighter's weapon panel")
	}
	v.hudHidden[hudPanelBook] = true
	check(missionPaneCornerColours.bookClosed)
	sbClick(v, middle.X, middle.Y)
	check(missionPaneCornerColours.bookOpened)
	if !v.hudShown(hudPanelBook) || v.weapons.open || len(actions) != 0 {
		t.Fatal("the mage's book corner issued a weapon action")
	}
}

func TestWeaponPanelUsesTheDrawnRectsAndExplainsEachChoice(t *testing.T) {
	var actions []WeaponAction
	model := WeaponPanel{First: WeaponPair{Name: "Sword"}, Second: WeaponPair{Name: "Bow", TwoHanded: true}, Mode: 1, Magic: 5, HP: 40}
	a := weaponPanelApp(t, &model, &actions)
	v := a.flow.viewer
	weaponPanelClick(t, a, "toggle")
	if _, _, err := a.HeadlessWeaponPoint("shield+"); err == nil {
		t.Fatal("two-handed reserve offered a shield")
	}
	v.hasCursor = true
	for _, s := range []image.Point{image.Pt(640, 480), image.Pt(800, 600), image.Pt(1024, 720)} {
		v.frameW, v.frameH = s.X, s.Y
		for mode := uint8(0); mode <= 2; mode++ {
			model.Mode = mode
			p := v.weaponLayout()
			pic, at, ok := v.weaponPanelPresent()
			pane, _ := v.characterPaneRect()
			pack, _, _ := v.packBar()
			book, _, _ := v.spellbookBar()
			if !ok || p.box.Empty() || pic.Bounds().Add(at) != p.box || !p.box.In(image.Rectangle{Max: s}) || p.box.Overlaps(pane) || p.tab != CharacterPaneCornerRect(pane, CharacterPaneBook) || p.box.Overlaps(pack) || p.box.Overlaps(book) {
				t.Fatalf("panel %v and tab %v overlap a HUD surface at %v", p.box, p.tab, s)
			}
			for _, r := range p.rows {
				c := p.controls[r.id]
				if c.name == "" {
					continue
				}
				mid := r.rect.Min.Add(r.rect.Max).Div(2)
				v.cursorX, v.cursorY = mid.X, mid.Y
				tip := v.tooltipTarget()
				if !strings.HasPrefix(tip.id, "weapons/") || len(tip.lines) < 2 || !v.groundSurfaceCaptures(mid.X, mid.Y) {
					t.Fatalf("%s at %v has no help or leaks through the map: %+v", c.name, s, tip)
				}
				if got, hit := p.hit(mid); !hit || got.name != c.name {
					t.Fatalf("control %s hit %s", c.name, got.name)
				}
			}
		}
	}
}

func TestWeaponPanelRejectsMissingReserveAndForeignOwner(t *testing.T) {
	var actions []WeaponAction
	m := WeaponPanel{First: WeaponPair{Name: "Sword"}}
	a := weaponPanelApp(t, &m, &actions)
	v := a.flow.viewer
	weaponPanelClick(t, a, "toggle")
	weaponPanelClick(t, a, "second")
	weaponPanelClick(t, a, "second-icons")
	for _, name := range []string{"reverse", "shield+"} {
		if _, _, err := a.HeadlessWeaponPoint(name); err == nil {
			t.Fatalf("offered %s without reserve", name)
		}
	}
	weaponPanelClick(t, a, "weapon+")
	if !slices.Equal(actions, []WeaponAction{WeaponNext}) {
		t.Fatalf("actions %v", actions)
	}
	v.SetLocalOwner(3)
	if _, _, ok := v.weaponPanelPresent(); ok {
		t.Fatal("panel exposes another player's unit")
	}
}

func TestWeaponPanelUsesTheSameControlAcrossATick(t *testing.T) {
	var actions []WeaponAction
	model := WeaponPanel{First: WeaponPair{Name: "Sword"}, Second: WeaponPair{Name: "Axe"}}
	a := weaponPanelApp(t, &model, &actions)
	weaponPanelClick(t, a, "toggle")
	x, y, err := a.HeadlessWeaponPoint("reverse")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.HeadlessPointer("press", x, y); err != nil {
		t.Fatal(err)
	}
	model.ActiveSecond = true
	x, y, err = a.HeadlessWeaponPoint("weapon-")
	if err != nil {
		t.Fatal(err)
	}
	if err := a.HeadlessPointer("release", x, y); err != nil {
		t.Fatal(err)
	}
	if len(actions) != 0 || a.flow.viewer.weapons.press.held() {
		t.Fatalf("changed reserve while controls moved: %v", actions)
	}
}

func TestWeaponPanelWithoutPartyTactics(t *testing.T) {
	var actions []WeaponAction
	model := WeaponPanel{}
	a := weaponPanelApp(t, &model, &actions)
	v := a.flow.viewer
	weaponPanelClick(t, a, "toggle")
	for _, mode := range []uint8{0, 1, 2} {
		model.Mode = mode
		v.SetTacticSink(nil)
		for _, name := range []string{"hiding", "escort+"} {
			if _, _, err := a.HeadlessWeaponPoint(name); err == nil {
				t.Fatalf("mode %d offered %s without party tactics", mode, name)
			}
		}
		short := v.weaponLayout()
		v.SetTacticSink(func(uint32, uint32, uint8, uint8) {})
		full := v.weaponLayout()
		if short.box.Empty() || short.box.Dy() >= full.box.Dy() {
			t.Fatalf("mode %d: weapon panel %v, with tactics %v", mode, short.box, full.box)
		}
	}
}
