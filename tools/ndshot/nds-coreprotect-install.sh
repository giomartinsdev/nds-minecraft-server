#!/usr/bin/env bash
# nds-coreprotect-install — instala (ou confere) o CoreProtect no painel.
#
# ## Por que este script existe
#
# CoreProtect é plugin NOVO: não entra pelo hot reload do
# `nds-hotdeploy.sh` (que cobre só NascerDoSol/NDSHearts/NDSProfessions).
# Plugin novo exige servidor parado. O que este script protege é justamente a
# janela: confere backup recente, para o servidor, sobe o jar e a config com
# `cmp` byte a byte, sobe de volta, espera o "Done" e só então diz ok.
#
# Regras do repo que ele respeita:
#   - jar só sobe com o servidor PARADO;
#   - jar só vale depois de baixar de volta e comparar (cmp/sha256);
#   - nada é apagado: o que sai vira `.failed-<data>` (rename, não delete);
#   - parou e não conseguiu subir? O servidor FICA PARADO e o script grita.
#
# ## O que ele NÃO faz
#
# Não anuncia sozinho (use --announce), não mexe em permissão (LuckPerms/op),
# não agenda purge (ver docs/minecraft/minecraft-auditoria.md) e não apaga
# `/plugins/CoreProtect/` no rollback: banco e config são dado de jogador.
#
# Uso:
#   tools/ndshot/nds-coreprotect-install.sh --check
#   tools/ndshot/nds-coreprotect-install.sh --install --sim-eu-sei
#   tools/ndshot/nds-coreprotect-install.sh --install --sim-eu-sei --announce 120
#   tools/ndshot/nds-coreprotect-install.sh --verify
#   tools/ndshot/nds-coreprotect-install.sh --rollback --sim-eu-sei
#
# Token: PANEL_TOKEN no ambiente ou PANEL_TOKEN_FILE (default
# ~/.config/nds/panel-token). O valor nunca é impresso.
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

usage() { sed -n '2,34p' "${BASH_SOURCE[0]}" | sed 's/^# \{0,1\}//'; }
die() { echo "erro: $*" >&2; exit 1; }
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
    *) die "opção desconhecida: $1" ;;
  esac
  shift
done

[ -n "${PANEL_TOKEN:-}" ] || PANEL_TOKEN="$(cat "$TOKEN_FILE" 2>/dev/null || true)"
[ -n "$PANEL_TOKEN" ] || die "defina PANEL_TOKEN ou PANEL_TOKEN_FILE"

pane() { curl -sS -H "Authorization: Bearer $PANEL_TOKEN" -H "User-Agent: Mozilla/5.0" "$@"; }
pane_f() { curl -sSf -H "Authorization: Bearer $PANEL_TOKEN" -H "User-Agent: Mozilla/5.0" "$@"; }

urlencode() { python3 -c 'import sys,urllib.parse;print(urllib.parse.quote(sys.argv[1],safe=""))' "$1"; }
hms() { date +%H:%M:%S; }
hms_to_s() { echo "$1" | awk -F: '{print $1*3600+$2*60+$3}'; }

state() { pane_f "$B/resources" | jq -r '.attributes.current_state // "unknown"'; }
wait_state() { # $1 = estado desejado, $2 = segundos
  local want="$1" limit="${2:-180}" i=0
  while [ "$i" -lt "$limit" ]; do
    [ "$(state)" = "$want" ] && return 0
    sleep 3; i=$((i + 3))
  done
  return 1
}
power() { pane_f -X POST "$B/power" -H "Content-Type: application/json" --data "{\"signal\":\"$1\"}" >/dev/null; }
say() { pane_f -X POST "$B/command" -H "Content-Type: application/json" --data "{\"command\":$(printf '%s' "$1" | jq -Rs .)}" >/dev/null; }

write_raw() { # $1 = caminho remoto, $2 = arquivo local
  pane_f -X POST "$B/files/write?file=$(urlencode "$1")" \
    -H "Content-Type: application/octet-stream" --data-binary @"$2" >/dev/null
}
rename_remote() { # $1 = de, $2 = para (absolutos)
  pane_f -X PUT "$B/files/rename" -H "Content-Type: application/json" \
    --data "{\"root\":\"/\",\"files\":[{\"from\":$(printf '%s' "$1" | jq -Rs .),\"to\":$(printf '%s' "$2" | jq -Rs .)}]}" >/dev/null
}
fetch() { # $1 = caminho remoto, $2 = destino local
  local url
  url=$(pane_f "$B/files/download?file=$(urlencode "$1")" | jq -r '.attributes.url')
  [ -n "$url" ] && [ "$url" != null ] || return 1
  curl -sSf -L "$url" -o "$2"
}
fetch_log() { fetch /logs/latest.log "$1"; }
list_remote() {
  pane "$B/files/list?directory=$(urlencode "$1")" | jq -r '.data[]?.attributes.name' 2>/dev/null || true
}
has_remote() { # $1 = caminho absoluto; 0 = existe
  local dir name
  dir="$(dirname "$1")"; name="$(basename "$1")"
  list_remote "$dir" | grep -qxF "$name"
}
ensure_folder() { # $1 = pai, $2 = nome
  list_remote "$1" | grep -qxF "$2" && return 0
  local code
  code="$(pane -o /dev/null -w '%{http_code}' -X POST "$B/files/create-folder" \
    -H "Content-Type: application/json" --data "{\"root\":$(printf '%s' "$1" | jq -Rs .),\"name\":$(printf '%s' "$2" | jq -Rs .)}")"
  case "$code" in 200|201|204) ;; *) die "create-folder $1/$2 respondeu HTTP $code" ;; esac
  list_remote "$1" | grep -qxF "$2" || die "pasta $1/$2 não apareceu na listagem"
}

# Se o script parar no meio DEPOIS de desligar, o servidor fica parado e isso
# precisa ser a última coisa na tela — não um "Done" de outro passo.
STOPPED=0
on_exit() {
  local rc=$?
  if [ "$STOPPED" = 1 ] && [ "$rc" -ne 0 ]; then
    echo >&2
    echo "!! o servidor foi DESLIGADO por este script e o passo seguinte falhou." >&2
    echo "!! ele CONTINUA PARADO. estado agora: $(state 2>/dev/null || echo desconhecido)" >&2
    echo "!! confira o painel antes de qualquer coisa." >&2
  fi
}
trap on_exit EXIT

# O log rotaciona a cada boot: em vez de contar linhas do arquivo velho, espera
# o PRIMEIRO carimbo do latest.log ser >= o instante em que pedimos o start.
# Assim um "Done (" de boot anterior não conta como sucesso.
boot_started_after() { # $1 = arquivo, $2 = HH:MM:SS do start
  local first
  first="$(head -1 "$1" 2>/dev/null | sed -n 's/^\[\([0-9][0-9]:[0-9][0-9]:[0-9][0-9]\)\].*/\1/p')"
  [ -n "$first" ] || return 1
  # 30 s de tolerância para relógio do container x relógio local.
  [ "$(( $(hms_to_s "$first") + 30 ))" -ge "$(hms_to_s "$2")" ]
}
wait_done() { # $1 = arquivo, $2 = HH:MM:SS do start, $3 = segundos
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
    echo "  jar local ausente: $JAR_LOCAL"
    echo "  baixando de $JAR_URL"
    mkdir -p "$(dirname "$JAR_LOCAL")"
    curl -sSfL "$JAR_URL" -o "$JAR_LOCAL"
  fi
  local sha
  sha="$(shasum -a 256 "$JAR_LOCAL" | awk '{print $1}')"
  [ "$sha" = "$JAR_SHA256" ] || die "sha256 do jar não confere (esperado $JAR_SHA256, veio $sha)"
  note "jar ok: $JAR ($sha)"
  [ -f "$CONFIG_LOCAL" ] || die "config não encontrada: $CONFIG_LOCAL"
  note "config ok: $CONFIG_LOCAL"
}

check_backup() {
  [ "$SKIP_BACKUP_CHECK" = 1 ] && { note "checagem de backup pulada (--skip-backup-check)"; return 0; }
  local line created epoch now age
  line="$(pane_f "$B/backups" | jq -r '[.data[]?.attributes | select(.is_successful == true)] | sort_by(.created_at) | last | "\(.name)\t\(.created_at)"')"
  [ -n "$line" ] && [ "$line" != "null" ] || die "nenhum backup is_successful:true — não paro o servidor sem backup"
  created="$(cut -f2 <<<"$line")"
  epoch="$(python3 -c 'import sys,datetime;print(int(datetime.datetime.fromisoformat(sys.argv[1].replace("Z","+00:00")).timestamp()))' "$created")"
  now="$(date +%s)"
  age=$(( (now - epoch) / 60 ))
  [ "$age" -le 120 ] || die "backup mais recente tem $age min (limite 120) — espere o próximo ou use --skip-backup-check"
  note "backup ok: $(cut -f1 <<<"$line") (há $age min)"
}

# ------------------------------------------------------------------ --check
step "estado do painel"
note "current_state: $(state)"
check_jar
check_backup
if has_remote "$REMOTE_JAR"; then
  note "CoreProtect JÁ está em $REMOTE_JAR"
else
  note "$REMOTE_JAR ainda não existe (instalação pendente)"
fi

# ---------------------------------------------------------------- --install
if [ "$WANT_INSTALL" = 1 ]; then
  [ "$CONFIRM" = 1 ] || die "--install exige --sim-eu-sei (e ordem do dono na conversa)"
  [ "$ROLLBACK" = 0 ] || die "escolha --install ou --rollback"
  [ "$(state)" = running ] || die "servidor não está running (estado: $(state))"
  if has_remote "$REMOTE_JAR" && [ "$FORCE" = 0 ]; then
    die "$REMOTE_JAR já existe — use --force para sobrescrever ou --verify"
  fi

  if [ "$ANNOUNCE" -gt 0 ]; then
    step "aviso no chat (genérico)"
    say "say Reiniciando em $((ANNOUNCE / 60)) min."
    left="$ANNOUNCE"
    for mark in 120 60 30 10; do
      if [ "$left" -gt "$mark" ]; then sleep $((left - mark)); left="$mark"; fi
      if [ "$left" -eq "$mark" ]; then
        if [ "$mark" -ge 60 ]; then say "say Reiniciando em $((mark / 60)) min."; else say "say Reiniciando em ${mark}s."; fi
      fi
    done
    sleep "$left"
    note "aviso enviado"
  fi

  # Pasta e config entram AGORA, com o servidor online: nenhum plugin lê esse
  # arquivo ainda, e assim o caminho de escrita é provado ANTES de desligar.
  # Se o write falhar, o servidor nem é tocado.
  step "preparando pasta e config (servidor ainda online)"
  ensure_folder /plugins CoreProtect
  write_raw "$REMOTE_DIR/config.yml" "$CONFIG_LOCAL"
  fetch "$REMOTE_DIR/config.yml" "$TMP/coreprotect-config.yml.remote" || die "não consegui baixar a config de volta — nada foi desligado"
  cmp -s "$CONFIG_LOCAL" "$TMP/coreprotect-config.yml.remote" || die "config no servidor difere da local — nada foi desligado"
  note "config escrita e conferida byte a byte"

  step "parando o servidor"
  power stop
  STOPPED=1
  wait_state offline 240 || die "servidor não ficou offline em 4 min — NÃO subi nada; confira o painel"

  step "subindo o jar (servidor offline)"
  up_url="$(pane_f "$B/files/upload" | jq -r '.attributes.url')"
  [ -n "$up_url" ] && [ "$up_url" != null ] || die "não consegui URL de upload"
  curl -sSf -X POST "$up_url" -H "User-Agent: Mozilla/5.0" -F "files=@$JAR_LOCAL" >/dev/null
  note "upload cru feito (cai na raiz /)"
  rename_remote "/$JAR" "$REMOTE_JAR"
  note "jar movido para $REMOTE_JAR"

  step "conferindo o jar no servidor (download + cmp)"
  fetch "$REMOTE_JAR" "$TMP/$JAR.remote" || die "não consegui baixar o jar de volta — servidor CONTINUA PARADO"
  cmp -s "$JAR_LOCAL" "$TMP/$JAR.remote" || die "jar no servidor difere do local — servidor CONTINUA PARADO"
  note "jar idêntico byte a byte"

  step "subindo o servidor"
  t0="$(hms)"
  power start
  wait_state running 180 || { echo "servidor não voltou a running — CONFIRA O PAINEL AGORA" >&2; exit 1; }
  if ! wait_done "$TMP/nds-boot.log" "$t0" 420; then
    tail -40 "$TMP/nds-boot.log" 2>/dev/null || true
    die "o servidor subiu mas 'Done (' não apareceu no log — confira /logs/latest.log"
  fi
  note "servidor voltou (Done)"
  STOPPED=0
  fetch_log "$TMP/nds-boot.log" || die "não consegui ler o log depois do boot"

  step "conferindo o CoreProtect no log"
  if ! grep -qi 'coreprotect' "$TMP/nds-boot.log"; then
    tail -30 "$TMP/nds-boot.log"
    die "nenhuma linha de CoreProtect no boot — plugin pode não ter carregado"
  fi
  grep -i 'coreprotect' "$TMP/nds-boot.log" | tail -15
  if grep -iE 'Could not load|UnknownDependency' "$TMP/nds-boot.log" | grep -qi 'coreprotect'; then
    die "erro no boot do CoreProtect — use --rollback se precisar"
  fi

  step "conferindo o banco"
  i=0
  while [ "$i" -lt 12 ]; do
    list_remote "$REMOTE_DIR" | grep -qE '^database\.(db|duckdb)$' && break
    sleep 5; i=$((i + 1))
  done
  list_remote "$REMOTE_DIR" | sed 's/^/  /'
  list_remote "$REMOTE_DIR" | grep -qE '^database\.(db|duckdb)$' \
    || die "arquivo de banco não apareceu em $REMOTE_DIR — confira o log"

  step "status do CoreProtect"
  say "co status"
  sleep 4
  fetch_log "$TMP/nds-boot.log" || true
  grep -i 'coreprotect' "$TMP/nds-boot.log" | tail -8
  echo
  echo "ok: CoreProtect instalado e respondendo. Falta permissão e purge:"
  echo "  docs/minecraft/minecraft-auditoria.md"
  exit 0
fi

# --------------------------------------------------------------- --rollback
if [ "$ROLLBACK" = 1 ]; then
  [ "$CONFIRM" = 1 ] || die "--rollback exige --sim-eu-sei"
  has_remote "$REMOTE_JAR" || die "$REMOTE_JAR não existe; nada para desinstalar"
  [ "$(state)" = running ] || die "servidor não está running (estado: $(state))"
  step "desligando para tirar o jar"
  power stop
  STOPPED=1
  wait_state offline 240 || die "não ficou offline — nada foi mexido"
  step "tirando o jar (renomeando, sem apagar)"
  rename_remote "$REMOTE_JAR" "/plugins/$JAR.failed-$STAMP"
  note "jar guardado em /plugins/$JAR.failed-$STAMP"
  note "$REMOTE_DIR/ (config + banco) preservado"
  step "subindo de volta"
  t0="$(hms)"
  power start
  wait_state running 180 || { echo "servidor não voltou — CONFIRA O PAINEL AGORA" >&2; exit 1; }
  wait_done "$TMP/nds-boot.log" "$t0" 420 || die "subiu mas sem 'Done (' — confira o log"
  STOPPED=0
  note "servidor de volta, CoreProtect fora do boot"
  exit 0
fi

# ----------------------------------------------------------------- --verify
if [ "$VERIFY_ONLY" = 1 ]; then
  step "verificação pós-instalação"
  has_remote "$REMOTE_JAR" || die "$REMOTE_JAR não está no servidor"
  fetch "$REMOTE_JAR" "$TMP/$JAR.remote"
  sha_remote="$(shasum -a 256 "$TMP/$JAR.remote" | awk '{print $1}')"
  note "jar remoto sha256: $sha_remote"
  [ "$sha_remote" = "$JAR_SHA256" ] || die "jar remoto diferente do pinado"
  fetch "$REMOTE_DIR/config.yml" "$TMP/coreprotect-config.yml.remote"
  if cmp -s "$CONFIG_LOCAL" "$TMP/coreprotect-config.yml.remote"; then
    note "config igual à do repo"
  else
    note "config do servidor difere do repo (edição manual ou defaults completados no 1º boot)"
  fi
  echo "  arquivos em $REMOTE_DIR:"
  list_remote "$REMOTE_DIR" | sed 's/^/    /'
  say "co status"
  sleep 4
  fetch_log "$TMP/nds-verify.log" || true
  grep -i 'coreprotect' "$TMP/nds-verify.log" | tail -6
  exit 0
fi

step "modo conferência (nada foi alterado)"
note "para instalar: $0 --install --sim-eu-sei"
