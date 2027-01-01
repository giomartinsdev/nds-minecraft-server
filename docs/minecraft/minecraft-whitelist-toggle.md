> **Note:** this document was migrated from an earlier operations repository and
> adapted for this repository's layout. Provider names, server IDs, personal
> paths and player names were removed; ready-made name lists stay outside the
> public repository.

# Minecraft whitelist: opening it to everyone at 20:30

Runbook for the production game server. Times are in the server logs' timezone
(BRT, UTC-3).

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
  UUIDs. The database (`content.player_stats`) has only 4 players, because the v2 reset
  cleared the history — the list of 81 is the most complete thing that exists.
- Two names are already on the list; the other **77** go in now.

## At 20:30 — open it to everyone

Keep ready-made files **outside git** (the repository is public and the list has
names), in a restricted-permission operator workspace:

```text
whitelist-list.json       # batch for the console helper
whitelist-everyone.yml    # the 77/79 names for direct upload
pwhitelist-before-<ts>.yml # rollback copy
```

### Path 1 — paste into the console (what you asked for)

The batch starts and ends with `whitelist list`:

- **The first line is the sentinel.** The response must be in the plugin's format
  (`PeyajWhitelist »`). If the vanilla format comes back (a bare list of names),
  **stop**: `/whitelist` fell through to vanilla and nothing was added. Use the
  `-pwhitelist` commands.
- 81 commands, one per line. In the panel console, paste the batch file contents.

### Path 2 — send the batch via the helper

An operator helper can space commands 700 ms apart (81 × 0.7 s ≈ 57 s); without a
larger wait timeout the output is cut off midway. Keep the helper and batch file
outside git and never print the token or list in shared logs.

### Path 3 — the fastest (1 step instead of 81)

Upload `whitelist-everyone.yml` as `plugins/PeyajWhitelist/whitelist.yml` and
reload. Use the panel API with a raw body (`--data-binary` +
`application/octet-stream`), a token read from a file, and placeholders for the
panel URL/server ID:

```bash
curl -X POST \
  -H "Authorization: Bearer $(cat "$PANEL_TOKEN_FILE")" \
  -H 'Content-Type: application/octet-stream' \
  --data-binary @whitelist-everyone.yml \
  "https://<panel-base-url>/api/client/servers/<server-id>/files/write?file=%2Fplugins%2FPeyajWhitelist%2Fwhitelist.yml"
```

```text
/pwhitelist reload
/pwhitelist list
```

Download the result back and compare with `cmp` before reloading; see
[`minecraft-ops-painel.md`](minecraft-ops-painel.md).

## Verification (all three paths end the same way)

1. The last `whitelist list` shows **79**.
2. Enter the game with **a Java account** and **a Bedrock account** that are on
   the list.
3. Check that whoever is not on the list still gets kicked by the plugin.

## Rollback

```text
# restore the previous list (2 names)
<panel> files/write -> plugins/PeyajWhitelist/whitelist.yml  (= pwhitelist-before-<ts>.yml)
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
