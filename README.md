<p align="center">
  <img src="docs/assets/banner.svg" alt="Nascer do Sol — open-source Minecraft server ecosystem" width="100%">
</p>

<p align="center">
  <img src="docs/assets/logo.svg" alt="Nascer do Sol logo" width="360">
</p>

# Nascer do Sol (NDS) — Minecraft server ecosystem

**Nascer do Sol** is an API-first Minecraft server stack: a Go + Postgres menu
service, Paper plugins built on Java 25, cross-platform Java/Bedrock resource
packs, and Kubernetes GitOps manifests. Menus, texts, prices, polls, economy
rules and most player-facing state live in the API database; plugins own the
execution that has to happen inside the game tick.

<p>
  <a href="docs/architecture.md"><img alt="Go API" src="https://img.shields.io/badge/API-Go%20%2B%20Postgres-1b2b44?style=for-the-badge&logo=go"></a>
  <a href="docs/features.md"><img alt="Paper 26.3" src="https://img.shields.io/badge/Paper-26.3%20%C2%B7%20Java%2025-1b2b44?style=for-the-badge"></a>
  <a href="docs/deployment.md"><img alt="GitOps" src="https://img.shields.io/badge/GitOps-ArgoCD%20%2B%20Kustomize-1b2b44?style=for-the-badge"></a>
  <a href="docs/development.md"><img alt="Bedrock" src="https://img.shields.io/badge/Java%20%2B%20Bedrock-Geyser%2FFloodgate-f3c14b?style=for-the-badge"></a>
</p>

> **Public repository hygiene:** this repository is prepared for open-source
> publication. All hostnames, panel identifiers, paths, keys and player names in
> docs are generic placeholders or omitted; see [`docs/security.md`](docs/security.md)
> and [`AGENTS.md`](AGENTS.md).

## Table of contents

- [Overview](#overview)
- [Architecture](#architecture)
- [Features](#features)
- [Web portal](#web-portal)
- [Visual assets](#visual-assets)
- [Repository layout](#repository-layout)
- [Quick start](#quick-start)
- [Environments and CI/CD](#environments-and-cicd)
- [Production operations and safety](#production-operations-and-safety)
- [Documentation index](#documentation-index)
- [Contributing, security and license](#contributing-security-and-license)

## Overview

- **API-first menus:** `/nds` and `/ndsa` are rendered from Postgres rows and
  domain renderers, so changing a title, icon, slot, rule or price does not need
  a plugin rebuild or a game restart.
- **Java + Bedrock parity:** Java clients get a custom chest GUI/skin; Bedrock
  players through Geyser/Floodgate get the same screens as native forms.
- **Gameplay systems:** collectible hearts, 15 professions with XP/abilities,
  paid dimension tickets, container protection, virtual chest/backpack, pets,
  guilds with colored tags, polls, NDSCoins economy/shop, profiles/rankings and
  a source-backed `/nds ai` assistant.
- **Operations:** digest-pinned GitOps deployments, separate `dev`/`prd`
  workloads, backup CronJobs, CoreProtect auditing and documented hot-reload /
  offline-jar runbooks.
- **Agent-ready:** repository rules, standards and task skills keep human and AI
  contributors on the same safe workflow.

## Architecture

```mermaid
flowchart LR
    Java[Java client] --> Plugin
    Bedrock[Bedrock / Geyser client] --> Plugin

    subgraph Paper["Paper 26.3 game server"]
        Config[NDSConfig<br/>config, HTTP client, contracts]
        UI[NDSUI<br/>/nds and /ndsa menus, GUI/forms]
        Modules[Gameplay modules<br/>stats, notify, storage, economy,<br/>worldmanagement, guilds, pets, ai,<br/>hearts, professions, dimensions, chestlock]
        Packs[Resource packs / datapacks]
    end

    UI -->|"X-Api-Key /v1/*"| API
    Config -->|"shared runtime"| Modules
    Modules -->|"X-Api-Key /v1/*"| API
    Modules -->|"mirror / direct DB"| API
    UI --> Packs

    subgraph APIHost["Menu API (Go + Postgres)"]
        HTTP["HTTP boundary /v1/*<br/>/healthz public"]
        Domains["Domain modules<br/>menu, polls, shop, storage,<br/>guilds, hearts, pets, ..."]
        Bus["In-process CQRS bus<br/>+ audit observer"]
        PG[(PostgreSQL<br/>schema + seed, audit_journal)]
        Redis[(Optional Redis<br/>wallet cache)]
    end

    Plugin --> Packs
    HTTP --> Domains --> Bus
    Domains --> PG
    Domains --> Redis
```

The live production Paper server runs **outside the cluster** on an external
game panel while the API runs in Kubernetes; the `dev` branch also runs a
disposable Paper pod in-cluster to exercise plugins, packs and configs. See
[Architecture](docs/architecture.md) for components, data flows and deployment
topology.

## Features

| System | Highlights | Details |
| --- | --- | --- |
| Menus & admin | Data-driven `/nds` and `/ndsa`, Java skin + Bedrock forms, icons, central domain-settings editor, maintenance switch | [Features](docs/features.md#unified-menu-surface-nds) |
| Polls | One vote per player, suspense, deadlines, owner controls, inbox notices | [Features](docs/features.md#polls-and-voting) |
| NDSCoins & shop | Wallets, configurable welcome bonus, daily/weekly missions, Pix transfers, configurable tax, custody/refund, Forbes | [Features](docs/features.md#ndscoins-economy-and-market) |
| Virtual chest | Whole-inventory sync with optimistic versions, crash journal, craftable backpack | [Features](docs/features.md#virtual-chest-and-backpack) |
| Hearts | 33 catalog kinds, single ownership, PvE rolls, shinies, passives/actives, crafted hearts | [Features](docs/features.md#collectible-hearts-nds-hearts) |
| Professions | 15 professions, real-action XP, levels, HUD, abilities, rankings, API/Postgres persistence | [Features](docs/features.md#professions) |
| Dimensions | Timed Nether/End tickets via NPC, portal blocking, live price/duration | [Features](docs/features.md#dimension-tickets-ndsdimensions) |
| Container locks | Trusted players, passwords, per-face hopper control, ChestLockLite integration | [Features](docs/features.md#containers-and-chest-protection-ndschestsimprovements) |
| Pets & guilds | Pet album/shop with FMM bridge; guild lifecycle, colored tags, `/nds guild` chat | [Features](docs/features.md#pets) · [Guilds](docs/features.md#guilds-tags-and-chat) |
| Stats & assistant | Profile stats, rankings, inbox/notifications, changelog board, read-only source `/nds ai` | [Features](docs/features.md#profile-statistics-and-rankings) |

## Web portal

The API binary also serves an embedded web portal at `/`: a public landing page
with server metrics and rankings, a player portal, and an admin dashboard. In-game
`/nds site` (or `/ndsa site` for admins) issues a one-time 8-character login code
that the browser exchanges for an HttpOnly session cookie; no API key is exposed
to the browser. Players can inspect their profile, wallet, shop, storage, pets,
hearts, professions, guild, polls (including voting), inbox and dimensions;
admins manage players/wallets, polls, notices, changelog, domain settings,
listings and audit logs. Custody/delivery actions (shop purchase, pet grant,
dimension teleport, voice, chest sync) stay in the game plugin and are read-only
on the web. See [Web portal](docs/portal.md).

## Visual assets

<p align="center">
  <img src="docs/assets/gui/nds_home.png" alt="Nascer do Sol Java menu skin" width="352">
  <img src="docs/assets/gui/admin.png" alt="Admin panel Java menu skin" width="352">
  <img src="docs/assets/gui/menu.png" alt="Chest menu skin" width="352">
</p>

<p align="center">
  <img src="docs/assets/icons/menu/moeda_sol.png" alt="NDSCoins icon" width="48">
  <img src="docs/assets/icons/menu/pets.png" alt="Pets icon" width="48">
  <img src="docs/assets/icons/menu/profissoes.png" alt="Professions icon" width="48">
  <img src="docs/assets/icons/menu/voice.png" alt="Voice icon" width="48">
  <img src="docs/assets/icons/menu/ranking.png" alt="Ranking icon" width="48">
  <img src="docs/assets/icons/menu/backpack.png" alt="Backpack icon" width="48">
  <img src="docs/assets/icons/menu/lojinha.png" alt="Shop icon" width="48">
  <img src="docs/assets/icons/menu/bau_virtual.png" alt="Virtual chest icon" width="48">
</p>

All assets under [`docs/assets/`](docs/assets/) are **design/pack assets**, not
fake gameplay screenshots: hand-authored SVG logo/banner, `gui-pack` menu
textures, item/heart textures from the resource packs, and pet/ability
preview renders. Real in-game captures are still to be taken per the
[screenshot capture list](docs/assets/screenshots/README.md).

## Repository layout

```text
modules/
  api/                    Go menu API, embedded Postgres schema/seed, feature tests
  nds-config/             NDSConfig.jar — config, HTTP client, contracts, module registry
  nds-stats/              NDSStats.jar — playtime, statistics, ranking sweep
  nds-pets/               NDSPets.jar — FreeMinecraftModels pet bridge
  nds-notify/             NDSNotify.jar — notices, announcements, live feed
  nds-guilds/             NDSGuilds.jar — guild tags, PAPI expansion, guild chat
  nds-storage/            NDSStorage.jar — virtual chest, shelf, backpack
  nds-economy/            NDSEconomy.jar — wallet sidebar, temporary deposit chest
  nds-worldmanagement/    NDSWorldManagement.jar — voice, NPCs, board, anti-kick, golems
  nds-ai/                 NDSAI.jar — server-aware assistant (/nds ai)
  nds-ui/                 NDSUI.jar — /nds and /ndsa menus, Java/Bedrock forms
  nds-hearts/             NDSHearts.jar — hearts ownership/passives
  nds-professions/        NDSProfessions.jar — professions XP/levels/abilities
  nds-dimensions/         NDSDimensions.jar — dimension tickets
  nds-chestlock/          NDSChestsImprovements.jar — container protection
  expansions/             PlaceholderAPI expansion reference (not built)
deploy/
  bootstrap/              one-time ArgoCD/restore/secret helper scripts
  apps/dev/               dev API, disposable Paper server, dev backup CronJob
  apps/prd/               production API, production backup CronJob
docs/
  architecture.md, features.md, portal.md, development.md, deployment.md,
  security.md, contributing.md, README.md
  minecraft/              operational runbooks and design/history notes
  agents/                 AI-agent standards and review checklist
  assets/                 logos, GUI/item textures, previews, screenshot list
tools/                    local helpers (mc-agent, ndshot)
.claude/skills/           reusable AI-agent task skills
```

## Quick start

Prerequisites: Go 1.25, Docker (for API testcontainers), JDK 25, Maven, Python 3.

```bash
# API tests (real Postgres via testcontainers)
cd modules/api && go test ./... -count=1

# Build all 14 plugin jars from the root reactor
cd /tmp  # from the repository root
mvn -B -ntp package -DskipTests
# or one module with its dependencies:
mvn -B -ntp -pl modules/nds-ui -am package -DskipTests

# Run the API locally (after starting a local Postgres)
cd modules/api
DATABASE_URL="postgres://mc:mc@127.0.0.1:15432/mc?sslmode=disable" \
  API_KEY=dev HTTP_ADDR=:8099 go run .
```

Local API routes and environment variables, plugin builds, resource-pack
generators and optional tools are documented in [Development](docs/development.md).

## Environments and CI/CD

| Branch | Environment | Workloads |
| --- | --- | --- |
| `dev` | namespace `dev` | `nds-minecraft-api-dev`, disposable `nds-minecraft-server` Paper pod, dev backup CronJob |
| `main` | namespace `prd` | `nds-minecraft-api`, production backup CronJob; live Paper server is managed on an external game panel |

GitHub Actions workflows run on a self-hosted arm64 cluster runner. They test,
build and push images to the internal cluster registry, then commit the new
`@sha256:` digest into the environment manifest; ArgoCD reconciles the change.
Plugin workflows on `main` publish release jars for controlled delivery to the
game panel. Hot reload and offline upload safety rules are in
[Deployment](docs/deployment.md) and [Changing without downtime](docs/minecraft/minecraft-hot-reload.md).

## Production operations and safety

The project is also an operations repository. Before touching a live server,
read [`AGENTS.md`](AGENTS.md) and the
[panel operations runbook](docs/minecraft/minecraft-ops-painel.md):

- no stop/restart/jar swap without an explicit owner order in the current
  conversation;
- plugin folders, worlds, `.db`/`.json` and journals are player data — never
  delete or "clean up";
- jar uploads require offline server + download-back verification, or the
  documented hot-reload flow with backup/automatic rollback;
- `files/write` is raw-body; verify uploads byte-for-byte;
- backups count only with `is_successful: true` and a start time before the
  incident;
- secrets never go to stdout; never use Paper's `/reload confirm`.

## Documentation index

| Document | What it covers |
| --- | --- |
| [Architecture](docs/architecture.md) | Components, data flows, persistence, packs and deployment topology |
| [Features](docs/features.md) | Verified catalogue of player/admin systems |
| [Web portal](docs/portal.md) | Embedded landing/player/admin SPA, browser auth boundary, endpoint map, env vars, deploy/rollback |
| [Development](docs/development.md) | Toolchain, local run/tests, pack generators, branch workflow |
| [Deployment](docs/deployment.md) | Branches, CI/CD, GitOps, digests, panel delivery and rollback |
| [Security](docs/security.md) | Threat model, secrets, API auth, uploads/backups, reporting |
| [Contributing](docs/contributing.md) | Where changes belong, tests, commits/PRs, review checklist |
| [Minecraft runbooks](docs/minecraft/) | Hot reload, panel operations, audits, backups/restore, incidents and feature notes |
| [AI-agent standards](docs/agents/README.md) | Code style, Go API, Java plugins, SQL, security, docs/assets, review |
| [Agent skills](.claude/skills/) | `nds-hot-reload`, `nds-api-first`, `nds-panel-ops` |
| [Assets guide](docs/assets/README.md) | Asset provenance, design notes and [screenshot list](docs/assets/screenshots/README.md) |

## Contributing, security and license

- Read [Contributing](docs/contributing.md), [`AGENTS.md`](AGENTS.md) and the
  [review checklist](docs/agents/review-checklist.md). Work on `dev` and open a
  PR `dev` → `main`; never deploy outside that flow.
- Report security issues privately to the maintainers with sanitized/placeholder
  reproduction details; see [Security](docs/security.md#reporting-security-issues).
  Never post live secrets, private endpoints or player data.
- **License:** no `LICENSE` file is currently present in this repository, so no
  license is granted by default. Maintainers should add an explicit license
  before distributing or accepting external contributions.
- **Credits:** built with [Paper](https://papermc.io/),
  [Geyser](https://geysermc.org/) / [Floodgate](https://geysermc.org/wiki/floodgate/),
  [CraftEngine](https://www.craftengine.dev/), [PostgreSQL](https://www.postgresql.org/)
  and [Argo CD](https://argo-cd.readthedocs.io/). Third-party plugins, datapacks
  and packs retain their own licenses and attribution requirements.
