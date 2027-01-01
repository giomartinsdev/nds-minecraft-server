# Operating the game-panel server without losing data

Runbook and rules for touching the **production** server that runs on the
external game panel, not in the cluster. The in-cluster Paper server
(`deploy/apps/dev/nds-minecraft-server`) follows `dev` and is disposable; the
panel **is not** — the world, the plugin databases, and the configs there are
the players' real state.

Written after the 2026-12-10 incident (see the end of the document).

## Rules (they are not suggestions)

1. **No stopping/restarting without an explicit order from the owner in the
   current conversation.** Not even "just a quick restart", nor "I'll bring it
   back up to check". If a deploy fails midway, the server stays **stopped** and
   you report it; you do not start it with an unverified file to "get back up
   quickly".
2. **`/plugins/<Plugin>/` is player data, not trash.** Deleting, moving, or
   "cleaning" a plugin directory, world, `pending_storage/`, `.db`, `.json` is
   forbidden. Only `.jar` (and `.jar.bak-<date>` that you yourself created) may
   be swapped. Before touching any data file: download a copy.
3. **A jar only goes up with the server `offline`**, and is only accepted after
   downloading it back and comparing `sha256` with the local build. Different
   hash = do not start it. The only exception is plugin hot reload
   (`tools/ndshot/nds-hotdeploy.sh`), which requires an explicit order, a backup
   of the previous jar, and byte-by-byte verification before `/plugman reload`;
   see `minecraft-hot-reload.md`.
4. **`files/write` takes a raw body.** Sending JSON writes the JSON inside the
   file (that is how `config.yml` turned into garbage on 12/10). Use
   `--data-binary` + `Content-Type: application/octet-stream` and `?file=...` in
   the query; then download it and compare with `cmp`.
5. **A backup only counts with `is_successful: true`.** A 0-byte backup is a
   failure; and check the **start time**: a backup triggered after the incident
   does not contain what you lost.
6. **Do not follow redirects from the panel routes.** The panel is behind
   edge protection: `-L` on an API route lands on an HTML challenge. Use `-L` only
   on the signed URL (object storage) that the API returns.
7. **Secrets do not go to stdout.** An API/AI assistant key is read from a file
   (`chmod 600`) and compared by `sha256`; never `print` the value.
8. **Restoring SQLite is a maintenance window.** Stop, delete the `-wal`/`-shm`
   of the old database (otherwise SQLite tries to reapply the journal from another
   database), upload the new one, check `PRAGMA integrity_check` and the row count;
   only then start.

## Verified panel flow

Set `B="https://<panel-base-url>/api/client/servers/<server-id>"` and send
`Authorization: Bearer $PANEL_TOKEN` (token loaded from a restricted file/env,
never printed) plus `User-Agent: Mozilla/5.0`. Commands respond `204` and the
output appears in `/logs/latest.log`.

### Sending a command

```bash
curl -sS -X POST "$B/command" -H "Authorization: Bearer $PANEL_TOKEN" \
  -H "Content-Type: application/json" -H "User-Agent: Mozilla/5.0" \
  --data '{"command":"list"}'
```

### Uploading a jar (server stopped)

```bash
# 1. signed upload URL from the panel
U=$(curl -sS "$B/files/upload" -H "Authorization: Bearer $PANEL_TOKEN" \
      -H "User-Agent: Mozilla/5.0" | jq -r .attributes.url)
# 2. the upload lands in the ROOT "/", ?directory= is ignored
curl -sS -X POST "$U" -H "User-Agent: Mozilla/5.0" -F "files=@NDSUI.jar"
# 3. move to /plugins (the list is of OBJECTS, not strings)
curl -sS -X PUT "$B/files/rename" -H "Authorization: Bearer $PANEL_TOKEN" \
  -H "Content-Type: application/json" -H "User-Agent: Mozilla/5.0" \
  --data '{"root":"/","files":[{"from":"NDSUI.jar","to":"/plugins/NDSUI.jar"}]}'
```

### Writing text (config, yml, json)

```bash
curl -sS -X POST \
  "$B/files/write?file=%2Fplugins%2FNDSConfig%2Fconfig.yml" \
  -H "Authorization: Bearer $PANEL_TOKEN" \
  -H "Content-Type: application/octet-stream" -H "User-Agent: Mozilla/5.0" \
  --data-binary @config.yml
```

### Reading and downloading

```bash
curl -sS "$B/files/contents?file=/logs/latest.log" \
  -H "Authorization: Bearer $PANEL_TOKEN" -H "User-Agent: Mozilla/5.0"
URL=$(curl -sS "$B/files/download?file=/plugins/NDSProfessions/professions.db" \
        -H "Authorization: Bearer $PANEL_TOKEN" -H "User-Agent: Mozilla/5.0" \
      | jq -r .attributes.url)
curl -sS -L "$URL" -o professions.db
```

### Extracting a file from a backup (without downloading 5.9 GB)

```bash
UUID=... # only from a backup with is_successful: true
URL=$(curl -sS "$B/backups/$UUID/download" -H "Authorization: Bearer $PANEL_TOKEN" \
        -H "User-Agent: Mozilla/5.0" | jq -r .attributes.url)
curl -sSL "$URL" | tar -xzf - -C /tmp/recover --fast-read \
  plugins/NDSProfessions/professions.db plugins/NDSConfig/config.yml
```

`--fast-read` stops at the first hit; you can interrupt `curl` (SIGTERM) as soon
as `tar` finishes — the pipe does not need to download the rest.

## Where plugin state lives

| path | contents | losing it means |
|---|---|---|
| Postgres `professions.players` / `professions.settings` / `professions.blocks` (via API) | current profession levels/XP, rates/settings and placed ability blocks | **profession progress wiped** — restore from database backup |
| `/plugins/NDSProfessions/professions.db` | offline fallback and one-time legacy import source (never deleted) | local server loses offline fallback; migration reference gone after API cutover |
| `/plugins/NDSConfig/config.yml` | active `api-key`, shop, sidebar, AI assistant settings | menus stop (401) until reconfigured |
| `/plugins/NascerDoSol/config.yml` | legacy pre-split config imported once if the new config is missing | rollback/import reference; never delete |
| `/plugins/NascerDoSol/playtime.json` | playtime (legacy path preserved by `NDSStats`) | hours leaderboard wiped |
| `/plugins/NascerDoSol/hidearmor.json` | legacy hide armor state (the `HideArmor` plugin stores it in playerdata/PDC) | each player runs `/hidearmor` again |
| `/plugins/NascerDoSol/pending_storage/` | chest journal (legacy path preserved by `NDSStorage`) | pending save from that instant is lost |
| `/plugins/CoreProtect/database.db` | history of blocks, chests, deaths, and chat | old investigations and rollback remain only in the backup |
| `/plugins/CoreProtect/config.yml` | block log config | reverts to default on next boot |
| `/plugins/*/` in general | each plugin's config and data | treat as player data |

CoreProtect is a new plugin (it does not go into hot reload). Installation,
permission, retention, and investigation recipes:
[`minecraft-auditoria.md`](minecraft-auditoria.md).

## Post-incident 2026-12-10

What happened, so it does not repeat:

- Two data folders (`NascerDoSol/`, `NDSProfessions/`) were deleted as if they
  were leftovers of a failed upload. It cost `config.yml`, `playtime.json`,
  `hidearmor.json`, `pending_storage/`, and `professions.db`.
- `config.yml` was overwritten with the entire JSON payload (rule 4).
- Four restarts in ~20 minutes, two of them to fix my own mistake.
- Recovery: `professions.db` + configs extracted from the **00:31** backup
  (`is_successful: true`); only the XP between 00:31 and 01:17 was lost.

## Staff level adjustment (no restart)

```text
/ndsa profissao nivel <player> <1..30>   # zeroes the XP for the new level
/ndsa profissao darxp <player> <amount> # gives the XP back if needed
/ndsa profissao ver <player>
```

It works with the player offline (offline-mode UUID is stable) and writes on the
next flush (`save-seconds`, 300 s) or when they leave.
