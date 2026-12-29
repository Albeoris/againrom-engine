# Party automation on 0.183

Upstream `7f20b3924` handles group collection in both games. Press **P** with
the party selected. The [collection rules](../../story/2101_2200/2131/story.md)
cover assignments, blocked routes and the search budget. Remove `party-loot`
from an older launcher list.

## Gameplay profiles

The two fighter mods run together on upstream 0.183.0 in both games.
Put [weapon-sets](../../mods/examples/weapon-sets/) and
[weapon-practice](../../mods/examples/weapon-practice/) under `mods`
beside the starter or select their parent folder in the starter. Tick
each mod per game. From this checkout use
`-mods-dir docs/mods/examples -mods weapon-sets,weapon-practice`.

For all four mods on the fork use
`-mods-dir docs/mods/examples -mods party-tactics,weapon-sets,weapon-practice,clear-path`.
Each package can run alone.

| Player choice | Implementation | Remaining work for a portable mod |
| --- | --- | --- |
| [Party tactics](../AUTOCAST.md) | The book, movement and tactical decisions use `game.rules.party_tactics` in the fork. Upstream [tutor](../../mods/examples/tutor/) offers school training and attack forecasts. | [Bind per-spell settings, mask forecasts and offer movement and defensive actions.](spellbook.md) |
| [Weapon sets](../QOL.md#fighter-weapon-sets) | [The script](../../mods/examples/weapon-sets/main.star) uses `on_weapon`, `ui.kit` and `ui.swap` for two pairs and ordered targets including flyers. | [Carry items between missions, report specific threats and draw reserve gear.](weapon-sets.md) |
| [Weapon practice](../QOL.md#fighter-practice) | [The script](../../mods/examples/weapon-practice/main.star) uses the upstream `on_attack_finished` event and `give_experience`. | None for whole-point awards. |
| [Clear path](../QOL.md#clearing-a-blocked-pursuit) | The fork gates the pursuit rule with `game.rules.clear_path`. | [Offer a route comparison and a legal temporary target.](clear-path.md) |

Use one weapon controller and one practice policy at a time. The manifests
exclude `hands` with `weapon-sets` and `practice` with `weapon-practice`.
The [1.0 panel](../../mods/legacy/weapon-sets/) needs the fork. A script
with `on_weapon` takes priority over that panel.
The [rotation example](../../mods/examples/rotation/) demonstrates an
independent API 2 spell choice and per-hero settings.

## Engine changes

- `PackElements` groups identical runs while preserving prices and item identity.
- Save windows reuse the list and selection. Background encoding uses a detached snapshot.
- Solo speed keys reach 4,096 ticks per second. The options slider reaches 128. Network pace is unchanged.
- The spellbook border follows presentation time. The low-resolution book uses the compact text layout.

## Saves and network play

On this fork, keep the campaign mod enabled and add the four gameplay mods
to the same game in the starter. Load the existing mission or town and save
in a new slot. [Changing mods in a campaign](../../mods/MODS.md#changing-mods-in-a-campaign)
describes which settings carry over and when missing content prevents a load.

The world reader distinguishes older party sections numbered 173–177
and 180–184 by their tags. Upstream hand sets use 180 with tag `HND1`.
Current party sections use 181–185. The old weapon training balance is
retained for compatibility. The script grants whole points per event.

Peers must use the same build, game and ordered gameplay mods. In-process
tests exercise the order queue and world hashes. A join during an automatic
equipment change or escape still needs a two-host test.
