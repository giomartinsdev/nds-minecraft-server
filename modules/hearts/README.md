# NDSHearts

Coração é **posse**, não item. Se o jogador tem, ele tem — sempre ativo, sem
equipar. Cada coração vale **+1 coração de vida** (2 HP) e traz efeitos
criativos; `iron` é a exceção de +3.

```
matar o mob -> rolagem de chance -> posse no Postgres, um dono por kind
  ↓
+2 HP por coração + passivos, em join/respawn/troca de mundo
  ↓
doar pela coleção, ou vender o VALE na loja e o comprador usa
  ↓
matar outro jogador -> NÃO rouba nada
morrer para mob/lava/queda -> pode devolver 1 ao pool (nunca o último)
1 em cada 16 drops sai shiny (✦ cosmético, permanente)
```

Não existe mais `/hearts` nem `/ndshearts`: a coleção abre pelo botão do menu
`/nds` (plugin NascerDoSol), e o lado admin é a aba **Corações** do `/ndsa`
(ou `/ndsa coracoes dar|tirar <jogador> <kind|tudo>`).

## Posse única no mundo inteiro

`kind` é **chave primária** da tabela de donos. Um coração pertence a um jogador
por vez, e não há caminho no jogo que crie uma segunda cópia:

- conquista PvE só funciona se o coração estiver **livre**;
- PvP não transfere nada: matar jogador não rouba coração;
- admin (`/ndsa coracoes dar`) transfere a posse de quem tinha;
- a coleção permite **doar** um coração seu para outro jogador online.

## O que vive em cada lugar

| lugar | o que guarda | por quê |
|---|---|---|
| `nds_hearts_owners` | `kind` → `owner` | a regra “um dono por coração” é constraint |
| `nds_hearts_progress` | `(uuid, kind)` → progresso | matar 150 esqueletos é progresso, não posse |
| `nds_hearts_cooldowns` | `(uuid, habilidade)` → pronto em (epoch ms) | relog e restart não devolvem o botão |
| `config.yml` | catálogo (ícone, vida, efeitos, encounter) | adicionar coração é uma seção, sem Java |
| `shiny.yml` | kinds que já saíram shiny | cosmético, não muda posse nem schema da API |

## Onde a posse é gravada

O plugin continua dono da regra; o armazenamento é escolhido nesta ordem:

1. **API HTTP** (`storage.api-url` + `storage.api-key`): o servidor de jogo
   pode rodar fora do cluster e não resolve o Postgres interno. As rotas
   `/v1/nds-hearts/*` da `minecraft-api` são um espelho **burro** das três
   tabelas — quem decide posse, progresso e recarga continua sendo o jar. O
   schema é aplicado pelo boot da API. É o modo do servidor restaurado.
2. **Postgres direto** (`storage.database-url`): o modo do dev no Kubernetes,
   que continua vindo de `NDS_HEARTS_DATABASE_URL`.
3. **memória**: sem nenhum dos dois, o jogo funciona mas a posse se perde no
   restart.

As variáveis `NDS_HEARTS_API_URL`, `NDS_HEARTS_API_KEY` e
`NDS_HEARTS_DATABASE_*` vencem o `config.yml`. No modo API, o join carrega o
progresso e as recargas do jogador; o uso de habilidade não faz requisição na
thread do jogo.

## Modelo do catálogo

```yaml
hearts:
  creeper:
    name: "<gradient:#4ade80:#166534>Coração de Creeper</gradient>"
    icon: CREEPER_HEAD
    hearts: 1                 # 1 = +2 HP; iron usa 3
    acquire:
      type: encounter         # cada abate rola `chance`
      entity: CREEPER
      chance: 0.0005          # 1 em 2.000 abates
      source: wild            # ignora spawner/ovo/summon; `any` libera
    passive:                  # o que faz SEMPRE
      - explosive_end         # habilidade do plugin (ver lista abaixo)
    on_hit:                   # quando VOCÊ acerta
      - type: explosion
        chance: 0.2
        power: 1.6
    on_crit:                  # quando o golpe é crítico
      - type: explosion
        chance: 0.35
        power: 2.4
    on_damaged:               # quando VOCÊ leva dano
      - type: dodge
        chance: 0.25
```

Tipos de efeito: `fire`, `slow`, `poison`, `wither`, `levitation`,
`mining_fatigue`, `blindness`, `weakness`, `nausea`, `hunger`, `darkness`,
`glowing`, `explosion`, `knockback`, `damage`, `heal`, `lifesteal`, `dodge`,
`deflect`, `reflect_fire`, `thorns`, `ink`.

Passivas de poção: `resistance`, `fire_resistance`, `water_breathing`,
`dolphins_grace`, `night_vision`, `jump_boost`, `slow_falling`, `regeneration`,
`speed`, `haste`, `strength`, `saturation`, `absorption`, `health_boost`, `luck`.

Passivas de código: `climb` (agachado), `no_hunger`, `arrow_hoard`,
`feather_boots`, `explosive_end`, `no_knockback`, `quiet_step`, `lava_walker`,
`slow_blood`, `group_speed`, `home_comfort`. Campo
desconhecido é ignorado; typo vira aviso no console, não boot quebrado. O
`ConfigCheck` exige **uma passiva e um ativo** por coração.

Todo coração do catálogo padrão é **encounter**: a posse cai do mob que o
representa, com chance baixa por abate (o número é "1 em N" na coleção). Não
existe mais receita de coração no catálogo; `mob_kill` (contador), `use_item` e
`craft` continuam aceitos pelo schema por compatibilidade com configs antigas e
vales já em inventário.

Spawner, ovo e `/summon` **não** rolam nos corações normais (`source: wild`).
Os corações de mobs que não existem no overworld usam `source: any`, que aceita
qualquer origem — sem isso seriam conteúdo morto.

### Shiny

Depois de um drop, uma segunda rolagem (`shiny.chance`, padrão `1/16`) promove
aquele kind à variante shiny: ✦ no nome, anúncio e aura próprios. É cosmético,
permanente e global (a posse é única), gravado em `shiny.yml`. Não muda poder,
não cria posse extra e não exige coluna nova na API.

## O botão de cada coração: um controle por plataforma

Todo coração tem **uma passiva única** (o que ele é) e **um cast único** (o que
você aperta). São dois gatilhos porque são duas plataformas:

| plataforma | controle | evento |
|---|---|---|
| PC (Java) | tecla **F** (Swap Off-Hand) | `PlayerSwapHandItemsEvent` |
| celular/console (Bedrock via Geyser) | **3 agachadas** em 900ms | `PlayerToggleSneakEvent` |

A plataforma vem do UUID: o Floodgate dá a todo jogador de Bedrock um UUID em
`00000000-0000-0000-0009-…`, o mesmo prefixo que a whitelist do servidor usa.
Sem Floodgate, ninguém casa o prefixo e todos são Java.

Por que o celular ficou com o gesto: o botão de trocar de mão **não existe no
Bedrock estável** — é o experimento "Off-hand Parity" do 26.70 Preview, com
lançamento previsto para 2027. O Geyser do backup (2.14) também não tem mais o
`emote-offhand-workaround`. Sobrou agachar, que existe em todo aparelho.

Por que o PC **não** ficou com o gesto: encostar no shift durante a construção
disparava coração sem querer. Uma plataforma, um controle. Cada um usa o que o
seu cliente realmente entrega.

No PC o evento só é cancelado quando um coração dispara de fato; em recarga, a
troca de mão acontece normalmente.

A recarga é por coração, em segundos no YAML, persistida em
`nds_hearts_cooldowns` — relog e restart não devolvem o botão.

Botão dedicado na HUD do celular (visual próprio, ao lado do agachar) exigiria
pack de UI do Bedrock + Geyser Extension; o Geyser não desenha HUD custom.

Com mais de um coração pronto, dispara o primeiro na ordem do catálogo; a barra
de ação diz qual foi. Se todos estão em recarga, ela mostra quanto falta.

## Corações craftáveis

Existem duas famílias. As de **mob/PvE** se conquistam matando. As **craftáveis**
se conquistam na bancada: a receita está no próprio `config.yml`, então trocar a
grade é editar YAML. A conquista por "usar um material do mundo" foi aposentada —
era ela que impedia colocar bloco de ametista para decorar.

O item que sai da bancada é um `NETHER_STAR` com o `kind` gravado no PDC
(`HeartItems`). Ele só existe entre o craft e o clique: usar o item consome e
vira posse — o efeito continua sendo posse, não item. Um `NETHER_STAR` comum do
Wither não casa nada, porque a chave do PDC está ausente.

A posse continua **única no mundo**. `Recipes#onPrepare` esvazia o slot de
resultado quando o coração já tem dono, então ninguém gasta a receita para
descobrir depois que não pode absorver.

A grade aparece no **livro de receitas da bancada**, não na lore do coração:
`Bukkit.addRecipe` registra no servidor, mas quem vê no livro é a lista de
descobertas do jogador — `Recipes#discover` chama `discoverRecipe` no login.

| coração | passiva | cast (F) | receita |
|---|---|---|---|
| creeper | explode ao morrer | `burst`: explosão curta em volta, 45s | 4× pólvora, 4× carga de fogo, 1× TNT |
| ferro | não é empurrado | `clam`: Resistência II e lentidão, 40s | 4× fragmento de netherite, 5× bloco de ferro |
| viajante | Velocidade | `sprint`: impulso de velocidade, 40s | 8× olho de ender, 1× bússola |
| allay | aura de Velocidade 8 blocos | `call_herd`: puxa itens caídos, 25s | 4× fragmento de ametista, 2× bloco de nota, 2× pena, 1× jukebox |
| jardineiro | colhe e replanta sozinho | `bloom`: cresce tudo em raio 6, 60s | 4× maçã dourada, 4× bloco de ouro, 1× composteira |
| bibliotecário | +50% de XP | `insight`: 30 XP, 45s | 4× estante, 4× livro encantado, 1× mesa de encantar |
| engenheiro | explosão não machuca | `charge`: carga que explode em 3s, 40s | 4× TNT, 4× bloco de redstone, 1× observador |
| garimpeiro | sorte em loot | `prospect`: minérios à vista brilham 15s, 60s | 4× bloco de diamante, 5× luneta |
| arpão | segundo fôlego abaixo de 4 ♥ | `harpoon`: puxa alvo de 4,5–20 blocos, 25s | 4× concha de náutilo, 4× fragmento prismarinho, 1× tridente |
| sentinela | sobrevive a 1 golpe fatal por dia | `ward`: Resistência II em raio 5, 90s | 4× fragmento de eco, 1× escudo |
| necromante | mobs mortos por perto dão mais XP | `raise`: zumbi aliado por 30s, 120s | 1× crânio de wither skeleton, 1× osso, 1× estrela do Wither |
| retorno | regenera perto da cama | `anchor`: volta à cama, 12h | 4× pedra luminosa, 2× bússola, 1× âncora de respawn |

## Um coração, uma identidade

O `ConfigCheck` **reprova passiva repetida e cast repetido**. Antes, sete
corações davam "não toma dano de queda" e cinco davam queda lenta — coletar era
achar que você pegou o mesmo coração de novo. Hoje são 30 passivas únicas e 30
casts únicos para 30 corações.

| coração | passiva | cast (F) |
|---|---|---|
| creeper | explode ao morrer | explosão curta em volta, 45s |
| iron | não é empurrado | casco: Resistência II e lentidão, 40s |
| wither | imune a veneno/wither | maldição: Wither em volta, 60s |
| dragon | queda lenta | baforada: nuvem de bafo no chão, 45s |
| guardian | Resistência | concha: Resistência para o grupo, 40s |
| warden | visão noturna | grito: Escuridão em volta, 45s |
| fire | imune a fogo | ateia fogo à frente, 25s |
| strider | anda na lava | magma: queima quem está perto, 40s |
| rabbit | pula alto | salto alto, 12s |
| spider | **escala parede agachado** | teia: Lentidão em volta, 35s |
| zombie | **sem fome** | mordida: Veneno e Lentidão, 25s |
| skeleton | **arco sem flecha** | rajada de 3 flechas, 30s |
| enderman | absorção | blink de 8 blocos, 20s |
| ghast | imunidade a queda | planeio 5s, 30s |
| turtle | respira na água | batida no chão: empurra, 30s |
| slime | vida extra | some por 3s (sem atacar), 30s |
| endermite | mineração rápida | pulo no alvo, 15s |
| allay | aura de Velocidade 8 blocos | puxa itens caídos, 25s |
| squid | nado rápido | nuvem de tinta, 35s |
| witch | regeneração | lamento: Lentidão e Náusea, 35s |
| fox | mobs te perdem | crava no chão: Resistência II 4s, 40s |
| traveler | Speed | corrida em grupo: Speed II 5s, 40s |
| anchor | **regenera perto da cama** | **volta à cama, 12h (só com cama)** |

## Balanceamento

Nada de esquivar 50% ou sumir por 5s. Cada número é de UM coração: +2 HP, um
efeito curto, uma passiva de sabor. A força vem de juntar vários.
