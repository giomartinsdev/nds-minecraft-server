> **Note (2026-12):** this document came from `gio-random-projects` along with
> the Minecraft stack. Paths were rewritten for this repository's layout
> (`deploy/`, `modules/`); passages recounting old incidents may still use the
> names from back then.

# Daily WhatsApp backup of the Minecraft database

Two jobs cover the database, with different slices and destinations:

| job | when (BRT) | what it carries | destination | retention |
|---|---|---|---|---|
| `pg-backup` | 03:00 | all databases, including `audit_journal` and `backup_v1` | MinIO (`pg-backup/`) | 30 days |
| `minecraft-backup-whatsapp` | 00:00 | the `minecraft` database without the audit DATA and without `backup_v1` | the owner's WhatsApp, as an attachment | the chat |

The second is the "midnight backup" that arrives on the phone. It is small on
purpose: without the `audit_journal` data (80% of the volume, already in MinIO)
and without the `backup_v1` snapshot (which is a backup inside the database),
the dump stays around ~100 KB. A 70 MB `.dump` every day on WhatsApp would be
2 GB a month.

## The path

```
CronJob (persistence)                  alert-relay (observability)          Evolution API
pg_dump -Fc  ->  wget --post-file  ->  POST /backup  -> sendMedia  ->  document on WhatsApp
pg_dump failed -> wget /text       ->  POST /text    -> sendText
```

- Manifests: `deploy/apps/persistence/minecraft-backup-whatsapp/` and
  `deploy/apps/observability/observability/alert-relay.yaml`.
- The job uses the `deploy/postgres` image (same `pg_dump`) and busybox's
  `wget`; there is no new image in the cluster.
- The dump goes in **base64**, not raw: busybox's `wget` truncates `--post-file`
  at the first NUL byte, and the `.dump` has one in its signature (byte 8).
  Measured on 2026-12-07: an 87 KB dump arrived at the relay as 7 bytes.
- The relay decodes it, compares it with `X-Backup-Size` (the size the job read
  from the file), and **refuses a truncated upload with 400** — a cut-off
  attachment never becomes a document. The cap is **16 MiB** (413), also on the
  decoded size.
- Recipient: `ALERT_WHATSAPP_NUMBER` from `alert-relay` (the same as for alerts).

## Failure

Every step of the job is `|| falhar`: the job itself sends a short text via
`/text` before exiting with an error. `backoffLimit: 1` gives one retry for a
transient error — the owner may receive the notice from the first attempt even
if the second succeeds.

If `pg_dump` exits 0 but the file is corrupted/truncated, `pg_restore --list`
catches it: that is the difference between "created a file" and "restorable
file". A dump under 1 KB is also treated as a failure.

## Testing without waiting for midnight

```bash
ssh ubuntu@168.138.135.6 '
  sudo -n k3s kubectl -n persistence create job --from=cronjob/minecraft-backup-whatsapp \
    backup-teste-$(date +%H%M%S)
  sudo -n k3s kubectl -n persistence get jobs -l app.kubernetes.io/name=minecraft-backup-whatsapp'

# job log (should end with "== sent:")
ssh ubuntu@168.138.135.6 'sudo -n k3s kubectl -n persistence logs job/<job-name>'

# relay log (should say "backup enviado (N bytes, arquivo.dump)")
ssh ubuntu@168.138.135.6 'sudo -n k3s kubectl -n observability logs deploy/alert-relay --tail=20'
```

Smoke test without touching the database/WhatsApp: `POST /text` with any text
and `POST /backup` with a small file and `X-Backup-Filename`.

## Restoring the attachment

The `.dump` is `custom format` (`-Fc`), restorable with the same `pg_restore`
17.x:

```bash
pg_restore -d minecraft_novo --no-owner minecraft-v2-AAAAMMDDTHHMMSSZ.dump
```

To check before restoring: `pg_restore -l minecraft-....dump | head`.
