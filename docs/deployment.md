# Deployment

The repository is both the source code and the GitOps source of truth for the
NDS workloads. CI builds and publishes artifacts; Kubernetes environments are
reconciled by ArgoCD from the manifests under `deploy/`; the production Paper
server is managed outside the cluster through its game panel and follows the
strict operational rules in [AGENTS.md](../AGENTS.md).

## Branch and environment model

| Branch | Environment | Workloads |
| --- | --- | --- |
| `dev` | Development (`namespace: dev`) | Dev menu API (`deploy/apps/dev/nds-minecraft-api-dev`), disposable dev Paper server (`deploy/apps/dev/nds-minecraft-server`), dev backup CronJob |
| `main` | Production (`namespace: prd`) | Production menu API (`deploy/apps/prd/nds-minecraft-api`), production backup CronJob |

- Resource names use the `nds-` prefix; only `dev` and `prd` are used for
  managed workloads in this repository.
- **The live Paper server that players join runs outside the cluster** on a
  game panel. The cluster Paper pod in `dev` is a disposable development clone
  that simulates the live setup (Paper 26.3 + plugins + resource packs).
- Day-to-day deploys never use `kubectl apply`. Recording an image digest in the
  environment branch is the deploy; ArgoCD auto-sync + self-heal applies it.
- Images must be pinned by digest (`@sha256:...`). Never use `:latest` in a
  Deployment manifest.

## CI/CD workflows

All workflows run on the self-hosted arm64 cluster runner (`runs-on: vps-arm64`)
because the private registry is only reachable from inside the cluster. The
composite action `.github/actions/build-push-cluster` builds `linux/arm64`
images with plain Docker, pushes them to the cluster registry and returns the
image digest.

| Workflow | Trigger | Result |
| --- | --- | --- |
| `api-dev.yml` | push to `dev` touching `modules/api/**` | tests → build/push dev API image → commit digest to `deploy/apps/dev/nds-minecraft-api-dev/deployment.yaml` |
| `api-prod.yml` | push to `main` touching `modules/api/**` | tests → build/push production API image → commit digest to `deploy/apps/prd/nds-minecraft-api/deployment.yaml` |
| `nds-config.yml` | push to `dev`/`main`, `modules/nds-config/**`, `pom.xml` | build image `ndsconfig`; on `dev` commit digest to `deploy/apps/dev/nds-minecraft-server/deployment.yaml`; on `main` publish `NDSConfig.jar` release/artifact |
| `nds-stats.yml` | push to `dev`/`main`, `modules/nds-stats/**`, `pom.xml` | build `ndsstats`; on `dev` digest; on `main` publish `NDSStats.jar` |
| `nds-pets.yml` | push to `dev`/`main`, `modules/nds-pets/**`, `pom.xml` | build `ndspets`; on `dev` digest; on `main` publish `NDSPets.jar` |
| `nds-notify.yml` | push to `dev`/`main`, `modules/nds-notify/**`, `pom.xml` | build `ndsnotify`; on `dev` digest; on `main` publish `NDSNotify.jar` |
| `nds-guilds.yml` | push to `dev`/`main`, `modules/nds-guilds/**`, `pom.xml` | build `ndsguilds`; on `dev` digest; on `main` publish `NDSGuilds.jar` |
| `nds-storage.yml` | push to `dev`/`main`, `modules/nds-storage/**`, `pom.xml` | build `ndsstorage`; on `dev` digest; on `main` publish `NDSStorage.jar` |
| `nds-economy.yml` | push to `dev`/`main`, `modules/nds-economy/**`, `pom.xml` | build `ndseconomy`; on `dev` digest; on `main` publish `NDSEconomy.jar` |
| `nds-worldmanagement.yml` | push to `dev`/`main`, `modules/nds-worldmanagement/**`, `pom.xml` | build `ndsworldmanagement`; on `dev` digest; on `main` publish `NDSWorldManagement.jar` |
| `nds-ai.yml` | push to `dev`/`main`, `modules/nds-ai/**`, `pom.xml` | build `ndsai`; on `dev` digest; on `main` publish `NDSAI.jar` |
| `nds-ui.yml` | push to `dev`/`main`, `modules/nds-ui/**`, `pom.xml` | build `ndsui`; on `dev` digest; on `main` publish `NDSUI.jar` |
| `nds-hearts.yml` | push to `dev`/`main`, `modules/nds-hearts/**` | build `ndshearts`; on `dev` digest; on `main` publish `NDSHearts.jar` |
| `nds-professions.yml` | push to `dev`/`main`, `modules/nds-professions/**` | build `ndsprofessions`; on `dev` digest; on `main` publish `NDSProfessions.jar` |
| `nds-dimensions.yml` | push to `dev`/`main`, `modules/nds-dimensions/**`, `pom.xml` | build `ndsdimensions`; on `dev` digest; on `main` publish `NDSDimensions.jar` |
| `nds-chestlock.yml` | push to `dev`/`main`, `modules/nds-chestlock/**`, `pom.xml` | build `ndschestlock`; on `dev` digest; on `main` publish `NDSChestsImprovements.jar` |
| `gitops-validate.yml` | PR/push touching `deploy/**`, `.github/**` | render every kustomization and validate Kubernetes YAML with kubeconform |

Notes:

- API workflow tests run `go test ./... -count=1` with real Postgres
  testcontainers before building the image.
- Plugin workflows build the Maven module into a minimal jar image; on `main`
  they also extract and publish the jar as a GitHub release/artifact because the
  live panel server receives jars by manual upload.
- Each workflow has concurrency groups so two builds for the same app/branch do
  not race to rewrite the digest field. The digest commit step rebases/pushes to
  the environment branch; it is not a force-push to production.

## Dev game server deployment

`deploy/apps/dev/nds-minecraft-server/deployment.yaml` runs Paper via the
`itzg/minecraft-server` image with a data PVC and a set of **initContainers**:

- Plugin jars (all 14 split module jars: `NDSConfig`, `NDSStats`, `NDSPets`,
  `NDSNotify`, `NDSGuilds`, `NDSStorage`, `NDSEconomy`, `NDSWorldManagement`,
  `NDSAI`, `NDSUI`, `NDSHearts`, `NDSProfessions`, `NDSDimensions` and
  `NDSChestsImprovements`) are copied from their images into `/data/plugins/*.jar`
  on every pod boot. Legacy `NascerDoSol.jar`/`NDSCommon.jar` are kept disabled
  on the PVC for rollback, and existing player data folders are never removed.
- ConfigMaps inject plugin `config.yml` templates (with `__API_KEY__` replaced
  from the dev API runtime Secret at boot) and paper/addons/DVC configs. The
  `NDSConfig` template lands at `/data/plugins/NDSConfig/config.yml`; legacy
  `/data/plugins/NascerDoSol/config.yml` remains on the PVC and is imported once
  by the plugin only when the new config does not exist yet.
- Pack initContainers copy/merge the GUI skin, Bedrock packs, UI pack mappings,
  balance datapack, world datapack and trim packs into the PVC; the server
  configures CraftEngine/Geyser to serve the merged pack.
- The `dataprep` initContainer handles world reset markers/backups, writes the
  seed, restores stashed datapacks, and cleans duplicate third-party jars.
- The server listens on port `25566` for Java, `26600` for Geyser TCP+UDP and
  `26395` (host) for voice chat.

Because `dev` follows the branch, a push touching a plugin module changes the
image digest, ArgoCD rolls the pod, and the initContainer swaps the jar on the
next boot. A hot-swapped jar during a running dev session is ephemeral by
design: a pod restart returns to the digest-pinned build.

## Production API deployment

`deploy/apps/prd/nds-minecraft-api` is a single-replica Go API Deployment with
readiness/liveness probes on `/healthz`, a ClusterIP Service exposing `8099`
(HTTP) and `9090` (metrics), and an Ingress for the HTTP port. Configuration
comes from environment variables plus a Kubernetes Secret injected at runtime;
no secret value lives in this repository.

The API image pipeline on `main` updates the digest in the prd manifest. ArgoCD
reconciles it without touching the production game server. Schema and seed are
embedded in the binary and applied idempotently on boot.

## Production plugin delivery (outside the cluster)

The live Paper server runs on a third-party game panel. After merging to
`main`, each plugin workflow publishes the jar as a GitHub release artifact:

1. Download the release jar (`gh release download ...` or the GitHub UI).
2. Keep a copy of the previous jar and verify the new one before touching the
   server.
3. Follow the operational rules: a jar is uploaded only with the server offline
   (or through the documented hot-reload flow with an explicit owner order in
   the current conversation). Uploads use the panel's file write endpoint with
   raw bytes (`--data-binary`, `application/octet-stream`) and must be downloaded
   back and compared byte-for-byte (`cmp`/`sha256`).
4. Restart only in an authorized window with zero players (checked through the
   console); failing any step leaves the server stopped and is reported.

For supported jars (the split module jars including `NDSConfig`, `NDSUI`,
gameplay modules, `NDSHearts` and `NDSProfessions`) there is a
documented no-restart path: `tools/ndshot/nds-hotdeploy.sh` builds,
backs up the current jar, verifies by `sha256`/`cmp` inside the server, runs
`/plugman reload`, waits for the ready line and rolls back automatically on
failure. Paper, Geyser, Floodgate, ViaVersion, datapacks and worlds still require
a restart window. See
[Changing without downtime](minecraft/minecraft-hot-reload.md), the
[panel operations runbook](minecraft/minecraft-ops-painel.md) and the
[`nds-hot-reload` skill](../.claude/skills/nds-hot-reload/SKILL.md).

## Bootstrap (one-time, manual)

The cluster bootstrap manifests live under `deploy/bootstrap/`:

- `applications/` contains five hand-declared ArgoCD Applications adopted in
  place. Updating `spec.source` on an existing Application keeps its UID and
  therefore preserves the live PVC, CronJobs and other resources. Never delete
  and recreate an Application that owns the world PVC or backup CronJob.
- `appset.yaml` is the optional ApplicationSet for future production services.
- `minecraft-secret.sh`, `minecraft-dev-secret.sh`, `minecraft-dvc-secret.sh`,
  `minecraft-move-dev.sh` and `minecraft-restore.sh` are operator bootstrap
  scripts; they create cluster Secrets/database roles or perform world
  restores/moves with guards. Run them only during an authorized window and never
  print generated secret values.

## Backups and restore

- `deploy/apps/prd/nds-minecraft-backup-whatsapp` and the dev counterpart run
  scheduled database dump CronJobs (the dev one is suspended). The older
  full-database reasoning and restore instructions are in
  [the daily backup runbook](minecraft/minecraft-backup-diario.md) and
  [pre-v2 snapshot notes](minecraft/minecraft-backup-pre-v2.md).
- A backup only counts when `is_successful: true` and its **start time** is
  before the incident. A zero-byte or truncated dump is a failure.
- World/server backups and plugin data folders on the live panel are separate
  from the database backup; follow the panel runbook before any restore.

## Rollback strategy

| Layer | Rollback |
| --- | --- |
| API image | Revert the digest commit on the environment branch (ArgoCD reconciles the previous digest); schema changes must remain backward-compatible or be handled in the release plan |
| Dev plugin image | Revert the digest commit in the dev server manifest; ArgoCD + initContainer restore the previous jar on next pod boot |
| Production plugin | Restore the kept previous jar (for hot reload the script keeps a local `.nds-hotdeploy/` backup and server `.bak-<date>` copy and auto-restores on failed reload); reload/restart per the documented flow |
| Data / world | Use a validated backup taken before the change; never swap SQLite files without stopping, removing stale `-wal`/`-shm`, checking `PRAGMA integrity_check` and row counts before starting |

## Operational rules

Read [AGENTS.md](../AGENTS.md) before any production action. In short: no
restart/stop without an explicit owner order in the current conversation; plugin
directories, worlds and `.db`/`.json` files are player data; raw-body uploads
must be verified; secrets never go to stdout; no `:latest`; no Paper
`/reload confirm`; and no deploy outside the `dev` → `main` flow.
