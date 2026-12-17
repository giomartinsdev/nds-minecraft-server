#!/bin/bash
# minecraft-secret.sh — cria/atualiza o role `minecraft`, o database `minecraft`
# no Postgres do cluster, e os DOIS Secrets que o par minecraft-api + plugin lê:
#
#   applications/minecraft-api  DATABASE_URL, API_KEY
#   applications/minecraft      MC_API_KEY, RCON_PASSWORD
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
# A mesma chave vai nos dois lados: `API_KEY` no Secret da API, e `MC_API_KEY`
# no Secret do servidor. O initContainer do Deployment `minecraft` reescreve
# `plugins/NascerDoSol/config.yml` a cada boot com o valor corrente, então uma
# chave rotacionada aqui chega no próximo restart — sem editar arquivo no PVC.
#
# Ela é REGERADA a cada execução, como no `bytebase-secret.sh`: rodar de novo
# invalida a chave antiga. Depois de rodar, os dois pods precisam reler:
#
#   sudo k3s kubectl -n applications rollout restart deploy/minecraft-api
#   sudo k3s kubectl -n applications rollout restart deploy/minecraft
#
# ## RCON_PASSWORD
#
# Usado pelo servidor de jogo (`ENABLE_RCON`). Não vai para lugar nenhum fora do
# cluster — o RCON escuta em `localhost` dentro do pod.
#
# Ela também é REGERADA a cada execução. Se só a API_KEY fosse rotacionada, o
# servidor ficaria com a senha antiga e o `kubectl exec` de administração
# passaria a falhar em silêncio.
#
# ## Como rodar
#
#   sudo install -m 700 minecraft-secret.sh /usr/local/sbin/minecraft-secret.sh
#   sudo minecraft-secret.sh
#
# Idempotente.
set -euo pipefail

K="sudo k3s kubectl"
NS=applications
PG_NS=persistence
API_NAME=minecraft-api
SERVER_NAME=minecraft
DB=minecraft
ROLE=minecraft

API_KEY=$(openssl rand -hex 32)
DB_PW=$(openssl rand -hex 24)
RCON_PW=$(openssl rand -hex 24)

# `CREATE DATABASE` não roda dentro de bloco `DO` (não é transacional no
# Postgres), então a checagem e o `CREATE` são comandos separados.
EXISTE=$($K -n "$PG_NS" exec deploy/postgres -- \
  psql -U domain -d domain -tAc "SELECT 1 FROM pg_database WHERE datname = '$DB'")
$K -n "$PG_NS" exec deploy/postgres -- \
  psql -U domain -d domain -v ON_ERROR_STOP=1 \
    -c "DO \$\$ BEGIN
          IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = '$ROLE') THEN
            CREATE ROLE $ROLE LOGIN PASSWORD '$DB_PW';
          ELSE
            ALTER ROLE $ROLE PASSWORD '$DB_PW';
          END IF;
        END \$\$;"
[ -n "$EXISTE" ] || $K -n "$PG_NS" exec deploy/postgres -- \
  psql -U domain -d domain -v ON_ERROR_STOP=1 \
    -c "CREATE DATABASE $DB OWNER $ROLE"

# O banco é do serviço: ele aplica o próprio DDL no boot. O role só precisa
# poder criar tabela no database dele — não precisa superusuário.
$K -n "$PG_NS" exec deploy/postgres -- \
  psql -U domain -d domain -v ON_ERROR_STOP=1 \
    -c "GRANT ALL ON DATABASE $DB TO $ROLE"

$K -n "$NS" create secret generic "$API_NAME" \
  --from-literal="DATABASE_URL=postgres://$ROLE:$DB_PW@postgres:5432/$DB?sslmode=disable" \
  --from-literal="API_KEY=$API_KEY" \
  --dry-run=client -o yaml | $K apply -f -

$K -n "$NS" create secret generic "$SERVER_NAME" \
  --from-literal="MC_API_KEY=$API_KEY" \
  --from-literal="RCON_PASSWORD=$RCON_PW" \
  --dry-run=client -o yaml | $K apply -f -

cat <<EOF

Secrets aplicados em $NS:
  $API_NAME    DATABASE_URL, API_KEY
  $SERVER_NAME MC_API_KEY, RCON_PASSWORD

Database + role \`$DB\` prontos em $PG_NS.

Para os dois lados relerem as chaves novas:

  sudo k3s kubectl -n $NS rollout restart deploy/$API_NAME
  sudo k3s kubectl -n $NS rollout restart deploy/$SERVER_NAME

Se o servidor ainda não tem PVC restaurado, rode ANTES o restore:

  ./minecraft-restore.sh <backup.tar.gz>
EOF
