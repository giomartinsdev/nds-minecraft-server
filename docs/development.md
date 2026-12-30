# Development

This page describes the local toolchain, how to build and test each part of the
repository, and the rules for working on the project without touching a live
server.

## Prerequisites

| Tool | Version / notes | Used for |
| --- | --- | --- |
| Go | 1.25 (`modules/api/go.mod`) | Menu API and tests |
| Docker | Required for API testcontainers (Postgres/Redis) | API integration tests |
| JDK | 25 (Maven compiler release 25 in every plugin module) | Paper plugins |
| Maven | 3.x | Plugin builds/tests |
| Python | 3.x | Resource-pack/data-pack generators, asset helpers |
| Node.js | Only for `tools/mc-agent` end-to-end helpers | Optional live-server automation |

No server, panel or production cluster commands are needed for local
development. Never run production operations outside the rules in
[AGENTS.md](../AGENTS.md).

## Repository layout

```text
modules/
  api/                    Go menu API + embedded Postgres schema/seed/tests
  nds-config/             NDSConfig.jar — config, HTTP client, contracts, registry
  nds-stats/              NDSStats.jar
  nds-pets/               NDSPets.jar
  nds-notify/             NDSNotify.jar
  nds-guilds/             NDSGuilds.jar
  nds-storage/            NDSStorage.jar
  nds-economy/            NDSEconomy.jar
  nds-worldmanagement/    NDSWorldManagement.jar
  nds-ai/                 NDSAI.jar
  nds-ui/                 NDSUI.jar
  nds-hearts/             NDSHearts.jar
  nds-professions/        NDSProfessions.jar
  nds-dimensions/         NDSDimensions.jar
  nds-chestlock/          NDSChestsImprovements.jar
  expansions/             PlaceholderAPI expansion reference (not built)
deploy/
  bootstrap/              one-time ArgoCD/move/restore/secret helper scripts
  apps/dev/               dev API, dev Paper server, dev backup CronJob
  apps/prd/               production API, production backup CronJob
docs/                     guides, runbooks, assets, agent standards
tools/                    local helpers (mc-agent, ndshot)
```

## Menu API (Go)

### Run locally

```bash
docker run -d --rm --name mcpg -p 15432:5432 \
  -e POSTGRES_PASSWORD=mc -e POSTGRES_USER=mc -e POSTGRES_DB=mc postgres:16-alpine

cd modules/api
DATABASE_URL="postgres://mc:mc@127.0.0.1:15432/mc?sslmode=disable" \
API_KEY=dev HTTP_ADDR=:8099 go run .

curl -s -H "X-Api-Key: dev" \
  "http://127.0.0.1:8099/v1/screens/polls?uuid=11111111-1111-1111-1111-111111111111&name=Alex"
```

Environment variables read at boot (`internal/config`):

| Variable | Required | Default | Purpose |
| --- | --- | --- | --- |
| `DATABASE_URL` | yes | — | Postgres DSN used for schema/seed and queries |
| `API_KEY` | yes | — | Shared key expected in `X-Api-Key` |
| `HTTP_ADDR` | no | `:8099` | API listen address |
| `METRICS_ADDR` | no | `:9090` | Prometheus listener; empty disables |
| `REDIS_URL` | no | empty | Optional wallet aggregate cache; empty reads Postgres |
| `DEV_SEED_BALANCE` | no | empty | Dev-only one-time wallet seed; must stay empty in production |
| `AI_URL`, `AI_KEY`, `AI_MODEL`, `AI_MAX_TOKENS`, `AI_TIMEOUT_SECONDS` | no | see `config.go` | Optional OpenAI-compatible gateway for `/nds ai` |
| `PANEL_URL`, `PANEL_TOKEN` | no | empty | Optional read-only game-panel client for `/nds ai` |
| `CRAUDE_SNAPSHOT_TTL_SECONDS` | no | `600` | In-memory source snapshot validity |

### Tests

```bash
cd modules/api
go test ./... -count=1
go test ./tests/ -count=1
```

- Feature tests are Gherkin scenarios in `modules/api/tests/features/*.feature`
  running against a **real** Postgres (and Redis where needed) via
  testcontainers and the real router via `httptest`. Docker must be running.
- Unit tests cover domain renderers/rules; if Docker is unavailable the
  container-backed suite is skipped by design.
- `go test ./tests/ -run TestGuildTags$ -count=1 -v` runs a single feature.

## Paper plugins (Java 25 / Maven)

All 14 plugin jars build from the root Maven reactor (new modules inherit the
parent and declare sibling jars as `provided` so shared classes are not bundled):

```bash
mvn -B -ntp package                          # all 14 jars
mvn -B -ntp -pl modules/nds-ui -am package   # one module + its dependencies
```

Legacy provider modules (`nds-hearts`, `nds-professions`, `nds-dimensions`,
`nds-chestlock`) still work standalone from their directory too:

```bash
cd modules/nds-hearts     && mvn -q package   # target/NDSHearts.jar
cd modules/nds-professions && mvn -q package  # target/NDSProfessions.jar
cd modules/nds-dimensions && mvn -q package   # target/NDSDimensions.jar
cd modules/nds-chestlock  && mvn -q package   # target/NDSChestsImprovements.jar
```

Tests are JUnit 5:

```bash
cd modules/nds-professions && mvn -q test
cd modules/nds-hearts && mvn -o test
mvn -B -ntp test                            # reactor tests
```

The plugin modules use Paper API `26.3` and Java 25 release settings; the
professions module declares `org.xerial:sqlite-jdbc` as a Paper `libraries`
entry so it is downloaded by Paper rather than shaded into the jar; production
persists through the API/Postgres, and SQLite stays as the offline fallback and
one-time legacy import source.

### Plugin-specific checks

The owning modules ship small standalone contract check programs (run after
`mvn -q -o test-compile` + `mvn -q -o dependency:build-classpath
-Dmdep.outputFile=/tmp/cp.txt`):

```bash
java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
  dev.giomartins.minecraft.nascerdosol.ChestLockCheck
java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
  dev.giomartins.minecraft.nascerdosol.GuildTagCheck
java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
  dev.giomartins.minecraft.nascerdosol.WalletSignCheck
java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
  dev.giomartins.minecraft.nascerdosol.NotificationCheck
java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
  dev.giomartins.minecraft.nascerdosol.CraudeBroadcastCheck
```

`modules/nds-hearts` has `StarCraftCheck` (see
[docs/minecraft/hearts-estrela-beacon.md](minecraft/hearts-estrela-beacon.md)).

## Resource packs and datapacks

All generators live with the dev game-server manifests under
`deploy/apps/dev/nds-minecraft-server/`:

```bash
# Java menu skin (writes 176x222 PNGs; preview composes icons/title)
python3 deploy/apps/dev/nds-minecraft-server/gui-pack/make_gui.py
python3 deploy/apps/dev/nds-minecraft-server/gui-pack/preview.py

# Bedrock UI pack from the same PNGs used by gui-pack
python3 deploy/apps/dev/nds-minecraft-server/bedrock-ui-pack/build_bedrock_ui_pack.py \
  --out deploy/apps/dev/nds-minecraft-server/bedrock-ui-pack/dist
python3 deploy/apps/dev/nds-minecraft-server/bedrock-ui-pack/check_bedrock_ui_pack.py \
  deploy/apps/dev/nds-minecraft-server/bedrock-ui-pack/dist/nds-ui.mcpack

# World datapack (overworld border)
python3 deploy/apps/dev/nds-minecraft-server/world-pack/build.py

# Balance datapack (needs vanilla data extracted from a Paper jar)
# unzip -q paper-26.3.jar 'data/minecraft/*' -d /tmp/paper-data
cd deploy/apps/dev/nds-minecraft-server
VANILLA_DATA=/tmp/paper-data/data/minecraft python3 balance-pack/generate.py
python3 balance-pack/build.py

# Trim packs (downloads pinned Modrinth packs on first run)
python3 deploy/apps/dev/nds-minecraft-server/trim-packs/merge.py
```

Bump `PACK_VERSION` whenever Bedrock pack content changes; Bedrock clients cache
by UUID + version and will otherwise keep showing the old pack.

## Docs and assets

- All documentation under `docs/` and root `README.md`/`AGENTS.md` is written in
  English. In-game literal messages/config values may be quoted in their original
  Portuguese with an English explanation when needed.
- Do not invent screenshots: real gameplay captures belong in
  `docs/assets/screenshots/` per its capture list. Design assets, icons and
  renders are documented in `docs/assets/README.md`.
- Validate relative links after moving or adding docs (every Markdown link must
  resolve to a repository path).
- See [docs/agents/docs-and-assets.md](agents/docs-and-assets.md) and
  [docs/contributing.md](contributing.md).

## Branch workflow

- Work on `dev`. Pushing touches only the affected module's CI workflow; the API
  and plugins publish dev images/digests automatically and ArgoCD updates the
  dev environment.
- Open a PR `dev` → `main` when the change is validated. `main` is production:
  API images go to the production workload; plugin workflows publish the release
  jar and hot-deploy it to the live game panel via PlugManX (backup, upload,
  verification and automatic rollback on failure). See
  [deployment.md](deployment.md).
- Never commit secrets, private endpoints, internal registry names, panel
  server IDs or real player data. See [security.md](security.md).

## Local server helpers (optional)

`tools/mc-agent` contains Node.js end-to-end helpers and `tools/ndshot` contains
the hot-deploy and operational scripts. They target real servers (dev or panel)
and require explicit configuration/authorization; they are not part of the
offline unit-test loop. Do not run them against production without the owner's
explicit order for the current conversation.
