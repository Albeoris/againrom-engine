package game

import (
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/base"
	"againrom/pkg/data"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// A melee hero's attack click on a hostile flier is refused; a bow hero's is held.
func TestReleaseMeleeHeroIsRefusedAFlierAndABowHeroIsNot(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f := releaseFront(t)
	shapes, materials, weapons := missionTableWeapons(f.Table)
	bow, err := resolveWeaponForSlot(false, false, shapes, materials, weapons, data.SkillShoot)
	if err != nil || bow.Range < 2 {
		t.Fatalf("no bow for the shoot slot: %v %+v", err, bow)
	}
	const mission = 20
	for _, tc := range []struct {
		name   string
		weapon *data.Weapon
		dist   int32
		hold   bool
	}{
		{"melee", f.StartWeapon.Value(), 1, false},
		{"bow", bow, 3, true},
	} {
		f.Options = OptionsStore{}
		f.SetDeterministicFrames(true)
		party := MissionPartyAs(false, tc.weapon, f.Bodies, f.Table)
		app := f.App("flier veto " + tc.name)
		t.Cleanup(app.StopAudio)
		app.Layout(1024, 768)
		if err := app.OpenMission(f.MissionOpenerWith(mission, party)); err != nil {
			t.Fatal(err)
		}
		live := f.live
		for k := 0; k < 16 && live.mission.open; k++ {
			if err := app.HeadlessKey("enter"); err != nil {
				t.Fatal(err)
			}
		}
		heroID := live.mission.ids[0]
		hero, _ := live.entity(heroID)
		if tc.hold != (hero.Reach > 1) {
			t.Fatalf("%s hero reach is %d", tc.name, hero.Reach)
		}
		flier := clickHostileFlier(t, app, live, tc.name, mission, tc.dist, 0)
		held, hurt := false, false
		for tick := 0; tick < 240; tick++ {
			live.tick()
			h, _ := live.entity(heroID)
			if h.HasAttackTarget && h.AttackTarget == flier.ID {
				held = true
			}
			if fl, ok := live.entity(flier.ID); !ok || fl.HP < flier.HP {
				hurt = true
			}
		}
		if held != tc.hold {
			t.Errorf("%s hero held the order on flier %d = %v, want %v", tc.name, flier.ID, held, tc.hold)
		}
		if !tc.hold && hurt {
			t.Errorf("melee hero hurt flier %d", flier.ID)
		}
		t.Logf("%s hero %d reach %d: order held %v, flier %d hurt %v", tc.name, heroID, hero.Reach, held, flier.ID, hurt)
	}
}

func clickHostileFlier(t *testing.T, app *ui.App, live *mapWorld, name string, mission int, dist int32, mapUnit uint16) sim.Entity {
	t.Helper()
	heroID := live.mission.ids[0]
	hero, _ := live.entity(heroID)
	rel := live.world.Relations()
	var flier sim.Entity
	for _, e := range live.world.Entities() {
		if flier.ID != 0 {
			break
		}
		if mapUnit != 0 && e.MapUnitID != mapUnit || !e.Alive() || e.OffMap || e.Domain != sim.DomainAir || !rel.Hostile(e.Owner, hero.Owner) {
			continue
		}
		for k := 0; k < 200; k++ {
			if err := live.world.HeadlessPlace(heroID, e.X+dist, e.Y); err != nil {
				t.Fatal(err)
			}
			if h, _ := live.entity(heroID); h.X == e.X+dist && h.Y == e.Y {
				flier = e
				break
			}
		}
	}
	if flier.ID == 0 {
		t.Fatalf("mission %d: no hostile flier with a free cell %d east", mission, dist)
	}
	live.push()
	hero, _ = live.entity(heroID)
	inspectionCentre(live, int(hero.X), int(hero.Y))
	if err := app.HeadlessSelectEntity(uint32(heroID)); err != nil {
		t.Fatal(err)
	}
	if err := app.HeadlessKey("attack"); err != nil {
		t.Fatal(err)
	}
	x, y, err := app.HeadlessEntityPoint(uint32(flier.ID))
	if err != nil {
		t.Fatal(err)
	}
	pursuitAppClick(t, app, x, y)
	if len(live.pending) != 1 || live.pending[0].Kind != sim.KindAttack || sim.EntityID(uint32(live.pending[0].X)) != flier.ID {
		t.Fatalf("%s: the click queued %+v, want one attack order", name, live.pending)
	}
	return flier
}

func TestReleaseAttackOnADragonDrawsTheReserveBow(t *testing.T) {
	f := autoCastLevelFront(t)
	f.Table.Rules = f.Table.Rules.WithWeaponSets()
	scene := map[base.Game]struct {
		mission int
		dragon  uint16
	}{
		base.GameROM1: {131, 197},
		base.GameROM2: {41, 131},
	}[f.Archives.Game()]
	party := f.ChargenParty(ui.ChargenResult{Name: "Knight", Choices: []int{0, 0, 0}, Stats: []int{34, 30, 30, 27}})
	const bow = 0x8115
	party[0].Carried = []uint16{bow}
	party[0].CarriedItems = nil
	app := f.App("reserve bow")
	t.Cleanup(app.StopAudio)
	app.Layout(1024, 768)
	if err := app.OpenMission(f.MissionOpenerWith(scene.mission, party)); err != nil {
		t.Fatal(err)
	}
	live := f.live
	for range 24 {
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
		dismissSecondMissionDialogue(t, app, live)
	}
	id := live.mission.ids[0]
	live.chooseWeapon(uint32(id), ui.WeaponNext)
	live.chooseWeapon(uint32(id), ui.WeaponModeNext)
	hero, _ := live.entity(id)
	weapon, _ := swapHeld(t, live.world, id)
	if hero.Reach > 1 || weapon == 0 || live.weaponSwap.previous[id].weapon.Code != bow || live.weaponSwap.rules[id].Mode != 1 {
		t.Fatalf("hero reach %d, weapons %#x/%#x", hero.Reach, weapon, live.weaponSwap.previous[id].weapon.Code)
	}
	dragon := clickHostileFlier(t, app, live, "knight", scene.mission, 3, scene.dragon)
	engaged := false
	for tick := 1; tick <= 240; tick++ {
		live.tick()
		h, _ := live.entity(id)
		wp, _ := swapHeld(t, live.world, id)
		if !h.HasAttackTarget || h.AttackTarget != dragon.ID || wp != bow {
			if tick >= 8 && !engaged {
				t.Fatalf("mission %d, step %d: weapon %#x, expected bow against dragon %d, target %d", scene.mission, tick, wp, dragon.ID, h.AttackTarget)
			}
			continue
		}
		engaged = true
		arrow, _, _ := live.classShot(h.Class)
		for _, shot := range live.world.SavedProjectiles().Items {
			if arrow > 0 && shot.Picture == int32(arrow) && shot.ActionTarget == sim.ProjectileTargetKey(dragon) {
				t.Logf("mission %d, step %d: weapon %#x, arrow %d at dragon %d", scene.mission, tick, wp, arrow, dragon.MapUnitID)
				return
			}
		}
		if d, ok := live.entity(dragon.ID); ok && d.HP < dragon.HP {
			t.Logf("mission %d, step %d: weapon %#x, dragon %d hp %d", scene.mission, tick, wp, dragon.MapUnitID, d.HP)
			return
		}
	}
	t.Fatal("no arrow fired at the dragon")
}
