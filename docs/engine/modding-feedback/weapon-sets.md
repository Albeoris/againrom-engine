# Fighter weapon sets

Upstream `7f20b3924` can equip the right weapon for an ordered enemy.
The [hands example](../../mods/examples/hands/) records two exact pairs,
checks both against the selected target and can draw a bow for a flyer.
The [mod API](../../mods/MODS.md#two-weapon-sets-with-on_weapone) supplies
a window, the swap key, attack legality, distance and current casting activity.

The [fighter panel](../QOL.md#fighter-weapon-sets) also remembers the pairs
across missions, shows the spare behind the shoulder and reacts to a
specific school of magic. The fork uses the same `sim.HandStep` transfer
as the engine. A script that owns weapon choice has priority. The two
example packages cannot be selected together.

## Remaining API requests

1. **Carry sets with party members.** Rebind each surviving weapon and
   shield on mission entry. Clear a missing reference when the item was
   sold, dropped or consumed. A matching item code alone cannot identify
   a particular enchanted item. Preserve a save made between the two
   equipment steps. Reset combat timers at a new mission.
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
  reference may be restored. Save between the weapon and shield transfers
  and compare the resumed hands on both peers.
- A single owned fighter shows the control. A mage keeps the book. A group
  has no individual portrait control. Disabling the mod keeps the usual
  previous-weapon action.
