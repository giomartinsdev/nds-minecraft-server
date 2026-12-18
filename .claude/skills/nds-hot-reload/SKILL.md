---
name: nds-hot-reload
description: Use BEFORE changing anything on the NDS Minecraft server (menu, rules, plugin code, config, restart). Decides which of the three layers a change belongs to — API/Postgres, hot reload of our three plugin jars, or a real restart — and walks the safe path with backup, verification and rollback. Load it when the user asks to change the game without kicking players, to hot reload a plugin, to edit heart/profession config, to deploy a jar, or to restart the panel server.
---

# Skill: change NDS without bringing it down

Full runbook: `docs/minecraft/minecraft-hot-reload.md`. Production rules:
`docs/minecraft/minecraft-ops-painel.md` and `AGENTS.md`. This file is the
summary that decides **where** the change goes.

## Zero rule

The panel server (production, `server f0431aea`) **does not restart and does not
receive a jar without an explicit order from the owner in the current
conversation**. Plugin hot reload is a documented exception, but it also requires
an explicit order. Failed? The server stays as it is and you report it.

## Decide the layer before writing code

| The change is… | Layer | Path |
|---|---|---|
| text, icon, slot, order, lore, screen, button, toggle, poll, notification, guild, seed | **1 — API** | SQL/seed in the `modules/api` repo, test, deploy `dev → main` |
| NascerDoSol `config.yml` | **2a — config** | edit the YAML and `/ndsa recarregar` (sidebar/anti-kick enabled at boot: jar reload) |
| NDSHearts catalog/life/passives/prices/seals | **2a — config** | edit the YAML and `/ndsa coracoes recarregar` |
| NDSProfessions HUD/rates | **2a — config** | edit the YAML and `/ndsa profissao recarregar` |
| `NascerDoSol` / `NDSHearts` / `NDSProfessions` code | **2b — jar** | build + `tools/ndshot/nds-hotdeploy.sh` |
| Paper, Geyser, Floodgate, ViaVersion, datapack, world | **3 — restart** | ~2 min window or proxy (future phase) |

Unsure between 1 and 2b? If it can be described as data (number, text, list,
rule), it is layer 1. If it needs a game event (damage, block, chest, sound,
sidebar, voice), it is 2b.

## Layer 1 — checklist

1. Change in `modules/api/internal/postgres/seed.sql` and/or domain.
2. **Test first** (skill `feature-first-tdd`): scenario in
   `modules/api/tests/features/*.feature` + step, including an already seeded
   database.
3. `go test ./tests/ -count=1` green twice.
4. Commit on `dev`, CI publishes the image, ArgoCD rolls out the API pod.
5. No game restart; the menu reads from Postgres every time it opens.

## Layer 2a — config without jar

```text
/ndsa recarregar              # NascerDoSol
/ndsa coracoes recarregar     # NDSHearts (reapplies life/passives to online players)
/ndsa profissao recarregar    # NDSProfessions
/geyser reload                # Geyser config only
/tab reload                   # TAB config
```

`normalizeHearts()` (sealing surplus above the cap) and rescheduling sweeps
**do not** run on reload, on purpose — neither on `/ndsa coracoes recarregar` nor
on `/plugman reload` (a system property marks "already booted in this JVM"). Did
you touch `pvp.max-hearts`? That is a restart.

## Layer 2b — jar without restart

```bash
tools/ndshot/nds-hotdeploy.sh --dev nascerdosol
tools/ndshot/nds-hotdeploy.sh --dev ndshearts --loop 20     # leak test
tools/ndshot/nds-hotdeploy.sh --panel nascerdosol --sim-eu-sei   # production
```

The script: builds → checks the jar → keeps the previous one → uploads → checks
sha/cmp → `plugman reload` → waits for the `ready` line in the log → automatic
rollback if it fails. Before production, `--loop 20` has to pass on dev.

The jar **must** be reload-safe. When touching lifecycle:

- `onDisable`: flush, `Scheduler.cancelTasks(this)`, close only your own
  inventories, unregister PAPI/ServicesManager, remove recipes.
- `persist=true` in PAPI does not go away by itself: keep the expansion and call
  `unregister()`.
- No mutable `static` without cleanup on disable.
- Bridge between jars is by reflection + JDK/Bukkit types (never a type from the
  other jar); resolve the object on every call, do not keep the instance.

## Never

- Paper's `/reload confirm` — reloads everything in the same classloader and
  leaves a zombie server.
- Swap a Paper/Geyser/Floodgate jar thinking reload will solve it.
- `files/write` with JSON in the body (it is a raw body: `--data-binary` +
  `application/octet-stream`).
- Print a token/key to stdout; read it from a file.
- Run production outside the owner's window/order.

## Failed?

1. Read the log (`/logs/latest.log` in the panel, `/data/logs/latest.log` on dev).
2. The script restores the previous jar by itself; if it did not restore it, do
   the rollback with the `.bak-<data>` and reload.
3. Fix it on dev, run it again, and only then repeat production.
4. Report what happened — do not invent a restart to "get back quickly".
