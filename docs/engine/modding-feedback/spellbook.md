# Spellbook automation through the mod API

Upstream `7f20b3924` can compare attacks, lead a moving target, reserve
mana for healing and train a weaker school. Three changes would let
[party tactics](../AUTOCAST.md) move into a portable mod.

## Available today

- [Tutor](../../mods/examples/tutor/) uses [attack forecasts](../../mods/MODS.md#what-an-attack-would-do).
  An entry supplies its aim, mana cost, skill, first-impact damage, friendly
  exposure count and overlap with a damaging area. Returning its `pick`
  requests the listed cast. The forecast draws no random numbers.
- [Rotation](../../mods/examples/rotation/) uses the existing book entry,
  per-hero settings and `change` to alternate two attacks. A rejected
  spell and target cannot commit a setting change. Windows already support
  tabs, sliders, checkboxes and tooltips.
- The fork shares area damage, healing, continuous effect timing and
  Prismatic Spray target selection with the engine. Its planner still owns
  the settings, risk thresholds, priorities and movement behind
  `game.rules.party_tactics`.

A forecast uses actual protection and health. It reports the first impact
and a count of friendly units. A policy based on player knowledge needs to
distinguish unknown resistance from zero. A safe-area rule needs individual
exposure and later pulses. The same issue applies to hidden health when
choosing the weakest target.

## Requested extensions

### 1. Bind settings to book entries

Extend the existing book entry and `modui.Snapshot` with the selected spell,
learned rows and stable spell keys from the resolved catalog. A key must
survive the different numeric spell IDs in the two games. With the strip
closed the selected spell may be absent. Let an entry declare a mark and
tooltip for each known row and open its settings separately from the mage's
defaults. The game should own drawing, hit testing, shortcuts and pause.
Opening or closing a page must never change combat.

Add a bounded group of hero settings indexed by spell key. A setting has
one declaration, one type, a default and optional limits. Support the
three states *inherit*, *enabled* and *disabled*. Explicitly disabling Heal
must suppress automatic support and escort healing while leaving a manual
Heal available. Reset removes the override. Retain the other parameters
when toggling a spell off. With 24 rows, just one switch and one priority
per row would take 48 scalar settings before reserves or spell-specific
options. An indexed group also lets one page edit any learned spell.

For group selection, display mixed values and apply a field edit to eligible
owned heroes only. Resolve the affected hero IDs at input time and submit
a stable, bounded batch of typed setting commands. The simulation validates
ownership, spell access and limits. Preserve pending edits through saves.
Use the existing page and live setting builders for each control.

### 2. Offer ranked alternatives without revealing hidden information

Keep `on_cast` compatible. Offer a versioned opt-in decision at the point where
an automatic action can start. Let it see enabled spells before the native
single selection wins. Include ordinary support eligibility and distinguish
passing from deliberately declining an automatic action. Preserve explicit
player orders and the support-only stance. Never invoke two policies to spend
the same mage's turn. A party of several ready mages needs a documented
per-actor cadence and a shared work budget. The current global turn can miss
a short opportunity to escape or protect an ally.

Have the simulation construct immutable candidates. Give each a token local
to the event. A script may select a listed token. The engine resolves it to
an existing typed command and checks eligibility again. Limit candidate
counts, specify ordering and disclose incomplete searches. A truncated
search cannot prove that every enemy dies or every ally survives.

| Candidate facts to expose | Policy the mod can express |
| --- | --- |
| Spell key, cost, maximum mana, cost of the caster's Heal, effective level, trained level and skill cap | Keep a flat or percentage reserve **after** payment. Exempt Heal and Fire Sacrifice from the shared healing reserve. Train schools below their cap using skill before equipment bonuses. |
| Target ID, relation, visible health band, optional known HP and maximum HP, optional resistance by school, current visible action and threat to each ally | Finish a wounded ghost while the others pose equal threats. Treat unknown HP as potentially strongest. Choose threats to the caster or to allied mages. |
| Minimum effect, expected useful effect, maximum harm and known incoming allied hits, all computed from permitted facts | Count guaranteed finishes without a combat draw. Cap damage at remaining HP and discount damage already committed by another mage. Preserve the same target when alternating equivalent attacks. |
| Eligible patients, projected hit or field by school, source relation, effect duration, refresh and duplicate status | Heal a patient below 50% or compare missing HP with the minimum heal. Ward against friendly Poison Cloud as well as a visible hostile water spell. Refresh Haste as it expires. |
| Aiming cell, primary victim, projected footprint, vulnerable allies, neutrals, ongoing poison, overlap with planned fields and visible movement | Lead a Fire Ball and offset its centre. Compare Wall of Fire against poison it would remove. Apply separate risk limits to every exposed ally. |
| Legal wall placements, estimated change in path length by actor and influence on allied routes | Block a bridge before marching into contact. Ignore flying attackers for a ground barrier. Reject a wall that traps the escort. |
| Candidate landing, projected damage avoided, detection at application, cover provider and viable follow-up reach | Decide between Invisibility and Teleport. Prefer cover, or retain an attack from safety in aggressive mode. |
| Current order, allowed actions at a step boundary, travel cost and a safe next step | Pause a march for Haste, move into range of an endangered ally or approach a visible attack target. Never spend the cast or rotate the book merely for moving. |

Use the same knowledge checks for derived estimates and raw values.
`ruleUnit` currently passes actual HP and mana. The four scalar fields lack a
knowledge flag. A mod cannot infer whether the player knows an enemy's exact
HP. Returning unmasked predicted damage could likewise disclose an unknown
resistance. Unknown and zero need distinct representations. Keep enemy
orders, future rolls and hidden units private. A blind choice can use a
deterministic permutation of eligible IDs and a persisted cursor independent
of the combat random stream.

Keep the expensive calculations in the simulation. Reuse spell range, payload,
area footprints, movement, sight and collision tests. A script scores the
bounded results using integers. It should never scan the world once for every
cell and spell. For training at the default 25% margin, require both useful
damage and score to reach 75% of the best equivalent attack. A capped
school can still win on damage. Fixed priority, the target, a guaranteed kill
and safety constraints take precedence over rotation.

### 3. Complete the selected action safely

A script needs an admission result and a limited release check. Store the
accepted intent with the cast. At release the simulation rebuilds relevant
facts and validates the original aim. Permit cancellation, or a fresh legal
landing for a defensive Teleport. Keep ordinary mana payment, recovery and
effects. A paid cast can become unsafe. A cancelled spell must never pay a
second time or refund a cost the ordinary cast has already consumed.

Scope follow-up orders to the accepted intent. After an automatic Teleport,
defend the fighter who provides cover at the **final** landing or hold after a
march. A newer player order always wins, even if it repeats the old destination.
Let Invisibility suppress automatic attacks for its recipient while allowing
a direct player order. A detected mage under attack may still escape. These
choices need a recipient action filter and a release result. A caster-only
target selector cannot express them.

## Migration and acceptance

1. Keep vanilla selection, support and existing API 2 mods available without
   the tactics package. Route the richer policy through a separate opt-in
   capability. An unrelated mod using `on_cast` must never enable it.
2. Move book marks, inheritance, reserves and bounded history to live settings
   once the indexed schema exists. Map an old single selection to the normal
   armed spell. Preserve existing extended settings across a supported save
   migration. Do not silently reinterpret numeric IDs across game profiles.
3. Move ranking, rotation, risk presets and spell conditions to scripts in
   stages. Remove a native policy only once its replacement passes the same
   fixtures. Keep collision, targeting, path costs, admission and payment
   authoritative in `pkg/sim`.
4. Include policy version, resolved mod order and simulation inputs in peer
   agreement. Only the owner edits a hero and only the host edits shared
   settings. Replays, load and late join need the same accepted commands,
   history, outstanding cast, pending edits and replacement orders. Local
   selection, hints and animation time stay outside simulation state.

| Witness | Required result |
| --- | --- |
| Both games, absent mod and a passing API 2 rule | Preserve the upstream single selection, support order, random draws and world hashes. Check `TestPassingCastRuleKeepsDrawsAndHash` and `TestCastRuleSharesAutomaticChoices`. |
| Three equally threatening ghosts, first wounded, resistance unknown | Keep the wounded focus. Rotate eligible attacks without using exact hidden HP, hidden resistance or a future random roll. |
| Two mages, a poisoned ally and a wounded fighter just beyond reach | Count pending aid once. A higher-priority safe step toward the fighter can beat a routine shot. |
| Bridge, moving allies and a cloud | A wall that blocks ground attackers preserves the retreat route. A new ally in a planned blast forces a release check. Fire discounts the useful poison it removes. |
| Self-sacrifice, enemy at exactly zero projected HP or a pending poison pulse | Reject the cast. Require lethal minimum damage and a safe aftermath. The shared Heal reserve alone must not veto an otherwise valid sacrifice. |
| Save during a Teleport wind-up, then issue a new order | Preserve the new order across release, recovery and reload. Check the same case when the final cover provider changes. |
| Two peers and a late join with the same mod set | Compare hashes after each step, including an unauthorized edit, a pending valid edit and a failed script. Reject an incompatible set before play. Extend `TestLiveOrdersAgreeAcrossPeersAndJoin` and `TestCastRuleFightStaysEqualThroughSaveAndLoad`. |

The matrix defines proposed acceptance tests. The cost of evaluating every
eligible mage in a large battle still needs measurement.
