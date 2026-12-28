package game

import (
	"testing"

	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func automaticSpellMission(t *testing.T, extra ...uint16) (*FrontEnd, *ui.App, sim.EntityID) {
	t.Helper()
	f := releaseFront(t)
	f.Table.Rules = f.Table.Rules.WithPartyTactics()
	f.SetDeterministicFrames(true)
	f.Options = OptionsStore{}
	app := f.App("automatic spell")
	t.Cleanup(app.StopAudio)
	app.Layout(1024, 768)
	party := MissionPartyAs(true, f.StartWeapon.Value(), f.Bodies, f.Table)
	party[0].KnownSpells |= 1 << 1
	for _, id := range extra {
		party[0].KnownSpells |= 1 << id
	}
	n := f.NewGameMission()
	if err := app.OpenMission(f.MissionOpenerWith(n, party)); err != nil {
		t.Fatal(err)
	}
	live := f.live
	for i := 0; i < 16 && app.HeadlessNoticeOpen(); i++ {
		if err := app.HeadlessKey("enter"); err != nil {
			t.Fatal(err)
		}
	}
	return f, app, live.mission.ids[0]
}

// A right click on a book cell sets a mage to cast by himself, and he still
// does in the next mission (R2-ENGINE-2995). Both games.
func TestReleaseAnAutomaticSpellStaysForTheNextMission(t *testing.T) {
	const fireArrow = 1
	f, app, hero := automaticSpellMission(t)
	live := f.live
	n := f.NewGameMission()
	spellbookShow(t, app, live, hero)
	pausedAutocastRightClick(t, app, fireArrow)
	live.stopped = false
	for range 4 {
		if err := attackMoveStep(app); err != nil {
			t.Fatal(err)
		}
	}
	if e, _ := live.entity(hero); e.AutoSpell != fireArrow {
		t.Fatalf("the right click set spell %d, want %d", e.AutoSpell, fireArrow)
	}
	state := live.mission.state
	if next, message := f.FinishMission(n, state.Party, live.world, state.Start.IDs); next < 0 {
		t.Fatal("mission return refused:", message)
	}
	carried := f.NextParty()
	if len(carried) == 0 || carried[0].AutoSpell != fireArrow {
		t.Fatalf("the town party lost the spell: %+v", carried)
	}
	if err := app.OpenMission(f.MissionOpenerWith(n, carried)); err != nil {
		t.Fatal(err)
	}
	if e, _ := f.live.entity(f.live.mission.ids[0]); e.AutoSpell != fireArrow || e.Owner != sim.SelfSlot {
		t.Fatalf("the next mission opened with spell %d for player %d, want %d", e.AutoSpell, e.Owner, fireArrow)
	}

	// A save may hold a spell no unit casts by itself: the mark goes, with words.
	for _, r := range f.live.world.Spells() {
		if sim.CastsUnbidden(r) {
			continue
		}
		carried[0].AutoSpell = r.ID
		carried[0].AutoSpells = sim.AutoSpellSettings{}
		if err := app.OpenMission(f.MissionOpenerWith(n, carried)); err != nil {
			t.Fatal(err)
		}
		e, _ := f.live.entity(f.live.mission.ids[0])
		if got := f.live.autocastShown(e).AutoSpell; got != 0 || len(f.live.view.MessageLines()) == 0 {
			t.Errorf("spell %d stands as %d with messages %v", r.ID, got, f.live.view.MessageLines())
		}
	}
}

func automaticSpellPair(t *testing.T, speed int32) (*FrontEnd, sim.EntityID, sim.EntityID) {
	t.Helper()
	f, _, ally := automaticSpellMission(t)
	live := f.live
	w := live.world
	at := releaseEntity(t, live, ally)
	hero, err := w.CheatSummon(sim.Entity{Owner: at.Owner, HP: 200, MaxHP: 200, TokenSize: 1, Mana: 300, MaxMana: 300, Speed: speed, ScanRange: 10, Mind: 40, Humanoid: true}, nil, [sim.EquipSlots]sim.ItemInstance{}, at.X+3, at.Y)
	if err != nil {
		t.Fatal(err)
	}
	return f, hero, ally
}

func TestReleaseHiddenMageKeepsInvisibility(t *testing.T) {
	f, mage, ally := automaticSpellPair(t, 0)
	w := f.live.world
	n, ok := rules.SpellNumber(w.SpellGame(), "Invisibility")
	id := uint16(n)
	if !ok || !w.CheatSpell(mage, id) {
		t.Fatal("could not grant Invisibility")
	}
	arm := sim.ConfigureAutocast(mage, sim.SpellID(id), sim.AutoSpellRule{Enabled: true, Priority: 1})
	sim.Step(w, []sim.Command{arm, sim.ConfigureTactic(mage, sim.SpellID(id), 7, 1), sim.ConfigureTactic(mage, 0, 14, 1)})
	for tick := 0; tick < 60 && !w.HasEffectSpell(mage, id); tick++ {
		sim.Step(w, nil)
	}
	for tick := 0; tick < 64; tick++ {
		if !w.HasEffectSpell(mage, id) || w.HasEffectSpell(ally, id) {
			t.Fatalf("step %d, caster hidden %t, ally hidden %t", tick, w.HasEffectSpell(mage, id), w.HasEffectSpell(ally, id))
		}
		sim.Step(w, nil)
	}
	sim.Step(w, []sim.Command{sim.ConfigureTactic(mage, sim.SpellID(id), 7, 0), sim.ConfigureTactic(mage, 0, 14, 0)})
	for tick := 1; tick <= 100; tick++ {
		sim.Step(w, nil)
		if !w.HasEffectSpell(mage, id) && w.HasEffectSpell(ally, id) {
			t.Logf("spell %d, stayed hidden for 64 steps, cast on ally %d steps after switching back", id, tick)
			return
		}
	}
	t.Fatal("automatic support did not resume")
}

func TestReleaseInvisibilityConcealsParty(t *testing.T) {
	f, mage, ally := automaticSpellPair(t, 0)
	w := f.live.world
	n, ok := rules.SpellNumber(w.SpellGame(), "Invisibility")
	id := uint16(n)
	if !ok || !w.CheatSpell(mage, id) {
		t.Fatal("could not grant Invisibility")
	}
	arm := sim.ConfigureAutocast(mage, sim.SpellID(id), sim.AutoSpellRule{Enabled: true, Priority: 3})
	sim.Step(w, []sim.Command{arm, sim.ConfigureTactic(mage, 0, 14, 1)})
	first := false
	for tick := range 120 {
		if w.HasEffectSpell(mage, id) {
			if !first || !w.HasEffectSpell(ally, id) {
				t.Fatal("the mage hid before covering the party")
			}
			t.Logf("caster and ally hidden after %d steps", tick+1)
			return
		}
		first = first || w.HasEffectSpell(ally, id)
		sim.Step(w, nil)
	}
	t.Fatal("the party did not finish hiding")
}

func TestReleaseInvisibilityRecipients(t *testing.T) {
	f, mage, ally := automaticSpellPair(t, 0)
	w := f.live.world
	n, ok := rules.SpellNumber(w.SpellGame(), "Invisibility")
	id := uint16(n)
	if !ok || !w.CheatSpell(mage, id) {
		t.Fatal("could not grant Invisibility")
	}
	spell := sim.SpellID(id)
	sim.Step(w, nil)
	mana := releaseEntity(t, f.live, mage).Mana
	arm := sim.ConfigureAutocast(mage, spell, sim.AutoSpellRule{Enabled: true, Priority: 1})
	sim.Step(w, []sim.Command{arm, sim.ConfigureTactic(mage, spell, 8, 1)})
	for tick := range 64 {
		caster := releaseEntity(t, f.live, mage)
		if caster.Mana != mana || w.HasEffectSpell(mage, id) || w.HasEffectSpell(ally, id) {
			t.Fatalf("step %d without danger, mana %d -> %d, caster hidden %t, ally hidden %t", tick, mana, caster.Mana, w.HasEffectSpell(mage, id), w.HasEffectSpell(ally, id))
		}
		sim.Step(w, nil)
	}
	sim.Step(w, []sim.Command{sim.ConfigureTactic(mage, spell, 8, 0), sim.ConfigureTactic(mage, spell, 7, 1)})
	for tick := 0; tick < 60 && !w.HasEffectSpell(mage, id); tick++ {
		sim.Step(w, nil)
	}
	for tick := range 64 {
		if !w.HasEffectSpell(mage, id) || w.HasEffectSpell(ally, id) {
			t.Fatalf("step %d in self-only mode, caster hidden %t, ally hidden %t", tick, w.HasEffectSpell(mage, id), w.HasEffectSpell(ally, id))
		}
		sim.Step(w, nil)
	}
	sim.Step(w, []sim.Command{sim.ConfigureTactic(mage, spell, 7, 2)})
	if releaseEntity(t, f.live, ally).MaxMana == 0 {
		for range 32 {
			sim.Step(w, nil)
			if w.HasEffectSpell(ally, id) || !w.HasEffectSpell(mage, id) {
				t.Fatal("mages mode selected a hero without a mana pool")
			}
		}
		sim.Step(w, []sim.Command{sim.ConfigureTactic(mage, spell, 7, 0)})
	}
	for tick := 0; tick < 100 && !w.HasEffectSpell(ally, id); tick++ {
		sim.Step(w, nil)
	}
	if !w.HasEffectSpell(ally, id) {
		t.Fatal("eligible ally did not receive Invisibility")
	}
}

func TestReleaseWaterWardAfterFriendlyCloud(t *testing.T) {
	f, hero, ally := automaticSpellPair(t, 0)
	live := f.live
	w := live.world
	at := releaseEntity(t, live, ally)
	cloud, hasCloud := rules.SpellNumber(w.SpellGame(), "Poison_Cloud")
	water, hasWater := rules.SpellNumber(w.SpellGame(), "Protection_from_Water")
	if !hasCloud || !hasWater || !w.CheatSpell(hero, uint16(cloud)) || !w.CheatSpell(hero, uint16(water)) {
		t.Fatal("could not grant water spells")
	}
	mage := releaseEntity(t, live, hero)
	ward := sim.ConfigureAutocast(hero, sim.SpellID(water), sim.AutoSpellRule{Enabled: true, Priority: 2})
	cast := sim.CastAt(hero, sim.SpellID(cloud), sim.CellPoint{X: at.X, Y: at.Y})
	sim.Step(w, []sim.Command{ward, cast})
	for tick := 1; tick <= 160; tick++ {
		sim.Step(w, nil)
		a := releaseEntity(t, live, ally)
		if a.Protection[1] > at.Protection[1] {
			t.Logf("step %d, friendly cloud %d, ward %d, water protection %d", tick, cloud, water, a.Protection[1])
			return
		}
	}
	c := releaseEntity(t, live, hero)
	t.Fatalf("no ward, mage mana %d -> %d, ally HP %d, last cast %d", mage.Mana, c.Mana, releaseEntity(t, live, ally).HP, c.CastHistory.LastSpell)
}

func TestReleaseAutoSpellsSAVEAndColdLOAD(t *testing.T) {
	f := autoCastLevelFront(t)
	f.Table.Rules = f.Table.Rules.WithPartyTactics()
	app := autoCastLevelMission(t, f)
	t.Cleanup(app.StopAudio)
	hero := f.live.mission.ids[0]
	heal, ok := rules.SpellNumber(f.live.world.SpellGame(), "Heal")
	if !ok || !f.live.world.CheatSpell(hero, 1) || !f.live.world.CheatSpell(hero, uint16(heal)) {
		t.Fatal("could not grant the two test spells")
	}
	jump := autocastTeleportID(t, f.live.world)
	if !f.live.world.CheatSpell(hero, jump) {
		t.Fatal("could not grant Teleport")
	}
	hiding, ok := rules.SpellNumber(f.live.world.SpellGame(), "Invisibility")
	if !ok || !f.live.world.CheatSpell(hero, uint16(hiding)) {
		t.Fatal("could not grant Invisibility")
	}
	var want sim.AutoSpellSettings
	primary := min(jump, uint16(heal))
	want[jump-1] = sim.AutoSpellRule{Enabled: true, Priority: 1, Reserve: 12, EmergencyHP: 37, AggressiveTeleport: true}
	want[0] = sim.AutoSpellRule{Enabled: true, Priority: 4, Reserve: 35, Percent: true}
	want[heal-1] = sim.AutoSpellRule{Enabled: true, Priority: 1, Reserve: 8, EmergencyHP: 45, FinishHeal: true}
	want[hiding-1] = sim.AutoSpellRule{Enabled: true, Priority: 3, EmergencyHP: 23}
	tactics := sim.AutoTactics{Mage: sim.MageTactics{Target: sim.TargetThreatMages, Style: sim.StyleTraining, BalancedLoss: 1, TrainingLoss: 101, PreserveHiding: 1, Position: 2, EscortDistance: 10}}
	tactics.Spells[0].Target = sim.TargetStrongest + 1
	tactics.Spells[hiding-1] = sim.SpellTactics{HidingTarget: 2, HidingDanger: 1, OnMove: 1}
	if id, ok := rules.SpellNumber(f.live.world.SpellGame(), "Fire_Sacrifice"); ok {
		if !f.live.world.CheatSpell(hero, uint16(id)) {
			t.Fatal("could not grant Fire Sacrifice")
		}
		want[id-1] = sim.AutoSpellRule{Enabled: true, Priority: 8}
		tactics.Spells[id-1].MinTargets = 3
		f.live.pending = append(f.live.pending, sim.ConfigureAutocast(hero, sim.SpellID(id), want[id-1]), sim.ConfigureTactic(hero, sim.SpellID(id), 4, tactics.Spells[id-1].MinTargets))
	}
	f.live.pending = append(f.live.pending, sim.ConfigureAutocast(hero, sim.SpellID(jump), want[jump-1]), sim.ConfigureAutocast(hero, 1, want[0]), sim.ConfigureAutocast(hero, sim.SpellID(heal), want[heal-1]),
		sim.ConfigureAutocast(hero, sim.SpellID(hiding), want[hiding-1]), sim.ConfigureTactic(hero, sim.SpellID(hiding), 7, tactics.Spells[hiding-1].HidingTarget), sim.ConfigureTactic(hero, sim.SpellID(hiding), 8, tactics.Spells[hiding-1].HidingDanger),
		sim.ConfigureTactic(hero, sim.SpellID(hiding), 9, tactics.Spells[hiding-1].OnMove),
		sim.ConfigureTactic(hero, 0, 1, tactics.Mage.Target), sim.ConfigureTactic(hero, 0, 2, tactics.Mage.Style), sim.ConfigureTactic(hero, 1, 1, tactics.Spells[0].Target),
		sim.ConfigureTactic(hero, 0, 12, tactics.Mage.BalancedLoss), sim.ConfigureTactic(hero, 0, 13, tactics.Mage.TrainingLoss), sim.ConfigureTactic(hero, 0, 14, tactics.Mage.PreserveHiding),
		sim.ConfigureTactic(hero, 0, 15, tactics.Mage.Position), sim.ConfigureTactic(hero, 0, 16, tactics.Mage.EscortDistance))
	f.live.stopped = false
	f.live.tick()
	if e, ok := f.live.entity(hero); !ok || e.AutoSpells != want || e.AutoSpell != primary || e.Tactics != tactics {
		t.Fatalf("hero did not arm all spells: %d %+v", e.AutoSpell, e.AutoSpells)
	}
	raw := exportSave(t, f)
	cold := autoCastColdLoad(t, raw, f.gameOptionValues(true)[ui.GameOptionAutoCast], f.Table.Rules)
	if e, ok := cold.live.entity(hero); !ok || e.AutoSpells != want || e.AutoSpell != primary || e.Tactics != tactics {
		t.Fatalf("cold LOAD changed the automatic spells: %d %+v", e.AutoSpell, e.AutoSpells)
	}
	if cold.live.world.Hash() != f.live.world.Hash() {
		t.Fatal("world hash differs at cold LOAD")
	}
	for tick := range 12 {
		f.live.tick()
		cold.live.tick()
		if cold.live.world.Hash() != f.live.world.Hash() {
			assertCurrentWorldEqual(t, f.live.world, cold.live.world, "automatic spells on resume")
			t.Fatalf("world hash differs at tick %d after cold LOAD", tick+1)
		}
	}
	state := cold.live.mission.state
	if next, message := cold.FinishMission(state.Number, state.Party, cold.live.world, state.Start.IDs); next < 0 {
		t.Fatal("mission return refused:", message)
	}
	if carried := cold.NextParty(); len(carried) == 0 || carried[0].AutoSpells != want || carried[0].AutoSpell != primary || carried[0].Tactics != tactics {
		t.Fatal("the town party lost automatic spells after cold LOAD")
	}
}

func automaticSpellCaster(t *testing.T, speed int32) (*FrontEnd, sim.EntityID) {
	t.Helper()
	f, mage, id := automaticSpellPair(t, speed)
	if releaseEntity(t, f.live, id).MaxMana == 0 {
		id = mage
	}
	return f, id
}

func TestReleaseHasteOnTheMove(t *testing.T) {
	f, id := automaticSpellCaster(t, 15)
	w := f.live.world
	number, ok := rules.SpellNumber(w.SpellGame(), "Haste")
	if !ok || !w.CheatSpell(id, uint16(number)) {
		t.Fatal("cannot grant Haste")
	}
	start := releaseEntity(t, f.live, id)
	to := sim.CellPoint{X: start.X + 10, Y: start.Y}
	haste := sim.SpellID(number)
	sim.Step(w, []sim.Command{
		sim.ConfigureAutocast(id, haste, sim.AutoSpellRule{Enabled: true, Priority: 3}),
		sim.MoveTo(id, to),
	})
	enabled, attached := false, false
	for tick := 1; tick <= 320; tick++ {
		c := releaseEntity(t, f.live, id)
		if c.X == to.X && c.Y == to.Y {
			if !attached {
				t.Fatalf("arrived at step %d without Haste, mana %d, refusal %q", tick, c.Mana, w.BookSpellRefusal(id, id, uint32(number)))
			}
			t.Logf("step %d, reached (%d,%d) without another order, casts %d", tick, c.X, c.Y, c.CastHistory.Serial)
			return
		}
		if !enabled && (c.X != start.X || c.Y != start.Y) {
			if c.CastHistory.LastSpell != 0 || !c.HasTarget {
				t.Fatal("expected an ordinary walk before enabling Cast on the move")
			}
			enabled = true
			sim.Step(w, []sim.Command{sim.ConfigureTactic(id, haste, 9, 1)})
			continue
		}
		if !attached && w.HasEffectSpell(id, uint16(number)) {
			if !enabled || c.CastHistory.LastSpell != uint16(number) || c.CastHistory.LastTarget != id || c.OwnSpeed() <= start.OwnSpeed() {
				t.Fatalf("Haste did not speed up the walking mage, spell %d at %d, speed %d -> %d", c.CastHistory.LastSpell, c.CastHistory.LastTarget, start.OwnSpeed(), c.OwnSpeed())
			}
			attached = true
			t.Logf("step %d, self-cast Haste at (%d,%d), speed %d -> %d, mana %d -> %d", tick, c.X, c.Y, start.OwnSpeed(), c.OwnSpeed(), start.Mana, c.Mana)
		}
		sim.Step(w, nil)
	}
	c := releaseEntity(t, f.live, id)
	t.Fatalf("stopped at (%d,%d) before %v, Haste %t, mana %d, transit %d, speed %d, target %t at (%d,%d), refusal %q", c.X, c.Y, to, attached, c.Mana, c.Transit, c.OwnSpeed(), c.HasTarget, c.TargetX, c.TargetY, w.BookSpellRefusal(id, id, uint32(number)))
}

func TestReleaseMageClosesToHeal(t *testing.T) {
	f, id := automaticSpellCaster(t, 0)
	w := f.live.world
	start := releaseEntity(t, f.live, id)
	number, ok := rules.SpellNumber(w.SpellGame(), "Heal")
	if !ok || !w.CheatSpell(id, uint16(number)) {
		t.Fatal("cannot grant Heal")
	}
	fighter, err := w.CheatSummon(sim.Entity{Owner: start.Owner, TokenSize: 1, Humanoid: true, HP: 20, MaxHP: 200, HealthRegenPeriod: 120, ScanRange: 10}, nil, [sim.EquipSlots]sim.ItemInstance{}, start.X+10, start.Y)
	if err != nil {
		t.Fatal(err)
	}
	before := releaseEntity(t, f.live, fighter)
	refusal := w.BookSpellRefusal(id, fighter, uint32(number))
	t.Logf("mage (%d,%d), fighter (%d,%d), admission %q, HP %d/%d", start.X, start.Y, before.X, before.Y, refusal, before.HP, before.MaxHP)
	if refusal == "" {
		t.Fatal("fighter starts within Heal reach")
	}
	heal := sim.SpellID(number)
	sim.Step(w, []sim.Command{
		sim.ConfigureAutocast(id, heal, sim.AutoSpellRule{Enabled: true, Priority: 1, EmergencyHP: 50, FinishHeal: true}),
		sim.ConfigureTactic(id, heal, 5, 1),
		sim.ConfigureTactic(id, 0, 15, sim.PositionAssist),
	})
	for tick := 2; tick <= 320; tick++ {
		for _, cast := range sim.StepObserved(w, nil) {
			if cast.Caster == id && cast.Target == fighter && cast.Spell == uint16(number) && cast.HealthRestored > 0 {
				c := releaseEntity(t, f.live, id)
				if c.CastHistory.LastSpell != uint16(number) || c.CastHistory.LastTarget != fighter || c.X == start.X && c.Y == start.Y {
					t.Fatal("the mage healed without moving into range")
				}
				t.Logf("step %d, caster (%d,%d), restored %d HP at (%d,%d)", tick, c.X, c.Y, cast.HealthRestored, cast.ToX, cast.ToY)
				return
			}
		}
	}
	c := releaseEntity(t, f.live, id)
	t.Fatalf("no automatic approach to Heal at (%d,%d), last cast %d at %d, health %d, refusal %q", c.X, c.Y, c.CastHistory.LastSpell, c.CastHistory.LastTarget, releaseEntity(t, f.live, fighter).HP, w.BookSpellRefusal(id, fighter, uint32(number)))
}
