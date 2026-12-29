#!/bin/bash
# minecraft-move-dev.sh — copies the PRODUCTION server world to the PVC of the
# server in `applications-dev`.
#
# ## Why a script, and not a `kubectl cp`
#
# `kubectl cp` goes through `tar` inside the pod and an API stream: 5 GB of
# world would take a long time, and a pod restarting midway would leave a
# truncated tar without warning. Here the copy is on the HOST (`cp -a` between two `local-path`
# directories), which is fast and verifiable by size and count.
#
# ## The order, and what each step protects
#
#   1. verifies that NO game pod is running (both sides at 0)
#      → a Paper writing to `level.dat` during the copy produces a world
#        that opens corrupted, and the error shows up days later
#   2. copies `SRC/.` → `DST/`
#      → `/.` copies the CONTENTS; without it you'd get `DST/<uuid>/...` and the game
#        would generate a new world on top
#   3. verifies size and playerdata count on both sides
#      → `cp` does not fail on silent corruption; the count is what proves it
#   4. only then does `replicas: 1` bring up the pod (separate commit, by hand)
#
# ## The original is NOT deleted
#
# The `applications/minecraft-data` PVC keeps existing and intact after
# this. It is only removed when the dev server is live with players
# joining — then it is trash. Deleting it earlier would be swapping the only copy of the world for
# a guess.
#
# ## Usage
#
#   sudo ./minecraft-move-dev.sh
set -uo pipefail

K="sudo k3s kubectl"
SRC_NS=applications
DST_NS=applications-dev
PVC=minecraft-data

echo "=== 1. no game pod running ==="
for ns in "$SRC_NS" "$DST_NS"; do
  n=$($K -n "$ns" get pods -l app.kubernetes.io/name=minecraft --no-headers 2>/dev/null | grep -c Running)
  echo "  $ns: $n pod(s) Running"
  if [ "$n" != "0" ]; then
    echo "ERROR: there is a server running in $ns. Stop it before copying (replicas: 0 in git)." >&2
    exit 1
  fi
done

echo
echo "=== 2. PV paths ==="
# The PV path contains the PVC uid — a uuid that changes on every recreation.
# Building the string by hand would give a nonexistent directory, and `cp` would create a new,
# silently empty one.
find_pv() {
  $K get pv -o jsonpath="{range .items[*]}{.spec.claimRef.namespace}/{.spec.claimRef.name}{\" \"}{.spec.local.path}{\"\n\"}{end}" \
    | awk -v target="$1/$PVC" '$1==target {print $2}'
}

SRC=$(find_pv "$SRC_NS")
DST=$(find_pv "$DST_NS")

[ -n "$SRC" ] || { echo "ERROR: could not find PV for $SRC_NS/$PVC (is it Bound?)" >&2; exit 1; }
[ -n "$DST" ] || { echo "ERROR: could not find PV for $DST_NS/$PVC. Was the dev PVC created?" >&2; exit 1; }

echo "  source : $SRC"
echo "  destination: $DST"

if [ "$SRC" = "$DST" ]; then
  echo "ERROR: source and destination are the same path" >&2; exit 1
fi

# The destination must be empty: a `cp -a` over an already generated world
# would mix two worlds, and one's `level.dat` would point to the other's regions.
if [ -n "$(ls -A "$DST" 2>/dev/null)" ]; then
  echo "ERROR: destination is not empty. If the dev pod already started, it generated a"
  echo "new world — delete the PVC and recreate it before copying." >&2
  ls -la "$DST" | head -5 >&2
  exit 1
fi

echo
echo "=== 3. space ==="
SIZE_SRC=$(du -sb "$SRC" | cut -f1)
FREE=$(df -B1 --output=avail /var/lib/rancher/k3s/storage | tail -1 | tr -d ' ')
echo "  source: $((SIZE_SRC/1024/1024)) MiB · free: $((FREE/1024/1024)) MiB"
if [ "$FREE" -lt "$SIZE_SRC" ]; then
  echo "ERROR: not enough space for the copy" >&2; exit 1
fi

echo
echo "=== 4. copying ==="
date -u
cp -a "$SRC/." "$DST/" || { echo "ERROR during copy" >&2; exit 1; }
date -u

echo
echo "=== 5. verifying ==="
SIZE_DST=$(du -sb "$DST" | cut -f1)
echo "  bytes  source=$SIZE_SRC  destination=$SIZE_DST"
[ "$SIZE_SRC" = "$SIZE_DST" ] || { echo "ERROR: different sizes" >&2; exit 1; }

PLAYERS_SRC=$(ls "$SRC/world/players/data" 2>/dev/null | wc -l)
PLAYERS_DST=$(ls "$DST/world/players/data" 2>/dev/null | wc -l)
echo "  playerdata source=$PLAYERS_SRC destination=$PLAYERS_DST"
[ "$PLAYERS_SRC" = "$PLAYERS_DST" ] || { echo "ERROR: playerdata count differs" >&2; exit 1; }

[ -f "$DST/world/level.dat" ] || { echo "ERROR: destination missing world/level.dat — the world did not come over" >&2; exit 1; }

cat <<EOF

Copy verified: $PLAYERS_SRC players, world at $DST.

The $SRC_NS PVC remains intact — that is the rollback.

Next step (manually, in git):

  deploy/apps/applications-dev/minecraft-live/deployment.yaml:  replicas: 0 → 1

And, ONLY AFTER the server comes up in dev and players join:

  - deploy/apps/applications/minecraft/  (remove the directory)
  - the applications/minecraft-data PVC (delete the PV/PVC manually)
EOF
