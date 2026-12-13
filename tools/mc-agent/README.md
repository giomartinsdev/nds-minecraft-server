# mc-agent — o agente que testa as profissões de verdade

Um cliente Minecraft real (mineflayer) que entra no servidor de dev, vira staff,
constrói a própria arena e **joga**: quebra parede, derruba árvore, cai de 10
blocos, bebe poção. As asserções são sobre o mundo (bloco, vida, durabilidade,
item no inventário) — nunca sobre o relatório do próprio plugin.

## Por que existe

Um teste unitário chama o `AbilityEngine` e prova que o método roda. Não prova
que um `BlockBreakEvent` de um jogador de verdade abre 3×3, nem que o atributo
de alcance aparece sem relogar. Foi assim que os bugs anteriores passaram: o
código compilava, o catálogo prometia, e ninguém tinha entrado para conferir.

## Como rodar

```bash
cd tools/mc-agent
npm install
node agent.mjs              # todos os cenários
node agent.mjs catalog       # um cenário
node agent.mjs --list        # nomes
```

| variável | padrão | para quê |
| --- | --- | --- |
| `MC_HOST` | `mc.giomartins.dev` | host do servidor |
| `MC_PORT` | `25566` | porta do dev |
| `MC_USER` | `nds-agent` | nome do bot (precisa estar na whitelist) |
| `MC_VERSION` | `1.21.4` | **protocolo do cliente**; o dev tem ViaBackwards traduzindo 1.21.4 → 26.3 |
| `MC_PASSWORD` | — | quando o servidor está em `online-mode=true` |

O bot precisa de `whitelist add nds-agent` e `op nds-agent` (nível 4): ele usa
`/fill`, `/gamemode`, `/effect` e `/ndsa profissao` — as mesmas portas do staff,
sem tocar em SQLite.

Com o **GrimAC** instalado o bot se autoconcede `grim.exempt` no login
(`lp user <uuid> permission set grim.exempt true`). Sem isso o Grim devolve o
bot para o chão no meio de um cenário (setback da simulação) e cliques como
"abrir a bancada" chegam fora de alcance. A permissão é por **UUID** porque
`nds-agent` tem hífen e o LuckPerms recusa esse nome como username.

No fim do suite o agent apaga as 26 arenas (plataformas de pedra em `y=250`,
`x=200..1700`). Elas ficam em chunks **não carregados**, então cada uma leva um
`forceload` antes do `fill air` — sem isso o `/fill` responde "not loaded" e a
plataforma fica no mundo para quem entrar depois.

## O que cada cenário prova

| cenário | prova |
| --- | --- |
| `backpack` | crafta 8 couros + 1 baú, confere PDC/`item_model` e o clique direito abre o baú virtual |
| `catalog` | cada uma das 10 profissões, nível 1→10→25→40→50, reporta exatamente os efeitos do catálogo; `resetar` zera |
| `miner-3x3` | 3×3 vertical na parede, 3×3 no chão olhando para baixo, picareta de ferro **não** abre, agachado desliga |
| `tree-fell` | um golpe derruba o tronco inteiro |
| `reach` | `+3` de `block_interaction_range` aplicado na hora, sem relogar |
| `fall-damage` | queda de 10 blocos dói menos no nível 25 |
| `durability-save` | 25% menos durabilidade em ~60 blocos |
| `extra-drop` | 66 minérios de ferro isolados: nível 1 rende 66, nível 40 rende ~76 (15% de extra) |
| `compact` | nível 50 às vezes dropa `raw_iron_block` |
| `scaffold` | shift+clique ergue 3 blocos e cobra 3 |
| `architect` | shift+clique assenta 3×3 e cobra 9 |
| `potion-long` | poção dura ~1,5× no nível 40 |
| `growth` | farinha de osso amadurece o trigo a 2 blocos |

O servidor manda o resource pack do CraftEngine na **fase de configuração** e
só conclui o login quando o cliente responde; o `installTickEnd` responde
`accepted`/`loaded` por ele (o `acceptResourcePack` do mineflayer cobre só o
pacote da fase de jogo). Sem isso o bot fica preso em `keep_alive` e nunca
chega ao spawn.

O `/ce reload all` no CraftEngine 26.11 responde **por RCON**; em versões mais
antigas o comando era só de jogador (entre como op e rode no jogo).

A arena é flutuante em `y=250`, uma coluna por cenário, e é limpa com `/fill …
air` no começo de cada um. O mundo de teste fica como estava.

## Montarias (`live-mounts.mjs`)

Teste ponta a ponta do `NDSCommon` (doma por item, selas, montaria). Roda
separado do `agent.mjs` porque precisa de outro protocolo:

```bash
node live-mounts.mjs   # 54 asserções; sai != 0 em falha
```

- **Cliente `26.1`, não `1.21.4`.** O ViaVersion engole o `use_entity` de um
  cliente 1.21.4: nem o plugin nem o vanilla veem o clique direito (ordenha,
  tosquia e doma ficam mudas; ataque continua). De 26.1 para cima o clique
  chega.
- **Plataforma antes do teleporte.** `waitForChunksToLoad` leva mais de um
  segundo e um jogador teleportado para o ar cai ~34 blocos nesse tempo,
  ficando fora de alcance de tudo summonado em `y=121`.
- **`data get entity <e>` completo vem truncado** (~130 chars) pelo feedback
  do comando: leia um caminho por consulta (`... Tame`, `... BukkitValues`) e
  a velocidade com `attribute <e> minecraft:movement_speed base get`.
- **`bot.dismount()` não desmonta no 26.x** (manda `player_input{jump}`, o
  cavalo pula) e `bot.vehicle` não é limpo quando o servidor manda
  `set_passengers: []`. O teste verifica o desmonte no servidor
  (`RootVehicle`) e o provoca pelo caminho do plugin (sela sai do slot →
  "A sela saiu: desmontando") ou matando a montaria (`stopForMount`).
- **Sneak sintético não marca `isSneaking()`** no servidor, então "remover
  sela agachado" fica como N/A; a remoção da sela em si é coberta pelo slot.
- Em creative o `consume` do plugin não baixa a pilha; a doma é provada pela
  mensagem + dono no PDC.

## Poção Potente (`live-potion.mjs`)

Teste ponta a ponta da habilidade de brew do Alquimista (nível 15). O bot
apenas **fica ao lado** da mesa — quem enche e dispara a fornada é o RCON
(`/item replace block`), então não depende de clique nem de menu:

```bash
node live-potion.mjs   # sai != 0 em falha
```

- **Os slots do container não são os do menu:** `0..2` garrafas, `3`
  ingrediente, `4` combustível. Ingrediente em `0` é pólvora de blaze dentro de
  um slot de garrafa e a mesa nunca ferve (medido: oito fornadas de 30 s sem
  sair de `awkward`).
- **Vanilla só inicia se TODAS as garrafas aceitarem a mesma receita.** Uma
  poção `strong_strength` parada ao lado de garrafas `awkward` trava a mesa
  para sempre. Por isso o teste usa três `awkward` e lê a saída.
- **A habilidade atribui a mesa ao jogador mais próximo em 4 blocos**
  (`AbilityEngine.nearby`), não a quem clicou — sem o bot ao lado, nada roda.
- **O roll é 40% por fornada**: uma tentativa seca é resultado legítimo, então o
  script repete (12 tentativas ≈ 0,2% de falso negativo). O `BREW_SAVE` (25%,
  ingrediente devolvido ao slot 3) é o sinal de que o handler rodou naquela
  fornada, independente do roll.
- **`data get block … Items` vem truncado** (~130 chars): leia o caminho
  exato, `Items[{Slot:0b}].components."minecraft:potion_contents".potion`.

## Coração na bancada (`live-heart-star.mjs`)

Teste ponta a ponta do buraco "coração vale como nether star" (13/12/2026).
Crafta o coração numa bancada de verdade, pega o resultado e tenta usá-lo na
grade do beacon:

```bash
node live-heart-star.mjs   # sai != 0 em falha
```

- **Três provas, uma bancada**: o craft do coração continua saindo
  `nether_star`; o mesmo item na grade do beacon deixa o resultado vazio; uma
  nether star vanilla ainda crafta beacon (controle).
- **Vários corações, em ordem**: se o coração do jardineiro já tem dono no dev,
  o resultado some (`onPrepare`) e o teste passa para o próximo craftável
  (`traveler`, `creeper`). Só se todos tiverem dono o craft fica N/A — é dado,
  não regressão.
- **Mão vazia antes de abrir a bancada**: com bússola na hotbar selecionada o
  right-click na mesa é interceptado pelo servidor e **nenhum** `windowOpen`
  chega (medido: `hand=compass`, zero janelas; mão vazia abre 3/3). O sintoma
  parece "a bancada não abriu" e o bot ainda leva `forcedMove` para cima da
  mesa — `emptyHand()` resolve antes de cada tentativa.
- **`agent.clear()` não recebe resposta neste servidor** (medido: o
  `minecraft:clear` do jogador volta sem linha nenhuma); o setup limpa pelo
  console (`minecraft:clear <bot>` via RCON).
- **`bot.blockAt` quer `Vec3`**: `agent.blockAt({x,y,z})` existe justamente
  para não estourar `pos.floored is not a function` com objeto cru.
- **Clique de janela, não `bot.craft`**: o mineflayer guarda a mesa entre
  chamadas e um clique numa janela fechada falha em silêncio (mesmo motivo do
  `craftManual` dos cenários).
- **`ssh` pendurado vira "a bancada não abriu"**: o `q()` do harness é
  `ssh + kubectl exec`; sem `ConnectTimeout`/`ServerAliveInterval` um TCP morto
  segura o processo por minutos e o `/tp` nunca chega. O transporte sai com
  `timeout` de 150 s e erro explícito quando falta resposta de algum comando.

## Armadilhas do dev que já custaram um teste

- **Coleta é a ~1 bloco dos pés** (`getNearestPlayer(item, 1.0)`), não do corpo
  inteiro. Uma parede de 3 de altura só entrega a fileira de baixo: varra
  também as alturas, senão o teste lê "0 drops" com o plugin dropando certo.
- **`COBBLESTONE` é "lixo" no TickFlow** (`fast-trash-despawn` + a lista de
  materiais do jar). A drop de `stone` morre antes de alguém pegar; por isso o
  teste de drop usa `iron_ore`.
- **`/data get` e respostas de selectors não chegam ao cliente traduzido**
  (ViaBackwards 1.21.4 → 26.3): meça pelo mundo, ou pelas *effect packets*
  (`bot.entity.effects`) no caso de poção.
- **`waitForTicks` depende de pacotes de tick que o 26.3 atrás do ViaBackwards
  nem sempre manda** — o harness conta tempo de parede.
- **Com o Grim, o `tick_end` precisa fechar dos dois lados do move** e os
  pacotes de posição são espaçados em ~80ms (`installTickEnd`): o PacketEvents
  relocado do Grim agrupa um burst e o Paper vê dois moves no mesmo tick, o que
  derruba a conexão com `invalid_player_movement`. Moves extras são coalescidos
  (o último vence), nunca descartados.
- Renomear um jar para `.off` **é desfeito no boot** (o deploy restaura o
  arquivo); para desligar um plugin de verdade tem que sair da imagem/manifesto.
- **`/clear` é interceptado pelo SIR** ("Chat has been cleared") e não limpa
  inventário; use `minecraft:clear` (idem `/give` → `minecraft:give`).
- **`/tp` sem namespace tem cooldown** (anuncia "Teleporting..." e ignora
  teleportes seguidos — medido: a posição parava de mudar no meio de uma
  varredura). Use `minecraft:tp`, que aplica toda chamada.
- **Só um bot por nome**. Dois processos com `nds-agent` ao mesmo tempo se
  derrubam ("You logged in from another location") e o que sobrevive fica sem
  resposta a tudo. O agente agora aborta o suite com a razão em vez de relatar
  13 falhas falsas — mas a causa é sempre dois clientes iguais.
- **Veinminer encadeia `#c:ores` sem sneak** (`mustSneak: false`,
  `searchRadius: 1`). Uma parede sólida de `iron_ore` é uma veia só e some com
  um golpe; qualquer teste que conte drops por bloco precisa de minérios com
  2 blocos de distância em todos os eixos (`oreWall` no `scenarios.mjs`).
- **`bot.dig()` mente sobre o sucesso** quando o servidor recusa (fora de
  alcance): ele marca ar no cliente e devolve `true`. O único veredito é o
  mundo do servidor (`fill … air replace <bloco>` ⇒ "Successfully filled N").
  Foi assim que uma parede de 21 blocos "quebrou 22" com 12 ainda de pé.
- **Sobra de drop contamina contagem**. Um run abortado deixa `raw_iron` no
  chão; o próximo `collectDrops` recolhe e o cenário "rende mais que o
  possível". `resetArena` mata `@e[type=item]` (não afeta `item_display`) e
  cada fase mata de novo antes de contar.
- **Pickup é por AABB**: teleportar em cima (às vezes) pega, varrer na frente
  não. `collectDrops` teleporta no item mais próximo (filtrado por
  `nbt={Item:{id:"minecraft:raw_iron"}}`) até o servidor dizer que não há mais
  — varrer `@e[type=item]` sem filtro gasta a volta inteira em flora caída.
