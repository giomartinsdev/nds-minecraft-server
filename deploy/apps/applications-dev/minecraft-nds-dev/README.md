# minecraft-nds-dev — operação do dia a dia

Este diretório é o clone do backup de produção com o NDSHearts em teste. O
`deployment.yaml` tem o "por quê" de cada decisão; este arquivo tem o **como**:
os comandos que se rodam depois do boot e que não pertencem a um manifesto.

## Acesso ao console

`RCON` está ligado, herdado do backup (`enable-rcon=true`, porta 25575, senha em
`/data/server.properties`). O shim `rcon-cli` já está na imagem:

```bash
kubectl -n applications-dev exec deploy/minecraft-nds-dev -c minecraft -- bash -c \
  'rcon-cli --password "$(grep ^rcon.password= /data/server.properties | cut -d= -f2)" <comando>'
```

## Chunky: pré-geração de raio 8000

**Estado: configurado, NÃO disparado** (decisão de 2026-11-30). O Chunky está
instalado e o comando abaixo está pronto; disparar é decisão de operação, não
efeito de deploy. Raio 8000 é ~2× o raio 5000 já gerado (393k chunks no
overworld) e ocupa a CPU do servidor por horas.

O raio *não* mora em config: `plugins/Chunky/config.yml` (versão 2) só tem
`language`, `continue-on-restart`, `silent` e `update-interval`. Raio é argumento
de comando (`chunky radius` / `chunky start`), e a seleção vive **em memória** —
não há como persistir no git. Por isso a "configuração" é este bloco de
comandos.

### Disparar (quando quiser)

Num único `exec`, para não perder a seleção entre chamadas:

```bash
kubectl -n applications-dev exec deploy/minecraft-nds-dev -c minecraft -- bash -c '
P=$(grep ^rcon.password= /data/server.properties | cut -d= -f2)
rcon-cli --password "$P" chunky world minecraft:overworld
rcon-cli --password "$P" chunky shape square
rcon-cli --password "$P" chunky center 22 49
rcon-cli --password "$P" chunky radius 8000
rcon-cli --password "$P" chunky start
'
```

O centro `22 49` é o mesmo da tarefa de raio 5000 do backup (não é 0,0 — o spawn
do mundo de produção fica ali).

### Acompanhar

```bash
kubectl -n applications-dev exec deploy/minecraft-nds-dev -c minecraft -- tail -f /data/plugins/Chunky/tasks.log
kubectl -n applications-dev exec deploy/minecraft-nds-dev -c minecraft -- bash -c \
  'rcon-cli --password "$(grep ^rcon.password= /data/server.properties | cut -d= -f2)" chunky progress'
```

O progresso também vai para `/data/plugins/Chunky/tasks/minecraft/world.properties`
(`cancelled`, `chunks`, `time`). Histórico medido: raio 5000 → 393129 chunks em
1h03; nether raio 2000 → 63001 chunks em 22min.

### Custo esperado

| Raio | chunks (aprox.) | tempo (a ~100 ch/s) |
| ---- | --------------- | ------------------- |
| 5000 (feito) | 393k | 1h03 |
| 8000 | ~1006k | ~2h50 |

O `/data` do nó `vps-1` está em **74% (52 GB livres de 193 GB)**. O raio 8000
mais que dobra a região gerada — não é folga confortável. **Medir `df -h /data`
antes**, e usar `chunky pause` se passar de 90%:

```bash
kubectl -n applications-dev exec deploy/minecraft-nds-dev -c minecraft -- bash -c \
  'rcon-cli --password "$(grep ^rcon.password= /data/server.properties | cut -d= -f2)" chunky pause'
```

`cancel` descarta o progresso da tarefa (o chunk já gerado fica). `pause` preserva
e `continue` retoma — mas `continue-on-restart: false` no `config.yml`, então
depois de um restart do pod a tarefa NÃO volta sozinha.

## Despawn de item lixo

O `paper-world-defaults.yml` vem do ConfigMap `minecraft-nds-dev-paper-config`,
montado em `/config` e copiado pelo entrypoint para `/data/config` a cada boot.
Ele traz `alt-item-despawn-rate` ligado com **600 ticks (30s)** para 28 itens de
mineração — inclusive `rotten_flesh`, que não vinha na lista do backup.

O arquivo em `/data/config` é **derivado**: mexer nele à mão perde no próximo
boot. A fonte de verdade é o ConfigMap.

## O que veio do backup e o que é novo

O nome `minecraft-nds-dev` ficou, mas o conteúdo é a base do novo servidor: os
**30 jars** do `~/minecraft-live-final-20261130.tar.gz` (o backup do EnxadaHost)
vivem no PVC, e o `addons.txt` acrescenta o que o backup não tinha —
ChestLockLite, SCore + ExecutableItems/ExecutableCrafting, TickFlow,
Simple Voice Chat (dependência do DVC), LuckPerms, WorldEdit, GrimAC e Axiom
(o servidor; o editor exige o mod de cliente).

Em **2026-12-02** saíram `CrazyEnchantments` e `BetterStructures` (a pedido) e
entraram seis plugins copiados do backup antigo do NDS, com as configs
originais: `TAB 6.2.1`, `PlaceholderAPI 2.12.3` (+ expansions player/ndscoins/
server), `SIR 2.6.1` (+ módulos color/ignore/message/mute/nick/settings e os
extras), `ImageFrame 2026.1.5.0` (com os mapas já criados), `packetevents
2.14.0` (softdepend do ExecutableItems) e `PeyajWhitelist 4.2`.

Dois detalhes que morderam:

- **`SCore` fica.** É `depend` de ExecutableItems e ExecutableCrafting; tirar
  o "score" derruba os itens customizados e as receitas.
- **PeyajWhitelist começa desligado** (`enabled: false` em
  `plugins/PeyajWhitelist/config.yml`), com os 82 nomes da `whitelist.json` já
  importados. Ligar sem revisar a lista é kick na certa para quem entra pelo
  Bedrock (XUID/gamertag): `/pwhitelist add <nome>` e depois `/pwhitelist on`.

Os jars do backup **não** estão no git (são 500 MB de artefato de terceiro):
quem recriar o PVC precisa rodar o `minecraft-restore.sh` do backup antes. O
`dataprep` do `deployment.yaml` só mexe em arquivo, nunca baixa jar.

## Mods de cliente (não entram no servidor)

**Simple Text to Speech** é mod **client-side** (Fabric/Forge) e usa o Simple
Voice Chat, que já roda aqui. Não existe plugin server-side equivalente: o
servidor não tem como instalar um mod de cliente por conta própria, e um jar de
Fabric em `plugins/` só falharia no boot. Quem quiser TTS instala no cliente:

- Modrinth: `simple-text-to-speech` (Simple Text To Speech), `client_side:
  required` / `server_side: unsupported`; exige o Simple Voice Chat instalado
  no cliente também.
- O servidor já aceita a conexão de voz (`voicechat` 2.6.27, porta 26395/UDP).

O mesmo vale para qualquer outro mod de cliente. O que o servidor entrega é o
resource pack (CraftEngine + `gui-pack`), não mods.

## CustomTrades: NPCs, e só com preço em item

O `customtrades-1.3.0.jar` (Modrinth `pnYsliWy`) está em `addons.txt`. Ele cria
NPCs comerciantes (`/ct create <Nome> <villager|wandering_trader|...>`, depois
`/ct edit` olhando para o NPC) e **não** mexe nos villagers vanilla — esses são
o datapack `nds_balance`.

O plugin foi escrito em volta do **PlayerPoints** e declara ele como opcional.
Sem o PlayerPoints instalado (é o caso aqui, de propósito: não entra uma segunda
moeda na economia), o boot registra:

```
[CustomTrades] Failed to register events ... PlayerPoints does not exist
```

Isso é esperado e só afeta trades configurados com custo em **pontos**: esses
não funcionam. Trades com preço em **item** usam o `MerchantRecipe` normal do
servidor e funcionam sem o PlayerPoints. Regra prática: todo trader criado aqui
tem que ter custo em item. Se um dia o PlayerPoints entrar, o listener volta a
registrar e os custos em pontos passam a valer.

Dados ficam em `plugins/CustomTrades/` (traders, config), que o reset de mundo
não apaga.

## Balanceamento: o que foi medido no mundo novo

O datapack `nds_balance` está em `balance-pack/` (README próprio, com a tabela
completa). Rodado com **os 8 datapacks do servidor** (Terralith, Incendium,
Nullscape, Structory, D&T, T&T, Terratonic e o `nds_balance`, mesma ordem de
carga do dev) num Paper 26.3-248, os offers gerados por `getOffers()` foram:

- bibliotecário nível 5 → livros fixos de **Eficiência II / Inquebrável II**
  (32 esmeraldas + livro). Nenhum Mending, Silk Touch, Fortuna ou nível III+.
- ferramenteiro nível 5 → picareta de diamante com Eficiência I ou Inquebrável I,
  **64 esmeraldas, 1 uso**.
- armeiro nível 5 → peitoral de diamante **64**, capacete **49–51**, 1 uso.
- armadilhas de encantamento do pool antigo não apareceram; só `protection`,
  `unbreaking`, `efficiency`, `sharpness`, `smite`, `bane_of_arthropods`,
  `piercing`, `power` e `projectile_protection`, no máximo nível II.
- os trades de compra continuam: 16 ferro → 1 esmeralda, 8 diamantes → 1
  esmeralda; o graveto → esmeralda foi removido.
- golem: `balance.iron-golem-spawn-chance: 0.35`, `limit: 2`, `radius: 16`
  (só `VILLAGE_DEFENSE`; golem construído pelo jogador não passa pelo filtro).

O seed do mundo de validação é `3510971015912252450` (sorteado em 2026-12-04) e
o E2E do `tools/mc-agent` fechou **26/26** em um reset anterior, incluindo o
craft e o uso da mochila.

## Anticheat (GrimAC) e borda do overworld

O **GrimAC** (`paper:grimac`, build 2.3.75-e42fa43) entra pelo `addons.txt` e
embute o PacketEvents 2.14.1 relocado — não conflita com o `packetevents`
2.14.0 já usado pelo SCore/ExecutableItems. Ele nasce em modo **alerta**, sem
punição automática (o default do Grim é `Punishments.enabled: false`); quem
tem `grim.alerts` (OP por padrão) recebe os avisos. Para ligar punição, editar
`plugins/GrimAC/config.yml` e reiniciar.

A borda do **overworld** fica em **15.000 de diâmetro** (7.500 blocos para cada
lado do 0,0), com dano de 0,2/bloco depois de 5 blocos de buffer. Ela é um
datapack (`world-pack/`, `nds_world`), não um comando solto: o reset apaga o
`level.dat`, onde a borda mora, e o `minecraft:load` do pack reaplica em todo
boot e em todo mundo novo. O `dataprep` copia o `nds_world.zip` para o stash e
para o mundo atual, do mesmo jeito que o `nds_balance`.

Conferir em jogo:

```bash
kubectl -n applications-dev exec -c minecraft deploy/minecraft-nds-dev -- \
  rcon-cli 'worldborder get'
```

## Axiom

O `paper:axiom-paper-plugin` (6.0.1+26.3) é só a **metade servidor** do
editor: quem edita precisa do mod de cliente Axiom. Ele não depende de
Via/TAB/NMS (declara `api-version: 26.3`) e o `addons.txt` o instala em todo
boot.

Quem é OP já tem `axiom.all` (default OP). Para liberar a edição para não-op,
conceder `axiom.default` pelo LuckPerms — é o conjunto que o autor recomenda
para servidor público. Config em `plugins/AxiomPaper/config.yml`: os padrões
limitam pacote a 32 KB, reach a 256, blueprint sharing desligado e
spawn/delete de entidades fora do `axiom.default`.

## Mundo: reset por seed (2026-12-04)

O `initContainer` `dataprep` zera o mapa uma vez e grava
`/data/.world-reset-2026-12-04-2` no PVC. Enquanto o marcador existir, restart
nenhum apaga o mundo de novo.

O reset de 2026-12-03 existiu para **validar o balanceamento antes de migrar
para produção** (seed `20261203`). Os resets de 2026-12-04 só trocaram a seed:
`20261203` → `6915017188620095228` → `3510971015912252450` (env `SEED` do
Deployment). O `dataprep` grava a seed no `server.properties` antes do `rm -rf`
e faz backup do mundo anterior:

```
/data/backups/world-before-seed-2026-12-04-2.tar.gz   seed 6915017188620095228, minutos de vida
/data/backups/world-before-seed-2026-12-04.tar.gz     seed 20261203, 1h de vida
/data/backups/world-before-seed-2026-12-03.tar.gz     clone de PRODUÇÃO, preservado
```

O que **não** é apagado: `plugins/` (configs, bancos, `professions.db`,
`ExecutableItems/`, `customtraders/`), `whitelist.json`, `ops.json`,
`usercache.json` e os **datapacks** (Terralith, Incendium, Nullscape, Structory,
Dungeons & Taverns, `nds_balance` e `nds_world`), que ficam no stash
`/data/.datapacks` e são devolvidos em `world/datapacks` no mundo novo.

Para zerar de novo **mantendo a seed** (decisão consciente, apaga
inventários/avanços):

```bash
kubectl -n applications-dev exec deploy/minecraft-nds-dev -c minecraft -- \
  rm -f /data/.world-reset-2026-12-04-2
kubectl -n applications-dev rollout restart deploy/minecraft-nds-dev
```

Para trocar a seed, o reset é um commit: mudar `SEED` no Deployment e trocar o
sufixo de data no `marker` e no `backup` do `dataprep` (o nome novo evita
sobrescrever o backup anterior e obriga o próximo reset a ser explícito).
Trocar só o `SEED` num mundo já gerado não muda nada; só o próximo reset.
O mundo de validação é descartável; o de produção é migrado depois que os
números acima forem conferidos em jogo.

## Resource pack: o do Bedrock é outro (`bedrock-ui-pack/`)

O `item_model` que o cliente Java lê **não existe no Bedrock**. O pack do
CraftEngine é formato Java, e o Geyser não converte um no outro (wiki:
*"Geyser does not convert resource packs from the Java Edition format into the
Bedrock edition format"*). Consequência no celular: o botão do formulário cai
na textura vanilla do material — a picareta na profissão, por exemplo — e,
quando o material não tem textura em Bedrock, o cliente desenha o **cubo roxo
e preto**. Era o caso de `HEART_OF_THE_SEA` (o arquivo é
`heartofthesea_closed`) e de `BELL` (o sino é bloco, não item).

`bedrock-ui-pack/` resolve os dois lados, com dois mecanismos diferentes:

- **pack** — `build_bedrock_ui_pack.py` pega os MESMOS 37 PNGs do `gui-pack/`
  (a arte é uma só), achata em `textures/items/<nome>.png`, escreve o
  `item_texture.json` e fecha `dist/nds-ui.mcpack`. O initContainer
  `bedrock-ui-pack` copia para `plugins/Geyser-Spigot/packs/` em todo boot.
- **mapping** — `dist/nds-ui.json` vai para `custom_mappings/`. É o que ensina
  o Geyser a trocar um **item real** com `item_model` pelo item Bedrock. O
  botão do formulário não precisa: ele manda path de textura e resolve direto
  no pack. Hoje só a **mochila** usa este caminho (`CHEST` +
  `nascerdosol:icons/backpack`); sem o mapping ela aparece como baú comum.
  Mapear `minecraft:chest` não atinge os baús do jogo — o Geyser casa por
  `item_model`.
- **plugin** — `Portal.texture(material, model)`: o `model` (`icons/profissoes`)
  vira `textures/items/profissoes` e ganha do material; o mapa por material
  fica só de fallback, com os dois nomes errados corrigidos.

```bash
# gerar e conferir (o check falha se um ícone do código não estiver no pack,
# se um item real estiver sem mapping, ou se o mapping apontar para fora do atlas)
python3 bedrock-ui-pack/build_bedrock_ui_pack.py --out bedrock-ui-pack/dist
python3 bedrock-ui-pack/check_bedrock_ui_pack.py bedrock-ui-pack/dist/nds-ui.mcpack
# -> ok: 37 texturas, 37 nomes referenciados no código, 37 na prancha
```

**Subir `PACK_VERSION` a cada mudança de conteúdo**: o cliente Bedrock guarda o
pack por UUID+versão, e com a mesma versão reaproveita o cache — o jogador
continua vendo o pack antigo. Mapping e pack novo só entram no próximo join;
`/geyser reload` faz o servidor conhecer os dois sem reiniciar o Java.

Os PNGs ficam em 32x32; `textures/item_texture.json` existe para o cliente que
resolve pelo atlas em vez do arquivo. `backpack` está no pack e no mapping —
é ícone do menu e item de inventário ao mesmo tempo.

## Resource pack do Java: um só, pelo CraftEngine

Os itens customizados usam `item_model` — sem o pack o jogador vê a textura
errada. O caminho do backup (`selfHostPack` do SCore, que
serve em `/score/<pack>` na porta do jogo) **está quebrado no Paper 26.3**:
qualquer GET volta `404` e o próprio ExecutableItems registra
`Unexpected end of file from server` no boot. Por isso o pack é servido pelo
CraftEngine, que também sabe costurar os outros packs dentro do dele.

O jar **não** é provisionado pelo deploy: se o PVC não tiver
`plugins/CraftEngine-*.jar`, o `postStart` (`ce reload all`) falha em silêncio e
ninguém recebe pack. Instalar a quente com
`/plugman load CraftEngine` (não precisa de restart) e conferir
`plugins` + `Loaded pack: nds-mounts. Default namespace: ndscommon`.

Config (uma vez, no PVC; não vem do git):

- `plugins/CraftEngine/config.yml`
  - `resource-pack.merge-external-zip-files` lista
    `ExecutableItems/__textures__/ExecutableItems_Pack_1_21_4.zip` (caminho
    relativo a `plugins/`).
  - `resource-pack.supported-version.min: 1.21.4` — o pack precisa abrir na
    versão **mais antiga** que entra (ViaVersion traduz 1.21.4+); com
    `min: server` o pack saía com formato 97 e o cliente antigo recusaria.
  - `delivery.strict-player-uuid-validation: false` — servidor offline-mode não
    manda o header `X-Minecraft-UUID`.
- `plugins/ExecutableItems/config.yml`: `selfHostPack: false`. Só o
  CraftEngine manda pack; dois hosts brigando (e um deles em 404) geram erro no
  cliente.

Gerar/regravar: no CraftEngine 26.11 o `ce reload all` **responde por RCON**;
se a versão instalada reclamar, entre como op e rode `/ce reload all` no jogo.

Conferir o zip gerado e o download real:

```bash
kubectl -n applications-dev exec deploy/minecraft-nds-dev -c minecraft -- \
  python3 -c "import zipfile,json;z=zipfile.ZipFile('/data/plugins/CraftEngine/cache/hosted/default/resource_pack.zip');print(len(z.namelist()));print(json.loads(z.read('pack.mcmeta'))['pack'])"
# {"pack_format": 46, "supported_formats": {"min_inclusive": 46, ...}}
```

O URL entregue ao cliente é `http://<ip>:25566/download/default?token=...`
(token de uso único, 1 min). O `curl` só recebe 200 com
`-A "Minecraft Java/1.21.4"`; sem o User-Agent o CraftEngine responde 403 de
propósito (`deny_non_minecraft_request`).

Depois de mexer no `ExecutableItems_Pack_1_21_4.zip`, rodar `/ce reload all`
de novo para o pack incorporar o zip atualizado. O mesmo vale
para qualquer mudança em `gui-pack/`: o initContainer reescreve a árvore, mas o
zip que os clientes baixam só é regerado no reload. No boot isso já é
automático (o `postStart` do container `minecraft` espera o servidor responder e
roda `/ce reload all`); mudança a quente, sem restart, continua manual.

### A skin dos menus (`gui-pack/`)

O menu `/nds` no Java não usa textura de baú: o fundo é um **glyph de fonte**
do tamanho da janela inteira de 54 slots (176x222, inventário do jogador
incluído) desenhado no título do inventário. O
pacote mora aqui (`gui-pack/`, PNG gerado por `make_gui.py`) e o initContainer
`gui-pack` do Deployment copia para `plugins/CraftEngine/resources/nds-gui/`
antes do servidor subir — `pack.yml` na raiz e os assets em
`resourcepack/assets/nascerdosol/...` (a árvore que o CraftEngine lê; assets
solto na raiz do pacote são ignorados em silêncio). O CraftEngine mescla no pack
único que ele já hospeda, então não existe download novo nem segundo host.

O rótulo **"Inventory"** é desenhado PELO CLIENTE em #404040 por cima do glyph.
Em vez de uma faixa clara de largura total (que cortava o painel), a arte tem um
pill curto em y=125..137, só atrás do texto. A arte cobre também as 4 fileiras
do inventário do jogador, mas os slots continuam sendo os do vanilla — o item
do jogador cai no lugar certo.

**A cópia é com `cp -L`**: o ConfigMap é montado com symlinks (`..data`); copiar
o symlink produz um pacote vazio para o gerador e o glyph some sem erro.

Conferir que o glyph entrou no pack gerado:

```bash
kubectl -n applications-dev exec deploy/minecraft-nds-dev -c minecraft -- \
  python3 -c "import zipfile;z=zipfile.ZipFile('/data/plugins/CraftEngine/cache/hosted/default/resource_pack.zip');print([n for n in z.namelist() if 'nascerdosol' in n])"
# assets/nascerdosol/font/gui.json, assets/nascerdosol/textures/gui/menu.png
```

Mexeu no `make_gui.py`? Rode o script, commite o PNG (o ConfigMap é gerado do
git) e, **depois do rollout**, rode `/ce reload all` no jogo.
O CraftEngine NÃO reescreve o zip no boot: ele só regenera num reload, e sem
isso o PNG antigo continua sendo servido. Mesma regra do pack do ExecutableItems.

Para ver o menu sem abrir o jogo, `gui-pack/preview.py` compõe a arte com os
ícones e o título usando as texturas/fonte da 1.21.4 e grava
`/tmp/nds-v2-preview.png`. Mudou o seed de `nds`? Atualize `ITEMS` no preview.

### A mochila

O item `Mochila NDS` é craftável e abre o baú virtual direto:

```
couro couro couro
couro  baú  couro
couro couro couro
```

São **8 couros + 1 baú**. O ícone (`backpack.png`, 16×16) entra no mesmo pack
dos menus como `icon-backpack.{png,item,model}` e o plugin aponta o componente
`minecraft:item_model` para `nascerdosol:icons/backpack`. O item é
**intransferível por nome**: o que o identifica é o PDC `nascerdosol:backpack`
(byte 1), então um baú renomeado não abre o baú virtual.

O clique direito no ar (ou num bloco comum) abre o baú; em cima de baú, mesa ou
outro bloco interativo, o bloco ganha — segure agachar para usar a mochila. O
conteúdo é o MESMO de `/nds -> Baú virtual`, não uma cópia.

Teste no servidor (o bot crafta na bancada e usa o item):

```bash
cd tools/mc-agent && node agent.mjs backpack
```

### Trims: elytra, escudos, espadas e lanças

Quatro packs do Modrinth (os mesmos do Planet Minecraft), na build 26.3:

| pack | o que adiciona |
| --- | --- |
| `goats_elytra_trims` | elytra trimável (inteira e quebrada) |
| `ks_tiered_shields` | escudos de ouro/cobre/diamante/netherite + rebalance do escudo |
| `sword_trims` | todas as espadas trimáveis |
| `ks_spear_trims` | todas as lanças trimáveis |

Eles não entram como ConfigMap (são ~12 MB e ~2.900 arquivos) nem no git. O
initContainer `trim-packs` roda `trim-packs/merge.py` a cada boot: baixa as
versões **fixas** do CDN do Modrinth para `/data/.trim-cache` e monta

- `world/datapacks/nds_trims.zip` — receitas e a tag
  `minecraft:trimmable_armor` com elytra, `#minecraft:swords`,
  `#minecraft:spears` e as 4 peças de armadura. Sem a tag a bancada de smithing
  recusa o item;
- `plugins/CraftEngine/resources/nds-trims-mc` (`namespace: minecraft`) — atlas,
  modelos e texturas da elytra;
- `plugins/CraftEngine/resources/nds-trims-kspack` (`namespace: kspack`) —
  escudos, espadas e lanças.

A união é obrigatória porque os quatro reescrevem os mesmos dois arquivos
(`assets/minecraft/atlases/items.json` e `trimmable_armor.json`): sem mesclar,
o último carregado apaga o trim dos outros. O `merge.py` também poda do atlas as
texturas de picareta/machado/pá/mace (e a variante `kspack:` da elytra, que vem
no namespace `minecraft`) — elas só existem nos packs vizinhos que não
instalamos, e referenciar PNG ausente enche o log do cliente.

No boot o CraftEngine loga `missing texture` para cada variante de material
(`sword_coast_trim_emerald`, `elytra_trim_iron`, ...). Esses PNGs não existem
como arquivo de propósito: são gerados pelo `paletted_permutations` do atlas no
cliente, igual às armaduras vanilla. É ruído esperado, não pack quebrado.

Sem rede o initContainer **não** falha o boot: loga e mantém o pack anterior.
Para atualizar, troque a URL/versão em `trim-packs/merge.py`; o cache é por nome,
então apague `/data/.trim-cache` se trocar o conteúdo mantendo o nome.

## Nether e End fechados (2026-12-04)

Só o overworld está aberto. O initContainer `pack-config` aplica a cada boot,
de forma idempotente:

- `config/paper-global.yml` → `misc.enable-nether: false`
- `bukkit.yml` → `settings.allow-end: false`

Os dois arquivos vêm do backup e **não** estão no ConfigMap `/config`, então o
`sed` sobrevive à cópia do entrypoint (que só sobrescreve o que está no
ConfigMap). Nem o Paper nem o Bukkit regeram esses valores num restart.

Para reabrir, troque os dois `false` por `true` no bloco do `pack-config` em
`deployment.yaml` e reinicie o deploy.

## Bedrock (Geyser + Floodgate)

O Geyser 2.12 que veio do backup é **NetherNet-only**: `transport: raknet` é
reescrito para `nethernet` no boot, então só clientes Bedrock **26.60+** entram
(RakNet saiu do Geyser). O join tem duas etapas, ambas na porta 26600:

1. **TCP 26600** — sinalização embutida (`signaling.mode: builtin`). É ela que
   entrega ao cliente o endereço/porta UDP do jogo.
2. **UDP 26600** — gameplay (WebRTC).

Config no PVC (`plugins/Geyser-Spigot/config.yml`, não vem do git):

```yaml
bedrock:
  port: 26600
  webrtc-port: 26600
  transport: nethernet
  signaling:
    mode: builtin
    advertise-addresses: ["168.138.135.6:26600"]
    stun-discovery: false
```

Sem `advertise-addresses` o STUN anunciava a **porta de origem do NAT**
(11869/10052), que não existe para quem vem de fora. No deployment, o
`containerPort` do Geyser é **26600** (era 10074, do backup) para casar com o
`hostPort: 26600`; com 10074 o DNAT mandava o Bedrock para uma porta morta.

Teste de sinalização (de fora, tem que devolver JSON):

```bash
curl http://168.138.135.6:26600/v1/join
# {"name":"Minecraft 26.3 - servidor dos amigos","protocol":2225,"version":"26.62",...}
```

Teste de gameplay UDP (o pacote tem que aparecer no `tcpdump` do host):

```bash
ssh ubuntu@168.138.135.6 'sudo -n tcpdump -Uni any "udp and port 26600" -c 5'
# em outra máquina:
python3 -c 'import socket;socket.socket(socket.AF_INET,socket.SOCK_DGRAM).sendto(b"x",("168.138.135.6",26600))'
```

**Estado em 2026-12-02:** o TCP responde 200 em `/v1/join`, mas **nenhum UDP
entra** no host — testado em 26600, 26395 (voz) e 3478 (TURN), zero pacotes.
É a *security list* da OCI, não o cluster (o DNAT de `hostPort` está correto e
"fura" o `INPUT` do host). Liberar ingress **UDP 26600** (e 26395, se a voz for
usada) para `0.0.0.0/0` na subnet resolve; sem isso o cliente passa da
sinalização e trava no handshake de 30 s.

O Floodgate avisa `empty prefix` no boot: os nomes de Bedrock entram sem
prefixo. Funciona, mas um nome de Bedrock igual ao de uma conta Java colide —
se aparecer, definir `username-prefix` em `plugins/floodgate/config.yml`.

## Plugins que entram por download

A lista é o ConfigMap `minecraft-nds-dev-addons` (`addons.txt`), lida por
`MODRINTH_PROJECTS=@/templates-addons/addons.txt`. Sem `REMOVE_OLD_MODS`: os 30
jars do backup continuam no PVC. Para conferir o que carregou:

```bash
kubectl -n applications-dev logs deploy/minecraft-nds-dev -c minecraft | grep "Loading server plugin"
```

## Limpeza de plugin do `dataprep`

Todo boot, antes do servidor: remove `voicechat-bukkit-2.6.25.jar` (o addon
instala o 2.6.27; dois jars com o mesmo `plugin.yml` dão `Ambiguous plugin name
'voicechat'`) e as pastas `LagFixer`, `RoseGarden`, `MagmaCore`, `MyPet` e
`SongodaCore`, que não têm jar no backup. É idempotente e não falha o boot.

## Performance

- `SIMULATION_DISTANCE=5` e `VIEW_DISTANCE=10` (o jogador vê longe; redstone,
  crescimento e IA só rodam num raio de 5 chunks).
- `alt-item-despawn-rate` em 600 ticks (30 s) para 28 itens de mineração
  (inclui `dirt` e `cobblestone`; é ele que segura o lixo depois do ajuste
  abaixo).
- `USE_AIKAR_FLAGS=true` (G1 com regiões de 32 MB) no heap de 4G.
- TickFlow e UltimateStacker ligados (villager preso, redstone em loop, mob
  stack). No TickFlow, `fast-trash-despawn` está **desligado** — ver abaixo.
- `unsupported-settings.disable-world-ticking-when-empty` continua `false` de
  propósito: ligar economiza CPU com o servidor vazio, mas para fazenda e
  fornalha de quem está offline. É decisão de gameplay, não de performance.

### Drops de bloco sumindo em 1 tick (2026-12-03)

Sintoma: quebrar grass block (dropa dirt), pedra (cobblestone), terra, cascalho,
andesito, diorito ou granito mostrava o item por um instante e ele sumia.

Causa: o `fast-trash-despawn` do TickFlow escuta `ItemSpawnEvent` e chama
`item.setTicksLived(5100)` para esses 7 materiais. O 5100 assume o
`item-despawn-rate: 6000` do Spigot (6000 − 5100 = 900 ticks = 45 s), mas o
`spigot.yml` deste servidor está em **1200** (60 s). Age 5100 já nasce acima do
limite, então o item é removido no tick seguinte.

Correção: `fast-trash-despawn.enabled: false`. A lista que ele cobria já está no
`alt-item-despawn-rate` do Paper (30 s), então não se perde nada. O
initContainer `pack-config` reaplica o `false` a cada boot (idempotente); num PVC
recém-criado o config do TickFlow só existe depois do primeiro boot, então nesse
primeiro boot o drop ainda some até o restart seguinte.

Medido em 2026-12-02, servidor vazio (sem jogador):

| quando | CPU do pod | TPS (1m/5m/15m) |
| --- | --- | --- |
| logo após o boot, com o processo órfão na VPS | 2077m | 10,8 |
| depois de matar o órfão e estabilizar | 79–96m | 20,0 / 18,8 / 18,8 |
| depois do suite completo do `tools/mc-agent` (13 cenários), vazio | 58m | 20,0 / 20,0 / 20,0 |

O pico de 2 núcleos era um `java` do servidor antigo que sobrara rodando na VPS
(não era o pod). Se o TPS cair de novo, o primeiro lugar a olhar é
`ps -eo pid,pcpu,cmd | grep java` **na VPS** antes de culpar plugin.
