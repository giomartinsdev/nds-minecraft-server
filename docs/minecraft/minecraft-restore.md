> **Note:** this document was migrated from an earlier operations repository and
> adapted for this repository's current layout (`deploy/`, `modules/`). It
> describes the disposable in-cluster dev Paper server (`deploy/apps/dev/nds-minecraft-server`);
> the live production server runs on an external game panel and follows
> [`minecraft-ops-painel.md`](minecraft-ops-painel.md).

# Bringing the dev Minecraft server up from backup

Single runbook: restore the world into the dev cluster PVC, bring the dev Paper
server up, and verify that the menu plugin can talk to the dev API. Code
references: [`modules/api`](../../modules/api/README.md) and
[`modules/nds-ui`](../../modules/nds-ui) / [`modules/nds-config`](../../modules/nds-config); this page covers the
operation only.

## What comes in a backup, and what that forces

A server backup is the working directory of a Paper server packaged whole:

| in the backup | size | destination |
| --- | --- | --- |
| `world/` | ~4.7 GB | restored |
| `plugins/` | ~127 MB, ~20 jars | restored |
| `server.properties`, `ops.json`, `whitelist.json`, `bukkit.yml`, `spigot.yml`, `purpur.yml` | small | restored |
| `config/` style configs (`.paper/`, map mods, etc.) | small | restored |
| `server.jar`, `versions/`, `libraries/`, `cache/` | ~270 MB | **discarded** |
| `logs/`, `crash-reports/` | 1 MB | **discarded** |
| `neoforge-*.jar` or other loader leftovers | — | **discarded** |

Why the discards matter:

- **`server.jar` + `versions/` + `libraries/`**: the `itzg/minecraft-server`
  image manages Paper (`TYPE=PAPER`, `PAPER_BUILD`). An old restored jar would
  compete for space and could be loaded instead of the pinned build.
- **`logs/` and `crash-reports/`**: logbook, not state. They remain in the
  original archive.
- **other loader jars** (NeoForge, etc.): the server is Paper; stale loader files
  only confuse diagnosis.

Two facts from the original backup still matter:

- **Port rewrite:** the old panel assignment differs from the in-cluster game
  port, so `SERVER_PORT` and `server.properties` must use the manifest's port
  (`25566` for the dev server; Geyser `26600`).
- **`online-mode` and whitelist:** restoring an old config may carry the old
  access model. Deciding whether to keep it is a separate, explicit decision; do
  not silently expose a server. See the plugin whitelist notes in
  [`minecraft-ops-painel.md`](minecraft-ops-painel.md).

### Corrupted jars in an old backup

An old server's `latest.log` may show `zip END header not found` for third-party
jars. Paper logs an ERROR and continues; the plugin simply does not load. Move
such files to `plugins/.quarantine/` during restore, list them, and re-download
the correct versions after the server is up.

## Order, and why it is not negotiable

```text
1. set replicas: 0 in deploy/apps/dev/nds-minecraft-server/deployment.yaml   (ArgoCD creates PVC/Service/ConfigMap)
2. prepare the runtime secret / API key for the dev API and plugin
3. deploy/bootstrap/minecraft-restore.sh <backup>          (writes to the resting PVC)
4. set replicas: 1 and commit/push                          (ArgoCD brings the game up)
5. check: logs, /ndsa teste, connectivity from outside the pod
```

Check the header of `deploy/bootstrap/minecraft-restore.sh` before running it:
its arguments and target deployment name are operator-facing and may differ
from the current manifest names.

Step 1 before 3 because the PVC must exist. Step 3 before 4 because the itzg
entrypoint **generates a new world** when it finds `/data/world` without
`level.dat` — starting before the restore writes a new world over what you meant
to restore. Keep `replicas: 0` committed until the restore is verified;
ArgoCD's `selfHeal` would otherwise scale it back up.

## 1. Manifests

Edit `deploy/apps/dev/nds-minecraft-server/deployment.yaml` with `replicas: 0`,
commit on a branch and merge through the normal flow. Confirm that ArgoCD saw
the change before restoring:

```bash
kubectl get app nds-minecraft-server-dev -n argocd
kubectl -n dev get deploy nds-minecraft-server
kubectl -n dev get pvc nds-minecraft-data
```

## 2. Runtime secret and database role

Use the documented bootstrap script in `deploy/bootstrap/` for the target
environment (run it from a trusted operator shell with restricted permissions).
It creates/updates the database role and the runtime secret values. Follow the
public repository rule: read secrets from files, never print values to stdout,
and never commit generated manifests/secrets. Keep the API key shared between the
API deployment and the plugin config template; `minecraft-restore.sh`/the dev
bootstrap update the plugin config on pod boot with the current value.

Rotating a key invalidates the old one: update both the API and the matching game
server configuration in the same authorized operation.

## 3. Restore

Deploy a backup archive into the resting PVC using the bootstrap restore helper
(or the equivalent documented procedure):

```bash
# Example shape; check the script header for current arguments/flags
deploy/bootstrap/minecraft-restore.sh <backup.tar.gz>
```

The restore must:

1. refuse if the deployment is not at `replicas: 0`;
2. wait for the PVC (`nds-minecraft-data`) to be `Bound`;
3. run an ephemeral pod with the PVC mounted (same image, `sleep infinity`);
4. refuse if `/data` is not empty (without `--force`); verify the tar contains
   `world/level.dat` **before** writing anything;
5. extract via `kubectl exec -i` into a temporary directory on the same
   filesystem, so a dropped connection leaves `/data` empty rather than a
   half-world;
6. clean up: remove `world/session.lock`, enforce the manifest's `server-port`
   (`25566`), quarantine corrupted jars under `plugins/.quarantine/`, set volume
   ownership for the entrypoint user (uid `1000`) without recursively rechowning
   gigabytes twice;
7. atomically `mv` the temporary content into `/data` and delete the ephemeral
   pod.

Re-running after a failure: use `--force` only after confirming the content check
passed before any partial write. Replacing a running world is not a restore:
stop the game and back up the current world/data first; the script does not do
that for you. The original archive is never modified.

## 4. Starting

Change `replicas: 0` → `1` in
`deploy/apps/dev/nds-minecraft-server/deployment.yaml`, commit and push. Watch:

```bash
kubectl -n dev logs -f deploy/nds-minecraft-server -c minecraft
```

Look for `Paper ...`, `Loading server properties`, `Starting Minecraft server`
and `Done (...)! For help, type help`. The first boot also downloads Paper and
libraries, so it takes a few minutes.

The plugin initContainers run before that and copy jars from their digest-pinned
images into `/data/plugins/`. If they fail, check image pull secrets and init
logs — the pod will not reach the game container.

## 5. Checks, from cheapest to most expensive

```bash
# API up and seeing the database?
kubectl -n dev get pods -l app.kubernetes.io/name=nds-minecraft-api-dev
kubectl -n dev exec deploy/nds-minecraft-api-dev -- \
  wget -qO- http://localhost:8099/healthz

# plugin loaded and can talk to the API?
kubectl -n dev exec deploy/nds-minecraft-server -c minecraft -- \
  rcon-cli "ndsa teste"

# from outside the pod (hostPort punches through): game and Bedrock ports
nc -vz <dev-server-host> 25566
nc -vz <dev-server-host> 26600
```

`/ndsa teste` is the key check: it asks the API for the menu without a player,
builds the inventory and logs slot by slot. If the API is up and the key
matches, `OK: main (27 slots, 27 itens, 0 vazios)` appears. Otherwise:

| Symptom | Likely cause |
| --- | --- |
| `menu está indisponível` (menu unavailable) | API down or wrong `api-url` in config |
| `401` in logs | API key mismatch between API and plugin config |
| `slot` with `BARRIER` | database material not present in this game version |
| empty menu | seed did not run: check API logs |

## Changing the menu day to day

None of the restore machinery is needed to change game content. The menu is
data in Postgres; update the API seed/domain or use the admin panel rather than
editing the database by hand in production. For an authorized dev query, use
`kubectl -n dev exec -it deploy/<postgres-deploy> -- psql ...` with credentials
read from a file/secret, never hard-coded in shell history. Menu changes apply
on the next screen open/click with no restart and no new jar.

## Stuck container journal

When a chest/shelf save fails or is refused (`409`), the plugin writes the
snapshot to `plugins/NascerDoSol/pending_storage/<uuid>[-shelf].json` and locks
**that** container until replay succeeds.

Player command:

```text
/nds refresh_chest    # virtual chest
/nds refresh_shelf    # sale shelf
```

It **replays first** (preserving changes) and only discards when the API proves
the snapshot is from an old session (409 with different content) or the file
does not parse. A network failure does not discard anything: the journal and
lock remain and the player can retry.

### Why the command is safe

Two open windows of the same container (for example via the menu and backpack)
could race: both loaded the same optimistic version and the second write was
refused. The plugin now refuses a second open while the container is already
open (`O seu baú já está aberto. Feche-o antes de abrir de novo.`). Chest and
shelf are separate containers; one player never blocks another. With no race, a
pending snapshot is either the newest state (save failed on the network) or a
save that already arrived (response lost) — both resolved by replay.

Staff commands for unreadable journals, lock-without-file or pre-guard
snapshots:

```bash
kubectl -n dev exec deploy/nds-minecraft-server -c minecraft -- \
  rcon-cli "ndsa pendentes"                 # list player/version/age
kubectl -n dev exec deploy/nds-minecraft-server -c minecraft -- \
  rcon-cli "ndsa destravar <player>"       # only SHOWS what will be lost
kubectl -n dev exec deploy/nds-minecraft-server -c minecraft -- \
  rcon-cli "ndsa destravar <player> bau confirmar"
```

`destravar` discards the snapshot: that session's changes are lost and the
container returns to the last good save. Prefer `/nds refresh_chest` first.

Locks are per `(player, container)` and in memory; a restart clears `locked` and
the journal is retried on next open. `pendentes` marks `ILEGÍVEL` when the file
does not parse; then only discarding is possible.
