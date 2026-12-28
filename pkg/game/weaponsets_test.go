package game

import (
	"encoding/json"
	"image"
	"image/color"
	"testing"

	"againrom/pkg/mapload"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func TestReserveIconIsBehindTheBody(t *testing.T) {
	body := image.NewRGBA(image.Rect(0, 0, 160, 240))
	icon := image.NewRGBA(image.Rect(0, 0, 80, 80))
	red := color.RGBA{R: 255, A: 255}
	gold := color.RGBA{R: 255, G: 190, A: 255}
	body.SetRGBA(121, 29, red)
	for j := 0; j < 68; j++ {
		icon.SetRGBA(5+j, 6+j, gold)
	}
	icon.SetRGBA(6, 6, gold)
	got := backWeapon(body, icon, false)
	if got.RGBAAt(121, 29) != red || got.RGBAAt(122, 28) != gold || got.RGBAAt(65, 85).A != 0 || body.RGBAAt(122, 28).A != 0 {
		t.Fatal("the layer covered the body, leaked below the shoulder or changed the source")
	}
	if got := backWeapon(body, icon, true); got.RGBAAt(118, 34) != gold {
		t.Fatal("female shoulder")
	}
	if backWeapon(body, nil, false) != body {
		t.Fatal("missing icon changed body")
	}
}

func TestWeaponSwapUsesCurrentPackIdentity(t *testing.T) {
	var worn [2][sim.EquipSlots]sim.ItemInstance
	worn[0][0] = shieldWearWeapon(swLongbowCode)
	weapon, shield := shieldWearWeapon(eqSwordCode), shieldWearShield()
	weapon.Price, shield.Price = 55, 62
	w := swapWorld(t, worn, [2][]sim.ItemInstance{{weapon, shield}, nil})
	w.SetRules(w.Rules().WithWeaponSets())
	mw := swapMission(t, w, shieldWearTable(t))
	weapon.Price, shield.Price = 0, 0
	mw.observeWeapons()
	mw.weaponSwap.previous[7] = heldPair{weapon: weapon, shield: shield}
	mw.chooseWeapon(7, ui.WeaponSwitch)
	swapFrames(mw, 4)
	if wp, sh := swapHeld(t, w, 7); wp != eqSwordCode || sh != eqShieldCode {
		t.Fatalf("changed price left weapon=%#x shield=%#x", wp, sh)
	}
}

func TestWeaponPanelCyclesPastDuplicateShields(t *testing.T) {
	var worn [2][sim.EquipSlots]sim.ItemInstance
	worn[0][0], worn[0][1] = shieldWearWeapon(eqSwordCode), shieldWearShield()
	other := shieldWearShield()
	other.Effects[0].Operand = 9
	w := swapWorld(t, worn, [2][]sim.ItemInstance{{shieldWearWeapon(swFlamerCode), shieldWearShield(), other}, nil})
	w.SetRules(w.Rules().WithWeaponSets())
	mw := swapMission(t, w, shieldWearTable(t))
	mw.chooseWeapon(7, ui.WeaponNext)
	for _, want := range []sim.ItemInstance{worn[0][1], other, {}} {
		mw.chooseWeapon(7, ui.ShieldNext)
		if got := mw.weaponSwap.previous[7].shield; !sim.SameUnit(got, want, sim.UnitWorn) {
			t.Fatalf("shield effects %v, want %v", got.Effects, want.Effects)
		}
	}
}

func TestWeaponPanelSelectsTwoSets(t *testing.T) {
	table := shieldWearTable(t)
	var worn [2][sim.EquipSlots]sim.ItemInstance
	worn[0][0] = shieldWearWeapon(eqSwordCode)
	worn[0][1] = shieldWearShield()
	w := swapWorld(t, worn, [2][]sim.ItemInstance{{shieldWearWeapon(swLongbowCode), shieldWearWeapon(swGreatswordCode)}, nil})
	w.SetRules(w.Rules().WithWeaponSets())
	mw := swapMission(t, w, table)
	mw.mission.party[0].ID = "fighter"
	mw.mission.party[1].ID = "companion"
	mw.observeWeapons()
	before := mw.world.Hash()
	mw.chooseWeapon(7, ui.WeaponNext)
	mw.chooseWeapon(7, ui.ShieldNext)
	mw.chooseWeapon(7, ui.WeaponModeNext)
	mw.chooseWeapon(7, ui.WeaponMagicPrev)
	mw.chooseWeapon(7, ui.WeaponHPNext)
	if mw.world.Hash() != before || len(mw.pending) != 0 {
		t.Fatal("a settings edit issued an order")
	}
	r := weaponRule{Mode: 1, Magic: 5, BelowPercent: 25}
	if p := mw.weaponSwap.previous[7]; p.weapon.Code != swLongbowCode || !p.shield.Empty() || mw.weaponSwap.rules[7] != r {
		t.Fatalf("spare=%#x shield=%#x rule=%+v", p.weapon.Code, p.shield.Code, mw.weaponSwap.rules[7])
	}
	if mw.reserveFace(7) == 0 {
		t.Fatal("reserve has no icon")
	}
	mw.chooseWeapon(7, ui.WeaponSwitch)
	swapFrames(mw, 4)
	if wp, sh := swapHeld(t, w, 7); wp != swLongbowCode || sh != 0 || !mw.weaponSwap.rules[7].UsingReserve {
		t.Fatalf("bow=%#x shield=%#x", wp, sh)
	}
	mw.chooseWeapon(7, ui.WeaponReverse)
	if mw.weaponSwap.rules[7].UsingReserve {
		t.Fatal("moving II to I changed the hand")
	}
	carried := []mapload.PartyMember{{ID: "companion"}, {ID: "fighter"}}
	mw.keepWeaponSets(carried)
	if carried[0].WeaponSets != (mapload.WeaponSets{}) || carried[1].WeaponSets.Weapon == 0 {
		t.Fatal("set assigned to wrong party member")
	}
	cold := swapMission(t, w, table)
	cold.mission.party[0].WeaponSets = carried[1].WeaponSets
	cold.restorePartyWeapons()
	cold.observeWeapons()
	if cold.weaponSwap.rules[7] != r || cold.weaponSwap.previous[7].weapon.Code != eqSwordCode || cold.weaponSwap.previous[7].shield.Code != eqShieldCode {
		t.Fatal("party transfer lost the weapon, shield or conditions")
	}
	cold.chooseWeapon(7, ui.WeaponSwitch)
	swapFrames(cold, 4)
	if wp, sh := swapHeld(t, w, 7); wp != eqSwordCode || sh != eqShieldCode {
		t.Fatalf("sword=%#x shield=%#x", wp, sh)
	}
}

func TestWeaponSetRulesSurviveColdSave(t *testing.T) {
	for _, g := range weaponMemoryGames {
		t.Run(g.name, func(t *testing.T) {
			m := g.open(t)
			mw := m.f.live
			mw.world.SetRules(mw.world.Rules().WithWeaponSets())
			swapFrames(mw, 1)
			m.wear(t, mw, m.other)
			r := weaponRule{Mode: 2, Magic: 3, BelowPercent: 50, UsingReserve: true}
			mw.weaponSwap.setRule(m.id, r)
			memory := weaponAutoState{Held: true, Quiet: 4, Threats: [5]uint8{0, 7}}
			mw.weaponSwap.remember(m.id, memory)
			cold := m.reload(t, m.save(t, m.f)).live
			cold.world.SetRules(cold.world.Rules().WithWeaponSets())
			if cold.weaponSwap.rules[m.id] != r || cold.weaponSwap.auto[m.id] != memory || cold.weaponSwap.previous[m.id].weapon.Code != m.held.Code {
				t.Fatalf("cold settings=%+v memory=%+v", cold.weaponSwap.rules[m.id], cold.weaponSwap.auto[m.id])
			}
		})
	}
}

func TestWeaponSetRejectsInvalidMemory(t *testing.T) {
	for _, value := range []string{
		"[{\"Unit\":7,\"Weapon\":259,\"Rule\":{\"BelowPercent\":255}}]",
		"[{\"Unit\":7,\"Weapon\":259,\"Rule\":{\"Magic\":20}}]",
		"[{\"Unit\":7,\"Weapon\":259,\"Memory\":{\"Quiet\":99}}]",
		"[{\"Unit\":7,\"Weapon\":259,\"NextAt\":-1}]",
	} {
		if validateWeaponMemory(&currentActionData{Residue: map[string]json.RawMessage{weaponMemoryKey: json.RawMessage(value)}}) == nil {
			t.Errorf("accepted %s", value)
		}
	}
}
func TestWeaponSetPendingShieldSurvivesReopen(t *testing.T) {
	for _, step := range []bool{false, true} {
		table := shieldWearTable(t)
		var worn [2][sim.EquipSlots]sim.ItemInstance
		worn[0][0] = shieldWearWeapon(swLongbowCode)
		mw := swapMission(t, swapWorld(t, worn, [2][]sim.ItemInstance{{shieldWearWeapon(eqSwordCode), shieldWearShield()}, nil}), table)
		mw.world.SetRules(mw.world.Rules().WithWeaponSets())
		mw.chooseWeapon(7, ui.WeaponNext)
		mw.chooseWeapon(7, ui.ShieldNext)
		mw.chooseWeapon(7, ui.WeaponSwitch)
		if step {
			swapFrames(mw, 1)
		}
		raw := marshalWorld(t, mw.world)
		w := new(sim.World)
		if err := w.UnmarshalBinary(raw); err != nil {
			t.Fatal(err)
		}
		w.SetRules(w.Rules().WithWeaponSets())
		cold := swapMission(t, w, table)
		cold.applyResidue(mw.residue())
		swapFrames(mw, 4)
		swapFrames(cold, 4)
		wp, sh := swapHeld(t, w, 7)
		if wp != eqSwordCode || sh != eqShieldCode || w.Hash() != mw.world.Hash() || cold.weaponSwap.rules[7] != mw.weaponSwap.rules[7] {
			t.Fatalf("save after first step=%t, held %#x/%#x, cold rule %+v, live rule %+v", step, wp, sh, cold.weaponSwap.rules[7], mw.weaponSwap.rules[7])
		}
	}
}

func TestWeaponSetTownSave(t *testing.T) {
	f := coldIdentityTown(t, identityTownSave(t))
	want := mapload.WeaponSets{Rule: weaponRule{Mode: 2, Magic: 5, BelowPercent: 40}, Weapon: 17, Shield: 5, Held: 7}
	f.Carried[0].WeaponSets = want
	cold := coldIdentityTown(t, exportTown(t, f))
	if cold.Carried[0].WeaponSets != want || cold.Carried[1].WeaponSets != (mapload.WeaponSets{}) {
		t.Fatal("town lost fighter settings or transferred them to another actor")
	}
}

func TestWeaponSetsDisabledKeepsStockSwap(t *testing.T) {
	var worn [2][sim.EquipSlots]sim.ItemInstance
	worn[0][0] = shieldWearWeapon(eqSwordCode)
	bow := shieldWearWeapon(swLongbowCode)
	w := swapWorld(t, worn, [2][]sim.ItemInstance{{bow}, nil})
	mw := swapMission(t, w, shieldWearTable(t))
	mw.observeWeapons()
	mw.weaponSwap.previous[7] = heldPair{weapon: bow}
	mw.chooseWeapon(7, ui.WeaponModeNext)
	if _, ok := mw.weaponPanel(7); ok || mw.reserveFace(7) != 0 || len(mw.weaponSwap.rules) != 0 {
		t.Fatal("base game exposed a reserve, settings or controls")
	}
	mw.swapWeapons([]uint32{7})
	swapFrames(mw, 4)
	if wp, _ := swapHeld(t, w, 7); wp != swLongbowCode || mw.reserveFace(7) != 0 {
		t.Fatal("stock swap failed or drew the previous weapon")
	}
}
