package sim

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestConfigureTacticAppliesOneFieldAndResetsOneScope(t *testing.T) {
	w := acsWorld(t, Relations{}, 0, acsMask(1, 6), 1)
	w.SetRules(w.Rules().WithPartyTactics())
	e := &w.entities[0]
	original := *e
	edits := []Command{
		ConfigureTactic(1, 0, 1, 3),
		ConfigureTactic(1, 0, 5, 15),
		ConfigureTactic(1, 0, 14, 1),
		ConfigureTactic(1, 1, 1, 2),
		ConfigureTactic(1, 1, 2, 1),
	}
	for _, c := range edits {
		if !original.ApplyAutocast(w, c) {
			t.Fatal("valid tactical edit refused")
		}
	}
	w.applyCommands(edits, nil)
	if e.Tactics != original.Tactics || e.AutoSpell != 1 || e.AutoSpells != (AutoSpellSettings{}) {
		t.Fatal("preview, applied tactics or legacy selection changed")
	}
	mage := MageTactics{Target: 3, Risk: 15, PreserveHiding: 1}
	spell := SpellTactics{Target: 2, Safety: 1}
	if e.Tactics.Mage != mage || e.Tactics.Spells[0] != spell || mage.Values()[4] != 15 || spell.Values()[1] != 1 {
		t.Fatal("field addressing changed")
	}
	hash := w.Hash()
	for _, invalid := range []Command{
		ConfigureTactic(1, 0, 1, 255), ConfigureTactic(1, 1, 7, 1),
		ConfigureTactic(1, 0, 0, 1), ConfigureTactic(1, 0, 17, 0), ConfigureTactic(1, 0, 15, 3), ConfigureTactic(1, 0, 16, 11), ConfigureTactic(1, 0, 14, 2),
		ConfigureTactic(1, 0, 12, 102), ConfigureTactic(1, 0, 13, 255),
		ConfigureTactic(1, -1, 1, 1), ConfigureTactic(1, BookIDs+1, 1, 1),
		ConfigureTactic(1, 2, 1, 1), ConfigureTactic(1, 0, 5, 255),
	} {
		if e.ApplyAutocast(w, invalid) || hash != w.Hash() {
			t.Fatalf("invalid tactic accepted: %+v", invalid)
		}
	}
	w.applyCommands([]Command{ConfigureTactic(1, 0, 0, 0)}, nil)
	if e.Tactics.Mage != (MageTactics{}) || e.Tactics.Spells[0] != spell {
		t.Fatal("mage reset affected an override")
	}
	w.applyCommands([]Command{ConfigureTactic(1, 1, 0, 0)}, nil)
	if e.Tactics != (AutoTactics{}) || e.AutoSpell != 1 {
		t.Fatal("option reset affected the enabled spell")
	}
	w.applyCommands(append(edits, ConfigureAutocast(1, 1, AutoSpellRule{})), nil)
	if e.Tactics.Mage != mage || e.Tactics.Spells[0] != (SpellTactics{}) || e.AutoSpell != 0 {
		t.Fatal("reset failed to clear the spell and its options")
	}
}

func TestConfigureTacticOnMove(t *testing.T) {
	w := acsWorld(t, Relations{}, 0, acsMask(1, 6), 1)
	w.SetRules(w.Rules().WithPartyTactics())
	e := &w.entities[0]
	original, hash := nstForm(t, w), w.Hash()
	preview := *e
	edit := ConfigureTactic(1, 6, 9, 1)
	if !preview.ApplyAutocast(w, edit) {
		t.Fatal("cast on the move option refused")
	}
	w.applyCommands([]Command{edit}, nil)
	if preview.Tactics != e.Tactics || hash == w.Hash() || e.Tactics.Spells[0] != (SpellTactics{}) || e.AutoSpell != 1 {
		t.Fatal("spell override changed another spell or failed to reach the simulation")
	}
	if got := e.Tactics.Spells[5]; got != (SpellTactics{OnMove: 1}) || got.Values()[8] != 1 {
		t.Fatal("movement option mapped to a different field")
	}
	for _, invalid := range []Command{ConfigureTactic(1, 6, 9, 2), ConfigureTactic(1, 6, 9, 255), ConfigureTactic(1, 2, 9, 1)} {
		if e.ApplyAutocast(w, invalid) || preview.Tactics != e.Tactics {
			t.Fatalf("invalid cast on the move option accepted: %+v", invalid)
		}
	}
	w.applyCommands([]Command{ConfigureTactic(1, 6, 9, 0)}, nil)
	if hash != w.Hash() || !bytes.Equal(nstForm(t, w), original) {
		t.Fatal("turning off casting on the move changed the old world")
	}
}

func TestAutomaticTacticsFormAndActionContinuations(t *testing.T) {
	w := acsWorld(t, Relations{}, 0, acsMask(1, 6), 1)
	e := &w.entities[0]
	before := nstForm(t, w)
	hash := w.Hash()
	e.Tactics.Mage = MageTactics{Target: 3, Style: 1, Safety: 2, Lead: 0, Risk: 15, Floor: 60, Resist: 70, Health: 80, Gate: 2, Reserve: 1, Combos: 0}
	e.Tactics.Spells[0] = SpellTactics{Target: 5, Safety: 2, Lead: 1, MinTargets: 6, Priority: 0, Combos: 2}
	if w.Hash() == hash {
		t.Fatal("tactical settings absent from hash")
	}
	hash = w.Hash()
	e.CastHistory = AutoCastHistory{Serial: 5, Tried: 1 << 1, LastSpell: 1, LastTarget: 2, Reason: CastRotate, Estimate: 30}
	e.CastHistory.Order[0] = 1
	if w.Hash() == hash {
		t.Fatal("rotation absent from hash")
	}
	desired := w.Hash()
	data := nstForm(t, w)
	var cold World
	cold.SetRules(w.Rules())
	if err := cold.UnmarshalBinary(data); err != nil || cold.Hash() != desired || cold.entities[0].Tactics != e.Tactics || cold.entities[0].CastHistory != e.CastHistory {
		t.Fatal("binary tactic continuation changed", err)
	}
	env, ok := readWrapper(data, autoTacticsFormVersion)
	if !ok {
		t.Fatal("no tactics wrapper")
	}
	mage := []byte{3, 1, 2, 0, 15, 60, 70, 80, 2, 1, 0}
	spell := []byte{5, 2, 1, 6, 0, 2}
	want := make([]byte, entityIndexLen+11+6*BookIDs+BookIDs+19)
	copy(want[entityIndexLen:], mage)
	copy(want[entityIndexLen+11:], spell)
	want[entityIndexLen+11+6*BookIDs] = 1
	copy(want[len(want)-19:], []byte{5, 0, 0, 0, 2, 0, 0, 0, 2, 0, 0, 0, 1, 0, CastRotate, 30, 0, 0, 0})
	if !bytes.Equal(env.section(), want) {
		t.Fatal("autocast tactics wire layout changed")
	}
	for _, offset := range []int{env.start, env.start + entityIndexLen, env.start + entityIndexLen + 11} {
		bad := bytes.Clone(data)
		bad[offset] = 255
		if err := cold.UnmarshalBinary(bad); err == nil || cold.Hash() != desired {
			t.Fatal("invalid tactical data accepted")
		}
	}
	if err := cold.UnmarshalBinary(before); err != nil || !bytes.Equal(nstForm(t, &cold), before) || cold.entities[0].Tactics != (AutoTactics{}) || cold.entities[0].CastHistory != (AutoCastHistory{}) {
		t.Fatal("an old save inherited newer tactics", err)
	}
	a := w.Actions()
	raw, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	var restored ActionContinuations
	if err := json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	if err := cold.RestoreActions(restored, nil); err != nil || cold.Hash() != desired {
		t.Fatal("SAV continuation changed", err)
	}
	if err := a.RemapActors(func(id EntityID, structure bool) (EntityID, error) {
		return id + 10, nil
	}); err != nil || a.Actors[0].CastHistory.LastTarget != 12 {
		t.Fatal("history retained another world's actor ID", err)
	}
	restored.Actors[0].CastHistory.Order[0] = 255
	if err := cold.RestoreActions(restored, nil); err == nil || cold.Hash() != desired {
		t.Fatal("invalid rotation entered play")
	}
	for _, target := range []any{new(AutoTactics), new(AutoCastHistory)} {
		if json.Unmarshal([]byte(`"AAAA"`), target) == nil || json.Unmarshal([]byte(`"`+string(bytes.Repeat([]byte("A"), 8192))+`"`), target) == nil {
			t.Fatal("unbounded automatic tactics carrier")
		}
	}
}

func TestAutomaticTacticsRotationLimitsSurviveOldAndNewSaves(t *testing.T) {
	w := acsWorld(t, Relations{}, 0, acsMask(1), 1)
	w.SetRules(w.Rules().WithPartyTactics())
	e := &w.entities[0]
	plain := nstForm(t, w)
	w.applyCommands([]Command{ConfigureTactic(1, 0, 12, 1), ConfigureTactic(1, 0, 13, 101)}, nil)
	only := nstForm(t, w)
	env, ok := readWrapper(only, rotationFormVersion)
	if !ok || !bytes.Equal(env.base(), plain) || !bytes.Equal(env.section(), []byte{0, 0, 0, 0, 1, 101}) {
		t.Fatal("custom limits changed the base world")
	}
	var back World
	back.SetRules(w.Rules())
	if err := back.UnmarshalBinary(only); err != nil || back.Hash() != w.Hash() {
		t.Fatal("standalone limits lost", err)
	}
	for _, limits := range [][2]byte{{0, 0}, {102, 0}, {1, 255}} {
		bad := bytes.Clone(only)
		copy(bad[env.start+entityIndexLen:], limits[:])
		if back.UnmarshalBinary(bad) == nil || back.Hash() != w.Hash() {
			t.Fatalf("malformed limits %v entered play", limits)
		}
	}
	e.Tactics.Mage.Target = TargetStrongest
	e.Tactics.Spells[0].Priority = 1
	e.CastHistory = AutoCastHistory{LastSpell: 1, Serial: 3}
	full := nstForm(t, w)
	if err := back.UnmarshalBinary(full); err != nil || back.Hash() != w.Hash() || back.entities[0].Tactics != e.Tactics {
		t.Fatal("spell settings or rotation limits lost", err)
	}
	legacy := make([]byte, 11+6*BookIDs)
	legacy[0], legacy[11+4] = TargetStrongest, 1
	encode := func(b []byte) []byte {
		raw, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	var loaded AutoTactics
	raw, err := json.Marshal(e.Tactics)
	if err != nil || !bytes.Equal(raw, encode(append(legacy, 1, 101))) || json.Unmarshal(raw, &loaded) != nil || loaded != e.Tactics {
		t.Fatal("new tactics failed to round trip")
	}
	for _, tail := range [][]byte{{1}, {0, 0}, {0, 102}, {1, 101, 0}} {
		if json.Unmarshal(encode(append(legacy, tail...)), &loaded) == nil || loaded != e.Tactics {
			t.Fatalf("malformed SAV limits %v entered play", tail)
		}
	}
	if err := json.Unmarshal(encode(legacy), &loaded); err != nil {
		t.Fatal(err)
	}
	defaults := loaded.Mage.ResolvedValues()
	if defaults[11] != 10 || defaults[12] != 25 || loaded.Mage.Target != TargetStrongest || loaded.Spells[0].Priority != 1 {
		t.Fatal("old SAV inherited custom limits or lost an override")
	}
	if raw, err := json.Marshal(loaded); err != nil || !bytes.Equal(raw, encode(legacy)) {
		t.Fatal("default limits changed old SAV bytes")
	}
	e.Tactics = loaded
	old := nstForm(t, w)
	if err := back.UnmarshalBinary(old); err != nil || back.entities[0].Tactics != loaded || back.Hash() != w.Hash() {
		t.Fatal("old world inherited custom limits", err)
	}
}

func TestAutomaticTacticsHidingFlags(t *testing.T) {
	w := acsWorld(t, Relations{}, 0, acsMask(1), 1)
	w.SetRules(w.Rules().WithPartyTactics())
	e := &w.entities[0]
	for _, combos := range []uint8{0, 1} {
		e.Tactics.Mage = MageTactics{Combos: combos, Position: PositionManeuver, EscortDistance: 10}
		before := w.Hash()
		w.applyCommands([]Command{ConfigureTactic(1, 0, 14, 1)}, nil)
		if w.Hash() == before || e.Tactics.Mage.Combos != combos {
			t.Fatal("hiding failed to change the hash independently")
		}
		raw, err := json.Marshal(e.Tactics)
		var loaded AutoTactics
		if err != nil || json.Unmarshal(raw, &loaded) != nil || loaded != e.Tactics {
			t.Fatal("mage flags failed to round trip")
		}
		row := e.Tactics.appendBase(nil)
		row[mageFlags] |= 3 << 2
		if loaded.readBase(row) {
			t.Fatal("unknown position accepted")
		}
		row[mageFlags] = 11 << 4
		if loaded.readBase(row) {
			t.Fatal("invalid escort distance accepted")
		}
	}
}

func TestConfigureTacticHidingScope(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w, hide := staffDuel(t, second, 8)
		e := &w.entities[0]
		e.KnownSpells |= 1 << hide.ID
		id := SpellID(hide.ID)
		edits := []Command{ConfigureTactic(1, id, 7, 2), ConfigureTactic(1, id, 8, 1), ConfigureTactic(1, id, 9, 1)}
		preview := *e
		for _, edit := range edits {
			if !preview.ApplyAutocast(w, edit) {
				t.Fatalf("hiding option refused: %+v", edit)
			}
		}
		w.applyCommands(edits, nil)
		if e.Tactics != preview.Tactics || e.Tactics.Spells[id-1] != (SpellTactics{HidingTarget: 2, HidingDanger: 1, OnMove: 1}) {
			t.Fatal("hiding preview and command disagree")
		}
		hash := w.Hash()
		for _, invalid := range []Command{
			ConfigureTactic(1, id, 7, 3), ConfigureTactic(1, id, 8, 2), ConfigureTactic(1, id, 10, 0),
			ConfigureTactic(1, 1, 7, 1), ConfigureTactic(1, 1, 8, 1),
		} {
			if e.ApplyAutocast(w, invalid) || hash != w.Hash() {
				t.Fatalf("invalid hiding option accepted: %+v", invalid)
			}
		}
		w.applyCommands([]Command{ConfigureTactic(1, id, 0, 0)}, nil)
		if e.Tactics != (AutoTactics{}) {
			t.Fatal("hiding options survived a spell reset")
		}
	})
}

func TestAutomaticTacticsHidingSpellFlags(t *testing.T) {
	hide := hidingRule(false)
	w := acsWorld(t, Relations{}, 0, acsMask(hide.ID), hide.ID)
	e := &w.entities[0]
	spell := &e.Tactics.Spells[hide.ID-1]
	spell.Priority = 1
	legacy := nstForm(t, w)
	hash := w.Hash()
	spell.HidingTarget = 2
	if hash == w.Hash() {
		t.Fatal("hiding target absent from hash")
	}
	hash = w.Hash()
	spell.HidingDanger = 1
	if hash == w.Hash() {
		t.Fatal("hiding trigger absent from hash")
	}
	data := nstForm(t, w)
	env, ok := readWrapper(data, autoTacticsFormVersion)
	offset := 11 + 6*int(hide.ID-1) + 4
	if !ok || env.section()[entityIndexLen+offset] != 13 {
		t.Fatal("hiding flags changed the spell layout")
	}
	spell.OnMove = 1
	data = nstForm(t, w)
	env, ok = readWrapper(data, autoTacticsFormVersion)
	if !ok || env.section()[entityIndexLen+offset] != 29 {
		t.Fatal("cast on the move changed the other spell flags")
	}
	var back World
	back.SetRules(w.Rules())
	if err := back.UnmarshalBinary(data); err != nil || back.Hash() != w.Hash() || back.entities[0].Tactics != e.Tactics {
		t.Fatal("hiding options lost in the binary form", err)
	}
	var loaded AutoTactics
	raw, err := json.Marshal(e.Tactics)
	if err != nil || json.Unmarshal(raw, &loaded) != nil || loaded != e.Tactics {
		t.Fatal("hiding options lost in SAV")
	}
	for _, invalid := range []byte{6, 32, 255} {
		bad := bytes.Clone(data)
		bad[env.start+entityIndexLen+offset] = invalid
		if back.UnmarshalBinary(bad) == nil || back.Hash() != w.Hash() {
			t.Fatalf("invalid world spell flags accepted: %d", invalid)
		}
		row := e.Tactics.appendBase(nil)
		row[offset] = invalid
		raw, err := json.Marshal(row)
		if err != nil || json.Unmarshal(raw, &loaded) == nil || loaded != e.Tactics {
			t.Fatalf("invalid SAV spell flags accepted: %d", invalid)
		}
	}
	if err := back.UnmarshalBinary(legacy); err != nil || back.entities[0].Tactics.Spells[hide.ID-1] != (SpellTactics{Priority: 1}) || !bytes.Equal(nstForm(t, &back), legacy) {
		t.Fatal("legacy priority changed or inherited hiding options", err)
	}
}

func TestAutomaticTacticsActorIdentity(t *testing.T) {
	w := acsWorld(t, Relations{}, 0, acsMask(1), 1, acsUnit(2, 2, 4, 50))
	w.entities[0].CastHistory = AutoCastHistory{LastSpell: 1, LastTarget: 2, Reason: CastDamage}
	if err := w.RestoreActorIdentities(map[EntityID]EntityID{1: 1, 2: 0}, nil); err != nil {
		t.Fatal(err)
	}
	if w.entities[1].CastHistory.LastTarget != 0 {
		t.Fatal("loaded cast target did not move to actor zero")
	}
	if err := w.RestoreActorIdentities(map[EntityID]EntityID{1: 1, 0: 2}, nil); err != nil {
		t.Fatal(err)
	}
	if e := w.entities[0]; e.CastHistory.LastTarget != 2 || departedEntity(e).CastHistory != (AutoCastHistory{}) {
		t.Fatal("target identity leaked or was lost")
	}
}

func TestPartyFormBeforePositionLayers(t *testing.T) {
	for _, first := range []byte{173, 180} {
		testEarlierPartyForm(t, first)
	}
}

func testEarlierPartyForm(t *testing.T, first byte) {
	t.Helper()
	w := acsWorld(t, Relations{}, 0, acsMask(1, 6), 1)
	enableBookSpells(t, w, 1, 6)
	e := &w.entities[0]
	e.Tactics.Mage.Target = 3
	e.WeaponPractice[1] = 9
	form := nstForm(t, w)
	legacy := bytes.Clone(form)
	at, end := 0, len(legacy)
	for _, f := range []struct {
		version byte
		offset  byte
		tag     string
	}{{weaponPracticeFormVersion, 3, "WXP1"}, {autoTacticsFormVersion, 1, "ACT1"}, {autoSpellsFormVersion, 0, "ASP1"}} {
		if legacy[at] != f.version || string(legacy[end-4:end]) != f.tag {
			t.Fatalf("expected %s at %d, got %d %q", f.tag, end, legacy[at], legacy[end-4:end])
		}
		env, ok := readWrapper(legacy[:end], f.version)
		if !ok {
			t.Fatal("invalid fixture")
		}
		legacy[at] = first + f.offset
		at, end = end-5, env.start
	}
	copyOfLegacy := bytes.Clone(legacy)
	var cold World
	cold.SetRules(w.Rules())
	if err := cold.UnmarshalBinary(legacy); err != nil || !bytes.Equal(form, nstForm(t, &cold)) || !bytes.Equal(legacy, copyOfLegacy) || HasStructureBlockingForm(form) != HasStructureBlockingForm(legacy) || CheckSaveForm(legacy) != nil {
		t.Fatal("migration failed or changed the source", err)
	}
	legacy[0] = first + 4
	if cold.UnmarshalBinary(legacy) == nil {
		t.Fatal("accepted a different tag under the same legacy version")
	}
}
