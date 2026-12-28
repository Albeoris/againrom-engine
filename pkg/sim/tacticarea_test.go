package sim

import "testing"

func areaBattle(t *testing.T, rule SpellRule, enemies, friends []CellPoint) *castPlanner {
	t.Helper()
	mage := acCaster(1, 2, 8, 50, 1<<rule.ID, rule.ID)
	mage.Owner, mage.ScanRange = SelfSlot, 14
	mage.AttackCharge = 8
	p := &castPlanner{ci: 0, friends: []int{0}}
	actors := []Entity{mage}
	for _, at := range enemies {
		p.foes = append(p.foes, len(actors))
		enemy := spEnt(EntityID(len(actors)+1), at.X, at.Y)
		enemy.Owner = 2
		actors = append(actors, enemy)
	}
	for _, at := range friends {
		p.friends = append(p.friends, len(actors))
		friend := spEnt(EntityID(len(actors)+1), at.X, at.Y)
		friend.Owner = SelfSlot
		actors = append(actors, friend)
	}
	p.w = hlWorld(t, 3, acEnemies(t), []SpellRule{rule}, actors...)
	return p
}

func areaBall() SpellRule {
	return SpellRule{ID: 2, School: 1, MaxRange: 11, Area: true, Damaging: true, DamageMin: 14, DamageMax: 26, Radius: 1, AreaHits: AreaHitsAll, Delivery: 2, EffectSpeed: 384}
}

func TestTacticalAreaCapsEachRollAtRemainingHealth(t *testing.T) {
	r := areaBall()
	p := areaBattle(t, r, []CellPoint{{8, 8}, {8, 7}}, nil)
	p.w.SeatHuman(2)
	p.w.entities[1].HP, p.w.entities[2].HP = 18, 18
	plan, ok := p.planArea(r, 0, 1, MageTactics{}, 2)
	if !ok || plan.score != 3446 || plan.lethal {
		t.Fatalf("14..26 against two targets with 18 HP should average 2 * 224/13, got %+v", plan)
	}
}

func TestTacticalAreaFindsSafeOffCentreAndRespectsMinimum(t *testing.T) {
	r := areaBall()
	p := areaBattle(t, r, []CellPoint{{8, 8}, {8, 7}, {9, 6}}, []CellPoint{{8, 9}})
	before := p.w.Hash()
	plan, ok := p.planArea(r, 0, 1, MageTactics{}, 3)
	if !ok || plan.at.Y != 7 || plan.targets != 3 || plan.score != 60*damageScale {
		t.Fatalf("shifted blast %+v, allowed %t", plan, ok)
	}
	if _, ok := p.planArea(r, 0, 1, MageTactics{}, 4); ok {
		t.Fatal("minimum count bypassed")
	}
	if p.w.Hash() != before {
		t.Fatal("area search changed world")
	}
	w := p.w
	enableBookSpells(t, w, r.ID)
	w.applyCommands([]Command{ConfigureTactic(1, SpellID(r.ID), 4, 3)}, nil)
	if id, _, ok := acsFirst(w); !ok || id != r.ID || !w.bookCasts[0].AtCell || w.bookCasts[0].Y != 7 {
		t.Fatalf("autocast did not order a shifted blast: %+v", w.bookCasts)
	}
}

func TestTacticalAreaProtectsMovingAlliesWithLeadOff(t *testing.T) {
	r := areaBall()
	p := areaBattle(t, r, []CellPoint{{7, 7}, {9, 9}}, []CellPoint{{8, 5}})
	plan, ok := p.planArea(r, 0, 1, MageTactics{Lead: 1}, 2)
	if !ok || plan.targets != 2 {
		t.Fatalf("static ally out of reach, %+v", plan)
	}
	p.w.routes[3] = []cell{{8, 6}, {8, 7}}
	p.area = areaSearch{}
	if _, ok := p.planArea(r, 0, 1, MageTactics{Lead: 1}, 2); ok {
		t.Fatal("ally marching into the blast was ignored")
	}
}

func TestTacticalAreaChecksNewOccupantAtRelease(t *testing.T) {
	r := areaBall()
	p := areaBattle(t, r, []CellPoint{{7, 7}, {9, 9}}, []CellPoint{{8, 5}})
	w := p.w
	enableBookSpells(t, w, r.ID)
	if _, _, ok := acsFirst(w); !ok {
		t.Fatal("expected an admitted cast")
	}
	cast := w.bookCasts[0]
	at := CellPoint{cast.X, cast.Y}
	if !w.safeAreaRelease(0, r, 0, at) {
		t.Fatal("unoccupied blast was vetoed")
	}
	w.entities[3].Y = 8
	if w.safeAreaRelease(0, r, 0, at) {
		t.Fatal("missed ally entering the blast during charge")
	}
	w.entities[0].Tactics.Mage.Safety = 1
	w.entities[3].Protection[0] = 75
	if !w.safeAreaRelease(0, r, 0, at) {
		t.Fatal("releasing caster counted its own charge twice")
	}
}

func TestTacticalAreaWeighsOnlyOverlappingPoison(t *testing.T) {
	r := areaBall()
	p := areaBattle(t, r, []CellPoint{{7, 7}, {9, 9}}, nil)
	w := p.w
	mist := SpellRule{ID: 8, School: 2, Area: true, Distribution: distributionDiamond, AreaDuration: 8, Radius: 2, EffectKind: EffectHealth, EffectMode: EffectContinuous, EffectMagnitude: -3, SpellDuration: 3}
	w.spells = append(w.spells, mist)
	w.effects = []cellEffect{{Key: cellKey(7, 7), Spell: 8, Mode: areaModeCloud, Remaining: 128, Cells: []uint16{cellKey(7, 7), cellKey(6, 7)}}}
	with, ok := p.planArea(r, 0, 1, MageTactics{}, 2)
	without, other := p.planArea(r, 0, 1, MageTactics{Combos: 1}, 2)
	if !ok || !other || with.score >= without.score || without.score != 40*damageScale || with.score < 10*damageScale {
		t.Fatalf("poison overlap with %+v, without %+v", with, without)
	}
	w.effects[0].Remaining = 1
	ending, ok := p.planArea(r, 0, 1, MageTactics{}, 2)
	if !ok || ending.score != without.score {
		t.Fatal("already expired poison was counted")
	}
	w.entities[1].TokenSize = 2
	p.pending = []plannedImpact{{rule: mist, cells: []uint16{cellKey(7, 7)}}}
	if p.overlapCost(r, 0, []uint16{cellKey(8, 8)}, 1, CellPoint{7, 7}, 0) != 0 {
		t.Fatal("pending poison on a different foot would survive the blast")
	}
	if p.overlapCost(r, 0, []uint16{cellKey(7, 7)}, 1, CellPoint{7, 7}, 0) == 0 {
		t.Fatal("pending poison on the blast cell was ignored")
	}
}

func TestTacticalAreaStormUsesEnvelopeWithoutDraw(t *testing.T) {
	r := SpellRule{ID: 21, School: 4, MaxRange: 10, Area: true, Damaging: true, DamageMin: 14, DamageMax: 26, Radius: 4, Distribution: distributionStaged}
	p := areaBattle(t, r, []CellPoint{{10, 10}}, nil)
	p.w.bounds = Bounds{Width: 32, Height: 32}
	p.w.grid = make([]byte, 32*32)
	before := p.w.Hash()
	plan, ok := p.planArea(r, 0, 1, MageTactics{}, 0)
	if !ok || plan.score <= 0 || plan.lethal || p.w.Hash() != before {
		t.Fatalf("storm changed RNG or failed, %+v", plan)
	}
}

func TestTacticalAreaFireWallPreservesMoreValuablePoison(t *testing.T) {
	fire := SpellRule{ID: 3, School: 1, MaxRange: 7, Area: true, Damaging: true, DamageMin: 2, DamageMax: 6, Radius: 2, AreaDuration: 15, AreaHits: AreaHitsAll, Distribution: distributionWall}
	mist := SpellRule{ID: 8, School: 2, MaxRange: 7, Area: true, Distribution: distributionDiamond, AreaDuration: 8, Radius: 2, EffectKind: EffectHealth, EffectMode: EffectContinuous, EffectMagnitude: -4, SpellDuration: 3}
	p := areaBattle(t, fire, []CellPoint{{7, 8}}, nil)
	w := p.w
	w.spells = append(w.spells, mist)
	w.effects = []cellEffect{{Key: cellKey(7, 8), Spell: 8, Mode: areaModeCloud, Remaining: 128, Cells: []uint16{cellKey(7, 8)}}}
	if plan, ok := p.planArea(fire, 0, 1, MageTactics{}, 1); ok {
		t.Fatalf("fire would waste a useful poison field: %+v", plan)
	}
	if _, ok := p.planArea(fire, 0, 1, MageTactics{Combos: 1}, 1); !ok {
		t.Fatal("manual override did not allow the fire wall")
	}
	w.effects[0].Spell = fire.ID
	if _, ok := p.planArea(mist, 0, 1, MageTactics{Combos: 1}, 1); ok {
		t.Fatal("poison cannot displace fire, even with the override")
	}
}

func TestTacticalAreaRiskIsPerAllyAndCumulative(t *testing.T) {
	r := areaBall()
	enemies := []CellPoint{{7, 7}, {7, 8}, {7, 9}, {8, 7}, {8, 9}, {9, 7}, {9, 8}, {9, 9}}
	for _, tc := range []struct {
		gate             uint8
		hp               int32
		resist           int32
		another, allowed bool
	}{
		{0, 100, 75, false, true},
		{0, 100, 75, true, false},
		{0, 100, 0, false, false},
		{0, 70, 75, false, true},
		{1, 70, 75, false, false},
		{0, 62, 90, false, false},
	} {
		p := areaBattle(t, r, enemies, []CellPoint{{8, 8}})
		ally := &p.w.entities[9]
		ally.HP, ally.Protection[0] = tc.hp, tc.resist
		settings := MageTactics{Safety: 1, Gate: tc.gate}.WithSpell(SpellTactics{})
		if tc.another {
			p.pending = append(p.pending, plannedImpact{rule: r, cells: []uint16{cellKey(8, 8)}})
		}
		if _, ok := p.planArea(r, 0, 1, settings, 8); ok != tc.allowed {
			t.Fatalf("risk %+v allowed=%t", tc, ok)
		}
	}
}

func TestTacticalAreaChecksExistingDangerAtRelease(t *testing.T) {
	ball := areaBall()
	fire := SpellRule{ID: 3, School: 1, Area: true, Damaging: true, DamageMin: 6, DamageMax: 24, Radius: 2, AreaDuration: 15, AreaHits: AreaHitsAll, Distribution: distributionWall}
	w := areaBattle(t, ball, []CellPoint{{7, 7}}, []CellPoint{{8, 8}}).w
	w.spells = append(w.spells, fire)
	w.entities[0].Tactics.Mage.Safety = 1
	w.entities[2].Protection[0] = 75
	allowed := func() bool {
		return w.safeAreaRelease(0, ball, 0, CellPoint{8, 8})
	}
	if !allowed() {
		t.Fatal("one resisted blast is within the ally's risk limit")
	}
	w.effects = []cellEffect{{Key: cellKey(8, 8), Spell: fire.ID, Mode: areaModeCloud, Remaining: 64, Cells: []uint16{cellKey(8, 8)}}}
	if allowed() {
		t.Error("ally is still taking fire damage")
	}
	w.effects[0].Remaining = 0
	if !allowed() {
		t.Error("expired fire cannot hit the ally")
	}
	w.deliveries = []spellDelivery{{Caster: w.entities[1].ID, HasCaster: true, AtCell: true, X: 8, Y: 7, Rule: ball, Remaining: 1}}
	if allowed() {
		t.Error("visible enemy fireball is about to hit the ally")
	}
	w.deliveries[0].X = 5
	if !allowed() {
		t.Error("distant fireball cannot hit the ally")
	}
}

func TestTacticalAreaLeadsVisibleStrideWithoutReadingOrders(t *testing.T) {
	r := areaBall()
	p := areaBattle(t, r, []CellPoint{{8, 6}}, nil)
	v := &p.w.entities[1]
	v.Transit, v.TransitTotal, v.Facing = 6, 8, 128
	v.Stride = NativeStride{Present: true, FromX: 8, FromY: 6, ToX: 8, ToY: 7, Direction: 4, StepY: 32, Rate: 32}
	plan, ok := p.planArea(r, 0, 1, MageTactics{}, 0)
	if !ok || plan.at.Y < 8 {
		t.Fatalf("lead %+v", plan)
	}
	v.HasTarget, v.TargetX, v.TargetY = true, 0, 1
	p.area = areaSearch{}
	again, ok := p.planArea(r, 0, 1, MageTactics{}, 0)
	if !ok || plan != again {
		t.Fatalf("secret destination changed aim %+v", again)
	}
	current, ok := p.planArea(r, 0, 1, MageTactics{Lead: 1}, 0)
	if !ok || current.at.Y != 6 {
		t.Fatalf("no lead %+v", current)
	}
}

func TestTacticalAreaWallAccountsForEscapeAndFlight(t *testing.T) {
	r := SpellRule{ID: 19, Area: true, Distribution: distributionWall, Radius: 2, AreaDuration: 6, MaxRange: 8}
	for _, tc := range []struct{ air, ally, allowed bool }{
		{false, false, true}, {true, false, false}, {false, true, false},
	} {
		var allies []CellPoint
		if tc.ally {
			allies = []CellPoint{{10, 8}}
		}
		p := areaBattle(t, r, []CellPoint{{8, 8}, {9, 8}}, allies)
		for y := 0; y < 16; y++ {
			if y != 8 {
				for x := 0; x < 16; x++ {
					p.w.grid[y*16+x] |= blockGround
				}
			}
		}
		if tc.air {
			p.w.entities[1].Domain = DomainAir
		}
		plan, ok := p.planArea(r, 0, 1, MageTactics{}, 2)
		if ok != tc.allowed || ok && (plan.targets != 2 || plan.at.X >= 8) {
			t.Fatalf("wall %+v plan %+v ok=%t", tc, plan, ok)
		}
		if !tc.air && p.w.safeAreaRelease(0, r, 0, CellPoint{5, 8}) == tc.ally {
			t.Fatalf("wall release did not account for the ally: %+v", tc)
		}
	}
}

func TestTacticalWallHoldsThePass(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, tc := range []struct {
			name                                                            string
			swarm, open, retreat, ally, override, archer, minimum, reserved bool
			want                                                            bool
		}{
			{name: "walk", want: true},
			{name: "attack move", swarm: true, want: true},
			{name: "open ground", open: true},
			{name: "retreat", retreat: true},
			{name: "ally across", ally: true},
			{name: "manual priority", override: true},
			{name: "archer", archer: true},
			{name: "minimum", minimum: true},
			{name: "reserve", reserved: true},
		} {
			t.Run(tc.name, func(t *testing.T) {
				r := SpellRule{ID: 19, Area: true, Distribution: distributionWall, Radius: 2, AreaDuration: 6, MaxRange: 8, ManaCost: 15}
				var friends []CellPoint
				if tc.ally {
					friends = []CellPoint{{11, 8}}
				}
				p := areaBattle(t, r, []CellPoint{{9, 8}}, friends)
				w := inGame(t, p.w, second)
				w.SeatHuman(SelfSlot)
				w.SeatHuman(2)
				c := &w.entities[0]
				c.Speed, c.Humanoid = 10, true
				w.entities[1].Reach = 1
				if tc.archer {
					w.entities[1].Reach = 4
				}
				if !tc.open {
					for y := 0; y < 16; y++ {
						if y != 8 && y != 9 {
							for x := 5; x <= 7; x++ {
								w.grid[y*16+x] |= blockGround
							}
						}
					}
				}
				enableBookSpells(t, w, r.ID)
				s := &c.Tactics.Spells[r.ID-1]
				s.Priority = 1
				if tc.override {
					s.Priority = 0
					c.AutoSpells[r.ID-1].Priority = 8
				}
				if tc.minimum {
					s.MinTargets = 2
				}
				if tc.reserved {
					c.AutoSpells[r.ID-1].Reserve = uint16(c.Mana)
				}
				order := MoveTo(1, CellPoint{13, 8})
				if tc.swarm {
					order = GroupSwarmTo(1, CellPoint{13, 8}, 1)
				}
				if tc.retreat {
					order = MoveTo(1, CellPoint{0, 8})
				}
				Step(w, []Command{order})
				for range 64 {
					Step(w, nil)
					if tc.retreat && c.X == 0 {
						return
					}
					if len(w.effects) > 0 {
						break
					}
				}
				if (len(w.effects) > 0) != tc.want {
					t.Fatalf("wall wanted %t, mage at %d,%d, history %+v", tc.want, c.X, c.Y, c.CastHistory)
				}
				if tc.want {
					if c.X >= 8 || c.HasTarget && (c.TargetX != c.X || c.TargetY != c.Y) || w.savedRoute(w.savedGroupFor(c.ID)) != orderStandGround || w.effects[0].Spell != r.ID {
						t.Fatalf("failed to hold the near side at (%d,%d), moving %t", c.X, c.Y, c.HasTarget)
					}
					if w.safeAreaRelease(0, r, 0, CellPoint{5, 8}) {
						t.Fatal("second wall across a sealed pass")
					}
				}
			})
		}
	})
}

func TestTacticalWallFindsABendAndRechecksThePass(t *testing.T) {
	r := SpellRule{ID: 19, Area: true, Distribution: distributionWall, Radius: 2, AreaDuration: 6, MaxRange: 8}
	p := areaBattle(t, r, []CellPoint{{8, 8}, {9, 8}}, nil)
	w := p.w
	for y := 0; y < 16; y++ {
		for x := 4; x <= 6; x++ {
			if y != 5 {
				w.grid[y*16+x] |= blockGround
			}
		}
	}
	plan, ok := p.planArea(r, 0, 1, MageTactics{}, 2)
	if !ok || !plan.barrier || plan.at.Y == 8 {
		t.Fatalf("missed the narrow bend: %+v", plan)
	}
	w.entities[0].Tactics.Spells[r.ID-1].MinTargets = 2
	if !w.safeAreaRelease(0, r, 0, plan.at) {
		t.Fatal("lost the pass before release")
	}
	w.entities[2].TokenSize = 2
	if w.safeAreaRelease(0, r, 0, plan.at) {
		t.Fatal("counted an enemy too large to enter the gap")
	}
	w.entities[2].TokenSize = 1
	w.moveScriptedUnit(2, 3, 8, nil)
	if w.safeAreaRelease(0, r, 0, plan.at) {
		t.Fatal("counted an enemy already on the caster's side")
	}
}
