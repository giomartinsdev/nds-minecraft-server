#!/bin/bash
# minecraft-restore.sh — restaura o backup de um servidor Paper no PVC do cluster.
#
# ## Para que existe
#
# O servidor do provedor terceiro (Pterodactyl) parou e o backup veio como um
# `.tar.gz` do diretório de trabalho inteiro: mundo de ~4,7 GB, ~20 plugins,
# `server.properties`, `logs/`, e o jar do Paper. Este script leva esse tar para
# dentro do PVC `minecraft-data` sem passar por Docker, sem `scp` para o host e
# sem montar caminho de PV à mão.
#
# ## Por que um pod efêmero, e não extrair no host
#
# O PVC é `local-path`, então o caminho do PV existe no host e daria para copiar
# com `cp`. Mas o caminho contém o uid do PVC (muda a cada recriação), e quem
# roda isto pode não estar no host — o backup está na máquina do operador. Um
# pod com o PVC montado resolve os dois: o `kubectl` fala com o cluster de
# qualquer lugar, e o pod enxerga o volume no ponto de montagem certo.
#
# O tar é streamado pelo `kubectl exec -i`: 3 GB passam pelo mesmo túnel SSH que
# o operador já usa. Não há cópia intermediária em lugar nenhum.
#
# ## Por que extrai para `.restore-tmp` antes de mover
#
# Uma queda de rede no meio do stream deixaria `/data` pela metade — e o boot
# seguinte leria um mundo truncado como se fosse o mundo. Extraindo num
# diretório à parte: (1) uma falha deixa `/data` ainda vazio e o script pode ser
# rodado de novo; (2) o `mv` final é rename dentro do mesmo filesystem, sem
# copiar 4,7 GB.
#
# ## O que NÃO é restaurado, e por quê
#
#   server.jar, server.jar.old, versions/, libraries/, cache/
#       O Paper é gerenciado pela imagem (`TYPE=PAPER`, `PAPER_BUILD`), que
#       baixa e limpa as próprias bibliotecas. Um jar velho restaurado só
#       disputaria espaço com o que o entrypoint vai instalar.
#   logs/, crash-reports/
#       Diário de bordo do servidor antigo, não estado. Fica no backup original
#       se alguém precisar.
#   neoforge-*.jar, neoforge-*.log
#       Resíduo de uma tentativa de rodar NeoForge que nunca vingou: o servidor
#       que gerou o backup é Paper 26.3 (`logs/latest.log`). O instalador é
#       centenas de MB de nada.
#
# ## O que ele conserta no caminho
#
#   - `world/session.lock` (trava de sessão do processo antigo)
#   - `server-port` para 25565 (o provedor usava 26179, o DNS dos jogadores não)
#   - jars de plugin corrompidos, movidos para `plugins/.quarantine/`
#   - dono dos arquivos para 1000:1000 (o uid do `minecraft` na imagem), para o
#     boot não gastar minutos em `chown -R` de 4,7 GB
#
# ## Uso
#
#   ./minecraft-restore.sh ~/Downloads/backup.tar.gz
#   ./minecraft-restore.sh backup.tar.gz --sha256 <sha do tar>
#   ./minecraft-restore.sh backup.tar.gz --now     # escala para 1 no fim
#   ./minecraft-restore.sh backup.tar.gz --sandbox # restaura no minecraft-nds-dev
#
# `--sandbox` é o clone de produção para testar plugin: PVC `minecraft-test-data`
# (o PVC manteve o nome antigo — tem dado dentro, renomear o PVC é recriá-lo),
# pod `minecraft-nds-dev` e namespace `applications-dev`. Ele usa a API de DEV no
# `/nds`, então nada do que for testado ali toca o banco dos jogadores — é o
# mesmo backup, com um destino descartável.
#
# `--now` é para conferir na hora. O `replicas: 1` que MANDA é o do git: com
# `replicas: 0` no manifesto, o `selfHeal` do ArgoCD devolve para 0 em minutos,
# e o servidor cai. Commite primeiro (ver a saída do script).
#
# Idempotente por segurança, não por conveniência: com `/data` já povoado ele
# recusa, a não ser com `--force`, que apaga o volume antes. Num mundo de 4,7 GB
# "restaurar por cima" é como se perde dado.
set -euo pipefail

# Os nomes dependem do ALVO, então entram depois do parse das flags. Os padrões
# são o servidor de produção (PVC `minecraft-data`, namespace `applications`).
NS=applications
PVC=minecraft-data
POD=minecraft-restore
DEPLOY=minecraft
SANDBOX=0

TAR=""
SHA=""
FORCE=0
NOW=0

while [ $# -gt 0 ]; do
  case "$1" in
    --sha256) SHA="${2:?--sha256 precisa de um valor}"; shift 2 ;;
    --force)  FORCE=1; shift ;;
    --now)    NOW=1; shift ;;
    --sandbox) SANDBOX=1; shift ;;
    -h|--help) sed -n '2,60p' "$0"; exit 0 ;;
    -*) echo "opção desconhecida: $1" >&2; exit 2 ;;
    *)  TAR="$1"; shift ;;
  esac
done

if [ "$SANDBOX" = "1" ]; then
  NS=applications-dev
  PVC=minecraft-test-data
  POD=minecraft-test-restore
  DEPLOY=minecraft-nds-dev
fi

[ -n "$TAR" ] || { echo "uso: $0 <backup.tar.gz> [--sha256 <sha>] [--force] [--now] [--sandbox]" >&2; exit 2; }
[ -f "$TAR" ] || { echo "erro: $TAR não existe" >&2; exit 1; }

log() { echo "[$(date +%H:%M:%S)] $*"; }

# `kubectl` por padrão (o runbook roda da máquina do operador, com kubeconfig).
# Na VPS o binário certo é `sudo k3s kubectl` — que é o que o resto de
# `deploy/bootstrap/` usa, porque lá não existe kubeconfig de usuário:
#
#   KUBECTL="sudo k3s kubectl" ./minecraft-restore.sh backup.tar.gz
#
# Array, e não string: `"$KUBECTL"` expande para UM argv, então
# `KUBECTL="sudo k3s kubectl"` procurava um executável com esse nome
# ("sudo k3s kubectl: command not found") e o script morria na pré-checagem.
# Medido na VPS. `${KUBECTL[@]}` sem quotes daria word-splitting, que aqui
# funcionaria por acidente e quebraria num caminho com espaço.
read -r -a KUBECTL <<< "${KUBECTL:-kubectl}"

# ---------------------------------------------------------------------------
# Toda chamada ao cluster passa por `kube`, nunca por "${KUBECTL[@]}" direto.
#
# ## O acidente que este wrapper existe para impedir
#
# Com KUBECTL remoto (`ssh host sudo k3s kubectl`), o `ssh` não passa um argv
# para o outro lado: ele JUNTA os argv com espaço e entrega essa string ao
# shell remoto, que a re-separa do zero. Argumento com espaço, glob ou aspas
# chega destruído. O caso medido em 2026-11-30:
#
#   kube exec $POD -- bash -c 'shopt -s dotglob; rm -rf /data/*'
#
# o shell remoto recebeu `... exec pod -- bash -c shopt -s dotglob; rm -rf /data/*`
# e rodou `rm -rf /data/*` como um comando SEPARADO, no HOST, com o glob
# expandido contra o `/data` da VPS — não contra o `/data` do PVC. Só não
# apagou nada porque os arquivos do host eram de outro uid (`opc`). Um dono
# diferente e o restore teria destruído dados de produção do host.
#
# `printf %q` põe cada argumento na forma que o shell remoto lê de volta
# inteiro: `bash -c '...'` vira `bash -c shopt\ -s\ dotglob\;\ rm\ -rf\ /data/\*`
# e chega como UM argv no pod.
kube() {
  if [ "${KUBECTL[0]:-}" != "ssh" ]; then
    "${KUBECTL[@]}" "$@"
    return
  fi
  # ssh [opções] <host> <comando...>: as opções vão intactas como argv local,
  # o resto é o comando remoto, que precisa ser UMA string.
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


# ---------------------------------------------------------------- pré-checagens

log "conferindo o cluster"
kube get ns "$NS" >/dev/null || { echo "erro: ${KUBECTL[*]} não alcança o cluster" >&2; exit 1; }

if kube -n "$NS" get deploy "$DEPLOY" >/dev/null 2>&1; then
  REPLICAS=$(kube -n "$NS" get deploy "$DEPLOY" -o jsonpath='{.spec.replicas}')
  if [ "${REPLICAS:-0}" != "0" ]; then
    cat >&2 <<EOF
erro: deploy/$DEPLOY está com replicas=$REPLICAS.

O jogo não pode estar rodando enquanto o volume é escrito: ele teria o mundo
aberto, e o restore trocaria arquivos embaixo dele. Coloque 0 no manifesto
(\`deploy/apps/applications/minecraft/deployment.yaml\`), deixe o ArgoCD reconciliar
e rode de novo:

  kubectl -n $NS rollout status deploy/$DEPLOY
  kubectl -n $NS get pods -l app.kubernetes.io/name=$DEPLOY
EOF
    exit 1
  fi
else
  log "aviso: deploy/$DEPLOY não existe ainda; o PVC precisa existir"
fi

# O PVC existe, mas **não** precisa estar `Bound` ainda: a StorageClass do
# cluster (`local-path`) é `WaitForFirstConsumer`, então o bind só acontece
# quando um pod pede o volume — e o pod que pede é justamente o que este script
# cria abaixo. Esperar por `Bound` aqui trava para sempre num PVC novo.
#
# O que dá para exigir agora é que o PVC exista (o ArgoCD já aplicou o
# manifesto). O `Bound` é esperado depois, com o pod de restore já de pé.
kube -n "$NS" get pvc "$PVC" >/dev/null 2>&1 \
  || { echo "erro: PVC $PVC não existe. Aplique o manifesto primeiro (ArgoCD ou kubectl apply -k)." >&2; exit 1; }
log "PVC $PVC existe"

log "conferindo que não há pod usando o volume"
kube -n "$NS" delete pod "$POD" --ignore-not-found --wait=true >/dev/null 2>&1 || true

if [ -n "$SHA" ]; then
  log "conferindo o sha256 do arquivo local"
  ACTUAL=$(shasum -a 256 "$TAR" 2>/dev/null | awk '{print $1}' || sha256sum "$TAR" | awk '{print $1}')
  [ "$ACTUAL" = "$SHA" ] || { echo "erro: sha256 não bate (esperado $SHA, medido $ACTUAL)" >&2; exit 1; }
  log "sha256 ok"
fi

log "tamanho do backup: $(du -h "$TAR" | awk '{print $1}')"

# Lista UMA vez, em arquivo, e todo o resto lê esse arquivo. Duas razões:
#
#   - `tar -tzf | grep -q` sob `pipefail` devolve o status do `tar`, que morre
#     com SIGPIPE (141) assim que o `grep -q` acha o padrão e fecha o cano. O
#     pipeline "falha" com o arquivo presente: medido na VPS, o script recusou
#     um backup bom com "não contém world/level.dat". O `head -30` logo acima
#     tinha o mesmo defeito, só não aparecia porque a lista era curta.
#   - Um tar de 2,8 GB é lido uma vez em vez de duas.
LISTA=$(mktemp)
trap 'rm -f "$LISTA"' EXIT
tar -tzf "$TAR" >"$LISTA" 2>/dev/null || {
  echo "erro: não consegui listar $TAR (arquivo truncado ou não é tar.gz)" >&2; exit 1; }

log "entradas no topo do tar:"
awk -F/ '{print $1}' "$LISTA" | sort -u | sed 's/^/    /' | head -30

# Pré-checagem do CONTEÚDO, antes de tocar no volume. `world/level.dat` é o
# arquivo que a checagem pós-extração exige; saber agora evita apagar um volume
# bom com --force para descobrir depois que o tar era outra coisa.
#
# `(\./)?` porque tar feito com `tar -czf x.tar.gz -C dir .` prefixa tudo com
# `./`, e o do provedor não. Rejeitar o primeiro caso recusaria um backup
# perfeitamente bom.
if ! grep -qE '^(\./)?world/level\.dat$' "$LISTA"; then
  echo "erro: $TAR não contém world/level.dat — não parece ser o diretório de um servidor Minecraft" >&2
  exit 1
fi
log "backup contém world/level.dat"

# ------------------------------------------------------------------ pod de restore

log "criando pod $POD com o PVC montado"
kube -n "$NS" apply -f - >/dev/null <<EOF
apiVersion: v1
kind: Pod
metadata:
  name: $POD
  labels:
    app.kubernetes.io/name: minecraft-restore
spec:
  restartPolicy: Never
  # O backup veio de um servidor que rodava como pterodactyl (uid 988). O que
  # importa não é esse uid: é poder escrever como root e depois entregar o
  # volume para o uid 1000 do jogo.
  securityContext:
    runAsUser: 0
    runAsGroup: 0
  containers:
    - name: restore
      image: itzg/minecraft-server@sha256:e2fabc536673f8c6b343055c93f7a73e10caa79cd3368f645987593c65adf1e0
      # "sleep infinity" em vez do entrypoint: nada aqui deve baixar Paper,
      # gerar mundo ou abrir console. O único papel do pod é dar acesso ao PVC
      # com tar, gzip, unzip e bash — que a imagem já tem.
      command: ["/bin/bash", "-c", "trap 'exit 0' TERM; sleep infinity & wait"]
      volumeMounts:
        - name: data
          mountPath: /data
  volumes:
    - name: data
      persistentVolumeClaim:
        claimName: $PVC
EOF

cleanup() { kube -n "$NS" delete pod "$POD" --ignore-not-found --wait=false >/dev/null 2>&1 || true; }
trap cleanup EXIT

kube -n "$NS" wait --for=condition=Ready "pod/$POD" --timeout=180s >/dev/null
log "pod pronto"

# Agora sim: o pod é o primeiro consumidor, então o bind acontece por causa dele.
PHASE=$(kube -n "$NS" get pvc "$PVC" -o jsonpath='{.status.phase}' 2>/dev/null || true)
[ "$PHASE" = "Bound" ] || log "aviso: PVC $PVC está em '$PHASE' (esperado Bound; o pod já está montando o volume)"

# O volume é `local-path`: um pod só de cada vez. Se já veio de um restore
# anterior, o conteúdo é o de antes — e restaurar por cima é como se perde dado.
CONTAGEM=$(kube -n "$NS" exec "$POD" -- bash -c 'ls -A /data 2>/dev/null | wc -l')
log "conteúdo atual de /data: $CONTAGEM entrada(s)"
if [ "$CONTAGEM" != "0" ]; then
  if [ "$FORCE" != "1" ]; then
    cat >&2 <<EOF

erro: /data não está vazio ($CONTAGEM entrada(s)).

Duas situações, e a diferença importa:

  - é resto de uma tentativa ANTERIOR deste script que falhou no meio:
    rode de novo com --force. O script só apaga depois de confirmar que o
    backup é legível, e reextrai do zero — não fica meio-mundo.

  - é um mundo que já está RODANDO e você quer trocá-lo pelo backup:
    pare o servidor (replicas: 0 no manifesto) e só então rode com --force.
    Um mundo de 4,7 GB trocado por engano não volta.

  $0 "$TAR" --force

EOF
    exit 1
  fi
  log "--force: apagando o conteúdo de /data"
  kube -n "$NS" exec "$POD" -- bash -c 'shopt -s dotglob; rm -rf /data/*'
fi

# ------------------------------------------------------------------ extração

log "extraindo para /data/.restore-tmp (stream, sem cópia intermediária)"
kube -n "$NS" exec "$POD" -- mkdir -p /data/.restore-tmp

# `--exclude` com caminho relativo ao root do tar: os padrões casam tanto
# `foo` quanto `foo/bar`. Ver o cabeçalho para o porquê de cada um.
#
# `gzip -dc` do lado de FORA e `tar -x` do lado de DENTRO: o pod só precisa de
# `tar`. Descomprimir no operador economiza CPU do nó e deixa o stream no
# formato que o `tar` do pod lê direto.
gzip -dc "$TAR" | kube -n "$NS" exec -i "$POD" -- tar -x \
  -C /data/.restore-tmp \
  --exclude='server.jar' \
  --exclude='server.jar.old' \
  --exclude='versions' \
  --exclude='libraries' \
  --exclude='cache' \
  --exclude='logs' \
  --exclude='crash-reports' \
  --exclude='neoforge-*' \
  --exclude='._*' \
  --exclude='world/session.lock'

log "extração concluída; conferindo"
kube -n "$NS" exec "$POD" -- bash -c '
  set -e
  echo "    mundo: $(du -sh /data/.restore-tmp/world 2>/dev/null | cut -f1)"
  echo "    plugins: $(ls -1 /data/.restore-tmp/plugins/*.jar 2>/dev/null | wc -l) jar(s)"
  test -f /data/.restore-tmp/world/level.dat || { echo "erro: world/level.dat ausente — backup não é de um servidor Minecraft?" >&2; exit 1; }
'

# ------------------------------------------------------------------ consertos

log "consertando o que o provedor deixou do jeito dele"

kube -n "$NS" exec "$POD" -- bash -c '
set -euo pipefail
cd /data/.restore-tmp

# 1. Trava de sessão do processo antigo. Fica no tar porque o backup foi feito
#    com o servidor parado (ou copiado a quente); o Paper se recusa a abrir um
#    mundo com lock de outro processo vivo.
rm -f world/session.lock

# 2. Porta. O provedor usava 26179; os jogadores batem em mc.giomartins.dev:25565
#    e o `hostPort` do pod é 25565. O env SERVER_PORT faz isso no boot, mas
#    deixar o arquivo coerente evita um "por que o server.properties diz outra
#    coisa" meses depois.
if [ -f server.properties ]; then
  sed -i "s/^server-port=.*/server-port=25565/" server.properties
  grep -q "^server-port=25565" server.properties || echo "server-port=25565" >> server.properties
fi

# 3. Jars de plugin corrompidos. O backup trouxe dois com "zip END header not
#    found" no log do próprio servidor: o Paper loga ERROR e segue, o plugin some
#    do /plugins e ninguém liga o sintoma à causa. Quarentena em vez de apagar:
#    o arquivo fica ali se alguém quiser baixar de novo a versão certa.
#
#    O teste é `unzip -l`, NÃO `unzip -t`. `-t` descomprime e valida CRC, e
#    jar assinado (packetevents, 5,7 MB) faz ele gritar "invalid zip file with
#    overlapped components (possible zip bomb)" — falso positivo que mandou um
#    jar sadio do backup para a quarentena, e o SIR perde a dependência. `-l`
#    só lê o índice e já reprova zip truncado, que é o caso que importa.
mkdir -p plugins/.quarantine
for j in plugins/*.jar; do
  [ -e "$j" ] || continue
  if ! unzip -l "$j" >/dev/null 2>&1; then
    echo "    corrompido (quarentena): $(basename "$j")"
    mv "$j" plugins/.quarantine/
  fi
done

# 4. Dono. O entrypoint do itzg faz `chown -R` só quando o uid de /data não é o
#    esperado — e 4,7 GB de chown atrasa o primeiro boot em minutos. Entregar
#    pronto é barato agora.
chown -R 1000:1000 /data/.restore-tmp
'

log "movendo para /data"
kube -n "$NS" exec "$POD" -- bash -c '
set -euo pipefail
shopt -s dotglob
mv /data/.restore-tmp/* /data/
rmdir /data/.restore-tmp
chown 1000:1000 /data
echo "    /data final: $(ls -A /data | wc -l) entrada(s), $(du -sh /data | cut -f1)"
'

# ------------------------------------------------------------------ fim

if [ "$NOW" = "1" ]; then
  log "--now: escalando deploy/$DEPLOY para 1 (o ArgoCD vai reverter se o git disser 0)"
  kube -n "$NS" scale deploy "$DEPLOY" --replicas=1
fi

cat <<EOF

Restore concluído.

Próximos passos, nesta ordem:

  1. Commitar o que liga o servidor — com \`replicas: 1\` no manifesto, é o
     ArgoCD que sobe o pod (não o \`--now\` acima, que o selfHeal reverte):

       deploy/apps/$NS/$DEPLOY/deployment.yaml:  replicas: 1

  2. Acompanhar o primeiro boot (baixa o Paper 248, aplica env no
     server.properties, sobe os ~20 plugins):

       kubectl -n $NS logs -f deploy/$DEPLOY -c minecraft

     O que precisa aparecer: "Done (XX.XXXs)! For help, type help" e o
     NascerDoSol listado por \`/plugins\`.

  3. Conferir o plugin de menus, do console do jogo:

       kubectl -n $NS exec deploy/$DEPLOY -c minecraft -- rcon-cli "ndsa teste"

     Ele loga slot a slot do menu servido pela minecraft-api. Se a API estiver
     de pé e a chave bater, o menu aparece; se não, a mensagem de erro diz qual
     dos dois lados falhou.

  4. Testar de FORA (o hostPort fura o firewall do host — ver armadilha 32 do
     k8s/README.md; do host os dois modelos parecem iguais):

       nc -vz mc.giomartins.dev 25565

O backup original continua em $TAR. Nada foi apagado dele.
EOF
