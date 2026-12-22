> **Note (2026-12):** this document came from `gio-random-projects` along with
> the Minecraft stack. Paths were rewritten for this repository's layout
> (`deploy/`, `modules/`); passages recounting old incidents may still use the
> names from back then.

# Bringing the Minecraft server up from backup

Single runbook: restore the world, bring the server up in the cluster, and leave
the menu plugin working. What is code is in
[`modules/api`](../modules/api/README.md) and
[`modules/plugin`](../modules/plugin/README.md); here is only the operation.

## What came in the backup, and what that forces

The backup is the working directory of the server that ran on a third-party
provider (Pterodactyl), packaged whole:

| in the backup | size | destination |
|---|---|---|
| `world/` | ~4.7 GB | restored |
| `plugins/` | ~127 MB, ~20 jars | restored |
| `server.properties`, `ops.json`, `whitelist.json`, `bukkit.yml`, `spigot.yml`, `purpur.yml` | small | restored |
| `copyTo/`-style configs (`config/`, `.paper/`, `journeymap/`) | small | restored |
| `server.jar`, `versions/`, `libraries/`, `cache/` | ~270 MB | **discarded** |
| `logs/`, `crash-reports/` | 1 MB | **discarded** |
| `neoforge-*.jar` | — | **discarded** |

Three discards deserve a why, because nobody guesses them:

- **`server.jar` + `versions/` + `libraries/`**: the `itzg/minecraft-server` image
  manages Paper (`TYPE=PAPER`, `PAPER_BUILD`). An old restored jar would compete
  for space and could be loaded instead of the build the manifest pins.
- **`logs/` and `crash-reports/`**: logbook, not state. They stay in the original
  archive.
- **`neoforge-*`**: leftover from an attempt to run NeoForge that did not pan
  out. The server that generated the backup is Paper (`logs/latest.log`:
  `Paper 26.3-244-main`).

Two facts from the backup that change configuration:

- **port 26179** (assigned by the provider). Players hit
  `mc.giomartins.dev:25565`, and the pod's `hostPort` is 25565 — the
  `SERVER_PORT` env and the restore rewrite `server-port`.
- **`online-mode=false` and whitelist off**. Restoring like that leaves the server
  open to anyone with the address. It is the inherited state; closing it is a
  separate decision (see "Whitelist" in the plugin README).

### Two plugins from the backup are corrupted

The old server's own `logs/latest.log` shows `zip END header not found` for at
least two jars (`InteractiveChat…` and `_1.13_-_26.3__SoloSleep.jar`). Paper logs
an ERROR and moves on — the plugin simply does not exist in `/plugins`, and the
symptom ("the item in chat stopped") does not point to the jar. The restore moves
those files to `plugins/.quarantine/` and says which ones they are; download the
right version again after the server is up.

## Order, and why it is not negotiable

```
1. commit the manifest with replicas: 0        (ArgoCD creates PVC/Service/ConfigMap)
2. minecraft-secret.sh                        (Secrets: API + server)
3. minecraft-restore.sh <backup>              (writes to the resting PVC)
4. commit with replicas: 1                     (ArgoCD brings the game up)
5. check: log, /ndsa teste, nc from outside
```

Step 1 before 3 because the PVC needs to exist. Step 3 before 4 because the itzg
entrypoint **generates a new world** when it finds `/data/world` empty — starting
before the restore writes a world over what you were going to restore, and
`replicas: 1` in the manifest is the only thing that holds it back (ArgoCD's
`selfHeal` undoes a `kubectl scale`).

## 1. Manifests

```bash
git checkout -b minecraft-backup
# deployment.yaml already comes with replicas: 0
git add deploy/apps/applications/minecraft k8s/LAYOUT.yaml && git commit -m "minecraft: Paper 26.3 server + menus plugin"
git push -u origin minecraft-backup
```

After the merge, confirm that ArgoCD saw it (the disk `ls` proves nothing — trap
9 in `k8s/README.md`):

```bash
kubectl get app minecraft-api -n argocd
kubectl get app minecraft -n argocd
kubectl -n applications get pvc minecraft-data
```

## 2. Secrets

```bash
sudo install -m 700 deploy/bootstrap/minecraft-secret.sh /usr/local/sbin/
sudo minecraft-secret.sh
```

Creates the `minecraft` role/database in the `persistence` Postgres, and the two
Secrets. `API_KEY` and `MC_API_KEY` are the **same value** because both sides
share one secret; `RCON_PASSWORD` is only for the game pod.

Rotating is running it again: the old key dies. The plugin's `config.yml` is
rewritten on pod boot with the current value, so the restart solves both sides.

## 3. Restore

```bash
cd k8s/bootstrap
./minecraft-restore.sh ~/Downloads/27afca6d-....tar.gz
```

The script:

1. refuses if `deploy/minecraft` is not at `replicas: 0`;
2. waits for the `minecraft-data` PVC to become `Bound`;
3. creates an ephemeral pod with the PVC mounted (itzg image, `sleep infinity`);
4. refuses if `/data` is not empty (without `--force`) and checks that the tar has
   `world/level.dat` **before** writing anything;
5. extracts via `kubectl exec -i`, with no intermediate copy, to
   `/data/.restore-tmp` — a network drop leaves `/data` empty, not a half-world;
6. fixes things: removes `world/session.lock`, forces `server-port=25565`, moves
   corrupted jars to `plugins/.quarantine/`, and gives the volume to uid `1000`
   (the entrypoint's `chown -R` over 4.7 GB would delay the first boot by
   minutes);
7. moves to `/data` with `mv` (rename on the same filesystem, no recopy) and
   deletes the pod.

Running it again after a failure: `--force` (the content check already passed
before any write). Replacing a world that **is running**: stop the game and back
up the current one first — the script says so and does not do it for you.

The original archive is not touched at any step.

## 4. Starting

Starting is one line — edit `replicas: 0` → `1` in
`deploy/apps/applications/minecraft/deployment.yaml` and commit. Follow along:

```bash
kubectl -n applications logs -f deploy/minecraft -c minecraft
```

Look for: `Paper 26.3-248`, `Loading server properties`, `Starting Minecraft
server`, `Done (XX.XXXs)! For help, type help`. The first boot also downloads
Paper and the libraries, so it takes a few minutes.

The `plugin` initContainer appears before that: `plugin ready: NNNNN bytes
(digest da imagem)`. It copies the jar from inside the `nascerdosol` image — if
it fails, the message is `ImagePullBackOff` (missing `registry-credentials`) or
the `cp`, never a download. The pod does not even come up.

## 5. Checking, from cheapest to most expensive

```bash
# is the API up and can it see the database?
kubectl -n applications get pods -l app.kubernetes.io/name=minecraft-api
kubectl -n applications exec deploy/minecraft-api -- \
  wget -qO- http://localhost:8099/healthz     # or: kubectl port-forward

# did the plugin load and can it talk to it?
kubectl -n applications exec deploy/minecraft -c minecraft -- rcon-cli "ndsa teste"

# does the game answer from OUTSIDE (hostPort punches through the firewall; testing from the host proves nothing)
nc -vz mc.giomartins.dev 25565

# Bedrock (Geyser) and voice, if you are going to use them
nc -vz mc.giomartins.dev 26600
```

`/ndsa teste` is the test that matters for this project: it asks the API for the
menu (without a player), builds the inventory, and logs slot by slot. If the API
is up and the key matches, `OK: main (27 slots, 27 itens, 0 vazios)` appears. If
not:

| symptom | likely cause |
|---|---|
| `menu está indisponível` | API down, or wrong `api-url` in the ConfigMap |
| `401` in the logs | `MC_API_KEY` ≠ `API_KEY` (run `minecraft-secret.sh` and restart both) |
| `slot` with `BARRIER` | database material that does not exist in this version of the game |
| empty menu | seed did not run: `kubectl logs deploy/minecraft-api` |

## Changing the menu (day to day)

None of the above is needed again to change what appears in the game. The menu
is data:

```bash
kubectl -n applications exec -it deploy/postgres -- psql -U minecraft -d minecraft
```

- item text/lore: `UPDATE screen_items SET name = '&aNovo' WHERE key = '…'`
- new poll, new screen: `INSERT` (see `modules/api/README.md`)
- poll option order: derived from the vote count, not edited (with the count
  hidden, it is insertion order)

It applies on the next click of any player, with no restart and no new jar.

## Stuck container

When the chest save fails or is refused (409), the plugin writes the snapshot to
`plugins/NascerDoSol/pending_storage/<uuid>[-shelf].json` and locks **that**
container until the replay passes.

The player's path is the command, without an admin:

```text
/nds refresh_chest    # virtual chest
/nds refresh_shelf    # sale shelf
```

It **replays first** — that is what preserves the changes — and only discards
when the API proves the snapshot is from an old session (409 with different
content) or when the file does not parse. A network failure discards nothing:
the journal and the lock remain, and the player can try again.

### Why the command can be trusted

Two windows of the same container were the cause of the conflicts (chest via the
menu and via the backpack, for example): both loaded the same version and the
second write was refused. The plugin now **refuses the second open** while the
container is already open (`O seu baú já está aberto. Feche-o antes de abrir de novo.`),
with the same lock scope: chest and shelf are different containers, and one
player never blocks another. With no race, the snapshot can only be the newest
state (the save failed on the network) or a save that already arrived (the
response is what got lost) — the two cases the replay resolves.

The staff path still exists for what is left (unreadable journal, lock without a
file, snapshot from before the guard):

```bash
kubectl -n applications-dev exec deploy/minecraft -c minecraft -- \
  rcon-cli "ndsa pendentes"                 # all of them, with player, version, and age
kubectl -n applications-dev exec deploy/minecraft -c minecraft -- \
  rcon-cli "ndsa destravar TaldoJovis"      # only SHOWS what will be lost
kubectl -n applications-dev exec deploy/minecraft -c minecraft -- \
  rcon-cli "ndsa destravar TaldoJovis bau confirmar"
```

`destravar` discards the snapshot: the changes from that session are lost and the
container goes back to the last good save. Prefer `/nds refresh_chest`: it tries
to apply before discarding.

The lock is per `(player, container)`: a locked chest does **not** lock the
shelf. The lock is also in memory — a restart clears `locked` and the journal is
retried on the next open, so "locked" is not permanent by itself.

`pendentes` marks `ILEGÍVEL` when the file does not parse: then there is no
recoverable snapshot, only discarding.
