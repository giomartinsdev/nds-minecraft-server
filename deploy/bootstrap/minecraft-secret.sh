#!/bin/bash
# minecraft-secret.sh — cria/atualiza o role `minecraft`, o database `minecraft`
# no Postgres do cluster, e os DOIS Secrets que o par minecraft-api + plugin lê:
#
#   prd/nds-minecraft-api  DATABASE_URL, API_KEY
#
# O Paper de produção roda fora do cluster (painel EnxadaHost); a API_KEY
# precisa ser copiada para o plugin no painel quando este script rotacionar.
#
# O `/craude` lê duas chaves OPCIONAIS no Secret da API, que este script NÃO
# gera (são externas):
#
#   AI_KEY       chave do gateway OpenAI-compatible (9router)
#   PANEL_TOKEN  token read-only do painel da Enxada
#
# ATENÇÃO: rodar este script recria o Secret inteiro, então reponha as duas
# depois. Sem elas a API sobe normal e `/v1/craude/ask` fica desligado.
#
# ## Por que um script, e não um Secret derivado
#
# O `sync-app-secrets.sh` deriva Secrets do env de um container Docker homônimo.
# O `minecraft-api` nasceu direto no k8s, então não há container de origem: as
# chaves nascem aqui e é aqui que se vê quais existem e para quê.
#
# ## O database nasce junto com o Secret
#
# `DATABASE_URL` apontando para um database que não existe dá um pod que sobe,
# tenta migrar e falha com erro de conexão — que parece rede, não banco
# ausente. Criar role + database no mesmo passo remove essa ordem errada.
#
# ## A API_KEY e o plugin
#
# A mesma chave vai nos dois lados: `API_KEY` no Secret da API e no config do
# plugin no painel. Ela é REGERADA a cada execução, como no
# `bytebase-secret.sh`: rodar de novo invalida a chave antiga. Depois de rodar,
# a API precisa reler:
#
#   sudo k3s kubectl -n prd rollout restart deploy/nds-minecraft-api
#
# ## Como rodar
#
#   sudo install -m 700 minecraft-secret.sh /usr/local/sbin/minecraft-secret.sh
#   sudo minecraft-secret.sh
#
# Idempotente.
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

# `CREATE DATABASE` não roda dentro de bloco `DO` (não é transacional no
# Postgres), então a checagem e o `CREATE` são comandos separados.
EXISTE=$($K -n "$PG_NS" exec "$PG_POD" -- env PGPASSWORD="$PG_PW" \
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
[ -n "$EXISTE" ] || $K -n "$PG_NS" exec "$PG_POD" -- env PGPASSWORD="$PG_PW" \
  psql -U "$PG_USER" -d domain -v ON_ERROR_STOP=1 \
    -c "CREATE DATABASE $DB OWNER $ROLE"

# O banco é do serviço: ele aplica o próprio DDL no boot. O role só precisa
# poder criar tabela no database dele — não precisa superusuário.
$K -n "$PG_NS" exec "$PG_POD" -- env PGPASSWORD="$PG_PW" \
  psql -U "$PG_USER" -d domain -v ON_ERROR_STOP=1 \
    -c "GRANT ALL ON DATABASE $DB TO $ROLE"

# Preserva as chaves externas já existentes (AI_KEY, PANEL_TOKEN, REDIS_URL,
# CRAUDE_API_KEY) para não desligar o /craude nem a integração com o gio-redis.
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

Secret aplicado em $NS:
  $API_NAME    DATABASE_URL, API_KEY

Database + role \`$DB\` prontos em $PG_NS.

Para a API reler a chave nova:

  sudo k3s kubectl -n $NS rollout restart deploy/$API_NAME

O Paper de produção roda no painel EnxadaHost; copie o novo API_KEY de
`$NS/$API_NAME` para o config do plugin no painel, sem imprimir o valor.
EOF
