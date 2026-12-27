# Choosing a pursuit route through a fallen unit

A fallen unit blocks a narrow bridge. The pursuer can go around, wait for the passage to clear or finish the blocker and continue toward the original enemy. A mod should be able to choose the faster approach, including when the fallen unit is an ally.

## Where the decision belongs

[API 2 at 713786bcd](https://github.com/againrom/againrom-engine/blob/713786bcd884bd3fe3a172a315067859e10f04fc/docs/mods/MODS.md#route-values) lets mods tune search distances and terrain costs. Those values cannot compare the delay caused by a particular fallen unit with the time needed to go around it.

Offer this decision only during a computer-controlled unit's physical pursuit of a live enemy. Keep ordinary movement, player orders, spell approaches and diplomacy unchanged. Use the existing pursuit search and combat resolver.

## What the mod can choose

The simulation offers the ordinary route and, when feasible, one alternative through a fallen blocker. Give the mod the pursuer, original target, first eligible blocker, its relationship to the pursuer and estimated ticks to reach attack range on each route. Mark an unreachable route separately from an incomplete search.

The mod may select the offered alternative or pass. It cannot supply an arbitrary victim, edit the path grid or make an occupied cell walkable. A pass, invalid reply, incomplete comparison or exhausted budget preserves ordinary pursuit.

### Example policy

| Ordinary route | Alternative including all delays | Decision |
| --- | --- | --- |
| 24 ticks | 15 ticks | Take the shortcut |
| 15 ticks | 15 ticks | Go around |
| 18 ticks | 30 ticks | Go around |
| Unreachable | 16 ticks | Clear the passage |
| Search incomplete | 16 ticks | Keep ordinary behaviour |

## How to compare the routes

1. Use the same movement rules and destination condition for both routes. Compare time to reach weapon range of the original enemy, including travel to reach the blocker. Express both estimates in whole simulation ticks.
2. Consider only a perceived fallen unit that occupies the required cells on the same movement layer. Check actual obstruction and whether a finishing attack is legal. A living ally, an unrelated body nearby or a unit that has stopped blocking cannot be selected.
3. Include the delay until the footprint becomes free. Compare natural clearance with expected weapon attempts using reach, accuracy, damage after protection, preparation and recovery. If waiting clears the cell sooner, omit the strike. A weapon that cannot hurt the blocker offers no shortcut by attacking.
4. Account for time that elapses while approaching. Charge each blocking footprint once, including large units. If several bodies block the route, include them in the estimate but authorize only the next action. Use bounded search, stable ties and no combat random draws.

## Executing a shortcut

Keep the original pursuit target and queued orders. An accepted alternative authorizes one approach step, a wait or one normal weapon strike against the identified blocker. Recheck occupancy, reach, fallen state and the original pursuit before impact. Cancel on revival, loss of eligibility or a superseding order.

A finishing blow can leave the passage occupied. Wait for actual vacancy and reassess after each action. Never turn a temporary strike into a general order to attack an ally. The mod grants no permission to target living friends.

## Acceptance checks for both games

- Exercise an open detour, a sealed bridge, natural clearance before arrival, an ineffective weapon and a large blocker followed by a second body.
- Revive a friendly blocker during preparation. Verify no damage to the revived unit, unchanged relations and retention of the original enemy. Repeat with a new order and verify that it wins.
- Save during preparation and reload. Synchronize only authoritative pending actions. Old saves have no pending strike. Compare actions and hashes on peers with identical mods and inputs.
- With no provider, preserve route choices, attack permissions, timing, random draws and hashes.
