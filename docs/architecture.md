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
        ND["NascerDoSol<br/>menus, screens, bridges"]
        HP["NDSHearts<br/>ownership, passives"]
        PR["NDSProfessions<br/>XP, levels, abilities"]
        CM["NDSCommon<br/>mounts, saddles, taming"]
        DM["NDSDimensions<br/>dimension tickets"]
        CS["NDSChestsImprovements<br/>container locks"]
        Packs["Resource packs<br/>Java + Bedrock"]
    end

    subgraph API["Menu API (Go + Postgres)"]
        HTTP["HTTP boundary /v1/*<br/>X-Api-Key"]
        Domains["Domain modules<br/>menu, polls, shop, storage,<br/>guilds, hearts, pets, ..."]
        Bus["In-process CQRS bus<br/>+ audit observer"]
        PG[(PostgreSQL<br/>schema + seed, audit_journal)]
        Redis[(Optional Redis<br/>wallet aggregate cache)]
        Metrics["Prometheus /metrics<br/>separate port"]
    end

    Java --> ND
    Bedrock --> ND
    ND -->|"GET /v1/screens, POST /v1/click"| HTTP
    HP -->|"state mirror / direct Postgres"| HTTP
    CM -->|"settings sync"| HTTP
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
  changelog, mounts, dimensions, domain settings, chest locks, hearts mirror
  and `/v1/craude/ask`.
- **Domain modules** (`internal/domain/*`): `menu`, `poll`, `shop`, `storage`,
  `shelf`, `guilds`, `hearts`, `heartstore`, `heartrank`, `inbox`,
  `notifications`, `pets`, `pix`, `ledger`, `ndscoin`, `statistics`,
  `contracts`, `chestsim`, `dimensions`, `domainconfig`, `ndscommon`,
  `professions`, `voice`, `icon`, `toggles`, `changelog`, `journal`,
  `balance`.
- **Contracts stay small:** every screen response contains the whole menu (never
  just an id), so the plugin keeps no menu cache. A click sends the screen id,
  stable item key, player identity and optional admin flag; the API answers with
  a message, a close, or another full screen.
- **Persistence** (`internal/postgres`): `schema.sql` and `seed.sql` are embedded
  and applied idempotently on boot (`CREATE TABLE IF NOT EXISTS`, `ON CONFLICT DO
  NOTHING`). Seed data creates the official screens and can be extended with
  `INSERT`s; there are no separate migration files yet.
- **CQRS / events** (`internal/shared/cqrs`): domain mutations publish events on
  an in-process bus. An audit observer writes every event to `audit_journal`,
  alongside database triggers that record row-level `before`/`after` images for
  custody, money, vote and operational-state tables.
- **Observability:** request counter and latency histogram labelled by chi route
  pattern, plus structured request log lines. The metrics listener is on a
  separate port (`9090` by default, `METRICS_ADDR`); `/healthz` is excluded from
  logs and metrics.
- **Optional assistant:** `/v1/craude/ask` is enabled only when the AI gateway
  and read-only panel client env variables are configured. Without them the API
  boots normally and the route returns 404.

### Paper plugins (`modules/*`, Java 25 / Maven)

All plugins target Paper API 26.3 (`api-version: '26.3'`) and are built in
separate Maven modules:

| Module | Jar | Responsibility |
| --- | --- | --- |
| `modules/plugin` | `NascerDoSol.jar` | Player/admin command surface (`/nds`, `/ndsa`, `/craude`, `/guild`), HTTP client, Java chest skin and Bedrock forms, inventory delivery/compensation, virtual chest sync, backpack, notifications feed, placeholders, bridges to the other jars |
| `modules/hearts` | `NDSHearts.jar` | Heart catalog, single ownership, PvE rolls, shiny variants, passive/active abilities, craftable hearts, platform controls (Java swap-hand / Bedrock triple sneak) |
| `modules/professions` | `NDSProfessions.jar` | 15 professions, XP activities, levels, ranking portraits, HUD, abilities, live-configurable XP rates stored in SQLite |
| `modules/common` | `NDSCommon.jar` | Seven mounts, three saddle tiers, taming items, stamina, passives, movement, settings sync from the API |
| `modules/dimensions` | `NDSDimensions.jar` | Dimension-ticket NPC, GUI, portal blocking, teleport and active-session countdown |
| `modules/chestsimprovements` | `NDSChestsImprovements.jar` | Container lock/trust/password/hopper-face features backed by the API `chestsim` domain and ChestLockLite integration |
| `modules/expansions` | (reference) | PlaceholderAPI expansion reference sources, not built into the server jars |

Bridges between plugins use reflection and JDK/Bukkit types only, so one jar can
be reloaded without loading another jar's classes. Plugin state that is durable
lives in PostgreSQL (via the API or direct connection for dev) or in the
plugin's own SQLite/YAML files on the server volume.

### Resource packs and datapacks

| Path | Output | Used for |
| --- | --- | --- |
| `deploy/apps/dev/nds-minecraft-server/gui-pack` | CraftEngine resource pack (`nds-gui`) | Java menu background font glyph + item-model icons |
| `.../bedrock-ui-pack` | `nds-ui.mcpack` + Geyser mappings | Bedrock icons and item mappings |
| `.../mounts-pack` | CraftEngine pack (`ndscommon`) | Java saddle/taming item textures/models |
| `.../bedrock-mounts-pack` | `nds-mounts.mcpack` + mappings | Bedrock mount item art |
| `.../balance-pack` | `nds_balance.zip` datapack | Villager trades and enchantment pool balancing |
| `.../world-pack` | `nds_world.zip` datapack | Overworld border reapplied in every new world |
| `.../trim-packs` | merged data + CraftEngine packs | Trimmable elytra, shields, swords and spears |

## Main data flows

### Opening and clicking a menu

1. A player runs `/nds` (or `/ndsa` with `nascerdosol.admin`).
2. `NascerDoSol` sends `GET /v1/screens/{id}?uuid=...&name=...` with `X-Api-Key`.
3. The API composes the screen from `screens`/`screen_items` and the relevant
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

- **Statistics:** Paper world stat files are the source of truth. `NascerDoSol`
  reads them asynchronously (cached key lists, single pass per axis) and sends
  snapshots with the profile request or in clicks; a 15-minute sweep uploads the
  roster to `player_stats` for rankings/playtime without blocking the tick.
- **Hearts:** `NDSHearts` decides ownership, progress and cooldowns. In API mode
  those writes go through the idempotent `/v1/nds-hearts/*` mirror; dev can use a
  direct Postgres connection instead.
- **Mounts/dimensions/domain rules:** the API holds the editable numbers in
  `server_settings` (`ndscommon.*`, `ndsdimensions.*`, and the central catalogue
  served by `GET /v1/nds-domain/config`); the plugins poll the resolved config
  and apply it without a jar rebuild or game restart.

## Deployment topology

| Environment | Branch | API workload | Game server |
| --- | --- | --- | --- |
| Development | `dev` | `deploy/apps/dev/nds-minecraft-api-dev` (namespace `dev`) | Disposable Paper pod in `deploy/apps/dev/nds-minecraft-server` (namespace `dev`) with plugin jars, configs and packs injected by initContainers |
| Production | `main` | `deploy/apps/prd/nds-minecraft-api` (namespace `prd`) | Live Paper server managed outside the cluster on a game panel; plugin jars are published as release artifacts and uploaded during a controlled window or via documented hot reload |

GitOps is ArgoCD reconciling the manifests under `deploy/`; the CI runner builds
images on arm64 and commits the new image digest into the environment's manifest.
Backup CronJobs run per environment; their database dumps are separate from the
game server's own backups. Full pipeline details are in
[deployment.md](deployment.md).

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
