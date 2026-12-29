# Fighter weapon sets

[Weapon sets 2.0](../../mods/examples/weapon-sets/) runs on upstream
0.183.0. The [weapon decision](../../mods/MODS.md#two-weapon-sets-with-on_weapone)
can use reach, legality, health and visible casting. Both hands change
in one step. A mission save keeps the exact items and a pending attack.

The [1.0 panel](../QOL.md#fork-panel-for-existing-campaigns) also keeps the
items across missions and draws the spare behind the shoulder. At
`6aa0b6874`, `pkg/modrt/events.go` exposes no spell school, spell target or
tick in `weaponFields`. The decision in `pkg/sim/weaponchoice.go` requires
a visible enemy. A script cannot time a return to I after combat.

## Remaining API requests

1. **Carry sets with party members.** Rebind each surviving weapon and
   shield on mission entry. Clear a missing reference when the item was
   sold, dropped or consumed. A matching item code alone cannot identify
   a particular enchanted item. Reset combat timers at a new mission.
2. **Report relevant threats.** Distinguish a visible spell aimed at the
   fighter from another caster elsewhere in sight. Include the known school,
   target, incoming flight or recent impact and a tick for the last manual
   choice. Permit a bounded return to the preferred set after combat. Keep
   thresholds, cooldowns and manual holds in the script. Expose automatic
   switch eligibility for a pair that changes health, mana or attributes.
3. **Expose the portrait controls.** Allow a fighter-only action at the
   spellbook position and a decorative layer behind the body. The engine
   should resolve the selected spare's installed icon and an anchor for
   the figure. The spare stays in the pack. Its picture grants no effects
   and receives no inventory clicks.

## Acceptance

- A nearby ground enemy cannot divert an explicit order against a flyer.
  A swing already in progress finishes before the transfer.
- A manual choice holds through combat. A visible Earth spell can justify a
  change. An unseen caster cannot. A low-health rule has separate entry
  and release thresholds to prevent repeated swaps.
- Sell one of two similar weapons, then leave town. Only a surviving
  reference may be restored. Save during a swing with a queued attack
  and compare the resumed hands on both peers.
- A single owned fighter shows the control. A mage keeps the book. A group
  has no individual portrait control. Disabling the mod keeps the usual
  previous-weapon action.
