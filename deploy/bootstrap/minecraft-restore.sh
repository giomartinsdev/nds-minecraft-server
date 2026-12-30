#!/bin/bash
# minecraft-restore.sh — restores a Paper server backup to the cluster PVC.
#
# ## Why it exists
#
# The third-party provider server (Pterodactyl) shut down and the backup came as a
# `.tar.gz` of the entire working directory: ~4.7 GB world, ~20 plugins,
# `server.properties`, `logs/`, and the Paper jar. This script moves that tar
# into the `minecraft-data` PVC without going through Docker, without `scp` to the host and
# without mounting a PV path by hand.
#
# ## Why an ephemeral pod, and not extracting on the host
#
# The PVC is `local-path`, so the PV path exists on the host and it would be possible to copy
# with `cp`. But the path contains the PVC uid (changes on every recreation), and whoever
# runs this may not be on the host — the backup is on the operator's machine. A
# pod with the PVC mounted solves both: `kubectl` talks to the cluster from
# anywhere, and the pod sees the volume at the right mount point.
#
# The tar is streamed through `kubectl exec -i`: 3 GB pass through the same SSH tunnel that
# the operator already uses. There is no intermediate copy anywhere.
#
# ## Why it extracts to `.restore-tmp` before moving
#
# A network drop in the middle of the stream would leave `/data` half-done — and the next
# boot would read a truncated world as if it were the world. Extracting into a separate
# directory: (1) a failure leaves `/data` still empty and the script can be
# run again; (2) the final `mv` is a rename within the same filesystem, without
# copying 4.7 GB.
#
# ## What is NOT restored, and why
#
#   server.jar, server.jar.old, versions/, libraries/, cache/
#       Paper is managed by the image (`TYPE=PAPER`, `PAPER_BUILD`), which
#       downloads and cleans its own libraries. An old restored jar would only
#       compete for space with what the entrypoint is going to install.
#   logs/, crash-reports/
#       Logbook of the old server, not state. It stays in the original backup
#       if anyone needs it.
#   neoforge-*.jar, neoforge-*.log
#       Leftover from an attempt to run NeoForge that never worked out: the server
#       that produced the backup is Paper 26.3 (`logs/latest.log`). The installer is
#       hundreds of MB of nothing.
#
# ## What it fixes along the way
#
#   - `world/session.lock` (session lock from the old process)
#   - `server-port` to 25565 (the provider used 26179, players' DNS did not)
#   - corrupted plugin jars, moved to `plugins/.quarantine/`
#   - file ownership to 1000:1000 (the `minecraft` uid in the image), so
#     boot does not spend minutes on `chown -R` of 4.7 GB
#
# ## Usage
#
#   ./minecraft-restore.sh ~/Downloads/backup.tar.gz
#   ./minecraft-restore.sh backup.tar.gz --sha256 <tar sha>
#   ./minecraft-restore.sh backup.tar.gz --now     # scales to 1 at the end
#   ./minecraft-restore.sh backup.tar.gz --sandbox # restores into minecraft-nds-dev
#
# `--sandbox` is the production clone for plugin testing: PVC `minecraft-test-data`
# (the PVC kept the old name — it has data inside, renaming the PVC means recreating it),
# pod `minecraft-nds-dev` and namespace `applications-dev`. It uses the DEV API for
# `/nds`, so nothing tested there touches the players' database — it is the
# same backup, with a disposable destination.
#
# `--now` is for checking right away. The `replicas: 1` that COMMANDS is the git one: with
# `replicas: 0` in the manifest, ArgoCD's `selfHeal` puts it back to 0 within minutes,
# and the server goes down. Commit first (see the script output).
#
# Idempotent for safety, not convenience: with `/data` already populated it
# refuses, unless `--force`, which wipes the volume first. In a 4.7 GB world
# "restoring on top" is how data gets lost.
set -euo pipefail

# The names depend on the TARGET, so they come after parsing flags. The defaults
# are the production server (PVC `minecraft-data`, namespace `applications`).
NS=applications
PVC=minecraft-data
POD=minecraft-restore
DEPLOY=minecraft
SANDBOX=0

TAR=""
SHA=""
FORCE=0
NOW=0

while [ $# -gt 0 ]; do
  case "$1" in
    --sha256) SHA="${2:?--sha256 requires a value}"; shift 2 ;;
    --force)  FORCE=1; shift ;;
    --now)    NOW=1; shift ;;
    --sandbox) SANDBOX=1; shift ;;
    -h|--help) sed -n '2,72p' "$0"; exit 0 ;;
    -*) echo "unknown option: $1" >&2; exit 2 ;;
    *)  TAR="$1"; shift ;;
  esac
done

if [ "$SANDBOX" = "1" ]; then
  NS=applications-dev
  PVC=minecraft-test-data
  POD=minecraft-test-restore
  DEPLOY=minecraft-nds-dev
fi

[ -n "$TAR" ] || { echo "usage: $0 <backup.tar.gz> [--sha256 <sha>] [--force] [--now] [--sandbox]" >&2; exit 2; }
[ -f "$TAR" ] || { echo "error: $TAR does not exist" >&2; exit 1; }

log() { echo "[$(date +%H:%M:%S)] $*"; }

# `kubectl` by default (the runbook runs from the operator's machine, with kubeconfig).
# On the VPS the right binary is `sudo k3s kubectl` — which is what the rest of
# `deploy/bootstrap/` uses, because there is no user kubeconfig there:
#
#   KUBECTL="sudo k3s kubectl" ./minecraft-restore.sh backup.tar.gz
#
# Array, not string: `"$KUBECTL"` expands to ONE argv, so
# `KUBECTL="sudo k3s kubectl"` looked for an executable with that name
# ("sudo k3s kubectl: command not found") and the script died in the pre-check.
# Measured on the VPS. `${KUBECTL[@]}` without quotes would word-split, which here
# would work by accident and break on a path with spaces.
read -r -a KUBECTL <<< "${KUBECTL:-kubectl}"

# ---------------------------------------------------------------------------
# Every cluster call goes through `kube`, never through "${KUBECTL[@]}" directly.
#
# ## The accident this wrapper exists to prevent
#
# With a remote KUBECTL (`ssh host sudo k3s kubectl`), `ssh` does not pass an argv
# to the other side: it JOINS the argv with spaces and hands that string to the
# remote shell, which re-splits it from scratch. An argument with a space, glob or quotes
# arrives mangled. The case measured on 2026-11-30:
#
#   kube exec $POD -- bash -c 'shopt -s dotglob; rm -rf /data/*'
#
# the remote shell received `... exec pod -- bash -c shopt -s dotglob; rm -rf /data/*`
# and ran `rm -rf /data/*` as a SEPARATE command, on the HOST, with the glob
# expanded against the VPS's `/data` — not the PVC's `/data`. It only did not
# erase anything because the host files belonged to another uid (`opc`). A different
# owner and the restore would have destroyed host production data.
#
# `printf %q` puts each argument in the form the remote shell reads back
# whole: `bash -c '...'` becomes `bash -c shopt\ -s\ dotglob\;\ rm\ -rf\ /data/\*`
# and arrives as ONE argv in the pod.
kube() {
  if [ "${KUBECTL[0]:-}" != "ssh" ]; then
    "${KUBECTL[@]}" "$@"
    return
  fi
  # ssh [options] <host> <command...>: options go intact as local argv,
  # the rest is the remote command, which must be ONE string.
  local -a ssh_opts=()
  local i=1
  while [ "$i" -lt "${#KUBECTL[@]}" ] && [ "${KUBECTL[$i]:0:1}" = "-" ]; do
    ssh_opts+=("${KUBECTL[$i]}")
    i=$((i + 1))
  done
  local host="${KUBECTL[$i]}"
  i=$((i + 1))
  local cmd="" a
  for a in "${KUBECTL[@]:$i}" "$@"; do
    cmd+="$(printf '%q' "$a") "
  done
  ssh ${ssh_opts[@]+"${ssh_opts[@]}"} "$host" "$cmd"
}


# ---------------------------------------------------------------- pre-checks

log "checking the cluster"
kube get ns "$NS" >/dev/null || { echo "error: ${KUBECTL[*]} cannot reach the cluster" >&2; exit 1; }

if kube -n "$NS" get deploy "$DEPLOY" >/dev/null 2>&1; then
  REPLICAS=$(kube -n "$NS" get deploy "$DEPLOY" -o jsonpath='{.spec.replicas}')
  if [ "${REPLICAS:-0}" != "0" ]; then
    cat >&2 <<EOF
error: deploy/$DEPLOY has replicas=$REPLICAS.

The game must not be running while the volume is written: it would have the world
open, and the restore would swap files underneath it. Set 0 in the manifest
(\`deploy/apps/applications/minecraft/deployment.yaml\`), let ArgoCD reconcile
and run again:

  kubectl -n $NS rollout status deploy/$DEPLOY
  kubectl -n $NS get pods -l app.kubernetes.io/name=$DEPLOY
EOF
    exit 1
  fi
else
  log "warning: deploy/$DEPLOY does not exist yet; the PVC must exist"
fi

# The PVC exists, but does **not** need to be `Bound` yet: the cluster StorageClass
# (`local-path`) is `WaitForFirstConsumer`, so binding only happens
# when a pod requests the volume — and the pod that requests it is exactly the one this script
# creates below. Waiting for `Bound` here hangs forever on a new PVC.
#
# What can be required now is that the PVC exists (ArgoCD already applied the
# manifest). `Bound` is expected later, with the restore pod already up.
kube -n "$NS" get pvc "$PVC" >/dev/null 2>&1 \
  || { echo "error: PVC $PVC does not exist. Apply the manifest first (ArgoCD or kubectl apply -k)." >&2; exit 1; }
log "PVC $PVC exists"

log "checking that no pod is using the volume"
kube -n "$NS" delete pod "$POD" --ignore-not-found --wait=true >/dev/null 2>&1 || true

if [ -n "$SHA" ]; then
  log "checking the local file sha256"
  ACTUAL=$(shasum -a 256 "$TAR" 2>/dev/null | awk '{print $1}' || sha256sum "$TAR" | awk '{print $1}')
  [ "$ACTUAL" = "$SHA" ] || { echo "error: sha256 mismatch (expected $SHA, measured $ACTUAL)" >&2; exit 1; }
  log "sha256 ok"
fi

log "backup size: $(du -h "$TAR" | awk '{print $1}')"

# Lists ONCE, to a file, and everything else reads that file. Two reasons:
#
#   - `tar -tzf | grep -q` under `pipefail` returns the status of `tar`, which dies
#     with SIGPIPE (141) as soon as `grep -q` finds the pattern and closes the pipe. The
#     pipeline "fails" with the file present: measured on the VPS, the script rejected
#     a good backup with "does not contain world/level.dat". The `head -30` right above
#     had the same defect, it just did not show because the list was short.
#   - A 2.8 GB tar is read once instead of twice.
LIST=$(mktemp)
trap 'rm -f "$LIST"' EXIT
tar -tzf "$TAR" >"$LIST" 2>/dev/null || {
  echo "error: could not list $TAR (truncated file or not a tar.gz)" >&2; exit 1; }

log "top-level entries in tar:"
awk -F/ '{print $1}' "$LIST" | sort -u | sed 's/^/    /' | head -30

# CONTENT pre-check, before touching the volume. `world/level.dat` is the
# file the post-extraction check requires; knowing now avoids wiping a good
# volume with --force only to discover later that the tar was something else.
#
# `(\./)?` because a tar made with `tar -czf x.tar.gz -C dir .` prefixes everything with
# `./`, and the provider's did not. Rejecting the first case would reject a
# perfectly good backup.
if ! grep -qE '^(\./)?world/level\.dat$' "$LIST"; then
  echo "error: $TAR does not contain world/level.dat — does not look like a Minecraft server directory" >&2
  exit 1
fi
log "backup contains world/level.dat"

# ------------------------------------------------------------------ restore pod

log "creating pod $POD with the PVC mounted"
kube -n "$NS" apply -f - >/dev/null <<EOF
apiVersion: v1
kind: Pod
metadata:
  name: $POD
  labels:
    app.kubernetes.io/name: minecraft-restore
spec:
  restartPolicy: Never
  # The backup came from a server running as pterodactyl (uid 988). What
  # matters is not that uid: it is being able to write as root and then hand the
  # volume to the game's uid 1000.
  securityContext:
    runAsUser: 0
    runAsGroup: 0
  containers:
    - name: restore
      image: itzg/minecraft-server@sha256:e2fabc536673f8c6b343055c93f7a73e10caa79cd3368f645987593c65adf1e0
      # "sleep infinity" instead of the entrypoint: nothing here should download Paper,
      # generate a world or open a console. The pod's only role is to give access to the PVC
      # with tar, gzip, unzip and bash — which the image already has.
      command: ["/bin/bash", "-c", "trap 'exit 0' TERM; sleep infinity & wait"]
      volumeMounts:
        - name: data
          mountPath: /data
  volumes:
    - name: data
      persistentVolumeClaim:
        claimName: $PVC
EOF

cleanup() { kube -n "$NS" delete pod "$POD" --ignore-not-found --wait=false >/dev/null 2>&1 || true; }
trap cleanup EXIT

kube -n "$NS" wait --for=condition=Ready "pod/$POD" --timeout=180s >/dev/null
log "pod ready"

# Now yes: the pod is the first consumer, so the bind happens because of it.
PHASE=$(kube -n "$NS" get pvc "$PVC" -o jsonpath='{.status.phase}' 2>/dev/null || true)
[ "$PHASE" = "Bound" ] || log "warning: PVC $PVC is in '$PHASE' (expected Bound; the pod is already mounting the volume)"

# The volume is `local-path`: one pod at a time. If it already came from a previous
# restore, the content is from before — and restoring on top is how data gets lost.
COUNT=$(kube -n "$NS" exec "$POD" -- bash -c 'ls -A /data 2>/dev/null | wc -l')
log "current /data contents: $COUNT entry(ies)"
if [ "$COUNT" != "0" ]; then
  if [ "$FORCE" != "1" ]; then
    cat >&2 <<EOF

error: /data is not empty ($COUNT entry(ies)).

Two situations, and the difference matters:

  - it is leftover from a PREVIOUS attempt of this script that failed midway:
    run again with --force. The script only wipes after confirming the
    backup is readable, and re-extracts from scratch — it does not leave half a world.

  - it is a world that is already RUNNING and you want to replace it with the backup:
    stop the server (replicas: 0 in the manifest) and only then run with --force.
    A 4.7 GB world replaced by mistake does not come back.

  $0 "$TAR" --force

EOF
    exit 1
  fi
  log "--force: wiping /data contents"
  kube -n "$NS" exec "$POD" -- bash -c 'shopt -s dotglob; rm -rf /data/*'
fi

# ------------------------------------------------------------------ extraction

log "extracting to /data/.restore-tmp (stream, no intermediate copy)"
kube -n "$NS" exec "$POD" -- mkdir -p /data/.restore-tmp

# `--exclude` with a path relative to the tar root: patterns match both
# `foo` and `foo/bar`. See the header for the why of each one.
#
# `gzip -dc` on the OUTSIDE and `tar -x` on the INSIDE: the pod only needs
# `tar`. Decompressing on the operator saves node CPU and leaves the stream in the
# format the pod's `tar` reads directly.
gzip -dc "$TAR" | kube -n "$NS" exec -i "$POD" -- tar -x \
  -C /data/.restore-tmp \
  --exclude='server.jar' \
  --exclude='server.jar.old' \
  --exclude='versions' \
  --exclude='libraries' \
  --exclude='cache' \
  --exclude='logs' \
  --exclude='crash-reports' \
  --exclude='neoforge-*' \
  --exclude='._*' \
  --exclude='world/session.lock'

log "extraction finished; verifying"
kube -n "$NS" exec "$POD" -- bash -c '
  set -e
  echo "    world: $(du -sh /data/.restore-tmp/world 2>/dev/null | cut -f1)"
  echo "    plugins: $(ls -1 /data/.restore-tmp/plugins/*.jar 2>/dev/null | wc -l) jar(s)"
  test -f /data/.restore-tmp/world/level.dat || { echo "error: world/level.dat missing — backup is not from a Minecraft server?" >&2; exit 1; }
'

# ------------------------------------------------------------------ fixes

log "fixing what the provider left in their own way"

kube -n "$NS" exec "$POD" -- bash -c '
set -euo pipefail
cd /data/.restore-tmp

# 1. Session lock from the old process. It stays in the tar because the backup was made
#    with the server stopped (or copied hot); Paper refuses to open a
#    world with a lock from another live process.
rm -f world/session.lock

# 2. Port. The provider used 26179; players hit mc.giomartins.dev:25565
#    and the pod has `hostPort` 25565. The SERVER_PORT env does this at boot, but
#    keeping the file consistent avoids a "why does server.properties say another
#    thing" months later.
if [ -f server.properties ]; then
  sed -i "s/^server-port=.*/server-port=25565/" server.properties
  grep -q "^server-port=25565" server.properties || echo "server-port=25565" >> server.properties
fi

# 3. Corrupted plugin jars. The backup brought two with "zip END header not
#    found" in the server log itself: Paper logs ERROR and continues, the plugin disappears
#    from /plugins and nobody connects the symptom to the cause. Quarantine instead of deleting:
#    the file stays there if someone wants to download the right version again.
#
#    The test is `unzip -l`, NOT `unzip -t`. `-t` decompresses and validates CRC, and
#    a signed jar (packetevents, 5.7 MB) makes it scream "invalid zip file with
#    overlapped components (possible zip bomb)" — a false positive that sent a healthy
#    jar from the backup to quarantine, and SIR loses the dependency. `-l`
#    only reads the index and already rejects a truncated zip, which is the case that matters.
mkdir -p plugins/.quarantine
for j in plugins/*.jar; do
  [ -e "$j" ] || continue
  if ! unzip -l "$j" >/dev/null 2>&1; then
    echo "    corrupted (quarantined): $(basename "$j")"
    mv "$j" plugins/.quarantine/
  fi
done

# 4. Ownership. The itzg entrypoint runs `chown -R` only when the uid of /data is not the
#    expected one — and 4.7 GB of chown delays the first boot by minutes. Delivering it
#    ready is cheap now.
chown -R 1000:1000 /data/.restore-tmp
'

log "moving to /data"
kube -n "$NS" exec "$POD" -- bash -c '
set -euo pipefail
shopt -s dotglob
mv /data/.restore-tmp/* /data/
rmdir /data/.restore-tmp
chown 1000:1000 /data
echo "    final /data: $(ls -A /data | wc -l) entry(ies), $(du -sh /data | cut -f1)"
'

# ------------------------------------------------------------------ end

if [ "$NOW" = "1" ]; then
  log "--now: scaling deploy/$DEPLOY to 1 (ArgoCD will revert if git says 0)"
  kube -n "$NS" scale deploy "$DEPLOY" --replicas=1
fi

cat <<EOF

Restore complete.

Next steps, in this order:

  1. Commit what turns the server on — with \`replicas: 1\` in the manifest, it is
     ArgoCD that brings up the pod (not \`--now\` above, which selfHeal reverts):

       deploy/apps/$NS/$DEPLOY/deployment.yaml:  replicas: 1

  2. Follow the first boot (downloads Paper 248, applies env to
     server.properties, brings up the ~20 plugins):

       kubectl -n $NS logs -f deploy/$DEPLOY -c minecraft

     What must appear: "Done (XX.XXXs)! For help, type help" and
     NDSUI and NDSConfig listed by \`/plugins\`.

  3. Check the menu plugin from the game console:

       kubectl -n $NS exec deploy/$DEPLOY -c minecraft -- rcon-cli "ndsa teste"

     It logs each slot of the menu served by minecraft-api. If the API is
     up and the key matches, the menu appears; if not, the error message says which
     side failed.

  4. Test from OUTSIDE (hostPort pierces the host firewall — see trap 32 in
     k8s/README.md; from the host both models look the same):

       nc -vz mc.giomartins.dev 25565

The original backup remains at $TAR. Nothing was deleted from it.
EOF
