# NascerDoSol — o plugin do servidor de Minecraft

Um plugin Paper 26.3 que **não sabe nada** sobre o que desenha. Ele pede o menu
à [`minecraft-api`](../minecraft-api), desenha os slots e devolve o clique.

A consequência prática: mudar um texto, um item, um slot ou a ordem dos
candidatos é um `UPDATE` no Postgres — não um rebuild de jar nem um restart do
servidor.

## O que ele faz

São cinco comandos. `/nds`, `/hidearmor`, `/craude` e `/guild` são do jogador;
`/ndsa` é de quem tem `nascerdosol.admin`. `/nds` e `/ndsa` abrem a mesma
superfície: formulário nativo no Bedrock, baú com a skin de site no Java.
Guildas moram nas telas do `/nds`; o `/guild` é só o atalho do chat.

| | |
|---|---|
| `/nds` | abre o menu raiz configurado. Não aceita argumento |
| `/ndsa` | abre a central do admin |
| `/ndsa recarregar` | relê o `config.yml` |
| `/ndsa stats [jogador]` | loga as estatísticas de um jogador |
| `/ndsa teste` | pede o menu, monta o inventário e loga slot a slot — diagnóstico sem jogador |
| `/ndsa codec` | ida e volta do payload de um item encantado — o que só funciona com servidor vivo |
| `/hidearmor` | alterna: esconde a sua armadura de todo mundo, sem tirar o item. O estado fica em `hidearmor.json` |
| `/craude <pergunta>` | pergunta ao assistente do servidor. Cobra `craude.cost` (2) NDSCoins antes de chamar a API e estorna se ela falhar. A resposta é neutra e sai das fontes reais do servidor (configs e datapacks), com uma linha pública `Craude » <pergunta> — <resposta>` (sem exibir o nome do jogador). Enquanto a API responde, o jogador recebe a cada 5s um tell privado de que o Craude ainda está pensando |
| `/guild <tag> <mensagem>` | manda uma linha para o chat da guilda dona do tag. Só membro fala (admin também); o autor vê o próprio eco e os outros membros recebem pelo feed |

### A tag de guilda no TAB

Guildas não têm menu de chat próprio: criar, convidar, escolher a tag e ver o
ranking são telas dentro do `/nds`, e o `/guild <tag> <mensagem>` manda a linha
sem abrir baú. A única coisa que um baú não desenha é
a linha do TAB, e é para isso que existe o placeholder.

`%ndsguilds_tag%` (PlaceholderAPI) mostra a tag que o jogador escolheu exibir no
perfil. O `GuildTagCache` busca `GET /v1/guilds/tags?colors=1` a cada minuto — é
a única parte pública da associação: nem guilda, nem cargo, nem lista de membros,
nem conversa. O `colors=1` é explícito para que um plugin antigo, que não traduz
o código de cor, continue recebendo a tag crua; a expansão traduz `&c` para `§c`
antes de desenhar. **A cor é da guilda** (`guilds.color`): quem pinta é o dono ou
um co-líder, e todos os membros que mostram a tag recebem o mesmo código. Tag de
admin não pertence a guilda e sai sempre branca — ver
[`docs/minecraft/guildas-tag-cor.md`](../../docs/minecraft/guildas-tag-cor.md).
Quem não escolheu tag recebe string vazia, nunca `null` (um placeholder nulo é
desenhado cru no TAB). Sem PlaceholderAPI a expansão não é registrada e o resto
do plugin segue igual.

```
mvn -q -o test-compile
mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
    dev.giomartins.minecraft.nascerdosol.GuildTagCheck
```

### As notificações ao vivo

O servidor não tem canal de push: o plugin pergunta. A cada três segundos ele
manda o elenco **online** inteiro em uma requisição (`POST /v1/notifications`,
um lote como o da carteira) e recebe o que aconteceu desde o último aviso que
mostrou. O cursor — "até aqui eu já avisei" — vive na memória do
`NotificationFeed`, não numa tabela: a rota é leitura pura e nunca marca a caixa
de entrada como lida.

O aviso aparece na **barra de ação** (`&8[&e✦&8] título detalhe`) com um som
curto, um por vez, numa fila por jogador. A sidebar ganha a linha "Novidades: N"
quando o badge da caixa não é zero. Os tipos são os mesmos da caixa (venda,
compra, Pix, missão, diária, boas-vindas, enquete encerrada) mais os avisos do
admin e os convites de guilda.

O jogador escolhe o que quer receber na tela **Notificações** do `/nds`; tudo
nasce ligado. Desligar um tipo silencia só o aviso na tela — a caixa de entrada
continua guardando o fato. O admin manda um aviso em `/ndsa` → **Avisos**, para
todos ou para um jogador; o texto é perguntado no chat e fica em `notices`, então
quem estava offline vê depois na caixa.

```
mvn -q -o test-compile
mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
    dev.giomartins.minecraft.nascerdosol.NotificationCheck
```

### O sinal da carteira

`POST /v1/wallets/adjust` leva um valor **assinado**: positivo credita, negativo
cobra. A primeira versão do `/craude` passava o custo como veio, então cada
pergunta *creditava* 5 NDSCoins — a mensagem dizia `(-5)` e o log da API
registrava `"amount":5`. Nada no compilador pega um sinal trocado, e um saldo
subindo de cinco em cinco não chama atenção.

Por isso o `ApiClient` expõe `charge` (dona do sinal de menos) e `refund`, e o
`WalletSignCheck` fixa o formato na rede: `charge` manda `-5`, `refund` manda
`+5`, `adjust` positivo manda `+5`.

```
mvn -q -o test-compile
mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
    dev.giomartins.minecraft.nascerdosol.WalletSignCheck
```

### O `/craude` responde com fontes reais do servidor

O plugin não chama mais o gateway de IA e não guarda chave nenhuma. Ele cobra,
chama `POST /v1/craude/ask` na API e transmite a resposta neutra que voltar. A
API lê configs e datapacks atuais pelo painel da Enxada, em modo somente
leitura, e só responde com o que encontrar nas fontes; sem evidência, a resposta
é `Não encontrei essa informação nas fontes atuais do servidor.`

A linha pública é um broadcast do servidor (Adventure, `Server.broadcast`),
**não** o comando `say`: o console do painel rejeita `§` e o comando ainda
passaria pelo formatador de chat. Custo, cooldown, saldo e erro continuam
privados de quem chamou. O plugin só tem `craude.enabled`, `craude.cost` e
`craude.cooldown-seconds` no `config.yml`.

O `CraudeBroadcastCheck` fixa o contrato da linha: prefixo neutro `Craude »`,
pergunta e resposta juntas na mesma linha, sem o nome do jogador, uma linha só, corte de tamanho,
remoção de rótulos antigos e nenhuma persona ou diálogo:

```
java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
    dev.giomartins.minecraft.nascerdosol.CraudeBroadcastCheck
```

Arquitetura, fontes, limites e variáveis da API:
[`docs/minecraft/craude.md`](../../docs/minecraft/craude.md).


`/nds` ignorar argumento era bug: a linha era lida como subcomando e, quando não
batia com nenhum, abria o menu do próprio jogador mesmo assim — então `/nds @p`
parecia fazer algo e não fazia. Agora responde `Uso: /nds`.

Quem tem a permissão `nascerdosol.admin` (OP por padrão) também vê o painel de
configuração dentro do menu. Essa é a **única** regra de negócio que mora no
plugin: ele checa `player.hasPermission(...)` e manda `admin: true` na leitura e
no clique. A API recusa o painel sem o flag (403 na leitura, mensagem de
permissão na ação) — quem decide quem é admin é o Paper, não o cliente.

## A mochila

Um item craftável que abre o **baú virtual** direto, sem passar pelo `/nds`:

```
couro couro couro
couro  baú  couro
couro couro couro
```

São 8 couros + 1 baú. O resultado é uma `Mochila NDS` (stack 1) com o ícone do
`gui-pack`; clique direito abre o mesmo baú virtual do menu, então o conteúdo é
compartilhado com `/nds -> Baú virtual`.

A identidade do item é uma chave no **PersistentDataContainer**
(`nascerdosol:backpack`), não o nome: um baú renomeado ou com o mesmo
`item_model` não abre nada. A receita é registrada em runtime por `Backpack`
(sobrevive a reset de mundo e a instalação nova); o ícone é o trio
`textures/item/icons/backpack.png` + `items/icons/backpack.json` +
`models/item/icons/backpack.json` no `gui-pack`.

## A superfície: a mesma tela no Bedrock e no Java

As telas de entrada (`nds`, `ndsa`, `nds_shop`) não são um segundo menu: são o
mesmo `GET /v1/screens/<id>` das telas de baú. As tabelas `screens`/`screen_items`
continuam sendo a fonte de verdade, o clique continua indo para `POST
/v1/click` e as ações (`open`, `command`, `message`, `close`) continuam as
mesmas. O que muda é só COMO a tela chega:

- **Bedrock** (Floodgate presente): um `SimpleForm` do Cumulus, com título,
  texto e um botão nativo com ícone por item. O Floodgate já embarca o Cumulus;
  o plugin não instala nada.
- **Java**: o mesmo baú de sempre, vestido pela skin de site (abaixo) — o
  cabeçalho vira a faixa do topo e cada item vira um card no grid.

Uma regra de layout: **slot 4 é o cabeçalho**, não um botão. O nome vira o
subtítulo e o lore vira o texto do formulário. Todo outro item real é botão, em
ordem de slot; vidro é decoração e nunca vira botão.

### A skin de site (resource pack)

O visual "de site" não é um webview — Minecraft não tem um. É a técnica do
UltimateGUI: um **glyph de fonte** do tamanho da janela do baú (176x222)
colocado no título do inventário. No cliente atual (26.3), como no 1.21.8, o
título é desenhado antes dos ícones, então a arte faz o papel de fundo e os
itens aparecem por cima, nas posições de sempre. No 1.21.4 — que só entra via
ViaVersion — a ordem é inversa e a arte cobriria os ícones; se isso importar, a
saída é uma variante da arte sem os cards.

Os arquivos moram em `k8s/apps/applications-dev/minecraft-nds-dev/gui-pack/`
(`make_gui.py` desenha o PNG) e são copiados por um initContainer para
`plugins/CraftEngine/resources/nds-gui/`, que o CraftEngine já mescla no pack
único do servidor — nenhum download novo para o jogador.

O título é montado em `Renderer.title`:

| caractere | o que faz |
|---|---|
| `U+E001` | espaço de -8px: cancela o recuo de 8px do título |
| `U+E000` | o PNG de 176x222, branco (título de baú é cinza e tingiria a arte) |
| `U+E002` | espaço de -165px: devolve o cursor para dentro do cabeçalho |

A skin só entra em inventário de 54 slots e só para cliente Java com o pack.
Bedrock não converte glyph de fonte Java, e o `SimpleForm` é o visual nativo
dele.

### Ícones dos itens (item models)

Os desenhos de coração e dos controles (loja, voltar, fechar, ranking,
profissões, NDSCoin, formulário) são **item models**, não glyphs: a API manda
`model` no item (`icons/coracao_zumbi`), o `Renderer` aplica
`minecraft:item_model` e o pack resolve `assets/nascerdosol/items/<model>.json`
→ `models/item/<model>.json` → `textures/item/<model>.png`. O material continua
sendo o fallback de quem joga sem o pack e no Bedrock; o admin que troca o
ícone no editor apaga o model, então a escolha dele vence.

### Por que não JSON UI

JSON UI é a camada de resource pack que estiliza os formulários (`server_form`),
não um transporte de dados: ela não consegue buscar ranking, enquete ou loja.
Quem entrega os dados é o formulário; o JSON UI só pode dar a "pele" por cima.
A superfície usa o formulário nativo no Bedrock e a skin de baú no Java; um tema
de JSON UI pode entrar depois sem tocar no plugin.

### Floodgate é opcional

As classes do Cumulus são `provided` e só são carregadas quando
`Bukkit.getPluginManager().getPlugin("floodgate")` existe e o jogador é
Floodgate. Sem o jar, `PortalSurfaces.isBedrock` é sempre falso e todos abrem o
baú com a skin; o resto do plugin funciona igual.

O painel cria votação pedindo o nome **numa bigorna**: a API devolve um
`prompt`, o plugin fecha o menu e abre o campo de renomear. O jogador escreve e
pega o item de resultado para confirmar; fechar a janela cancela. O texto volta
num clique com `prompt`/`text`. No Bedrock, onde o container vira formulário, a
resposta continua sendo a próxima linha do chat (`PromptListener`).

O `/ndsa teste` existe porque a maior parte dos erros está entre "a API respondeu
JSON" e "o cliente desenhou o item": material que não existe nesta versão,
cabeça com UUID inválido, baú de tamanho fora da lista. Esse caminho só era
exercitado por um jogador clicando — e não há jogador às 3h da manhã.

O `/ndsa stats [jogador]` lê as estatísticas e loga uma linha com os números e o
tempo que a leitura levou. Existe para conferir o contrato do perfil
contra o arquivo `stats/<uuid>.json` do mundo sem precisar de um jogador
clicando. Aceita nome de jogador deslogado (a fonte é o arquivo do mundo).

## O item da loja: quem entrega, e por que aqui

A loja de NDSCoins é o único fluxo em que o plugin **muda o inventário**. Todo o
resto (texto, item, preço, saldo) é dado que a API manda desenhar; o item em
custódia é diferente: o banco guarda os bytes, mas só o Paper sabe se a mochila
tem espaço.

O contrato (`Dto.ItemPayload`) é um `data` **opaco** em base64 com **uma**
unidade, mais `amount` como a quantidade separada. Nada de "material + nome":
uma espada encantada, um item renomeado, uma poção com efeito customizado vivem
no NBT, e qualquer contrato de campos fixos perderia tudo isso. A API nunca lê
`data` — ela guarda e devolve.

**Anunciar** (`take_held`). A API cria o anúncio e pede que o plugin tire da mão
o stack que ele mesmo serializou, **antes** da mensagem e do broadcast. O
payload que volta a ser removido é o que foi enviado, não o que está na mão no
momento da resposta: o jogador pode ter trocado de item durante o round trip.
Sem esse passo o vendedor ficaria com o item na mão **e** com o anúncio na loja —
item do nada.

**Comprar / remover** (`item`). A API já tirou o item da custódia, então o plugin
é o **último** passo e o único que pode falhar. Duas regras:

1. `Delivery.fits` mede o espaço **antes** de qualquer coisa, contando stack
   parcial do mesmo item (63 gunpowder cabem mais 1, não 0). Sem espaço, nada é
   adicionado e a compensação acontece na hora.
2. Se ainda assim faltar espaço (outro plugin encheu no meio), o que entrou é
   **tirado de volta** e o jogador fica exatamente como antes.

A compensação usa a chave que a resposta trouxe: `sale_id` → `POST
/v1/sales/{id}/refund` (a compra é desfeita e o dinheiro volta); `listing_id` →
`POST /v1/listings/{id}/restore?caller={uuid}` (o anúncio volta para a loja). As
duas são idempotentes, então um retry de rede não paga ninguém duas vezes, e o
`caller` faz a API recusar um relato sobre o anúncio de outra pessoa. **O
broadcast da venda só sai depois que o item está de fato no inventário** —
anunciar uma compra que está sendo estornada seria mentira no chat de todo mundo.

**Anunciar sem o item sair.** O caminho inverso existe: o anúncio nasce na API e
só depois o plugin tira o stack. Se ele já não estiver na mochila (jogado no chão,
guardado num baú, morte no meio do round trip), `takeHeld` varre os 36 slots,
remove o que existe e reporta em `POST /v1/listings/{id}/cancel?caller={uuid}`
**quantas unidades saíram de verdade**. A API ajusta o anúncio a esse número, ou o
remove se foi zero — sem isso o vendedor ficaria com o item **e** com a venda, e a
loja prometeria um item que nunca existiu. A API também recusa um número **maior**
que o anúncio: o relato é uma afirmação, e aceitar 192 unidades para um anúncio de
1 inventaria custódia.

## O baú virtual: lock, journal e o 409

O baú (e a prateleira) salva o inventário inteiro no close, com **versão
otimista**: o save carrega a versão que o plugin leu ao abrir e a API recusa uma
versão velha com **409**. Se o save não chega na API (rede, 500, 409, servidor
fechando), o snapshot vai para um **journal em disco** e o container fica
**travado** até esse journal ser reaplicado na próxima abertura.

A regra que evita travar pra sempre: **o lock vive exatamente enquanto o journal
existe.** Um save que cai na API apaga o journal e solta o lock. Logo, um lock
**sem** journal não protege nada — a próxima abertura o descarta e segue (cura
sem admin). Foi o que faltava: no double-close do Bedrock, o primeiro close
falhou (409), gravou o journal e travou; o save do quit aplicou o snapshot e
apagou o journal, **mas o lock em memória ficou**. O jogador lia "fale com um
admin" para sempre, sem nenhum arquivo para o admin achar.

Duas exceções que continuam bloqueando de propósito:

1. **Sem journal no disco** (o disco também falhou ao gravar): não há o que
   reaplicar, abrir mostraria o estado velho da API e perderia as mudanças em
   silêncio. Esse lock nunca se solta sozinho; só um save posterior que dê certo
   ou um destrave de staff.
2. **409 com conteúdo diferente** no replay: não é "já aplicado", é conflito de
   item de verdade. Fica travado e espera decisão humana (comparar o que a API
   tem com o que o journal pede). Um 409 com conteúdo **igual** é adotado: o
   snapshot já está na API, então descarta o journal e solta o lock.

Para destravar, `ndsa pendentes` lista os containers travados e `ndsa destravar
<uuid> [bau|prateleira] confirmar` descarta o journal e solta o lock. Use o
**UUID**: o destrave por nome só resolve olhando os arquivos de journal, então
um lock órfão (sem journal) não é encontrado pelo nome.

`ChestLockCheck` fixa as regras acima (bloqueio com journal, cura do lock órfão,
lock sem journal nunca some sozinho, release no sucesso, escopo por container e
por jogador):

```
mvn -q -o test-compile
mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
    dev.giomartins.minecraft.nascerdosol.ChestLockCheck
```

## Respostas fora de ordem

Cada requisição recebe um número de sequência por jogador, e a resposta mais nova
manda na tela — sem isso dois cliques rápidos desenham o menu do clique antigo em
cima do novo. Mas **só a navegação** é descartada quando a resposta chega atrasada.
A API já gravou o que respondeu, então uma compra atrasada ainda entrega o item,
um `take_held` atrasado ainda tira o stack e uma falha de entrega ainda chama o
estorno. Ignorar a resposta inteira perdia o item de custódia sem ninguém para
estornar.

## Estatísticas: quem lê, e por que é rápido

As estatísticas do perfil **não** ficam no banco. O Paper é o dono do mundo, e a
API não tem como ler `stats/<uuid>.json`; então o plugin lê e manda os números na
mesma requisição que pede a tela (`st_*` na query) ou no corpo do clique
(`stats`). Não existe cópia guardada que possa ficar velha.

O detalhe que importa é o custo. O perfil precisa do total minerado e do bloco
mais minerado, e o Bukkit não tem "top N" nem total: só substatística por
material. Uma varredura ingênua (~1.200 materiais, descobrindo chave inválida por
exceção) media **7 a 10 segundos** travando a main thread — o jogo congela para
todos. Além disso, no caminho **offline** cada `getStatistic` relê o arquivo do
disco (~3,5 ms).

As defesas, em `Stats.java`:

- **Chaves validadas uma vez.** A lista de materiais/tipos que aceitam
  `MINE_BLOCK`/`USE_ITEM`/`KILL_ENTITY` é montada na primeira chamada e reusada;
  depois não há exceção no caminho quente.
- **Uma passada por eixo.** Total, destaque E ranking saem da mesma varredura:
  cada material/tipo já é visitado, então a lista do detalhamento sai de graça.
- **Só as telas do perfil pagam.** `statsIfNeeded` só lê quando a tela é `perfil`
  ou começa com `perfil_` (as três de detalhamento).

Medido depois: **89 ms** na primeira chamada (monta o cache) e **~5 ms** nas
seguintes, com os mesmos números do arquivo.

`PLAY_ONE_MINUTE` **não** é minutos: é ticks (20/s). O plugin converte para
segundos; multiplicar por 60 transformaria 18h em 3 anos. E `USE_ITEM` não é
"bloco colocado" — o Bukkit não tem essa estatística —, por isso a categoria se
chama "Itens usados": o número inclui balde, comida e semente.

### Os rankings do detalhamento

Clicar numa categoria abre a lista do maior para o menor. Quem **monta e ordena**
o ranking é o plugin, não a API: só o Paper sabe quantos tipos de mob existem, e
ordenar lá seria reordenar uma lista que já podia vir pronta.

- As três listas (`mobs`, `blocks`, `items`) viajam no objeto `stats` do **corpo
  do clique**, não na query — uma lista de ~50 nomes por eixo não cabe numa URL.
- Ordem: contagem decrescente, **nome crescente no empate**. Desempatar por ordem
  de enum faria o menu "trocar de lugar" sozinho entre aberturas.
- Cada linha leva `icon`: **ovo de invocação** para mob, o próprio material para
  bloco e item. O jogo só tem cabeça para cinco mobs (zombie, creeper, esqueleto,
  piglin, dragão), então o ovo é o único ícone que existe para todos — e mostra a
  cara do mob, em vez da cabeça de Steve que a lista usava antes.
- Bloco do mundo pode **não ser item**: o ranking de minerados guarda o que foi
  quebrado, e `CARROTS` (a plantação), `POTATOES`, `FIRE`, `KELP_PLANT` existem
  como `Material` mas `new ItemStack` lança neles. `Materials.toItem` traduz para
  o que sobra ao colher (`CARROT`, `POTATO`, `GLOW_BERRIES`) e usa `BARRIER`
  quando não há equivalente. Sem isso, **uma** cenoura no ranking fechava a tela
  inteira — o `Renderer.build` agora também degrada um slot em vez de derrubar
  o menu.
- Linha com contagem zero não é enviada; a API trata lista vazia como "Nada
  registrado".
- O nome sai de `pretty(enum)` (`ENDERMAN` → "Enderman") e não é traduzido: o
  nome que o jogador vê vem do **cliente**, e traduzir exigiria uma tabela de
  ~800 nomes que envelhece a cada versão.
- **PVP tem só o total.** `PLAYER_KILLS` conta jogadores derrubados, mas o Paper
  não grava *quem* — então não há ranking de PVP, só a categoria com o número.


```
[NascerDoSol] slot 10 EMERALD                    "Votação"
[NascerDoSol] slot 11 COMMAND_BLOCK              "Configurações de admin"
[NascerDoSol] slot 16 PLAYER_HEAD                "Meu perfil"
[NascerDoSol] slot 26 BARRIER                    "Fechar"
[NascerDoSol] OK: main (27 slots, 27 itens, 0 vazios)
```

## Build

```bash
mvn package        # → target/NascerDoSol.jar
```

Java 25 (o mínimo do Paper 26.3). `paper-api` é `provided`: o servidor já tem a
API, empacotar uma segunda cópia dá `NoSuchMethodError` no primeiro plugin que
depender de outra versão.

## Publicação

Push em `apps/minecraft-plugin/**` dispara
`.github/workflows/minecraft-plugin-release.yml`, que:

1. builda o jar **dentro** do `Dockerfile` (palco Maven) e confere ali mesmo:
   `plugin.yml` presente, classe principal presente, `paper-api` **não**
   empacotado — jar inválido falha o build, em vez de subir e o `/nds`
   sumir sem explicação;
2. publica a imagem no registry do cluster (`nascerdosol@sha256:...`), com o jar
   em `/NascerDoSol.jar` sobre um busybox;
3. grava o digest em `k8s/apps/applications/minecraft/deployment.yaml` via
   `.github/scripts/bump-digest.sh` — o mesmo script de todas as outras imagens.

### Por que imagem, e não asset de release

O desenho original era release do GitHub + `curl` no initContainer. Ele quebrou
por um detalhe que só aparece rodando: **o repositório é privado**, então
`releases/download/<tag>/NascerDoSol.jar` devolve **404** para quem não tem
token (a URL da API com `Accept: application/octet-stream` entrega, mas exigiria
um PAT de longa duração dentro do cluster, por um jar de 29 KB).

A imagem reusa o que já existe: o mesmo `build-push-cluster` (túnel SSH até o
registry interno), o mesmo `bump-digest.sh`, o mesmo `registry-credentials` que
os pods já declaram. E o digest da imagem faz o papel do sha256 do arquivo: o
kubelet confere o manifesto antes de o container existir, então não há download
para truncar no meio — nem `sha256sum`, que o busybox não tem.

## Instalar

O caminho normal é **automático**: o Deployment `minecraft` tem um initContainer
que copia o jar da imagem para `/data/plugins/NascerDoSol/` e reescreve o
`config.yml` com a `MC_API_KEY` do Secret a cada boot. Publicar é `git push` em
`apps/minecraft-plugin/**`; o bump do digest é do workflow.

Manual (outro servidor, sem k8s), que é só o que o initContainer faz na mão:

1. Build (ou `docker run --rm nascerdosol:... cat /NascerDoSol.jar`):

   ```bash
   cd apps/minecraft-plugin && mvn package   # → target/NascerDoSol.jar
   ```

2. Copie o jar para `plugins/`.
3. Escreva `plugins/NascerDoSol/config.yml`:

```yaml
api-url: "http://minecraft-api.applications.svc.cluster.local:8099"
api-key: "o-mesmo-API_KEY-do-Secret-da-api"
root-screen: "nds"
timeout-seconds: 5
error-message: "&cO menu está indisponível agora."
permission-message: "&cVocê não tem permissão para isso."
```

Se o servidor de jogo roda **fora** do cluster (é o caso do provedor), troque
`api-url` pelo host público e use a chave da API de produção:

```yaml
api-url: "https://minecraft-api.giomartins.dev"
```

### Ranking de todos os jogadores (`stats-sweep-minutes`)

O Placar lê `player_stats` na API, e essa tabela só aprendia sobre um jogador
quando ELE abria o próprio perfil. Num servidor com cinquenta jogadores, o
ranking mostrava três.

Com `stats-sweep-minutes: 15` o plugin lê os arquivos que o Paper **já grava**
(`world/players/stats/*.json` e `usercache.json`) e manda o retrato de todo mundo
num único lote. O que importa para quem opera:

- roda numa thread **assíncrona** e só lê arquivos: não toca no tick, não abre
  menu, não fala com o jogo. Jogador não sente;
- o intervalo é medido no **relógio de parede**, não em ticks: um servidor a 10
  TPS continua varrendo a cada 15 minutos reais, em vez de esticar para 30;
- a hora jogada também é de relógio. `play_time` é incrementado por TICK, então
  sob lag ele creditava menos tempo do que o jogador ficou online. O
  `PlaytimeClock` sementeia uma vez de `play_time/20` e passa a contar a sessão
  real, guardada em `plugins/NascerDoSol/playtime.json` (perfil e Placar usam a
  mesma fonte);
- se falhar, o pior caso é um ranking de 15 minutos atrás — o próximo ciclo manda
  números mais novos;
- `0` desliga (é o padrão do código: um `config.yml` antigo não começa a mandar
  requisições sozinho depois de trocar o jar).

Não precisa de pod, de PVC montado em outro lugar, nem de RCON: o plugin está
dentro do servidor e lê o próprio mundo.

O `permission-message` só aparece quando a API responde **403** — o jogador
clicou em "Configurações de admin" sem ter `nascerdosol.admin`. Ele existe
separado porque `error-message` ("indisponível agora") faria o jogador tentar de
novo para sempre, quando o problema é permissão e não vai passar.

4. Reinicie o servidor.

A `api-key` **não** vai no git: no cluster ela vem do Secret `minecraft`
(`MC_API_KEY`), e o `config.yml` é reescrito no boot pelo initContainer. Ver
`k8s/bootstrap/minecraft-secret.sh`.

## Fechar o servidor (whitelist)

O servidor herdou `online-mode=false` e **whitelist desligada** do provedor
antigo: quem tem o endereço entra. Restaurar o mundo restaurando esse estado é
deliberado — mudar o gate é decisão de operação, não efeito colateral de
migração. Para fechar, o caminho que funciona com `online-mode=false` é o
NobleWhitelist (name-based; a vanilla grava UUID e não aceita "adicionar pelo
nome").

O pacote ainda não está no PVC, então o `RCON_CMDS_STARTUP` do Deployment não o
invoca: um comando apontando para plugin ausente loga erro em todo boot sem
fazer nada. O fechamento é um ato único, nesta ordem:

```bash
# 1. baixar (Modrinth), dentro do pod. A imagem do itzg tem `curl` e `jq`.
kubectl -n applications exec deploy/minecraft -c minecraft -- bash -c \
  'curl -fsSL -o /data/plugins/noble-whitelist.jar \
     "$(curl -fsSL https://api.modrinth.com/v2/project/noble-whitelist/version | jq -r ".[0].files[0].url")"'

# 2. reiniciar para o Paper carregar o plugin
kubectl -n applications rollout restart deploy/minecraft
kubectl -n applications logs -f deploy/minecraft -c minecraft   # aguarde "Done"

# 3. semear quem entra e ligar. `on` é fail-closed: enquanto não rodar, o
#    servidor continua aberto — a ordem importa.
kubectl -n applications exec deploy/minecraft -c minecraft -- rcon-cli "noblewl add name <Nick>"
kubectl -n applications exec deploy/minecraft -c minecraft -- rcon-cli "noblewl on"
```

Depois disso, o estado vive no disco do plugin e sobrevive a restart. Para que
um restore futuro não suba aberto, acrescente as duas linhas em
`RCON_CMDS_STARTUP` (idempotentes: o segundo boot loga "Entry already exists").

## Como ele desenha

- **Texto**: códigos `&` do banco (`&6`, `&l`) viram Component via
  `LegacyComponentSerializer.legacyAmpersand()`. MiniMessage de propósito **não**:
  o banco é editável por quem nunca abriu a doc do Adventure, e `&6` é o que essa
  pessoa já conhece de outros plugins.
- **Material**: nome do Bukkit (`EMERALD`) ou do vanilla (`minecraft:emerald`).
  Um typo vira `BARRIER` — degrada **um** item, nunca o menu inteiro; o jogador
  ainda consegue clicar em "fechar".
- **Brilho**: `setEnchantmentGlintOverride`, que não adiciona enchant de verdade
  (nada de "+1 Sharpness" no tooltip).
- **Cabeça**: `PLAYER_HEAD` com `PlayerProfile` do UUID + nome. Em offline-mode o
  UUID é derivado do nome, então não precisa de rede do servidor de auth.
- **Slot**: tamanho validado contra `{9,18,27,36,45,54}` e slot fora do tamanho é
  ignorado — o servidor não confia cegamente no que chega pela rede.

## Por que o plugin não guarda o menu atual

Toda resposta de clique que abre menu traz o menu **inteiro**. O plugin não tem
cache nem "menu atual": ele desenha o que chegou. Um restart não prende ninguém
num menu velho, e a resposta de um clique antigo não sobrescreve uma tela nova
(ver `Pending`).

## Threading

O HTTP é assíncrono (`java.net.http.HttpClient`); o resultado volta para a main
thread com `runTask` antes de tocar em inventário. Bukkit não é thread-safe:
abrir inventário fora da main thread derruba o servidor com "Asynchronous
inventory access".

O próximo menu é aberto **um tick depois** do clique. Abrir dentro do handler faz
o cliente receber "fechou, abriu" no mesmo instante — o menu pisca e o clique
seguinte pode cair no inventário errado.

## Estrutura

| arquivo | papel |
|---|---|
| `NascerDoSolPlugin` | `/nds` e `/ndsa`, ciclo de vida, main-thread hop, permissão de admin |
| `ApiClient` | o único ponto que fala HTTP; sem cache, sem fallback |
| `Renderer` | `Dto.Render` → `Inventory` (o único lugar que sabe desenhar) |
| `Backpack` | a mochila craftável: receita, PDC e clique direito que abre o baú |
| `MenuHolder` | o "quem sou eu" de cada inventário: tela + mapa slot→key |
| `MenuListener` | clique/arrasto/saída; cancela o comportamento vanilla; sela o `admin` |
| `PromptListener` | prompt da API: bigorna no Java, chat no Bedrock |
| `AnvilPrompt` | o inventário de bigorna: campo de texto e item de confirmar |
| `Pending` | descarta respostas fora de ordem; lembra a última tela |
| `Portal` | a superfície de portal: cabeçalho (slot 4), botões em ordem, ícones do Bedrock |
| `PortalSurfaces` | pergunta ao Floodgate se o jogador é Bedrock e carrega o form |
| `BedrockPortal` | o form nativo; carregado por reflexão, só em servidor com Floodgate |
| `Dto` | espelho de `apps/minecraft-api/internal/domain/model.go` |
