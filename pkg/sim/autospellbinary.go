package sim

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
)

const autoSpellsFormVersion byte = 181

type actionSpellThreat [4]uint8

func (s *actionSpellThreat) UnmarshalJSON(raw []byte) error {
	ticks, err := currentROM2Rows[*uint8](raw, len(s))
	if err != nil || len(ticks) != len(s) {
		return fmt.Errorf("sim: invalid automatic spell threat count")
	}
	var next actionSpellThreat
	for i, value := range ticks {
		if value == nil {
			return fmt.Errorf("sim: missing automatic spell threat %d", i+1)
		}
		next[i] = *value
	}
	*s = next
	return nil
}

func (s AutoSpellSettings) ValidFor(primary uint16) bool {
	return s == (AutoSpellSettings{}) || s.Valid() && s.Primary() == primary
}

func (e *Entity) validAutoSpells() bool {
	for _, ticks := range e.SpellThreat {
		if ticks > SpellThreatTicks {
			return false
		}
	}
	return e.AutoSpells.ValidFor(e.AutoSpell) && e.Tactics.Valid() && e.CastHistory.Valid()
}

func (s AutoSpellSettings) MarshalJSON() ([]byte, error) {
	if !s.Valid() {
		return nil, fmt.Errorf("sim: invalid automatic spells")
	}
	var slots [BookIDs]uint32
	for i, row := range s {
		slots[i] = row.Bits()
	}
	return json.Marshal(slots)
}

func (s *AutoSpellSettings) UnmarshalJSON(raw []byte) error {
	slots, err := currentROM2Rows[*uint32](raw, len(s))
	if err != nil || len(slots) != len(s) {
		return fmt.Errorf("sim: invalid automatic spell slot count")
	}
	var next AutoSpellSettings
	for i, bits := range slots {
		if bits == nil {
			return fmt.Errorf("sim: missing automatic spell %d", i+1)
		}
		row, ok := AutoSpellRuleFromBits(*bits)
		if !ok {
			return fmt.Errorf("sim: invalid automatic spell %d", i+1)
		}
		next[i] = row
	}
	*s = next
	return nil
}

var autoSpellsRows = entityFact{
	version: autoSpellsFormVersion,
	what:    "automatic spells",
	size:    entityIndexLen + 4 + 4*BookIDs,
	held: func(w *World, i int) bool {
		e := &w.entities[i]
		return e.SpellThreat != ([4]uint8{}) || e.AutoSpells != (AutoSpellSettings{})
	},
	put: func(e *Entity, b []byte) []byte {
		b = append(b, e.SpellThreat[:]...)
		for _, row := range e.AutoSpells {
			b = binary.LittleEndian.AppendUint32(b, row.Bits())
		}
		return b
	},
	take: func(_ *World, e *Entity, row []byte) bool {
		copy(e.SpellThreat[:], row)
		for i := range e.AutoSpells {
			rule, ok := AutoSpellRuleFromBits(binary.LittleEndian.Uint32(row[4+4*i:]))
			if !ok {
				return false
			}
			e.AutoSpells[i] = rule
		}
		return e.validAutoSpells()
	},
}.section()
