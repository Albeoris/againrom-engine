package game

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"againrom/internal/firstgame"
	"againrom/pkg/formats/sav"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

// pausedAutocastApp opens the second-mage mission paused, with the mage's book
// on screen, and returns the spell whose cell the test toggles.
func pausedAutocastApp(t *testing.T) (*FrontEnd, *ui.App, sim.EntityID, uint32) {
	t.Helper()
	f, a := spellbookMissionApp(t)
	f.live.world.SetRules(f.live.world.Rules().WithPartyTactics())
	f.live.view.SetTacticSink(f.live.configureTactic)
	live := f.live
	if !live.stopped {
		if err := a.HeadlessKey("0"); err != nil {
			t.Fatal(err)
		}
	}
	if !live.stopped {
		t.Fatal("fixture: the mission did not pause")
	}
	const mage = sim.EntityID(0)
	for i := range live.fog.visible {
		live.fog.visible[i], live.fog.explored[i] = 1, 1
	}
	spellbookShow(t, a, live, mage)
	caster, _ := live.entity(mage)
	for id := uint32(1); id < 32; id++ {
		if caster.KnownSpells&(1<<id) == 0 {
			continue
		}
		if _, _, err := a.HeadlessSpellPoint(id); err == nil {
			return f, a, mage, id
		}
	}
	t.Fatal("fixture: no visible book cell")
	return nil, nil, 0, 0
}

func pausedAutocastFrame(t *testing.T, a *ui.App, spell uint32) bool {
	t.Helper()
	if err := a.HeadlessStep(); err != nil {
		t.Fatal(err)
	}
	on, err := a.HeadlessSpellAutocast(spell)
	if err != nil {
		t.Fatal(err)
	}
	return on
}

func pausedAutocastRightClick(t *testing.T, a *ui.App, spell uint32) {
	t.Helper()
	x, y, err := a.HeadlessSpellPoint(spell)
	if err != nil {
		t.Fatal(err)
	}
	for _, edge := range []string{"right-press", "right-release"} {
		if err := a.HeadlessPointer(edge, x, y); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReleasePausedBookMarksEachAutomaticSpell(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f, a, mage, first := pausedAutocastApp(t)
	e := releaseEntity(t, f.live, mage)
	for _, row := range f.live.world.Spells() {
		second := uint32(row.ID)
		if second == first || e.KnownSpells&(1<<second) == 0 || !sim.CastsUnbidden(row) {
			continue
		}
		if _, _, err := a.HeadlessSpellPoint(second); err != nil {
			continue
		}
		pausedAutocastRightClick(t, a, first)
		pausedAutocastRightClick(t, a, second)
		if !pausedAutocastFrame(t, a, first) || !pausedAutocastFrame(t, a, second) {
			t.Fatalf("the book did not keep both autocast marks for %d and %d", first, second)
		}
		pausedAutocastRightClick(t, a, first)
		if pausedAutocastFrame(t, a, first) || !pausedAutocastFrame(t, a, second) {
			t.Fatalf("clearing %d should leave only %d armed", first, second)
		}
		return
	}
	t.Fatal("fixture: the mage needs two automatic spells")
}

func autocastTeleportID(t *testing.T, w *sim.World) uint16 {
	t.Helper()
	id, ok := rules.SpellNumber(w.SpellGame(), "Teleport")
	row, installed := w.Spell(uint32(id))
	if !ok || !installed || row.ArmID() != 26 {
		t.Fatalf("fixture: missing Teleport at book ID %d", id)
	}
	return row.ID
}

func TestReleaseAutoSpellWholeBook(t *testing.T) {
	f, app, hero := automaticSpellMission(t)
	live := f.live
	live.stopped = true
	teleport := autocastTeleportID(t, live.world)
	rows := live.spells().BookRows
	for _, id := range rows {
		if id != 0 && !live.world.CheatSpell(hero, id) {
			t.Fatalf("could not prepare book row %d", id)
		}
	}
	spellbookShow(t, app, live, hero)
	for _, id := range rows {
		if id != 0 {
			pausedAutocastRightClick(t, app, uint32(id))
		}
	}
	if !pausedAutocastFrame(t, app, uint32(teleport)) {
		t.Fatal("right-click did not mark Teleport in the paused book")
	}
	check := func(e sim.Entity) int {
		t.Helper()
		if got := e.AutoSpells[teleport-1]; got != (sim.AutoSpellRule{Enabled: true, Priority: 1, EmergencyHP: 30}) {
			t.Fatalf("default Teleport settings %+v", got)
		}
		count := 0
		for _, id := range rows {
			if id == 0 {
				continue
			}
			row, _ := live.world.Spell(uint32(id))
			want := row.ArmID() != 12
			if e.AutoSpellEnabled(id) != want {
				t.Fatalf("spell %d enabled=%v, want %v", id, e.AutoSpellEnabled(id), want)
			}
			if row.ArmID() == 4 && (e.AutoSpells[id-1] != (sim.AutoSpellRule{Enabled: true, Priority: 9}) || e.Tactics.Spells[id-1].Priority != 1) {
				t.Fatalf("default Fire Sacrifice settings %+v, tactics %+v", e.AutoSpells[id-1], e.Tactics.Spells[id-1])
			}
			if want {
				count++
			}
		}
		return count
	}
	before := releaseEntity(t, live, hero)
	if count := check(live.autocastShown(before)); count < 20 {
		t.Fatalf("too few spells in the book: %d", count)
	}
	live.stopped = false
	live.tick()
	count := check(releaseEntity(t, live, hero))
	t.Logf("%d of %d book cells enabled together", count, len(rows))
}

func TestReleaseAutocastControlsInTheBook(t *testing.T) {
	f, a, hero := automaticSpellMission(t, 2, 4, 5, 6, 24)
	live := f.live
	live.stopped = true
	teleport := autocastTeleportID(t, live.world)
	if !live.world.CheatSpell(hero, teleport) {
		t.Fatal("could not grant Teleport")
	}
	water, ok := rules.SpellNumber(live.world.SpellGame(), "Protection_from_Water")
	if !ok || !live.world.CheatSpell(hero, uint16(water)) {
		t.Fatal("could not grant Protection from Water")
	}
	hiding, ok := rules.SpellNumber(live.world.SpellGame(), "Invisibility")
	if !ok || !live.world.CheatSpell(hero, uint16(hiding)) {
		t.Fatal("could not grant Invisibility")
	}
	haste, ok := rules.SpellNumber(live.world.SpellGame(), "Haste")
	if !ok || !live.world.CheatSpell(hero, uint16(haste)) {
		t.Fatal("could not grant Haste")
	}
	spellbookShow(t, a, live, hero)
	before := releaseEntity(t, live, hero)
	var heal, ward uint16
	for _, row := range live.world.Spells() {
		if before.KnownSpells&(1<<row.ID) == 0 || !sim.CastsUnbidden(row) {
			continue
		}
		if row.Restorative {
			heal = row.ID
		}
		if row.EffectKind == sim.EffectProtectionWater {
			ward = row.ID
		}
	}
	if heal == 0 || ward == 0 {
		t.Fatalf("fixture: missing Heal or elemental protection (%d, %d)", heal, ward)
	}
	a.SetTooltipDelayPreference(0, nil)
	hover := func(name, picture string) {
		t.Helper()
		x, y, err := a.HeadlessAutocastPoint(name)
		if err != nil {
			t.Fatal(err)
		}
		if err := a.HeadlessPointer("hover", x, y); err != nil {
			t.Fatal(err)
		}
		pic, state, err := a.HeadlessPicture(ui.HeadlessRequest{Part: ui.HeadlessPartTooltip})
		if err != nil || !state.Tooltip.Visible || !strings.HasPrefix(state.Tooltip.Target, "autocast/") || len(a.HeadlessTooltipLines()) < 2 {
			t.Fatalf("missing %s tooltip: %+v, %v", name, state.Tooltip, err)
		}
		launchWritePNG(t, launchRenderDir(t), picture, pic)
	}
	edit := func(id uint16, picture string, controls ...string) {
		t.Helper()
		if id != 0 {
			x, y, err := a.HeadlessSpellPoint(uint32(id))
			if err != nil {
				t.Fatal(err)
			}
			spellbookClick(t, a, x, y)
		}
		for _, name := range controls {
			if err := a.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
			x, y, err := a.HeadlessAutocastPoint(name)
			if err != nil {
				t.Fatalf("spell %d, pending %v: %v", id, live.pending, err)
			}
			spellbookClick(t, a, x, y)
		}
		if id == 0 {
			if err := a.HeadlessStep(); err != nil {
				t.Fatal(err)
			}
		} else if !pausedAutocastFrame(t, a, uint32(id)) {
			t.Fatalf("spell %d lost its mark", id)
		}
		img, _, err := a.HeadlessPicture(ui.HeadlessRequest{Part: ui.HeadlessPartBottomHUD})
		if err != nil {
			t.Fatal(err)
		}
		launchWritePNG(t, launchRenderDir(t), picture, img)
	}
	edit(0, "book-balanced.png", "mage")
	hover("margin", "book-tip-margin.png")
	hover("hiding", "book-tip-normal-combat.png")
	hover("position", "book-tip-position-here.png")
	edit(0, "book-allies.png", "position+", "escort-")
	hover("position", "book-tip-position-allies.png")
	hover("escort", "book-tip-escort.png")
	if got := live.autocastShown(before).Tactics.Mage; got.Position != 1 || got.EscortDistance != 2 {
		t.Fatalf("paused movement preview %+v", got)
	}
	edit(0, "book-maneuver.png", "position+", "escort", "escort+")
	hover("position", "book-tip-position-maneuver.png")
	edit(0, "book-training.png", "margin+", "style+", "style+")
	hover("margin", "book-tip-training.png")
	edit(0, "book-mage.png", "margin-", "style+", "target+", "target+", "safety+", "lead+", "combos", "heal-reserve")
	if _, _, err := a.HeadlessAutocastPoint("margin"); err == nil {
		t.Fatal("economy style exposed a damage margin")
	}
	hover("target", "book-tip-mage.png")
	edit(0, "book-limits.png", "limits", "risk+", "floor-", "resist+", "health-", "gate+")
	hover("risk", "book-tip-risk.png")
	edit(0, "book-closed.png", "mage")
	edit(uint16(haste), "book-haste.png", "toggle", "spell")
	hover("on-move", "book-tip-on-move-off.png")
	if live.autocastShown(before).Tactics.Spells[haste-1].OnMove != 0 {
		t.Fatal("Haste was marked to cast on the move by default")
	}
	edit(0, "book-haste-on-move.png", "on-move")
	hover("on-move", "book-tip-on-move.png")
	if live.autocastShown(before).Tactics.Spells[haste-1].OnMove != 1 {
		t.Fatal("paused preview did not enable Haste on the move")
	}
	edit(heal, "book-heal.png", "toggle", "spell", "hp+", "mana+", "units", "priority+", "priority+", "heal")
	hover("heal", "book-tip-heal.png")
	edit(ward, "book-protection-reactive.png", "toggle", "spell")
	hover("protection", "book-tip-ward-reactive.png")
	edit(0, "book-protection.png", "protection", "mana+")
	hover("protection", "book-tip-ward.png")
	edit(teleport, "book-teleport.png", "toggle", "spell", "hp+", "mana+")
	hover("hp+", "book-tip-teleport.png")
	hover("teleport", "book-tip-teleport-safe.png")
	edit(0, "book-teleport-aggressive.png", "teleport")
	hover("teleport", "book-tip-teleport-aggressive.png")
	if _, _, err := a.HeadlessAutocastPoint("heal"); err == nil {
		t.Fatal("Teleport exposed the healing mode control")
	}
	if _, _, err := a.HeadlessAutocastPoint("hiding"); err == nil {
		t.Fatal("Teleport exposed the Invisibility control")
	}
	edit(uint16(hiding), "book-hiding-always.png", "toggle", "spell")
	hover("hide-target", "book-tip-hide-allies.png")
	hover("hide-danger", "book-tip-hide-always.png")
	if _, _, err := a.HeadlessAutocastPoint("hp+"); err == nil {
		t.Fatal("unconditional Invisibility exposed the danger threshold")
	}
	edit(0, "book-hiding-mages.png", "hide-target-", "hide-danger")
	hover("hide-target", "book-tip-hide-mages.png")
	edit(0, "book-hiding.png", "hide-target-", "hp+", "hiding")
	hover("hide-target", "book-tip-hide-self.png")
	hover("hide-danger", "book-tip-hide-danger.png")
	hover("hp+", "book-tip-hide-threshold.png")
	hover("hiding", "book-tip-hiding.png")
	checkHiding := func(e sim.Entity) {
		t.Helper()
		if got := e.Tactics.Spells[hiding-1]; got.HidingTarget != 1 || got.HidingDanger != 1 || e.AutoSpells[hiding-1].EmergencyHP != 31 || e.Tactics.Mage.PreserveHiding != 1 {
			t.Fatalf("Invisibility tactics %+v, rule %+v, mage hiding %d", got, e.AutoSpells[hiding-1], e.Tactics.Mage.PreserveHiding)
		}
	}
	checkHiding(live.autocastShown(before))
	sacrifice, hasSacrifice := rules.SpellNumber(live.world.SpellGame(), "Fire_Sacrifice")
	if hasSacrifice {
		if pausedAutocastFrame(t, a, uint32(sacrifice)) {
			t.Fatal("Fire Sacrifice was enabled without a mark")
		}
		edit(uint16(sacrifice), "book-sacrifice.png", "toggle", "spell", "minimum+", "minimum+")
		hover("toggle", "book-tip-sacrifice.png")
		hover("minimum", "book-tip-sacrifice-minimum.png")
		hover("priority+", "book-tip-sacrifice-priority.png")
		for _, name := range []string{"mana+", "units", "target", "safety", "lead", "combos"} {
			if _, _, err := a.HeadlessAutocastPoint(name); err == nil {
				t.Fatalf("Fire Sacrifice exposed %s", name)
			}
		}
		edit(0, "book-sacrifice-fixed.png", "priority+")
	}
	edit(2, "book-selected.png", "toggle")
	if _, _, err := a.HeadlessAutocastPoint("mana+"); err == nil {
		t.Fatal("marking a spell covered the battlefield with settings")
	}
	edit(0, "book-inherited.png", "spell")
	hover("target", "book-tip-inherit.png")
	edit(0, "book-ball.png", "target+", "target+", "target+", "target+", "safety+", "minimum+", "lead-", "combos+")
	hover("target", "book-tip-strongest.png")
	hover("safety", "book-tip-safety.png")
	if !pausedAutocastFrame(t, a, uint32(heal)) {
		t.Fatal("editing the protection cleared Heal")
	}
	if e := releaseEntity(t, live, hero); e.AutoSpells != before.AutoSpells || e.Tactics != before.Tactics {
		t.Fatal("editing a paused book directly changed the world")
	}
	live.stopped = false
	live.tick()
	e := releaseEntity(t, live, hero)
	if !e.AutoSpellEnabled(uint16(haste)) || e.Tactics.Spells[haste-1].OnMove != 1 || e.Tactics.Spells[heal-1].OnMove != 0 {
		t.Fatal("Cast on the move did not stay with Haste after resume")
	}
	if h := e.AutoSpells[heal-1]; h != (sim.AutoSpellRule{Enabled: true, Reserve: 1, Percent: true, Priority: 2, EmergencyHP: 51}) {
		t.Fatalf("Heal settings %+v", h)
	}
	if p := e.AutoSpells[ward-1]; p != (sim.AutoSpellRule{Enabled: true, Reserve: 1, Priority: 2, Always: true}) {
		t.Fatalf("protection settings %+v", p)
	}
	if got := e.AutoSpells[teleport-1]; got != (sim.AutoSpellRule{Enabled: true, Reserve: 1, Priority: 1, EmergencyHP: 31, AggressiveTeleport: true}) {
		t.Fatalf("Teleport settings %+v", got)
	}
	checkHiding(e)
	if hasSacrifice {
		rule, s := e.AutoSpells[sacrifice-1], e.Tactics.Spells[sacrifice-1]
		if rule != (sim.AutoSpellRule{Enabled: true, Priority: 1}) || s != (sim.SpellTactics{MinTargets: 2}) {
			t.Fatalf("Fire Sacrifice rule %+v, tactics %+v", rule, s)
		}
	}
	if got := e.Tactics.Mage; got != (sim.MageTactics{Target: sim.TargetThreatMages, Style: sim.StyleEconomy, Safety: 1, Lead: 1, Combos: 1, Reserve: 1, Risk: 11, Floor: 59, Resist: 71, Health: 79, Gate: 1, BalancedLoss: 12, TrainingLoss: 25, PreserveHiding: 1, Position: 2, EscortDistance: 4}) {
		t.Fatalf("mage tactics %+v", got)
	}
	if got := e.Tactics.Spells[1]; got != (sim.SpellTactics{Target: sim.TargetStrongest + 1, Safety: 1, MinTargets: 1, Lead: 3, Combos: 1, Priority: 1}) {
		t.Fatalf("area spell tactics %+v", got)
	}
	if e.Tactics.Spells[heal-1].Priority != 0 || e.Tactics.Spells[ward-1].Priority != 1 {
		t.Fatal("automatic priority did not survive a neighbouring spell's fixed priority")
	}
}

func TestReleasePausedAutocastShowsAtOnceAndHoldsAfterResume(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f, a, mage, spell := pausedAutocastApp(t)
	live := f.live
	before, _ := live.entity(mage)
	if before.AutoSpell != 0 || pausedAutocastFrame(t, a, spell) {
		t.Fatal("fixture: the mage already autocasts")
	}
	hash := live.world.Hash()
	// The right-click: on, off, on again, each shown on the next frame.
	for i, want := range []bool{true, false, true} {
		pausedAutocastRightClick(t, a, spell)
		if got := pausedAutocastFrame(t, a, spell); got != want {
			t.Fatalf("right-click %d: the book shows autocast %v, want %v", i+1, got, want)
		}
	}
	// The key: a selected spell, then Ctrl+A clears and sets again.
	x, y, err := a.HeadlessSpellPoint(spell)
	if err != nil {
		t.Fatal(err)
	}
	for _, edge := range []string{"press", "release"} {
		if err := a.HeadlessPointer(edge, x, y); err != nil {
			t.Fatal(err)
		}
	}
	for i, want := range []bool{false, true, false, true} {
		if err := a.HeadlessKey("autocast"); err != nil {
			t.Fatal(err)
		}
		if got := pausedAutocastFrame(t, a, spell); got != want {
			t.Fatalf("Ctrl+A %d: the book shows autocast %v, want %v", i+1, got, want)
		}
	}
	if live.world.Hash() != hash || !live.stopped {
		t.Fatal("the paused changes stepped or altered the World")
	}
	if now, _ := live.entity(mage); now.AutoSpell != 0 {
		t.Fatal("the paused changes wrote the World before the next tick")
	}
	// A SAVE while paused carries the setting, and a LOAD shows it at once.
	s, _, err := f.Snapshot(true)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := f.ExportCurrentSave(s, "Paused autocast")
	if err != nil {
		t.Fatal(err)
	}
	doc, err := sav.DecodeDocumentData(raw)
	if err != nil {
		t.Fatal(err)
	}
	actions, err := readCurrentActions(&doc)
	if err != nil || actions == nil || actions.Pending == nil {
		t.Fatal("the SAV carries no pending queue", err)
	}
	carried := false
	for _, c := range actions.Pending.Commands {
		if c.Command.Kind == sim.KindAutocast && c.Command.X == int32(spell) {
			carried = true
		}
	}
	if !carried {
		t.Fatalf("a SAV made while paused lost the autocast change: %+v", actions.Pending.Commands)
	}
	lf, la := pausedAutocastLoad(t, raw, mage, spell)
	pausedAutocastResume(t, f, a, mage, spell)
	pausedAutocastResume(t, lf, la, mage, spell)
}

// pausedAutocastResume resumes a paused game and requires the first ticks to
// have applied the setting the frame showed.
func pausedAutocastResume(t *testing.T, f *FrontEnd, a *ui.App, mage sim.EntityID, spell uint32) {
	t.Helper()
	live := f.live
	if err := a.HeadlessKey("0"); err != nil {
		t.Fatal(err)
	}
	for range 4 {
		if err := a.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	if live.world.Tick() == 0 {
		t.Fatal("the game did not resume")
	}
	after, _ := live.entity(mage)
	if after.AutoSpell != uint16(spell) || !pausedAutocastFrame(t, a, spell) || len(live.pending) != 0 {
		t.Fatalf("after resume the mage autocasts %d, want %d; queue %v", after.AutoSpell, spell, live.pending)
	}
}

func pausedAutocastLoad(t *testing.T, raw []byte, mage sim.EntityID, spell uint32) (*FrontEnd, *ui.App) {
	t.Helper()
	f := releaseFront(t)
	f.Table.Rules = f.Table.Rules.WithPartyTactics()
	f.SetDeterministicFrames(true)
	f.Options = OptionsStore{Path: filepath.Join(t.TempDir(), "options.txt")}
	store := SaveStore{Dir: t.TempDir()}
	if err := os.WriteFile(filepath.Join(store.Dir, "paused.sav"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	app := f.App("paused autocast LOAD")
	t.Cleanup(app.StopAudio)
	app.Layout(1024, 768)
	f.ConfigureSaveSeams(app, store, OriginalStore{}, func() time.Time { return time.Unix(100, 0) })
	if err := app.HeadlessKey("load"); err != nil {
		t.Fatal(err)
	}
	if err := app.HeadlessActivate("@first"); err != nil || app.Screen() != ui.ScreenMap {
		t.Fatal("LOAD of the paused SAV", err, app.Screen())
	}
	live := f.live
	if !live.stopped {
		t.Fatal("the loaded game is not paused")
	}
	for i := range live.fog.visible {
		live.fog.visible[i], live.fog.explored[i] = 1, 1
	}
	spellbookShow(t, app, live, mage)
	if e, _ := live.entity(mage); e.AutoSpell != 0 {
		t.Fatal("the LOAD wrote the pending setting into the World")
	}
	if !pausedAutocastFrame(t, app, spell) {
		t.Fatal("after LOAD the book does not show the saved autocast setting")
	}
	return f, app
}

// TestReleaseSecondGamePausedAutocastShowsAtOnce is the same rule in the
// second game's mission screen, which builds the same book and sink.
func TestReleaseSecondGamePausedAutocastShowsAtOnce(t *testing.T) {
	f, app := secondCheatMission(t, true, false)
	f.live.world.SetRules(f.live.world.Rules().WithPartyTactics())
	f.live.view.SetTacticSink(f.live.configureTactic)
	live := f.live
	if !live.stopped {
		t.Fatal("fixture: the mission is not paused")
	}
	secondCheatUnlock(t, f, app)
	secondCheatLines(t, f, app, "#modify self +spell 6")
	live.stopped = true
	caster := releaseEntity(t, live, live.mission.ids[0])
	if caster.KnownSpells == 0 {
		t.Fatal("fixture: the mage hero knows no spell")
	}
	for i := range live.fog.visible {
		live.fog.visible[i], live.fog.explored[i] = 1, 1
	}
	spellbookShow(t, app, live, caster.ID)
	spell := uint32(0)
	for id := uint32(1); id < 32 && spell == 0; id++ {
		if _, _, err := app.HeadlessSpellPoint(id); err == nil && caster.KnownSpells&(1<<id) != 0 {
			spell = id
		}
	}
	if spell == 0 {
		t.Fatal("fixture: no visible book cell")
	}
	if pausedAutocastFrame(t, app, spell) {
		t.Fatal("fixture: the caster already autocasts")
	}
	for i, want := range []bool{true, false, true} {
		pausedAutocastRightClick(t, app, spell)
		if got := pausedAutocastFrame(t, app, spell); got != want {
			t.Fatalf("right-click %d: the book shows autocast %v, want %v", i+1, got, want)
		}
	}
	live.stopped = false
	for range 4 {
		if err := app.HeadlessStep(); err != nil {
			t.Fatal(err)
		}
	}
	after := releaseEntity(t, live, caster.ID)
	if live.world.Tick() == 0 || after.AutoSpell != uint16(spell) || len(live.pending) != 0 {
		t.Fatalf("after resume tick %d, autocast %d, want %d; queue %v", live.world.Tick(), after.AutoSpell, spell, live.pending)
	}
}
