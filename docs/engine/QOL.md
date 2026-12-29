# QOL.md — deliberate improvements beyond ROM1

This ledger records conveniences the owner accepts or may accept that are not claims about ROM1
fidelity. It keeps three different questions apart:

- `docs/divergences/README.md` says where againrom and researched ROM1 behaviour differ;
- `pipeline/BACKLOG.md` says which large ROM1 behaviours this build still lacks;
- this file says which optional or additive improvements againrom wants beyond ROM1.

A QoL row is not implementation authority by itself. `ACCEPTED` authorizes a later contract to
scope the feature; `CANDIDATE` asks for an owner decision first. A story that changes hashed state,
save form, economy or combat still follows the normal pipeline. If a QoL replaces original
behaviour rather than adding an opt-in route while keeping the original route available, it also
needs a divergence row.

The seat alone allocates `QOL-NNN` ids. Rows are append-only. A delivered item stays here as
`BUILT`; a declined or superseded idea stays with that decision so it is not proposed again as new.

Decision: `ACCEPTED`, `CANDIDATE`, `REJECTED`. Delivery: `OPEN`, `PARTIAL`, `BUILT`, `SUPERSEDED`.

| ID | Improvement | Decision | Delivery | Fidelity guard | Next decision or dependency |
|---|---|---|---|---|---|
| QOL-001 | Tactical pause: stop simulation, issue commands, then execute them in issue order on resume | ACCEPTED | BUILT | Pause is explicit; stopped frames run no simulation tick and change no digest. The original running route remains available | Built by `0041-world-clock`; its production witness queues stopped orders and applies them on the first resumed tick |
| QOL-002 | Speeds below and above ROM1, including a much faster game | ACCEPTED | BUILT | The original nine 8–32 tick-per-second speeds remain exact rungs and the default remains 16. Extension rungs exist only beyond their ends | Game Options reaches 128 ticks per second at position 11. The + and − keys cover 1–4,096 ticks per second (DIV-2121) |
| QOL-003 | Manual single-player merchant restock that forces stock regeneration | ACCEPTED | OPEN | Never automatic and never available to an unsynchronised multiplayer peer. One explicit action changes the same saved shop state ordinary generation owns | Decide price or time cost, cooldown, confirmation, RNG source and whether every town or only the current shop is rebuilt |
| QOL-004 | Several spells armed for autocast on one unit | ACCEPTED | BUILT | With party-tactics a caster can mark every eligible spell. The book exposes mage defaults and spell overrides. Targeting uses visible threats, card knowledge and area safety. Manual casts and legacy single selections remain available. | [Book controls, priorities, targets, reserve and save behaviour](AUTOCAST.md) |
| QOL-005 | Inventory workbench: useful grouping, filtering, sorting and less pointer travel | ACCEPTED | OPEN | Opening or changing a view never reorders canonical item instances. Any real move remains an explicit deterministic inventory command | Split into presentation-only filters, comparison, safety tags and bulk actions before dispatch; do not make one oversized inventory story |
| QOL-006 | Named equipment sets that equip a complete outfit in one action | ACCEPTED | OPEN | Applying a set is one atomic validated equipment command. Capacity, wear rules and item identity are checked before any slot changes; failure leaves the old outfit intact | Decide number and names of sets, where names persist, town versus combat availability and what happens to displaced gear |
| QOL-007 | Fighter weapon sets | ACCEPTED | BUILT | The weapon-sets script selects an owned pair. The engine validates and equips both hands in one step. Only the active hand slots contribute bonuses. | See [Fighter weapon sets](#fighter-weapon-sets) |
| QOL-008 | Autocast policies inspired by Allods 2 | CANDIDATE | PARTIAL | Allods 2 is design inspiration, never evidence for ROM1. | QOL-004 covers priority, mana reserve, healing thresholds and elemental responses. Mage tactics add threat preferences, rotation, movement prediction and limits on friendly fire. |
| QOL-009 | Item lock, favourite and junk tags | CANDIDATE | OPEN | Tags do not change item stats or stacking. Locked items are excluded from sell, drop and bulk-transfer commands unless explicitly unlocked | Decide whether tags persist in a save or only in the local profile and whether equipment-set members are locked automatically |
| QOL-010 | Side-by-side item comparison with exact stat, resistance, spell and price deltas | CANDIDATE | OPEN | Read-only projection of the same recompute and price paths production uses; it never invents a second item calculator | Define comparison target for pack, ground loot and shop, and how unknown or conditional effects are shown |
| QOL-011 | Take-all and bulk transfer between sack, pack and shop | CANDIDATE | OPEN | Expands to a deterministic sequence of ordinary validated moves. Capacity or price failure reports the untouched remainder rather than deleting or duplicating items | Decide ordering, partial-success policy, confirmation and whether junk or locked tags participate |
| QOL-012 | Tactical planning overlay with queued waypoints, order preview and undo while paused | CANDIDATE | OPEN | Extends `QOL-001`; no queued plan enters simulation until resume, and preview state is not hashed | Decide per-unit queue depth, append versus replace gesture, undo scope and whether simultaneous party orders share one resume tick |
| QOL-013 | Quick save, quick load and rotating autosave checkpoints | CANDIDATE | OPEN | Uses the ordinary save envelope and never overwrites a named owner save without a visible retention rule | Decide slots, rotation depth, safe moments, ironman exclusion and whether quick load is available during combat |
| QOL-014 | Rebindable controls plus UI and text scaling | CANDIDATE | OPEN | Input and presentation profiles are local settings; simulation commands and original-size rendering remain available | Split key conflicts, controller support, integer UI scale, font scale and colour-accessibility overlays into bounded client stories |
| QOL-015 | Shop ergonomics: filters, affordability and equipability cues, remembered category | CANDIDATE | OPEN | Read-only presentation over current stock and party state. It neither regenerates stock nor changes prices | Start only after item identity and original UI text consumers land; keep `QOL-003` as the sole restock action |
| QOL-016 | Post-mission loot summary with explicit collect actions | CANDIDATE | OPEN | A summary never grants an item that is absent from the surviving ground/corpse state and never auto-collects without an owner rule | Decide whether it is informational only, whether collection obeys distance and capacity, and how inaccessible loot is represented |
| QOL-017 | Numbered unit control groups with camera recall | CANDIDATE | OPEN | Stores only local selection shortcuts; selecting a group submits no simulation command and does not alter party membership | Decide group count, replace/add gestures, dead-member cleanup and double-press camera behaviour |
| QOL-018 | Path, attack-range and spell-area previews before committing an order | CANDIDATE | OPEN | Read-only projection of the production pathfinder and targeting rules. The preview never becomes a second admission rule | Split movement, ranged line, area footprint and blocked-target reasons; every preview must be checked against the command's real result |
| QOL-019 | Configurable auto-pause on events such as enemy sighting, low health or completed cast | CANDIDATE | OPEN | Auto-pause only raises the existing `QOL-001` stop after the triggering tick; it neither rewinds nor changes that tick's deterministic result | Decide event list, per-character thresholds, cooldown against pause spam and whether a queued command suppresses a trigger |
| QOL-020 | Static three-star purple marker on every visible enchanted item icon | ACCEPTED | SUPERSEDED | The static mark is removed; plain code-keyed icons remain unchanged and the replacement remains presentation-only | Superseded by story `1059`, which implements the decoded procedural trail, Potion exception, measured surface census and per-surface clocks |

## Clearing a blocked pursuit

Enable [clear-path](../mods/examples/clear-path/) to allow finishing blows.
A plain launch leaves the original pursuit policy in place.

A computer unit pursuing a living enemy can finish a fallen unit on the
same movement layer, including an ally. It compares routes to attack range
in ticks. Each step uses the mover's speed, terrain and slope. Entering a
body's footprint adds the estimated weapon cycles needed to reach −10 HP,
including accuracy, damage reduction and recovery. The fall timer runs
during travel and attacks. A tie favours a route without finishing blows.
The estimate uses no random draws and omits turns and future unit movement.

The pursuer commits one step or one physical swing at a time. The swing
uses the current weapon rolls and preserves the pursuit order, diplomacy
and kill credit. A revived unit cannot take the finishing blow. A unit
already below −9 HP receives no further blows. The cell stays occupied
until normal teardown releases it. Player orders and spell selection keep
their existing rules.

## Intake rule

Add a candidate when it is concrete enough to state an observable result and a fidelity guard. Do
not add generic wishes such as “better UI”. When the owner accepts a candidate, change only its
decision and sharpen its unresolved choices; implementation still starts from a normal contract.

Every landing updates `Delivery` and names its story or commit. A partial landing states the exact
remainder in the row rather than marking the whole idea built.

## Fighter weapon sets

[Weapon sets 2.0](../mods/examples/weapon-sets/) runs on upstream API 2.
The [script](../mods/examples/weapon-sets/main.star) opens a fighter window
beside the hero card. It uses `on_weapon` to choose between two recorded
pairs. The engine validates the switch and keeps the selected attack.
The [controls and limits](../mods/examples/weapon-sets/README.md) apply
to both games. The previous-weapon key also works on a plain launch.

### Fork panel for existing campaigns

The [1.0 package](../mods/legacy/weapon-sets/) still selects the fork's
extended panel. Keep it in a separate mods folder with the campaign's
other mods. Both versions use the same ID. The following controls and
timers belong to 1.0.

Select one fighter with a pack. Click the crossed sword and bow in the
spellbook corner of the portrait. The button uses the installed item icons
and the colour of the game's book. A mage keeps the book. A group has no
individual weapon button.
The highlighted pair is in hand. The arrows below the other pair select
a weapon in the pack and a compatible shield, including the shield already
in hand. An empty choice clears the item. The same shield can serve both
pairs. The arrow that exchanges the sets changes their numbering only.
A spare keeps its pack weight. The portrait uses the installed item icon
behind the shoulder and omits the spare shield.

| Control | Effect |
|---|---|
| Manual | The default. Click the spare set or use Shift+W in either game. W alone also works without the quests card. |
| By distance | Prefer melee within striking distance and shooting outside it. Use I if both weapons serve the same range. |
| Prefer I | Use I except when a condition calls for II. |
| Against magic | Off by default. Choose II for any recognised hostile spell or a specific element. A visible targeted cast, an incoming projectile or an observed hostile hit can trigger the switch. A hit stays relevant for 32 simulation ticks. |
| Health below | Off by default. Choose II below 25, 40, 50 or 75 percent. Release this condition after healing ten percentage points above the chosen threshold. |

With [party-tactics](../mods/examples/party-tactics/) enabled, the [Invisibility](AUTOCAST.md#invisibility) row controls the fighter's
behaviour while hidden. It remains available in Manual mode and applies
to both weapon sets.

Both automatic modes use the only suitable ranged set against a flying
opponent, even at melee distance or under a health or magic condition.
The fighter checks both sets before an explicit attack. If the bow is in
the pack, the fighter equips it first. The ordinary attack then uses the
new range and the selected target. A later order takes precedence.

On the ground, either condition takes precedence over distance. A direct switch holds
through combat. Ordinary changes have an eight-tick cooldown. A gap of
16 ticks separates fights. An automatic order waits for player commands
and the current strike. It keeps the target. An item with an unsupported
effect or a change to health, mana, Body or Spirit requires a manual
switch. The shield can follow on the next equipment step.

The rules belong to each fighter. A mission save keeps the two choices,
the manual override and the remaining timers. A new mission retains
configured items in the party's possession and starts with fresh timers.
The default W history of an unconfigured unit still ends with its mission.
Older saves open in manual mode.

## Fighter practice

[Weapon practice](../mods/examples/weapon-practice/) grants 50% on a miss
and 5% on an incoming attack. The [script](../mods/examples/weapon-practice/main.star)
uses `on_attack_finished` and `hit_worth` from the upstream
[combat facts](../mods/MODS.md#combat-facts) API. This includes enemy
misses and fully absorbed blows. Movement, guarding, nearby kills and
spell damage alone earn nothing.
