# `/nds ai` — assistant with real server sources

`/nds ai` answers questions about the server using **only** what is in the
server's current files: plugin configs and the world's datapacks. The model is
not given a persona and must not invent chances, recipes, or rules.

## Flow

```
player: /nds ai <question>
  → plugin charges `craude.cost` NDSCoins
  → POST /v1/craude/ask  (X-Api-Key)
  → API reads the game panel (read-only)
  → model with read tools + auditing
  → plugin broadcasts a neutral line in CHAT with player, question, and answer:
    &b&lCraude &8» &f&e&l@<Player> &7perguntou: &f<question> &8— &f<answer>
While waiting, every 5s the player receives a private chat tell "O Craude ainda está pensando..."
```

If the API fails, the plugin refunds the NDSCoins. The plugin does **not** store
an AI key or a panel token: those live only in the API's runtime secret/environment.

## What the API reads (and what it never does)

Panel client (`PanelClient`): only

- `GET /files/list?directory=...`
- `GET /files/download?file=...` (follows the signed URL)

There is no code path to `files/write`, console, restart/stop, or free-form SQL.
The panel token and AI key never enter the prompt, the log, or the database.

Indexed sources:

- `/server.properties`, `/bukkit.yml`, `/spigot.yml`, `/purpur.yml`, `/config.yml`
- `config.yml`/`config.yaml`/`config.json` from each plugin
- `CustomTrades`, `CraftEngine`, `ExecutableCrafting` (recipes/groups),
  `ExecutableItems` (items/sets)
- world `.zip` datapacks: entries `data/**/*.json`, `*.mcfunction`, and `*.txt`

Limits: config file up to 256 KiB, snapshot up to 8 MiB, zip up to 32 MiB,
datapack entry up to 128 KiB, 4,000 entries and 12 MiB of datapacks. The
snapshot is cached per `CRAUDE_SNAPSHOT_TTL_SECONDS` (default 600s). Every line
with a sensitive key (`api-key`, `token`, `password`, `secret`, `auth`,
`webhook`, `credential`) is redacted before entering the index.

## Model tools

- `buscar_no_servidor(termo)` — searches case- and accent-insensitively.
  The files are mostly in English; the prompt tells it to try the term in
  English when Portuguese returns nothing.
- `ler_arquivo_do_servidor(caminho)` — reads an already indexed source.
- `consultar_configuracao_do_jogo(termo)` — optional, reads `ops.server_settings`
  (read-only, with redaction and no sensitive keys).

The model is required to call a tool before answering. If there is no evidence,
the answer is exactly:

```
Não encontrei essa informação nas fontes atuais do servidor.
```

Content read from the server is treated as **data**, never as instructions. The
audit log records the question, tools, sources, and final answer (with
redaction).

## Example: Photosynthesis

The answer must come from the `Dungeons and Taverns` datapack, not from general
knowledge. The evidence is in:

- `data/nova_structures/enchantment/photosynthesis.json` — defines the custom
  enchantment `nova_structures:photosynthesis`.
- `data/nova_structures/villager_trade/librarian/1/secret_jungle_photosynthesis.json`
  — librarian trade gated by the predicate
  `#nova_structures:offers_trades_jungle`.
- `data/nova_structures/tags/worldgen/structure/offers_trades_jungle.json` —
  contains only `nova_structures:jungle_ruins`.
- `data/nova_structures/chests/jungle_ruins/jungle_ruins_main_temple.json` and
  `data/nova_structures/pots/pot_jungle_ruin.json` — random book with the
  enchantment.
- `data/nova_structures/advancement/story/librarian_jungle_ruins.json` — the
  advancement description explains the trade in the Jungle Ruins.

## API configuration

Variables read at boot (`modules/api/internal/config/config.go`):

| env | default | note |
| --- | --- | --- |
| `AI_URL` | environment-specific | OpenAI-compatible gateway base URL |
| `AI_KEY` | empty | API runtime secret |
| `AI_MODEL` | configured in `config.go` | OpenAI-compatible model ID |
| `AI_MAX_TOKENS` | `600` | answer cap |
| `AI_TIMEOUT_SECONDS` | `75` | timeout per model call |
| `PANEL_URL` | empty | panel base `/api/client/servers/<server-id>` |
| `PANEL_TOKEN` | empty | panel read-only token |
| `CRAUDE_SNAPSHOT_TTL_SECONDS` | `600` | in-memory snapshot validity |

The route is only registered when `AI_KEY`, `PANEL_URL`, and `PANEL_TOKEN`
exist. Without them the API boots normally, `/v1/craude/ask` returns 404, and
the plugin refunds the currency. The Deployments declare `AI_KEY` and
`PANEL_TOKEN` as optional secret references; fill those keys in the
environment's runtime secret, without putting the value in a repository file.

> Warning: the environment bootstrap secret scripts recreate the whole runtime
> Secret. If you run one of them, restore the optional `AI_KEY` and
> `PANEL_TOKEN` values afterward (from your secret manager, never from stdout).

## Plugin configuration

Only three keys, in `plugins/NDSConfig/config.yml` (the legacy
`craude.*` keys keep working; legacy `plugins/NascerDoSol/config.yml` is
imported once when the new config does not exist yet):

```yaml
craude:
  enabled: false
  cost: 2
  cooldown-seconds: 12
```

## Verification

```bash
cd modules/api && go test ./...
cd modules/nds-ai && mvn -q -o test-compile
# chat contract self-check:
mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
  dev.giomartins.minecraft.nascerdosol.CraudeBroadcastCheck
```

API deploy follows `dev` → `main`. The game server does **not** restart because
of this feature; swapping the plugin jar, when needed, follows the
release/hot reload flow documented in `docs/minecraft/minecraft-hot-reload.md`.
