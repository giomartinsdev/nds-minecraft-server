> **Note (2026-12):** this document came from `gio-random-projects` along with
> the Minecraft stack. Paths were rewritten for this repository's layout
> (`deploy/`, `modules/`); passages recounting old incidents may still use the
> names from back then.

# The cluster map, in three environments

This document describes where each thing lives after the environment split. It
replaces the previous version, which said "dev is the API and the database, and
the game stays in production" — the game moved.

## The namespaces

```
persistence/          production state: Postgres, MinIO, Redis, RabbitMQ, MySQL
applications/         what consumes that state: production APIs and SPAs
persistence-dev/      dev state: postgres-dev (2Gi, no backup)
applications-dev/     the dev game and API
```

`persistence_dev` with an underscore **does not exist and cannot exist**: a
Kubernetes namespace is an RFC 1123 label (lowercase, digits, and `-`). The
hyphen is what the API accepts.

## Where each thing is

| Piece | Namespace | Host / address | Branch that applies it |
|---|---|---|---|
| Game server (Paper 26.3) | `applications-dev` | `mc.giomartins.dev:25566` | `main` |
| Production API | `applications` | `minecraft-api.giomartins.dev` | `main` |
| Dev API | `applications-dev` | `minecraft-api-dev.giomartins.dev` | `dev` |
| Production database | `persistence` | `postgres:5432/minecraft` | `main` |
| Dev database | `persistence-dev` | `postgres-dev:5432/minecraft_dev` | `main` |

## The rule that separates dev from production: the branch, not the namespace

The namespace name is misleading. What decides whether a push drops players is
**which ApplicationSet applies the directory**:

```
deploy/apps/applications-dev/minecraft-nds-dev   ← main   (game server)
deploy/apps/applications-dev/minecraft-api-dev   ← dev    (code under test)
deploy/apps/persistence-dev/postgres-dev         ← main   (infrastructure)
```

`minecraft-nds-dev` lives in a namespace called "dev" because the dev
environment needed the complete pair in one place. It has been the only game
server since 2026-11-30, when the old `minecraft-live` (deploy `minecraft`,
`replicas: 0` since 11/nov) was removed along with the `minecraft-data` PVC. A
backup of the PVC (818M) was taken beforehand: `~/minecraft-live-final-20261130.tar.gz`
on the host.

`minecraft-api-dev` follows the `dev` branch. It is the only directory that
changes without review, and the only one whose pod can restart at any time.

If the game followed `dev`, every work push would restart the players' server —
exactly the problem this environment exists to solve.

## Why the dev database is a separate server

The first version put `minecraft_dev` **inside** `persistence/postgres`. It
worked, but dev and prod shared the process, `shared_buffers`, and `pg_hba`: a
load test or a `DROP DATABASE` on the wrong database reached the players.

`persistence-dev/postgres-dev` has its own process, PVC, and password. What stays
the same is the image (same digest) — if dev ran a different Postgres, a version
bug would show up in production and not here.

Two decisions inside it:

- **The API role is not `POSTGRES_USER`.** `initdb` creates `POSTGRES_USER` as
  SUPERUSER by definition. The API connects as `minecraft_api`: only `LOGIN`,
  `NOSUPERUSER`, `NOCREATEDB`, `NOCREATEROLE`. Creating a table comes from
  `GRANT`, not from being powerful.
- **`ALTER SCHEMA public OWNER`** is required on Postgres 15+. Since 15, the
  `public` schema is no longer writable by `PUBLIC`, and owning the database does
  not grant the schema. Without that line the API boots, tries to migrate, and
  fails with `permission denied for schema public` — which looks like the
  network.

## The world moved PVC

The test server runs the world restored from the production backup. `level.dat` is
the same; the PVC is `minecraft-test-data` (name kept from the old directory — it
is the PVC that has the 8Gi of data, renaming a PVC is deleting and recreating).

### The trap the copy had to avoid

The itzg entrypoint, upon finding `/data/world` without `level.dat`, **generates a
new world** — which answers `mc-health`, comes up `1/1 Running`, and passes all
healthchecks. The real world would be silently replaced by an empty one. So:

1. `replicas: 0` on both sides during the copy
2. copy with the pod stopped, checked by size and `playerdata` count
3. only then `replicas: 1`

`deploy/bootstrap/minecraft-move-dev.sh` does steps 1–2 and refuses to run if
there is a `Running` pod or if the destination is not empty.

## The dev API serves the test server

`minecraft-nds-dev`'s `configmap-nascerdosol.yaml` points to the **dev** API
(`minecraft-api-dev.applications-dev.svc.cluster.local`), because this pod's
NDSHearts already writes to the dev Postgres. Pointing to the production API
would make the test write to the players' database.

## Keys

| | Production | Dev |
|---|---|---|
| API | `API_KEY` in `applications/minecraft-api` | `API_KEY` in `applications-dev/minecraft-api-dev` |

The dev key does not open production, and the production key does not open dev —
tested with `curl` in all four combinations. Rotating the dev one:

```bash
sudo /usr/local/sbin/minecraft-dev-secret.sh
```

This regenerates the `API_KEY` and the `minecraft_api` role password, preserving
the database. The test Paper needs to be updated along with it, otherwise it gets
`401`.

## Workflow

```bash
git checkout dev
# ... change the code ...
git push origin dev
```

The `minecraft-api dev` workflow tests, builds `minecraft-api-dev`, and commits
the digest to the branch itself. ArgoCD applies it in `applications-dev`. Nothing
touches the game server, which follows `main`.

Like it? PR from `dev` to `main`. The merge is what builds the production image
— and the merge that touches `minecraft-nds-dev` restarts the server.

When the release involves data that exists in production (the mayor election, for
example), the order of steps matters more than the merge:
[`minecraft-polls-release.md`](minecraft-polls-release.md).

## Metrics and logs: who is calling the API

The API recorded nothing until 2026-11-12. A menu that failed to open left only
the absence of a response as its trace — no status, no route, no duration, no
player. "Are they calling the API?" was unanswerable, and the pod kept `1/1
Running` the whole time.

Today every request becomes **a counter** and **a log line**:

| | Name | What it answers |
|---|---|---|
| Counter | `minecraft_api_http_requests_total{method,route,status}` | *whether* they called, and *with what result* |
| Histogram | `minecraft_api_http_request_duration_seconds{method,route}` | *how slow* |
| Log | `msg=request method=… route=… status=… duration_ms=… bytes=…` | what survives a pod restart |

The counter goes back to zero when the pod restarts; the log line does not. That
is why both: the panel shows now, Loki shows yesterday.

### Port 9090, and why not 8099

The Ingress publishes `path: /` for `minecraft-api.giomartins.dev`. A `/metrics`
on 8099 would be **on the internet**, publishing request counts, route names,
and latency to any scanner that found the host.

9090 is a second port on the Service, pure ClusterIP: the Ingress never points
to it and only Prometheus reaches it, by the Service name inside the cluster.
`METRICS_ADDR=""` turns off the listener.

### The route label is chi's pattern, not the path

`/v1/screens/main` and `/v1/screens/elections` are the same route. Labeling by
the raw path would create one series per screen id and per sale id —
cardinality that grows with the game, in the one database where cardinality
cannot be bought back. `chi.RouteContext().RoutePattern()` gives
`/v1/screens/{id}`.

The middleware is registered with `router.Use`, **inside** the router. Wrapped
from outside, the request context is the original one, `RoutePattern()` comes
back empty, and every series goes out as `unmatched` — a panel that looks like it
works and shows nothing.

### `/healthz` does not count and does not log

The kubelet calls every 15s, forever. If counted, it would be the busiest route
on the panel and would flatten the scale of the ones that matter.

### What the log does NOT store

The query string carries the player UUID and the `st_*` stats; the header carries
the `X-Api-Key`. Neither reaches the log — one is personal data, the other is a
leaked key. There is a test scenario asserting exactly that.

### Where to see it

Grafana → **Minecraft** folder: `Minecraft — Produção` and `Minecraft — Dev`. Each
one reads only its `env`, with the first three panel rows identical (traffic,
status, latency) and the rest specific to the environment.

The panels only get data after the image with the instrumentation is published:
the Service already exposes 9090, so until the new digest arrives the target is
`down` in `up{job="minecraft-api-dev"}` — visible, not silent.

**`prometheus-config` and `grafana-provisioning` have fixed names.** Editing the
ConfigMap does not recreate the pod, so changing a scrape job or provider
requires `kubectl -n observability rollout restart deploy/prometheus` (or
`deploy/grafana`). Without that ArgoCD stays green and the cluster keeps the old
config.

## Traps

**ArgoCD's directory generator matches globs.** A `path:` entry without a
wildcard produces no Application at all, and the controller logs `generated 0
applications` **without an error**. That is how the dev API ended up without a pod
for 20 minutes during this migration. Use `deploy/apps/<ns>/*` with `exclude`.

**The directory name is the Application name.** Two directories with the same
basename would collide in ArgoCD (`valida-layout.sh` forbids it). That is why the
test server is called `minecraft-nds-dev` and not `minecraft`.

**The production appset's `exclude` is by path**, not by namespace: only
`applications-dev/minecraft-api-dev` is excluded. `minecraft-nds-dev` and
`persistence-dev` continue to be applied by `main`.

**A digest is per repository.** `minecraft-api-dev@sha256:<digest of
minecraft-api>` does not exist in the registry. What is copied between
environments is the code, not the digest.

**`bump-digest.sh` matches the exact name.** A name that merely starts with
`minecraft-api` would be rewritten by the production build.

**If the game's PVC is recreated**, `replicas` has to go back to `0` before the
first boot. Otherwise itzg generates an empty world and passes all tests.
