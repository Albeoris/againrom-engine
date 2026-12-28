package sim

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"fmt"
)

const (
	autoTacticsFormVersion byte = 182
	rotationFormVersion    byte = 185
	baseMageFields              = 11
	mageFlags                   = baseMageFields - 1
	baseSpellFields             = 6
	spellFlags                  = 4
	baseTacticsSize             = baseMageFields + BookIDs*baseSpellFields
	rotationFields              = 2
)

// The original tactics row and old SAV payloads share the same prefix.
// Optional rotation limits follow it in SAV and occupy their own world rows.
func (t AutoTactics) appendBase(b []byte) []byte {
	mage := t.Mage.Values()
	mage[mageFlags] = t.Mage.Combos | t.Mage.PreserveHiding<<1 | t.Mage.Position<<2 | t.Mage.EscortDistance<<4
	b = append(b, mage[:baseMageFields]...)
	for _, s := range t.Spells {
		values := s.Values()
		values[spellFlags] = s.Priority | s.HidingTarget<<1 | s.HidingDanger<<3 | s.OnMove<<4
		b = append(b, values[:baseSpellFields]...)
	}
	return b
}

func (t *AutoTactics) readBase(row []byte) bool {
	if len(row) != baseTacticsSize {
		return false
	}
	fields := t.Mage.fields()
	for i, v := range row[:mageFlags] {
		*fields[i] = v
	}
	flags := row[mageFlags]
	t.Mage.Combos, t.Mage.PreserveHiding = flags&1, flags>>1&1
	t.Mage.Position, t.Mage.EscortDistance = flags>>2&3, flags>>4
	row = row[baseMageFields:]
	for i := range t.Spells {
		s := &t.Spells[i]
		fields := s.fields()
		for j, v := range row[:baseSpellFields] {
			*fields[j] = v
		}
		flags := row[spellFlags]
		s.Priority, s.HidingTarget, s.HidingDanger, s.OnMove = flags&1, flags>>1&3, flags>>3&1, flags>>4
		row = row[baseSpellFields:]
	}
	return t.Valid()
}

func (m MageTactics) hasRotationLimits() bool {
	return m.BalancedLoss != 0 || m.TrainingLoss != 0
}

func (m MageTactics) appendRotation(b []byte) []byte {
	return append(b, m.BalancedLoss, m.TrainingLoss)
}

func (m *MageTactics) readRotation(row []byte) bool {
	m.BalancedLoss, m.TrainingLoss = row[0], row[1]
	return m.hasRotationLimits() && m.Valid()
}

func tacticBytes(raw []byte, size, extra int) ([]byte, error) {
	if len(raw) != base64.StdEncoding.EncodedLen(size)+2 && len(raw) != base64.StdEncoding.EncodedLen(size+extra)+2 || raw[0] != '"' {
		return nil, fmt.Errorf("sim: invalid autocast tactics size")
	}
	var data []byte
	if err := json.Unmarshal(raw, &data); err != nil {
		return nil, err
	}
	if len(data) != size && len(data) != size+extra {
		return nil, fmt.Errorf("sim: invalid autocast tactics size")
	}
	return data, nil
}

func (t AutoTactics) MarshalJSON() ([]byte, error) {
	if !t.Valid() {
		return nil, fmt.Errorf("sim: invalid autocast tactics")
	}
	data := t.appendBase(nil)
	if t.Mage.hasRotationLimits() {
		data = t.Mage.appendRotation(data)
	}
	return json.Marshal(data)
}

func (t *AutoTactics) UnmarshalJSON(raw []byte) error {
	data, err := tacticBytes(raw, baseTacticsSize, rotationFields)
	if err != nil {
		return err
	}
	var value AutoTactics
	if !value.readBase(data[:baseTacticsSize]) || len(data) > baseTacticsSize && !value.Mage.readRotation(data[baseTacticsSize:]) {
		return fmt.Errorf("sim: invalid autocast tactics")
	}
	*t = value
	return nil
}

func (h AutoCastHistory) MarshalJSON() ([]byte, error) {
	if !h.Valid() {
		return nil, fmt.Errorf("sim: invalid autocast history")
	}
	raw, err := binary.Append(nil, binary.LittleEndian, h)
	if err != nil {
		return nil, err
	}
	return json.Marshal(raw)
}

func (h *AutoCastHistory) UnmarshalJSON(raw []byte) error {
	var value AutoCastHistory
	data, err := tacticBytes(raw, binary.Size(value), 0)
	if err != nil {
		return err
	}
	if _, err := binary.Decode(data, binary.LittleEndian, &value); err != nil || !value.Valid() {
		return fmt.Errorf("sim: invalid autocast history")
	}
	*h = value
	return nil
}

var autoTacticsRows = entityFact{
	version: autoTacticsFormVersion,
	what:    "autocast tactics",
	size:    entityIndexLen + baseTacticsSize + binary.Size(AutoCastHistory{}),
	held: func(w *World, i int) bool {
		e := &w.entities[i]
		t := e.Tactics
		t.Mage.BalancedLoss, t.Mage.TrainingLoss = 0, 0
		return t != (AutoTactics{}) || e.CastHistory != (AutoCastHistory{})
	},
	put: func(e *Entity, b []byte) []byte {
		b = e.Tactics.appendBase(b)
		b, _ = binary.Append(b, binary.LittleEndian, e.CastHistory)
		return b
	},
	take: func(_ *World, e *Entity, row []byte) bool {
		if !e.Tactics.readBase(row[:baseTacticsSize]) {
			return false
		}
		_, err := binary.Decode(row[baseTacticsSize:], binary.LittleEndian, &e.CastHistory)
		return err == nil && e.validAutoSpells()
	},
}.section()

var rotationRows = entityFact{
	version: rotationFormVersion,
	what:    "autocast rotation limits",
	size:    entityIndexLen + rotationFields,
	held: func(w *World, i int) bool {
		return w.entities[i].Tactics.Mage.hasRotationLimits()
	},
	put: func(e *Entity, b []byte) []byte {
		return e.Tactics.Mage.appendRotation(b)
	},
	take: func(_ *World, e *Entity, row []byte) bool {
		return e.Tactics.Mage.readRotation(row)
	},
}.section()
