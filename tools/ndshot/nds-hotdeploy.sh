#!/usr/bin/env bash
# nds-hotdeploy — swaps the jar of ONE plugin without taking the server down.
#
# ## What it does
#
#   build  → checks the jar → saves the current jar → uploads the new one → sha256 matches →
#   `/plugman reload <Plugin>` → waits for "ready" in the log → smoke check.
#   Any step that fails before the reload aborts without touching the server.
#   Failure AFTER the reload (exception on enable) restores the previous jar and reloads.
#
# ## What it does NOT do
#
#   Paper, Geyser, Floodgate, ViaVersion and the worlds themselves are not truly
#   reloadable plugins: for those, a ~2 min restart (or the proxy). See
#   `docs/minecraft/minecraft-hot-reload.md`.
#
# ## Two targets
#
#   --dev     cluster server (`applications-dev/minecraft-nds-dev`), via
#             `kubectl`, ports 25566/26600. This is the place to test.
#   --panel   production (EnxadaHost `f0431aea`), via the panel API. Requires
#             `PANEL_TOKEN` in the environment (read from a file, never echoed) and the
#             explicit acknowledgment `--sim-eu-sei`.
#
# ## Why "hot" is a deliberate exception
#
#   The repo rule is jar only with the server offline. It exists for truncated
#   uploads and unverified jars. Here the risk is covered: the jar is built
#   locally, the sha256 is checked INSIDE the server, and there is a copy of the previous
#   jar before any write. What the rule protected against (uploading junk and only
#   finding out at boot) does not happen in this flow — and the reload fails in ~1 s, not
#   in a 2 min boot.
#
# Usage:
#   tools/ndshot/nds-hotdeploy.sh --dev   ndsui
#   tools/ndshot/nds-hotdeploy.sh --dev   ndshearts --loop 20
#   tools/ndshot/nds-hotdeploy.sh --panel ndsprofessions --sim-eu-sei
#   tools/ndshot/nds-hotdeploy.sh --panel ndsconfig --sim-eu-sei --upload-only
#   tools/ndshot/nds-hotdeploy.sh --panel ndsui --sim-eu-sei --upload-only \
#       --jar ~/Downloads/NDSUI.jar
#   tools/ndshot/nds-hotdeploy.sh --list
#
#   `--upload-only` (only with `--panel`): backs up, uploads, checks `cmp` and stops.
#   It is for the jar that must get in BEFORE a restart — for example
#   PlugManX, which cannot reload itself. It does not trigger any
#   reload; the jar is read on the next boot.
#
#   `--jar <file>`: uses an already built jar (the CI release asset) instead
#   of running Maven. If a `<file>.sha256` exists next to it, it is checked
#   before any write to the panel.
#
#   Without a local kubeconfig, use the same switch as minecraft-restore.sh:
#   KUBECTL="ssh ubuntu@<host> sudo -n k3s kubectl" ... --dev <plugin>
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
LOG_DIR="${NDS_HOTDEPLOY_LOG_DIR:-$ROOT/.nds-hotdeploy}"
STAMP="$(date +%Y%m%d-%H%M%S)"

# plugin → module, final jar, Bukkit plugin name, success line in the log
plugin_module() {
  case "$1" in
    ndsconfig)             echo "nds-config" ;;
    ndsstats)              echo "nds-stats" ;;
    ndspets)               echo "nds-pets" ;;
    ndsnotify)             echo "nds-notify" ;;
    ndsguilds)             echo "nds-guilds" ;;
    ndsstorage)            echo "nds-storage" ;;
    ndseconomy)            echo "nds-economy" ;;
    ndsworldmanagement)    echo "nds-worldmanagement" ;;
    ndsai)                 echo "nds-ai" ;;
    ndsui)                 echo "nds-ui" ;;
    ndshearts)             echo "nds-hearts" ;;
    ndsprofessions)        echo "nds-professions" ;;
    ndsdimensions)         echo "nds-dimensions" ;;
    ndschestlock|ndschestsimprovements) echo "nds-chestlock" ;;
    *) return 1 ;;
  esac
}
plugin_jar() {
  case "$1" in
    ndsconfig)             echo "NDSConfig.jar" ;;
    ndsstats)              echo "NDSStats.jar" ;;
    ndspets)               echo "NDSPets.jar" ;;
    ndsnotify)             echo "NDSNotify.jar" ;;
    ndsguilds)             echo "NDSGuilds.jar" ;;
    ndsstorage)            echo "NDSStorage.jar" ;;
    ndseconomy)            echo "NDSEconomy.jar" ;;
    ndsworldmanagement)    echo "NDSWorldManagement.jar" ;;
    ndsai)                 echo "NDSAI.jar" ;;
    ndsui)                 echo "NDSUI.jar" ;;
    ndshearts)             echo "NDSHearts.jar" ;;
    ndsprofessions)        echo "NDSProfessions.jar" ;;
    ndsdimensions)         echo "NDSDimensions.jar" ;;
    ndschestlock|ndschestsimprovements) echo "NDSChestsImprovements.jar" ;;
  esac
}
plugin_bukkit_name() {
  case "$1" in
    ndsconfig)             echo "NDSConfig" ;;
    ndsstats)              echo "NDSStats" ;;
    ndspets)               echo "NDSPets" ;;
    ndsnotify)             echo "NDSNotify" ;;
    ndsguilds)             echo "NDSGuilds" ;;
    ndsstorage)            echo "NDSStorage" ;;
    ndseconomy)            echo "NDSEconomy" ;;
    ndsworldmanagement)    echo "NDSWorldManagement" ;;
    ndsai)                 echo "NDSAI" ;;
    ndsui)                 echo "NDSUI" ;;
    ndshearts)             echo "NDSHearts" ;;
    ndsprofessions)        echo "NDSProfessions" ;;
    ndsdimensions)         echo "NDSDimensions" ;;
    ndschestlock|ndschestsimprovements) echo "NDSChestsImprovements" ;;
  esac
}
plugin_ready_line() {
  case "$1" in
    ndsconfig)             echo "NDSConfig ready" ;;
    ndsstats)              echo "NDSStats ready" ;;
    ndspets)               echo "NDSPets ready" ;;
    ndsnotify)             echo "NDSNotify ready" ;;
    ndsguilds)             echo "NDSGuilds ready" ;;
    ndsstorage)            echo "NDSStorage ready" ;;
    ndseconomy)            echo "NDSEconomy ready" ;;
    ndsworldmanagement)    echo "NDSWorldManagement ready" ;;
    ndsai)                 echo "NDSAI ready" ;;
    ndsui)                 echo "NDSUI ready" ;;
    ndshearts)             echo "NDSHearts pronto" ;;
    ndsprofessions)        echo "NDSProfessions ready" ;;
    ndsdimensions)         echo "NDSDimensions ready" ;;
    ndschestlock|ndschestsimprovements) echo "NDSChestsImprovements ready" ;;
  esac
}

die() { echo "error: $*" >&2; exit 1; }
note() { echo "  $*"; }
sha256_of() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  else
    shasum -a 256 "$1" | awk '{print $1}'
  fi
}

usage() {
  sed -n '2,53p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
}

TARGET="" PLUGIN="" LOOPS=0 CONFIRM=0 UPLOAD_ONLY=0 JAR_OVERRIDE=""
while [ $# -gt 0 ]; do
  case "$1" in
    --dev) TARGET=dev ;;
    --panel) TARGET=panel ;;
    --sim-eu-sei) CONFIRM=1 ;;
    --upload-only) UPLOAD_ONLY=1 ;;
    --jar) shift; JAR_OVERRIDE="${1:-}" ;;
    --loop) shift; LOOPS="${1:-0}" ;;
    --list) TARGET=list ;;
    -h|--help) usage; exit 0 ;;
    -*) die "unknown option: $1" ;;
    *) PLUGIN="$1" ;;
  esac
  shift
done

if [ "$UPLOAD_ONLY" = 1 ] && [ "$TARGET" != panel ]; then
  die "--upload-only is only valid with --panel"
fi

if [ "$TARGET" = list ]; then
  echo "plugins: ndsconfig ndsstats ndspets ndsnotify ndsguilds ndsstorage ndseconomy ndsworldmanagement ndsai ndsui ndshearts ndsprofessions ndsdimensions ndschestlock"
  exit 0
fi
[ -n "$TARGET" ] || { usage; exit 1; }
[ -n "$PLUGIN" ] || die "specify the plugin (--list)"
MODULE="$(plugin_module "$PLUGIN")" || die "unknown plugin: $PLUGIN"
JAR="$(plugin_jar "$PLUGIN")"
BUKKIT_NAME="$(plugin_bukkit_name "$PLUGIN")"
READY="$(plugin_ready_line "$PLUGIN")"
mkdir -p "$LOG_DIR"

# ------------------------------------------------------- cluster access
#
# `kubectl` by default; on remote dev the binary is `sudo k3s kubectl` and the host
# has no user kubeconfig:
#
#   KUBECTL="ssh ubuntu@<host> sudo -n k3s kubectl" tools/ndshot/nds-hotdeploy.sh --dev ...
#
# Array + `printf %q` because ssh does not pass argv: it JOINS the arguments with
# spaces and the remote shell re-splits them. A `sh -c '...'` without quoting would arrive
# mangled (the redirection would run on the host, not in the pod). The `kube` wrapper
# below is the same one from `deploy/bootstrap/minecraft-restore.sh`, which exists
# exactly because of that accident.
read -r -a KUBECTL <<< "${KUBECTL:-kubectl}"
kube() {
  if [ "${KUBECTL[0]:-}" != "ssh" ]; then
    "${KUBECTL[@]}" "$@"
    return
  fi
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

# ------------------------------------------------------------------ build
if [ -n "$JAR_OVERRIDE" ]; then
  echo "== provided jar =="
  [ -f "$JAR_OVERRIDE" ] || die "jar not found: $JAR_OVERRIDE"
  LOCAL_JAR="$(cd "$(dirname "$JAR_OVERRIDE")" && pwd)/$(basename "$JAR_OVERRIDE")"
  [ "$(basename "$LOCAL_JAR")" = "$JAR" ] || die "the file must be named $JAR"
else
  echo "== build $MODULE =="
  (cd "$ROOT" && mvn -B -ntp -q -pl "modules/$MODULE" -am package -DskipTests)
  LOCAL_JAR="$ROOT/modules/$MODULE/target/$JAR"
  [ -f "$LOCAL_JAR" ] || die "build did not produce $LOCAL_JAR"
fi
SHA_LOCAL="$(sha256_of "$LOCAL_JAR")"
if [ -f "$LOCAL_JAR.sha256" ]; then
  WANT="$(awk '{print $1}' "$LOCAL_JAR.sha256")"
  [ "$SHA_LOCAL" = "$WANT" ] || die "jar sha256 does not match $LOCAL_JAR.sha256"
  note "sha256 matches the published .sha256"
fi
note "$JAR  $SHA_LOCAL  ($(wc -c < "$LOCAL_JAR" | tr -d ' ') bytes)"

if [ "$TARGET" = dev ]; then
  NS=applications-dev
  DEPLOY=minecraft-nds-dev
  # The pod has initContainers; without `-c` kubectl prints "Defaulted container"
  # and picks the first one — which luckily is the game. Explicit is right.
  CONT=minecraft
  remote() { kube -n "$NS" exec -c "$CONT" "deploy/$DEPLOY" -- "$@"; }
  backup() { remote cp -p "/data/plugins/$JAR" "/data/plugins/$JAR.bak-$STAMP"; }
  # Atomic swap: `cat > file` would truncate the jar the JVM still has open.
  # Writing to a temporary file and `mv -f` keeps the old inode alive until the old
  # classloader dies, which is what the reload waits for. `tee` instead of `sh -c 'cat >'`
  # because there is no redirection for argv to cross ssh.
  upload() {
    kube -n "$NS" exec -i -c "$CONT" "deploy/$DEPLOY" -- tee "/data/plugins/$JAR.new-$STAMP" < "$LOCAL_JAR" >/dev/null
    remote mv -f "/data/plugins/$JAR.new-$STAMP" "/data/plugins/$JAR"
  }
  restore() {
    remote cp -p "/data/plugins/$JAR.bak-$STAMP" "/data/plugins/$JAR.restore-$STAMP"
    remote mv -f "/data/plugins/$JAR.restore-$STAMP" "/data/plugins/$JAR"
  }
  remote_sha() { remote sha256sum "/data/plugins/$JAR" | awk '{print $1}'; }
  # rcon-cli reads the password from server.properties INSIDE the pod; it never reaches here.
  console() {
    remote sh -c 'pw=$(sed -n "s/^rcon.password=//p" /data/server.properties 2>/dev/null); [ -n "$pw" ] || { echo "rcon.password empty in /data/server.properties" >&2; exit 3; }; exec rcon-cli --host 127.0.0.1 --port 25575 --password "$pw" "$1"' sh "$1"
  }
  log_snapshot() { remote cat /data/logs/latest.log > "$LOG_DIR/latest.log"; }
else
  B="${PANEL_BASE:-https://painel.enxadahost.com/api/client/servers/f0431aea}"
  TOKEN_FILE="${PANEL_TOKEN_FILE:-/tmp/.ptlc_key}"
  [ -n "${PANEL_TOKEN:-}" ] || PANEL_TOKEN="$(cat "$TOKEN_FILE" 2>/dev/null || true)"
  [ -n "$PANEL_TOKEN" ] || die "set PANEL_TOKEN or PANEL_TOKEN_FILE"
  [ "$CONFIRM" = 1 ] || die "production requires --sim-eu-sei (and the owner's order in the conversation)"
  pane() { curl -sSf -H "Authorization: Bearer $PANEL_TOKEN" -H "User-Agent: Mozilla/5.0" "$@"; }
  state=$(pane "$B/resources" | python3 -c 'import json,sys; print(json.load(sys.stdin)["attributes"]["current_state"])')
  [ "$state" = running ] || die "panel server is not running (state: $state)"
  note "panel online: $state (hot reload does not require stopping)"

  # `files/write` is a RAW body: octet-stream + --data-binary, never JSON.
  write_raw() { # $1 = remote path, $2 = local file
    pane -X POST "$B/files/write?file=$(python3 -c 'import sys,urllib.parse;print(urllib.parse.quote(sys.argv[1],safe=""))' "$1")" \
      -H "Content-Type: application/octet-stream" --data-binary @"$2" >/dev/null
  }
  # Pterodactyl: root + relative from/to; the repo doc uses absolute `to`.
  rename_remote() { # $1 = from, $2 = to (both absolute)
    pane -X PUT "$B/files/rename" -H "Content-Type: application/json" \
      --data "{\"root\":\"/\",\"files\":[{\"from\":$1,\"to\":$2}]}" >/dev/null
  }
  fetch() { # $1 = remote path, $2 = local destination
    url=$(pane "$B/files/download?file=$(python3 -c 'import sys,urllib.parse;print(urllib.parse.quote(sys.argv[1],safe=""))' "$1")" | python3 -c 'import json,sys; print(json.load(sys.stdin)["attributes"].get("url") or "")')
    [ -n "$url" ] && [ "$url" != null ] || return 1
    curl -sSf -L "$url" -o "$2"
  }
  backup() { fetch "/plugins/$JAR" "$LOG_DIR/$JAR.bak-$STAMP"; [ -s "$LOG_DIR/$JAR.bak-$STAMP" ] || die "backup of the current jar came back empty"; note "local backup: $LOG_DIR/$JAR.bak-$STAMP"; }
  upload() {
    write_raw "/plugins/$JAR.new" "$LOCAL_JAR"
    fetch "/plugins/$JAR.new" "$LOG_DIR/$JAR.new"
    cmp -s "$LOCAL_JAR" "$LOG_DIR/$JAR.new" || die "jar in the panel differs from local; nothing was swapped"
    # swap in two renames: the current one becomes backup, the .new becomes official
    rename_remote "\"/plugins/$JAR\"" "\"/plugins/$JAR.bak-$STAMP\""
    rename_remote "\"/plugins/$JAR.new\"" "\"/plugins/$JAR\""
    note "jar swapped in the panel (byte-for-byte cmp ok)"
  }
  restore() {
    write_raw "/plugins/$JAR.rollback" "$LOG_DIR/$JAR.bak-$STAMP"
    fetch "/plugins/$JAR.rollback" "$LOG_DIR/$JAR.rollback"
    cmp -s "$LOG_DIR/$JAR.bak-$STAMP" "$LOG_DIR/$JAR.rollback" || die "rollback in the panel does not match"
    rename_remote "\"/plugins/$JAR\"" "\"/plugins/$JAR.failed-$STAMP\""
    rename_remote "\"/plugins/$JAR.rollback\"" "\"/plugins/$JAR\""
    note "previous jar restored in the panel"
  }
  remote_sha() { :; } # the upload cmp already proved the bytes; download is the verifier
  console() {
    pane -X POST "$B/command" -H "Content-Type: application/json" \
      --data "{\"command\":\"$1\"}" >/dev/null
  }
  log_snapshot() { fetch "/logs/latest.log" "$LOG_DIR/latest.log" || true; }
fi

# --------------------------------------------------------------- deploy
backup
note "current jar saved ($JAR.bak-$STAMP)"

upload
if [ "$TARGET" = dev ]; then
  SHA_REMOTE="$(remote_sha)"
  [ "$SHA_LOCAL" = "$SHA_REMOTE" ] || { restore; die "remote sha256 != local; previous jar restored"; }
  note "sha256 matches on the server"
fi

if [ "$UPLOAD_ONLY" = 1 ]; then
  note "jar uploaded and verified (cmp); takes effect on the next boot, without reload"
  echo "ok: $BUKKIT_NAME in the panel is jar $SHA_LOCAL"
  note "previous jar backup: $LOG_DIR/$JAR.bak-$STAMP"
  exit 0
fi

reload_once() { console "plugman reload $BUKKIT_NAME"; }

log_lines() { [ -f "$LOG_DIR/latest.log" ] && wc -l < "$LOG_DIR/latest.log" | tr -d ' ' || echo 0; }
log_since() { awk -v n="$1" 'NR>n' "$LOG_DIR/latest.log" 2>/dev/null || true; }

# Failure of THIS plugin, not the server. The log is shared: any other
# plugin can throw an exception in the same window — a CraftEngine (Bedrock)
# board packet has already brought down a healthy deploy. Our plugin's stack trace
# always contains the Java package; the rest is third-party noise.
#
# Paper's watchdog prints a full server thread dump under
# `[Paper Watchdog Thread/ERROR]` when a cascading reload (NDSConfig reloads all
# dependents and NDSStorage re-adds its recipe) takes >10 s. That dump contains
# healthy plugin stack frames, so it must be removed before matching failures.
plugin_failures() {
  grep -vF '[Paper Watchdog Thread/ERROR]' <<<"$1" \
    | grep -iE "Could not load|UnknownDependency|Error occurred while enabling|\[$BUKKIT_NAME\][^:]*:.*(Exception|Error)|dev\.giomartins\.minecraft|OutOfMemory" || true
}

# Only the lines AFTER the command prove the reload worked: the file already
# has a "ready" from boot, and grepping the whole log would give a false positive.
echo "== reload $BUKKIT_NAME =="
log_snapshot
BEFORE="$(log_lines)"
reload_once

wait_reload() {
  local i=0
  # Cascading reloads (e.g. NDSConfig -> Storage recipe reload) can take 10-15 s
  # on a busy server; allow 30 s before treating it as a failed reload.
  while [ "$i" -lt 10 ]; do
    sleep 3
    log_snapshot
    SINCE="$(log_since "$BEFORE")"
    grep -q "$READY" <<<"$SINCE" && return 0
    i=$((i+1))
  done
  return 1
}

if ! wait_reload; then
  echo "$SINCE" | grep -iE "exception|error|could not load" | tail -20 || true
  restore
  console "plugman reload $BUKKIT_NAME"
  die "$READY did not appear; previous jar restored and reloaded — check the log"
fi
FAILS="$(plugin_failures "$SINCE")"
if [ -n "$FAILS" ]; then
  echo "$FAILS" | tail -20
  restore
  console "plugman reload $BUKKIT_NAME"
  die "exception from $BUKKIT_NAME after reload; previous jar restored"
fi
note "reload ok: \"$READY\" appears after the command"

if [ "$LOOPS" -gt 0 ]; then
  echo "== $LOOPS extra reloads (static state / leak) =="
  log_snapshot
  BEFORE="$(log_lines)"
  i=1
  while [ "$i" -le "$LOOPS" ]; do
    reload_once
    sleep 2
    i=$((i + 1))
    printf '\r  %d/%d' "$((i - 1))" "$LOOPS"
  done
  echo
  sleep 3
  log_snapshot
  SINCE="$(log_since "$BEFORE")"
  FAILS="$(plugin_failures "$SINCE")"
  if [ -n "$FAILS" ]; then
    echo "$FAILS" | tail -20
    die "exception after $LOOPS reloads — stop and investigate (see doc)"
  fi
  note "$LOOPS reloads with no exception in the log"
fi

echo "ok: $BUKKIT_NAME on $TARGET is jar $SHA_LOCAL"
if [ "$TARGET" = panel ]; then
  note "previous jar backup: $LOG_DIR/$JAR.bak-$STAMP"
fi
