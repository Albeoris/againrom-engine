package sim

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestAutoSpellsFormKeepsSettingsAndThreat(t *testing.T) {
	w := acsWorld(t, Relations{}, AutoCastOwn|AutoCastMinimum, acsMask(1, 6), 1, acsUnit(2, SelfSlot, 4, 60))
	legacy := nstForm(t, w)
	var cold World
	if err := cold.UnmarshalBinary(legacy); err != nil || cold.entities[0].AutoSpell != 1 || cold.entities[0].AutoSpells != (AutoSpellSettings{}) || !bytes.Equal(legacy, nstForm(t, &cold)) {
		t.Fatal("single-spell world changed on reload", err)
	}
	e := &w.entities[0]
	e.AutoSpells[0] = AutoSpellRule{Enabled: true, Priority: 1, Reserve: 20, Percent: true}
	e.AutoSpells[5] = AutoSpellRule{Enabled: true, Priority: 2, EmergencyHP: 45}
	e.AutoSpell = e.AutoSpells.Primary()
	if w.Hash() == cold.Hash() {
		t.Fatal("armed rows absent from the hash")
	}
	before := w.Hash()
	e.AutoSpells[0].Reserve++
	if before == w.Hash() {
		t.Fatal("mana reserve absent from the hash")
	}
	before = w.Hash()
	w.entities[1].SpellThreat = [4]uint8{1, 2, 0, SpellThreatTicks}
	if before == w.Hash() {
		t.Fatal("threat absent from the hash")
	}
	e.HasAttackTarget, e.AttackTargetKind, e.AttackTarget = true, AttackTargetUnit, 2
	e.AttackPhase, e.AttackCountdown, e.HeldCastSpell, e.HeldCastLevel = AttackCasting, 1, 1, 7
	raw := nstForm(t, w)
	if err := CheckSaveForm(raw); err != nil {
		t.Fatal(err)
	}
	if err := cold.UnmarshalBinary(raw); err != nil || cold.Hash() != w.Hash() || cold.entities[0].AutoSpells != e.AutoSpells || cold.entities[1].SpellThreat != w.entities[1].SpellThreat {
		t.Fatal("multi-spell world changed on reload", err)
	}
	if got := cold.entities[0]; got.HeldCastSpell != 1 || got.HeldCastLevel != 7 {
		t.Fatal("automatic spells replaced the staff cast in progress")
	}
	env, ok := readWrapper(raw, autoSpellsFormVersion)
	if !ok {
		t.Fatal("missing automatic spells")
	}
	for _, offset := range []int{env.start, env.start + entityIndexLen, env.start + autoSpellsRows.size - 1} {
		bad := bytes.Clone(raw)
		bad[offset] = 255
		if err := cold.UnmarshalBinary(bad); err == nil || cold.Hash() != w.Hash() {
			t.Fatalf("malformed automatic spell at %d was not refused atomically", offset)
		}
	}
}

func TestAutoSpellsActionValidation(t *testing.T) {
	w := acsWorld(t, Relations{}, 0, acsMask(1, 6), 1)
	before := w.Hash()
	a := w.Actions()
	a.Actors[0].AutoSpells[5] = AutoSpellRule{Enabled: true, Priority: 1, EmergencyHP: 40}
	if err := w.RestoreActions(a, nil); err == nil || w.Hash() != before {
		t.Fatal("settings disagreeing with the armed spell entered play")
	}
	a.Actors[0].AutoSpell = 6
	a.Actors[0].SpellThreat[0] = SpellThreatTicks + 1
	if err := w.RestoreActions(a, nil); err == nil || w.Hash() != before {
		t.Fatal("out-of-range threat entered play")
	}
	a.Actors[0].SpellThreat[0] = 1
	if err := w.RestoreActions(a, nil); err != nil || w.Hash() == before {
		t.Fatal("valid settings refused", err)
	}
	raw, err := json.Marshal(a.Actors[0].AutoSpells)
	if err != nil {
		t.Fatal(err)
	}
	var decoded AutoSpellSettings
	if err := json.Unmarshal(raw, &decoded); err != nil || decoded != a.Actors[0].AutoSpells {
		t.Fatal("settings changed in the SAV carrier", err)
	}
	if err := json.Unmarshal(append(raw[:len(raw)-1], ',', '1', ']'), &decoded); err == nil {
		t.Fatal("oversized spell collection entered play")
	}
	if err := json.Unmarshal([]byte(`{"SpellThreat":[1,2,3,4,5]}`), &ActorContinuation{}); err == nil {
		t.Fatal("oversized threat collection entered play")
	}
	for _, invalid := range [][]byte{
		[]byte(`{"SpellThreat":[1,null,3,4]}`),
		[]byte(`{"AutoSpells":[` + string(bytes.Repeat([]byte("0,"), BookIDs-1)) + `null]}`),
	} {
		if err := json.Unmarshal(invalid, &ActorContinuation{}); err == nil {
			t.Errorf("missing numeric slot accepted: %s", invalid)
		}
	}
}
