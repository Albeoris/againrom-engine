# Spellbook autocast

Enable [party-tactics](../mods/examples/party-tactics/) in the starter for the rules on this page. A plain launch keeps the upstream single selection. [Mod API feedback](modding-feedback/spellbook.md) separates the working script example from the native planner.

Each caster can enable every eligible learned spell at once. In the two stock
24-cell books this gives 23 choices in Rage of Mages and 24 in Rage of Mages II.
Each marked spell has its own priority and target rule. Fire Sacrifice
spends all mana. Other spells allow a reserve. Scrolls and item casts remain manual.

## Controls

The book starts with both settings panels closed. Click the toggle, right-click
a cell or press Ctrl+A with a spell selected. Enabling another spell leaves the
other marks in place. Each dashed border moves one pixel every 62 ms at
all game speeds and stops during pause. The controls fit beside the cells on
wide screens and use a single row above the book on narrow screens.

**Mage tactics** sets the defaults for all the selected casters. **Spell
settings** opens the enabled spell's own controls. Clicking an open tab
collapses it. A value marked **(mage)** follows that caster's default.
Arrows cycle through the options, including inheritance. Only relevant rows
appear. Hover over a control for the effect of its current setting. With one
mage selected, the tactics hint can also show the last automatic choice,
its reason, the visible target and an estimated benefit.

| State or action | Result |
| --- | --- |
| Default | The player's Auto support level and AutoHealing option can select this spell. |
| On | The book rule controls this spell, even with Auto support off. |
| Off | The caster keeps the parameters and skips this spell in automatic support, including escort healing. Manual orders still work. |
| Reset or Shift + right-click | Discard this spell's override and return to Default. |
| Multiple casters | The toggle enables the spell for all eligible casters unless all already have it on. Then it disables the spell. Reset also applies to the whole group. A star marks differing values. Editing a spell field starts from the first marked caster and changes only that field on casters with the spell enabled. |
| Ctrl+A without a selected spell | If each eligible caster has a marked spell, disable all marks. Otherwise show a prompt to choose a spell. |

## Priority and mana

New marks use **Auto** priority. One decision compares affordable combinations
of spell, primary target and aim point. No valid combination means no cast.
The usual casting time, recovery and order checks apply. The support order
(L) allows only healing and defensive rules. An explicit attack order fixes
the primary victim. The mage may still shift an area to cover that victim.
When approaching a victim, the mage checks whether an attack can actually
be cast. An unusable long-range spell no longer blocks a shorter attack.
A move issued during a strike or cast takes the next turn after recovery.
A new move discards the previous route's arrival flag, even during a cast.

| Auto priority | Situation |
| ---: | --- |
| 1 | Urgent Heal, including a downed patient, defensive Teleport and an urgent Wall of Earth. |
| 2 | Protection against a matching threat or Invisibility in danger. Automatic targeting can also counter a direct attack on a mage or stop a close attacker. |
| 3 | Avoid-waste Heal or a guaranteed finish against a caster, a close threat or the party's target. |
| 4 | Regular attacks and control. In a fight with at least three visible enemies, a summon or raise outside the last three choices can compete here. |
| 5 | Other summons and raises. |
| 6 | Top off, maintain protection without a threat and refresh other buffs. |
| 9 | Fire Sacrifice, only after every safety check passes. |

A fixed priority of 1–9 replaces the automatic tier for that spell. Lower
numbers go first. Within a tier, each target mode nominates its best legal
candidate. Their scores decide the winner. Ties use total benefit, lower
mana cost, distance, unit ID and spell ID. The rotation rule below can
choose an equivalent attack on the same target. A fixed high priority
on a spell with a permanent target can delay the other spells.

**Mana reserve** is the minimum left *after* paying this caster's cost.
Use 0–65,535 points or 0–100% of maximum mana. Equality is sufficient.
The per-spell default is zero. The caster also keeps the cost of **One heal**
when Heal is enabled. Heal and Fire Sacrifice can spend this shared reserve.
Other automatic spells, including general support, respect it. An explicit
per-spell limit still applies. Change units with the button beside the value. Switching
to percent caps the number at 100. Hold Shift to change mana or health by 10.

For example, set Heal to priority 1 with zero reserve and Fire Ball to priority 5
with a reserve of 20. A Fire Ball costing 12 is allowed at 32 mana and skipped
at 31. Heal can spend the last 20. Give other automatic spells the same reserve
if they must also leave 20. Turn off general support and AutoHealing for a
book-only policy.

## Cast on the move

This switch in **Spell settings** starts off for each spell. Enable it on
Haste to let a mage buff the party during Move or Attack Move. At the end
of a step the mage can pause for one marked spell in range. The cast
uses its usual preparation, recovery, priority, reserves and safety checks.
The mage keeps the destination and never detours for a target. A new
order takes precedence. An unchanged buff can refresh when at most 10%
of its duration remains.

An urgent Wall of Earth can still stop the march with the switch off.
A defensive Teleport ends the march in Stand Ground or Defend.
Fire Sacrifice requires a stationary caster and has no switch.

## Position and Defend

**Position** controls movement for marked spells. Old saves and new
characters start at **Cast in place**.

| Mode | Movement |
| --- | --- |
| Cast in place | Use spells from the current cell. Normal movement, pursuit and Defend still apply. |
| Approach allies | Move into range for Heal, a reactive elemental ward or Invisibility in danger. The ally must pass that spell's usual target checks. |
| Maneuver | Also approach a visible enemy for a legal attack when there is no attack available here. Wall of Earth uses its own interception rule. |

A ready cast wins a tie. A higher priority can justify a walk, so urgent
healing can preempt an ordinary shot. The search covers a square extending
12 cells from the mage for aid and six for an attack. It prices visible
free steps by travel time. It excludes harmful fields, expected impacts
and steps into known weapon reach. At equal travel time it prefers more
distance from danger. Each step uses the ordinary turn and movement rules.
The next decision checks the fight again. Walking spends no mana and adds
no spell to the rotation.

A direct move or attack, a queued action, Guard and an explicit Stand
Ground take precedence. Attack Move allows positioning during combat.
A stationary ally blocking the adjacent destination ends that member's
walk. A passing ally can clear the cell. A blocked march can retry once
after 16 stalled passes. The other members keep their orders.

**Guard distance** appears in Mage tactics and the fighter's weapon panel.
Auto uses the ordinary three-cell range. A value from 1 to 10 sets the
preferred separation for the current and future Defend orders, including
cover after Teleport. Click the value to restore Auto. A defender can
yield space one safe step at a time. Urgent healing of the charge can
take precedence over spacing. A defending mage only walks for spells
to help the charge. A manual book spell keeps Defend, including an
approach to cast on another unit or at a cell. A new order can replace it.

## Targets and spell selection

| Target | Preference |
| --- | --- |
| Auto | Weigh threat, visible wounds and the share of remaining HP an attack could remove. Prefer to finish one opponent before switching. |
| Threat to me | Danger to the caster. A nearby enemy already counts. Closing movement and a visible attack or spell aimed at the caster increase danger. |
| Threat to mages | The largest threat to any nearby allied mage, including the caster. |
| Strongest | Enemies with unknown HP are in the highest group. Known enemies use maximum HP, caster status and known attack strength. |
| Lowest HP | Least known HP remaining. Unknown targets fall back to visible health bands when no known target qualifies. |
| Most wounded | Lowest fraction of health remaining. Use coarse health bands when exact HP is unknown. |
| Enemy mages | Casters, including a visible enemy preparing a spell. |
| Ranged enemies | Known ranged attackers or a non-caster visibly attacking at range. |
| Group damage | Total useful effect across the group. No single-target finish bonus. |
| Party target | An enemy already targeted by an ally. |

Target preferences fall back to other valid targets. A single-target
preference ranks damage to that victim first. Auto and Group damage compare
the net result over all victims. A target with a known immunity contributes
zero damage for that element. Judgment uses the player's card knowledge.
HP becomes available at level 1 and protections at level 6. With unknown
protection, a local deterministic draw selects an eligible damaging spell
for that target, target mode and tier. Each available spell gets a turn before repeats.
The draw never samples a future combat roll.

Auto compares damage targets separately from support and control. Contact
with a mage stays dangerous between swings. A distant shooter loses the
wind-up bonus after firing. An attack that hits several enemies keeps its
group score regardless of which victim was the focus. At the same priority,
a single hit gains up to 24 HP of score for the visible fraction already lost.
With unknown HP, use the lower bound of the missing health band.
Known HP adds up to 24 more for the fraction of remaining HP the hit could
remove. A guaranteed finish already earns that second amount. A repeat
against the last autocast target increases the focus bonus by 10%. Save mana
divides these values by cost along with damage. Max damage skips them.
The target bonuses do not affect spell rotation, the displayed damage
estimate or competition with healing, protection and control.

Known damage uses the spell's payload range at the caster's current power
and the target's resistance. The estimate averages up to 64 evenly spaced
samples, capping each sample at remaining HP. Scores use hundredths of an HP.
The history shows rounded whole points. A finish requires the lower bound.
Other allied charges and projectiles reserve their lower bound on known
targets, including stationary single-cell targets inside a blast. This
avoids several mages finishing the same enemy. An interruption or movement
can change the result.

| Combat style | Choice among attacks |
| --- | --- |
| Balanced | Within the damage loss limit (default 10%), favour a less recently used school, then a less recently used spell. |
| Max damage | Maximise expected useful damage. At equal priority and target rank, prefer damage to control or summons. Ignore healing from Drain and Auto's threat and finish bonuses. Rotate only on ties. |
| Train schools | Within the damage loss limit (default 25%), favour the lowest trained school below its cap, then consider recent use. |
| Save mana | Compare benefit per mana point. |

Train schools uses the base level before equipment bonuses. A school
at the training cap (normally 100) can still deliver the best attack.
If all eligible schools have reached the cap, the mage keeps that attack
regardless of the damage loss limit.

**Damage loss limit** sets the allowed loss from 0% to 100%. Balanced and
Train schools remember separate limits for each mage. The row appears
when all selected mages share one of these styles. Arrows change the
limit by one percentage point, or ten with Shift. Click the value to restore
the current style's default. Reset on Mage tactics restores both defaults.

Both score and useful damage must meet the limit. At 25%, each must be
at least 75% of the best attack's value. At 0%, rotation requires a tie.
At 100%, the damage comparison allows the full range. The target, target
mode, priority, guaranteed finish and safety checks still apply. Unknown
resistances keep the separate blind choice rule.

## Area aim and safety

Area spells test nearby legal centres against the actual footprint, including
off-centre hits. **Min. targets** accepts Auto or 1–20. Auto requires a
positive net benefit and at least one target. **Lead shots** uses the visible
stride and estimated turn, wind-up, flight and first pulse. Auto projects up
to five cells and Aggressive up to twelve. Off uses current enemy positions.
The safety check still considers allied movement. A stopped unit or a unit
between steps offers no reliable lead. Enemy orders and future turns are
unknown.

**Strict** rejects predicted harm to friends. The two optional presets test
each exposed ally separately. The mage checks both the maximum loss and
the HP floor, then the extra condition. That condition defaults to protection
**or** health. It can require both, protection alone or health alone.

| Preset | Max loss of current HP | Minimum HP left (% of max) | Min. protection | HP before (% of max) |
| --- | ---: | ---: | ---: | ---: |
| Limited | 10% | 60% | 70% | 80% |
| High risk | 25% | 35% | 50% | 60% |

**Risk limits** sets individual percentages. Click a number to restore the
preset. Shift changes the limits and minimum target count by ten. Reset
on this page affects only these limits. Reset on Mage tactics restores
all mage defaults and keeps individual spell overrides.

The safety estimate includes overlapping friendly casts in preparation or
flight and existing poison. An ally standing in a harmful field or in the
path of a shot from a visible enemy gets no extra risk allowance. Unknown protection
cannot justify friendly fire. Lethal risk, protected escorts and damage
to neutral units remain vetoes. A storm uses the envelope of possible hits.
Safety is checked again at release. Cancelling a paid spell keeps its cost
and recovery. A change of course after release can still take an ally into
a projectile or a lingering field.

**Zone effects** discounts a fire cast for useful poison it would destroy
on the overlapping cells. It also accounts for pending fields. Turning it
off removes that penalty. Poison still cannot occupy a burning cell.
The damage estimate for persistent areas samples up to four contacts in
time. It cannot guarantee that enemies will remain there.

Wall of Earth tests the direct line and the ground approach around bends.
A local 25 × 25 search compares routes before and after each wall, including
other planned walls and the size of each unit. A path outside the search
window contributes only its minimum possible length. A delay of two steps
counts toward **Min. blocked**. Flying enemies, visible casters, known
ranged attackers and already blocked paths do not count. The mage checks
the minimum and allied routes again at release.

A wall is urgent if a ground attacker two to eight steps away would need
at least eight extra steps to reach the mage. This covers bridges, gates
and other narrow passages. Auto gives this wall tier 1. Its score stays
below an urgent Heal or Teleport. A fixed priority overrides the tier.

On Move, the mage can stop between steps to block the path ahead with
a tier 1 wall. Attack Move also allows this response when acquiring a
target. The mage switches to Stand Ground when starting the barrier.
The rest of the group keeps its orders. A wall must spare the next eight
steps of another party member and may add at most two steps to an ally's
route back to the mage.

## Healing and protection

Heal compares the missing HP to the minimum the caster can restore at the
current power. It uses the lower bound of the healing formula without drawing
a random number. Only injured, healable targets qualify.

| Heal control | Test |
| --- | --- |
| Top off (default) | Missing HP is at most the guaranteed amount. |
| Avoid waste | Missing HP is at least the guaranteed amount. A larger random heal may still overflow. |
| Urgent below (default 50%, range 0–100%) | In either mode, heal below this share of maximum HP. At exactly the threshold, the selected amount test decides. Reach and mana reserve still apply. |

With a minimum heal of 20 and maximum HP of 100, Top off accepts 85 HP,
skips 60 HP and accepts 49 HP. Avoid waste skips 85 HP and accepts 60 HP.
Of the eligible patients, the lowest HP fraction wins, then the shortest
distance, then the lowest unit ID. The caster can heal itself. The first
game excludes other flying patients.

The four elemental protections default to **Under attack**. Each watches
its own school. A visible enemy charging a targeted book spell or a targeted
spell in flight from a visible enemy can trigger protection before impact.
Staff and scroll wind-up alone do not trigger it. A hostile hit, including an area
hit, also leaves a response window of 32 actor ticks. A late ward can prevent
further damage but cannot undo the hit. **Always** maintains protection
without waiting for a threat.

**Protection from Water** also responds to Poison Cloud from the same
mage or an ally. A visible friendly cast or delivery must cover the patient.
A harmful cloud on the ground or a remaining poison pulse can also trigger
the ward. The mage must finish the current action first. The ward reduces
subsequent poison damage. It does not remove poison.

Beneficial effects favour the caster's own side, then locked allies, then
distance and unit ID. Refresh an absent effect, one that can be improved,
or one with at most a tenth of a fresh duration left. Skip a duplicate
non-damaging single-target spell already being cast or delivered by the side.

## Invisibility

**Who to hide** and **When** belong to the spell. Existing saves and new
marks default to **All allies** and **Always**. **Self only** excludes
every other unit. **Mages** includes the caster and allied units with a
positive maximum mana pool. All three modes use normal sight, range,
refresh and duplicate checks. Each cast hides one unit.

Both modes skip a target that a visible opponent can detect at the
expected time of application. Each detector uses its own radius and the
projected positions of both units. The decision uses the caster's side of
sight. The caster checks detection again at release. A paid cast still
costs mana and recovery time if the situation changes.

**In danger** estimates the next hit from visible attackers aiming at or
closing on each recipient. The forecast follows visible movement for up
to 32 ticks beyond the cast. The threshold is 1–100% of current HP,
defaults to 30% and is independent of Teleport. Each target uses its own
armour and resistances. The greatest share of HP at risk wins. Ties use
the usual friendly order. For example, 20 damage against 50 HP takes
precedence over 35 damage against 100 HP.

Invisibility can break pursuit and prevent a follow-up shot. A loaded
strike, a projectile in flight and area damage continue. An area hazard
alone never triggers reactive Invisibility. When both spells have Auto
priority and the mage can hide from all projected shots, reactive
Invisibility on the caster takes the escape tier ahead of Teleport.
Melee or a dangerous area at the caster's position keeps Teleport first.
Fixed priorities still apply.

**Normal combat** is the default. **Stay hidden** protects a unit whenever
it is invisible, including when another player cast the spell. A mage's
setting also protects units of the same player while that mage's
Invisibility is active on them. Renewal uses the latest caster. Either
setting suffices. Turning the caster's setting off leaves the recipient's
own choice intact.

Mage tactics and the Invisibility page edit the same setting. Resetting
the spell keeps this setting. Resetting mage tactics restores Normal
combat. A fighter with a pack can set it in the weapon panel with either
weapon set or without a spare. With **Always** and **Stay hidden** the
mage covers eligible allies before hiding themselves. A hidden caster
can renew their own effect.

Protected units can move and cast on themselves. They stop pursuing old
targets and follow Attack Move without acquiring a new one. Automatic
strikes, aid to another unit and ordinary casts at cells stop. A loaded
strike finishes once. A direct attack or a manual cast can reveal the
unit. Automatic Invisibility skips ordered attackers. When the effect
ends, normal automatic choices resume.

A hidden mage may use defensive Teleport if a visible enemy detects
the mage and attacks within reach. The usual danger threshold, reserve
and landing checks still apply. An idle detector or an area hazard alone
cannot trigger this exception. A jump can reveal the mage. Fire Sacrifice
remains blocked under Stay hidden.

## Defensive Teleport

Teleport needs an explicit mark. The default threshold is **30% of current
HP**. The spell panel accepts 1–100%. The mana reserve and priority work as
for other spells. The mage compares the projected damage at the current cell
and each visible free cell in range. A jump must save at least the threshold
and leave the mage alive in the estimate. A lethal threat gives escape
precedence over a routine heal. At the same automatic tier urgent healing
usually comes first for a smaller threat.

| Situation | Decision |
| --- | --- |
| Several melee attackers | Add one average hit per attacker in reach, after armour and resistance. Allow for visible movement during the wind-up. An attacker swinging at another unit counts half. |
| Unknown weapon damage | Count close contact as 15% of maximum HP. A visible swing or shot aimed at the mage counts 30%. Use the observed shot distance until the range is known. |
| Archer | Leave the range of a shot aimed at the mage. A jump within the same range saves nothing against it. |
| Incoming spell | Leave a fixed blast if the mage can finish casting in time. A homing spell follows its target. It earns no escape credit. |
| Fire or poison | Avoid harmful fields and projected impacts, including friendly fire. Count up to three pulses for a lasting field. Immunity removes that hazard. |
| Friendly fighter | Prefer a landing one to three cells behind a living allied fighter relative to the main threat. Less immediate damage and a two-step gap from attackers take precedence. |
| No fighter | Prefer space beyond enemy reach, up to five cells, then staying near the party, a quicker turn and a shorter jump. |

The spell checks the landing again at release. A newly occupied or dangerous
cell can be replaced. If no safer cell remains, the mage stays put. The normal
cast payment still applies. These are estimates of visible attacks and fields,
without a hit roll or a prediction of future orders. Manual casts keep the
chosen point. A legacy single selection and computer support cannot trigger
a defensive jump.

**Jump tactics** belongs to the spell. **Safety** is the default, including
for existing spell marks. It can leave every enemy outside spell range.
**Aggressive** prefers the safest landing outside visible attack reach
where the mage can hit a visible enemy with a marked damaging spell.
It accounts for the cost of the jump, spell reserves, the healing reserve
and known resistance. Area attacks still require a safe aim and enough
targets. If no such landing exists, the normal safety ranking applies.
The jump commits no follow-up spell. The next cast uses the current battle.

After a successful automatic jump the mage defends the fighter providing
cover at the final landing. Without cover, Move and Attack Move become
Stand Ground. The mage can cast from there and stays after combat. Other party members
keep their orders. An order given during the wind-up takes precedence, even
if it names the same destination. Saving during the wind-up preserves it.

## Fire Sacrifice

The first game offers Fire Sacrifice by explicit book mark. Auto uses
the last tier. A fixed priority changes the order but keeps every check.
Minimum targets counts kills. Auto requires at least one. The spell
leaves **1 HP and 0 mana**. The shared **One heal** reserve allows this
cast. A positive individual reserve in a saved spell rule still blocks it.

The caster checks the fight before starting and again at release. The
first wave hits the eight adjacent cells one tick after release. The
second hits twelve cells three ticks later. The four outer corners are
outside both waves. The map can clip this footprint.

Every visible enemy in the local sight window must be inside the blast.
Each needs known HP and fire protection. Moving enemies and uncertain
positions prevent the cast. Minimum damage after resistance must take
each enemy below zero, allowing for regeneration. Zero HP is downed.
For example, with 100 HP, 90 mana and zero spell power, the unmodified
spell deals 190 damage before resistance. At 50% resistance it kills a
94 HP target and leaves a 95 HP target downed. No random draw is read.

The caster checks friendly paths, maximum damage, other incoming damage
and the party's area safety limits. A tolerance can allow a surviving
ally to take damage. It cannot authorize a fatal hit or damage to a
neutral unit. A known threat such as poison, an incoming attack, another
blast or a hostile tower in range can prevent the cast. A new player
order during preparation also takes precedence. Manual casting remains
available.

Predictions use visible units and current orders. New orders, movement
after release, hidden attackers and mission scripts can change the outcome.

## Stock spell rules

The numbers in the game columns are spell IDs, independent of screen position.
A dash means the spell has no cell in that game's standard book. The stored
priority is the compatibility order for a primary spell and for existing
marks without Auto. The game uses the situational tiers for new marks.

| Spell | I | II | Stored priority | Automatic target or condition |
| --- | ---: | ---: | ---: | --- |
| Teleport | 26 | 23 | 1 | Jump to safety or keep a damaging spell in range. Prefer cover behind a friendly fighter. |
| Heal | 6 | 24 | 1 | Lowest eligible HP fraction under the two healing tests. |
| Protection from Fire | 5 | 4 | 2 | Fire threat or Always. |
| Protection from Water | 10 | 8 | 2 | Water threat, including harmful friendly poison, or Always. |
| Protection from Air | 16 | 13 | 2 | Air threat or Always. |
| Protection from Earth | 22 | 19 | 2 | Earth threat or Always. |
| Shield | 18 | 27 | 3 | Maintain the caster's shield within its zero range. |
| Invisibility | 15 | 12 | 3 | Hide self, mages or all allies. Maintain the effect or respond to danger. |
| Bless | 23 | 20 | 3 | Maintain the weapon bonus on a friendly unit, skipping mages. |
| Haste | 24 | 21 | 3 | Maintain the speed bonus on a friendly unit. |
| Freezing Cloud | 7 | — | 4 | Cover ground enemies that can still receive the effect. |
| Poison Cloud | 8 | 6 | 4 | Estimate repeated ground exposure. Skip already poisoned targets and burning cells. |
| Drain Life | — | 26 | 4 | Value the life taken and the health the caster can recover. |
| Wall of Earth | 19 | 17 | 4 | Delay ground attackers while preserving friendly routes. |
| Stone Curse | 20 | 18 | 4 | Prefer threats and casters without the active curse. Discount known earth protection. |
| Control Spirit | 25 | 22 | 4 | Nearest visible corpse the current game can raise. |
| Summon | — | 25 | 4 | Cast on self with a unit attack target or a visible enemy in spell range. |
| Fire Arrow | 1 | 1 | 5 | Direct shot at an enemy. |
| Fire Ball | 2 | 2 | 5 | Lead the blast and shift its centre for safe group damage. |
| Wall of Fire | 3 | 3 | 5 | Score repeated contacts along the wall and the cost of burning away poison. |
| Acid Stream | 9 | — | 5 | Score the stream footprint and predicted contacts. |
| Ice Missile | — | 5 | 5 | Direct shot at an enemy. |
| Lightning | 13 | 10 | 5 | Strike an enemy. |
| Prismatic Spray | 14 | 11 | 5 | Include visible secondary victims from the spell's own selection routine. |
| Meteor Storm | 21 | — | 5 | Estimate coverage across possible strikes without drawing landing cells. |
| Blizzard | — | 7 | 5 | Score predicted damage across the storm footprint. |
| Diamond Dust | — | 16 | 5 | Direct shot at an enemy. |
| Fire Sacrifice | 4 | — | 9 | Self. Require lethal minimum damage to all nearby enemies and a safe aftermath. |
| Light | 12 | — | Manual | The player chooses the area. |

## Engine and compatibility

API 2 supports per-hero settings, custom windows and a bounded cast choice.
The full planner and its book integration still live in the engine. The existing book and dialog
controls submit `ConfigureAutocast` and `ConfigureTactic` through the
autocast command. Paused and
in-flight local changes use the same rule application for display as the
simulation uses when the order arrives. The simulation owns target selection,
costs and spell timing. The UI never picks a combat target.

A legacy single selection keeps its old behaviour until edited. The book
shows a 100% threshold for legacy Heal and Always for legacy elemental
protection. Adding a second spell preserves those triggers. The primary
spell remains the first enabled ID in priority order. Additional rules and
recent threats use the optional automatic-spells entity section. A save with
no added state needs no section. The optional tactics section (version 181)
holds the mage settings, spell overrides and cast history. Old saves have
zero overrides and empty history. Party members keep their settings through
towns and mission entry. History and temporary impact timers belong to the
battle.

Run `TestReleaseMageClosesToHeal` and `TestReleaseHasteOnTheMove` on both games.
Run `TestReleaseFireSacrificeFinishesBothRings` on the first game.
Run `TestReleaseInvisibilityConcealsParty`, `TestReleaseFighterWeaponPanel`, `TestReleaseFighterHidingSAV`,
`TestReleaseInvisibilityRecipients`, `TestReleaseHiddenMageKeepsInvisibility`, `TestReleaseAutoSpellWholeBook`, `TestReleaseAutocastControlsInTheBook`,
`TestReleaseAutoSpellsSAVEAndColdLOAD` and
`TestReleaseAnAutomaticSpellStaysForTheNextMission` in `pkg/game` for each
installed game and language. The whole-book test grants all book rows to
isolate the control from character progression.

The interaction draws on per-spell automation in [Warcraft III](https://classic.battle.net/war3/basics/spellbasics.shtml)
and ordered conditional actions in [Final Fantasy XII](https://blog.playstation.com/archive/2017/07/07/extended-play-how-final-fantasy-xiis-gambit-created-one-of-the-most-distinct-rpgs-ever).
