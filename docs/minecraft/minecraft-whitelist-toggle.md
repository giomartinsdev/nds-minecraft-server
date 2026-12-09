> **Nota (2026-12):** este documento veio de `gio-random-projects` junto com o
> stack Minecraft. Os caminhos foram reescritos para o layout deste repositório
> (`deploy/`, `modules/`); trechos que contam incidentes antigos ainda podem usar
> os nomes de então.

# Whitelist do Minecraft: liberar todo mundo às 20:30

Runbook para o servidor de produção (painel da Enxada, server `f0431aea`).
Horários no fuso dos logs do servidor (BRT, UTC-3).

## A whitelist que vale NÃO é a vanilla

Há duas listas, e só uma bloqueia:

| | onde | estado em 2026-12-07 21:45Z |
|---|---|---|
| vanilla | `white-list=false` em `server.properties` | **desligada** |
| plugin | `plugins/PeyajWhitelist/whitelist.yml`, `enabled: true` | **ligada, 2 nomes** |

O plugin `peyajwhitelist-4.2.jar` declara os comandos `whitelist` e `pwhitelist`
no `plugin.yml` e é ele quem chuta (`kick-message` / `kick-message-bedrock`).
Ou seja: quem manda é o `whitelist.yml`, **não** o `whitelist.json`.

- `/whitelist add <nome>` — como você já faz.
- `/pwhitelist add <nome>` — o mesmo comando, sem ambiguidade com a vanilla.
  Se algum dia o `/whitelist` cair na vanilla, este continua sendo o plugin.
- Config relevante: `enabled: true`, `maintenance: false`,
  `op-bypass: true` (os 10 OPs entram sempre), `auto-detect-bedrock-prefix: true`.

## Estado de referência

- `plugins/PeyajWhitelist/whitelist.yml`: **2 nomes** (a lista está enxuta para
  bloquear até 20:30).
- `whitelist.json.bak-20261204-160426` (whitelist vanilla antiga): **81 entradas
  → 79 nomes únicos** (a fonte de "todo mundo").
- Dos 81: **74 UUIDs offline corretos** + **7 Floodgate** (Bedrock). Nenhum UUID
  inválido. O banco (`player_stats`) só tem 4 jogadores, porque o reset do v2
  limpou o histórico — a lista de 81 é o que existe de mais completo.
- `taldojovis` e `thxlz2114` já estão na lista; os outros **77** entram agora.

## Às 20:30 — liberar todo mundo

Arquivos prontos (fora do git, porque o repo é público e a lista tem nomes):

```
~/Backups/minecraft/whitelist/comandos-20h30.txt            # 81 linhas: list + 79 add + list
~/Backups/minecraft/whitelist/comandos-20h30.json           # mesmo lote, p/ o helper de console
~/Backups/minecraft/whitelist/comandos-20h30-pwhitelist.*   # idem, usando /pwhitelist
~/Backups/minecraft/whitelist/whitelist-everyone.yml        # os 79 nomes p/ upload direto
~/Backups/minecraft/whitelist/pwhitelist-antes-<ts>.yml     # rollback
```

### Caminho 1 — colar no console (o que você pediu)

O lote começa e termina com `whitelist list`:

- **Primeira linha é a sentinela.** A resposta tem que ser no formato do plugin
  (`PeyajWhitelist »`). Se vier o formato da vanilla (uma lista seca de nomes),
  **pare**: o `/whitelist` caiu na vanilla e nada foi adicionado. Use o arquivo
  `-pwhitelist`.
- 81 comandos, um por linha. No console do painel, colar o conteúdo de
  `comandos-20h30.txt`.

### Caminho 2 — mandar o lote pelo helper (se quiser que eu dispare)

```bash
WAIT=65000 node /tmp/enx_cmd.mjs \
  ~/Backups/minecraft/whitelist/comandos-20h30.json
```

O helper espaça 700 ms entre comandos (81 × 0,7 s ≈ 57 s); sem `WAIT` maior a
saída é cortada no meio.

### Caminho 3 — o mais rápido (1 passo em vez de 81)

Subir `whitelist-everyone.yml` como `plugins/PeyajWhitelist/whitelist.yml` e
recarregar:

```bash
curl -X POST \
  -H "Authorization: Bearer $PANEL_TOKEN" \
  -H 'Content-Type: application/octet-stream' \
  --data-binary @~/Backups/minecraft/whitelist/whitelist-everyone.yml \
  "https://painel.enxadahost.com/api/client/servers/f0431aea/files/write?file=%2Fplugins%2FPeyajWhitelist%2Fwhitelist.yml"
```

```text
/pwhitelist reload
/pwhitelist list
```

## Verificação (os três caminhos terminam igual)

1. Último `whitelist list` mostra **79**.
2. Entrar no jogo com **uma conta Java** e **uma Bedrock** que estejam na lista.
3. Conferir que quem não está na lista continua levando o kick do plugin.

## Rollback

```text
# volta a lista anterior (2 nomes)
<painel> files/write -> plugins/PeyajWhitelist/whitelist.yml  (= pwhitelist-antes-<ts>.yml)
/pwhitelist reload
```

O plugin também grava snapshots próprios em `plugins/PeyajWhitelist/backups/`
a cada alteração.

## Detalhes que costumam morder

- **OPs entram mesmo com a lista ligada** (`op-bypass: true`) — não use OP como
  teste de whitelist.
- **Bedrock entra por nome** (ou XUID); `auto-detect-bedrock-prefix` cobre
  prefixo `.` ou `*` do Geyser.
- **Nome mudou** = precisa ser re-adicionado: a lista é por nome/UUID/XUID.
- **Não precisa reiniciar** o servidor: `reload` basta.
- **Não mexer no `whitelist.json`**: ele não é consultado.
- `enforce-whitelist=false` na vanilla é irrelevante aqui (vanilla desligada).
