package game

import (
	"fmt"
	"image"
	"reflect"
	"testing"

	"againrom/pkg/ui"
)

func checkWeaponCorner(t *testing.T, a *ui.App, name string, icon image.Image, top int) {
	t.Helper()
	pane, _, err := a.HeadlessPicture(ui.HeadlessRequest{Part: ui.HeadlessPartCharacterPane})
	if err != nil || icon == nil {
		t.Fatal("missing character pane or corner art", name, err)
	}
	opaque := 0
	for y := range min(icon.Bounds().Dy(), 36-top) {
		for x := range min(icon.Bounds().Dx(), 28) {
			r, g, b, alpha := icon.At(x, y).RGBA()
			if alpha != 0xffff {
				continue
			}
			opaque++
			got := pane.RGBAAt(x+16, y+top)
			if got.R != uint8(r>>8) || got.G != uint8(g>>8) || got.B != uint8(b>>8) {
				t.Fatalf("%s: wrong image in the book corner at %d,%d", name, x, y)
			}
		}
	}
	if opaque < 20 {
		t.Fatalf("%s: only %d opaque corner pixels", name, opaque)
	}
	if dir := launchRenderDir(t); dir != "" {
		screen, _, err := a.HeadlessPicture(ui.HeadlessRequest{Part: ui.HeadlessPartScreen})
		if err != nil {
			t.Fatal(err)
		}
		launchWritePNG(t, dir, name+".png", screen)
		launchWritePNG(t, dir, name+"-pane.png", pane)
	}
}

func TestReleaseMageKeepsSpellbookCorner(t *testing.T) {
	f, a, hero := automaticSpellMission(t)
	spellbookShow(t, a, f.live, hero)
	if _, _, err := a.HeadlessWeaponPoint("toggle"); err == nil {
		t.Fatal("weapon settings available to a mage")
	}
	checkWeaponCorner(t, a, "mage-book", f.characterPaneCorners().BookOpened, 0)
}

func TestReleaseFighterWeaponPanel(t *testing.T) {
	for sex := 0; sex < 2; sex++ {
		f := autoCastLevelFront(t)
		f.Table.Rules = f.Table.Rules.WithWeaponSets().WithPartyTactics()
		a := f.App("weapon sets")
		t.Cleanup(a.StopAudio)
		a.Layout(1024, 720)
		party := f.ChargenParty(ui.ChargenResult{Name: "Archer", Choices: []int{sex, 0, 0}, Stats: []int{34, 30, 30, 27}})
		const bow = 0x8115
		party[0].Carried = []uint16{bow, 0x112, 0x8204}
		party[0].CarriedItems = nil
		if err := a.OpenMission(f.MissionOpenerWith(10, party)); err != nil {
			t.Fatal(err)
		}
		a.Layout(1024, 720)
		mw := f.live
		for range 24 {
			if err := a.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
			dismissSecondMissionDialogue(t, a, mw)
		}
		id := mw.mission.ids[0]
		if err := a.HeadlessSelectEntity(uint32(id)); err != nil {
			t.Fatal(err)
		}
		if err := a.HeadlessKey("inventory"); err != nil {
			t.Fatal(err)
		}
		before, _ := figureDigest(mw.invSubject.Figure)
		masks := mw.invSubject.SlotMask
		click := func(name string) {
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
		if err := a.HeadlessPointer("hover", -1, -1); err != nil {
			t.Fatal(err)
		}
		art := f.characterPaneCorners()
		checkWeaponCorner(t, a, fmt.Sprintf("fighter-%d-closed", sex), art.WeaponsClosed, 4)
		click("toggle")
		mw.stopped = true
		click("hiding")
		click("escort+")
		standing := releaseEntity(t, mw, id).Tactics.Mage
		if p, ok := mw.weaponPanel(uint32(id)); !ok || p.PreserveHiding != 1 || p.EscortDistance != 4 || p.ResolvedDistance != 4 || standing.PreserveHiding != 0 || standing.EscortDistance != 0 {
			t.Fatalf("paused fighter settings %+v, panel available %t", p, ok)
		}
		checkWeaponCorner(t, a, fmt.Sprintf("fighter-%d-hiding", sex), art.WeaponsOpen, 0)
		mw.stopped = false
		mw.tick()
		settings := releaseEntity(t, mw, id).Tactics.Mage
		if settings.PreserveHiding != 1 || settings.EscortDistance != 4 {
			t.Fatal("fighter lost Stay hidden or the guard distance on resume")
		}
		click("weapon+")
		click("mode+")
		click("magic-")
		click("hp+")
		checkWeaponCorner(t, a, fmt.Sprintf("fighter-%d-open", sex), art.WeaponsOpen, 0)
		after, ok := figureDigest(mw.invSubject.Figure)
		want := weaponRule{Mode: 1, Magic: 5, BelowPercent: 25}
		if !ok || before == after || !reflect.DeepEqual(masks, mw.invSubject.SlotMask) || mw.weaponSwap.previous[id].weapon.Code != bow || mw.weaponSwap.rules[id] != want {
			t.Fatalf("sex=%d reserve=%#x choices=%+v portrait changed=%t", sex, mw.weaponSwap.previous[id].weapon.Code, mw.weaponSwap.rules[id], before != after)
		}
		click("second")
		swapFrames(mw, 4)
		if wp, sh := swapHeld(t, mw.world, id); wp != bow || sh != 0 || !mw.weaponSwap.rules[id].UsingReserve {
			t.Fatalf("held %#x/%#x", wp, sh)
		}
		click("first")
		swapFrames(mw, 4)
		if pic, _ := figureDigest(mw.invSubject.Figure); pic != after || mw.weaponSwap.rules[id] != want || releaseEntity(t, mw, id).Tactics.Mage != settings {
			t.Fatal("switch back changed the portrait, equipment settings or fighter tactics")
		}
	}
}

func TestReleaseFighterHidingSAV(t *testing.T) {
	f := autoCastLevelFront(t)
	f.Table.Rules = f.Table.Rules.WithWeaponSets().WithPartyTactics()
	app := autoCastLevelMission(t, f)
	t.Cleanup(app.StopAudio)
	id := uint32(f.live.mission.ids[0])
	if _, ok := f.live.weaponPanel(id); !ok {
		t.Fatal("expected a fighter with a weapon panel")
	}
	f.live.configureTactic(id, 0, 14, 1)
	f.live.configureTactic(id, 0, 16, 1)
	f.live.stopped = false
	f.live.tick()
	cold := autoCastColdLoad(t, exportSave(t, f), f.gameOptionValues(true)[ui.GameOptionAutoCast], f.Table.Rules)
	if got, ok := cold.live.weaponPanel(id); !ok || got.PreserveHiding != 1 || got.EscortDistance != 1 {
		t.Fatal("cold LOAD lost the fighter's Stay hidden setting or guard distance")
	}
}
