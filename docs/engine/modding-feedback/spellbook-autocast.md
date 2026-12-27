# Autocast settings and decisions for individual spells

A player marks Heal, Haste and Fire Ball in the same mage's book. The mod can interrupt a walk to refresh Haste, move into range of a wounded ally or aim ahead of a running enemy. The marked set belongs to that mage.

## Starting point

[API 2 at 713786bcd](https://github.com/againrom/againrom-engine/blob/713786bcd884bd3fe3a172a315067859e10f04fc/docs/mods/MODS.md#rules-in-scripts) already offers `on_cast`, direct and leading attacks, first-impact estimates, a count of nearby friends, area overlap and the cost of a heal. The `tutor` example uses these to trade damage for school practice. A book window can display known spells and edit hero settings.

The current rule gets a turn after the assigned spell and ordinary healing. It needs an available target and cannot act during a walk. A book list also lacks the selected native spell and independent marks. These are separate gaps in the interface and the simulation.

## 1. Bind controls to the spellbook

- Let a mod mark any subset of a mage's learned spells. Show the marks on the actual book icons. Open the selected spell's settings on demand so the ordinary book stays compact.
- Declare a small set of fields once, keyed by mod, hero and stable spell ID. An absent override inherits the mage's default. Explicit off and reset are different. Disabling autocast leaves manual use intact.
- Use the existing settings commands for edits. For a group, apply a change only to owned mages who know the spell. Display mixed values without overwriting them on open. Selection, hover and tabs remain local.

A maintainer could expose multiple marks in the base game independently. This proposal requires no change to the default number of marks or the stock casting order.

## 2. Offer choices the mod can compare

Give one opt-in policy a turn before ordinary automatic selection. It can choose one offered action, defer to the game or deliberately skip this opportunity. Preserve the existing hook and its timing for other mods. A manual cast always takes priority. An explicit attack restricts offensive choices to the ordered target.

Separate hard legality from automatic preferences. For example, the first game filters out areas that would hit a friend before the current hook runs. An opt-in policy could compare such an aim only if an ordinary manual cast there would be legal. Apply the same rule to ground spells and Teleport.

Use the existing target, forecast and movement calculations. Return a bounded, stably ordered set of choices with references valid only for this decision.

| Choice | Information the mod needs |
| --- | --- |
| Cast on a unit | Spell, cost, legal recipient, visible health, minimum useful effect, current effects and relevant incoming threats |
| Aim at a cell | Direct or leading impact, damage bounds, risk to each visible ally or neutral, affected hazards and whether a passable route would be blocked |
| Reposition | A permitted step into range or toward cover, travel time, exposure and which spell or ally it would serve |
| Escape | Legal landing, visible threats there, available cover and whether an attack remains in range |

**Player knowledge applies to the whole offer.** The current forecast uses actual protection and health. A new restricted view must also filter derived damage, ranking and eligibility hints. Unknown resistance stays unknown. A visible health percentage may be useful even when exact HP is hidden. Report uncertainty or incomplete coverage. Never inspect a future roll or reveal a hidden unit through a safety score.

## 3. Execute one action at a time

Allow repositioning only for orders that permit movement. A Hold order must not quietly turn into a chase. A step consumes movement only. Reconsider after the step. An allowed buff may start between walking steps using the normal cast time and recovery. Resume only a still-current order. A newer player order cancels the automatic continuation.

Validate the choice on acceptance. At release, check the target, landing and any declared safety limits again using normal casting rules. Advance rotation only on a successful cast. An invalid reply or exhausted budget grants no extra action. Keep the existing fallback and respect explicit exclusions.

## Example policies owned by the mod

- Prefer an urgent heal over another attack. For an ordinary heal, wait until the recipient can use the minimum healing amount. A visible incoming poison cloud can justify a water ward, even when cast by an ally.
- Rank attacks by known effective damage. Rotate comparable choices when resistances are unknown. Exclude capped schools from practice bonuses. Decline a dangerous area if the harm bound is unknown.
- Place a stone wall across a narrow approach. Account for a fire wall destroying a poison cloud. Reject a lethal finishing spell if the visible evidence cannot establish a safe result.
- Skip automatic attacks that would reveal an ally the policy is protecting. Manual orders still win. Prefer escape over invisibility when a nearby attacker can still see the mage. After Teleport, request Hold or Defend the covering fighter. The engine validates the follow-up. No old advance may restart.

## Acceptance checks for both games

1. Edit two spells on one mage, then reset one. Another mage and manual casting remain unaffected. Opening the book on one peer alone changes no simulation state.
2. Vary only hidden resistance. The restricted view and choice must match. Reveal the resistance and allow the ranking to change.
3. Move an ally into the blast during preparation, issue a newer move during an approach and remove cover before a jump. Check cancellation, costs and order ownership.
4. Save during preparation and compare the resumed result on two peers with the same mod and inputs. Persist and hash only authoritative settings and pending actions. Old saves start with no overrides. Without the extension, keep the same actions, costs, random draws and hashes.
