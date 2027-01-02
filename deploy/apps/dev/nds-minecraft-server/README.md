# nds-minecraft-server — day-to-day operations

This directory is the clone of the production backup with NDSHearts in testing.
The `deployment.yaml` has the "why" behind each decision; this file has the
**how**: the commands that get run after boot and don't belong in a manifest.

## Console access

`RCON` is enabled, inherited from the backup (`enable-rcon=true`, port 25575,
password in `/data/server.properties`). The `rcon-cli` shim is already in the
image:

```bash
kubectl -n dev exec deploy/nds-minecraft-server -c minecraft -- bash -c \
  'rcon-cli --password "$(grep ^rcon.password= /data/server.properties | cut -d= -f2)" <command>'
```

## Chunky: radius 8000 pre-generation

**Status: configured, NOT started** (decision of 2026-11-30). Chunky is installed
and the command below is ready; starting it is an operational decision, not a
deploy side effect. Radius 8000 is ~2× the radius 5000 already generated (393k
chunks in the overworld) and occupies the server's CPU for hours.

The radius does *not* live in config: `plugins/Chunky/config.yml` (version 2)
only has `language`, `continue-on-restart`, `silent` and `update-interval`. The
radius is a command argument (`chunky radius` / `chunky start`), and the
selection lives **in memory** — there's no way to persist it in git. That's why
the "configuration" is this block of commands.

### Start it (whenever you want)

In a single `exec`, so the selection isn't lost between calls:

```bash
kubectl -n dev exec deploy/nds-minecraft-server -c minecraft -- bash -c '
P=$(grep ^rcon.password= /data/server.properties | cut -d= -f2)
rcon-cli --password "$P" chunky world minecraft:overworld
rcon-cli --password "$P" chunky shape square
rcon-cli --password "$P" chunky center 22 49
rcon-cli --password "$P" chunky radius 8000
rcon-cli --password "$P" chunky start
'
```

The `22 49` center is the same as the backup's radius 5000 task (it's not 0,0 —
the production world's spawn is there).

### Monitor

```bash
kubectl -n dev exec deploy/nds-minecraft-server -c minecraft -- tail -f /data/plugins/Chunky/tasks.log
kubectl -n dev exec deploy/nds-minecraft-server -c minecraft -- bash -c \
  'rcon-cli --password "$(grep ^rcon.password= /data/server.properties | cut -d= -f2)" chunky progress'
```

Progress also goes to `/data/plugins/Chunky/tasks/minecraft/world.properties`
(`cancelled`, `chunks`, `time`). Measured history: radius 5000 → 393129 chunks
in 1h03; nether radius 2000 → 63001 chunks in 22min.

### Expected cost

| Radius | chunks (approx.) | time (at ~100 ch/s) |
| ---- | --------------- | ------------------- |
| 5000 (done) | 393k | 1h03 |
| 8000 | ~1006k | ~2h50 |

The `/data` on node `vps-1` is at **74% (52 GB free out of 193 GB)**. Radius
8000 more than doubles the generated region — it's not comfortable headroom.
**Measure `df -h /data` first**, and use `chunky pause` if it goes past 90%:

```bash
kubectl -n dev exec deploy/nds-minecraft-server -c minecraft -- bash -c \
  'rcon-cli --password "$(grep ^rcon.password= /data/server.properties | cut -d= -f2)" chunky pause'
```

`cancel` discards the task's progress (already-generated chunks stay). `pause`
preserves it and `continue` resumes — but `continue-on-restart: false` in
`config.yml`, so after a pod restart the task does NOT come back on its own.

## Trash item despawn

The `paper-world-defaults.yml` comes from the ConfigMap
`nds-minecraft-server-paper-config`, mounted at `/config` and copied by the
entrypoint to `/data/config` on every boot. It has `alt-item-despawn-rate`
enabled with **600 ticks (30s)** for 28 mining items — including `rotten_flesh`,
which wasn't in the backup's list.

The file in `/data/config` is **derived**: editing it by hand gets lost on the
next boot. The source of truth is the ConfigMap.

## What came from the backup and what's new

The name `nds-minecraft-server` stayed, but the content is the new server's base:
the **30 jars** from `~/minecraft-live-final-20261130.tar.gz` (the EnxadaHost
backup) live in the PVC, and `addons.txt` adds what the backup didn't have —
ChestLockLite, SCore + ExecutableItems/ExecutableCrafting, TickFlow,
Simple Voice Chat (a DVC dependency), LuckPerms, WorldEdit, GrimAC and Axiom
(the server; the editor requires the client mod).

On **2026-12-02**, `CrazyEnchantments` and `BetterStructures` left (on request)
and six plugins copied from the old NDS backup came in, with their original
configs: `TAB 6.2.1`, `PlaceholderAPI 2.12.3` (+ player/ndscoins/server
expansions), `SIR 2.6.1` (+ color/ignore/message/mute/nick/settings modules and
the extras), `ImageFrame 2026.1.5.0` (with the maps already created), `packetevents
2.14.0` (ExecutableItems softdepend) and `PeyajWhitelist 4.2`.

Two details that bit us:

- **`SCore` stays.** It's a `depend` of ExecutableItems and ExecutableCrafting;
  removing the "score" breaks the custom items and recipes.
- **PeyajWhitelist starts disabled** (`enabled: false` in
  `plugins/PeyajWhitelist/config.yml`), with the 82 names from `whitelist.json`
  already imported. Enabling it without reviewing the list is a guaranteed kick
  for anyone joining via Bedrock (XUID/gamertag): `/pwhitelist add <name>` and
  then `/pwhitelist on`.

The backup's jars are **not** in git (it's 500 MB of third-party artifact):
whoever recreates the PVC needs to run the backup's `minecraft-restore.sh`
first. The `dataprep` in `deployment.yaml` only touches files, never downloads
jars.

## Client mods (don't go on the server)

**Simple Text to Speech** is a **client-side** mod (Fabric/Forge) and uses
Simple Voice Chat, which already runs here. There's no equivalent server-side
plugin: the server can't install a client mod on its own, and a Fabric jar in
`plugins/` would just fail on boot. Anyone who wants TTS installs it on the
client:

- Modrinth: `simple-text-to-speech` (Simple Text To Speech), `client_side:
  required` / `server_side: unsupported`; requires Simple Voice Chat installed
  on the client too.
- The server already accepts the voice connection (`voicechat` 2.6.27, port
  26395/UDP).

The same goes for any other client mod. What the server delivers is the
resource pack (CraftEngine + `gui-pack`), not mods.

## CustomTrades: NPCs, and only with item prices

The `customtrades-1.3.0.jar` (Modrinth `pnYsliWy`) is in `addons.txt`. It creates
merchant NPCs (`/ct create <Name> <villager|wandering_trader|...>`, then
`/ct edit` while looking at the NPC) and does **not** touch vanilla villagers —
those are the `nds_balance` datapack.

The plugin was written around **PlayerPoints** and declares it as optional.
Without PlayerPoints installed (which is the case here, deliberately: a second
currency doesn't enter the economy), boot logs:

```
[CustomTrades] Failed to register events ... PlayerPoints does not exist
```

That's expected and only affects trades configured with a **points** cost: those
don't work. Trades priced in **items** use the server's normal `MerchantRecipe`
and work without PlayerPoints. Rule of thumb: every trader created here has to
have an item cost. If PlayerPoints ever comes in, the listener registers again
and point costs start working.

Data lives in `plugins/CustomTrades/` (traders, config), which the world reset
doesn't wipe.

## Balancing: what was measured in the new world

The `nds_balance` datapack is in `balance-pack/` (its own README, with the full
table). Run with **the server's 8 datapacks** (Terralith, Incendium, Nullscape,
Structory, D&T, T&T, Terratonic and `nds_balance`, same load order as dev) on
Paper 26.3-248, the offers generated by `getOffers()` were:

- level 5 librarian → fixed **Efficiency II / Unbreaking II** books
  (32 emeralds + book). No Mending, Silk Touch, Fortune or level III+.
- level 5 toolsmith → diamond pickaxe with Efficiency I or Unbreaking I,
  **64 emeralds, 1 use**.
- level 5 armorer → diamond chestplate **64**, helmet **49–51**, 1 use.
- enchantment traps from the old pool didn't show up; only `protection`,
  `unbreaking`, `efficiency`, `sharpness`, `smite`, `bane_of_arthropods`,
  `piercing`, `power` and `projectile_protection`, at most level II.
- buy trades remain: 16 iron → 1 emerald, 8 diamonds → 1 emerald; stick →
  emerald was removed.
- golem: `balance.iron-golem-spawn-chance: 0.35`, `limit: 2`, `radius: 16`
  (only `VILLAGE_DEFENSE`; golems built by the player don't go through the
  filter).

The validation world's seed is `3510971015912252450` (drawn on 2026-12-04) and
the `tools/mc-agent` E2E closed **26/26** on a previous reset, including
crafting and using the backpack.

## Anticheat (GrimAC) and the overworld border

**GrimAC** (`paper:grimac`, build 2.3.75-e42fa43) comes in through `addons.txt`
and bundles a relocated PacketEvents 2.14.1 — it doesn't conflict with the
`packetevents` 2.14.0 already used by SCore/ExecutableItems. It starts in
**alert** mode, with no automatic punishment (Grim's default is
`Punishments.enabled: false`); anyone with `grim.alerts` (OP by default) gets
the alerts. To enable punishment, edit `plugins/GrimAC/config.yml` and restart.

The **overworld** border is at **15,000 in diameter** (7,500 blocks on each side
of 0,0), with 0.2/block damage after a 5-block buffer. It's a datapack
(`world-pack/`, `nds_world`), not an ad-hoc command: the reset wipes `level.dat`,
where the border lives, and the pack's `minecraft:load` reapplies it on every
boot and in every new world. `dataprep` copies `nds_world.zip` to the stash and
to the current world, the same way it does with `nds_balance`.

Check in game:

```bash
kubectl -n dev exec -c minecraft deploy/nds-minecraft-server -- \
  rcon-cli 'worldborder get'
```

## Axiom

`paper:axiom-paper-plugin` (6.0.1+26.3) is only the **server half** of the
editor: whoever edits needs the Axiom client mod. It doesn't depend on
Via/TAB/NMS (declares `api-version: 26.3`) and `addons.txt` installs it on every
boot.

Anyone who is OP already has `axiom.all` (default OP). To allow editing for
non-OPs, grant `axiom.default` via LuckPerms — it's the set the author
recommends for a public server. Config in `plugins/AxiomPaper/config.yml`: the
defaults limit pack to 32 KB, reach to 256, blueprint sharing off, and
entity spawn/delete outside `axiom.default`.

## World: reset by seed (2026-12-04)

The `dataprep` `initContainer` wipes the map once and writes
`/data/.world-reset-2026-12-04-2` to the PVC. As long as the marker exists, no
restart wipes the world again.

The 2026-12-03 reset existed to **validate balancing before migrating to
production** (seed `20261203`). The 2026-12-04 resets only changed the seed:
`20261203` → `6915017188620095228` → `3510971015912252450` (Deployment's `SEED`
env). `dataprep` writes the seed to `server.properties` before the `rm -rf` and
backs up the previous world:

```
/data/backups/world-before-seed-2026-12-04-2.tar.gz   seed 6915017188620095228, minutes old
/data/backups/world-before-seed-2026-12-04.tar.gz     seed 20261203, 1h old
/data/backups/world-before-seed-2026-12-03.tar.gz     PRODUCTION clone, preserved
```

What is **not** wiped: `plugins/` (configs, databases, `professions.db`,
`ExecutableItems/`, `customtraders/`), `whitelist.json`, `ops.json`,
`usercache.json` and the **datapacks** (Terralith, Incendium, Nullscape,
Structory, Dungeons & Taverns, `nds_balance` and `nds_world`), which live in the
stash `/data/.datapacks` and are put back into `world/datapacks` in the new
world.

To wipe again **keeping the seed** (a conscious decision; wipes inventories and
advancements):

```bash
kubectl -n dev exec deploy/nds-minecraft-server -c minecraft -- \
  rm -f /data/.world-reset-2026-12-04-2
kubectl -n dev rollout restart deploy/nds-minecraft-server
```

To change the seed, the reset is a commit: change `SEED` in the Deployment and
change the date suffix in `dataprep`'s `marker` and `backup` (the new name avoids
overwriting the previous backup and forces the next reset to be explicit).
Changing only `SEED` in an already-generated world changes nothing; only the
next reset does. The validation world is disposable; production is migrated
after the numbers above are confirmed in game.

## Resource pack: Bedrock's is different (`bedrock-ui-pack/`)

The `item_model` the Java client reads **doesn't exist in Bedrock**. The
CraftEngine pack is Java format, and Geyser doesn't convert one into the other
(wiki: *"Geyser does not convert resource packs from the Java Edition format
into the Bedrock edition format"*). Consequence on mobile: the form button
falls back to the material's vanilla texture — the pickaxe in the profession,
for example — and when the material has no texture in Bedrock, the client draws
the **purple and black cube**. That was the case with `HEART_OF_THE_SEA` (the
file is `heartofthesea_closed`) and `BELL` (the bell is a block, not an item).

`bedrock-ui-pack/` solves both sides, with two different mechanisms:

- **pack** — `build_bedrock_ui_pack.py` takes the SAME PNGs from `gui-pack/`
  (the art is a single source), flattens them into `textures/items/<name>.png`,
  writes `item_texture.json` and builds `dist/nds-ui.mcpack`. The `bedrock-ui-pack`
  initContainer copies it to `plugins/Geyser-Spigot/packs/` on every boot.
- **mapping** — `dist/nds-ui.json` goes to `custom_mappings/`. It's what teaches
  Geyser to swap a **real item** with `item_model` for the Bedrock item. The
  form button doesn't need it: it sends a texture path and resolves directly in
  the pack. Today only the **backpack** uses this path (`CHEST` +
  `nascerdosol:icons/backpack`); without the mapping it shows as a regular
  chest. Mapping `minecraft:chest` doesn't affect in-game chests — Geyser
  matches by `item_model`.
- **plugin** — `Portal.texture(material, model)`: the `model` (`icons/profissoes`)
  becomes `textures/items/profissoes` and takes precedence over the material;
  the per-material map is only a fallback, with the two wrong names fixed.

```bash
# generate and check (the check fails if an icon from the code isn't in the pack,
# if a real item has no mapping, or if the mapping points outside the atlas)
python3 bedrock-ui-pack/build_bedrock_ui_pack.py --out bedrock-ui-pack/dist
python3 bedrock-ui-pack/check_bedrock_ui_pack.py bedrock-ui-pack/dist/nds-ui.mcpack
# -> ok: 38 textures, ... names referenced in code, 38 on the sheet
```

**Bump `PACK_VERSION` on every content change**: the Bedrock client caches the
pack by UUID+version, and with the same version reuses the cache — the player
keeps seeing the old pack. New mapping and pack only take effect on the next
join; `/geyser reload` makes the server aware of both without restarting Java.

The PNGs are 32x32; `textures/item_texture.json` exists for the client that
resolves via the atlas instead of the file. `backpack` is in both the pack and
the mapping — it's a menu icon and an inventory item at the same time.

## Java resource pack: a single one, via CraftEngine

Custom items use `item_model` — without the pack the player sees the wrong
texture. The backup's path (SCore's `selfHostPack`, which serves at
`/score/<pack>` on the game port) **is broken on Paper 26.3**: any GET returns
`404` and ExecutableItems itself logs `Unexpected end of file from server` on
boot. That's why the pack is served by CraftEngine, which also knows how to
stitch the other packs into its own.

The jar is **not** provisioned by the deploy: if the PVC doesn't have
`plugins/CraftEngine-*.jar`, `postStart` (`ce reload all`) fails silently and
nobody gets the pack. Install it hot with `/plugman load CraftEngine` (no
restart needed) and check `plugins` + `Loaded pack: nds-gui. Default
namespace: nascerdosol`.

Config (once, on the PVC; doesn't come from git):

- `plugins/CraftEngine/config.yml`
  - `resource-pack.merge-external-zip-files` lists
    `ExecutableItems/__textures__/ExecutableItems_Pack_1_21_4.zip` (path
    relative to `plugins/`).
  - `resource-pack.supported-version.min: 1.21.4` — the pack needs to open on
    the **oldest** version that joins (ViaVersion translates 1.21.4+); with
    `min: server` the pack came out in format 97 and the old client would
    reject it.
  - `delivery.strict-player-uuid-validation: false` — offline-mode server
    doesn't send the `X-Minecraft-UUID` header.
- `plugins/ExecutableItems/config.yml`: `selfHostPack: false`. Only CraftEngine
  sends the pack; two hosts fighting (and one of them on 404) generate errors on
  the client.

Generate/rewrite: on CraftEngine 26.11, `ce reload all` **responds via RCON**;
if the installed version complains, join as op and run `/ce reload all` in
game.

Check the generated zip and the actual download:

```bash
kubectl -n dev exec deploy/nds-minecraft-server -c minecraft -- \
  python3 -c "import zipfile,json;z=zipfile.ZipFile('/data/plugins/CraftEngine/cache/hosted/default/resource_pack.zip');print(len(z.namelist()));print(json.loads(z.read('pack.mcmeta'))['pack'])"
# {"pack_format": 46, "supported_formats": {"min_inclusive": 46, ...}}
```

The URL delivered to the client is `http://<ip>:25566/download/default?token=...`
(one-time-use token, 1 min). `curl` only gets 200 with `-A "Minecraft
Java/1.21.4"`; without the User-Agent, CraftEngine responds 403 on purpose
(`deny_non_minecraft_request`).

After changing `ExecutableItems_Pack_1_21_4.zip`, run `/ce reload all` again so
the pack incorporates the updated zip. The same applies to any change in
`gui-pack/`: the initContainer rewrites the tree, but the zip clients download
is only regenerated on reload. On boot this is already automatic (the
`minecraft` container's `postStart` waits for the server to respond and runs
`/ce reload all`); hot changes, without a restart, remain manual.

### Menu skin (`gui-pack/`)

The `/nds` menu on Java doesn't use a chest texture: the background is a **font
glyph** the size of the entire 54-slot window (176x222, player inventory
included) drawn in the inventory title. The player home (`nds`, opened
by `/nds`) uses `gui/nds_home.png` (slate panel, gold frame, "NASCER DO
SOL" title and a 3x3 grid of cards); `/ndsa` and the admin sub-screens use
`gui/admin.png` (same slate panel and gold frame, no baked title because the
breadcrumb is drawn over the header strip, and a 6x9 grid of wells for the
admin layouts); every other screen keeps `gui/menu.png`. The pack lives here
(`gui-pack/`, PNG generated by `make_gui.py`) and the Deployment's `gui-pack`
initContainer copies
it to `plugins/CraftEngine/resources/nds-gui/` before the server starts —
`pack.yml` at the root and the assets in
`resourcepack/assets/nascerdosol/...` (the tree CraftEngine reads; assets loose
at the pack root are silently ignored). CraftEngine merges it into the single
pack it already hosts, so there's no new download and no second host.

The **"Inventory"** label is drawn BY THE CLIENT in #404040 over the glyph.
Instead of a full-width light band (which cut through the panel), the art has
a short pill at y=125..137, only behind the text. The art also covers the 4
player inventory rows, but the slots are still vanilla — the player's item
lands in the right place.

**The copy uses `cp -L`**: the ConfigMap is mounted with symlinks (`..data`);
copying the symlink produces an empty pack for the generator and the glyph
disappears without error.

Check that the glyph made it into the generated pack:

```bash
kubectl -n dev exec deploy/nds-minecraft-server -c minecraft -- \
  python3 -c "import zipfile;z=zipfile.ZipFile('/data/plugins/CraftEngine/cache/hosted/default/resource_pack.zip');print([n for n in z.namelist() if 'nascerdosol' in n])"
# assets/nascerdosol/font/gui.json, assets/nascerdosol/textures/gui/{menu,nds_home,admin,logo}.png
```

### The logo and coin glyphs (`U+E011`, `U+E010`)

TAB draws two characters from this same font, outside the menu screens:

- `U+E011` — the logo. It is the header of the tab list
  (`header-footer.designs.default.header`), the title of the sidebar
  (`scoreboard.scoreboards.default.title`) and the first component of the
  in-world changelog board (`ChangelogBoard.LOGO_GLYPH`).
- `U+E010` — the coin, inline with the balance on the belowname objective and on
  the sidebar line.

Both are bitmaps in `gui.json` pointing at a PNG this pack carries
(`textures/gui/logo.png`, 140x32, drawn by `make_gui.py`; and the coin reuses the
existing `textures/item/icons/moeda_sol.png`, rendered at height 10).

**They must stay in git.** The providers were once hand-added on the server
only; the next deploy of `gui-pack/` regenerates `gui.json` from the repository
and silently drops whatever is not there, so every TAB line above turns into a
missing-glyph box. If a TAB screen shows an empty square where the logo used to
be, this is the first thing to check: the provider entry, not the PNG.

Changed `make_gui.py`? Run the script, commit the PNG (the ConfigMap is
generated from git) and, **after the rollout**, run `/ce reload all` in game.
CraftEngine does NOT rewrite the zip on boot: it only regenerates on reload, and
without that the old PNG keeps being served. Same rule as the ExecutableItems
pack.

To see the menu without opening the game, `gui-pack/preview.py` composes the art
with the icons and the title using the 1.21.4 textures/font and writes
`/tmp/nds-v2-preview.png`; pass `--admin` to mock `/ndsa` over `admin.png` into
`/tmp/nds-admin-preview.png`. Changed a seed layout? Update `ITEMS` or
`ADMIN_ITEMS` in the preview.

### The backpack

The `Mochila NDS` item is craftable and opens the virtual chest directly:

```
leather leather leather
leather  chest  leather
leather leather leather
```

It's **8 leather + 1 chest**. The icon (`backpack.png`, 16×16) goes into the
same pack as the menus as `icon-backpack.{png,item,model}` and the plugin points
the `minecraft:item_model` component to `nascerdosol:icons/backpack`. The item is
**not transferable by name**: what identifies it is the PDC `nascerdosol:backpack`
(byte 1), so a renamed chest doesn't open the virtual chest.

Right-clicking in the air (or a common block) opens the chest; on top of a
chest, table or another interactive block, the block takes precedence — sneak to
use the backpack. The content is the SAME as `/nds -> Baú virtual`, not a copy.

Test on the server (the bot crafts at the crafting table and uses the item):

```bash
cd tools/mc-agent && node agent.mjs backpack
```

### Trims: elytra, shields, swords and spears

Four Modrinth packs (the same as on Planet Minecraft), on build 26.3:

| pack | what it adds |
| --- | --- |
| `goats_elytra_trims` | trimmable elytra (intact and broken) |
| `ks_tiered_shields` | gold/copper/diamond/netherite shields + shield rebalance |
| `sword_trims` | all swords trimmable |
| `ks_spear_trims` | all spears trimmable |

They don't go in as a ConfigMap (they're ~12 MB and ~2,900 files) or into git.
The `trim-packs` initContainer runs `trim-packs/merge.py` on every boot: it
downloads the **pinned** versions from the Modrinth CDN to `/data/.trim-cache`
and builds

- `world/datapacks/nds_trims.zip` — recipes and the
  `minecraft:trimmable_armor` tag with elytra, `#minecraft:swords`,
  `#minecraft:spears` and the 4 armor pieces. Without the tag the smithing table
  refuses the item;
- `plugins/CraftEngine/resources/nds-trims-mc` (`namespace: minecraft`) — atlas,
  models and elytra textures;
- `plugins/CraftEngine/resources/nds-trims-kspack` (`namespace: kspack`) —
  shields, swords and spears.

The union is mandatory because all four rewrite the same two files
(`assets/minecraft/atlases/items.json` and `trimmable_armor.json`): without
merging, the last one loaded wipes the other's trims. `merge.py` also prunes from
the atlas the pickaxe/axe/shovel/mace textures (and the elytra variant
`kspack:`, which comes in the `minecraft` namespace) — they only exist in
neighboring packs we don't install, and referencing a missing PNG floods the
client log.

On boot CraftEngine logs `missing texture` for each material variant
(`sword_coast_trim_emerald`, `elytra_trim_iron`, ...). Those PNGs don't exist as
files on purpose: they're generated by the atlas's `paletted_permutations` on
the client, just like vanilla armor. It's expected noise, not a broken pack.

Without network the initContainer **doesn't** fail the boot: it logs and keeps
the previous pack. To update, change the URL/version in `trim-packs/merge.py`;
the cache is by name, so delete `/data/.trim-cache` if you change the content
while keeping the name.

## Nether and End closed (2026-12-04)

Only the overworld is open. The `pack-config` initContainer applies on every
boot, idempotently:

- `config/paper-global.yml` → `misc.enable-nether: false`
- `bukkit.yml` → `settings.allow-end: false`

Both files come from the backup and are **not** in the `/config` ConfigMap, so
the `sed` survives the entrypoint's copy (which only overwrites what's in the
ConfigMap). Neither Paper nor Bukkit regenerated these values on a restart.

To reopen them, change the two `false`s to `true` in the `pack-config` block in
`deployment.yaml` and restart the deploy.

## Bedrock (Geyser + Floodgate)

Geyser 2.12 from the backup is **NetherNet-only**: `transport: raknet` is
rewritten to `nethernet` on boot, so only **26.60+** Bedrock clients can join
(RakNet was removed from Geyser). Join has two stages, both on port 26600:

1. **TCP 26600** — embedded signaling (`signaling.mode: builtin`). This is what
   delivers the game's UDP address/port to the client.
2. **UDP 26600** — gameplay (WebRTC).

Config on the PVC (`plugins/Geyser-Spigot/config.yml`, doesn't come from git):

```yaml
bedrock:
  port: 26600
  webrtc-port: 26600
  transport: nethernet
  signaling:
    mode: builtin
    advertise-addresses: ["168.138.135.6:26600"]
    stun-discovery: false
```

Without `advertise-addresses`, STUN advertised the **NAT source port**
(11869/10052), which doesn't exist for anyone coming from outside. In the
deployment, Geyser's `containerPort` is **26600** (it was 10074, from the
backup) to match `hostPort: 26600`; with 10074, DNAT sent Bedrock to a dead
port.

Signaling test (from outside, must return JSON):

```bash
curl http://168.138.135.6:26600/v1/join
# {"name":"Minecraft 26.3 - servidor dos amigos","protocol":2225,"version":"26.62",...}
```

UDP gameplay test (the packet must show up in the host's `tcpdump`):

```bash
ssh ubuntu@168.138.135.6 'sudo -n tcpdump -Uni any "udp and port 26600" -c 5'
# on another machine:
python3 -c 'import socket;socket.socket(socket.AF_INET,socket.SOCK_DGRAM).sendto(b"x",("168.138.135.6",26600))'
```

**Status on 2026-12-02:** TCP responds 200 on `/v1/join`, but **no UDP comes
in** to the host — tested on 26600, 26395 (voice) and 3478 (TURN), zero packets.
It's OCI's *security list*, not the cluster (the `hostPort` DNAT is correct and
"pokes through" the host's `INPUT`). Allowing **UDP 26600** ingress (and 26395,
if voice is used) to `0.0.0.0/0` on the subnet fixes it; without that, the
client gets past signaling and hangs on the 30 s handshake.

Floodgate warns `empty prefix` on boot: Bedrock names come in without a prefix.
It works, but a Bedrock name equal to a Java account collides — if that happens,
set `username-prefix` in `plugins/floodgate/config.yml`.

## Plugins that come in by download

The list is the `nds-minecraft-server-addons` ConfigMap (`addons.txt`), read by
`MODRINTH_PROJECTS=@/templates-addons/addons.txt`. Without `REMOVE_OLD_MODS`, the
30 jars from the backup stay on the PVC. To check what loaded:

```bash
kubectl -n dev logs deploy/nds-minecraft-server -c minecraft | grep "Loading server plugin"
```

## `dataprep` plugin cleanup

On every boot, before the server: it removes `voicechat-bukkit-2.6.25.jar` (the
addon installs 2.6.27; two jars with the same `plugin.yml` give
`Ambiguous plugin name 'voicechat'`) and the `LagFixer`, `RoseGarden`,
`MagmaCore`, `MyPet` and `SongodaCore` folders, which have no jar in the backup.
It's idempotent and doesn't fail the boot.

## Performance

- `SIMULATION_DISTANCE=5` and `VIEW_DISTANCE=10` (the player sees far; redstone,
  growth and AI only run within a 5-chunk radius).
- `alt-item-despawn-rate` at 600 ticks (30 s) for 28 mining items (includes
  `dirt` and `cobblestone`; it's what holds the trash after the adjustment
  below).
- `USE_AIKAR_FLAGS=true` (G1 with 32 MB regions) on a 4G heap.
- TickFlow and UltimateStacker on (stuck villager, redstone loop, mob stack).
  In TickFlow, `fast-trash-despawn` is **off** — see below.
- `unsupported-settings.disable-world-ticking-when-empty` stays `false` on
  purpose: turning it on saves CPU with the server empty, but farms and furnaces
  of whoever's offline. It's a gameplay decision, not performance.

### Block drops disappearing in 1 tick (2026-12-03)

Symptom: breaking a grass block (drops dirt), stone (cobblestone), dirt, gravel,
andesite, diorite or granite showed the item for an instant and it vanished.

Cause: TickFlow's `fast-trash-despawn` listens to `ItemSpawnEvent` and calls
`item.setTicksLived(5100)` for those 7 materials. 5100 assumes Spigot's
`item-despawn-rate: 6000` (6000 − 5100 = 900 ticks = 45 s), but this server's
`spigot.yml` is at **1200** (60 s). Age 5100 is already above the limit at
spawn, so the item is removed on the next tick.

Fix: `fast-trash-despawn.enabled: false`. The list it covered is already in
Paper's `alt-item-despawn-rate` (30 s), so nothing is lost. The `pack-config`
initContainer reapplies the `false` on every boot (idempotent); on a newly
created PVC, TickFlow's config only exists after the first boot, so on that
first boot the drop still vanishes until the following restart.

Measured on 2026-12-02, empty server (no player):

| when | pod CPU | TPS (1m/5m/15m) |
| --- | --- | --- |
| right after boot, with the orphan process on the VPS | 2077m | 10.8 |
| after killing the orphan and stabilizing | 79–96m | 20.0 / 18.8 / 18.8 |
| after the full `tools/mc-agent` suite (13 scenarios), empty | 58m | 20.0 / 20.0 / 20.0 |

The 2-core spike was a `java` from the old server left running on the VPS
(it wasn't the pod). If TPS drops again, the first place to look is
`ps -eo pid,pcpu,cmd | grep java` **on the VPS** before blaming a plugin.
