> **Note:** this document was migrated from an earlier operations repository
> and adapted for this repository's layout (`deploy/`, `modules/`). Historical
> details are kept as operational context; current manifests live under
> `deploy/apps/prd/nds-minecraft-backup-whatsapp/` and
> `deploy/apps/dev/nds-minecraft-backup-whatsapp-dev/`.

# Daily WhatsApp backup of the Minecraft database

Two jobs cover the database, with different slices and destinations:

| job | when (BRT) | what it carries | destination | retention |
|---|---|---|---|---|
| `pg-backup` | 03:00 | all databases, including `ops.audit_journal` and `backup_v1` | object storage (`pg-backup/`) | 30 days |
| `nds-minecraft-backup-whatsapp` | 00:00 | the application database without the audit DATA and without `backup_v1` | the owner's WhatsApp, as an attachment | the chat |

The second is the "midnight backup" that arrives on the phone. It is small on
purpose: without the `ops.audit_journal` data (80% of the volume, already in object
storage) and without the `backup_v1` snapshot (which is a backup inside the
database), the dump stays around ~100 KB. A 70 MB `.dump` every day on WhatsApp
would be 2 GB a month.

## The path

```text
CronJob (prd)                  alert relay                      messaging API
pg_dump -Fc  ->  post backup  ->  POST /backup  -> sendMedia  ->  document on WhatsApp
pg_dump failed -> text upload ->  POST /text    -> sendText
```

- Current CronJobs live in
  `deploy/apps/prd/nds-minecraft-backup-whatsapp/` and
  `deploy/apps/dev/nds-minecraft-backup-whatsapp-dev/` (the dev copy is
  suspended).
- The relay and messaging API are infrastructure outside this repository; keep
  their URLs, tokens and phone numbers in cluster secrets/environment, never in
  docs or committed manifests.
- The job uses the `postgres` image (same `pg_dump`) and busybox's `wget`;
  there is no new image in the cluster.
- The dump goes in **base64**, not raw: busybox's `wget` truncates `--post-file`
  at the first NUL byte, and the `.dump` has one in its signature (byte 8).
  Measured on 2026-12-07: an 87 KB dump arrived at the relay as 7 bytes.
- The relay decodes it, compares it with the size header (`X-Backup-Size`, the
  size the job read from the file), and **refuses a truncated upload with 400**
  — a cut-off attachment never becomes a document. The cap is **16 MiB** (413),
  also on the decoded size.
- Recipient: the WhatsApp number configured in the relay environment.

## Failure

Every step of the job uses an explicit failure handler: the job itself sends a
short text before exiting with an error. `backoffLimit: 1` gives one retry for a
transient error — the owner may receive the notice from the first attempt even
if the second succeeds.

If `pg_dump` exits 0 but the file is corrupted/truncated, `pg_restore --list`
catches it: that is the difference between "created a file" and "restorable
file". A dump under 1 KB is also treated as a failure.

## Testing without waiting for midnight

From a workstation with cluster access (names and namespace are generic; use the
environment you are authorized to test):

```bash
kubectl -n <namespace> create job --from=cronjob/nds-minecraft-backup-whatsapp \
  backup-test-$(date +%H%M%S)
kubectl -n <namespace> get jobs -l app.kubernetes.io/name=nds-minecraft-backup-whatsapp

# job log (should end with the relay confirmation)
kubectl -n <namespace> logs job/<job-name>

# relay log (should report the uploaded file size/name)
kubectl -n <relay-namespace> logs deploy/<relay-deployment> --tail=20
```

Smoke test without touching the database/WhatsApp: `POST /text` with any text
and `POST /backup` with a small file and the filename/size headers.

## Restoring the attachment

The `.dump` is `custom format` (`-Fc`), restorable with a matching `pg_restore`:

```bash
pg_restore -d minecraft_new --no-owner minecraft-backup-YYYYMMDDTHHMMSSZ.dump
```

To check before restoring: `pg_restore -l minecraft-backup-....dump | head`.
