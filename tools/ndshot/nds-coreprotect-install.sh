#!/usr/bin/env bash
# nds-coreprotect-install — installs (or checks) CoreProtect on the panel.
#
# ## Why this script exists
#
# CoreProtect is a NEW plugin: it does not go through the hot reload of
# `nds-hotdeploy.sh` (which covers the reload-safe split module jars, NDSHearts
# and NDSProfessions).
# A new plugin requires the server stopped. What this script protects is precisely the
# window: checks for a recent backup, stops the server, uploads the jar and config with
# byte-for-byte `cmp`, brings it back up, waits for "Done" and only then says ok.
#
# Repo rules it respects:
#   - jar only goes up with the server STOPPED;
#   - jar only counts after downloading it back and comparing (cmp/sha256);
#   - nothing is deleted: what goes out becomes `.failed-<date>` (rename, not delete);
#   - stopped and could not come back up? The server STAYS STOPPED and the script yells.
#
# ## What it does NOT do
#
# Does not announce on its own (use --announce), does not touch permissions (LuckPerms/op),
# does not schedule purge (see docs/minecraft/minecraft-auditoria.md) and does not delete
# `/plugins/CoreProtect/` on rollback: database and config are player data.
#
# Usage:
#   tools/ndshot/nds-coreprotect-install.sh --check
#   tools/ndshot/nds-coreprotect-install.sh --install --sim-eu-sei
#   tools/ndshot/nds-coreprotect-install.sh --install --sim-eu-sei --announce 120
#   tools/ndshot/nds-coreprotect-install.sh --verify
#   tools/ndshot/nds-coreprotect-install.sh --rollback --sim-eu-sei
#
# Token: PANEL_TOKEN in the environment or PANEL_TOKEN_FILE (default
# ~/.config/nds/panel-token). The value is never printed.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
B="${PANEL_BASE:-https://painel.enxadahost.com/api/client/servers/f0431aea}"
TOKEN_FILE="${PANEL_TOKEN_FILE:-$HOME/.config/nds/panel-token}"
STAMP="$(date +%Y%m%d-%H%M%S)"
TMP="${TMPDIR:-/tmp}"

JAR="CoreProtect-CE-25.0.jar"
JAR_URL="https://cdn.modrinth.com/data/Lu3KuzdV/versions/PTDli43x/CoreProtect-CE-25.0.jar"
JAR_SHA256="830ae2ed497dd9859444bc7ac675b1c23f064bfdb5edeae19a5d319279c06fed"
JAR_LOCAL="${COREPROTECT_JAR:-$HOME/Downloads/nds-coreprotect/$JAR}"
CONFIG_LOCAL="$ROOT/tools/ndshot/coreprotect/config.yml"
REMOTE_DIR="/plugins/CoreProtect"
REMOTE_JAR="/plugins/$JAR"

WANT_INSTALL=0 CONFIRM=0 VERIFY_ONLY=0 ROLLBACK=0 ANNOUNCE=0 FORCE=0 SKIP_BACKUP_CHECK=0

usage() { sed -n '2,32p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'; }
die() { echo "error: $*" >&2; exit 1; }
note() { echo "  $*"; }
step() { echo; echo "== $* =="; }

while [ $# -gt 0 ]; do
  case "$1" in
    --check) ;;
    --install) WANT_INSTALL=1 ;;
    --sim-eu-sei) CONFIRM=1 ;;
    --verify) VERIFY_ONLY=1 ;;
    --rollback) ROLLBACK=1 ;;
    --announce) shift; ANNOUNCE="${1:-0}" ;;
    --force) FORCE=1 ;;
    --skip-backup-check) SKIP_BACKUP_CHECK=1 ;;
    -h|--help) usage; exit 0 ;;
    *) die "unknown option: $1" ;;
  esac
  shift
done

[ -n "${PANEL_TOKEN:-}" ] || PANEL_TOKEN="$(cat "$TOKEN_FILE" 2>/dev/null || true)"
[ -n "$PANEL_TOKEN" ] || die "set PANEL_TOKEN or PANEL_TOKEN_FILE"

pane() { curl -sS -H "Authorization: Bearer $PANEL_TOKEN" -H "User-Agent: Mozilla/5.0" "$@"; }
pane_f() { curl -sSf -H "Authorization: Bearer $PANEL_TOKEN" -H "User-Agent: Mozilla/5.0" "$@"; }

urlencode() { python3 -c 'import sys,urllib.parse;print(urllib.parse.quote(sys.argv[1],safe=""))' "$1"; }
hms() { date +%H:%M:%S; }
hms_to_s() { echo "$1" | awk -F: '{print $1*3600+$2*60+$3}'; }

state() { pane_f "$B/resources" | jq -r '.attributes.current_state // "unknown"'; }
wait_state() { # $1 = desired state, $2 = seconds
  local want="$1" limit="${2:-180}" i=0
  while [ "$i" -lt "$limit" ]; do
    [ "$(state)" = "$want" ] && return 0
    sleep 3; i=$((i + 3))
  done
  return 1
}
power() { pane_f -X POST "$B/power" -H "Content-Type: application/json" --data "{\"signal\":\"$1\"}" >/dev/null; }
say() { pane_f -X POST "$B/command" -H "Content-Type: application/json" --data "{\"command\":$(printf '%s' "$1" | jq -Rs .)}" >/dev/null; }

write_raw() { # $1 = remote path, $2 = local file
  pane_f -X POST "$B/files/write?file=$(urlencode "$1")" \
    -H "Content-Type: application/octet-stream" --data-binary @"$2" >/dev/null
}
rename_remote() { # $1 = from, $2 = to (absolute)
  pane_f -X PUT "$B/files/rename" -H "Content-Type: application/json" \
    --data "{\"root\":\"/\",\"files\":[{\"from\":$(printf '%s' "$1" | jq -Rs .),\"to\":$(printf '%s' "$2" | jq -Rs .)}]}" >/dev/null
}
fetch() { # $1 = remote path, $2 = local destination
  local url
  url=$(pane_f "$B/files/download?file=$(urlencode "$1")" | jq -r '.attributes.url')
  [ -n "$url" ] && [ "$url" != null ] || return 1
  curl -sSf -L "$url" -o "$2"
}
fetch_log() { fetch /logs/latest.log "$1"; }
list_remote() {
  pane "$B/files/list?directory=$(urlencode "$1")" | jq -r '.data[]?.attributes.name' 2>/dev/null || true
}
has_remote() { # $1 = absolute path; 0 = exists
  local dir name
  dir="$(dirname "$1")"; name="$(basename "$1")"
  list_remote "$dir" | grep -qxF "$name"
}
ensure_folder() { # $1 = parent, $2 = name
  list_remote "$1" | grep -qxF "$2" && return 0
  local code
  code="$(pane -o /dev/null -w '%{http_code}' -X POST "$B/files/create-folder" \
    -H "Content-Type: application/json" --data "{\"root\":$(printf '%s' "$1" | jq -Rs .),\"name\":$(printf '%s' "$2" | jq -Rs .)}")"
  case "$code" in 200|201|204) ;; *) die "create-folder $1/$2 answered HTTP $code" ;; esac
  list_remote "$1" | grep -qxF "$2" || die "folder $1/$2 did not appear in the listing"
}

# If the script stops halfway AFTER shutting down, the server stays stopped and that
# must be the last thing on screen — not a "Done" from another step.
STOPPED=0
on_exit() {
  local rc=$?
  if [ "$STOPPED" = 1 ] && [ "$rc" -ne 0 ]; then
    echo >&2
    echo "!! the server was SHUT DOWN by this script and the next step failed." >&2
    echo "!! it REMAINS STOPPED. state now: $(state 2>/dev/null || echo unknown)" >&2
    echo "!! check the panel before anything else." >&2
  fi
}
trap on_exit EXIT

# The log rotates every boot: instead of counting lines from the old file, wait
# for the FIRST timestamp in latest.log to be >= the moment we requested the start.
# That way a "Done (" from a previous boot does not count as success.
boot_started_after() { # $1 = file, $2 = start HH:MM:SS
  local first
  first="$(head -1 "$1" 2>/dev/null | sed -n 's/^\[\([0-9][0-9]:[0-9][0-9]:[0-9][0-9]\)\].*/\1/p')"
  [ -n "$first" ] || return 1
  # 30 s tolerance for container clock vs local clock.
  [ "$(( $(hms_to_s "$first") + 30 ))" -ge "$(hms_to_s "$2")" ]
}
wait_done() { # $1 = file, $2 = start HH:MM:SS, $3 = seconds
  local log="$1" t0="$2" limit="${3:-360}" i=0
  while [ "$i" -lt "$limit" ]; do
    sleep 5; i=$((i + 5))
    fetch_log "$log" || continue
    if boot_started_after "$log" "$t0" && grep -q 'Done (' "$log"; then return 0; fi
  done
  return 1
}

check_jar() {
  if [ ! -f "$JAR_LOCAL" ]; then
    echo "  local jar missing: $JAR_LOCAL"
    echo "  downloading from $JAR_URL"
    mkdir -p "$(dirname "$JAR_LOCAL")"
    curl -sSfL "$JAR_URL" -o "$JAR_LOCAL"
  fi
  local sha
  sha="$(shasum -a 256 "$JAR_LOCAL" | awk '{print $1}')"
  [ "$sha" = "$JAR_SHA256" ] || die "jar sha256 does not match (expected $JAR_SHA256, got $sha)"
  note "jar ok: $JAR ($sha)"
  [ -f "$CONFIG_LOCAL" ] || die "config not found: $CONFIG_LOCAL"
  note "config ok: $CONFIG_LOCAL"
}

check_backup() {
  [ "$SKIP_BACKUP_CHECK" = 1 ] && { note "backup check skipped (--skip-backup-check)"; return 0; }
  local line created epoch now age
  line="$(pane_f "$B/backups" | jq -r '[.data[]?.attributes | select(.is_successful == true)] | sort_by(.created_at) | last | "\(.name)\t\(.created_at)"')"
  [ -n "$line" ] && [ "$line" != "null" ] || die "no backup with is_successful:true — not stopping the server without a backup"
  created="$(cut -f2 <<<"$line")"
  epoch="$(python3 -c 'import sys,datetime;print(int(datetime.datetime.fromisoformat(sys.argv[1].replace("Z","+00:00")).timestamp()))' "$created")"
  now="$(date +%s)"
  age=$(( (now - epoch) / 60 ))
  [ "$age" -le 120 ] || die "most recent backup is $age min old (limit 120) — wait for the next one or use --skip-backup-check"
  note "backup ok: $(cut -f1 <<<"$line") ($age min ago)"
}

# ------------------------------------------------------------------ --check
step "panel state"
note "current_state: $(state)"
check_jar
check_backup
if has_remote "$REMOTE_JAR"; then
  note "CoreProtect is ALREADY at $REMOTE_JAR"
else
  note "$REMOTE_JAR does not exist yet (installation pending)"
fi

# ---------------------------------------------------------------- --install
if [ "$WANT_INSTALL" = 1 ]; then
  [ "$CONFIRM" = 1 ] || die "--install requires --sim-eu-sei (and the owner's order in the conversation)"
  [ "$ROLLBACK" = 0 ] || die "choose --install or --rollback"
  [ "$(state)" = running ] || die "server is not running (state: $(state))"
  if has_remote "$REMOTE_JAR" && [ "$FORCE" = 0 ]; then
    die "$REMOTE_JAR already exists — use --force to overwrite or --verify"
  fi

  if [ "$ANNOUNCE" -gt 0 ]; then
    step "chat announcement (generic)"
    say "say Reiniciando em $((ANNOUNCE / 60)) min."
    left="$ANNOUNCE"
    for mark in 120 60 30 10; do
      if [ "$left" -gt "$mark" ]; then sleep $((left - mark)); left="$mark"; fi
      if [ "$left" -eq "$mark" ]; then
        if [ "$mark" -ge 60 ]; then say "say Reiniciando em $((mark / 60)) min."; else say "say Reiniciando em ${mark}s."; fi
      fi
    done
    sleep "$left"
    note "announcement sent"
  fi

  # Folder and config go in NOW, with the server online: no plugin reads that
  # file yet, and this proves the write path BEFORE shutting down.
  # If the write fails, the server is not even touched.
  step "preparing folder and config (server still online)"
  ensure_folder /plugins CoreProtect
  write_raw "$REMOTE_DIR/config.yml" "$CONFIG_LOCAL"
  fetch "$REMOTE_DIR/config.yml" "$TMP/coreprotect-config.yml.remote" || die "could not download the config back — nothing was shut down"
  cmp -s "$CONFIG_LOCAL" "$TMP/coreprotect-config.yml.remote" || die "config on the server differs from local — nothing was shut down"
  note "config written and checked byte for byte"

  step "stopping the server"
  power stop
  STOPPED=1
  wait_state offline 240 || die "server did not go offline in 4 min — uploaded NOTHING; check the panel"

  step "uploading the jar (server offline)"
  up_url="$(pane_f "$B/files/upload" | jq -r '.attributes.url')"
  [ -n "$up_url" ] && [ "$up_url" != null ] || die "could not get upload URL"
  curl -sSf -X POST "$up_url" -H "User-Agent: Mozilla/5.0" -F "files=@$JAR_LOCAL" >/dev/null
  note "raw upload done (lands at root /)"
  rename_remote "/$JAR" "$REMOTE_JAR"
  note "jar moved to $REMOTE_JAR"

  step "checking the jar on the server (download + cmp)"
  fetch "$REMOTE_JAR" "$TMP/$JAR.remote" || die "could not download the jar back — server REMAINS STOPPED"
  cmp -s "$JAR_LOCAL" "$TMP/$JAR.remote" || die "jar on the server differs from local — server REMAINS STOPPED"
  note "jar identical byte for byte"

  step "starting the server"
  t0="$(hms)"
  power start
  wait_state running 180 || { echo "server did not return to running — CHECK THE PANEL NOW" >&2; exit 1; }
  if ! wait_done "$TMP/nds-boot.log" "$t0" 420; then
    tail -40 "$TMP/nds-boot.log" 2>/dev/null || true
    die "the server came up but 'Done (' did not appear in the log — check /logs/latest.log"
  fi
  note "server is back (Done)"
  STOPPED=0
  fetch_log "$TMP/nds-boot.log" || die "could not read the log after boot"

  step "checking CoreProtect in the log"
  if ! grep -qi 'coreprotect' "$TMP/nds-boot.log"; then
    tail -30 "$TMP/nds-boot.log"
    die "no CoreProtect line on boot — plugin may not have loaded"
  fi
  grep -i 'coreprotect' "$TMP/nds-boot.log" | tail -15
  if grep -iE 'Could not load|UnknownDependency' "$TMP/nds-boot.log" | grep -qi 'coreprotect'; then
    die "CoreProtect boot error — use --rollback if needed"
  fi

  step "checking the database"
  i=0
  while [ "$i" -lt 12 ]; do
    list_remote "$REMOTE_DIR" | grep -qE '^database\.(db|duckdb)$' && break
    sleep 5; i=$((i + 1))
  done
  list_remote "$REMOTE_DIR" | sed 's/^/  /'
  list_remote "$REMOTE_DIR" | grep -qE '^database\.(db|duckdb)$' \
    || die "database file did not appear in $REMOTE_DIR — check the log"

  step "CoreProtect status"
  say "co status"
  sleep 4
  fetch_log "$TMP/nds-boot.log" || true
  grep -i 'coreprotect' "$TMP/nds-boot.log" | tail -8
  echo
  echo "ok: CoreProtect installed and responding. Permissions and purge still pending:"
  echo "  docs/minecraft/minecraft-auditoria.md"
  exit 0
fi

# --------------------------------------------------------------- --rollback
if [ "$ROLLBACK" = 1 ]; then
  [ "$CONFIRM" = 1 ] || die "--rollback requires --sim-eu-sei"
  has_remote "$REMOTE_JAR" || die "$REMOTE_JAR does not exist; nothing to uninstall"
  [ "$(state)" = running ] || die "server is not running (state: $(state))"
  step "shutting down to remove the jar"
  power stop
  STOPPED=1
  wait_state offline 240 || die "did not go offline — nothing was touched"
  step "removing the jar (renaming, not deleting)"
  rename_remote "$REMOTE_JAR" "/plugins/$JAR.failed-$STAMP"
  note "jar saved at /plugins/$JAR.failed-$STAMP"
  note "$REMOTE_DIR/ (config + database) preserved"
  step "bringing it back up"
  t0="$(hms)"
  power start
  wait_state running 180 || { echo "server did not come back — CHECK THE PANEL NOW" >&2; exit 1; }
  wait_done "$TMP/nds-boot.log" "$t0" 420 || die "came up but without 'Done (' — check the log"
  STOPPED=0
  note "server is back, CoreProtect out of boot"
  exit 0
fi

# ----------------------------------------------------------------- --verify
if [ "$VERIFY_ONLY" = 1 ]; then
  step "post-install verification"
  has_remote "$REMOTE_JAR" || die "$REMOTE_JAR is not on the server"
  fetch "$REMOTE_JAR" "$TMP/$JAR.remote"
  sha_remote="$(shasum -a 256 "$TMP/$JAR.remote" | awk '{print $1}')"
  note "jar remoto sha256: $sha_remote"
  [ "$sha_remote" = "$JAR_SHA256" ] || die "remote jar differs from the pinned one"
  fetch "$REMOTE_DIR/config.yml" "$TMP/coreprotect-config.yml.remote"
  if cmp -s "$CONFIG_LOCAL" "$TMP/coreprotect-config.yml.remote"; then
    note "config matches the repo"
  else
    note "server config differs from the repo (manual edit or defaults filled in on first boot)"
  fi
  echo "  files in $REMOTE_DIR:"
  list_remote "$REMOTE_DIR" | sed 's/^/    /'
  say "co status"
  sleep 4
  fetch_log "$TMP/nds-verify.log" || true
  grep -i 'coreprotect' "$TMP/nds-verify.log" | tail -6
  exit 0
fi

step "check mode (nothing was changed)"
note "to install: $0 --install --sim-eu-sei"
