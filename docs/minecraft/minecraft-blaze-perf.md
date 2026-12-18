> **Note (2026-12):** this document came from `gio-random-projects` along with
> the Minecraft stack. Paths were rewritten for this repository's layout
> (`deploy/`, `modules/`); passages recounting old incidents may still use the
> names from back then.

# Blaze performance tuning (Paper 26.3)

The game server runs on Blaze (`sd-br13.blazebr.com`, game `26179`), not in the
cluster. Access is SFTP on port `14000`; the root is the server folder, so
`/server.properties` over SFTP is the file the panel calls `server.properties`.

This document records **what was changed, why, and how to roll back**. The
previous versions are on the server itself with the `.pre-perf-20261206-122619`
suffix (or `.bak-…`, from earlier changes).

## The diagnosis before touching anything

`spigot.yml` was already dialed in: `mob-spawn-range: 6`, low
`entity-activation-range`, `merge-radius` 6.5, hopper 8/8,
`max-entity-collisions: 2`, `sync-chunk-writes=false`,
`region-file-compression=lz4`. None of the logs from the last three days had
`Can't keep up` — that is, **the server was not lagging**; the tuning is margin,
not rescue.

The item that still has no answer is the **heap**. `user_jvm_args.txt` does not
set `-Xmx`, so the value comes from the Blaze panel. With 38 plugins (Grim, Via,
Geyser, CraftEngine, FMM, ExecutableItems, voicechat×3…), 4 GB is tight and the
symptom would show up as a GC pause, not as a culprit plugin. **Checking the plan
in the panel** is the next highest-impact step.

## What changed

| File | Before | After | Why |
|---|---|---|---|
| `config/paper-world-defaults.yml` | `anti-xray.engine-mode: 2` | `3` | Mode 2 decides block by block in each sent chunk. Mode 3 decides once per layer: less CPU, and still hides ore exposed in caves (mode 1, which would be the cheapest, does not hide it). Cuts the outbound packet size ~2× because identical layers compress better. |
| `config/paper-world-defaults.yml` | `chunks.delay-chunk-unloads-by: 10s` | `2s` | 10s kept a chunk loaded (RAM + entity ticking) after everyone left. The destination chunk of whoever is walking stays loaded. |
| `server.properties` | `entity-broadcast-range-percentage=100` | `75` | Fewer entity position packets per player. The nametag/mob fades a bit earlier — the only visible effect. |
| `plugins/TAB/config.yml` | `default-refresh-interval: 500` | `1000` | TAB evaluates the placeholder for ALL online players 2×/s for belowname and sidebar. 1 s is the same pace as NascerDoSol's sidebar and half the PlaceholderAPI cost. |

anti-xray's `hidden-blocks` was **not** trimmed: the 23-block list is what mode 3
uses to seed fakes, and cutting items from it weakens the protection with no
measurable gain.

## What was NOT changed (and why)

- **`view-distance`** stays `10`. Dropping to 8 is the biggest per-player gain,
  but the horizon shrinks — it is a gameplay decision, not a config one.
- **`simulation-distance: 4`** is already at the bone.
- **`network-compression-threshold: 256`** — with Geyser and voice, raising it
  makes bandwidth worse.
- **`per-player-mob-spawns: true`**, `optimize-explosions`,
  `redstone-implementation: ALTERNATE_CURRENT` — already right.
- **`purpur.yml`** (61 KB) is **inert**: this server is Paper, not Purpur. It does
  not weigh anything, but it misleads whoever goes to edit.

## How to apply and revert

The server does **not** have `enable-rcon` (`server.properties`), so you cannot
reload from outside. `paper-world-defaults.yml` and `server.properties` only take
effect after a **restart**; TAB accepts `/tab reload` in game.

Reverting is copying the `.pre-perf-20261206-122619` over the file and
restarting:

```bash
# example, over SFTP
cp /config/paper-world-defaults.yml.pre-perf-20261206-122619 /config/paper-world-defaults.yml
cp /server.properties.pre-perf-20261206-122619 /server.properties
cp /plugins/TAB/config.yml.pre-perf-20261206-122619 /plugins/TAB/config.yml
```

## Disabled plugins

Disabling is **renaming the `.jar`** to `.disabled`: the server does not load it,
`config.yml` and the databases stay intact, and going back is renaming it back.
None of these had player data.

| Plugin | Disabled on | Why | Back |
|---|---|---|---|
| TickFlow | 2026-12-06 | See below | `mv TickFlow-1.3.1.jar.disabled TickFlow-1.3.1.jar` |

### TickFlow (jar read and decompiled)

The jar was downloaded and decompiled (`javap`): 31 classes, 10 features. Most
of it repeats what this server's Paper/Spigot already does:

| Feature | Does Paper already cover it? |
|---|---|
| `armor-stand-optimization` | Yes, and better (`entities.armor-stands.tick: false`) |
| `projectile-cleanup` | Yes (`non-player-arrow-despawn-rate: 20`) |
| `xp-merging` | Yes, with a larger radius (`merge-radius.exp: 6.0`) |
| `fast-trash-despawn`, `item-merging` | Already off in the config |

What it did that was **unique** — and why it was removed:

- `chunk-entity-limiter` (25 of the same type per chunk): the only real gain.
  Losing it leaves only `spawn-limits` from `bukkit.yml`, which is global.
- `villager-lobotomy`: every 5 s it marks `setAware(false)` on a trapped villager
  (good) **and** zeroes `setUses` of trades with a 5% chance (bad: book trades
  never lock, and with the `nds_balance` datapack it becomes infinite emerald
  economy).
- `adaptive-spawn-throttling` / `adaptive-growth-throttling`: under low TPS they
  cancel spawns and throttle sugar cane/cactus/kelp/bamboo — a silent gameplay
  change.
- Sends bStats: telemetry from a third-party closed plugin.

If the villager effect is wanted later, you can get close without a plugin in
`paper-world-defaults.yml`:

```yaml
tick-rates:
  behavior:
    villager:
      acquirepoi: 200        # default 120
      validatenearbypoi: 100 # default 60
```

## Other candidates (not applied)

38 plugins is a lot for the server's size. The remaining candidates, from the
clearest to the most debatable, are recorded for when there is a `/spark`
measurement:

- **GrimAC + ViaVersion + ViaBackwards** — the log warns
  `ViaBackwards on 1.21.2+ unsupported` (vehicles for old clients). It is the
  biggest isolated CPU gain **if** all players are already on 26.3.
- **CraftEngine × FreeMinecraftModels × ExecutableItems/SCore/ExecutableCrafting**
  — three custom item stacks; whichever are not in use are boot and tick time
  paid for nothing. `CustomTrades` logs `Nexo nicht gefunden!` and is probably
  dead.
- **ImageFrame / AxiomPaper / JourneyMap** — heavy, only worth it if used.
- **Essentials** logs `unsupported server version` and complains about Vault
  (LuckPerms exists, Vault does not).

The way to decide is to measure, not guess: `/spark profiler start`, 60 s with
people online, `stop`, and read what is at the top.
