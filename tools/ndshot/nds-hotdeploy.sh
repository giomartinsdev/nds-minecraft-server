#!/usr/bin/env bash
# nds-hotdeploy — troca o jar de UM plugin sem derrubar o servidor.
#
# ## O que ele faz
#
#   build  → confere o jar → guarda o jar atual → sobe o novo → sha256 igual →
#   `/plugman reload <Plugin>` → espera o "ready" no log → smoke check.
#   Qualquer passo que falhe antes do reload aborta sem tocar no servidor.
#   Falha DEPOIS do reload (exceção no enable) volta o jar anterior e recarrega.
#
# ## O que ele NÃO faz
#
#   Paper, Geyser, Floodgate, ViaVersion e o próprio mundos não são plugins
#   recarregáveis de verdade: para esses, restart de ~2 min (ou o proxy). Ver
#   `docs/minecraft/minecraft-hot-reload.md`.
#
# ## Dois alvos
#
#   --dev     servidor do cluster (`applications-dev/minecraft-nds-dev`), via
#             `kubectl`, portas 25566/26600. É o lugar de testar.
#   --panel   produção (EnxadaHost `f0431aea`), via API do painel. Exige
#             `PANEL_TOKEN` no ambiente (lido de arquivo, nunca ecoado) e o
#             aceite explícito `--sim-eu-sei`.
#
# ## Por que "hot" é uma exceção consciente
#
#   A regra do repo é jar só com servidor offline. Ela existe para upload
#   truncado e jar não verificado. Aqui o risco é coberto: o jar é buildado
#   localmente, o sha256 é conferido DENTRO do servidor, e existe cópia do jar
#   anterior antes de qualquer escrita. O que a regra protegia (subir lixo e só
#   descobrir no boot) não acontece neste fluxo — e o reload falha em ~1 s, não
#   em um boot de 2 min.
#
# Uso:
#   tools/ndshot/nds-hotdeploy.sh --dev   nascerdosol
#   tools/ndshot/nds-hotdeploy.sh --dev   ndshearts --loop 20
#   tools/ndshot/nds-hotdeploy.sh --panel ndsprofessions --sim-eu-sei
#   tools/ndshot/nds-hotdeploy.sh --panel nascerdosol --sim-eu-sei --upload-only
#   tools/ndshot/nds-hotdeploy.sh --panel nascerdosol --sim-eu-sei --upload-only \
#       --jar ~/Downloads/NascerDoSol.jar
#   tools/ndshot/nds-hotdeploy.sh --list
#
#   `--upload-only` (só com `--panel`): faz backup, envia, confere `cmp` e para.
#   É para o jar que precisa entrar ANTES de um restart — por exemplo o
#   PlugManX, que não consegue recarregar a si mesmo. Não dispara reload
#   nenhum; o jar é lido no próximo boot.
#
#   `--jar <arquivo>`: usa um jar já pronto (o asset do release do CI) em vez
#   de rodar o Maven. Se existir `<arquivo>.sha256` ao lado, ele é conferido
#   antes de qualquer escrita no painel.
#
#   Sem kubeconfig local, use o mesmo switch do minecraft-restore.sh:
#   KUBECTL="ssh ubuntu@<host> sudo -n k3s kubectl" ... --dev <plugin>
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
LOG_DIR="${NDS_HOTDEPLOY_LOG_DIR:-$ROOT/.nds-hotdeploy}"
STAMP="$(date +%Y%m%d-%H%M%S)"

# plugin → módulo, jar final, nome do plugin no Bukkit, linha de sucesso no log
plugin_module() {
  case "$1" in
    nascerdosol)    echo "plugin" ;;
    ndshearts)      echo "hearts" ;;
    ndsprofessions) echo "professions" ;;
    ndscommon)      echo "common" ;;
    ndschestsimprovements) echo "chestsimprovements" ;;
    ndsdimensions)  echo "dimensions" ;;
    *) return 1 ;;
  esac
}
plugin_jar() {
  case "$1" in
    nascerdosol)    echo "NascerDoSol.jar" ;;
    ndshearts)      echo "NDSHearts.jar" ;;
    ndsprofessions) echo "NDSProfessions.jar" ;;
    ndscommon)      echo "NDSCommon.jar" ;;
    ndschestsimprovements) echo "NDSChestsImprovements.jar" ;;
    ndsdimensions)  echo "NDSDimensions.jar" ;;
  esac
}
plugin_bukkit_name() {
  case "$1" in
    nascerdosol)    echo "NascerDoSol" ;;
    ndshearts)      echo "NDSHearts" ;;
    ndsprofessions) echo "NDSProfessions" ;;
    ndscommon)      echo "NDSCommon" ;;
    ndschestsimprovements) echo "NDSChestsImprovements" ;;
    ndsdimensions)  echo "NDSDimensions" ;;
  esac
}
plugin_ready_line() {
  case "$1" in
    nascerdosol)    echo "NascerDoSol ready" ;;
    ndshearts)      echo "NDSHearts pronto" ;;
    ndsprofessions) echo "NDSProfessions ready" ;;
    ndscommon)      echo "NDSCommon ready" ;;
    ndschestsimprovements) echo "NDSChestsImprovements ready" ;;
    ndsdimensions)  echo "NDSDimensions ready" ;;
  esac
}

die() { echo "erro: $*" >&2; exit 1; }
note() { echo "  $*"; }

usage() {
  sed -n '2,40p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'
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
    -*) die "opção desconhecida: $1" ;;
    *) PLUGIN="$1" ;;
  esac
  shift
done

if [ "$UPLOAD_ONLY" = 1 ] && [ "$TARGET" != panel ]; then
  die "--upload-only só vale com --panel"
fi

if [ "$TARGET" = list ]; then
  echo "plugins: nascerdosol ndshearts ndsprofessions ndscommon ndschestsimprovements ndsdimensions"
  exit 0
fi
[ -n "$TARGET" ] || { usage; exit 1; }
[ -n "$PLUGIN" ] || die "informe o plugin (--list)"
MODULE="$(plugin_module "$PLUGIN")" || die "plugin desconhecido: $PLUGIN"
JAR="$(plugin_jar "$PLUGIN")"
BUKKIT_NAME="$(plugin_bukkit_name "$PLUGIN")"
READY="$(plugin_ready_line "$PLUGIN")"
mkdir -p "$LOG_DIR"

# ------------------------------------------------------- acesso ao cluster
#
# `kubectl` por padrão; no dev remoto o binário é `sudo k3s kubectl` e o host
# não tem kubeconfig de usuário:
#
#   KUBECTL="ssh ubuntu@<host> sudo -n k3s kubectl" tools/ndshot/nds-hotdeploy.sh --dev ...
#
# Array + `printf %q` porque o ssh não passa argv: ele JUNTA os argumentos com
# espaço e o shell remoto re-separa. Um `sh -c '...'` sem quoting chegaria
# destruído (o redirecionamento rodaria no host, não no pod). O wrapper `kube`
# abaixo é o mesmo de `deploy/bootstrap/minecraft-restore.sh`, que existe
# exatamente por causa desse acidente.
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
  echo "== jar fornecido =="
  [ -f "$JAR_OVERRIDE" ] || die "jar não encontrado: $JAR_OVERRIDE"
  LOCAL_JAR="$(cd "$(dirname "$JAR_OVERRIDE")" && pwd)/$(basename "$JAR_OVERRIDE")"
  [ "$(basename "$LOCAL_JAR")" = "$JAR" ] || die "o arquivo precisa se chamar $JAR"
else
  echo "== build $MODULE =="
  (cd "$ROOT/modules/$MODULE" && mvn -B -ntp -q package -DskipTests)
  LOCAL_JAR="$ROOT/modules/$MODULE/target/$JAR"
  [ -f "$LOCAL_JAR" ] || die "build não gerou $LOCAL_JAR"
fi
SHA_LOCAL="$(shasum -a 256 "$LOCAL_JAR" | awk '{print $1}')"
if [ -f "$LOCAL_JAR.sha256" ]; then
  WANT="$(awk '{print $1}' "$LOCAL_JAR.sha256")"
  [ "$SHA_LOCAL" = "$WANT" ] || die "sha256 do jar não confere com $LOCAL_JAR.sha256"
  note "sha256 confere com o .sha256 publicado"
fi
note "$JAR  $SHA_LOCAL  ($(wc -c < "$LOCAL_JAR" | tr -d ' ') bytes)"

if [ "$TARGET" = dev ]; then
  NS=applications-dev
  DEPLOY=minecraft-nds-dev
  # O pod tem initContainers; sem `-c` o kubectl imprime "Defaulted container"
  # e escolhe o primeiro — que por sorte é o jogo. Explícito é o certo.
  CONT=minecraft
  remote() { kube -n "$NS" exec -c "$CONT" "deploy/$DEPLOY" -- "$@"; }
  backup() { remote cp -p "/data/plugins/$JAR" "/data/plugins/$JAR.bak-$STAMP"; }
  # Troca atômica: `cat > arquivo` truncaria o jar que a JVM ainda tem aberto.
  # Escrever num temporário e `mv -f` mantém o inode antigo vivo até o classloader
  # velho morrer, que é o que o reload espera. `tee` em vez de `sh -c 'cat >'`
  # porque não há redirecionamento para o argv atravessar o ssh.
  upload() {
    kube -n "$NS" exec -i -c "$CONT" "deploy/$DEPLOY" -- tee "/data/plugins/$JAR.new-$STAMP" < "$LOCAL_JAR" >/dev/null
    remote mv -f "/data/plugins/$JAR.new-$STAMP" "/data/plugins/$JAR"
  }
  restore() {
    remote cp -p "/data/plugins/$JAR.bak-$STAMP" "/data/plugins/$JAR.restore-$STAMP"
    remote mv -f "/data/plugins/$JAR.restore-$STAMP" "/data/plugins/$JAR"
  }
  remote_sha() { remote sha256sum "/data/plugins/$JAR" | awk '{print $1}'; }
  # O rcon-cli lê a senha do server.properties DENTRO do pod; ela nunca chega aqui.
  console() {
    remote sh -c 'pw=$(sed -n "s/^rcon.password=//p" /data/server.properties 2>/dev/null); [ -n "$pw" ] || { echo "rcon.password vazio em /data/server.properties" >&2; exit 3; }; exec rcon-cli --host 127.0.0.1 --port 25575 --password "$pw" "$1"' sh "$1"
  }
  log_snapshot() { remote cat /data/logs/latest.log > "$LOG_DIR/latest.log"; }
else
  B="${PANEL_BASE:-https://painel.enxadahost.com/api/client/servers/f0431aea}"
  TOKEN_FILE="${PANEL_TOKEN_FILE:-/tmp/.ptlc_key}"
  [ -n "${PANEL_TOKEN:-}" ] || PANEL_TOKEN="$(cat "$TOKEN_FILE" 2>/dev/null || true)"
  [ -n "$PANEL_TOKEN" ] || die "defina PANEL_TOKEN ou PANEL_TOKEN_FILE"
  [ "$CONFIRM" = 1 ] || die "produção exige --sim-eu-sei (e ordem do dono na conversa)"
  pane() { curl -sSf -H "Authorization: Bearer $PANEL_TOKEN" -H "User-Agent: Mozilla/5.0" "$@"; }
  state=$(pane "$B/resources" | jq -r '.attributes.current_state')
  [ "$state" = running ] || die "servidor do painel não está running (estado: $state)"
  note "painel online: $state (hot reload não exige parar)"

  # `files/write` é corpo CRU: octet-stream + --data-binary, nunca JSON.
  write_raw() { # $1 = caminho remoto, $2 = arquivo local
    pane -X POST "$B/files/write?file=$(python3 -c 'import sys,urllib.parse;print(urllib.parse.quote(sys.argv[1],safe=""))' "$1")" \
      -H "Content-Type: application/octet-stream" --data-binary @"$2" >/dev/null
  }
  # Pterodactyl: root + from/to relativos; o doc do repo usa `to` absoluto.
  rename_remote() { # $1 = de, $2 = para (ambos absolutos)
    pane -X PUT "$B/files/rename" -H "Content-Type: application/json" \
      --data "{\"root\":\"/\",\"files\":[{\"from\":$1,\"to\":$2}]}" >/dev/null
  }
  fetch() { # $1 = caminho remoto, $2 = destino local
    url=$(pane "$B/files/download?file=$(python3 -c 'import sys,urllib.parse;print(urllib.parse.quote(sys.argv[1],safe=""))' "$1")" | jq -r '.attributes.url')
    [ -n "$url" ] && [ "$url" != null ] || return 1
    curl -sSf -L "$url" -o "$2"
  }
  backup() { fetch "/plugins/$JAR" "$LOG_DIR/$JAR.bak-$STAMP"; [ -s "$LOG_DIR/$JAR.bak-$STAMP" ] || die "backup do jar atual veio vazio"; note "backup local: $LOG_DIR/$JAR.bak-$STAMP"; }
  upload() {
    write_raw "/plugins/$JAR.new" "$LOCAL_JAR"
    fetch "/plugins/$JAR.new" "$LOG_DIR/$JAR.new"
    cmp -s "$LOCAL_JAR" "$LOG_DIR/$JAR.new" || die "jar no painel difere do local; nada foi trocado"
    # troca em dois renames: o atual vira backup, o .new vira o oficial
    rename_remote "\"/plugins/$JAR\"" "\"/plugins/$JAR.bak-$STAMP\""
    rename_remote "\"/plugins/$JAR.new\"" "\"/plugins/$JAR\""
    note "jar trocado no painel (cmp byte a byte ok)"
  }
  restore() {
    write_raw "/plugins/$JAR.rollback" "$LOG_DIR/$JAR.bak-$STAMP"
    fetch "/plugins/$JAR.rollback" "$LOG_DIR/$JAR.rollback"
    cmp -s "$LOG_DIR/$JAR.bak-$STAMP" "$LOG_DIR/$JAR.rollback" || die "rollback no painel não confere"
    rename_remote "\"/plugins/$JAR\"" "\"/plugins/$JAR.failed-$STAMP\""
    rename_remote "\"/plugins/$JAR.rollback\"" "\"/plugins/$JAR\""
    note "jar anterior restaurado no painel"
  }
  remote_sha() { :; } # o cmp do upload já provou o byte; download é o verificador
  console() {
    pane -X POST "$B/command" -H "Content-Type: application/json" \
      --data "{\"command\":\"$1\"}" >/dev/null
  }
  log_snapshot() { fetch "/logs/latest.log" "$LOG_DIR/latest.log" || true; }
fi

# --------------------------------------------------------------- deploy
backup
note "jar atual guardado ($JAR.bak-$STAMP)"

upload
if [ "$TARGET" = dev ]; then
  SHA_REMOTE="$(remote_sha)"
  [ "$SHA_LOCAL" = "$SHA_REMOTE" ] || { restore; die "sha256 remoto != local; jar anterior restaurado"; }
  note "sha256 confere no servidor"
fi

if [ "$UPLOAD_ONLY" = 1 ]; then
  note "jar enviado e conferido (cmp); entra no próximo boot, sem reload"
  echo "ok: $BUKKIT_NAME no painel é o jar $SHA_LOCAL"
  note "backup do jar anterior: $LOG_DIR/$JAR.bak-$STAMP"
  exit 0
fi

reload_once() { console "plugman reload $BUKKIT_NAME"; }

log_lines() { [ -f "$LOG_DIR/latest.log" ] && wc -l < "$LOG_DIR/latest.log" | tr -d ' ' || echo 0; }
log_since() { awk -v n="$1" 'NR>n' "$LOG_DIR/latest.log" 2>/dev/null || true; }

# Falha DESTE plugin, não do servidor. O log é compartilhado: qualquer outro
# plugin pode lançar exceção no mesmo intervalo — um pacote de placa do
# CraftEngine (Bedrock) já derrubou um deploy saudável. O stack trace do nosso
# plugin sempre traz o pacote Java; o resto é ruído de terceiro.
plugin_failures() {
  grep -iE "Could not load|UnknownDependency|Error occurred while enabling|\[$BUKKIT_NAME\][^:]*:.*(Exception|Error)|dev\.giomartins\.minecraft|OutOfMemory" <<<"$1" || true
}

# Só as linhas DEPOIS do comando provam que o reload funcionou: o arquivo já
# tem um "ready" do boot, e grepar o log inteiro daria falso positivo.
echo "== reload $BUKKIT_NAME =="
log_snapshot
BEFORE="$(log_lines)"
reload_once

wait_reload() {
  local i=0
  while [ "$i" -lt 5 ]; do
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
  die "$READY não apareceu; jar anterior restaurado e recarregado — confira o log"
fi
FAILS="$(plugin_failures "$SINCE")"
if [ -n "$FAILS" ]; then
  echo "$FAILS" | tail -20
  restore
  console "plugman reload $BUKKIT_NAME"
  die "exceção de $BUKKIT_NAME depois do reload; jar anterior restaurado"
fi
note "reload ok: \"$READY\" aparece depois do comando"

if [ "$LOOPS" -gt 0 ]; then
  echo "== $LOOPS reloads extras (estado estático / vazamento) =="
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
    die "exceção depois de $LOOPS reloads — pare e investigue (ver doc)"
  fi
  note "$LOOPS reloads sem exceção no log"
fi

echo "ok: $BUKKIT_NAME em $TARGET é o jar $SHA_LOCAL"
if [ "$TARGET" = panel ]; then
  note "backup do jar anterior: $LOG_DIR/$JAR.bak-$STAMP"
fi
