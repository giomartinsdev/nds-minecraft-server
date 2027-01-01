# Changing the server without knocking it down: API, reload, and restart

This is the runbook for "changing something in NDS without taking 20–30 players
offline". Written after closing the hot reload path (2026-12-10), with
the split module jars (`NDSConfig`, `NDSUI`, the gameplay modules, `NDSHearts`, and `NDSProfessions`) reload-safe.

When the change **cannot** stay live even for 3 s (large schema rollout,
import, data fix), the path is stopping all of NDS with one click and then
bringing it back up: [`minecraft-parada.md`](minecraft-parada.md).

## The three layers

| Layer | Examples | How it enters | Knocks it down? |
|---|---|---|---|
| **1. Content and state** | screens, slots, texts, icons, toggles, polls, guilds, notifications, rules the API renders | API deploy (`dev` → `main`); seed runs on pod boot | **no** — at most 2–3 s of error for whoever opens the menu during the rollout |
| **2. Our plugins' code** | `NDSConfig.jar`, `NDSUI.jar`, gameplay module jars, `NDSHearts.jar`, `NDSProfessions.jar` | build + `/plugman reload <Plugin>` | **no** — closes the menu of anyone who has it open, no kicks |
| **3. Platform** | Paper, Geyser, Floodgate, ViaVersion, world, datapack | restart (~2 min) or proxy | **yes** (or zero with a proxy) |

The rule that keeps this healthy: **the API owns the data and rules; the plugin
owns execution**. Listening for damage to take a heart, counting blocks for XP,
opening a chest, drawing the sidebar, and talking to Simple Voice Chat have to
run inside the server — that does not become HTTP in the middle of a tick.

## Layer 1 — what is already zero downtime

Everything `/nds` draws is read from Postgres on every open. Changing:

- text, icon, slot, order, lore of a button;
- turning a module on/off (`ops.module_flags`);
- new screen, poll, notification, guild tag;
- menu seed, including fixing an already-seeded database;

is **UPDATE/INSERT + API deploy**, without touching the game. API deploy is the
repo's normal flow (`dev` → PR → `main`), and ArgoCD rolls out the pod; the
database stays up.

## Layer 2 — hot reload of our jars

### Command matrix

| What changed | Command | Scope |
|---|---|---|
| NDSUI (menus / `/nds` / `/ndsa`) code | `/plugman reload NDSUI` | whole jar |
| NDSConfig (config / HTTP / contracts) code | `/plugman reload NDSConfig` | whole jar; dependent modules stay loaded |
| Any split gameplay module (`NDSStats`, `NDSPets`, `NDSNotify`, `NDSGuilds`, `NDSStorage`, `NDSEconomy`, `NDSWorldManagement`, `NDSAI`) | `/plugman reload <Plugin>` | whole jar |
| NDSHearts code | `/plugman reload NDSHearts` | whole jar |
| NDSProfessions code | `/plugman reload NDSProfessions` | whole jar |
| NDSConfig `config.yml` | `/ndsa recarregar` | menu settings; anti-kick interval is also live via the domain sync; modules enabled at boot (sidebar, hide-armor) require a jar reload |
| NDSHearts `config.yml` (catalog, life, passives, prices, seals) | `/ndsa coracoes recarregar` | state reapplied to online players |
| NDSProfessions `config.yml` | `/ndsa profissao recarregar` | HUD and messages (rates/settings and blocks live in API/Postgres via `/ndsa profissao xp`; API credentials are boot-only) |
| Domain values (`shop.*`, `ndscoin.*`, `hearts.*`, `professions.*`, plugin switches) | `/ndsa` → Central de domínio (no command) | API-only deploy; the plugins reread `GET /v1/nds-domain/config` every 30 s, and the local reload commands force an immediate refresh |
| Geyser config | `/geyser reload` | **config only**; jar version requires restart |
| TAB config | `/tab reload` | groups, header, scoreboard |
| PlaceholderAPI expansions | `/papi reload` | reloads expansions from disk |
| datapack | restart (or `/minecraft:reload`, carefully — see below) | recipes/loot tables |
| **new** plugin (a jar that did not exist yet, e.g. CoreProtect) | restart (`nds-coreprotect-install.sh`) | jar + data folder; not hot reload |

NDSHearts' `api-url`/database credentials and NDSProfessions'
`api-url`/`api-key` (which select API persistence vs the offline
`professions.db` fallback) are only opened at boot: changing the connection is a
restart or jar reload, not `/ndsa` config reload. Catalog, prices, and rules are
reload; infrastructure is not.

### The disable contract that makes reload work

A reload is `onDisable()` → old classloader goes out → new jar → `onEnable()`.
Bukkit does **not** cancel tasks or remove everything on its own, so each jar now
does, on disable:

- **flush** of what is state: playtime, pending chest, the profession API mirror
  queue (player rows, settings, placed blocks; local `professions.db` only in
  offline mode), `prices.yml`, `sealed.yml`;
- **cancels its own tasks** (`Scheduler.cancelTasks(this)`) — feeds, sidebar,
  scans, anti-kick, hide-armor, passives;
- **closes its own executors** (NDSHearts' `Store` has two threads,
  `writer`/`loader`): `shutdown` + `awaitTermination`, otherwise every reload
  would leave two threads holding the old classloader;
- **closes only the inventories it opened** (the plugin's own holders);
- **unregisters what survives disable**:
  - PlaceholderAPI's `%ndsguilds_tag%` and `%ndshearts_count%` expansion
    (`persist=true` does not go away on its own — without this the old one
    answers from the dead classloader);
  - `HeartsApi` / `ProfessionService` from `ServicesManager`;
  - heart recipes (`removeRecipe`); on reload, kinds removed from `config.yml`
    are also deleted, not just re-registered;
- does **not** run a destructive boot operation: `normalizeHearts()` (sealing/
  returning overflow above the cap) remains restart-only. Lowering
  `pvp.max-hearts` in production requires a restart, on purpose. The separation
  is a system property (`nds.hearts.booted`) that survives the classloader: the
  JVM's first `onEnable` normalizes, any `/plugman reload` afterward only
  reloads state. On the FIRST jar swap to this version the marker does not exist
  yet (the old code did not write it), so that reload runs the normalization once
  — that is the transition. After it, never again.

What reload does **not** fix: new static state. Avoid mutable `static` in the
jars; if you need it, clear it on disable. Each reload leaves a bit of old class
in the JVM (Metaspace). 20–50 reloads do not hurt; hundreds do — that is why the
weekly restart (or the proxy) remains recommended.

### Dev: testing reload

Prerequisite: `paper:plugmanx:j22EUw2Y` (3.2.1) in this repo's
`configmap-addons.yaml`. ArgoCD applies it on the next boot of `nds-minecraft-server` (`deploy/apps/dev/nds-minecraft-server`).

```bash
# builds, uploads, checks sha256 INSIDE the pod, reloads, and waits for "ready"
tools/ndshot/nds-hotdeploy.sh --dev ndsui

# the same, 20 times — that is the static state/leak test
tools/ndshot/nds-hotdeploy.sh --dev ndshearts --loop 20
```

Without the cluster kubeconfig on the operator's machine, point the binary (the
script uses the same `kube` wrapper as `minecraft-restore.sh`, so `sh -c` and
redirections pass through ssh intact):

```bash
# When your kubeconfig is not local, set KUBECTL to your authorized cluster wrapper:
KUBECTL="<kubectl-wrapper>" \
  tools/ndshot/nds-hotdeploy.sh --dev ndsui
```

The script uses `kubectl exec` on the dev deployment (configured in the script) and `rcon-cli` with
the password read from `/data/server.properties` **inside the pod** (never passes
through local stdout). Dev players are not kicked.

The jar swapped in dev is **ephemeral**: the manifest's initContainers rewrite
`/data/plugins/*.jar` from the image on every pod boot. That is on purpose — the
versioned digest remains the truth, and a dev restart goes back to the CI build.
If the test needs to survive a roll, take the normal path (commit in `dev` → CI →
ArgoCD).

Manual smoke test, with a player online:

```text
/nds                 → opens and closes the menu
/ndsa                → staff panel
/ndsa teste          → menu selftest
/ndsa coracoes recarregar
/plugman list        → all 14 plugins green
```

And in the log: `NDSUI ready`, `NDSConfig ready`, `NDSHearts pronto`, `NDSProfessions ready`,
with no `Exception` after the reload line.

### Production (external game panel)

Production does **not** run in the cluster. The new jar enters through the panel;
the script makes a local backup of the current jar, writes the new one to
`/plugins/<Jar>`, downloads it back and compares byte by byte, swaps it by rename,
and only then reloads.

Merging a plugin change to `main` runs this path automatically:
`.github/workflows/plugin-panel-hotdeploy.yml` takes the jar built by the plugin
workflow and executes `nds-hotdeploy.sh --panel <plugin> --sim-eu-sei --jar
<artifact>` with the repository secret `PANEL_TOKEN` (exposed only to that
step). On reload failure it restores the previous jar and reloads it; CI never
restarts or stops the server. `workflow_dispatch` on `main` runs the same path
for one plugin.

Manual usage remains available for recovery and operator-initiated deploys:

```bash
PANEL_TOKEN_FILE="$PANEL_TOKEN_FILE" \
  tools/ndshot/nds-hotdeploy.sh --panel ndsui --sim-eu-sei
```

Rules that still apply (see `minecraft-ops-painel.md`):

- **without an explicit order from the owner in the current conversation, do not
  run it**; `--sim-eu-sei` is the acknowledgment, not a formality;
- `files/write` is a raw body (`--data-binary`, `application/octet-stream`) — the
  script already does it that way;
- the backup of the previous jar stays in local `.nds-hotdeploy/`, and the copy
  on the server ends in `.bak-<date>`;
- did the reload fail? the script **restores the previous jar and reloads**; if
  not even that comes back, the server stays as it is and you report it — it does
  not restart on its own.

If the reload returns an exception, the path is: read the log, fix it in `dev`,
repeat the script in `dev` until `--loop 20` passes, and only then production.

## What does NOT reload (and why)

| Piece | Why not | Way out |
|---|---|---|
| Paper | it is the server; a real reload does not exist | ~2 min restart in the window |
| Geyser (jar) | `/geyser reload` only rereads config; classes do not go out | restart |
| Floodgate | same | restart |
| ViaVersion/Backroads | protocol translation at boot | restart |
| datapack | recipes/loot tables enter at boot | restart (or `/minecraft:reload` with the server empty) |
| world | a loaded region is not reloadable | restart |

**Never** use Paper's `/reload confirm`. It reloads *all* plugins in the same
classloader, including the ones that are not reload-safe (Geyser, Floodgate,
Grim, ExecutableItems) and is the classic path to a zombie server. For one of our
plugins, the command is `/plugman reload <Plugin>`.

### And the 2-minute restart?

When the change is platform-level, the restart remains the path. To reduce the
cost:

1. **restart in the window** (06:15, panel schedule) — that is what already
   exists;
2. **restart when empty** — you can trigger it from the panel when nobody is
   online; it is not zero downtime, it is zero players affected;
3. **proxy** (phase 3, optional): Velocity + Geyser/Floodgate on the proxy +
   `VelocityReconnect` (holds the player and reconnects) or NanoLimbo. It is the
   only path to a true "restart without kick", and it requires a second
   allocation on the host. Until then, 95% of the pain is already gone with
   layers 1 and 2.

## Quick diagnosis

| Symptom after reload | Likely cause | Fix |
|---|---|---|
| `/nds` disappeared, `Unknown command` | invalid jar/no `plugin.yml` | script rollback; check the build |
| `%ndsguilds_tag%` duplicated or frozen | old PAPI expansion still registered | the new disable unregisters it; if it persists, `/papi reload` |
| old heart recipe still crafts | kind removed without `removeRecipe` | reload again with the new jar; restart clears the table |
| doubled XP | `AdventureProfessions` or two jars listening | check `plugins/`, remove the duplicate, reload |
| TPS drops after several reloads | old tasks still alive / Metaspace | real restart; open an issue with the log |
| menu opens empty | API down or wrong `api-key` | `/ndsa recarregar`, check the API pod |

## Related files

- `tools/ndshot/nds-hotdeploy.sh` — the script for both targets.
- `deploy/apps/dev/nds-minecraft-server/configmap-addons.yaml` — PlugManX in dev.
- `modules/nds-ui/.../NdsUiPlugin.java`, `MenuSession.java`, `HeartsBridge.java`
  — lifecycle, menu session and bridge.
- `modules/nds-config/.../NdsConfigPlugin.java`, `NdsRuntime.java` — shared config
  reload and contracts.
- `modules/nds-guilds/.../NdsGuildsPlugin.java`, `GuildTagExpansion.java` — PAPI
  register/unregister.
- `modules/nds-hearts/.../NdsHeartsPlugin.java`, `Recipes.java`,
  `HeartsApi.java` — catalog and recipe reload.
- `modules/nds-professions/.../NdsProfessionsPlugin.java` — flush and close.
- `.claude/skills/nds-hot-reload/SKILL.md` — the summary for agents.
