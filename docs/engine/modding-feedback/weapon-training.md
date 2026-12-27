# Weapon training on physical attacks

A fighter can learn from a missed swing and from facing an attack. A mod chooses the two rates. The simulation decides which skill and opponent qualify, then awards experience through the usual combat rules.

## What is missing

[API 2 at 713786bcd](https://github.com/againrom/againrom-engine/blob/713786bcd884bd3fe3a172a315067859e10f04fc/docs/mods/MODS.md#rules-in-scripts) already lets `on_training` return a percentage. A complete miss uses damage before armour. An incoming blow uses health lost. An enemy miss or a blow stopped by armour gives the script no decision. Changing the percentages alone cannot express the following rule.

## Example policy

| Resolved event | Reference strike by the fighter | Example share |
| --- | --- | ---: |
| Fighter misses completely | The same primary roll as a hit against that opponent | 50% |
| Enemy hits, misses or deals zero damage after protection | An average primary hit with the fighter's current weapon against that attacker | 5% |
| Fighter lands a blow | Ordinary combat award | No extra award |

If the reference strike would earn 27 points, the two bonuses are 13 and 1 respectively. A shield makes no difference. Walking, escorting and standing nearby earn nothing.

## Proposed decision

1. **Resolve one physical attempt.** Use the existing training decision and provider priority. A mod opts into the expanded event. An existing `on_training` script keeps its event timing, inputs and arithmetic. Never run both policies for one blow.
2. **Capture the reference strike.** Use the active weapon skill at the exchange. For an incoming attack use base damage plus half the spread rounded up. In both directions apply the opponent's armour and weapon resistance. Use the existing combat calculation without making an attack, triggering an effect or drawing another random number.
3. **Check eligibility.** Reuse the game's normal reward and hostility checks for a player-controlled fighter and a computer opponent. Allow a temporary fighter only if eligible for ordinary weapon experience. Check survival again after any weapon spell. A rejected attack, an interrupted swing, a separate spell or a secondary damage component creates no extra decision. Any wound from a secondary component rules out a complete miss.
4. **Ask for one percentage.** Expose direction, outcome, active skill and the existing participant views. Use the existing per-tick call and script limits. The mod returns an integer from 0 to 100 or passes. The engine keeps the reference award internal. Invalid answers, errors and exhausted call budgets leave ordinary combat intact.
5. **Award once.** Compute the ordinary eligible skill gain for the reference strike, including modifiers, repeat penalties and limits, without first granting it. Multiply by the returned percentage and round down to whole points. Apply only that bonus through the normal skill path. A zero result changes no skill. The script cannot write XP or select another skill.

## Acceptance checks for both games

- With equal starting state, an incoming hit, an enemy miss and a fully absorbed blow give equal practice. A fighter's own blocked hit gives no miss bonus.
- Check zero damage on the reference strike, a capped skill, an ineligible ally and a weapon change immediately after the exchange.
- Verify identical combat rolls with and without the calculation. With no provider, preserve ordinary results and save data. With the same mod and commands, compare skill totals and state hashes on two peers across a save and reload.
