# Architecture

Nascer do Sol (NDS) is an API-first Minecraft server stack. The game server
renders what a Go service tells it to render; the service owns the menu layout,
texts, economy, polls, rules and player-facing state. A small set of Paper
plugins owns the things that must run inside the game tick: damage, blocks,
chests, inventories, sounds, scoreboards and chat.

![Nascer do Sol banner](assets/banner.svg)

## High-level view

```mermaid
flowchart LR
    subgraph Clients
        Java[Java Edition client]
        Bedrock[Bedrock / Geyser client]
    end

    subgraph Game["Paper 26.3 game server"]
        ND["NDSUI<br/>/nds and /ndsa menus, forms"]
        CFG["NDSConfig<br/>config, HTTP, contracts"]
        GAMEPLAY["Gameplay modules<br/>stats, notify, storage, economy,<br/>worldmanagement, guilds, pets, ai"]
        HP["NDSHearts<br/>ownership, passives"]
        PR["NDSProfessions<br/>XP, levels, abilities"]
        DM["NDSDimensions<br/>dimension tickets"]
        CS["NDSChestsImprovements<br/>container locks"]
        Packs["Resource packs<br/>Java + Bedrock"]
    end

    subgraph API["Menu API (Go + Postgres)"]
        HTTP["HTTP boundary /v1/*<br/>X-Api-Key"]
        Domains["Domain modules<br/>menu, polls, shop, storage,<br/>guilds, hearts, pets, ..."]
        Bus["In-process CQRS bus<br/>+ audit observer"]
        PG[(PostgreSQL<br/>schema + seed, ops.audit_journal)]
        Redis[(Optional Redis<br/>wallet aggregate cache)]
        Metrics["Prometheus /metrics<br/>separate port"]
    end

    Java --> ND
    Bedrock --> ND
    ND -->|"GET /v1/screens, POST /v1/click"| HTTP
    CFG --> GAMEPLAY
    GAMEPLAY -->|"stats, storage, notifications, config"| HTTP
    HP -->|"state mirror / direct Postgres"| HTTP
    DM -->|"config, purchase, sessions"| HTTP
    CS -->|"container state"| HTTP
    HTTP --> Domains
    Domains --> Bus
    Domains --> PG
    Domains --> Redis
    HTTP --> Metrics
    ND --> Packs
```

There is a second, simpler path for the live server: it can run **outside the
cluster** on an external game panel while the menu API runs in Kubernetes. The
plugin still talks to the API over HTTP with the shared key, which is why the
Hearts ownership tables have idempotent mirror routes in the API.

## Components

### Menu API (`modules/api`)

- **Language / stack:** Go 1.25, `chi` router, `pgx`/Postgres, optional Redis,
  Prometheus client, cucumber-style Gherkin feature tests via Godog.
- **One HTTP boundary** (`internal/httpapi`): `/healthz`, `/v1/screens/{id}`,
  `/v1/click`, and focused endpoints for wallets, storage, shelf, sales,
  listings, orders, pets, guild tags, announcements, inbox, notifications,
  changelog, dimensions, domain settings, chest locks, hearts mirror and
  `/v1/craude/ask`.
- **Domain modules** (`internal/domain/*`): `menu`, `poll`, `shop`, `storage`,
  `shelf`, `guilds`, `hearts`, `heartstore`, `heartrank`, `inbox`,
  `notifications`, `pets`, `pix`, `ledger`, `ndscoin`, `statistics`,
  `contracts`, `chestsim`, `dimensions`, `domainconfig`, `professions`, `voice`,
  `icon`, `toggles`, `changelog`, `journal`, `balance`.
- **Contracts stay small:** every screen response contains the whole menu (never
  just an id), so the plugin keeps no menu cache. A click sends the screen id,
  stable item key, player identity and optional admin flag; the API answers with
  a message, a close, or another full screen.
- **Persistence** (`internal/postgres`): `schema.sql` and `seed.sql` are embedded
  and applied idempotently on boot (`CREATE TABLE IF NOT EXISTS`, `ON CONFLICT DO
  NOTHING`). Seed data creates the official screens and can be extended with
  `INSERT`s; there are no separate migration files yet.
- **CQRS / events** (`internal/shared/cqrs`): domain mutations publish events on
  an in-process bus. An audit observer writes every event to `ops.audit_journal`,
  alongside database triggers that record row-level `before`/`after` images for
  custody, money, vote and operational-state tables.
- **Observability:** request counter and latency histogram labelled by chi route
  pattern, plus structured request log lines. The metrics listener is on a
  separate port (`9090` by default, `METRICS_ADDR`); `/healthz` is excluded from
  logs and metrics.
- **Optional assistant:** `/v1/craude/ask` is enabled only when the AI gateway
  and read-only panel client env variables are configured. Without them the API
  boots normally and the route returns 404.

### Portal (web)

The API binary also serves the Nascer do Sol web portal at `/`: an embedded
static SPA (landing page, player portal and admin dashboard) plus
`/api/portal/*` routes that authenticate browsers with an HttpOnly session
cookie. Plugins keep the `/v1/*` `X-Api-Key` boundary; only
`POST /v1/portal/link-codes` is added there so the game can issue one-time
login codes. Portal state lives in the new `portal` schema (`sessions`,
`link_codes`, `roles`) in the same Postgres database, and admin web mutations
are recorded in `ops.audit_journal`. See [portal.md](portal.md) for auth,
authorization, security notes, environment variables and deployment.

### Paper plugins (`modules/*`, Java 25 / Maven)

All plugins target Paper API 26.3 (`api-version: '26.3'`) and are built in
separate Maven modules:

| Module | Jar | Responsibility |
| --- | --- | --- |
| `modules/nds-config` | `NDSConfig.jar` | Bootstrap and infrastructure: config, authenticated HTTP client, versioned snapshot cache, diagnostics, shared DTO/contracts/ports and module registry |
| `modules/nds-stats` | `NDSStats.jar` | Playtime clock, player statistics snapshots and ranking sweep |
| `modules/nds-pets` | `NDSPets.jar` | FreeMinecraftModels pet bridge |
| `modules/nds-notify` | `NDSNotify.jar` | Action-bar notices, announcements and live notification feed |
| `modules/nds-guilds` | `NDSGuilds.jar` | Guild tag cache, `%ndsguilds_tag%` PlaceholderAPI expansion and `/nds guild` chat capability |
| `modules/nds-storage` | `NDSStorage.jar` | Virtual storage chest, selling shelf and backpack |
| `modules/nds-economy` | `NDSEconomy.jar` | Wallet sidebar and temporary deposit chest |
| `modules/nds-worldmanagement` | `NDSWorldManagement.jar` | Voice groups, screen NPCs, changelog board, anti-kick and golem spawn control |
| `modules/nds-ai` | `NDSAI.jar` | Server-aware assistant exposed through `/nds ai` |
| `modules/nds-ui` | `NDSUI.jar` | Player/staff command surface (`/nds`, `/ndsa`), Java chest skin and Bedrock forms, menu sessions, inventory delivery and bridges |
| `modules/nds-hearts` | `NDSHearts.jar` | Heart catalog, single ownership, PvE rolls, shiny variants, passive/active abilities, craftable hearts, platform controls (Java swap-hand / Bedrock triple sneak) |
| `modules/nds-professions` | `NDSProfessions.jar` | 15 professions, XP activities, levels, ranking portraits, HUD, abilities, live-configurable XP rates persisted through the API/Postgres (`professions.db` is offline fallback/import source) |
| `modules/nds-dimensions` | `NDSDimensions.jar` | Dimension-ticket NPC, GUI, portal blocking, teleport and active-session countdown (`/ndsa dimensoes`) |
| `modules/nds-chestlock` | `NDSChestsImprovements.jar` | Container lock/trust/password/hopper-face features backed by the API `chestsim` domain and ChestLockLite integration (`/ndsa baus`) |
| `modules/expansions` | (reference) | PlaceholderAPI expansion reference sources, not built into the server jars |

The 14 module jars load as standalone Paper plugins with runtime dependencies
declared in `plugin.yml`. Maven sibling dependencies are `provided` so shared
classes are not bundled and classloaders do not diverge. Shared ports/contracts
live in `nds-config`; legacy bridges to `NDSHearts`/`NDSProfessions` use
reflection and JDK/Bukkit types. Plugin state that is durable lives in
PostgreSQL behind the public API (the hearts and professions mirrors, and the
chestsim/domain tables); SQLite/YAML files on the server volume remain only for
offline fallback or unedited local config.

### Resource packs and datapacks

| Path | Output | Used for |
| --- | --- | --- |
| `deploy/apps/dev/nds-minecraft-server/gui-pack` | CraftEngine resource pack (`nds-gui`) | Java menu background font glyph + item-model icons |
| `.../bedrock-ui-pack` | `nds-ui.mcpack` + Geyser mappings | Bedrock icons and item mappings |
| `.../balance-pack` | `nds_balance.zip` datapack | Villager trades and enchantment pool balancing |
| `.../world-pack` | `nds_world.zip` datapack | Overworld border reapplied in every new world |
| `.../trim-packs` | merged data + CraftEngine packs | Trimmable elytra, shields, swords and spears |

## Main data flows

### Opening and clicking a menu

1. A player runs `/nds` (or `/ndsa` with `nascerdosol.admin`).
2. `NDSUI` sends `GET /v1/screens/{id}?uuid=...&name=...` with `X-Api-Key`.
3. The API composes the screen from `content.screens`/`content.screen_items` and the relevant
   domain renderer (polls, shop, profile, ranks, professions, guilds, ...), and
   returns the full slot list.
4. Java draws a chest with the font-glyph skin; Bedrock (Floodgate) receives the
   same content as a Cumulus form.
5. A click goes to `POST /v1/click` with the stable item key. The API validates
   ownership/balance/rules and returns `message`, `close` and/or `open` (a new
   full screen). The plugin executes only the resulting local action.

### Custody, inventory and money

The API never changes inventories directly. For the shop and virtual chest the
API owns custody (opaque base64 `item.data` unit payloads, quantities, prices
and optimistic row versions); the plugin owns the Bukkit inventory and performs
delivery. Failed deliveries call idempotent compensation routes (`refund`,
`restore`, `cancel`) with the transaction id returned by the API. The virtual
chest saves the whole inventory with an optimistic version; a failed save is
journalled on disk and locked until replayed, with `/nds refresh_chest` and
`/nds refresh_shelf` for player-driven replay.

### Stats and mirrors

- **Statistics:** Paper world stat files are the source of truth. `NDSStats`
  reads them asynchronously (cached key lists, single pass per axis) and sends
  snapshots with the profile request or in clicks; a 15-minute sweep uploads the
  roster to `content.player_stats` for rankings/playtime without blocking the tick.
- **Hearts:** `NDSHearts` decides ownership, progress and cooldowns. In API mode
  those writes go through the idempotent `/v1/nds-hearts/*` mirror; dev can use a
  direct Postgres connection instead.
- **Dimensions/domain rules:** the API holds the editable numbers in
  `ops.server_settings` (`ndsdimensions.*`, and the central catalogue
  served by `GET /v1/nds-domain/config`); the plugins poll the resolved config
  and apply it without a jar rebuild or game restart.

## Deployment topology

| Environment | Branch | API workload | Game server |
| --- | --- | --- | --- |
| Development | `dev` | `deploy/apps/dev/nds-minecraft-api-dev` (namespace `dev`) | Disposable Paper pod in `deploy/apps/dev/nds-minecraft-server` (namespace `dev`) with plugin jars, configs and packs injected by initContainers |
| Production | `main` | `deploy/apps/prd/nds-minecraft-api` (namespace `prd`) | Live Paper server managed outside the cluster on a game panel; plugin jars are published as release artifacts and uploaded during a controlled window or via documented hot reload |

GitOps is ArgoCD reconciling the manifests under `deploy/`; the CI runner builds
images on arm64 and commits the new image digest into the environment's manifest.
The web portal ships inside the API image and is served on the existing API
Ingress hosts at `/`; there is no separate portal workload. Backup CronJobs run
per environment; their database dumps are separate from the game server's own
backups. Full pipeline details are in [deployment.md](deployment.md).

## Design constraints

- **API owns data and rules; plugins own execution.** Listening for damage,
  counting blocks, opening a chest and drawing the sidebar must stay in-process.
- **The menu is data.** Text, icon, slot, order, lore and most rules are rows in
  Postgres; changing them requires no jar and no game restart.
- **The plugin is stateless about menus.** No cached screens survive a restart,
  and each click carries enough context to render the next one.
- **Secrets are injected at runtime.** No key or panel token is committed to
  the repository or stored in a plugin jar.
- **Player data is sacred.** Plugin folders, worlds, SQLite/YAML databases are
  never deleted as "leftovers". See [AGENTS.md](../AGENTS.md) and the
  [panel operations runbook](minecraft/minecraft-ops-painel.md).
