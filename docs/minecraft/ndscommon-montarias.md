# Mounts, saddles, and taming — the NDSCommon plugin

New saddles, item taming, and seven mounts with a passive. The design is the same
as the rest of the server: **the code lives in the jar, the numbers live in
Postgres**, and the `/ndsa` panel writes to them. Changing a horse's taming chance
needs no deploy, no restart, no kick.

```
jar  modules/common/            → NDSCommon.jar
API  modules/api/internal/domain/ndscommon/  → admin_mounts screen + GET /v1/ndscommon/config
pack deploy/apps/dev/nds-minecraft-server/mounts-pack/          → Java art (CraftEngine, item_model)
pack deploy/apps/dev/nds-minecraft-server/bedrock-mounts-pack/  → Bedrock art + Geyser mapping
```

## The two sources of truth

| What | Where | How it changes |
|---|---|---|
| behavior (chance, saddle, stamina, passive) | `server_settings`, keys `ndscommon.*` | `/ndsa` → **Mounts**, prompt right away; the plugin rereads every 10 s (`/ndscommon recarregar` forces it) |
| key catalog (name, icon, unit, default, range) | `modules/api/internal/domain/ndscommon/settings.go` | API deploy (`dev` → `main`) |
| plugin code | `modules/common/` | `dev` → CI → digest → ArgoCD; or hot reload (`/plugman reload NDSCommon`) |

The API **always** returns the whole catalog resolved (default included). That is
why a new database and a tuned database follow the same path in the plugin: what
Postgres has wins, what is missing falls back to the code's default.

## The items and the crafts

Recipe in the 3×3 format: **8 of the border material + 1 in the center**. The
crafts are registered at boot and removed before registering again (hot reload does
not duplicate a recipe).

| Item | Border (×8) | Center | Use |
|---|---|---|---|
| Sela de Ouro | gold ingot | saddle | the reference saddle: 100% speed/jump, ability level 1 |
| Sela de Diamante | diamond | **gold saddle** | 225% (125% above the gold one), ability level 2 |
| Maçã Dourada Suprema | gold ingot | apple | taming a **horse** |
| Semente de Ouro | gold nugget | seed | taming a **chicken** |
| Trigo Dourado | gold nugget | wheat | taming a **cow** |
| Osso Dourado | gold nugget | bone | taming a **wolf** |
| Favo Dourado | gold ingot | honeycomb | taming a **bee** |
| Alga Dourada | gold nugget | seagrass | taming a **turtle** |
| Membrana Estelar | amethyst shard | phantom membrane | taming a **phantom** |

The **vanilla saddle remains craftable** (3 leather + 2 iron ingots), but the
plugin treats it as the `normal` tier: 75% speed and jump, **without** an ability.
Whoever wants the full mount swaps it for gold or diamond.

The item's identity in Java is the PDC (`ndscommon:item`), not the name. Renaming,
enchanting, or messing with the CMD does not turn a gold saddle into a vanilla one.

The nine recipes go into the **recipe book** of whoever joins the server
(`discoverRecipe` on join): without that, the 3×3 shape does not appear anywhere
and the gold saddle would become trial and error.

## Taming (and why it takes a while)

The chance is **per attempt**, not per animal: each item given rolls once and has
a cooldown (`ndscommon.taming.cooldown-ms`, 900 ms by default). With a 2% chance
per roll, the median for a horse is ~35 attempts — the "minutes of trying" are on
purpose.

| Mount | Passive | Common item | % | Gold item | % |
|---|---|---|---|---|---|
| Horse | Trample | apple | 2.0 | Maçã Dourada Suprema | 7.0 |
| Chicken | Feather Wings | seed | 1.0 | Semente de Ouro | 6.0 |
| Cow | Purifying Aura | wheat | 1.5 | Trigo Dourado | 6.5 |
| Wolf | Hunting Instinct | bone | 1.5 | Osso Dourado | 6.5 |
| Bee | Vital Buzz | any flower | 1.0 | Favo Dourado | 6.0 |
| Turtle | Submarine Shell | seagrass | 1.5 | Alga Dourada | 6.5 |
| Phantom | Dark Flight | membrane | 0.8 | Membrana Estelar | 5.8 |

The tamed animal's owner lives in the PDC (`ndscommon:owner`). `Tameable`
(horse/wolf) uses the vanilla owner; the other five use the PDC. On taming, the mob
becomes **persistent** (`setPersistent`): without that the phantom despawned during
the day and the owner lost the animal without understanding why.

The **phantom is the sun exception**: while it is being tamed it does not catch
fire (on the first click the plugin removes `ShouldBurnInDay`, otherwise dawn killed
the animal in the player's hand — measured in dev). Mounted, the sun keeps costing
dearly: `passives.phantom.sun-damage` (2.0 by default) and the message "Desça para a
sombra".

## Keys in `/ndsa`

The **Mounts** screen is in slot 38 of the hub (`admin_mounts`, up to 28 rows per
page). Each row shows the label, the current value with unit, and the code default.
Click → prompt → type the number; a value outside the range is refused.

Ranges and defaults live in `settings.go`; the API test and the jar's `Settings`
need to agree with them. Groups:

- `taming.<mount>.base` / `.golden` — %
- `taming.cooldown-ms` — ms between attempts
- `saddle.<normal|gold|diamond>.speed|jump|ability-level` — multiplier / level
- `movement.*` — speed of each mount
- `stamina.*` — max stamina, saddle multiplier, drain, and recovery
- `passives.*` — damage/radius/chance/amplifier of each passive

The aura/hunt passives roll once per second (`tick % 20`), because the config
chance is **per roll**. The exception is the horse's trample: it runs **every
tick**, because at 0.34 blocks per tick the horse passes through the whole target
in less than two ticks and the once-per-second check missed the kill (the real test
gave "vida 10 -> 10" even when riding over it). The per-target cooldown (1.2 s)
still prevents double damage.

## How the mount moves

The server is Paper 26.3, and in this version the NBT `NoAI` **freezes the mob
completely**: it does not integrate velocity or gravity (a `NoAI:1b` mob loose in
the air stays still). A mount that another plugin left `NoAI` does not move until
it is thawed. On mounting, `Mounts.start()` saves the mob's `isAware()` and
`hasAI()`, turns both on (`setAware(true)` frees the goals, `setAI(true)` restores
ticking and physics — they are different flags), and restores them in `stop()`. The
tamed phantom is the exception: it always returns with `aware=false`, so it never
attacks the owner.

Movement has two paths:

- **Six mounts** (chicken, cow, wolf, bee, turtle, phantom): the plugin writes the
  velocity to the mob every tick, from the player's `Input`.
- **Horse**: it is `PlayerRideable`, and `AbstractHorse#travel` recalculates the
  passenger's `Motion` every tick — any velocity written by the plugin is erased.
  With a real client, the client sends the position (`move_vehicle`) and vanilla
  drives; the plugin only writes the rotation. Without a driving client (bot/test,
  or more than 600 ms without a movement packet), the plugin moves the horse via
  `teleport(..., RETAIN_PASSENGERS)`, refusing the step when the destination
  collides.

## Deploy (dev only)

1. Push to `dev` touching `modules/common/**` → **Plugin NDSCommon** workflow
   publishes the image and commits the digest to the dev manifest.
2. ArgoCD applies; the `ndscommon` initContainer copies the jar and rewrites
   `plugins/NDSCommon/config.yml` with the **dev** API key.
3. Packs: `mounts-pack` (CraftEngine) and `bedrock-mounts-pack` (Geyser + mapping)
   enter via initContainer on every boot. The Java pack is merged into the pack
   CraftEngine already hosts; the phone downloads the `.mcpack` and the mapping.

First installation of a new jar is with the server **offline** (the jar is not in
`plugins/` until boot). After that, hot reload:

```bash
tools/ndshot/nds-hotdeploy.sh --dev ndscommon
```

Regenerating the art after swapping a PNG:

```bash
python3 deploy/apps/dev/nds-minecraft-server/mounts-pack/build.py
python3 deploy/apps/dev/nds-minecraft-server/bedrock-mounts-pack/build.py
```

**Bump `PACK_VERSION` in `bedrock-mounts-pack/build.py` on every content change**:
the Bedrock client caches the pack by UUID+version and reuses the cache.

## Testing in dev

```bash
# full acceptance: 9 items, taming, saddles, speed, dismount, reload
node tools/mc-agent/live-mounts.mjs

# the 7 mounts actually moving (fixed track at 6000/6000)
node tools/mc-agent/live-mounts-ride.mjs

# fleet: 7 bots (nds-agent-1..7) mounted and moving at the same time
node tools/mc-agent/live-mounts-fleet.mjs

# recipe book: joins with a new name (does not inherit discoveries) and counts the
# nine recipes in the `recipe_book_add` packet; removes the name from the whitelist at the end
node tools/mc-agent/probe-recipes.mjs
```

Taming is a **chance** per click (`taming.<type>.*`); the harness insists until the
PDC marks the owner, because a single click only measures luck. `NoAI:1b` is the
fixture for the tests (stationary mount); the plugin thaws it on mounting.

The fleet opens 7 connections from the same IP: Paper's `connection-throttle` drops
whoever joins together, so the script spaces logins ~4 s apart. The accounts
`nds-agent-1` … `nds-agent-7` need to be on the dev whitelist (`nds-agent` already
is).

```text
/ndsgive gold_saddle          → gold saddle in hand
/ndsgive diamond_saddle
/ndsgive supreme_apple        → taming item
/ndscommon                    → config state (source, last sync, error)
/ndscommon recarregar         → forces a reread now
/nds                      → Mounts? no: /ndsa → Mounts (admin)
```

Minimal flow: give a gold saddle + Maçã Dourada Suprema, tame a horse (mount and
test Trample), open `/ndsa` → Mounts and change `taming.horse.golden` to
`100`; within 10 s the next item tames on the first attempt — with no restart.

## PC and phone

- **Java (PC)**: `item_model` (`ndscommon:<id>`) points to the definition in
  `assets/ndscommon/items/<id>.json` of the Java pack, which CraftEngine merges
  into the single pack. Each item is **three** files: texture, definition, and
  model.
- **Bedrock (mobile/Geyser)**: Geyser **does not** convert Java packs. The
  `nds-mounts.mcpack` brings the texture in the item atlas and
  `custom_mappings/nds-mounts.json` matches `item_model` + CMD to the Bedrock item
  (`nds:<id>`). Without the mapping, the gold saddle shows up as a common saddle on
  the phone.

## What does not exist yet

- Pig, strider, and skeleton horse were left out of this first delivery.
- The Phantom's ability burns in the sun and applies fatigue, as requested; the
  damage is `passives.phantom.sun-damage`.
- There is no persistence of "tamed mount" beyond the animal itself in the world:
  if the mob dies, the taming dies with it.
