> **Nota (2026-12):** este documento veio de `gio-random-projects` junto com o
> stack Minecraft. Os caminhos foram reescritos para o layout deste repositório
> (`deploy/`, `modules/`); trechos que contam incidentes antigos ainda podem usar
> os nomes de então.

# XP de craft em lote: o plugin pagava 1, devia pagar o lote

Mudança no `NDSProfessions` (plugin Java), aplicada em 2026-12-08. Não toca em
banco nem em migração: é contagem de crafts dentro de um evento que já existia.

## O sintoma

O dono (`TaldoJovis`, ferramenteiro) craftou **40 pás de cobre** em shift-click e
continuou no nível 2: *"fiz umas 40 pás e não upei pro nível 3, tá certo isso?"*

Não estava certo. Pá de cobre é faixa `ferro` (20 XP) para o Ferramenteiro, então
40 pás valiam **800 XP = nível 4** — ele deveria ter passado do nível 3 com 20.

## A prova de quanto pagou

| fonte | valor |
|---|---|
| backup do banco às 09:15 (antes do servidor subir) | nível 2 + 20 XP = **220** |
| estado atual | nível 2 + 160 XP = **360** |
| ganho de hoje | **140 XP = 7 pás** |
| estatística do jogador (`world/players/stats`) | **40 `copper_shovel`** |

Os 220 antigos batem **exatamente** com as outras ferramentas dele na tabela
atual — o que prova que nenhuma pá tinha pago antes de hoje:

```
picareta madeira 1 x 10 = 10
picareta pedra   1 x 10 = 10
picareta cobre   4 x 20 = 80
picareta ferro   4 x 20 = 80
enxada ferro     2 x 20 = 40
                        ─────
                          220
```

**40 pás fabricadas, 7 pagas, 33 perdidas.**

## A causa

Um shift-click na saída do craft dispara **UM** `CraftItemEvent` para o lote
inteiro: o servidor repete a receita enquanto houver ingrediente na grade. O
`XpListener.onCraft` pagava o resultado da receita — um item — então um lote de
40 pás pagava uma pá.

As 40 pás saíram em 7 lotes (40 ÷ ~6 por shift-click), daí 7 × 20 = 140.

O plugin já conhecia o comportamento, só não o tratava no XP. Comentário que já
estava no `AbilityEngine.refundMatrix`:

> *"a shift-click of ten crafts refunds one unit per event, not ten"*

O reembolso de material continua conservador de propósito (1 unidade por evento);
o que não podia continuar era o XP.

### A armadilha: ferramenta empilha em 1

O lote **não** é limitado pelo stack do resultado. Uma pá empilha em 1 e mesmo
assim um shift-click fabrica 6, cada uma num slot da mochila. O limite é o menor
stack entre os slots **ocupados** da grade (cada craft consome 1 de cada slot).

A primeira versão do helper capava pelo stack do resultado e o teste novo pegou o
erro: `batchSize` devolvia 1 para 6 lingotes + 12 gravetos.

## A correção

Helper puro, testável sem servidor:

```java
// Activities.java
static int batchSize(int[] slotCounts) {
    int crafts = Integer.MAX_VALUE;
    for (int count : slotCounts) {
        if (count > 0) crafts = Math.min(crafts, count);
    }
    return crafts == Integer.MAX_VALUE ? 1 : Math.max(1, crafts);
}
```

O listener conta os slots da grade quando `event.isShiftClick()` e passa o lote
adiante:

```java
// XpListener.onCraft
int batch = batchOf(event);           // 1 num clique normal
professions.grantFor(uuid, name, "ferramenteiro", tier, batch);
```

`Professions.grant` e `grantFor` ganharam uma sobrecarga com `times`, que
multiplica o XP **antes** de `capped` — um lote que estouraria o teto é cortado,
não pago inteiro. As chamadas antigas continuam usando a forma de 1.

## Junto: capacete de tartaruga

A mesma varredura de `Material` que motivou o patch de escudo encontrou a única
armadura do jogo sem faixa: `TURTLE_HELMET` não tem prefixo de material, então
`armorTier` devolvia `null` e o Armeiro não pagava nada.

Agora ele entra na faixa `couro` (10 XP), a mais barata — escama de tartaruga não
é minério, e o capacete custa 5 escamas + 1 capacete.

## Testes

`ProfessionRulesTest`:

- `batchPaysEveryCraft` — 6 lingotes + 12 gravetos → 6; 64 + 64 → 64; 1 + 2 → 1;
  grade vazia → 1.
- `turtleHelmetPays` — `armorTier(TURTLE_HELMET) = couro`, 10 XP.

Suíte: **40 testes, 0 falhas, 1 skip**.

## Deploy

| item | valor |
|---|---|
| commit | (ver `git log` — `feat(profissoes): XP de craft em lote`) |
| jar | `/plugins/NDSProfessions.jar` |
| backup anterior | `/plugins/NDSProfessions.jar.bak-<stamp>` |
| reinício | **necessário** — o plugin em memória só troca no próximo start |

O jar novo carrega **três** correções pendentes de restart: escudo/flecha,
capacete de tartaruga e este lote. Nenhuma exige migração de banco.

## Correção manual do jogador afetado

O XP perdido é reposto pelo comando do próprio plugin (grava pelo caminho normal,
sem editar o SQLite com o servidor rodando):

```
/ndsa profissao darxp TaldoJovis 660
```

660 = 33 pás não pagas × 20 XP. Total esperado: 360 + 660 = **1020 XP**, ou seja
nível 4 com 220 XP dentro.

## Rollback

Restaurar o jar anterior em `/plugins/` e reiniciar. O XP já corrigido não volta
sozinho; para desfazer, `tirarxp` da mesma quantidade.
