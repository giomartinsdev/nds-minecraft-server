#!/bin/bash
# minecraft-secret.sh — creates/updates the `minecraft` role, the `minecraft` database
# in the cluster Postgres, and the TWO Secrets that the minecraft-api + plugin pair reads:
#
#   prd/nds-minecraft-api  DATABASE_URL, API_KEY
#
# The production Paper runs outside the cluster (EnxadaHost panel); the API_KEY
# must be copied to the plugin in the panel when this script rotates it.
#
# `/nds ai` reads two OPTIONAL keys in the API Secret, which this script does NOT
# generate (they are external):
#
#   AI_KEY       OpenAI-compatible gateway key (9router)
#   PANEL_TOKEN  read-only token for the Enxada panel
#
# WARNING: running this script recreates the entire Secret, so restore the two
# afterwards. Without them the API comes up normally and `/v1/craude/ask` stays off.
#
# ## Why a script, and not a derived Secret
#
# `sync-app-secrets.sh` derives Secrets from the env of a homonymous Docker container.
# `minecraft-api` was born directly in k8s, so there is no source container: the
# keys are born here and here is where you see which ones exist and what for.
#
# ## The database is born together with the Secret
#
# `DATABASE_URL` pointing to a database that does not exist gives a pod that comes up,
# tries to migrate and fails with a connection error — which looks like a network
# problem, not a missing database. Creating role + database in the same step removes that wrong order.
#
# ## API_KEY and the plugin
#
# The same key goes on both sides: `API_KEY` in the API Secret and in the plugin
# config in the panel. It is REGENERATED on every run, like in
# `bytebase-secret.sh`: running again invalidates the old key. After running,
# the API needs to reread it:
#
#   sudo k3s kubectl -n prd rollout restart deploy/nds-minecraft-api
#
# ## How to run
#
#   sudo install -m 700 minecraft-secret.sh /usr/local/sbin/minecraft-secret.sh
#   sudo minecraft-secret.sh
#
# Idempotent.
set -euo pipefail

K="sudo k3s kubectl"
NS=prd
PG_NS=prd
PG_POD=deploy/gio-postgres
PG_SECRET=gio-postgres
API_NAME=nds-minecraft-api
DB=minecraft
ROLE=minecraft

PG_USER=$($K -n "$PG_NS" get secret "$PG_SECRET" -o jsonpath='{.data.POSTGRES_USER}' | base64 -d)
PG_PW=$($K -n "$PG_NS" get secret "$PG_SECRET" -o jsonpath='{.data.POSTGRES_PASSWORD}' | base64 -d)

API_KEY=$(openssl rand -hex 32)
DB_PW=$(openssl rand -hex 24)

# `CREATE DATABASE` does not run inside a `DO` block (it is not transactional in
# Postgres), so the check and the `CREATE` are separate commands.
EXISTS=$($K -n "$PG_NS" exec "$PG_POD" -- env PGPASSWORD="$PG_PW" \
  psql -U "$PG_USER" -d domain -tAc "SELECT 1 FROM pg_database WHERE datname = '$DB'")
$K -n "$PG_NS" exec "$PG_POD" -- env PGPASSWORD="$PG_PW" \
  psql -U "$PG_USER" -d domain -v ON_ERROR_STOP=1 \
    -c "DO \$\$ BEGIN
          IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '$ROLE') THEN
            CREATE ROLE $ROLE LOGIN PASSWORD '$DB_PW';
          ELSE
            ALTER ROLE $ROLE PASSWORD '$DB_PW';
          END IF;
        END \$\$;"
[ -n "$EXISTS" ] || $K -n "$PG_NS" exec "$PG_POD" -- env PGPASSWORD="$PG_PW" \
  psql -U "$PG_USER" -d domain -v ON_ERROR_STOP=1 \
    -c "CREATE DATABASE $DB OWNER $ROLE"

# The database belongs to the service: it applies its own DDL at boot. The role only needs
# to be able to create tables in its database — it does not need a superuser.
$K -n "$PG_NS" exec "$PG_POD" -- env PGPASSWORD="$PG_PW" \
  psql -U "$PG_USER" -d domain -v ON_ERROR_STOP=1 \
    -c "GRANT ALL ON DATABASE $DB TO $ROLE"

# Preserves the existing external keys (AI_KEY, PANEL_TOKEN, REDIS_URL,
# CRAUDE_API_KEY) so the AI assistant and the gio-redis integration are not disabled.
EXTRA_ARGS=()
HAS_REDIS=0
for key in AI_KEY PANEL_TOKEN REDIS_URL CRAUDE_API_KEY; do
  raw=$($K -n "$NS" get secret "$API_NAME" -o jsonpath="{.data.$key}" 2>/dev/null || true)
  if [ -n "$raw" ]; then
    val=$(printf '%s' "$raw" | base64 -d)
    if [ -n "$val" ]; then
      EXTRA_ARGS+=("--from-literal=$key=$val")
      [ "$key" = REDIS_URL ] && HAS_REDIS=1
    fi
  fi
done
if [ "$HAS_REDIS" = 0 ]; then
  REDIS_PW=$($K -n "$NS" get secret gio-redis -o jsonpath='{.data.REDIS_PASSWORD}' | base64 -d)
  EXTRA_ARGS+=("--from-literal=REDIS_URL=redis://:$REDIS_PW@gio-redis.prd.svc.cluster.local:6379/12")
fi

$K -n "$NS" create secret generic "$API_NAME" \
  --from-literal="DATABASE_URL=postgres://$ROLE:$DB_PW@gio-postgres.prd.svc.cluster.local:5432/$DB?sslmode=disable" \
  --from-literal="API_KEY=$API_KEY" \
  "${EXTRA_ARGS[@]}" \
  --dry-run=client -o yaml | $K apply -f -

cat <<EOF

Secret applied in $NS:
  $API_NAME    DATABASE_URL, API_KEY

Database + role \`$DB\` ready in $PG_NS.

To make the API reread the new key:

  sudo k3s kubectl -n $NS rollout restart deploy/$API_NAME

The production Paper runs on the EnxadaHost panel; copy the new API_KEY from
`$NS/$API_NAME` to the plugin config in the panel, without printing the value.
EOF
