#!/bin/bash
# minecraft-dvc-secret.sh — grava o token do bot e o canal de voz do Discord no
# Secret `minecraft`, que o initContainer do servidor de jogo lê para escrever o
# `config.yml` do voicechat-discord (o DVC).
#
# ## Por que um script separado do `minecraft-secret.sh`
#
# Aquele script REGERA `API_KEY` e `RCON_PASSWORD` a cada execução, de propósito
# (rotacionar é o objetivo dele). Rodá-lo só para acrescentar duas chaves
# derrubaria a API do ar até o restart e trocaria a senha do RCON de baixo do
# nariz de quem estivesse usando. Este aqui NÃO toca em nada que já existe: lê o
# Secret, acrescenta `DVC_BOT_TOKEN` e `DVC_VOICE_CHANNEL`, e reaplica.
#
# ## Uso
#
#   sudo install -m 700 minecraft-dvc-secret.sh /usr/local/sbin/minecraft-dvc-secret.sh
#   sudo minecraft-dvc-secret.sh <TOKEN_DO_BOT> <ID_DO_CANAL_DE_VOZ>
#
# O canal é o ID NUMÉRICO (clique com o botão direito no canal no Discord, com o
# modo desenvolvedor ligado → "Copiar ID do canal"). Um nome como `#voz` não
# serve: o DVC compara com o id do canal.
#
# ## Idempotente
#
# Rodar de novo com os mesmos valores reescreve o mesmo conteúdo. Rodar com
# valores novos troca os dois e o próximo boot do pod já usa.
#
# ## Sem os valores, o servidor não quebra
#
# A chave `optional: true` no Deployment faz o pod subir mesmo quando as duas
# não existem: o DVC loga "Failed to load a bot, missing token property" e a tela
# de voz fica no estado "a ponte não está instalada". Preencher é o que liga.
set -euo pipefail

K="sudo k3s kubectl"
NS=dev
SECRET=nds-minecraft

if [ "$#" -ne 2 ]; then
  echo "uso: $0 <TOKEN_DO_BOT> <ID_DO_CANAL_DE_VOZ>" >&2
  echo "  ex: $0 'MTIzNDU2.Nzg5.abc...' 123456789012345678" >&2
  exit 1
fi

TOKEN="$1"
CHANNEL="$2"

# Um token de bot do Discord tem três partes separadas por ponto; um id de canal
# é só dígitos. Recusar aqui evita gravar um valor que o DVC descarta em
# silêncio no boot — o sintoma seria "a ponte não conecta" sem erro na tela.
if ! printf '%s' "$TOKEN" | grep -qE '^[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+\.[A-Za-z0-9_-]+$'; then
  echo "ERRO: isso não parece um token de bot do Discord (esperado a.b.c)" >&2
  exit 1
fi
if ! printf '%s' "$CHANNEL" | grep -qE '^[0-9]+$'; then
  echo "ERRO: o canal de voz tem que ser o ID numérico, não o nome" >&2
  exit 1
fi

# `--dry-run=client` + `apply` mantém as outras chaves do Secret: o objeto é
# reescrito com o que estiver neste yaml. Por isso as duas existentes são lidas
# ANTES e repetidas — um `create secret` só com as chaves novas apagaria a
# `MC_API_KEY` e o servidor inteiro perderia o menu.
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

Secret \`$SECRET\` em $NS atualizado:
  DVC_BOT_TOKEN      (token do bot)
  DVC_VOICE_CHANNEL  $CHANNEL

As outras chaves (MC_API_KEY, RCON_PASSWORD) foram preservadas.

O initContainer reescreve \`plugins/voicechat-discord/config.yml\` no próximo
boot, então reinicie o pod para valer:

  sudo k3s kubectl -n $NS rollout restart deploy/nds-minecraft-server

O log do DVC deve mostrar o bot entrando no canal:

  sudo k3s kubectl -n $NS logs deploy/nds-minecraft-server -c minecraft | grep -i voicechat-discord

Se aparecer "Failed to load a bot", o token ou o canal estão errados — não o
plugin.
EOF
