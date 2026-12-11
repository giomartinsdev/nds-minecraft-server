# Operar o servidor do painel (EnxadaHost) sem perder dado

Runbook e regras para mexer no servidor de **produção** que roda no painel
(EnxadaHost, `server f0431aea`), não no cluster. O cluster (`minecraft-nds-dev`)
segue `dev` e é descartável; o painel **não é** — o mundo, os bancos dos plugins
e as configs lá são o estado real dos jogadores.

Escrito depois do incidente de 2026-12-10 (ver o fim do documento).

## Regras (não são sugestões)

1. **Nada de parar/reiniciar sem ordem explícita do dono na conversa atual.**
   Nem "só um restart rápido", nem "vou religar para conferir". Se um deploy
   falhar no meio, o servidor fica **parado** e você reporta; não liga com
   arquivo não verificado para "voltar logo".
2. **`/plugins/<Plugin>/` é dado de jogador, não lixo.** Proibido apagar, mover
   ou "limpar" diretório de plugin, mundo, `pending_storage/`, `.db`, `.json`.
   Só `.jar` (e `.jar.bak-<data>` que você mesmo criou) pode ser trocado.
   Antes de tocar em qualquer arquivo de dado: baixar uma cópia.
3. **Jar só sobe com o servidor `offline`**, e só é aceito depois de baixar de
   volta e comparar `sha256` com o build local. Hash diferente = não liga.
   A única exceção é o hot reload de plugin (`tools/ndshot/nds-hotdeploy.sh`),
   que exige ordem explícita, backup do jar anterior e verificação byte a byte
   antes do `/plugman reload`; ver `minecraft-hot-reload.md`.
4. **`files/write` recebe corpo cru.** Mandar JSON grava o JSON dentro do
   arquivo (foi assim que o `config.yml` virou lixo em 10/12). Use
   `--data-binary` + `Content-Type: application/octet-stream` e `?file=...` na
   query; depois baixe e compare com `cmp`.
5. **Backup só vale com `is_successful: true`.** Backup com 0 bytes é falha; e
   confira o **horário de início**: backup disparado depois do incidente não
   contém o que você perdeu.
6. **Não seguir redirect das rotas do painel.** O painel está atrás de
   Cloudflare: `-L` numa rota de API cai no "Just a moment...". `-L` só na URL
   assinada (Wings/S3) que a API devolve.
7. **Segredo não vai para stdout.** Chave de API/Craude se lê de arquivo
   (`chmod 600`) e se compara por `sha256`; nunca `print` do valor.
8. **Restaurar SQLite é janela de manutenção.** Parar, apagar `-wal`/`-shm` do
   banco velho (senão o SQLite tenta reaplicar journal de outro banco), subir o
   novo, conferir `PRAGMA integrity_check` e a contagem de linhas; só então
   start.

## Fluxo verificado do painel

`B=https://painel.enxadahost.com/api/client/servers/f0431aea`, header
`Authorization: Bearer $PANEL_TOKEN` e `User-Agent: Mozilla/5.0`. Comandos
respondem `204` e a saída aparece em `/logs/latest.log`.

### Mandar comando

```bash
curl -sS -X POST "$B/command" -H "Authorization: Bearer $PANEL_TOKEN" \
  -H "Content-Type: application/json" -H "User-Agent: Mozilla/5.0" \
  --data '{"command":"list"}'
```

### Subir jar (servidor parado)

```bash
# 1. URL assinada do Wings
U=$(curl -sS "$B/files/upload" -H "Authorization: Bearer $PANEL_TOKEN" \
      -H "User-Agent: Mozilla/5.0" | jq -r .attributes.url)
# 2. o upload cai na RAIZ "/", o ?directory= é ignorado
curl -sS -X POST "$U" -H "User-Agent: Mozilla/5.0" -F "files=@NascerDoSol.jar"
# 3. mover para /plugins (a lista é de OBJETOS, não de strings)
curl -sS -X PUT "$B/files/rename" -H "Authorization: Bearer $PANEL_TOKEN" \
  -H "Content-Type: application/json" -H "User-Agent: Mozilla/5.0" \
  --data '{"root":"/","files":[{"from":"NascerDoSol.jar","to":"/plugins/NascerDoSol.jar"}]}'
```

### Escrever texto (config, yml, json)

```bash
curl -sS -X POST \
  "$B/files/write?file=%2Fplugins%2FNascerDoSol%2Fconfig.yml" \
  -H "Authorization: Bearer $PANEL_TOKEN" \
  -H "Content-Type: application/octet-stream" -H "User-Agent: Mozilla/5.0" \
  --data-binary @config.yml
```

### Ler e baixar

```bash
curl -sS "$B/files/contents?file=/logs/latest.log" \
  -H "Authorization: Bearer $PANEL_TOKEN" -H "User-Agent: Mozilla/5.0"
URL=$(curl -sS "$B/files/download?file=/plugins/NDSProfessions/professions.db" \
        -H "Authorization: Bearer $PANEL_TOKEN" -H "User-Agent: Mozilla/5.0" \
      | jq -r .attributes.url)
curl -sS -L "$URL" -o professions.db
```

### Extrair um arquivo de um backup (sem baixar 5,9 GB)

```bash
UUID=... # só de backup com is_successful: true
URL=$(curl -sS "$B/backups/$UUID/download" -H "Authorization: Bearer $PANEL_TOKEN" \
        -H "User-Agent: Mozilla/5.0" | jq -r .attributes.url)
curl -sSL "$URL" | tar -xzf - -C /tmp/recover --fast-read \
  plugins/NDSProfessions/professions.db plugins/NascerDoSol/config.yml
```

`--fast-read` para no primeiro acerto; dá para interromper o `curl` (SIGTERM)
assim que o `tar` terminar — o pipe não precisa baixar o resto.

## Onde mora o estado dos plugins

| caminho | conteúdo | perder significa |
|---|---|---|
| `/plugins/NDSProfessions/professions.db` | nível/XP de todo mundo | **progresso de profissão zerado** |
| `/plugins/NascerDoSol/config.yml` | `api-key`, loja, sidebar, Craude | menus param (401) até reconfigurar |
| `/plugins/NascerDoSol/playtime.json` | tempo de jogo | placar de horas zera |
| `/plugins/NascerDoSol/hidearmor.json` | quem esconde a armadura | cada um roda `/hidearmor` de novo |
| `/plugins/NascerDoSol/pending_storage/` | journal de baú | save pendente daquele instante se perde |
| `/plugins/CoreProtect/database.db` | histórico de blocos, baús, mortes e chat | investigação antiga e rollback ficam só no backup |
| `/plugins/CoreProtect/config.yml` | config do log de blocos | volta ao default no próximo boot |
| `/plugins/*/` em geral | config e dados de cada plugin | trate como dado de jogador |

O CoreProtect é plugin novo (não entra no hot reload). Instalação, permissão,
retenção e receitas de investigação: [`minecraft-auditoria.md`](minecraft-auditoria.md).

## Pós-incidente 2026-12-10

O que aconteceu, para não repetir:

- Duas pastas de dados (`NascerDoSol/`, `NDSProfessions/`) foram apagadas como
  se fossem resto de um upload que falhou. Custou `config.yml`, `playtime.json`,
  `hidearmor.json`, `pending_storage/` e o `professions.db`.
- O `config.yml` foi reescrito com o payload JSON inteiro (regra 4).
- Quatro restarts em ~20 minutos, dois deles para consertar erro meu.
- Recuperação: `professions.db` + configs extraídos do backup de **00:31**
  (`is_successful: true`); perdeu-se só o XP entre 00:31 e 01:17.

## Ajuste de nível pelo staff (sem restart)

```text
/ndsa profissao nivel <jogador> <1..30>   # zera o XP do nível novo
/ndsa profissao darxp <jogador> <quantia> # devolve o XP se for o caso
/ndsa profissao ver <jogador>
```

Funciona com o jogador offline (UUID offline-mode é estável) e grava no flush
seguinte (`save-seconds`, 300 s) ou quando ele sai.
