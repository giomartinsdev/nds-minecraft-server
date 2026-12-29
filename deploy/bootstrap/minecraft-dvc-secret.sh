#!/bin/bash
# minecraft-dvc-secret.sh — writes the Discord bot token and voice channel into
# the `minecraft` Secret, which the game server's initContainer reads to write
# the voicechat-discord (DVC) `config.yml`.
#
# ## Why a separate script from `minecraft-secret.sh`
#
# That script REGENERATES `API_KEY` and `RCON_PASSWORD` on every run, on purpose
# (rotating is its goal). Running it just to add two keys
# would take the API down until restart and change the RCON password from under
# whoever was using it. This one does NOT touch anything that already exists: it reads the
# Secret, adds `DVC_BOT_TOKEN` and `DVC_VOICE_CHANNEL`, and reapplies it.
#
# ## Usage
#
#   sudo install -m 700 minecraft-dvc-secret.sh /usr/local/sbin/minecraft-dvc-secret.sh
#   sudo minecraft-dvc-secret.sh <BOT_TOKEN> <VOICE_CHANNEL_ID>
#
# The channel is the NUMERIC ID (right-click the channel in Discord with
# developer mode enabled → "Copy Channel ID"). A name like `#voice` does not
# work: DVC compares against the channel id.
#
# ## Idempotent
#
# Running again with the same values rewrites the same content. Running with
# new values swaps both and the pod's next boot already uses them.
#
# ## Without the values, the server does not break
#
# The `optional: true` key in the Deployment lets the pod come up even when the two
# do not exist: DVC logs "Failed to load a bot, missing token property" and the voice
# screen stays in the "bridge is not installed" state. Filling them in is what turns it on.
set -euo pipefail

K="sudo k3s kubectl"
NS=dev
SECRET=nds-minecraft

if [ "$#" -ne 2 ]; then
  echo "usage: $0 <BOT_TOKEN> <VOICE_CHANNEL_ID>" >&2
  echo "  e.g.: $0 'MTIzNDU2.Nzg5.abc...' 123456789012345678" >&2
  exit 1
fi

TOKEN="$1"
CHANNEL="$2"

# A Discord bot token has three dot-separated parts; a channel id
# is digits only. Rejecting here avoids writing a value that DVC silently
# discards at boot — the symptom would be "the bridge does not connect" with no error on screen.
if ! printf '%s' "$TOKEN" | grep -qE '^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$'; then
  echo "ERROR: this does not look like a Discord bot token (expected a.b.c)" >&2
  exit 1
fi
if ! printf '%s' "$CHANNEL" | grep -qE '^[0-9]+$'; then
  echo "ERROR: the voice channel must be the numeric ID, not the name" >&2
  exit 1
fi

# `--dry-run=client` + `apply` keeps the other Secret keys: the object is
# rewritten with whatever is in this yaml. That is why the existing ones are read
# BEFORE and repeated — a `create secret` with only the new keys would erase
# `MC_API_KEY` and the entire server would lose its menu.
MC_API_KEY=$($K -n "$NS" get secret "$SECRET" -o jsonpath='{.data.MC_API_KEY}' | base64 -d)
RCON_PASSWORD=$($K -n "$NS" get secret "$SECRET" -o jsonpath='{.data.RCON_PASSWORD}' | base64 -d)
CRAUDE_API_KEY=$($K -n "$NS" get secret "$SECRET" -o jsonpath='{.data.CRAUDE_API_KEY}' | base64 -d 2>/dev/null || true)

EXTRA_ARGS=()
if [ -n "$CRAUDE_API_KEY" ]; then
  EXTRA_ARGS+=("--from-literal=CRAUDE_API_KEY=$CRAUDE_API_KEY")
fi

$K -n "$NS" create secret generic "$SECRET" \
  --from-literal="MC_API_KEY=$MC_API_KEY" \
  --from-literal="RCON_PASSWORD=$RCON_PASSWORD" \
  --from-literal="DVC_BOT_TOKEN=$TOKEN" \
  --from-literal="DVC_VOICE_CHANNEL=$CHANNEL" \
  "${EXTRA_ARGS[@]}" \
  --dry-run=client -o yaml | $K apply -f -

cat <<EOF

Secret \`$SECRET\` in $NS updated:
  DVC_BOT_TOKEN      (bot token)
  DVC_VOICE_CHANNEL  $CHANNEL

The other keys (MC_API_KEY, RCON_PASSWORD) were preserved.

The initContainer rewrites \`plugins/voicechat-discord/config.yml\` on the next
boot, so restart the pod for it to take effect:

  sudo k3s kubectl -n $NS rollout restart deploy/nds-minecraft-server

The DVC log should show the bot joining the channel:

  sudo k3s kubectl -n $NS logs deploy/nds-minecraft-server -c minecraft | grep -i voicechat-discord

If "Failed to load a bot" appears, the token or the channel is wrong — not the
plugin.
EOF
