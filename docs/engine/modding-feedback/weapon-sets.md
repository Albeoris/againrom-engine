# Weapon sets selected by a mod

A fighter carrying a sword, a shield and a bow can switch sets by hand or use the bow when ordered to attack a flying dragon. The reserve weapon stays in the pack. Its icon can show behind the fighter on the portrait.

## Starting point

[API 2 at 713786bcd](https://github.com/againrom/againrom-engine/blob/713786bcd884bd3fe3a172a315067859e10f04fc/docs/mods/MODS.md#buttons-and-windows) already supports a fighter-only window, a shortcut, hero settings, item icons and a portrait. The `v.items` list provides names, counts and worn slots. A list position stops identifying an item when the pack changes. A button can change settings but cannot request an equipment change.

The proposed extension reuses ordinary equipment commands. The mod owns the number of sets, their names and all switching preferences.

## Remember a pair of items

- Let a player select an owned weapon and an optional shield. Give each selection an opaque reference the simulation can resolve to the same item. Two enchanted swords of the same kind must remain distinct.
- Keep the reference through reordering, equipping and save/load while that item remains identifiable. A sale, transfer, loss or ambiguous replacement clears the choice. Never silently substitute the first item with a matching name.
- Show which items can be paired. A two-handed weapon requires a free shield hand. Use the same ownership, class, slot and pack rules as manual equipment. The reserve has normal pack weight and grants no equipped bonuses. A pending switch uses the current equipment until each change succeeds.

## Request a switch

| Opportunity | Permitted action |
| --- | --- |
| Player presses a button or shortcut | Send a validated request for the selected pair, even if automatic switching is off |
| Player orders an attack | Offer a choice after checking the target, before rejecting it because the weapon in hand cannot attack it |
| Fighter is ready for another action | Reconsider when the target, range, health or visible threat changes |

Offer only the fighter's configured sets, in stable order. Report the active set, current health, target compatibility, reach and visible threat type. The mod picks one offered set or passes. A manual selection takes precedence at this opportunity. Reject invalid or stale choices without a retry loop.

Validate the full request before moving items. Use the normal equipment sequence, timing and stat updates. Confirm each step before the next. If interrupted, retain only completed legal steps. Never duplicate, drop or conjure an item.

Keep the original attack pending through the switch. Resume once if the target and order still qualify. A new player order cancels the pending continuation. An invalid answer, a missing item or a script timeout returns control to ordinary order handling.

## Portrait

Offer the unused spellbook corner for one selected owned fighter. Leave the mage's book in place. If the corner is occupied, use the existing shared entry. Keep the ordinary previous-weapon action available.

Allow a cosmetic layer behind the figure, using the reserve weapon's existing inventory icon. The renderer can place and clip it for each portrait layout and body type. The example hides the reserve shield. No extra worn slot, hit area, game asset or stat change is required.

## Example policies and checks

- **Automatic.** Prefer melee at close range when legal. Switch to a bow against a flying target even when adjacent. Check an explicit attack and a target acquired during combat.
- **Specialized.** A player may prefer a particular axe against visible earth magic or a shield below a health threshold. Keep those conditions in the mod. With unchanged inputs, the fighter should keep the selected pair.
- **Interruption.** Reorder two similar swords, sell the reserved one, then interrupt a switch with a move. Check item identity, total item count, active bonuses and the final order.
- **Compatibility.** In both games, preserve stock controls, timing and hashes without the extension. Bound work per decision. Save and synchronize authoritative references and pending actions with deterministic empty defaults. Compare two peers across a reload during a switch. Opening a portrait on one peer must have no gameplay effect.
