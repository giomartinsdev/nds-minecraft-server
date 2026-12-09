#!/bin/bash
# minecraft-move-dev.sh — copia o mundo do servidor de PRODUÇÃO para o PVC do
# servidor em `applications-dev`.
#
# ## Por que um script, e não um `kubectl cp`
#
# `kubectl cp` passa por `tar` dentro do pod e por um stream da API: 5 GB de
# mundo levariam muito tempo, e um pod reiniciando no meio deixaria um tar
# truncado sem aviso. Aqui a cópia é no HOST (`cp -a` entre dois diretórios do
# `local-path`), que é rápida e verificável por tamanho e contagem.
#
# ## A ordem, e o que cada passo protege
#
#   1. confere que NENHUM pod do jogo está rodando (os dois lados em 0)
#      → um Paper escrevendo em `level.dat` durante a cópia produz um mundo
#        que abre corrompido, e o erro aparece dias depois
#   2. copia `SRC/.` → `DST/`
#      → `/.` copia o CONTEÚDO; sem isso ficaria `DST/<uuid>/...` e o jogo
#        geraria um mundo novo por cima
#   3. confere tamanho e contagem de playerdata dos dois lados
#      → `cp` não falha por corrupção silenciosa; a contagem é o que prova
#   4. só então o `replicas: 1` sobe o pod (commit separado, à mão)
#
# ## O original NÃO é apagado
#
# O PVC `applications/minecraft-data` continua existindo e intacto depois
# disto. Ele só é removido quando o servidor em dev estiver no ar com jogadores
# entrando — aí sim é lixo. Apagar antes seria trocar a única cópia do mundo por
# uma suspeita.
#
# ## Uso
#
#   sudo ./minecraft-move-dev.sh
set -uo pipefail

K="sudo k3s kubectl"
SRC_NS=applications
DST_NS=applications-dev
PVC=minecraft-data

echo "=== 1. nenhum pod do jogo rodando ==="
for ns in "$SRC_NS" "$DST_NS"; do
  n=$($K -n "$ns" get pods -l app.kubernetes.io/name=minecraft --no-headers 2>/dev/null | grep -c Running)
  echo "  $ns: $n pod(s) Running"
  if [ "$n" != "0" ]; then
    echo "ERRO: há servidor rodando em $ns. Pare antes de copiar (replicas: 0 no git)." >&2
    exit 1
  fi
done

echo
echo "=== 2. caminhos dos PVs ==="
# O caminho do PV contém o uid do PVC — um uuid que muda a cada recriação.
# Montar a string à mão daria um diretório inexistente, e `cp` criaria um novo,
# silenciosamente vazio.
pega() {
  $K get pv -o jsonpath="{range .items[*]}{.spec.claimRef.namespace}/{.spec.claimRef.name}{\" \"}{.spec.local.path}{\"\n\"}{end}" \
    | awk -v alvo="$1/$PVC" '$1==alvo {print $2}'
}

SRC=$(pega "$SRC_NS")
DST=$(pega "$DST_NS")

[ -n "$SRC" ] || { echo "ERRO: não achei o PV de $SRC_NS/$PVC (está Bound?)" >&2; exit 1; }
[ -n "$DST" ] || { echo "ERRO: não achei o PV de $DST_NS/$PVC. O PVC de dev foi criado?" >&2; exit 1; }

echo "  origem : $SRC"
echo "  destino: $DST"

if [ "$SRC" = "$DST" ]; then
  echo "ERRO: origem e destino são o mesmo caminho" >&2; exit 1
fi

# O destino tem que estar vazio: um `cp -a` por cima de um mundo já gerado
# misturaria dois mundos, e o `level.dat` de um apontaria para regiões de outro.
if [ -n "$(ls -A "$DST" 2>/dev/null)" ]; then
  echo "ERRO: o destino não está vazio. Se o pod de dev já subiu, ele gerou um"
  echo "mundo novo — apague o PVC e recrie antes de copiar." >&2
  ls -la "$DST" | head -5 >&2
  exit 1
fi

echo
echo "=== 3. espaço ==="
TAM_SRC=$(du -sb "$SRC" | cut -f1)
LIVRE=$(df -B1 --output=avail /var/lib/rancher/k3s/storage | tail -1 | tr -d ' ')
echo "  origem: $((TAM_SRC/1024/1024)) MiB · livre: $((LIVRE/1024/1024)) MiB"
if [ "$LIVRE" -lt "$TAM_SRC" ]; then
  echo "ERRO: espaço insuficiente para a cópia" >&2; exit 1
fi

echo
echo "=== 4. copiando ==="
date -u
cp -a "$SRC/." "$DST/" || { echo "ERRO na cópia" >&2; exit 1; }
date -u

echo
echo "=== 5. conferindo ==="
TAM_DST=$(du -sb "$DST" | cut -f1)
echo "  bytes  origem=$TAM_SRC  destino=$TAM_DST"
[ "$TAM_SRC" = "$TAM_DST" ] || { echo "ERRO: tamanhos diferentes" >&2; exit 1; }

JOG_SRC=$(ls "$SRC/world/players/data" 2>/dev/null | wc -l)
JOG_DST=$(ls "$DST/world/players/data" 2>/dev/null | wc -l)
echo "  playerdata origem=$JOG_SRC destino=$JOG_DST"
[ "$JOG_SRC" = "$JOG_DST" ] || { echo "ERRO: contagem de playerdata diferente" >&2; exit 1; }

[ -f "$DST/world/level.dat" ] || { echo "ERRO: destino sem world/level.dat — o mundo não veio" >&2; exit 1; }

cat <<EOF

Cópia conferida: $JOG_SRC jogadores, mundo em $DST.

O PVC de $SRC_NS continua intacto — é o rollback.

Próximo passo (à mão, no git):

  deploy/apps/applications-dev/minecraft-live/deployment.yaml:  replicas: 0 → 1

E, SÓ DEPOIS de o servidor subir em dev e jogadores entrarem:

  - deploy/apps/applications/minecraft/  (remover o diretório)
  - o PVC applications/minecraft-data (apagar o PV/PVC à mão)
EOF
