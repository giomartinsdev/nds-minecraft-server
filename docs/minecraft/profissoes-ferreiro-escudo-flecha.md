> **Nota (2026-12):** este documento veio de `gio-random-projects` junto com o
> stack Minecraft. Os caminhos foram reescritos para o layout deste repositório
> (`deploy/`, `modules/`); trechos que contam incidentes antigos ainda podem usar
> os nomes de então.

# Ferreiro: escudo e flechas pagam XP no craft

Mudança no `NDSProfessions` (plugin Java), aplicada em 2026-12-08. Não toca em
banco, não muda XP acumulado de ninguém e não exige migração: são listas de
`Material` no código.

## O buraco

O XP de craft decidia a profissão por três listas fechadas:

| lista | casa com | paga |
|---|---|---|
| `isArmor` | `_HELMET`, `_CHESTPLATE`, `_LEGGINGS`, `_BOOTS`, `WOLF_ARMOR` | Armeiro |
| `isWeapon` | `_SWORD`, `_SPEAR`, `_AXE`, `BOW`, `CROSSBOW`, `TRIDENT`, `MACE` | Ferreiro |
| `isTool` | `_PICKAXE`, `_SHOVEL`, `_HOE`, `SHEARS`, `FISHING_ROD`, `FLINT_AND_STEEL`, `BRUSH` | Ferramenteiro |

`SHIELD`, `ARROW`, `TIPPED_ARROW` e `SPECTRAL_ARROW` não casam com nenhuma. O
resultado era silencioso: craftar escudo (6 tábuas + 1 ferro) ou um maço de
flechas não pagava XP em profissão nenhuma — enquanto o **arco**, que a flecha
alimenta, pagava Ferreiro.

Não havia mensagem de erro, então ninguém reclamou: o XP simplesmente não caía.

## A armadilha que a correção tinha que evitar

O jeito óbvio — pôr `SHIELD` e `ARROW` dentro de `isWeapon` — estaria errado,
porque `isWeapon` responde a **duas outras perguntas** além do craft:

1. **XP por abate** (`XpListener.onMonsterKill`): matar um monstro com arma na mão
   paga a linha de abate do Ferreiro. Uma flecha não é arma corpo a corpo.
2. **Habilidades de craft** (`AbilityEngine.onCraft`): `WEAPON_SAVE` reembolsa
   **a matriz inteira** (25% de chance) e `WEAPON_BONUS` dá +20% de dano. Uma
   flecha custa 3 itens; classificá-la como arma transformaria o craft de flecha
   num reembolso quase infinito de pena, graveto e pedra.

Por isso a correção **separa os dois conceitos** em vez de alargar `isWeapon`:

```java
// paga o Ferreiro quando CRAFTADO, sem virar arma de abate
static boolean craftsForFerreiro(Material type)  // isWeapon || SHIELD || ARROW*
static String  craftTier(Material type)          // faixa do craft (ferro p/ escudo/flecha)
static String  craftProfession(Material type)    // armeiro | ferreiro | ferramenteiro | null
```

O listener de craft passou a perguntar `craftsForFerreiro`/`craftTier`;
`isWeapon` continua **falso** para escudo e flechas, então abate e habilidades
não mudam.

## O que paga agora

| item | profissão | faixa | XP |
|---|---|---|---|
| `SHIELD` | Ferreiro | ferro | 20 |
| `ARROW` | Ferreiro | ferro | 20 |
| `TIPPED_ARROW` | Ferreiro | ferro | 20 |
| `SPECTRAL_ARROW` | Ferreiro | ferro | 20 |

Escudo e flechas não têm prefixo de material (`SHIELD`, `ARROW`), então
`gearTier` não consegue nomear a faixa. `craftTier` devolve `ferro` — a mesma
faixa da besta, o craft mais próximo que já estava nessa linha.

## O rótulo do menu

A linha `ferro` da tabela do Ferreiro dizia **"por arma de ferro"**. Depois da
mudança ela cobre arma, escudo e flecha, então o texto passou a mentir. O rótulo
virou **"por arma, escudo ou flecha"** (`XpTable`), e o espelho da API
(`modules/api/tests/professions_steps_test.go`) foi atualizado junto — é
ele que prova que o menu mostra o que o plugin manda.

## Verificação

```bash
cd modules/professions && mvn -o test       # 38 testes, 1 skip
cd modules/api && go test ./tests -run TestProfessions
```

Os dois testes novos em `ProfessionRulesTest` fixam os dois lados da decisão:

- `combatCraftPaysFerreiro` — escudo e as três flechas pagam `ferreiro`/`ferro`;
- `combatCraftIsNotAHuntWeapon` — `isWeapon` continua **falso** para eles e
  `gearTier(SHIELD)` continua `null` (a armadilha do reembolso não volta).

## Deploy

O jar entra pelo workflow `professions.yml` (o mesmo que
publica o `NDSProfessions.jar`), e o servidor pega o jar novo **no próximo
restart** — não há PlugMan. Até lá, o plugin em memória continua com o
comportamento antigo (escudo e flecha sem XP).

Estado em 2026-12-08 17:54Z (servidor em execução, **sem restart**):

| item | valor |
|---|---|
| `/plugins/NDSProfessions.jar` | 93.635 bytes, `md5 a4d17ff692f587fda4eaafd2ef660c27` |
| backup do anterior | `/plugins/NDSProfessions.jar.bak-20261208T1753Z` (93.448 bytes) |
| digest publicado pelo CI | `sha256:9280b79daf60ba40fcf723ff5980f37f068fe5e28b92d953cfe7f62bc004d9be` |

Conferido no jar que ficou no servidor: `Activities.craftsForFerreiro` e
`craftTier` existem, `XpListener.onCraft` chama `craftsForFerreiro` na
`invokestatic`, e o `XpTable` carrega a string `por arma, escudo ou flecha`.

## Rollback

Copie o `.bak-20261208T1753Z` por cima de `NDSProfessions.jar` (com o servidor
parado ou antes do boot) e suba. Não há banco envolvido.

