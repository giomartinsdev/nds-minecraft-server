---
name: nds-hot-reload
description: Use BEFORE changing anything on the NDS Minecraft server (menu, rules, plugin code, config, restart). Decides which layer a change belongs to — API/Postgres, config reload, hot reload of the reload-safe plugin jars, or a real restart — and walks the safe path with backup, verification and rollback. Load it when the user asks to change the game without kicking players, to hot reload a plugin, to edit heart/profession config, to deploy a jar, or to restart the game server.
---

# Skill: change NDS without bringing it down

- Full runbook: [`docs/minecraft/minecraft-hot-reload.md`](../../../docs/minecraft/minecraft-hot-reload.md)
- Production rules: [`docs/minecraft/minecraft-ops-painel.md`](../../../docs/minecraft/minecraft-ops-painel.md)
- Repository rules: [`AGENTS.md`](../../../AGENTS.md)

This file is the summary that decides **where** the change goes.

## Zero rule

The production game server (managed through its external game panel) **does
not restart and does not receive a jar without an explicit order from the owner
in the current conversation**. Plugin hot reload is a documented exception, but
it also requires an explicit order. If a step fails, the server stays as it is
and you report it.

## Decide the layer before writing code

| The change is… | Layer | Path |
|---|---|---|
| text, icon, slot, order, lore, screen, button, toggle, poll, notification, guild, seed, dimension settings | **1 — API** | SQL/domain/seed in `modules/api`, test, deploy `dev → main` |
| NDSConfig `config.yml` (`/plugins/NDSConfig`; legacy `/plugins/NascerDoSol/config.yml` is imported once if the new file is missing) | **2a — config** | edit YAML and `/ndsa recarregar` (sidebar/anti-kick options enabled at boot require a jar reload) |
| NDSHearts catalog/life/passives/prices/seals | **2a — config** | edit YAML and `/ndsa coracoes recarregar` |
| NDSProfessions HUD/messages | **2a — config** | edit YAML and `/ndsa profissao recarregar` (XP rates live in the DB) |
| Dimension ticket price/duration (`ndsdimensions.*`) | **2a — config** | `/ndsa` → Dimensions or `/ndsa dimensoes ...`; plugin rereads every 10 s, `/ndsa dimensoes reload` forces it |
| `NDSConfig` / `NDSUI` / gameplay module jars / `NDSHearts` / `NDSProfessions` code | **2b — jar** | build + `tools/ndshot/nds-hotdeploy.sh --dev <app>` |
| `NDSDimensions` / `NDSChestsImprovements` code, new plugin, Paper, Geyser, Floodgate, ViaVersion, datapack, world | **3 — restart** | restart window or proxy |

Unsure between 1 and 2b? If it can be described as data (number, text, list,
rule), it is layer 1. If it needs a game event (damage, block, chest, sound,
sidebar, voice), it is 2b.

## Layer 1 — checklist

1. Change in `modules/api/internal/postgres/seed.sql` and/or the domain.
2. **Test first** (`nds-api-first` skill / feature tests): scenario in
   `modules/api/tests/features/*.feature`, including an already-seeded database.
3. `cd modules/api && go test ./tests/ -count=1` green twice.
4. Commit on `dev`; CI publishes the image and ArgoCD rolls out the API pod.
5. No game restart; the menu reads from Postgres every time it opens.

## Layer 2a — config without jar

```text
/ndsa recarregar              # NDSConfig
/ndsa coracoes recarregar     # NDSHearts (reapplies life/passives to online players)
/ndsa profissao recarregar    # NDSProfessions
/geyser reload                # Geyser config only
/tab reload                   # TAB config
```

`normalizeHearts()` (sealing surplus above the cap) and rescheduling sweeps
**do not** run on reload, on purpose — neither on `/ndsa coracoes recarregar` nor
on `/plugman reload` (a system property marks "already booted in this JVM"). Did
you lower `pvp.max-hearts`? That is a restart.

## Layer 2b — jar without restart

```bash
tools/ndshot/nds-hotdeploy.sh --dev ndsui
tools/ndshot/nds-hotdeploy.sh --dev ndshearts --loop 20     # leak test
```

Production requires the owner's explicit order in the current conversation and
the panel token supplied from a file; the script's `--sim-eu-sei` flag is the
operator acknowledgment, not a formality.

The script: builds → checks the jar → keeps the previous one → uploads → checks
sha/cmp inside the server → `plugman reload` → waits for the ready line in the
log → automatic rollback if it fails. Before production, `--loop 20` has to pass
on dev.

The jar **must** be reload-safe. When touching lifecycle:

- `onDisable`: flush, `Scheduler.cancelTasks(this)`, close only your own
  inventories/executors, unregister PAPI/ServicesManager, remove recipes.
- `persist=true` in PAPI does not go away by itself: keep the expansion and call
  `unregister()`.
- No mutable `static` without cleanup on disable.
- Shared ports/contracts live in `nds-config`; new module jars declare runtime
  dependencies in `plugin.yml` and compile against siblings as `provided`.
- Legacy bridges to `NDSHearts`/`NDSProfessions` are by reflection + JDK/Bukkit
  types; resolve the object on every call, do not keep the instance.

## Never

- Paper's `/reload confirm` — reloads everything in the same classloader and
  leaves a zombie server.
- Swap a Paper/Geyser/Floodgate/ViaVersion jar or datapack/world thinking reload
  will solve it.
- Use `files/write` with JSON in the body (it is a raw body: `--data-binary` +
  `application/octet-stream`).
- Print a token/key to stdout; read it from a file.
- Run production outside the owner's window/order or without verifying the
  uploaded file and backup.

## Failed?

1. Read the log (panel `/logs/latest.log`, dev pod `/data/logs/latest.log`).
2. The script restores the previous jar by itself; if it did not restore it, do
   the rollback with the `.bak-<date>` copy and reload.
3. Fix it on dev, run it again, and only then repeat production.
4. Report what happened — do not invent a restart to "get back quickly".
