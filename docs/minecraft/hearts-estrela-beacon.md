# Corações — a estrela do craft não vale como nether star

Incidente de **13/12/2026**: jogadores craftaram o item de coração, usaram a
estrela na grade do beacon e repetiram. O servidor não tem dimensão do Nether
nem do End, então não existe Wither — todo beacon do mapa veio desse buraco.

Corrigido no código (`Recipes#onPrepareStar`), testado no dev e aplicado em
produção por hot reload (`/plugman reload NDSHearts`, sem restart e sem kick).

## O buraco

O item que sai da bancada de um coração craftável é um `NETHER_STAR` com o
`kind` no PDC (`HeartItems.make`). O PDC distingue o vale de uma estrela
vanilla para o **plugin**, mas a receita do jogo casa por **material**: a grade
do beacon (5 vidro + 3 obsidiana + 1 nether star) aceitava o item do coração.

E a receita do coração continua disponível enquanto aquele coração não tem
dono (`Recipes#onPrepare` só esconde o resultado depois da absorção). Então o
ciclo era:

```
crafta o coração  ->  item = nether star  ->  grade do beacon  ->  beacon
        ^                                                              |
        +------------------- materiais vanilla, de novo --------------+
```

Beacon atrás de beacon com uma estrela que o jogo nunca deu.

## O que o CoreProtect mostrou (antes de mexer)

- **7 beacons colocados** por 5 jogadores em ~2 dias:
  Tio_Kau (2×, um em `12 -50 -2219`), ShadowSculk, R3zet_ (2×, um em
  `-512 122 -1502`), Noub_047 (`-512 -55 -1502`) e Batata_Universal (só
  quebrou). Total `#count` = 7 em `b:beacon a:+block t:365d r:#global`.
- **7 beacons quebrados**: todo beacon colocado já tinha sido quebrado antes da
  intervenção — não havia nenhum bloco de beacon de pé.
- **0 eventos de item `nether_star`** em 365 dias (`i:nether_star`,
  `a:item` + `a:container`): nenhuma estrela do Wither nunca foi dropada,
  pega ou guardada. A única estrela que existiu entrou direto no inventário
  pelo resultado do craft (craft não gera evento de item) — o item de coração.
- **0 `/give`** em 365 dias (`a:command f:/give`): ninguém recebeu estrela de
  admin.
- `execute in minecraft:the_nether` e `...the_end` respondem **Unknown
  dimension**: não há Nether nem End, logo não há Wither, fortaleza nem
  wither skeleton.
- Conferência ao vivo nos 4 endereços (`forceload` + `execute if block …
  minecraft:beacon`): nenhum bloco de beacon.

Conclusão: os beacons só podiam ter saído do craft do coração. A suspeita do
jogador estava certa.

## A correção

`Recipes#onPrepareStar`, ao lado do `onPrepare` que já esconde o resultado de
coração com dono:

- em **qualquer receita que não seja deste plugin** (namespace diferente de
  `ndshearts`), se a grade tiver um item de coração, o slot de resultado fica
  vazio e a barra de ação avisa `✖ O coração não serve de nether star.`;
- a guarda é por **item**, não por receita: vale para o beacon e para qualquer
  receita futura (vanilla ou de outro plugin) que tente usar a estrela;
- as receitas do próprio NDSHearts não são tocadas (`foreignRecipe`), então o
  craft do coração continua funcionando;
- `NETHER_STAR` vanilla continua craftando beacon normalmente — o teste ao
  vivo cobre esse controle;
- o aviso usa o mesmo freio de 3 s do `onPrepare` (o evento dispara a cada
  mudança de slot).

A decisão de bloquear ou não é `Recipes.foreignRecipe(key, pluginName)`,
função pura provada por `StarCraftCheck` (6 casos: receita nossa, beacon,
plugin de terceiro, receita sem chave, sem nome de plugin, caixa do namespace).

## Verificação

- `mvn -o test` no módulo `hearts`: verde.
- `StarCraftCheck`: 6/6 (`java -cp target/test-classes:target/classes:$(cat target/cp.txt) …`).
- Ao vivo no dev (`tools/mc-agent/live-heart-star.mjs`, bancada de verdade com
  cliques de janela): o craft do coração continua saindo `nether_star`; o mesmo
  item na grade do beacon deixa o resultado **vazio**; uma nether star vanilla
  ainda vira beacon. 3 PASS / 0 FAIL.
- Produção: jar novo por `nds-hotdeploy.sh --panel ndshearts --sim-eu-sei`
  (backup do jar anterior, `cmp` byte a byte, `/plugman reload`, rollback
  automático em caso de exceção). `NDSHearts.jar` ficou
  `1c483829e525dbe4a7ece88d200539efeef1ee8eeeb79f832df63e2e9a769501`
  (162 659 bytes); o anterior está em
  `.nds-hotdeploy/NDSHearts.jar.bak-20261213-030832`.

## O que ficou de fora

- **Beacons como ITEM.** O CoreProtect tem 18 transações de container e 19 de
  item/drop com beacon (baú em `-487 129 -1482`, trocas entre ALIAZ2002,
  Jherson13, R3zet_, Tio_Kau). Nenhum desses é bloco: são beacons na mão ou em
  baú. Confiscar item de jogador é decisão do dono, não deste fix.
- **Corações absorvidos.** Quem absorveu um coração depois do exploit tem o
  coração pela regra normal do plugin (posse única). O bug era a estrela, não
  a posse.
- Receita de coração continua repetível enquanto o coração não tem dono — isso
  é de propósito (o item é o vale do craft), e agora a estrela não serve para
  mais nada além de absorver o coração.
