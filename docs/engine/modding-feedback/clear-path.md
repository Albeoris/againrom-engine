# Clearing fallen blockers

A pursuer should finish a fallen unit only when that action opens the faster route to a live opponent. The fork exposes this as the off-by-default `game.rules.clear_path` scalar in [clear-path](../../mods/examples/clear-path/main.star). Upstream `7f20b3924` can alter path search constants with a mod registry. A registry cannot compare two routes at the moment of pursuit or designate a separate victim for a single weapon action.

## Minimum engine support

Expose a deterministic pursuit policy at the existing route search. Keep the pathfinder, collision queries, weapon resolution and order ownership in the simulation. A boolean is sufficient for the reference behaviour. If mods need to make different decisions, offer a bounded choice between valid first actions. The event should carry a pursuer handle, a live target handle, an eligible blocking handle and two integer arrival estimates. Represent an unreachable route explicitly. Scripts must be able to decline. Passing, a bad answer or exhausting the budget takes the ordinary route. Never grant a general ability to attack friendly living units.

## Decision and execution

1. Restrict the comparison to computer-controlled units pursuing a live victim. Check the same movement layer, the actor's perception, attack restrictions, the blocker's restorable state and the actual occupancy grid. A dying ally can be eligible. A living ally and an unrelated unit off the path cannot.
2. Price both paths to attack range with the same movement rules. The additional route considers a fallen footprint as a possible entry. Include travel, the remaining obstruction time and expected physical swings using reach, accuracy, average primary damage after protection, charge and recovery. No preview may advance the combat random stream. Count a footprint only on entry even if it covers several cells.
3. Prefer the ordinary path on a tie. Reconsider the next step or swing after every action. Movement estimates omit future turns and future occupants. A body can decay before arrival. Enforce reach and fresh eligibility before hitting it.
4. Keep the strategic victim and queued order separate from the temporary victim. Use the regular physical resolver and its actual rolls. A revived actor is no longer a valid blocker. Clearing a friendly body must not change diplomacy or turn into pursuit of that ally.

## State and validation

The temporary target and presence bit survive a save during wind-up. The optional `BCS1` continuation is absent without that state. Legacy worlds start with no temporary target. A pending swing must recheck the active rule and target on resume. The mod set is simulation input. A local UI preference must never determine a swing on one peer alone.

The reference uses `pkg/sim/clearpath.go`, the shared `floodCosts` route search, pursuit admission and the existing attack cycle. The checks are `TestClearPathReturnsToOpponent`, `TestClearPathProtectsLivingAndUnrelatedUnits`, `TestClearPathWindup`, `TestClearPathMultipleBodiesAndSavedSlots` and `TestClearPathCurrentSAVDuringWindup`. Retain both game profiles and test the same locked passage with the rule absent. A release check should compare two peers through revival, an interrupted swing and a late join. That transport check is still open.
