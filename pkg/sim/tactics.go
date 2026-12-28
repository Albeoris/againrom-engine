package sim

type MageTactics struct {
	Target, Style, Safety, Lead              uint8
	Risk, Floor, Resist, Health, Gate        uint8
	Reserve, Combos                          uint8
	BalancedLoss, TrainingLoss               uint8
	PreserveHiding, Position, EscortDistance uint8
}

type SpellTactics struct {
	Target, Safety, Lead, MinTargets, Priority, Combos uint8
	HidingTarget, HidingDanger, OnMove                 uint8
}

type AutoTactics struct {
	Mage   MageTactics
	Spells [BookIDs]SpellTactics
}

type AutoCastHistory struct {
	Order      [BookIDs]uint8
	Serial     uint32
	Tried      uint32
	LastTarget EntityID
	LastSpell  uint16
	Reason     uint8
	Estimate   int32
}

const (
	TargetAutomatic = iota
	TargetThreatSelf
	TargetThreatMages
	TargetStrongest
	TargetLowestHP
	TargetMostWounded
	TargetCasters
	TargetRanged
	TargetCrowd
	TargetFocus
)

const (
	PositionStationary = iota
	PositionAssist
	PositionManeuver
)

const (
	StyleBalanced = iota
	StyleMaximum
	StyleTraining
	StyleEconomy
)

const (
	CastHeal = iota + 1
	CastWard
	CastControl
	CastFinish
	CastDamage
	CastCrowd
	CastBlind
	CastRotate
	CastSupport
	CastEconomy
	CastThreat
	CastEscape
)

func (m MageTactics) Valid() bool {
	return m.Target <= TargetFocus && m.Style <= StyleEconomy && m.Safety <= 2 && m.Lead <= 2 &&
		m.Risk <= 100 && m.Floor <= 100 && m.Resist <= 100 && m.Health <= 100 && m.Gate <= 3 && m.Reserve <= 1 && m.Combos <= 1 &&
		m.BalancedLoss <= 101 && m.TrainingLoss <= 101 && m.PreserveHiding <= 1 && m.Position <= PositionManeuver && m.EscortDistance <= 10
}

// Zero selects the style default. Explicit limits store percent plus one.
func (m MageTactics) rotationMargin(style uint8) uint8 {
	switch style {
	case StyleBalanced:
		if m.BalancedLoss == 0 {
			return 10
		}
		return m.BalancedLoss - 1
	case StyleTraining:
		if m.TrainingLoss == 0 {
			return 25
		}
		return m.TrainingLoss - 1
	default:
		return 0
	}
}

const (
	hideAllies = iota
	hideSelf
	hideMages
)

func (t *AutoTactics) spell(id uint16) SpellTactics {
	if id == 0 || id > BookIDs {
		return SpellTactics{}
	}
	return t.Spells[id-1]
}

func (s SpellTactics) Valid() bool {
	return s.Target <= TargetFocus+1 && s.Safety <= 3 && s.Lead <= 3 && s.MinTargets <= 20 && s.Priority <= 1 && s.Combos <= 2 &&
		s.HidingTarget <= hideMages && s.HidingDanger <= 1 && s.OnMove <= 1
}

func (t AutoTactics) Valid() bool {
	if !t.Mage.Valid() {
		return false
	}
	for _, s := range t.Spells {
		if !s.Valid() {
			return false
		}
	}
	return true
}

func (h AutoCastHistory) Valid() bool {
	if h.LastSpell > BookIDs || h.Reason > CastEscape || h.Estimate < 0 || h.Tried&^bookIDMask != 0 {
		return false
	}
	var seen uint32
	for i, id := range h.Order {
		if id == 0 {
			continue
		}
		if id > BookIDs || i > 0 && h.Order[i-1] == 0 || seen&(1<<id) != 0 {
			return false
		}
		seen |= 1 << id
	}
	return true
}

func (m MageTactics) WithSpell(s SpellTactics) MageTactics {
	for _, choice := range []struct {
		setting  *uint8
		override uint8
	}{{&m.Target, s.Target}, {&m.Safety, s.Safety}, {&m.Lead, s.Lead}, {&m.Combos, s.Combos}} {
		if choice.override > 0 {
			*choice.setting = choice.override - 1
		}
	}
	defaults := [4]uint8{10, 60, 70, 80}
	if m.Safety == 2 {
		defaults = [4]uint8{25, 35, 50, 60}
	}
	for i, field := range []*uint8{&m.Risk, &m.Floor, &m.Resist, &m.Health} {
		if *field == 0 {
			*field = defaults[i]
		}
	}
	return m
}

func TacticalAttack(rule SpellRule) bool {
	return attacksFoes(rule)
}

// Fire Sacrifice consumes both pools regardless of the book cost.
func TacticalSacrifice(rule SpellRule) bool {
	return areaRow(rule.arm()).sacrifice
}

func TacticalArea(rule SpellRule) bool {
	return rule.Area && attacksFoes(rule)
}

func TacticalWall(rule SpellRule) bool {
	return TacticalArea(rule) && areaArmBlocks(rule.arm())
}

func TacticalLead(rule SpellRule) bool {
	return TacticalArea(rule) && !TacticalWall(rule)
}

func TacticalOverlap(rule SpellRule) bool {
	return TacticalArea(rule) && (areaArmClearsLayers(rule.arm()) && !TacticalWall(rule) || areaRow(rule.arm()).poison)
}
