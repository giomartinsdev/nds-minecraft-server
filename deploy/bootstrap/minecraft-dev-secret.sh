#!/bin/bash
# minecraft-dev-secret.sh — sobe o Postgres de DEV, cria o banco/role do
# `minecraft-api-dev` e escreve os dois Secrets do ambiente.
#
# ## O que este script faz e o anterior não fazia
#
# A primeira versão punha `minecraft_dev` DENTRO do `persistence/postgres` (o de
# produção). Funcionava, mas o ambiente de dev dividia `shared_buffers`,
# `pg_hba` e o processo com produção: um teste de carga, um `DROP DATABASE`
# digitado no banco errado ou um restart de troubleshooting alcançavam os
# jogadores. Este script separa o SERVIDOR:
#
#   persistence-dev/postgres-dev     ← o processo, o PVC, a senha
#   applications-dev/minecraft-api-dev  ← quem consome
#
# ## Idempotência, e onde ela PARA
#
# Rodar de novo:
#   - NÃO recria o PVC nem o banco (dados de teste sobrevivem)
#   - NÃO regera as senhas do Postgres (o `initdb` já as gravou em `pg_authid`;
#     trocar o Secret depois deixaria o pod com senha que o banco não aceita)
#   - REGERA a `API_KEY` da API de dev, como o script de produção. É a rotação
#     dele: o Paper de teste precisa ser atualizado junto, senão leva 401.
#
# ## Ordem obrigatória
#
# namespace → PVC/deploy (ArgoCD) → role+database → Secret da API → pod da API.
# O `minecraft-api-dev` depende de um `DATABASE_URL` que só existe depois do
# banco no ar; criar o Secret antes dá um pod que sobe, tenta migrar e falha
# com erro de conexão — que parece rede.
#
# ## Chaves opcionais do Craude
#
# O Secret `minecraft-api-dev` também aceita `AI_KEY` (gateway) e
# `PANEL_TOKEN` (painel da Enxada, read-only). Este script NÃO as gera; ele
# recria o Secret do zero, então reponha as duas depois de rodar. Sem elas a API
# sobe normal e `/v1/craude/ask` fica desligado.
#
# ## Como rodar
#
#   sudo install -m 700 minecraft-dev-secret.sh /usr/local/sbin/minecraft-dev-secret.sh
#   sudo minecraft-dev-secret.sh
set -euo pipefail

K="sudo k3s kubectl"
DEV_NS=applications-dev
PG_NS=persistence-dev
API_NAME=minecraft-api-dev
DB=minecraft_dev
# O role que a API usa NÃO é o `POSTGRES_USER` do initdb.
#
# `POSTGRES_USER` (`minecraft`) vira SUPERUSUÁRIO do cluster — é o que o
# `initdb` faz por definição. Se a API conectasse com ele, um bug de SQL no
# ambiente "de teste" teria `DROP DATABASE` sobre tudo, incluindo o banco de
# produção se um dia os dois compartilharem servidor. `minecraft_api` é um role
# comum, dono do schema, sem `SUPERUSER` e sem `CREATEDB`.
ROLE=minecraft_api
PG_POD=deploy/postgres-dev

echo "=== namespaces ==="
for ns in "$PG_NS" "$DEV_NS"; do
  if $K create ns "$ns" >/dev/null 2>&1; then
    echo "  criado: $ns"
  else
    echo "  já existe: $ns"
  fi
  $K label ns "$ns" app.kubernetes.io/part-of=giomartins --overwrite >/dev/null 2>&1
done

echo
echo "=== imagePullSecret ==="
# O Secret é o MESMO conteúdo, por namespace. Sem ele o pod fica em
# `ImagePullBackOff` num registry privado que responde 200 no `curl` do host.
for ns in "$PG_NS" "$DEV_NS"; do
  if $K -n "$ns" get secret registry-credentials >/dev/null 2>&1; then
    echo "  registry-credentials já existe em $ns"
    continue
  fi
  $K get secret registry-credentials -n applications -o json > /tmp/dev-regcred.json
  python3 - "$ns" > /tmp/dev-regcred-ns.json <<'PY'
import json, sys
d = json.load(open("/tmp/dev-regcred.json"))
d["metadata"] = {"name": "registry-credentials", "namespace": sys.argv[1]}
for k in ("resourceVersion", "uid", "creationTimestamp", "managedFields", "selfLink"):
    d["metadata"].pop(k, None)
json.dump(d, sys.stdout)
PY
  $K apply -f /tmp/dev-regcred-ns.json >/dev/null
  rm -f /tmp/dev-regcred.json /tmp/dev-regcred-ns.json
  echo "  registry-credentials copiado para $ns"
done

echo
echo "=== senha do Postgres de dev ==="
# `openssl rand -hex 24` = 48 caracteres, o mesmo formato da senha do role de
# produção — para os dois Secrets serem comparáveis lado a lado.
if $K -n "$PG_NS" get secret postgres-dev >/dev/null 2>&1; then
  echo "  Secret postgres-dev já existe (senha preservada — o banco já a gravou)"
else
  PG_PW=$(openssl rand -hex 24)
  # `POSTGRES_USER: minecraft` e não `domain`: aqui o banco pertence a um
  # serviço só, então o superusuário do cluster É o dono do banco. O de
  # produção usa `domain` porque serve nove consumidores.
  $K -n "$PG_NS" create secret generic postgres-dev \
    --from-literal=POSTGRES_USER=minecraft \
    --from-literal=POSTGRES_PASSWORD="$PG_PW" \
    --dry-run=client -o yaml | $K apply -f -
  echo "  Secret postgres-dev criado"
fi

echo
echo "=== esperando o postgres-dev subir ==="
# O Deployment vem do ArgoCD (`deploy/apps/persistence-dev/postgres-dev`). Se o
# namespace acabou de nascer, a Application pode ainda não ter sincronizado —
# daí a espera em vez de um erro de "role não criado".
$K -n "$PG_NS" rollout status "$PG_POD" --timeout=180s

PG_USER=$($K -n "$PG_NS" get secret postgres-dev -o jsonpath='{.data.POSTGRES_USER}' | base64 -d)
PG_PW=$($K -n "$PG_NS" get secret postgres-dev -o jsonpath='{.data.POSTGRES_PASSWORD}' | base64 -d)

echo
echo "=== banco e role do serviço ==="
# O `initdb` já criou `minecraft_dev` como owner `$PG_USER`. O que falta é o
# ROLE que o `DATABASE_URL` usa — separado do superusuário para que a API não
# conecte com poder de DROP DATABASE.
EXISTE=$($K -n "$PG_NS" exec "$PG_POD" -- \
  psql -U "$PG_USER" -d "$DB" -tAc "SELECT 1 FROM pg_roles WHERE rolname = '$ROLE'")

API_PW=$(openssl rand -hex 24)

# `NOSUPERUSER NOCREATEDB NOCREATEROLE`: a API não precisa de nenhum dos três.
# `LOGIN` é o único privilégio que ela tem — criar tabela vem do `GRANT` abaixo,
# não de ser poderosa.
if [ -n "$EXISTE" ]; then
  $K -n "$PG_NS" exec "$PG_POD" -- psql -U "$PG_USER" -d "$DB" -v ON_ERROR_STOP=1 \
    -c "ALTER ROLE $ROLE LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD '$API_PW'"
  echo "  role $ROLE já existia (senha rotacionada, privilégios reafirmados)"
else
  $K -n "$PG_NS" exec "$PG_POD" -- psql -U "$PG_USER" -d "$DB" -v ON_ERROR_STOP=1 \
    -c "CREATE ROLE $ROLE LOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE PASSWORD '$API_PW'"
  echo "  role $ROLE criado (sem superusuário)"
fi

# `GRANT ALL ON DATABASE` cobre CONNECT/TEMP/CREATE no database. `ON SCHEMA
# public` é o que permite o `CREATE TABLE` do DDL aplicado no boot — sem ele a
# API sobe, tenta migrar e falha com `permission denied for schema public`.
#
# `ALTER SCHEMA public OWNER` é necessário no Postgres 15+: desde a 15 o schema
# `public` não é mais gravável por `PUBLIC`, e o dono do database não ganha o
# schema de graça. Foi medido: sem esta linha o `goose` do serviço falha.
$K -n "$PG_NS" exec "$PG_POD" -- psql -U "$PG_USER" -d "$DB" -v ON_ERROR_STOP=1 \
  -c "GRANT ALL ON DATABASE $DB TO $ROLE"
$K -n "$PG_NS" exec "$PG_POD" -- psql -U "$PG_USER" -d "$DB" -v ON_ERROR_STOP=1 \
  -c "ALTER SCHEMA public OWNER TO $ROLE"
$K -n "$PG_NS" exec "$PG_POD" -- psql -U "$PG_USER" -d "$DB" -v ON_ERROR_STOP=1 \
  -c "GRANT ALL ON SCHEMA public TO $ROLE"

echo
echo "=== Secret da API de dev ==="
# `-n 32`: 32 bytes em hex = 64 caracteres, o MESMO formato do `X-Api-Key` do
# plugin. Regerada a cada execução — é a rotação.
API_KEY=$(openssl rand -hex 32)
# O host é `postgres-dev`, no namespace `persistence-dev`. Não há alias
# `postgres` aqui de propósito: o nome diz QUAL banco é, e um dev que fala com
# `postgres` (sem sufixo) seria indistinguível de produção no `DATABASE_URL`.
$K -n "$DEV_NS" create secret generic "$API_NAME" \
  --from-literal="DATABASE_URL=postgres://$ROLE:$API_PW@postgres-dev.persistence-dev.svc.cluster.local:5432/$DB?sslmode=disable" \
  --from-literal="API_KEY=$API_KEY" \
  --dry-run=client -o yaml | $K apply -f -

$K -n "$DEV_NS" rollout restart "deploy/$API_NAME" >/dev/null 2>&1 || true

cat <<EOF

Pronto.

  postgres-dev         $PG_NS   (banco $DB, role $ROLE)
  $API_NAME   $DEV_NS   DATABASE_URL + API_KEY

A chave de dev (NÃO abre produção):

  $API_KEY

O Paper de teste aponta para:

  api-url: "https://minecraft-api-dev.giomartins.dev"
  api-key: "$API_KEY"

Se o pod da API ainda não existir (primeiro boot), o manifesto vem pelo
ArgoCD depois do push no branch \`dev\`:

  sudo k3s kubectl -n $DEV_NS get pods
EOF
