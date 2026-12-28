package game

import (
	"testing"

	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

func automaticWeaponMission(t *testing.T, hp int32, active sim.ItemInstance, spare heldPair) *mapWorld {
	t.Helper()
	return weaponOpponentMission(t, hp, active, spare, sim.DomainGround)
}

func weaponOpponentMission(t *testing.T, hp int32, active sim.ItemInstance, spare heldPair, domain sim.Domain) *mapWorld {
	t.Helper()
	units := []sim.Entity{
		{ID: 7, Owner: sim.SelfSlot, Humanoid: true, X: 3, Y: 3, HP: hp, MaxHP: 100, ScanRange: 10, Reach: 1},
		{ID: 8, Owner: sim.SelfSlot, X: 5, Y: 5, HP: 100, MaxHP: 100},
		{ID: 9, Owner: 2, Domain: domain, X: 8, Y: 3, HP: 100, MaxHP: 100},
	}
	stock := sim.Stock{ID: 7, ItemInstances: []sim.ItemInstance{spare.weapon}}
	if !spare.shield.Empty() {
		stock.ItemInstances = append(stock.ItemInstances, spare.shield)
	}
	stock.EquippedItems[0] = active
	rel := fameRelations(t, [3]uint32{1, 2, 1}, [3]uint32{2, 1, 1})
	w, err := sim.NewStockedWorld(1, sim.Bounds{Width: worldFixtureW, Height: worldFixtureH}, sim.ModeCanonical, sim.Terrain{}, units, nil, rel, nil, []sim.Stock{stock})
	if err != nil {
		t.Fatal(err)
	}
	w.SetRules(w.Rules().WithWeaponSets())
	mw := swapMission(t, w, shieldWearTable(t))
	mw.observeWeapons()
	mw.weaponSwap.previous[7] = spare
	return mw
}

func TestWeaponAutoUsesTheSwapAndKeepsTheOrder(t *testing.T) {
	mw := automaticWeaponMission(t, 100, shieldWearWeapon(eqSwordCode), heldPair{weapon: shieldWearWeapon(swLongbowCode)})
	mw.weaponSwap.setRule(7, weaponRule{Mode: 1})
	mw.pending = append(mw.pending, sim.Attack(7, 9))
	mw.planWeaponOrders(false)
	if len(mw.weaponSwap.plans) != 0 || len(mw.pending) != 1 {
		t.Fatal("automatic swap preempted the player's order")
	}
	swapFrames(mw, 1)
	for range 16 {
		if member, _ := mw.world.Entity(7); !member.PendingOrder.Stored {
			break
		}
		if weapon, _ := swapHeld(t, mw.world, 7); weapon != eqSwordCode {
			t.Fatal("automatic equip cut ahead of a stored attack")
		}
		swapFrames(mw, 1)
	}
	swapFrames(mw, 1)
	e, _ := mw.world.Entity(7)
	if weapon, _ := swapHeld(t, mw.world, 7); weapon != swLongbowCode || !e.HasAttackTarget || e.AttackTarget != 9 || !mw.weaponSwap.rules[7].UsingReserve {
		t.Fatalf("ranged choice weapon=%#x target=%d active=%t rule=%+v phase=%d transit=%d movement=%t pending=%+v memory=%+v", weapon, e.AttackTarget, e.HasAttackTarget, mw.weaponSwap.rules[7], e.AttackPhase, e.Transit, e.HasTarget, e.PendingOrder, mw.weaponSwap.auto[7])
	}
}

func TestWeaponAutoHandChecksBeforeDispatch(t *testing.T) {
	for _, invalid := range []string{"shield", "missing", "health", "mana", "body", "queued", "stopped", "on_weapon"} {
		t.Run(invalid, func(t *testing.T) {
			held := shieldWearWeapon(swLongbowCode)
			spare := heldPair{weapon: shieldWearWeapon(eqSwordCode), shield: shieldWearShield()}
			switch invalid {
			case "shield":
				spare.weapon = shieldWearWeapon(swGreatswordCode)
			case "health":
				held.Effects = []sim.ItemEffect{{Kind: 7, Operand: 45}}
			case "mana":
				spare.shield.Effects = []sim.ItemEffect{{Kind: 10, Operand: 4}}
			case "body":
				spare.weapon.Effects = []sim.ItemEffect{{Kind: 2, Operand: 1}}
			}
			mw := automaticWeaponMission(t, 20, held, spare)
			mw.weaponSwap.setRule(7, weaponRule{Mode: 2, BelowPercent: 50})
			switch invalid {
			case "missing":
				spare.shield.Effects = nil
				mw.weaponSwap.previous[7] = spare
			case "queued":
				mw.pending = append(mw.pending, sim.MoveTo(7, sim.CellPoint{X: 5, Y: 7}))
			case "stopped":
				mw.stopped = true
			case "on_weapon":
				mw.world.SetRules(mw.world.Rules().WithDecision(rules.Weapon, rules.Decision{
					Mod: "custom",
					Decide: func(rules.Event, bool) int64 {
						return 0
					},
				}))
				if _, ok := mw.weaponPanel(7); ok {
					t.Fatal("the fighter panel offered a second set of controls for a scripted weapon choice")
				}
			}
			mw.planWeaponOrders(false)
			if len(mw.weaponSwap.plans) != 0 {
				t.Fatal("invalid automatic swap reached the first hand")
			}
		})
	}
}

func TestWeaponAutoEmergencyAndPausedOverride(t *testing.T) {
	mw := automaticWeaponMission(t, 100, shieldWearWeapon(swLongbowCode), heldPair{weapon: shieldWearWeapon(eqSwordCode), shield: shieldWearShield()})
	mw.weaponSwap.setRule(7, weaponRule{Mode: 2, Magic: 5})
	mw.noteWeaponThreats(sim.Report{SpellThreats: []sim.SpellImpact{{Target: 7, School: 4}}})
	swapFrames(mw, 4)
	if wp, sh := swapHeld(t, mw.world, 7); wp != eqSwordCode || sh != eqShieldCode {
		t.Fatalf("missing second set after hostile spell, held %#x/%#x", wp, sh)
	}
	mw.stopped = true
	mw.swapWeapons([]uint32{7})
	swapFrames(mw, 4)
	if wp, _ := swapHeld(t, mw.world, 7); wp != eqSwordCode || len(mw.pending) != 1 {
		t.Fatalf("paused W weapon=%#x queue=%d", wp, len(mw.pending))
	}
	mw.stopped = false
	swapFrames(mw, 15)
	if wp, sh := swapHeld(t, mw.world, 7); wp != swLongbowCode || sh != 0 || !mw.weaponSwap.auto[7].Held {
		t.Fatalf("manual override weapon=%#x shield=%#x state=%+v", wp, sh, mw.weaponSwap.auto[7])
	}
}

func TestWeaponAutoOpensAnOrderedAirAttack(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mode   uint8
		expect bool
	}{
		{"distance", 1, true},
		{"prefer main", 2, true},
		{"manual", 0, false},
		{"held", 1, false},
		{"next fight", 1, true},
		{"repeat", 1, true},
		{"ignored", 1, false},
		{"superseded", 1, false},
		{"after equip", 1, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mw := weaponOpponentMission(t, 100, shieldWearWeapon(eqSwordCode), heldPair{weapon: shieldWearWeapon(swLongbowCode)}, sim.DomainAir)
			mw.weaponSwap.setRule(7, weaponRule{Mode: tc.mode})
			mw.attackOrCast(7, 9, 0, 0, 0, false)
			move := sim.MoveTo(7, sim.CellPoint{X: 3, Y: 7})
			switch tc.name {
			case "held":
				mw.holdWeaponChoice(7)
			case "next fight":
				mw.weaponSwap.remember(7, weaponAutoState{Held: true})
			case "repeat":
				mw.attackOrCast(7, 9, 0, 0, 0, false)
			case "ignored":
				mw.pendingIgnored = []bool{true}
			case "superseded":
				mw.pending = append(mw.pending, move)
			}
			mw.tick()
			if tc.name == "after equip" {
				mw.pending = append(mw.pending, move)
			}
			mw.tick()
			e, _ := mw.world.Entity(7)
			wp, _ := swapHeld(t, mw.world, 7)
			if (wp == swLongbowCode) != tc.expect || mw.weaponSwap.rules[7].UsingReserve != tc.expect {
				t.Fatalf("weapon %#x, reserve %t", wp, mw.weaponSwap.rules[7].UsingReserve)
			}
			if tc.name == "after equip" || tc.name == "superseded" {
				if e.HasAttackTarget || !e.HasTarget || e.TargetY != move.Y {
					t.Fatal("air attack displaced the new move")
				}
			} else if tc.expect && (!e.HasAttackTarget || e.AttackTarget != 9) {
				t.Fatalf("lost target after equipping the bow, reach %d", e.Reach)
			}
		})
	}
}

func TestWeaponAutoAirAttackLockstep(t *testing.T) {
	slots := []uint32{sim.SelfSlot, 2}
	bus := NewLoopbackTransport(slots)
	peer := func(slot uint32) *mapWorld {
		mw := weaponOpponentMission(t, 100, shieldWearWeapon(eqSwordCode), heldPair{weapon: shieldWearWeapon(swLongbowCode)}, sim.DomainAir)
		mw.world.SeatHuman(sim.SelfSlot)
		mw.world.SeatHuman(2)
		if err := mw.attachLockstep(slot, bus.Endpoint(slot)); err != nil {
			t.Fatal(err)
		}
		return mw
	}
	a, b := peer(sim.SelfSlot), peer(2)
	a.weaponSwap.setRule(7, weaponRule{Mode: 1})
	a.attackOrCast(7, 9, 0, 0, 0, false)
	for range 12 {
		lockstepAdvancePair(t, a, b, 1)
		if a.world.Hash() != b.world.Hash() {
			t.Fatal("peers diverged")
		}
		h, _ := a.world.Entity(7)
		if wp, _ := swapHeld(t, a.world, 7); wp == swLongbowCode && h.HasAttackTarget && h.AttackTarget == 9 {
			return
		}
	}
	t.Fatal("attack did not reach both peers")
}
