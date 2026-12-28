package sim

import "testing"

func TestPreserveHidingFollowsTheCasterAndTheRecipient(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w, hide := staffDuel(t, second, 8)
		fighter := &w.entities[2]
		fighter.Humanoid, fighter.Book.State = true, BookAbsent
		w.applyCommands([]Command{ConfigureTactic(1, 0, 14, 1)}, nil)
		if !w.attachEffect(3, 1, hide, EffectInvisible, 1, 120, EffectDuration) || !w.preserveHiding(2) || fighter.Tactics != (AutoTactics{}) {
			t.Fatal("the mage failed to protect his own fighter for the effect")
		}
		if !w.attachEffect(2, 1, hide, EffectInvisible, 1, 120, EffectDuration) || w.preserveHiding(1) {
			t.Fatal("another player's fighter inherited the caster's rule")
		}
		if !w.attachEffect(3, 2, hide, EffectInvisible, 1, 180, EffectDuration) || w.preserveHiding(2) {
			t.Fatal("renewal retained the previous caster's rule")
		}
		preview := *fighter
		if preview.ApplyAutocast(w, ConfigureTactic(3, 0, 13, 1)) || preview.ApplyAutocast(w, ConfigureTactic(3, 0, 14, 2)) || !preview.ApplyAutocast(w, ConfigureTactic(3, 0, 14, 1)) {
			t.Fatal("a fighter without a book did not accept just the personal hiding rule")
		}
		w.applyCommands([]Command{ConfigureTactic(3, 0, 14, 1)}, nil)
		if fighter.Tactics != preview.Tactics || !w.preserveHiding(2) {
			t.Fatal("personal hiding did not apply to a spell from another player")
		}
		w.applyCommands([]Command{ConfigureTactic(3, 0, 14, 0)}, nil)
		if w.preserveHiding(2) || !w.attachEffect(3, 1, hide, EffectInvisible, 1, 240, EffectDuration) || !w.preserveHiding(2) {
			t.Fatal("renewal did not follow the latest caster")
		}
		var back World
		back.SetRules(w.Rules())
		if err := back.UnmarshalBinary(nstForm(t, w)); err != nil || back.Hash() != w.Hash() || !back.preserveHiding(2) {
			t.Fatal("lost the hiding source on load", err)
		}
		for i := range back.attached {
			back.attached[i].Caster, back.attached[i].HasCaster = 0, false
		}
		if back.preserveHiding(2) {
			t.Fatal("an anonymous effect inherited a caster's rule")
		}
		if err := back.RestoreActions(w.Actions(), nil); err != nil || !back.preserveHiding(2) || back.Hash() != w.Hash() {
			t.Fatal("the SAV action continuation lost the caster", err)
		}
		back.applyCommands([]Command{ConfigureTactic(1, 0, 14, 0)}, nil)
		if back.preserveHiding(2) || !back.invisible(2) {
			t.Fatal("the caster's setting did not release a hidden ally after load")
		}
		back.applyCommands([]Command{ConfigureTactic(1, 0, 14, 1)}, nil)
		if !back.preserveHiding(2) {
			t.Fatal("the caster's setting did not protect an already hidden ally")
		}
		back.endHidingNextUpdate(3)
		stepEffects(&back)
		if back.preserveHiding(2) || back.entities[2].Tactics != (AutoTactics{}) {
			t.Fatal("the fighter kept the mage's rule after expiry")
		}
	})
}

func TestPreserveHidingProtectsAnotherMage(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		w, hide := hidingParty(t, second, 0, 0, escapeEnemy(4, 6, 9, 45))
		w.applyCommands([]Command{ConfigureAutocast(1, SpellID(hide.ID), AutoSpellRule{}), ConfigureTactic(3, 0, 14, 1)}, nil)
		enableBookSpells(t, w, 1)
		if !w.attachEffect(1, 3, hide, EffectInvisible, 1, 120, EffectDuration) || !w.preserveHiding(0) {
			t.Fatal("a second mage did not inherit hiding")
		}
		if _, _, began := acsFirst(w); began {
			t.Fatal("the hidden mage began an automatic attack")
		}
		w.applyCommands([]Command{ConfigureTactic(3, 0, 14, 0)}, nil)
		if id, victim, began := acsFirst(w); !began || id != 1 || victim != 4 {
			t.Fatalf("the mage failed to resume automatic attacks, spell %d target %d", id, victim)
		}
	})
}

func TestPreserveHidingFighterOrders(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, protect := range []EntityID{1, 3} {
			w, hide := staffDuel(t, second, 14)
			e := &w.entities[2]
			e.Humanoid, e.Reach, e.Speed, e.AttackCharge, e.AttackRelax = true, 1, 21, 4, 3
			Step(w, []Command{Attack(3, 2)})
			for step := 0; step < 24 && e.Transit == 0; step++ {
				Step(w, nil)
			}
			if !e.HasAttackTarget || e.Transit == 0 || !w.attachEffect(3, 1, hide, EffectInvisible, 1, 300, EffectDuration) || !e.HasAttackTarget {
				t.Fatal("the hidden fighter was not pursuing the earlier target")
			}
			Step(w, []Command{ConfigureTactic(protect, 0, 14, 1)})
			if e.HasAttackTarget || e.HasPendingAttackTarget || e.HasTarget {
				t.Fatalf("the old pursuit survived the setting on %d", protect)
			}
			Step(w, []Command{GroupSwarmTo(3, CellPoint{12, 10}, 1)})
			for range 100 {
				Step(w, nil)
				if e.HasAttackTarget || e.HasPendingAttackTarget || !w.invisible(2) {
					t.Fatalf("the fighter exposed himself during attack move with protection from %d", protect)
				}
			}
			if e.X != 12 || e.Y != 10 {
				t.Fatalf("the hidden fighter stopped at %d,%d", e.X, e.Y)
			}
			Step(w, []Command{Attack(3, 2)})
			for range 60 {
				Step(w, nil)
			}
			if w.invisible(2) || w.entities[1].HP == w.entities[1].MaxHP {
				t.Fatal("the fighter ignored a new explicit attack")
			}
		}
	})
}

func TestPreserveHidingFighterFinishesOneLoadedBlow(t *testing.T) {
	eachGame(t, func(t *testing.T, second bool) {
		for _, move := range []bool{false, true} {
			w, hide := staffDuel(t, second, 5)
			e := &w.entities[2]
			e.Humanoid, e.Reach, e.Speed, e.AttackCharge, e.AttackRelax = true, 3, 21, 4, 3
			w.entities[0].AttackCharge = 200
			Step(w, []Command{ConfigureTactic(1, 0, 14, 1), Attack(3, 2)})
			for step := 0; step < 32 && !e.strikeAhead(); step++ {
				Step(w, nil)
			}
			if !e.strikeAhead() {
				t.Fatal("the fighter did not start a blow")
			}
			if move {
				w.applyCommands([]Command{MoveTo(3, CellPoint{2, 12})}, nil)
			}
			if !w.attachEffect(3, 1, hide, EffectInvisible, 1, 300, EffectDuration) {
				t.Fatal("missing fighter invisibility")
			}
			before := w.entities[1].HP
			for range 100 {
				Step(w, nil)
			}
			if !w.invisible(2) || e.HasAttackTarget || before-w.entities[1].HP != e.DamageBase || move && (e.X != 2 || e.Y != 12) {
				t.Fatalf("damage %d, target %d, hidden %t, queued move %t, at %d,%d", before-w.entities[1].HP, e.AttackTarget, w.invisible(2), move, e.X, e.Y)
			}
		}
	})
}
