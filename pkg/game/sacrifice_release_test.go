package game

import (
	"testing"

	"againrom/internal/firstgame"
	"againrom/pkg/mapload"
	"againrom/pkg/rules"
	"againrom/pkg/sim"
)

func TestReleaseFireSacrificeFinishesBothRings(t *testing.T) {
	firstgame.SkipOnSecondGame(t)
	f := releaseFront(t)
	game := mapload.SpellGameOf(f.Table)
	number, ok := rules.SpellNumber(game, "Fire_Sacrifice")
	if !ok {
		t.Fatal("missing Fire Sacrifice")
	}
	heal, ok := rules.SpellNumber(game, "Heal")
	if !ok {
		t.Fatal("missing Heal")
	}
	spells := mapload.SpellRules(f.Table)
	mage := sim.Entity{ID: 1, Owner: sim.SelfSlot, X: 20, Y: 20, TokenSize: 1, Humanoid: true, HP: 100, MaxHP: 100, Mana: 90, MaxMana: 90, Mind: 30, ScanRange: 12, KnownSpells: 1<<number | 1<<heal}
	near := sim.Entity{ID: 2, Owner: 2, X: 20, Y: 21, TokenSize: 1, HP: 189, MaxHP: 189, DyingTime: 200}
	var relations sim.Relations
	relations.Set(mage.Owner, near.Owner, 1)
	relations.Set(near.Owner, mage.Owner, 1)
	for _, tc := range []struct {
		name  string
		y, hp int32
		cast  bool
	}{
		{"both rings lethal", 21, 94, true},
		{"second target only downed", 21, 95, false},
		{"outside the second ring", 22, 94, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			far := sim.Entity{ID: 3, Owner: near.Owner, X: 22, Y: tc.y, TokenSize: 1, HP: tc.hp, MaxHP: tc.hp, Protection: [5]int32{50}, DyingTime: 200}
			w, err := sim.NewStockedSpelledWorld(9, sim.Bounds{Width: 48, Height: 48}, sim.ModeCanonical, sim.Terrain{}, []sim.Entity{mage, near, far}, nil, relations, nil, nil, spells)
			if err != nil {
				t.Fatal(err)
			}
			w.SetRules(w.Rules().WithPartyTactics())
			w.SeatHuman(mage.Owner)
			w.SeatHuman(near.Owner)
			if row, ok := w.Spell(uint32(heal)); !ok || !row.Restorative || row.ManaCost <= 0 {
				t.Fatal("expected a paid Heal")
			}
			sim.Step(w, []sim.Command{
				sim.ConfigureAutocast(mage.ID, sim.SpellID(heal), sim.AutoSpellRule{Enabled: true, Priority: 1, EmergencyHP: 50, FinishHeal: true}),
				sim.ConfigureAutocast(mage.ID, sim.SpellID(number), sim.AutoSpellRule{Enabled: true, Priority: 9}),
				sim.ConfigureTactic(mage.ID, sim.SpellID(number), 5, 1),
			})
			if caster := entityByID(t, w, mage.ID); !caster.AutoSpellEnabled(uint16(number)) || !caster.AutoSpellEnabled(uint16(heal)) || caster.Tactics.Mage.Reserve != 0 || caster.Tactics.Spells[number-1].Priority != 1 {
				t.Fatal("the book did not arm Fire Sacrifice and Heal with the default reserve")
			}
			released := 0
			for tick := 1; tick <= 48; tick++ {
				report := sim.StepReported(w, nil)
				caster := entityByID(t, w, mage.ID)
				if len(report.Casts) != 0 {
					event := report.Casts[0]
					if !tc.cast || released != 0 || event.Spell != uint16(number) || event.Caster != mage.ID || event.Target != mage.ID || event.AtCell {
						t.Fatalf("unexpected cast on step %d: %+v", tick, event)
					}
					released = tick
				}
				if released == 0 {
					if caster.HP != mage.HP || caster.Mana != mage.Mana || !tc.cast && len(report.CastStarts) != 0 {
						t.Fatalf("unsafe preparation or payment on step %d: %d HP, %d mana", tick, caster.HP, caster.Mana)
					}
					continue
				}
				first, second := entityByID(t, w, near.ID), entityByID(t, w, far.ID)
				elapsed := tick - released
				if caster.HP != 1 || caster.Mana != 0 || first.Dead() != (elapsed >= 1) || second.Dead() != (elapsed >= 4) {
					t.Fatalf("step %d after release: %d HP, %d mana, targets %d and %d HP", elapsed, caster.HP, caster.Mana, first.HP, second.HP)
				}
				if elapsed == 4 {
					return
				}
			}
			if tc.cast {
				t.Fatal("the automatic sacrifice did not complete both waves")
			}
		})
	}
}
