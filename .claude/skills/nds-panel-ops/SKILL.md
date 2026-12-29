---
name: nds-panel-ops
description: Use before touching the live Minecraft game server through its external game panel — uploading a jar/config, writing a file, downloading backups/logs, or running a console command. Enforces the owner-order rule, raw-body uploads, byte-for-byte verification, backup rules and SQLite restore safety.
---

# Skill: safe operations on the live game panel

Read first: [`AGENTS.md`](../../../AGENTS.md),
[`docs/minecraft/minecraft-ops-painel.md`](../../../docs/minecraft/minecraft-ops-painel.md),
and [`docs/agents/security-secrets.md`](../../../docs/agents/security-secrets.md).

## Stop conditions

Do **not** run any write/stop/restart/console action on the live server unless
the owner explicitly ordered it in the **current conversation**. "Quick
restart", "bring it back to check", or "just upload it" are not authorization.
If something fails mid-way, leave the server stopped and report what happened.

## Non-negotiable rules

1. `/plugins/<Plugin>/`, worlds, `.db`/`.json`, `pending_storage/` and YAML data
   are player data. Never delete, move or clean them. Only jars (and backup
   copies you create) may be replaced.
2. A jar upload requires the server **offline** and an explicit order, except
   the documented hot-reload flow (`nds-hot-reload` skill), which still needs an
   explicit order, previous-jar backup and in-server verification.
3. `files/write` is a raw body: `--data-binary @file` with
   `Content-Type: application/octet-stream`. JSON in the body writes JSON text
   into the file. Always download back and verify with `cmp` and/or `sha256`.
4. A backup only counts if `is_successful: true` and started **before** the
   incident. Verify it is readable; a zero-byte/truncated backup is a failure.
   Never download a huge backup when you need only a few files — extract with
   `tar --fast-read` from the backup stream and stop early.
5. Never follow redirects on panel API routes (Cloudflare challenge); follow
   only the signed URL returned by the panel for file/backup downloads.
6. Secrets never go to stdout. Read tokens from a file with restricted
   permissions; compare by hash; never echo values into logs or chat.
7. Restoring SQLite is a maintenance window: stop the server, remove stale
   `-wal`/`-shm` files, upload, check `PRAGMA integrity_check` and row counts,
   then start. Do not rename a live SQLite file expecting an open handle to
   follow.

## Safe sequence

1. Confirm the explicit owner order for the exact action and environment.
2. Download and keep a copy of the current file/jar; record its hash.
3. Prepare the new file locally; check size/hash and content.
4. Perform the single panel operation with the correct raw body/headers.
5. Download the target back and compare byte-for-byte (`cmp`/`sha256`).
6. For a jar, follow the authorized offline start or hot-reload script; for
   config, use the documented reload command or a restart window as required.
7. Verify logs/health and report exactly what was done, including any failure
   that left the server stopped.

## Useful references

- Panel API examples and file locations:
  [`minecraft-ops-painel.md`](../../../docs/minecraft/minecraft-ops-painel.md)
- Hot reload vs. restart matrix:
  [`minecraft-hot-reload.md`](../../../docs/minecraft/minecraft-hot-reload.md)
- Database/restore procedures:
  [`minecraft-restore.md`](../../../docs/minecraft/minecraft-restore.md),
  [`minecraft-backup-diario.md`](../../../docs/minecraft/minecraft-backup-diario.md)
