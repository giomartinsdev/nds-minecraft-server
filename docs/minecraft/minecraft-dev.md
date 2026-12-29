# Environments, branches and local observability

This document maps the current repository to its Kubernetes environments and
explains the branch/deployment split. The production game server itself runs on
an external game panel; the in-cluster Paper server is the disposable
development clone.

## Branches and namespaces

| Environment | Branch | Namespace | Manifests / workloads |
| --- | --- | --- | --- |
| Development | `dev` | `dev` | `deploy/apps/dev/nds-minecraft-api-dev`, `deploy/apps/dev/nds-minecraft-server` (Paper pod with initContainer-injected plugins/packs), `deploy/apps/dev/nds-minecraft-backup-whatsapp-dev` (suspended backup CronJob) |
| Production | `main` | `prd` | `deploy/apps/prd/nds-minecraft-api`, `deploy/apps/prd/nds-minecraft-backup-whatsapp` |

- All managed resources use the `nds-` prefix (with `nds-minecraft-*` names for
  the API/server/backups).
- The **live server that players join** is outside the cluster on a game panel.
  It is not reconciled by ArgoCD and only changes through the documented jar /
  config / hot-reload procedures.
- The `dev` Paper pod in `deploy/apps/dev/nds-minecraft-server` runs Paper with
  its own PVC (`nds-minecraft-data`), dev API endpoint, injected plugin jars and
  packs. It is intentionally disposable; a pod restart rewrites injected jars
  from their image digests and re-applies pack/config initContainers.
- Production Applications track `main`; dev Applications track `dev`. A push to
  `dev` updates dev workloads; merging `dev` → `main` publishes production API
  digests and plugin release artifacts.

## Dev vs. production state

| Concern | Dev (`dev`) | Production (`prd`) |
| --- | --- | --- |
| API | `nds-minecraft-api-dev` | `nds-minecraft-api` |
| Database | Separate dev database/credentials | Production database |
| Paper server | Disposable pod in-cluster | External game panel |
| Secrets | Dev runtime secret/env | Production runtime secret/env |
| Plugin jars | Injected by digest-pinned images on pod boot | Released artifacts uploaded to the game panel (offline or documented hot reload) |

Secrets are injected at runtime and never live in this repository. Dev
credentials must not open production and vice versa; rotating one side requires
updating both the API environment and the plugin config on the matching game
server (otherwise the plugin gets `401`).

### Disposable dev server notes

- The dev Paper pod listens on port `25566` for Java, `26600` for Geyser
  TCP+UDP, and maps voice chat through its configured host port.
- The pod runs several initContainers that copy jars from digest-pinned plugin
  images, render config templates (replacing the API key placeholder from the dev
  runtime secret), prepare resource/datapacks and run the world/data preparation.
- A jar hot-swapped in a running dev pod is ephemeral: the next pod boot restores
  the digest-pinned build. Use the normal `dev` branch + CI flow when a change
  must survive a restart.
- If the PVC has to be recreated, Paper's entrypoint generates an empty world if
  `world/level.dat` is missing. Keep replicas at `0`, restore the world, verify
  `level.dat`/player data, then return replicas to `1`. See
  [minecraft-restore.md](minecraft-restore.md) for the restore sequence.

## Workflow

```bash
git checkout dev
# ... change code ...
git push origin dev
```

The affected workflow tests, builds the dev image, and commits the new
`@sha256:` digest into the dev manifest. ArgoCD reconciles it in namespace
`dev`. The production game server is unaffected.

When validated, open a PR from `dev` to `main`. Merging builds/publishes
production API images and plugin release artifacts. A production release that
involves live data (for example a poll or timed event) must be planned with
[`minecraft-polls-release.md`](minecraft-polls-release.md) and the operational
rules in [`minecraft-ops-painel.md`](minecraft-ops-painel.md).

## API metrics and logs

Every API request produces a counter, a duration histogram and a structured log
line:

| Signal | Name / shape | What it answers |
| --- | --- | --- |
| Counter | `minecraft_api_http_requests_total{method,route,status}` | Whether the API was called and with what result |
| Histogram | `minecraft_api_http_request_duration_seconds{method,route}` | How slow requests are |
| Log | `msg=request method=... route=... status=... duration_ms=... bytes=...` | What survives a pod restart |

### Port separation

The API Service exposes HTTP on port `8099` and Prometheus metrics on a second
port `9090`. The Ingress publishes only the HTTP port; `/metrics` on `8099`
would expose route/latency data publicly. `METRICS_ADDR=""` disables the metrics
listener.

### Route labels use chi patterns

The middleware uses `chi.RouteContext().RoutePattern()` so `/v1/screens/{id}` is
one series instead of one per screen ID. Register the middleware inside the
router with `router.Use`; wrapping the router from outside leaves the route
pattern empty and collapses metrics to `unmatched`.

### `/healthz`

The kubelet calls `/healthz` every few seconds, so it is excluded from metrics
and request logs.

### What logs omit

Query strings (player UUID and stats parameters) and headers (`X-Api-Key`) are
never logged. A feature test asserts this.

### Dashboards

Prometheus/Grafana dashboards read each environment's metrics by its environment
label/service name. Metrics appear only after a build containing the
instrumentation is deployed; until then targets may show `down`.

## Operations traps

- **ArgoCD directory globs:** generated Application paths need a wildcard (for
  example `deploy/apps/<env>/*` with `exclude`); an unmatched literal path
  produces zero Applications without a controller error.
- **Application/directory names are unique:** two directories with the same
  basename collide in ArgoCD; the repository validation workflow rejects this.
- **Digests are per repository image name:** a digest from the dev image name
  does not exist under the production image name. Copy source, not digest.
- **Digest bumps match the exact image name:** a name that is merely a prefix of
  another image must not be rewritten by a bump script.
- **Opening the world safely:** start Paper only after `world/level.dat` exists
  in the PVC; otherwise the entrypoint may generate a fresh world and still pass
  health checks.
- **Configuration/log scrape changes** may require restarting the observability
  deployment so the new ConfigMap is loaded.
