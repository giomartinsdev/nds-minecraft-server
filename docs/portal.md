# Web portal

The NDS portal is served by the same Go API binary as the game menus. It is an
embedded single-page app (landing page, player portal and admin dashboard) at
`/`, with JSON endpoints under `/api/portal/*` and unchanged plugin routes
under `/v1/*`. There is no separate frontend service, build pipeline or
Deployment.

The public site is published at `https://nds.giomartins.dev` (dev:
`https://nds-dev.giomartins.dev`). The existing `minecraft-api.giomartins.dev`
and `minecraft-api-dev.giomartins.dev` hosts remain as aliases for API
compatibility. Both aliases live on the same `nds-minecraft-api` ingress and
service.

## Architecture

```mermaid
flowchart LR
    Browser[Browser<br/>SPA at /] -->|"cookie nds_portal_session<br/>/api/portal/*"| Portal["Portal API<br/>session boundary"]
    Plugin[Paper plugin<br/>NDSUI / NDSConfig] -->|"X-Api-Key /v1/*"| V1["Existing /v1/* boundary"]
    Plugin -->|"POST /v1/portal/link-codes"| V1
    V1 --> Portal
    Portal --> PG[(PostgreSQL<br/>portal schema + existing tables<br/>ops.audit_journal)]
    V1 --> PG
```

- **Static SPA:** files live in `modules/api/internal/portalweb/static/` and
  are embedded into the API binary by `modules/api/internal/portalweb/embed.go`.
  The router serves them at `/*` (`/index.html`, `/styles.css`, `/app.js`) with
  hash routes `#/`, `#/entrar`, `#/portal` and `#/admin`. `/healthz` is
  unchanged.
- **Same API, same database:** portal queries and mutations reuse the existing
  Go domains and Postgres tables (wallets, stats, shop, storage, guilds, hearts,
  professions, polls, inbox, dimensions, domain settings, audit journal). The
  portal adds a `portal` schema with `portal.sessions`, `portal.link_codes` and
  `portal.roles`; schema creation remains idempotent on boot.
- **Two HTTP boundaries:** browsers use `/api/portal/*` with a session cookie
  and never see the plugin key. Plugins keep `/v1/*` with `X-Api-Key`; the only
  portal addition there is the plugin-only `POST /v1/portal/link-codes` used to
  issue login codes. Portal routes are mounted outside the API-key middleware,
  and unknown `/api/portal/*` paths return JSON `404`.
- **Errors and payloads:** all `/api/portal/*` responses are JSON; errors are
  `{ "error": "mensagem" }` with the matching HTTP status. Admin mutations are
  audited in `ops.audit_journal` (`source='app'`, `entity='portal.admin'`,
  `op='APP'`, actor UUID/name from the session player, payload and
  before/after images where the existing journal records them).

Backend code lives in `modules/api/internal/domain/portal` (repository,
session/auth helpers, queries and admin mutations), HTTP handlers in
`modules/api/internal/httpapi/portal.go`, schema in
`internal/postgres/schema.sql` and wiring in `internal/config` / `main.go`.

## Authentication

Browser login is tied to a live in-game session; there are no passwords.

1. A player runs `/nds site` (aliases `/nds web` and `/nds portal`). An admin
   runs `/ndsa site` (same aliases) or `/nds site` with `nascerdosol.admin`.
2. `NDSUI` calls `POST /v1/portal/link-codes` with the player UUID/name and the
   admin flag derived from the plugin permission, authenticated with
   `X-Api-Key`.
3. The API issues an 8-character unambiguous uppercase code
   (`ABCDEFGHJKLMNPQRSTUVWXYZ23456789`), one-time and valid for 10 minutes.
   Issuing a new code invalidates earlier unused codes for the same UUID. The
   response includes `code`, `expires_at` and a one-click `login_url`
   (`<PORTAL_PUBLIC_URL>/#/entrar/<CODE>/<nick>`). The plugin prints a single
   clickable chat line; the code itself is not shown, because it already
   travels inside the link fragment, which browsers never send to the server,
   so it stays out of the API access logs.
4. The player clicks the link and the SPA reads `code`/`nick` from the fragment,
   strips it from the address bar (`history.replaceState`) and calls
   `POST /api/portal/auth/link` on load. Typing the 8 characters on
   `/#/entrar` still works as a fallback. The API marks the code used atomically, creates
   a session (random opaque token stored hashed in `portal.sessions`), upserts
   `portal.roles` when the code carries admin and sets the cookie
   `nds_portal_session`: `HttpOnly`, `SameSite=Lax`, `Path=/`, 7-day
   `Max-Age`, and `Secure` when the request is TLS or forwarded as HTTPS.
5. `GET /api/portal/me` returns the session player; `POST
   /api/portal/auth/logout` clears the cookie.

Link codes are single-use and short-lived; a wrong nickname, used, expired or
invalid code returns `401` JSON.

### Dev-only login

When `PORTAL_DEV_LOGIN=1` (development only), two extra routes exist:
`GET /api/portal/auth/dev/accounts` lists up to about twelve real players from
the database plus a synthetic `Admin (dev)` admin account, and
`POST /api/portal/auth/dev` signs in as one of those accounts. When the flag is
off (the default, and always in production) both routes return JSON `404`.
The production manifest must not set `PORTAL_DEV_LOGIN`.

## Authorization

- **Player routes** (`/api/portal/me/*`) require a session and are scoped to the
  UUID in that session. The browser never supplies another player's UUID; every
  query filters by the session UUID.
- **Admin routes** (`/api/portal/admin/*`) require a session whose
  `is_admin` flag is true, otherwise `403`. The flag is set only at login time
  from the trusted plugin link code (`nascerdosol.admin` permission checked in
  Paper) or the dev login route; the browser cannot assert it.
- **Audit:** admin web mutations (wallet adjustments, polls, notices,
  changelog, domain settings) write to `ops.audit_journal` with the session
  player as actor, alongside the existing database triggers for money/custody
  tables.

## Security notes

- **No API key in the browser.** The SPA calls only same-origin
  `/api/portal/*` with the session cookie; `X-Api-Key` stays in the plugin and
  is never embedded in HTML/JS, local storage or public responses. Public
  responses expose only public server information from environment variables
  (server name, connection addresses, public URL, metrics, rankings, features,
  changelog, notices).
- **CSRF boundary:** every non-GET request under `/api/portal/*` requires the
  header `X-Portal-Request: web` (always sent by the SPA), in addition to the
  `SameSite=Lax` cookie. Requests without it are rejected.
- **Session cookie:** opaque random token, `HttpOnly`, `SameSite=Lax`, `Secure`
  on HTTPS, 7-day lifetime, hashed at rest in `portal.sessions`. The SPA keeps
  no sensitive data in local storage; the session lives only in the cookie.
- **Login limits:** auth link and dev-login endpoints are lightly rate-limited
  per IP in memory (about 20 attempts per 5 minutes). Link codes are one-time,
  expire in 10 minutes and older unused codes for a player are invalidated.
- **Dev login is off in production:** `PORTAL_DEV_LOGIN` defaults to false and
  must remain unset in the production manifest; when disabled the dev routes
  are `404`.
- **Public env values only:** connection addresses and server name are shown to
  every visitor and are configured as plain environment variables, not
  Secrets. They are not credentials; rotating real secrets (API key, panel/AI
  tokens, database URL) keeps the existing Secret/env flow. Never put private
  panel URLs, IPs or tokens into portal-related env or documentation beyond
  these public display values.
- **Logging hygiene:** existing request logging records method, route pattern,
  status, duration and bytes without query strings or headers, so cookies and
  keys are not logged.

## Endpoint map

| Boundary | Route | Purpose |
| --- | --- | --- |
| Plugin (`X-Api-Key`) | `POST /v1/portal/link-codes` | Issue one-time login code (`uuid`, `name`, `admin`) and return `code`, `expires_at`, `login_url` |
| Public | `GET /api/portal/public/overview` | Landing payload: server info, metrics, feature cards, top-10 rankings, changelog and notices |
| Auth | `POST /api/portal/auth/link` | Exchange nickname + code for session cookie |
| Auth | `POST /api/portal/auth/logout` | Clear session cookie |
| Auth | `GET /api/portal/me` | Current session player |
| Auth (dev only) | `GET /api/portal/auth/dev/accounts`, `POST /api/portal/auth/dev` | Dev account picker and login; `404` unless `PORTAL_DEV_LOGIN=1` |
| Player | `GET /api/portal/me/profile` | Player summary: wallet, stats, ranks, professions, hearts, guild, dimensions, unread inbox |
| Player | `GET /api/portal/me/wallet` | Balance, ledger, Pix transfers, welcome bonus, daily and mission claims |
| Player | `GET /api/portal/me/shop` | Own listings, purchases, sales, shelf items and shop orders (read-only) |
| Player | `GET /api/portal/me/storage` | Virtual chest/backpack slots and lock state (read-only) |
| Player | `GET /api/portal/me/pets` | Pet catalog, purchase history and in-game ownership note (read-only) |
| Player | `GET /api/portal/me/guild` | Guilds the player belongs to, members, recent messages and invites |
| Player | `GET /api/portal/me/hearts` | Owned hearts and total |
| Player | `GET /api/portal/me/professions` | Tracked profession rows, rank and total |
| Player | `GET /api/portal/me/polls`, `POST /api/portal/me/polls/{slug}/vote` | List polls and cast/change one vote |
| Player | `GET /api/portal/me/inbox`, `POST /api/portal/me/inbox/read` | Inbox snapshot and mark all read |
| Player | `GET /api/portal/me/dimensions` | Live Nether/End prices and session history (read-only) |
| Admin | `GET /api/portal/admin/overview` | Metrics, 14-day sales chart, wallet distribution, top lists, recent sales and audit |
| Admin | `GET /api/portal/admin/players`, `POST /api/portal/admin/players/{uuid}/wallet` | Search players and adjust wallet with signed amount + reason |
| Admin | `GET/POST /api/portal/admin/polls`, `PUT/DELETE /api/portal/admin/polls/{slug}` | Create, edit (title/hide/deadline/options/close) and delete polls |
| Admin | `GET/POST /api/portal/admin/notices`, `DELETE /api/portal/admin/notices/{id}` | Global or targeted notices |
| Admin | `GET/POST /api/portal/admin/changelog`, `DELETE /api/portal/admin/changelog/{id}` | Changelog entries |
| Admin | `GET /api/portal/admin/settings`, `PUT /api/portal/admin/settings/{key}` | Domain-settings catalog (`domainconfig`) and validated updates |
| Admin | `GET /api/portal/admin/listings` | Shop listings filtered by status/search (read-only) |
| Admin | `GET /api/portal/admin/audit` | Audit journal entries, newest first (limit capped) |
| Static | `GET /*` | Embedded SPA assets; `/api/portal/*` unknown paths return JSON `404` |

## Environment variables

| Variable | Default / manifests | Purpose |
| --- | --- | --- |
| `PORTAL_DEV_LOGIN` | `false`; `"1"` only in the dev manifest | Enables dev account-picker login. Must stay off/unset in production. |
| `PORTAL_PUBLIC_URL` | Public API base URL per environment (set in both manifests) | Builds the one-click `login_url` (`/#/entrar/<code>/<nick>`) returned by link-code creation. |
| `PORTAL_JAVA_ADDRESS` | Public Java `host:port` (set in both manifests; currently `190.115.198.238:10073`) | Displayed on the landing/login how-to-join steps. Public, plain env. |
| `PORTAL_BEDROCK_ADDRESS` | Public Bedrock `host:port` (set in both manifests; currently `190.115.198.238:10074`, TCP+UDP) | Displayed on the landing/login how-to-join steps. Bedrock uses TCP+UDP port 10074. Public, plain env. |
| `PORTAL_SERVER_NAME` | `Nascer do Sol` | Display name in the landing payload and auth messages. |

Both API Deployments (`deploy/apps/dev/nds-minecraft-api-dev/deployment.yaml`
and `deploy/apps/prd/nds-minecraft-api/deployment.yaml`) set the public URL,
addresses and server name. The dev manifest additionally sets
`PORTAL_DEV_LOGIN: "1"`; the production manifest must not. Ingress hostnames
are unchanged: the portal is served on the existing API hosts at `/`.

## Deployment and validation

1. **Dev first.** Land changes on `dev`. `api-dev.yml` already triggers on
   `modules/api/**` (including the embedded SPA) and runs tests, builds the
   image and commits the new digest to the dev Deployment; ArgoCD reconciles
   it. Schema additions in `schema.sql` are idempotent on boot.
2. **Validate on dev:** open the dev API host at `/`, check the landing payload,
   sign in with `PORTAL_DEV_LOGIN` (and with a real link code once the plugin
   jar is deployed), exercise player tabs and an admin mutation, verify the
   audit entry and confirm `PORTAL_DEV_LOGIN=1` is present only in dev.
3. **Promote `dev` → `main`** through a PR/merge as required by
   [AGENTS.md](../AGENTS.md) and [contributing.md](contributing.md). Merging
   triggers `api-prod.yml`, which records the production digest in
   `deploy/apps/prd/nds-minecraft-api/deployment.yaml`; ArgoCD reconciles it.
   The Ingress is unchanged.
4. **Plugin command changes** (`/nds site`, `/ndsa site`, aliases `web`/`portal`)
   live in the plugin jars (`NDSUI` and `NDSConfig`). After merging to `main`,
   the plugin workflows publish and hot-deploy the jars through the documented
   flow (`tools/ndshot/nds-hotdeploy.sh`, backup, `sha256`/`cmp` verification,
   `/plugman reload`, automatic rollback) — no server restart. See
   [Changing without downtime](minecraft/minecraft-hot-reload.md). Never use
   Paper's `/reload confirm`.
5. **Rollback (API image):** revert the digest commit on the environment branch
   (`dev` or `main`), so ArgoCD reconciles the previous image digest. Portal
   schema changes are additive and backward-compatible: the previous binary
   ignores the `portal` schema and leaves its rows intact. No data deletion is
   needed. Plugin rollback uses the workflow/script backup copy of the previous
   jar.

## Scope and roadmap

The web portal is intentionally **read-only for in-game custody and delivery
actions**. Shop purchases/delivery, pet grants, dimension purchases/teleport,
Voice Mobile and chest/inventory sync still require the game plugin inside the
server tick and stay in-game; the portal shows the resulting state only.

Currently supported in the web:

- **Player:** landing/rankings/changelog/notices, profile overview, wallet and
  ledger, shop/storage/pets/hearts/professions/guild read views, poll voting,
  inbox mark-read, dimension config/history.
- **Admin:** overview and charts, player search and wallet adjustment
  (audited), polls CRUD, notices, changelog, domain settings, listings view and
  audit viewer.

Future web mutations that touch custody or delivery would first need explicit
API contracts with ownership checks and idempotent compensation; until then they
remain in the plugin.
