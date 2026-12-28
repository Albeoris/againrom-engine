package game

// The book's data half: installed fixed-cell identity and selected-population
// availability are resolved here. UI entries and cast orders carry real IDs.

import (
	"fmt"
	"image"
	"slices"
	"strings"

	"againrom/pkg/data"
	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
	"againrom/pkg/ui"
)

func spellBookRows(t *mapload.Table) []uint16 {
	if t != nil && t.Edition != nil {
		return data.SpellPresentationNamed(t.Edition.Spells).BookRows
	}
	return originalBookIDs
}

// spellBookOrder is the book's display order under t's mods, ground where
// the mods keep the game's own order. Icons, names and quick-spell cells stay
// on the game's own rows.
func spellBookOrder(t *mapload.Table, ground []uint16) []uint16 {
	rows := mapload.SpellGameProfileOf(t).BookRows()
	if slices.Equal(rows, rules.SpellBookRows(mapload.SpellGameOf(t))) {
		return ground
	}
	return rows
}

// modSpellIcons are the book icons t's mods give, by spell number.
func modSpellIcons(t *mapload.Table) map[uint16]*image.RGBA {
	if t == nil {
		return nil
	}
	return t.Mods.SpellIcons
}

// markMovedSpells flags each cell of a book in rows' order whose ground
// picture, drawn in ground's order, is another spell's, and each cell of a
// spell with a mod's own icon: the bar draws the entry's icon over it.
func markMovedSpells(book []ui.SpellEntry, rows, ground []uint16, own map[uint16]*image.RGBA) {
	if slices.Equal(rows, ground) && len(own) == 0 {
		return
	}
	for i, id := range rows {
		if i < len(book) && id != 0 && (i >= len(ground) || ground[i] != id || own[id] != nil) {
			book[i].Moved = true
		}
	}
}

// spellNamesFrom resolves the fixed book's installed cell names by spell ID.
// A custom or incomplete spell catalog keeps the Spells collection names.
// Missing or invalid Spells data leaves book entries unnamed.
func spellNamesFrom(t *mapload.Table, bookNames [29]string) map[uint16]string {
	var c data.Collection
	if t != nil {
		c = t.Spells
	}
	spells, err := data.LoadSpells(c)
	if err != nil || len(spells) == 0 {
		return nil
	}
	fixedBookCatalog := true
	for _, id := range spellBookRows(t) {
		if int(id) > len(spells) {
			fixedBookCatalog = false
			break
		}
	}
	names := make(map[uint16]string, len(spells))
	for i, sp := range spells {
		id := uint16(i + 1)
		name := sp.Name
		if fixedBookCatalog && int(id) < len(bookNames) && bookNames[id] != "" {
			name = bookNames[id]
		}
		if own := broughtSpellName(t, int(id)); own != "" {
			name = own
		}
		names[id] = name
	}
	return names
}

// spellSelfOnly reads a self spell off the installed row: its target column is
// not the unit value, its shape is not an area, and its range is zero, so the
// only place it can land is the caster. The installed table has one such row,
// Shield (identical on the English and Russian installs).
func spellSelfOnly(rule sim.SpellRule) bool {
	return !rule.TargetsUnit && !rule.Area && rule.MaxRange == 0
}

// spellSelfKind is the cast cursor's self kind: Shield by its row, Fire
// Sacrifice by its arm, whose row is an area and keeps its cell order. Only
// the cursor and the click gate read it; the order a click makes follows
// PointTarget.
func spellSelfKind(rule sim.SpellRule) bool {
	return spellSelfOnly(rule) || sim.SpellArmSelfAimed(rule.ArmID()) && !rule.TargetsUnit && rule.Area
}

// spellBookTarget is a book entry's target in every book, read through the
// catalog value's row (AI-1306, DIV-6338).
func spellBookTarget(game rules.SpellGame, rule sim.SpellRule) (pointTarget, unitTarget, hostileOnly bool) {
	return bookTargets[rules.SpellBookTarget(game, int(rule.ID))](rule)
}

// bookTargets is the one target source: each catalog value's point, unit and
// hostile-only answer. BookTargetRule, the value of a row the catalog leaves
// open and of an id it does not hold, takes the rule columns' cell order and
// no unit cursor.
var bookTargets = [...]func(sim.SpellRule) (pointTarget, unitTarget, hostileOnly bool){
	rules.BookTargetRule:        func(rule sim.SpellRule) (bool, bool, bool) { return spellRuleCellOrder(rule), false, false },
	rules.BookTargetPoint:       func(rule sim.SpellRule) (bool, bool, bool) { return true, false, false },
	rules.BookTargetUnit:        func(rule sim.SpellRule) (bool, bool, bool) { return false, true, false },
	rules.BookTargetHostileUnit: func(rule sim.SpellRule) (bool, bool, bool) { return false, true, true },
}

// spellRuleCellOrder: a row naming no unit, an area or a cell-aimed arm.
func spellRuleCellOrder(rule sim.SpellRule) bool {
	return !rule.TargetsUnit && (rule.Area || sim.SpellArmPointTarget(rule.ArmID()))
}

// spellBookSelfCastable is a double-click's cast on the caster: a row whose
// rule columns name a unit, not a cell, and whose rules admit the caster.
func spellBookSelfCastable(rule sim.SpellRule) bool {
	return !spellRuleCellOrder(rule) && sim.SpellMayTargetCaster(rule)
}

// bookOrder lists the table in cell-row order when every row is in it (true), else in table order.
// A row 0 is an empty cell and lists a rule of ID 0.
func bookOrder(table []sim.SpellRule, rows []uint16) ([]sim.SpellRule, bool) {
	byID := make(map[uint16]sim.SpellRule, len(table))
	for _, rule := range table {
		byID[rule.ID] = rule
	}
	ordered := make([]sim.SpellRule, 0, len(rows))
	for _, id := range rows {
		if rule, ok := byID[id]; ok {
			ordered = append(ordered, rule)
		} else if id == 0 {
			ordered = append(ordered, sim.SpellRule{})
		}
	}
	if len(rows) != 0 && len(ordered) == len(rows) {
		return ordered, true
	}
	return table, false
}

func spellbookOf(game rules.SpellGame, r sim.Rules, e sim.Entity, table []sim.SpellRule, names map[uint16]string,
	w ui.Words, icon func(uint16) *image.RGBA, rows []uint16) []ui.SpellEntry {
	var book []ui.SpellEntry
	ordered, _ := bookOrder(table, nil)
	for _, rule := range ordered {
		var known bool
		rule, known = sim.BookRuleFor(e, rule)
		if !known {
			continue
		}
		auto := e.AutoSpellEnabled(rule.ID)
		characteristics := sim.SpellCharacteristicsFor(game, r, e, rule)
		pointTarget, bookUnit, hostileOnly := spellBookTarget(game, rule)
		entry := ui.SpellEntry{ID: uint32(rule.ID), Name: names[rule.ID], PointTarget: pointTarget, BookUnitTarget: bookUnit, BookHostileOnly: hostileOnly, SelfOnly: spellSelfKind(rule), SelfCastable: spellBookSelfCastable(rule), ManualOnly: !sim.CastsUnbidden(rule),
			Autocast: auto, Info: spellPopupLines([]spellKnower{{rule: rule, c: characteristics, set: data.SpellPresentationOf(game)}}, names[rule.ID], &w, rows)}
		// THE ICON IS OPTIONAL AND ITS ABSENCE IS ORDINARY (0141;
		// `MAGIC-ICON-024`). Four shipped spells are in no slot of the icon
		// strip and therefore have no picture at all, and an install whose
		// atlas will not read leaves every spell without one; both reach the
		// drawing tier as a nil picture, which is what it drew every spell as
		// before this story.
		//
		// The lookup is a FUNCTION rather than a map so this stays a pure
		// function of its arguments: a test drives it with nil and gets the
		// book this build composed before icons existed.
		if icon != nil {
			entry.Icon = icon(rule.ID)
		}
		book = append(book, entry)
	}
	return book
}

// selectedSpellbook uses the supplied cell order when every row exists.
// Custom tables keep their row order. Availability is the selected books'
// union; information comes from the first knower, or the primary otherwise.
// A scroll fills the cell of a spell no selected actor knows; a known spell's
// cell stays the book's own, and its double-click reads the scroll
// (R2-ENGINE-5803).
func selectedSpellbook(game rules.SpellGame, r sim.Rules, selected []sim.Entity, table []sim.SpellRule, names map[uint16]string, w ui.Words, icon func(uint16) *image.RGBA, rows []uint16, scrolls ...sim.BookScroll) ([]ui.SpellEntry, bool) {
	if len(selected) == 0 {
		return nil, false
	}
	ordered, fixed := bookOrder(table, rows)
	book := make([]ui.SpellEntry, 0, len(ordered))
	for _, rule := range ordered {
		if rule.ID == 0 {
			book = append(book, ui.SpellEntry{})
			continue
		}
		// The popup folds over every selected actor that carries the cell;
		// the cell's own row is the first knower's. An unavailable cell
		// states its row for the primary unit and shows no popup.
		var knowers []spellKnower
		base, known := rule, false
		for _, e := range selected {
			if resolved, ok := sim.BookRuleFor(e, base); ok {
				if !known {
					rule, known = resolved, true
				}
				if data.SpellPresentationOf(game).CountsFigures(e.Class) {
					knowers = append(knowers, spellKnower{rule: resolved, c: sim.SpellCharacteristicsFor(game, r, e, resolved), set: data.SpellPresentationOf(game)})
				}
			}
		}
		if !known {
			knowers = []spellKnower{{rule: rule, c: sim.SpellCharacteristicsFor(game, r, selected[0], rule), set: data.SpellPresentationOf(game)}}
		}
		pointTarget, bookUnit, hostileOnly := spellBookTarget(game, rule)
		entry := ui.SpellEntry{ID: uint32(rule.ID), Name: names[rule.ID], Unavailable: !known,
			PointTarget: known && pointTarget, BookUnitTarget: known && bookUnit, BookHostileOnly: known && hostileOnly, SelfOnly: known && spellSelfKind(rule), SelfCastable: known && spellBookSelfCastable(rule), ManualOnly: !sim.CastsUnbidden(rule),
			Info: spellPopupLines(knowers, names[rule.ID], &w, rows)}
		// Any selected unit's assignment marks the cell (R2-ENGINE-4706).
		entry.Autocast = known && slices.ContainsFunc(selected, func(e sim.Entity) bool { return e.AutoSpellEnabled(rule.ID) })
		if i := slices.IndexFunc(scrolls, func(s sim.BookScroll) bool { return s.Spell == rule.ID }); !known && i >= 0 {
			entry.ItemCast = &ui.BookItemCast{Index: scrolls[i].Index, Key: itemCastKey(scrolls[i].Item)}
			entry.SelfCastable = spellBookSelfCastable(rule)
		}
		if icon != nil {
			entry.Icon = icon(rule.ID)
		}
		book = append(book, entry)
	}
	return book, fixed
}

// bookScrolls is what the book lists from the pack: every owned unit in the
// selection contributes its own carried scrolls (R2-ENGINE-4315); a selection
// holding a non-owned unit lists none.
func (mw *mapWorld) bookScrolls(selected []sim.Entity) []sim.BookScroll {
	if len(selected) == 0 {
		return nil
	}
	for _, e := range selected {
		if e.Owner != mw.localSlot {
			return nil
		}
	}
	if len(selected) == 1 {
		return mw.world.BookScrolls(selected[0].ID)
	}
	var out []sim.BookScroll
	for _, e := range selected {
		for _, s := range mw.world.BookScrolls(e.ID) {
			if !slices.ContainsFunc(out, func(existing sim.BookScroll) bool { return existing.Spell == s.Spell }) {
				out = append(out, s)
			}
		}
	}
	return out
}

// attachGroupScrolls records each carrying selected unit's own bag index on
// each cell of a carried spell, and on a multi-unit selection's item cast, so each
// unit reads from its own bag (R2-ENGINE-4315, R2-ENGINE-5803).
func (mw *mapWorld) attachGroupScrolls(book []ui.SpellEntry, selected []sim.Entity) {
	bySpell := make(map[uint16][]ui.BookItemCastUnit)
	for _, e := range selected {
		if e.Owner != mw.localSlot {
			continue
		}
		for _, s := range mw.world.BookScrolls(e.ID) {
			bySpell[s.Spell] = append(bySpell[s.Spell], ui.BookItemCastUnit{
				Owner: uint32(e.ID), Index: s.Index, Key: itemCastKey(s.Item),
			})
		}
	}
	for i := range book {
		units := bySpell[uint16(book[i].ID)]
		book[i].Scrolls = units
		if book[i].ItemCast != nil && len(selected) > 1 {
			book[i].ItemCast.Units = units
		}
	}
}

// A paused selection or tactics edit changes the book between ticks.
func (mw *mapWorld) pushSpellbook() {
	if mw == nil || mw.view == nil || mw.world == nil {
		return
	}
	mw.dropOffAutocast()
	// The book of a unit the player does not own shows the no-hero state;
	// the revealed map shows it (DIV-4313).
	revealed := mw.view.FogRevealed()
	var selected []sim.Entity
	for _, id := range mw.view.SelectedUnits() {
		if e, held := mw.entity(sim.EntityID(id)); held && mw.playerMayManage(e.ID, revealed) {
			selected = append(selected, mw.autocastShown(e))
		}
	}
	// The bar is as wide as the map's book, with or without a hero.
	ground, rows := mw.spells().BookRows, mw.bookRows
	if rows == nil {
		rows = ground
	}
	mw.view.SetBookPositions(len(rows))
	if len(selected) != 0 {
		book, fixed := selectedSpellbook(mw.world.SpellGame(), mw.world.Rules(), selected, mw.world.Spells(), mw.spellNames, mw.view.Words(), mw.spellIcon, rows, mw.bookScrolls(selected)...)
		mw.attachGroupScrolls(book, selected)
		mw.attachAutocast(book, selected)
		if fixed {
			markMovedSpells(book, rows, ground, mw.bookIcons)
			mw.view.SetSpellbookCatalog(uint32(selected[0].ID), book)
		} else {
			mw.view.SetSpellbook(uint32(selected[0].ID), book)
		}
		return
	}
	mw.view.ClearSpellbook()
}

func (mw *mapWorld) attachAutocast(book []ui.SpellEntry, selected []sim.Entity) {
	if !mw.world.Rules().PartyTactics() {
		for i := range book {
			if row, ok := mw.world.Spell(book[i].ID); ok {
				book[i].ManualOnly = !mw.world.CastsUnbidden(row)
			}
		}
		return
	}
	var mages []ui.MageAutocast
	for i := range selected {
		e := &selected[i]
		if e.Owner != mw.localSlot || e.Dead() || e.KnownSpells == 0 || e.Book.State == sim.BookAbsent {
			continue
		}
		h := e.CastHistory
		mages = append(mages, ui.MageAutocast{
			Owner: uint32(e.ID), Values: e.Tactics.Mage.Values(), Resolved: e.Tactics.Mage.ResolvedValues(),
			LastSpell: mw.spellNames[h.LastSpell], LastTarget: uint32(h.LastTarget), Reason: h.Reason, Estimate: h.Estimate,
		})
	}
	mw.view.SetMageTactics(mages)
	for i := range book {
		cell := &book[i]
		if cell.ID == 0 || cell.Unavailable || cell.ManualOnly {
			continue
		}
		cell.AutoRules = []ui.BookAutocast{}
		row, ok := mw.world.Spell(cell.ID)
		if !ok {
			continue
		}
		cell.AutoHeal = row.Restorative
		cell.AutoTeleport = sim.SpellArmTeleports(row.ArmID())
		cell.AutoHiding = row.ArmID() == sim.InvisibilitySpellArm()
		cell.AutoSacrifice = sim.TacticalSacrifice(row)
		cell.AutoProtection = sim.IsElementalProtection(row)
		cell.AutoPoisonWard = row.EffectKind == sim.EffectProtectionWater
		cell.AutoAttack = sim.TacticalAttack(row)
		cell.AutoArea = sim.TacticalArea(row)
		cell.AutoWall = sim.TacticalWall(row)
		cell.AutoLead = sim.TacticalLead(row)
		cell.AutoOverlap = sim.TacticalOverlap(row)
		for j := range selected {
			e := &selected[j]
			if e.Owner != mw.localSlot || e.Dead() {
				continue
			}
			if rule, known := sim.BookRuleFor(*e, row); known && row.ID > 0 && row.ID <= sim.BookIDs {
				cell.AutoRules = append(cell.AutoRules, ui.BookAutocast{Owner: uint32(e.ID), Rule: ui.AutocastRule(e.AutoSpellRule(rule)), Inherit: !e.AutoSpellConfigured(row.ID), Tactics: e.Tactics.Spells[row.ID-1].Values()})
			}
		}
	}
}

// spellClientClass reads the drawable's class, not the server persistence-band
// TypeID (HERO-APPEAR-041/042/044). A hero recomputes it from live equipment; a
// map-authored human keeps its Humans-row class. Unresolved records keep their
// explicit class, and hired actors their fixed class.
func (mw *mapWorld) spellClientClass(id sim.EntityID, fallbackClass int32) int32 {
	if e, ok := mw.entity(id); ok && e.ClientClassFixed {
		return e.Class
	}
	var hero mapload.PartyMember
	if member := mw.missionPartyMember(id); member != nil {
		hero = *member
		if member.Membership().Is(mapload.TavernMember) {
			return hero.Class
		}
	} else {
		if mw.mission == nil || mw.mission.state == nil {
			return fallbackClass
		}
		roster := mw.mission.state.Start.Roster
		if _, ok := roster[id]; !ok {
			return fallbackClass
		}
		hero = roster[id]
		if hero.Membership().Is(mapload.TavernMember) {
			return hero.Class
		}
		// Only a Hero placement derives its class from equipment (ANIM-106).
		if e, held := mw.entity(id); held && !data.FigureIsHero(e.TypeID) {
			if e.TypeID > 0 {
				return e.TypeID
			}
			return hero.Class
		}
	}
	look := heroAppearance(mw.world, id, hero, mw.mission.list, heroInPlay)
	// A name no arm matches keeps the stored class (HERO-190); with no list
	// loaded nothing can be derived.
	if look.Held && (look.Matched || mw.mission.list.Len() != 0) {
		return look.Class
	}
	return hero.Class
}

// spellSchool answers the elemental school of the spell whose id is id, 0
// for an id naming no row of this world's own table and for id 0 itself. It
// is the one place a spell effect mark's own id becomes something pkg/ui can
// draw with: that package may not name a spell row, so the school crosses
// the seam already resolved.
func spellSchool(id uint16, table []sim.SpellRule) int {
	if id == 0 {
		return 0
	}
	for _, rule := range table {
		if rule.ID == id {
			return int(rule.School)
		}
	}
	return 0
}

// The spellbook popup's labels (TEXT-080): main.txt indices for the mana,
// damage, range and duration lines. The caption indices the fold may add are
// in spellCaptions.
const (
	spellLabelManaCost = 117
	spellLabelDamage   = 118
	spellLabelRange    = 123
	spellLabelDuration = 124
	spellLabelRays     = 186
)

// spellKnower is one selected actor that knows the spell.
type spellKnower struct {
	rule sim.SpellRule
	c    sim.SpellCharacteristics
	// set is the game's presentation for a book popup, nil on an item's card.
	set *data.SpellPresentation
}

// spellInfoLines is the popup of a spell known by one actor.
func spellInfoLines(rule sim.SpellRule, c sim.SpellCharacteristics, name string, w *ui.Words, book []uint16) []string {
	return spellPopupLines([]spellKnower{{rule: rule, c: c}}, name, w, book)
}

// spellPopupLines composes the book popup (TEXT-080, TEXT-081): name and mana
// line, damage, range and duration lines, then at most one caption, folded over
// every selected knower: damage summed, range, duration and caption minima
// and maxima, mana the last knower's. A zero maximum omits a line and an equal
// pair shows one number. Numbers come from SpellCharacteristicsFor, rebuilt on
// every display push at the power the actor's cast takes: the damage pair the
// cast rolls in, and the record's range and duration (TEXT-096), so a row that
// carries damage columns states them whatever its effect arm.
// book is the book's own rows; only a row of it states a caption (R2-ENGINE-5821).
func spellPopupLines(knowers []spellKnower, name string, w *ui.Words, book []uint16) []string {
	if name == "" {
		name = "spell"
	}
	label := func(i int) string {
		if i >= 0 && i < len(w.Hover) {
			return w.Hover[i]
		}
		return ""
	}
	add := func(lines []string, i int, value string) []string {
		if l := label(i); l != "" {
			lines = append(lines, l+": "+value)
		}
		return lines
	}
	lines := []string{name}
	if len(knowers) == 0 {
		return lines
	}
	lines = add(lines, spellLabelManaCost, fmt.Sprintf("%d", knowers[len(knowers)-1].c.ManaCost))
	return spellDetailsLines(knowers, lines, w, spellbookDetails, book)
}

type spellDetailContext uint8

// A Scroll's and a Weapon's description share the item formatter's tag-50 arm
// (TEXT-129): its range line reads the filled Spell for a Scroll and the
// Weapon's own range for any other class, with no zero test (ITEM-211). The
// weaponDetails caller puts that range in the knower's Range. struckDetails is a
// Weapon whose effect goes on the struck unit alone: its damage is one number,
// what a pulse takes.
const (
	spellbookDetails spellDetailContext = iota
	scrollDetails
	weaponDetails
	struckDetails
)

func spellDetailsLines(knowers []spellKnower, lines []string, w *ui.Words, context spellDetailContext, book []uint16) []string {
	add := func(lines []string, i int, value string) []string {
		if i >= 0 && i < len(w.Hover) && w.Hover[i] != "" {
			lines = append(lines, w.Hover[i]+": "+value)
		}
		return lines
	}
	var damageMin, damageMax int64
	rangeMin, rangeMax := knowers[0].c.Range, knowers[0].c.Range
	durMin, durMax := knowers[0].c.Duration, knowers[0].c.Duration
	for _, k := range knowers {
		damageMin += k.c.DamageMin
		damageMax += k.c.DamageMax
		rangeMin, rangeMax = min(rangeMin, k.c.Range), max(rangeMax, k.c.Range)
		durMin, durMax = min(durMin, k.c.Duration), max(durMax, k.c.Duration)
	}
	item := context == scrollDetails || context == weaponDetails
	showDamage := damageMax != 0
	if item {
		showDamage = damageMax != damageMin
	}
	if showDamage {
		value := spellPair(damageMin, damageMax, "%d", "-")
		if item {
			value = fmt.Sprintf("%d-%d", damageMin, damageMax)
		}
		lines = add(lines, spellLabelDamage, value)
	}
	if rangeMax != 0 || context == weaponDetails || context == struckDetails {
		lines = add(lines, spellLabelRange, spellPair(rangeMin, rangeMax, "%d", "-"))
	}
	switch {
	case durMax == 0:
	case item && sim.SpellArmStoneCurse(knowers[0].rule.Arm):
		// The second game's card states an item cast's draw, 0 to half the
		// fill's duration (R2-ENGINE-998, R2-ENGINE-5167).
		lines = add(lines, spellLabelDuration, "0.0 -"+spellDurationPair(durMax/2, durMax/2, ""))
	default:
		sep := "-"
		if set := knowers[0].set; set != nil {
			sep = set.BookDurationSep
			if set.StoneCurseFromZero && sim.SpellArmStoneCurse(knowers[0].rule.ArmID()) {
				durMin = 0
			}
		}
		lines = add(lines, spellLabelDuration, spellDurationPair(durMin, durMax, sep))
	}
	// The blocks run in this order and share one destination, so the last
	// block that holds a value is the only caption shown.
	caption := ""
	order := []int{182, 183, 184, 185, 187, 186, 217}
	if item {
		order = []int{182, 185, 187, 183, 186, 184}
	}
	for _, label := range order {
		var block spellCaption
		for _, candidate := range spellCaptions {
			if candidate.label == label {
				block = candidate
				break
			}
		}
		lo, hi, held := int64(0), int64(0), false
		for _, k := range knowers {
			if context == spellbookDetails && !slices.Contains(book, k.rule.ID) {
				continue
			}
			v, ok := block.value(k.rule, k.c)
			if !ok || item && v == 0 {
				continue
			}
			if !held {
				lo, hi, held = v, v, true
			}
			lo, hi = min(lo, v), max(hi, v)
		}
		if !held || (!block.signed && hi == 0) {
			continue
		}
		if l := w.Hover[block.label]; l != "" {
			caption = l + ": " + spellPair(lo, hi, block.format, block.rangeSep)
		}
	}
	if caption != "" {
		lines = append(lines, caption)
	}
	return lines
}

// spellPair formats an equal pair as one number and a differing pair as
// "lo<sep>hi", the percent sign closing the pair.
func spellPair(lo, hi int64, format, sep string) string {
	if lo == hi {
		return fmt.Sprintf(format, lo)
	}
	first := strings.TrimSuffix(format, "%%")
	return fmt.Sprintf(first, lo) + sep + fmt.Sprintf(format, hi)
}

func spellDurationPair(lo, hi uint16, sep string) string {
	// A half of a tenth rounds up (R2-ENGINE-5842); sixteenths of a second are
	// exact, so whole tenths are counted before the text is made.
	one := func(v uint16) string { t := (uint32(v)*10 + 8) / 16; return fmt.Sprintf("%3d.%d", t/10, t%10) }
	if lo == hi {
		return one(lo)
	}
	return one(lo) + sep + one(hi)
}

type spellCaption struct {
	label    int
	signed   bool // runs on any held value; the rest need a nonzero maximum
	format   string
	rangeSep string
	kind     sim.SpellCaption
}

// value is the block's number for one knower, held when the knower's row
// states the block's caption.
func (b spellCaption) value(rule sim.SpellRule, c sim.SpellCharacteristics) (int64, bool) {
	kind, v := sim.SpellCaptionOf(rule, c)
	if kind != b.kind || kind == sim.SpellCaptionNone {
		return 0, false
	}
	return v, true
}

// spellCaptions are the book and item caption blocks, one per caption a
// spell-arm row states (TEXT-081, TEXT-133).
var spellCaptions = []spellCaption{
	{label: 182, signed: true, format: "%d", rangeSep: "...", kind: sim.SpellCaptionSpeed},
	{label: 183, format: "+%d", rangeSep: "...", kind: sim.SpellCaptionProtection},
	{label: 184, signed: true, format: "%d", rangeSep: "...", kind: sim.SpellCaptionLight},
	{label: 185, format: "+%d%%", rangeSep: "...", kind: sim.SpellCaptionBless},
	{label: 187, format: "+%d%%", rangeSep: "...", kind: sim.SpellCaptionCurse},
	{label: 186, format: "%d", rangeSep: "-", kind: sim.SpellCaptionRays},
	{label: 217, format: "%d", rangeSep: "-", kind: sim.SpellCaptionShield},
}

// autoCastSetting is the Player's setting with any queued change applied.
func (mw *mapWorld) autoCastSetting(player uint32) sim.AutoCastSetting {
	s := mw.world.AutoCast(player)
	for _, c := range mw.ordersNotCarried() {
		if c.Kind == sim.KindPlayerParameter && c.Player == player && sim.PlayerParameter(c.X) == sim.PlayerParameterAutoCast {
			s = sim.AutoCastSetting(c.Y)
		}
	}
	return s
}

// setAutoCastLevel queues the human player's setting at level, keeping the
// target bits; a zero level is Off.
func (mw *mapWorld) setAutoCastLevel(level sim.AutoCastSetting) {
	next := mw.autoCastSetting(mw.localSlot).WithLevel(level)
	mw.pending = append(mw.pending, sim.SetPlayerParameter(mw.localSlot, sim.PlayerParameterAutoCast, int32(next)))
}

func (mw *mapWorld) configureAutocast(entity, spell uint32, rule ui.AutocastRule) {
	if !mw.world.Rules().PartyTactics() {
		if !rule.Enabled {
			spell = 0
		}
		mw.setAutocast(entity, spell)
		return
	}
	if spell == 0 {
		mw.setAutocast(entity, 0)
		return
	}
	mw.queueAutocast(sim.ConfigureAutocast(sim.EntityID(entity), sim.SpellID(spell), sim.AutoSpellRule(rule)))
}

func (mw *mapWorld) configureTactic(entity, spell uint32, field, value uint8) {
	mw.queueAutocast(sim.ConfigureTactic(sim.EntityID(entity), sim.SpellID(spell), field, value))
}

func (mw *mapWorld) setAutocast(entity, spell uint32) {
	mw.queueAutocast(sim.Autocast(sim.EntityID(entity), sim.SpellID(spell)))
}

// A setting must not mark the caster commanded and detach its script.
func (mw *mapWorld) queueAutocast(cmd sim.Command) {
	mw.pending = append(mw.pending, cmd)
	if e, ok := mw.entity(cmd.Entity); ok && mw.view != nil {
		mw.view.SetEntityAutocast(uint32(e.ID), uint32(mw.autocastShown(e).AutoSpell))
	}
}

// Clear the mark and report a refusal for disabled or manual-only spells.
// The unit keeps the spell.
func (mw *mapWorld) dropOffAutocast() {
	manual := false
	for _, current := range mw.world.EntityView() {
		if current.Owner != mw.localSlot || current.AutoSpell == 0 {
			continue
		}
		e := mw.autocastShown(current)
		for id := uint16(1); id <= sim.BookIDs; id++ {
			if !e.AutoSpellEnabled(id) {
				continue
			}
			off := mw.bookRows != nil && !slices.Contains(mw.bookRows, id)
			rule, known := mw.world.Spell(uint32(id))
			if off || known && !mw.world.CastsUnbidden(rule) {
				mw.configureAutocast(uint32(e.ID), uint32(id), ui.AutocastRule{})
				manual = manual || !off
			}
		}
	}
	if manual {
		mw.view.RefuseManualAutocast()
	}
}

// Include local edits waiting for their network turn so a second edit
// starts from the first one's settings even after the packet has left.
func (mw *mapWorld) autocastShown(e sim.Entity) sim.Entity {
	return mw.projectedAutocast(mw.ordersNotCarried(), e)
}

func (mw *mapWorld) projectedAutocast(orders []sim.Command, e sim.Entity) sim.Entity {
	for _, c := range orders {
		e.ApplyAutocast(mw.world, c)
	}
	return e
}
