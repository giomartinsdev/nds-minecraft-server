> **Note (2026-12):** this document came from `gio-random-projects` along with
> the Minecraft stack. Paths were rewritten for this repository's layout
> (`deploy/`, `modules/`); passages recounting old incidents may still use the
> names from back then.

# Minecraft whitelist: opening it to everyone at 20:30

Runbook for the production server (Enxada panel, server `f0431aea`). Times are
in the server logs' timezone (BRT, UTC-3).

## The whitelist that counts is NOT the vanilla one

There are two lists, and only one blocks:

| | where | state on 2026-12-07 21:45Z |
|---|---|---|
| vanilla | `white-list=false` in `server.properties` | **off** |
| plugin | `plugins/PeyajWhitelist/whitelist.yml`, `enabled: true` | **on, 2 names** |

The `peyajwhitelist-4.2.jar` plugin declares the `whitelist` and `pwhitelist`
commands in `plugin.yml` and it is the one that kicks (`kick-message` /
`kick-message-bedrock`). That is: what governs is `whitelist.yml`, **not**
`whitelist.json`.

- `/whitelist add <name>` — as you already do.
- `/pwhitelist add <name>` — the same command, without ambiguity with vanilla. If
  one day `/whitelist` falls through to vanilla, this one is still the plugin's.
- Relevant config: `enabled: true`, `maintenance: false`,
  `op-bypass: true` (the 10 OPs always get in), `auto-detect-bedrock-prefix: true`.

## Reference state

- `plugins/PeyajWhitelist/whitelist.yml`: **2 names** (the list is short in order
  to block until 20:30).
- `whitelist.json.bak-20261204-160426` (old vanilla whitelist): **81 entries →
  79 unique names** (the source of "everyone").
- Of the 81: **74 correct offline UUIDs** + **7 Floodgate** (Bedrock). No invalid
  UUIDs. The database (`player_stats`) has only 4 players, because the v2 reset
  cleared the history — the list of 81 is the most complete thing that exists.
- `taldojovis` and `thxlz2114` are already on the list; the other **77** go in
  now.

## At 20:30 — open it to everyone

Ready-made files (outside git, because the repo is public and the list has
names):

```
~/Backups/minecraft/whitelist/comandos-20h30.txt            # 81 lines: list + 79 add + list
~/Backups/minecraft/whitelist/comandos-20h30.json           # same batch, for the console helper
~/Backups/minecraft/whitelist/comandos-20h30-pwhitelist.*   # same, using /pwhitelist
~/Backups/minecraft/whitelist/whitelist-everyone.yml        # the 79 names for direct upload
~/Backups/minecraft/whitelist/pwhitelist-antes-<ts>.yml     # rollback
```

### Path 1 — paste into the console (what you asked for)

The batch starts and ends with `whitelist list`:

- **The first line is the sentinel.** The response must be in the plugin's format
  (`PeyajWhitelist »`). If the vanilla format comes back (a bare list of names),
  **stop**: `/whitelist` fell through to vanilla and nothing was added. Use the
  `-pwhitelist` file.
- 81 commands, one per line. In the panel console, paste the contents of
  `comandos-20h30.txt`.

### Path 2 — send the batch via the helper (if you want me to trigger it)

```bash
WAIT=65000 node /tmp/enx_cmd.mjs \
  ~/Backups/minecraft/whitelist/comandos-20h30.json
```

The helper spaces commands 700 ms apart (81 × 0.7 s ≈ 57 s); without a larger
`WAIT` the output is cut off midway.

### Path 3 — the fastest (1 step instead of 81)

Upload `whitelist-everyone.yml` as `plugins/PeyajWhitelist/whitelist.yml` and
reload:

```bash
curl -X POST \
  -H "Authorization: Bearer $PANEL_TOKEN" \
  -H 'Content-Type: application/octet-stream' \
  --data-binary @~/Backups/minecraft/whitelist/whitelist-everyone.yml \
  "https://painel.enxadahost.com/api/client/servers/f0431aea/files/write?file=%2Fplugins%2FPeyajWhitelist%2Fwhitelist.yml"
```

```text
/pwhitelist reload
/pwhitelist list
```

## Verification (all three paths end the same way)

1. The last `whitelist list` shows **79**.
2. Enter the game with **a Java account** and **a Bedrock account** that are on
   the list.
3. Check that whoever is not on the list still gets kicked by the plugin.

## Rollback

```text
# restore the previous list (2 names)
<panel> files/write -> plugins/PeyajWhitelist/whitelist.yml  (= pwhitelist-antes-<ts>.yml)
/pwhitelist reload
```

The plugin also writes its own snapshots to `plugins/PeyajWhitelist/backups/` on
every change.

## Details that tend to bite

- **OPs get in even with the list on** (`op-bypass: true`) — do not use OP as a
  whitelist test.
- **Bedrock gets in by name** (or XUID); `auto-detect-bedrock-prefix` covers the
  `.` or `*` prefix from Geyser.
- **Name changed** = it needs to be re-added: the list is by name/UUID/XUID.
- **No need to restart** the server: `reload` is enough.
- **Do not touch `whitelist.json`**: it is not consulted.
- `enforce-whitelist=false` in vanilla is irrelevant here (vanilla is off).
