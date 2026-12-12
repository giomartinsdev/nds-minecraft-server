# Montarias, selas e doma — o plugin NDSCommon

Selas novas, doma por item e sete montarias com passiva. O desenho é o mesmo do
resto do servidor: **o código mora no jar, os números moram no Postgres**, e o
painel `/ndsa` escreve neles. Trocar a chance de doma de um cavalo não pede
deploy, nem restart, nem kick.

```
jar  modules/common/            → NDSCommon.jar
API  modules/api/internal/domain/ndscommon/  → tela admin_mounts + GET /v1/ndscommon/config
pack mounts-pack/               → arte Java (CraftEngine, item_model)
pack bedrock-mounts-pack/       → arte Bedrock + mapping do Geyser
```

## As duas fontes de verdade

| O quê | Onde | Como muda |
|---|---|---|
| comportamento (chance, sela, fôlego, passiva) | `server_settings`, chaves `ndscommon.*` | `/ndsa` → **Montarias**, prompt na hora; o plugin relê a cada 10 s (`/ndscommon recarregar` força) |
| catálogo de chaves (nome, ícone, unidade, default, faixa) | `modules/api/internal/domain/ndscommon/settings.go` | deploy da API (`dev` → `main`) |
| código do plugin | `modules/common/` | `dev` → CI → digest → ArgoCD; ou hot reload (`/plugman reload NDSCommon`) |

A API **sempre** devolve o catálogo inteiro resolvido (default incluído). Por
isso banco novo e banco ajustado percorrem o mesmo caminho no plugin: o que o
Postgres tem vence, o que falta cai no default do código.

## Os itens e os crafts

Receita no formato 3×3: **8 do material da borda + 1 no centro**. Os crafts são
registrados no boot e removidos antes de registrar de novo (hot reload não
duplica receita).

| Item | Borda (×8) | Centro | Uso |
|---|---|---|---|
| Sela de Ouro | barra de ouro | sela | a sela referência: 100% de velocidade/pulo, nível 1 de habilidade |
| Sela de Diamante | diamante | **sela de ouro** | 225% (125% acima da de ouro), habilidade nível 2 |
| Maçã Dourada Suprema | barra de ouro | maçã | doma de **cavalo** |
| Semente de Ouro | pepita de ouro | semente | doma de **galinha** |
| Trigo Dourado | pepita de ouro | trigo | doma de **vaca** |
| Osso Dourado | pepita de ouro | osso | doma de **lobo** |
| Favo Dourado | barra de ouro | favo | doma de **abelha** |
| Alga Dourada | pepita de ouro | erva marinha | doma de **tartaruga** |
| Membrana Estelar | fragmento de ametista | membrana de phantom | doma de **phantom** |

A **sela vanilla continua craftável** (3 couros + 2 barras de ferro), mas o
plugin a trata como o nível `normal`: 75% de velocidade e pulo, **sem**
habilidade. Quem quiser a montaria completa troca por ouro ou diamante.

Identidade do item no Java é o PDC (`ndscommon:item`), não o nome. Renomear,
encantar ou mexer no CMD não transforma uma sela de ouro em vanilla.

## A doma (e por que ela demora)

A chance é **por tentativa**, não por animal: cada item dado rola uma vez e tem
cooldown (`ndscommon.taming.cooldown-ms`, 900 ms por padrão). Com 2% de chance
por rolagem, a mediana de um cavalo é ~35 tentativas — os "minutos tentando" são
de propósito.

| Montaria | Passiva | Item comum | % | Item dourado | % |
|---|---|---|---|---|---|
| Cavalo | Atropelo | maçã | 2,0 | Maçã Dourada Suprema | 7,0 |
| Galinha | Asas de Pluma | semente | 1,0 | Semente de Ouro | 6,0 |
| Vaca | Aura Purificadora | trigo | 1,5 | Trigo Dourado | 6,5 |
| Lobo | Instinto de Caça | osso | 1,5 | Osso Dourado | 6,5 |
| Abelha | Zumbido Vital | qualquer flor | 1,0 | Favo Dourado | 6,0 |
| Tartaruga | Casco Submarino | erva marinha | 1,5 | Alga Dourada | 6,5 |
| Phantom | Voo Sombrio | membrana | 0,8 | Membrana Estelar | 5,8 |

O dono do animal domado fica no PDC (`ndscommon:owner`). `Tameable`
(cavalo/lobo) usa o dono vanilla; os outros cinco usam o PDC.

## Chaves no `/ndsa`

A tela **Montarias** fica no slot 38 da central (`admin_mounts`, duas páginas de
26 linhas). Cada linha mostra rótulo, valor atual com unidade e o default do
código. Clique → prompt → digite o número (ou `reset` para voltar ao default).
Valor fora da faixa é recusado com a faixa na mensagem.

Faixas e defaults vivem em `settings.go`; o teste da API e o `Settings` do jar
precisam concordar com eles. Grupos:

- `taming.<montaria>.base` / `.golden` — %
- `taming.cooldown-ms` — ms entre tentativas
- `saddle.<normal|gold|diamond>.speed|jump|ability-level` — multiplicador / nível
- `movement.*` — velocidade de cada montaria
- `stamina.*` — fôlego máximo, multiplicador das selas, gasto e recuperação
- `passives.*` — dano/raio/chance/amplificador de cada passiva

## Deploy (só dev)

1. Push em `dev` tocando `modules/common/**` → workflow **Plugin NDSCommon**
   publica a imagem e commita o digest no manifesto de dev.
2. ArgoCD aplica; o initContainer `ndscommon` copia o jar e reescreve
   `plugins/NDSCommon/config.yml` com a chave da API de **dev**.
3. Packs: `mounts-pack` (CraftEngine) e `bedrock-mounts-pack` (Geyser + mapping)
   entram por initContainer a cada boot. O pack Java é mesclado no pacote que o
   CraftEngine já hospeda; o celular baixa o `.mcpack` e o mapping.

Primeira instalação de um jar novo é com servidor **offline** (o jar não está em
`plugins/` até o boot). Depois disso, hot reload:

```bash
tools/ndshot/nds-hotdeploy.sh --dev ndscommon
```

Regenerar a arte depois de trocar um PNG:

```bash
python3 deploy/apps/applications-dev/minecraft-nds-dev/mounts-pack/build.py
python3 deploy/apps/applications-dev/minecraft-nds-dev/bedrock-mounts-pack/build.py
```

**Suba `PACK_VERSION` em `bedrock-mounts-pack/build.py` a cada mudança de
conteúdo**: o cliente Bedrock guarda o pack por UUID+versão e reaproveita o
cache.

## Testar no dev

```text
/ndsgive gold_saddle          → sela de ouro na mão
/ndsgive diamond_saddle
/ndsgive supreme_apple        → item de doma
/ndscommon                    → estado da config (fonte, última sync, erro)
/ndscommon recarregar         → força a releitura agora
/nds                      → Montarias? não: /ndsa → Montarias (admin)
```

Fluxo mínimo: dar uma sela de ouro + a Maçã Dourada Suprema, domar um cavalo
(montar e testar Atropelo), abrir `/ndsa` → Montarias e mudar
`taming.horse.golden` para `100`; em até 10 s o próximo item doma na primeira
tentativa — sem restart.

## PC e celular

- **Java (PC)**: `item_model` (`ndscommon:<id>`) aponta para a definição em
  `assets/ndscommon/items/<id>.json` do pack Java, que o CraftEngine mescla no
  pacote único. Cada item são **três** arquivos: textura, definição e modelo.
- **Bedrock (mobile/Geyser)**: o Geyser **não** converte pack Java. O
  `nds-mounts.mcpack` traz a textura no atlas de itens e o
  `custom_mappings/nds-mounts.json` casa `item_model` + CMD com o item Bedrock
  (`nds:<id>`). Sem o mapping, a sela de ouro aparece como sela comum no celular.

## O que ainda não existe

- Porco, strider e esqueleto-cavalo ficaram fora desta primeira entrega.
- A habilidade do Phantom queima no sol e aplica fadiga, como pedido; o dano é
  `passives.phantom.sun-damage`.
- Não há persistência de "montaria domada" além do próprio animal no mundo: se
  o mob morrer, a doma morreu com ele.
