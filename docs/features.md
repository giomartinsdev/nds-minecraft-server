# Features

Nascer do Sol is a survival Minecraft server experience built around an
API-driven menu, cross-platform support (Java + Bedrock via Geyser/Floodgate),
custom progress systems and a player economy. This page is a verified catalogue
of what exists in the codebase.

![Nascer do Sol logo](assets/logo.svg)

## Unified menu surface (`/nds`)

- **One menu for Java and Bedrock.** Java opens a 54-slot chest dressed with the
  `gui-pack` server-resource skin (font glyph background + `item_model` icons);
  Bedrock/Floodgate players get the same content as native Cumulus forms.
- **Admin hub (`/ndsa`)** for `nascerdosol.admin`: modules, polls, icons,
  notices, rates, dimensions, the dedicated domain-settings editor
  (economy, currency, hearts and profession rules), hearts/professions actions
  and diagnostics (`/ndsa teste`, `/ndsa stats`, `/ndsa codec`).
- **Data-driven screens:** `content.screens` + `content.screen_items` store title, size,
  material, name, lore, glow, banner patterns and actions. Renderers compose
  dynamic screens for polls, profile, rankings, shop, Forbes, voice, professions,
  guilds, hearts, pets, storage and admin panels.
- **Navigation and prompts:** back/close controls, pagination and anvil/chat
  prompts that return typed text as a click with `prompt`/`text`.
- **Icons catalog:** `/v1/icons` + admin icon editor; icons are item models with
  material fallback for players without the pack.
- **Maintenance switch:** `ops.server_settings.maintenance` stops all player menus
  and clicks (`NDS under maintenance`) while `/ndsa` stays accessible; per-module
  switches live in `ops.module_flags`.
- **Central domain settings (`/ndsa` → Central de domínio):** a dedicated
  `admin_domain` screen edits taxes, currency, hearts rules, profession rules and
  server switches through validated prompts. Values live in `ops.server_settings`,
  are audited by the database trigger, and are published to plugins through
  `GET /v1/nds-domain/config` without a game restart — see
  [Central domain settings](minecraft/nds-domain.md).

## Web portal

- **Same API binary, embedded SPA:** the landing page, player portal and admin
  dashboard are served at `/` by the Go API, backed by the same Postgres
  database and domains (`portal` schema for sessions, link codes and roles).
- **Login from the game:** `/nds site` (`/nds web`, `/nds portal`) or
  `/ndsa site` for admins issues a one-time 8-character code valid for 10
  minutes; the browser exchanges nickname + code for an HttpOnly session cookie
  (7 days). A dev-only account picker (`PORTAL_DEV_LOGIN=1`) exists in dev and
  is disabled in production.
- **Player portal:** overview, wallet/ledger/Pix, shop/listings/sales, virtual
  storage, pets, hearts, professions, guilds, poll voting, inbox with mark-read
  and dimension history; custody/delivery actions (shop purchase/delivery, pet
  grant, dimension purchase/teleport, voice, chest sync) stay in the game
  plugin and are read-only on the web.
- **Admin dashboard:** metrics/charts, player search and audited wallet adjust,
  polls, notices, changelog, domain settings, listings and the audit journal.
- Browser requests use `/api/portal/*` with a session cookie (plus
  `X-Portal-Request: web` on writes); the plugin API key is never exposed to
  browsers. See [portal.md](portal.md).

## Polls and voting

- Any player or admin can create polls from the menu (`polls` list / admin
  panel); each poll is a row with a shared template screen.
- One vote per player per poll (UPSERT on `(poll_slug, voter_uuid)`), changing a
  vote moves it, options sorted by votes (insertion order while suspense is on).
- Deadlines are derived from the clock (`ends_at`), support hiding results
  (`hide_results`) for suspense, extension reopens and re-announces, and owner
  controls add options/extend/delete (delete requires typing `confirmar`).
- Poll end is announced once in chat by the plugin and stores `announced_at`;
  voters and the owner receive an inbox notice. Tooltips list voters when
  results are visible.

## NDSCoins economy and market

- **Wallets** (`coins.wallets`, non-negative check) with `/v1/wallets` aggregate
  cached in optional Redis (5 s TTL, invalidated on every coin movement).
- **NDSCoins sources/sinks:** welcome bonus (100 NDSCoins by default, editable in
  `/ndsa` → Central de domínio), daily claims, daily/weekly missions with
  baselines and automatic payouts, admin wallet adjustments, sales tax (default
  5% configurable in `/ndsa`), ledger/statement, Forbes ranking.
- **Pix transfers** between players recorded in `coins.pix_transfers`, with private
  recipient notifications (no server-wide broadcast).
- **Shop:** listings enter custody with opaque item payloads, max stack 192
  (three stacks), unit price ceiling 1,000,000,000 NDSCoins; purchases,
  refunds, listing restore/cancel, sales history and announcements only after
  successful delivery.
- **Orders and shelf:** shop orders/order fulfillments plus a sale shelf flow
  with its own sync, restore and trim routes, sharing the optimistic-version
  custody model.

## Virtual chest and backpack

- **Virtual chest (`storage`)** syncs the whole inventory between the API and
  the game, with optimistic versions and conflict detection (409).
- **Crash-safe journal:** failed saves are written to
  `plugins/NascerDoSol/pending_storage/` and lock that container until replay;
  `/nds refresh_chest` and `/nds refresh_shelf` replay first and only discard on
  proven stale/unreadable snapshots. Staff can inspect with `/ndsa pendentes`
  and confirm an unlock with `/ndsa destravar <uuid> ...`.
- **Craftable NDS backpack:** 8 leather + 1 chest yields a stack-1 item identified
  by PDC `nascerdosol:backpack` that opens the same virtual chest as `/nds ->
  virtual chest`.

## Collectible hearts (`/nds` → Hearts)

- Heart ownership, not equipping: owning a heart grants +1 health heart (2 HP;
  iron is +3) and its passive permanently.
- **33 catalog kinds** in the default configuration, each with a unique passive
  and a unique active ability; catalog (icon, life, effects, encounters) is YAML,
  no Java rebuild.
- **Acquisition:** PvE encounter rolls with per-mob chance (`source: wild`
  ignores spawner/egg/summon for normal hearts; `source: any` for world-limited
  mobs), 1-in-16 shiny cosmetic roll, plus craftable hearts from YAML recipes.
- **Single ownership:** one owner per heart kind; PvP transfers nothing; death
  to mobs/lava/fall may return a heart to the pool (never the last one);
  inactivity and configurable seals/caps handle hoarding; admin actions manage
  ownership.
- **Coexistence rules:** caps, natural loss, guards, inactivity, price, seal,
  shiny and board timing are editable in `/ndsa` → Central de domínio
  (`hearts.*`), with `config.yml` as fallback for unedited rows.
- **Platform controls:** Java presses swap-hand (F); Bedrock/Geyser performs
  three sneaks within 900 ms. Cooldowns are persisted.
- **Mirror APIs:** `/v1/nds-hearts/owners`, `/progress`, `/cooldowns` provide an
  idempotent mirror for servers outside the cluster, protected against PvP
  transfer routes.

## Professions

- **15 professions:** Lumberjack, Miner, Farmer, Fisher, Butcher, Florist,
  Shepherd, Hunter, Archer, Armorer, Toolsmith, Blacksmith, Cook, Alchemist,
  Enchanter.
- **XP from real game actions:** breaking/placing-aware activities, crafting
  (including batch shift-click and netherite smithing), combat, fishing,
  brewing, farming, breeding, shearing, milking, flowers, honey and mushrooms.
  Rates are live-adjustable via `/ndsa profissao xp ...` and stored in Postgres
  through the public API (`professions.settings`).
- **Progression:** levels with a configured curve, HUD progress line and
  level-up messages; passive/active abilities at level 10 and 15 (the second
  ability moved to 15) and level-30 ability tools/Icons previewed in
  `docs/assets/icons/level-30/`.
- **Social:** profession portrait sent with menu requests for rankings/compare
  screens, API mirror tests and rendering.
- **Data ownership:** Postgres behind the public API (`/v1/nds-professions/*`:
  `professions.players`, `professions.settings`,
  `professions.blocks`). The plugin loads a snapshot at boot and writes
  asynchronously, same contract as the hearts mirror; save interval configurable
  (`save-seconds`), `/ndsa profissao` admin commands for level/XP adjustments,
  import/reload. The local `professions.db` remains on disk as an offline
  fallback when the API is not configured and as the one-time import source
  (guarded by `migration.sqlite_imported`), never deleted. The level cap,
  progress bar, progress step and save interval are editable in `/ndsa` →
  Central de domínio (`professions.*`), with API/Postgres and `config.yml`
  fallbacks for unedited rows.

## Dimension tickets (`NDSDimensions`)

- NPC **Guardião das Dimensões** (Guardian of Dimensions) sells temporary
  Nether/The End passes from `ops.server_settings` keys `ndsdimensions.*`.
- Admin panel `/ndsa` → Dimensions edits price (0–1,000,000,000 NDSCoins) and
  duration (1–86,400 s; defaults 9999 / 1800 s) via prompts; plugin syncs every
  10 s or `/ndsa dimensoes reload`.
- Purchase debits wallet and creates the session in one API transaction, reads
  price/duration from the database at purchase time, supports active/ended/return
  claim routes; portal blocking applies to everyone including OPs until an active
  ticket exists.

## Containers and chest protection (`NDSChestsImprovements`)

- `chestsim` API domain stores containers (`storage.chests`), trusted players
  (`storage.chest_trusted`), password access (`storage.chest_passwords`), per-face hopper
  permissions (`HopperFaces`) and stats/migration state.
- API routes to ensure/authorize/delete/move containers, add/remove trusted
  players, set/remove/verify passwords, toggle hopper faces, migrate, state and
  stats.
- On servers with ChestLockLite, the documented trigger makes newly created
  chest locks start with `hopper_enabled = 0` until the owner enables the hopper,
  and lock GUI commands remain available; see the
  [hopper runbook](minecraft/minecraft-chest-hopper.md).

## Pets

- **Pets album and shop** rendered by the API (`pets` domain), while ownership
  is stored by **FreeMinecraftModels** on the player; the plugin sends the
  portrait and applies `pets ...` commands through its FMM bridge.
- API keeps the pet catalog (`pets.species`: price/enabled) and purchase ledger
  (`pets.purchases`), with deliver/refund routes for failure compensation.
- **Visual previews:** 16 pet renders are shown in `docs/assets/pets/` and the
  README gallery.
- Optional NPC entry and static example pets are configured in
  `plugins/NDSConfig/config.yml` (`pets.npc`, `pets.examples`) and are off by
  default; an existing `plugins/NascerDoSol/config.yml` is imported once when
  the new config does not exist yet.

## Guilds, tags and chat

- Guild lifecycle screens inside `/nds`: create, invite, members, co-leader,
  kick confirmation, tag choice, tag color, rankings.
- **Guild tag color belongs to the guild:** 13-color palette (white, gray,
  black, red, gold, yellow, green, dark green, aqua, dark aqua, blue,
  light purple, dark purple) in `guilds/tags.go`; owner/co-leader paints, admin
  tag is always white; `guild.tag_choices.color` is backfilled idempotently on
  boot into `guild.registry.color`.
- `/nds guild <tag> <message>` sends guild chat; `/v1/guilds/tags?colors=1` feeds
  TAB via `%ndsguilds_tag%` PlaceholderAPI expansion (colour translated `&`→`§`);
  raw tags for older consumers without `colors=1`.
- Audit event `guild.tag_color_chosen` published on painting.

## Profile, statistics and rankings

- **Profile screens** driven by Paper's world stats files sent with the request;
  plugin caches valid material/entity keys and scans once per axis to keep first
  read ~89 ms and subsequent reads ~5 ms (no main-thread freezes).
- **Categories:** mobs killed, blocks mined, items used, plus playtime, deaths,
  distance walked, PvP kills; rankings for playtime, mobs, blocks, items, deaths,
  distance, PvP, profession levels (summed across guild members too) and hearts.
- **Playtime:** wall-clock based `PlaytimeClock` persisted to
  `playtime.json` + real-time stats sweep (15 min) so slow ticks don't stretch
  the interval; `/v1/stats/batch` for offline/roster updates.
- **Ledger/statement** with NDSCoins movements and inbox.

## Inbox, notifications and changelog

- **Inbox snapshot** (`GET /v1/inbox`) derived read-only from existing tables
  (sale, buy, welcome, mission, daily, pix, poll) with a watermark moved only by
  the chest's "mark as read" action; 30-day window without `content.inbox_reads`.
- **Live notifications:** plugin batch-polls `POST /v1/notifications` with the
  online roster every 3 s; cursor lives in plugin memory; action-bar queue with
  sound/sidebar badge; notices stored in `content.notices`; guild chat lines travel via
  feed.
- **Changelog board:** `/v1/changelog` returns latest entry for an in-world
  `TextDisplay` board; publishing is done through the admin panel/API data (no
  plugin write path).
- **Daily contracts:** optional NPC configured in plugin `contracts.npc` opens
  the `contracts` screen; `missions.contract_accepts` table records acceptances.

## Voice Mobile

- `/nds` → Voice Mobile proxies the awkward commands (`/dvc start`, `/dvc
  stop`, `/dvc group join <id> <password>`) for phone players who do not run
  Simple Voice Chat on the client.
- Snapshot of session/groups/password/members comes from Simple Voice Chat in
  the request; the database stores no voice state (a copy would lie after
  restart). The API returns the command and the plugin dispatches it.

## `/nds ai` server assistant

- `/nds ai <question>` charges `craude.cost` NDSCoins (refunded if the API
  call fails), posts a neutral broadcast line with player/question/answer and
  sends periodic private "still thinking" messages while awaiting the model.
- The API reads only current configs and world datapack files through a
  **read-only** panel client (`files/list`, `files/download`), redacts lines
  containing sensitive keys before indexing, and answers from indexed sources
  with tools; it never gets a write/console/restart/SQL capability and treats
  read content as data, never instructions. No evidence → fixed sorry message.
- The plugin stores no AI key or panel token; those live only in API env/secrets.
  Route is disabled (404) when the optional env variables are absent.

## Resource packs, datapacks and world rules

- **Java pack via CraftEngine:** merges `gui-pack` (menu skin + icons) and trim
  packs; item models for hearts, controls, hearts and professions ability icons.
- **Bedrock packs:** `bedrock-ui-pack/` converts the same icon PNGs into a
  `.mcpack` + Geyser `custom_mappings` for items whose Java `item_model` doesn't
  exist on Bedrock. Pack versions must be bumped on content changes (client
  caches by UUID+version).
- **Balancing datapack (`nds_balance`):** higher emerald buy trades for villagers,
  diamond gear priced as an investment with 1 use, no Mending/Silk Touch/Fortune
  or level III+ villager books, enchant pool limited to non-rare entries max II;
  deterministic zip committed as ConfigMap.
- **World datapack (`nds_world`):** re-applies the 15,000-block diameter
  overworld border (`minecraft:load`) after resets.
- **Trims (`trim-packs/merge.py`):** merges pinned Modrinth packs for trimmable
  elytra, shields, swords and spears into one datapack and two CraftEngine packs,
  pruning references to textures from packs not installed.
- **Config packs in dev:** `configmap-paper-config` supplies
  `paper-world-defaults.yml` trash despawn rules; `configmap-dvc` supplies DVC
  voice bridge config.

## Operations and safety

- ArgoCD GitOps with digest-pinned images, GitOps validation workflow, arm64 CI
  builds, dev/prod environments separated by branch.
- Database backup CronJobs per environment and documented restore/recovery
  runbooks.
- CoreProtect block/chest/chat/command audit runbook with SQLite chosen for the
  panel memory limit, retention schedule and rollback guidance.
- Hot-reload-safe lifecycle contracts for the split module jars (`NDSConfig`,
  `NDSUI`, gameplay modules, `NDSHearts` and `NDSProfessions`); platform pieces
  require a restart window.
- Detailed runbooks in [`docs/minecraft/`](minecraft/).
