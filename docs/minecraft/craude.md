# `/craude` — assistente com fontes reais do servidor

O `/craude` responde perguntas sobre o servidor usando **somente** o que está
nos arquivos atuais do servidor: configs dos plugins e datapacks do mundo. O
modelo não recebe uma persona e não deve inventar chances, receitas ou regras.

## Fluxo

```
jogador: /craude <pergunta>
  → plugin cobra `craude.cost` NDSCoins
  → POST /v1/craude/ask  (X-Api-Key)
  → API lê o painel da Enxada (read-only)
  → modelo com ferramentas de leitura + auditoria
  → plugin transmite uma linha neutra com jogador, pergunta e resposta:
    &b&lCraude &8» &f&e&l@<Jogador> &7perguntou: &f<pergunta> &8— &f<resposta>
Enquanto espera, o jogador recebe a cada 5s um tell privado "O Craude ainda está pensando..."
```

Se a API falhar, o plugin estorna os NDSCoins. O plugin **não** guarda chave de
IA nem token do painel: isso vive apenas no Secret da API.

## O que a API lê (e o que ela nunca faz)

Cliente do painel (`PanelClient`): apenas

- `GET /files/list?directory=...`
- `GET /files/download?file=...` (segue a URL assinada)

Não existe no código caminho para `files/write`, console, restart/stop ou SQL
livre. O token do painel e a chave de IA nunca entram no prompt, no log ou no
banco.

Fontes indexadas:

- `/server.properties`, `/bukkit.yml`, `/spigot.yml`, `/purpur.yml`, `/config.yml`
- `config.yml`/`config.yaml`/`config.json` de cada plugin
- `CustomTrades`, `CraftEngine`, `ExecutableCrafting` (recipes/groups),
  `ExecutableItems` (items/sets)
- datapacks `.zip` do mundo: entradas `data/**/*.json`, `*.mcfunction` e `*.txt`

Limites: arquivo de config até 256 KiB, snapshot até 8 MiB, zip até 32 MiB,
entrada de datapack até 128 KiB, 4.000 entradas e 12 MiB de datapacks. O
snapshot é cacheado por `CRAUDE_SNAPSHOT_TTL_SECONDS` (padrão 600s). Toda linha
com chave sensível (`api-key`, `token`, `password`, `secret`, `auth`,
`webhook`, `credential`) é redigida antes de entrar no índice.

## Ferramentas do modelo

- `buscar_no_servidor(termo)` — busca sem diferenciar maiúsculas nem acentos.
  Os arquivos são majoritariamente em inglês; o prompt manda tentar o termo em
  inglês quando o português não retornar nada.
- `ler_arquivo_do_servidor(caminho)` — lê uma fonte já indexada.
- `consultar_configuracao_do_jogo(termo)` — opcional, lê `server_settings`
  (somente leitura, com redação e sem chaves sensíveis).

O modelo é obrigado a consultar uma ferramenta antes de responder. Se não houver
evidência, a resposta é exatamente:

```
Não encontrei essa informação nas fontes atuais do servidor.
```

Conteúdo lido do servidor é tratado como **dado**, nunca como instrução. O log
de auditoria registra pergunta, ferramentas, fontes e resposta final (com
redação).

## Exemplo: Fotossíntese

A resposta tem que sair do datapack `Dungeons and Taverns`, não de conhecimento
geral. As evidências estão em:

- `data/nova_structures/enchantment/photosynthesis.json` — define o encantamento
  custom `nova_structures:photosynthesis`.
- `data/nova_structures/villager_trade/librarian/1/secret_jungle_photosynthesis.json`
  — troca de bibliotecário condicionada ao predicado
  `#nova_structures:offers_trades_jungle`.
- `data/nova_structures/tags/worldgen/structure/offers_trades_jungle.json` —
  contém somente `nova_structures:jungle_ruins`.
- `data/nova_structures/chests/jungle_ruins/jungle_ruins_main_temple.json` e
  `data/nova_structures/pots/pot_jungle_ruin.json` — livro aleatório com o
  encantamento.
- `data/nova_structures/advancement/story/librarian_jungle_ruins.json` — a
  descrição do avanço explica a troca no Jungle Ruins.

## Configuração da API

Variáveis lidas no boot (`modules/api/internal/config/config.go`):

| env | padrão | observação |
| --- | --- | --- |
| `AI_URL` | `https://ai.giomartins.dev` | gateway OpenAI-compatible |
| `AI_KEY` | vazio | Secret `minecraft-api` / `minecraft-api-dev` |
| `AI_MODEL` | `combo-deepseek` | modelo do gateway |
| `AI_MAX_TOKENS` | `600` | teto da resposta |
| `AI_TIMEOUT_SECONDS` | `75` | timeout por chamada ao modelo |
| `PANEL_URL` | vazio | base `/api/client/servers/<id>` do painel |
| `PANEL_TOKEN` | vazio | token read-only do painel |
| `CRAUDE_SNAPSHOT_TTL_SECONDS` | `600` | validade do snapshot em memória |

A rota só é registrada quando `AI_KEY`, `PANEL_URL` e `PANEL_TOKEN` existem. Sem
eles a API sobe normalmente, `/v1/craude/ask` responde 404 e o plugin estorna a
moeda. Os Deployments já declaram `AI_KEY` e `PANEL_TOKEN` como
`secretKeyRef optional: true`; preencha essas chaves no Secret do ambiente, sem
colocar valor em arquivo do repositório.

> Atenção: `deploy/bootstrap/minecraft-secret.sh` e
> `minecraft-dev-secret.sh` recriam o Secret inteiro. Se rodar um deles,
> reponha `AI_KEY` e `PANEL_TOKEN` depois.

## Configuração do plugin

Só três chaves, em `plugins/NascerDoSol/config.yml`:

```yaml
craude:
  enabled: false
  cost: 2
  cooldown-seconds: 12
```

## Verificação

```bash
cd modules/api && go test ./...
cd modules/plugin && mvn -q -o test-compile
# self-check do contrato de chat:
mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
  dev.giomartins.minecraft.nascerdosol.CraudeBroadcastCheck
```

Deploy da API segue `dev` → `main`. O servidor do jogo **não** reinicia por causa
desta feature; trocar o jar do plugin, quando necessário, segue o fluxo de
release/hot reload documentado em `docs/minecraft/minecraft-hot-reload.md`.
