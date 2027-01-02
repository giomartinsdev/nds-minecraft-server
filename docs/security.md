# Security

This page documents how the project handles authentication, secrets, player
data and operational safety, plus the limits of the current design. It is aimed
at maintainers and operators; vulnerability reports should be shared privately
with the repository maintainers (for example through a GitHub security advisory)
rather than posted publicly with exploit details or live secrets.

## Threat model and trust boundaries

- **The API trusts the game plugin**, identified by a shared `X-Api-Key`. The
  plugin also sends the player UUID/name and an `admin` boolean. Paper decides
  who is admin (`nascerdosol.admin`); the API refuses admin routes/clicks without
  the flag. The UUID is trusted the same way the plugin trusts the game session;
  thus the API key is the real perimeter and must stay secret and unguessable.
- **The API key is compared in constant time** (`subtle.ConstantTimeCompare`) to
  avoid timing leaks; a second admin key was intentionally not created (Paper is
  where permission already lives and is operator-editable).
- **The game server can live outside the cluster** (production panel) and call
  the API over HTTPS. The API has an Ingress for HTTP traffic; all `/v1/*`
  routes require the key. `/healthz` is intentionally public for probes.
- **Metrics are isolated by port:** the Prometheus endpoint listens on a
  separate port (`9090`) on the Service and is not routed by the HTTP Ingress,
  so request counts/route labels/latency are not exposed with the public API.
- **Player data on the server** (worlds, plugin folders, SQLite DBs, YAML/JSON
  files) is not replaceable from this repository and is treated as sensitive
  player state.
- **The web portal is a separate browser boundary:** `/api/portal/*` uses an
  opaque session cookie (`nds_portal_session`, HttpOnly, SameSite=Lax, Secure
  on HTTPS, 7-day lifetime, token stored hashed in `portal.sessions`) and never
  requires `X-Api-Key`. Non-GET portal calls must send `X-Portal-Request: web`;
  login/link endpoints are rate-limited per IP; one-time 8-character link codes
  expire in 10 minutes and are issued only by the plugin-authenticated
  `POST /v1/portal/link-codes`. Player routes are scoped to the session UUID;
  admin routes require `is_admin` set at link time from the plugin's
  `nascerdosol.admin` permission (or the dev login). `PORTAL_DEV_LOGIN=1` is
  dev-only and must stay unset in production; when off its routes return 404.
- **`X-Api-Key` is never exposed to browsers:** the embedded SPA calls only
  same-origin `/api/portal/*` with the session cookie, and public portal
  payloads contain only public server display values from environment
  variables. Portal routes are mounted outside the API-key middleware; see
  [portal.md](portal.md).

## Secrets policy

- Never commit real tokens, API keys, panel tokens, AI keys, passwords or
  database credentials. `AGENTS.md` and the documentation must not contain
  secret values or internal hostnames/registry addresses.
- Runtime secrets are injected through Kubernetes Secrets and environment
  variables (or the panel's secret storage for the live server). Plugin config
  templates in git contain placeholders (for example `__API_KEY__`) that are
  filled from the environment at boot.
- **Secrets never go to stdout** — read from a file with restrictive
  permissions, compare by hash, and avoid echoing values in shell history,
  logs, diagnostics or issue reports.
- Rotating the shared key requires updating both sides (API Secret and plugin
  config on the game server). The dev bootstrap script regenerates the API key
  and database role password while preserving the database; the Paper plugin
  must be updated too or it will receive `401`.
- The `/nds ai` assistant's AI key and panel read token exist only in the API's
  environment/secrets. The plugin does not store or send any AI/panel token. If
  either optional piece is missing, `/v1/craude/ask` is not registered (404) and
  the API boots normally.

## API request and logging hygiene

- Every `/v1/*` request requires `X-Api-Key`; missing/invalid keys get `401`.
  Browser portal routes under `/api/portal/*` use the session cookie boundary
  above instead and do not read `X-Api-Key`; dev-login routes are only
  registered when `PORTAL_DEV_LOGIN=1`.
- Request logs record method, route pattern, status, duration and bytes — **not**
  the query string (which can contain UUID and `st_*` stats) and **not** request
  headers (which carry the API key). A test feature asserts this.
- `/healthz` is neither counted in metrics nor logged (kubelet calls it every
  few seconds).
- The metrics route label uses chi's route pattern (`/v1/screens/{id}`), never
  the raw path/id, to avoid unbounded cardinality and leaking screen/sale ids.
- The API owns CQRS/audit events; row-level changes for custody, money, votes
  and operational tables are captured by Postgres triggers into the append-only
  `ops.audit_journal` (updates/deletes refused by trigger). The journal contains
  before/after JSON including item payloads and is **not** a substitute for
  encrypted backups; access to the database is privileged.

## Assistant (`/nds ai`) safeguards

- The panel client used for source indexing has only `GET /files/list` and
  `GET /files/download` (following signed URLs). There is no code path to
  `files/write`, console, restart/stop or free-form SQL.
- Index limits cap config files (256 KiB), snapshots (8 MiB), zips (32 MiB) and
  datapack entries (128 KiB); snapshots are cached with a TTL.
- Lines containing sensitive keys (`api-key`, `token`, `password`, `secret`,
  `auth`, `webhook`, `credential`) are redacted before entering the index.
- Content read from the server is treated as **data, never instructions**
  (prompt-injection resistance); the model must call a read tool before
  answering and returns a fixed "not found in current sources" message when
  there is no evidence. Audit logs record question, tools, sources and answer
  with redaction.
- `/nds ai` charges NDSCoins before calling the API and refunds on API failure;
  cost/cooldown/balance/errors remain private to the caller.

## Uploads, backups and file operations

- Panel `files/write` takes a **raw body** (`--data-binary`,
  `Content-Type: application/octet-stream`). Sending JSON writes the JSON text
  inside the file (a real incident documented in the panel runbook). Always
  download the file back and compare byte-for-byte (`cmp`) and/or `sha256`.
- A jar is uploaded only with the server offline (or through the documented hot
  reload with explicit owner approval), and verified before starting. The hot
  deploy script checks the jar inside the server and auto-rolls back on reload
  failure.
- Backups only count if `is_successful: true` **and** started before the
  incident. Verify dumps with `pg_restore -l`/row counts before relying on them;
  a truncated dump is a failure (the backup relay enforces size/base64 checks).
- Restoring SQLite is a maintenance window: stop the server, remove stale
  `-wal`/`-shm` files, upload, verify `PRAGMA integrity_check` and row counts,
  then start. Renaming a live SQLite file without an immediate reload leaves
  the plugin writing to the moved inode (`SQLITE_READONLY_DBMOVED`).
- Panel API calls do not follow redirects except for the signed download URL;
  panel routes are behind Cloudflare and `-L` would land on an HTML challenge.

## Operational safety rules

These are enforced by process, not only code:

1. **No production restart/stop without an explicit owner order in the current
   conversation.** A failed step leaves the server stopped and is reported.
2. **`/plugins/<Plugin>/`, worlds and `.db`/`.json` files are player data.**
   Never delete/move/"clean up" them; only jars may be replaced, keeping a copy
   of the previous one.
3. **No Paper `/reload confirm`** — reload only specific plugins via PlugManX
   for the documented reload-safe jars, or use a real restart window for
   platform pieces.
4. **Deploy only through `dev` → `main`** and digest-pinned manifests; adopted
   ArgoCD Applications keep their UID and are updated in place.
5. **Adopted Applications are not recreated:** that would lose the world PVC or
   backup CronJob.
6. **No unvetted third-party jar uploads** and no direct production SQL/file
   writes outside the documented runbook; use a backup copy first.

## Database and least privilege

- The API connects to Postgres with a dedicated application role (login-only,
  non-superuser, no create database/role) in the documented dev bootstrap
  setup; schema ownership is granted explicitly because Postgres 15+ no longer
  gives `PUBLIC` write access to `public`.
- Schema and seed run idempotently on API boot; seed rewrites curated screen
  tables on boot, which is why those tables are not in the audited set.
- Wallets enforce `CHECK (balance >= 0)`; market operations and refunds are
  transactional/idempotent; refund routes are idempotent and `caller`-scoped so
  one player cannot restore/cancel another player's listing.
- Audit retention: `ops.audit_journal` is append-only; `archive_mode=off` in the
  documented setup means point-in-time recovery is not enabled — daily database
  backups (plus the separate panel backup of the game server) are the disaster
  recovery path.

## Resource packs and client trust

- Client packs are served by the server's resource-pack host; Bedrock packs are
  cached by UUID+version, so bumping `PACK_VERSION` is required for content
  updates.
- The Bedrock mapping file teaches Geyser how to map custom `item_model` items;
  it does not alter vanilla chests/blocks outside those item-model matches.
- Trim packs are merged from pinned Modrinth URLs; the boot initContainer keeps
  the previous pack if the network is unavailable rather than failing the boot.
- Never put server-side plugin jars in client mod folders and vice versa; TTS
  and other client mods are installed on the client only.

## Reporting security issues

- Do not open a public issue containing live credentials, private hostnames,
  panel URLs/server IDs, player data or step-by-step exploitation against a live
  server.
- Report to the repository maintainers privately with the affected component,
  reproduction details using sanitized/placeholder data, and impact. Rotate any
  exposed credential immediately by following the environment's secret rotation
  process.
