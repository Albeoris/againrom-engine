package sim

const autoTacticEdit = 1 << 25

func (m *MageTactics) fields() [16]*uint8 {
	return [16]*uint8{&m.Target, &m.Style, &m.Safety, &m.Lead, &m.Risk, &m.Floor, &m.Resist, &m.Health, &m.Gate, &m.Reserve, &m.Combos, &m.BalancedLoss, &m.TrainingLoss, &m.PreserveHiding, &m.Position, &m.EscortDistance}
}

func (s *SpellTactics) fields() [9]*uint8 {
	return [9]*uint8{&s.Target, &s.Safety, &s.Lead, &s.MinTargets, &s.Priority, &s.Combos, &s.HidingTarget, &s.HidingDanger, &s.OnMove}
}

func (m MageTactics) Values() (values [16]uint8) {
	for i, field := range m.fields() {
		values[i] = *field
	}
	return values
}

func (m MageTactics) ResolvedValues() [16]uint8 {
	v := m.WithSpell(SpellTactics{}).Values()
	v[11] = m.rotationMargin(StyleBalanced)
	v[12] = m.rotationMargin(StyleTraining)
	v[15] = m.escortRange()
	return v
}

func (s SpellTactics) Values() (values [9]uint8) {
	for i, field := range s.fields() {
		values[i] = *field
	}
	return values
}

func (e *Entity) applyTactic(w *World, c Command) bool {
	if c.X < 0 || c.X > BookIDs || c.Spell != 0 {
		return false
	}
	field, value := uint8(c.Y>>8), uint8(c.Y)
	if field == 0 && value != 0 {
		return false
	}
	next := e.Tactics
	mage := next.Mage.fields()
	fields := mage[:]
	if c.X != 0 {
		if field != 0 {
			rule, known := w.bookSpell(*e, uint32(c.X))
			if !known || !CastsUnbidden(rule) || (field == 7 || field == 8) && !rule.runsArm(hidingArm) || field == 9 && TacticalSacrifice(rule) {
				return false
			}
		}
		spell := next.Spells[c.X-1].fields()
		fields = spell[:]
	} else if field != 0 && (e.Book.State == BookAbsent || e.KnownSpells == 0) {
		if field != 14 && field != 16 || !e.Humanoid || !w.playerControlledSlot(e.Owner) {
			return false
		}
	}
	if int(field) > len(fields) {
		return false
	}
	if field == 0 {
		for _, option := range fields {
			*option = 0
		}
	} else {
		*fields[field-1] = value
	}
	if !next.Valid() {
		return false
	}
	e.Tactics = next
	return true
}
