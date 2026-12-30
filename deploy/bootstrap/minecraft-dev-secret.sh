#!/bin/bash
# minecraft-dev-secret.sh — brings up the DEV Postgres, creates the
# `minecraft-api-dev` database/role and writes the two Secrets for the environment.
#
# ## What this script does that the previous one did not
#
# The first version put `minecraft_dev` INSIDE `persistence/postgres` (the
# production one). It worked, but the dev environment shared `shared_buffers`,
# `pg_hba` and the process with production: a load test, a `DROP DATABASE`
# typed into the wrong database or a troubleshooting restart could reach
# players. This script separates the SERVER:
#
#   dev/gio-postgres              ← the process, the PVC, the password
#   dev/nds-minecraft-api-dev     ← who consumes it
#
# ## Idempotence, and where it STOPS
#
# Running it again:
#   - does NOT recreate the PVC or the database (test data survives)
#   - does NOT regenerate the Postgres passwords (the `initdb` already wrote them into `pg_authid`;
#     changing the Secret afterwards would leave the pod with a password the database does not accept)
#   - REGENERATES the dev API `API_KEY`, like the production script. That is its
#     rotation: the test Paper must be updated along with it, otherwise it gets 401.
#
# ## Mandatory order
#
# namespace → PVC/deploy (ArgoCD) → role+database → API Secret → API pod.
# `minecraft-api-dev` depends on a `DATABASE_URL` that only exists after the
# database is up; creating the Secret first gives a pod that comes up, tries to migrate and fails
# with a connection error — which looks like a network problem.
#
# ## Optional AI assistant keys
#
# The `minecraft-api-dev` Secret also accepts `AI_KEY` (gateway) and
# `PANEL_TOKEN` (Enxada panel, read-only). This script does NOT generate them; it
# recreates the Secret from scratch, so restore both after running. Without them the API
# comes up normally and `/v1/craude/ask` stays off.
#
# ## How to run
#
#   sudo install -m 700 minecraft-dev-secret.sh /usr/local/sbin/minecraft-dev-secret.sh
#   sudo minecraft-dev-secret.sh
set -euo pipefail

K="sudo k3s kubectl"
DEV_NS=dev
PG_NS=dev
API_NAME=nds-minecraft-api-dev
DB=minecraft_dev
# The role the API uses is NOT initdb's `POSTGRES_USER`.
#
# `POSTGRES_USER` (`minecraft`) becomes the cluster SUPERUSER — that is what
# `initdb` does by definition. If the API connected with it, a SQL bug in the
# "test" environment would have `DROP DATABASE` over everything, including the
# production database if the two ever shared a server. `minecraft_api` is a regular
# role, schema owner, without `SUPERUSER` and without `CREATEDB`.
ROLE=minecraft_api
PG_POD=deploy/gio-postgres
PG_SECRET=gio-postgres

echo "=== namespace ==="
if $K create ns "$DEV_NS" >/dev/null 2>&1; then
  echo "  created: $DEV_NS"
else
  echo "  already exists: $DEV_NS"
fi
$K label ns "$DEV_NS" app.kubernetes.io/part-of=giomartins --overwrite >/dev/null 2>&1

echo
echo "=== imagePullSecret ==="
# The Secret is the SAME content, per namespace. Without it the pod stays in
# `ImagePullBackOff` on a private registry that answers 200 to the host's `curl`.
if $K -n "$DEV_NS" get secret registry-credentials >/dev/null 2>&1; then
  echo "  registry-credentials already exists in $DEV_NS"
else
  $K get secret registry-credentials -n prd -o json > /tmp/dev-regcred.json
  python3 - "$DEV_NS" > /tmp/dev-regcred-ns.json <<'PY'
import json, sys
d = json.load(open("/tmp/dev-regcred.json"))
d["metadata"] = {"name": "registry-credentials", "namespace": sys.argv[1]}
for k in ("resourceVersion", "uid", "creationTimestamp", "managedFields", "selfLink"):
    d["metadata"].pop(k, None)
json.dump(d, sys.stdout)
PY
  $K apply -f /tmp/dev-regcred-ns.json >/dev/null
  rm -f /tmp/dev-regcred.json /tmp/dev-regcred-ns.json
  echo "  registry-credentials copied to $DEV_NS"
fi

echo
echo "=== waiting for gio-postgres to come up ==="
# The Deployment comes from ArgoCD (`gio-postgres-dev`). If the namespace just
# came up, the Application may not have synced yet — hence the wait instead
# of a "role not created" error.
$K -n "$PG_NS" rollout status "$PG_POD" --timeout=180s

PG_USER=$($K -n "$PG_NS" get secret "$PG_SECRET" -o jsonpath='{.data.POSTGRES_USER}' | base64 -d)
PG_PW=$($K -n "$PG_NS" get secret "$PG_SECRET" -o jsonpath='{.data.POSTGRES_PASSWORD}' | base64 -d)

echo
echo "=== service database and role ==="
# `initdb` already created `minecraft_dev` with owner `$PG_USER`. What is missing is the
# ROLE that `DATABASE_URL` uses — separate from the superuser so the API does not
# connect with DROP DATABASE power.
EXISTS=$($K -n "$PG_NS" exec "$PG_POD" -- \
  env PGPASSWORD="$PG_PW" psql -U "$PG_USER" -d "$DB" -tAc "SELECT 1 FROM pg_roles WHERE rolname = '$ROLE'")

API_PW=$(openssl rand -hex 24)

# `NOSUPERUSER NOCREATEDB NOCREATEROLE`: the API needs none of the three.
# `LOGIN` is the only privilege it has — creating tables comes from the `GRANT` below,
# not from being powerful.
if [ -n "$EXISTS" ]; then
  $K -n "$PG_NS" exec "$PG_POD" -- env PGPASSWORD="$PG_PW" psql -U "$PG_USER" -d "$DB" -v ON_ERROR_STOP=1 \
    -c "ALTER ROLE $ROLE LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD '$API_PW'"
  echo "  role $ROLE already existed (password rotated, privileges reaffirmed)"
else
  $K -n "$PG_NS" exec "$PG_POD" -- env PGPASSWORD="$PG_PW" psql -U "$PG_USER" -d "$DB" -v ON_ERROR_STOP=1 \
    -c "CREATE ROLE $ROLE LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD '$API_PW'"
  echo "  role $ROLE created (non-superuser)"
fi

# `GRANT ALL ON DATABASE` covers CONNECT/TEMP/CREATE on the database. `ON SCHEMA
# public` is what allows the `CREATE TABLE` from the DDL applied at boot — without it the
# API comes up, tries to migrate and fails with `permission denied for schema public`.
#
# `ALTER SCHEMA public OWNER` is required on Postgres 15+: since 15 the `public`
# schema is no longer writable by `PUBLIC`, and the database owner does not get the
# schema for free. Measured: without this line the service's `goose` fails.
$K -n "$PG_NS" exec "$PG_POD" -- env PGPASSWORD="$PG_PW" psql -U "$PG_USER" -d "$DB" -v ON_ERROR_STOP=1 \
  -c "GRANT ALL ON DATABASE $DB TO $ROLE"
$K -n "$PG_NS" exec "$PG_POD" -- env PGPASSWORD="$PG_PW" psql -U "$PG_USER" -d "$DB" -v ON_ERROR_STOP=1 \
  -c "ALTER SCHEMA public OWNER TO $ROLE"
$K -n "$PG_NS" exec "$PG_POD" -- env PGPASSWORD="$PG_PW" psql -U "$PG_USER" -d "$DB" -v ON_ERROR_STOP=1 \
  -c "GRANT ALL ON SCHEMA public TO $ROLE"

echo
echo "=== dev API Secret ==="
# `-n 32`: 32 bytes in hex = 64 characters, the SAME format as the plugin's
# `X-Api-Key`. Regenerated on every run — that is the rotation.
API_KEY=$(openssl rand -hex 32)
# Preserves the existing external keys (AI_KEY, PANEL_TOKEN, REDIS_URL,
# CRAUDE_API_KEY) so the AI assistant and the gio-redis integration are not disabled.
EXTRA_ARGS=()
HAS_REDIS=0
for key in AI_KEY PANEL_TOKEN REDIS_URL CRAUDE_API_KEY; do
  raw=$($K -n "$DEV_NS" get secret "$API_NAME" -o jsonpath="{.data.$key}" 2>/dev/null || true)
  if [ -n "$raw" ]; then
    val=$(printf '%s' "$raw" | base64 -d)
    if [ -n "$val" ]; then
      EXTRA_ARGS+=("--from-literal=$key=$val")
      [ "$key" = REDIS_URL ] && HAS_REDIS=1
    fi
  fi
done
if [ "$HAS_REDIS" = 0 ]; then
  REDIS_PW=$($K -n "$DEV_NS" get secret gio-redis -o jsonpath='{.data.REDIS_PASSWORD}' | base64 -d)
  EXTRA_ARGS+=("--from-literal=REDIS_URL=redis://:$REDIS_PW@gio-redis.dev.svc.cluster.local:6379/13")
fi
# The host is `gio-postgres` in the `dev` namespace, database `minecraft_dev`.
$K -n "$DEV_NS" create secret generic "$API_NAME" \
  --from-literal="DATABASE_URL=postgres://$ROLE:$API_PW@gio-postgres.dev.svc.cluster.local:5432/$DB?sslmode=disable" \
  --from-literal="API_KEY=$API_KEY" \
  "${EXTRA_ARGS[@]}" \
  --dry-run=client -o yaml | $K apply -f -

$K -n "$DEV_NS" rollout restart "deploy/$API_NAME" >/dev/null 2>&1 || true

cat <<EOF

Done.

  gio-postgres         $PG_NS   (database $DB, role $ROLE)
  $API_NAME   $DEV_NS   DATABASE_URL + API_KEY

The dev key (does NOT open production):

  $API_KEY

The test Paper points to:

  api-url: "https://minecraft-api-dev.giomartins.dev"
  api-key: "$API_KEY"

If the API pod does not exist yet (first boot), the manifest comes from
ArgoCD after pushing to the \`dev\` branch:

  sudo k3s kubectl -n $DEV_NS get pods
EOF
