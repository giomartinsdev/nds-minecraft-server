# `nds_balance` — o datapack de balanceamento

O mundo de validação roda este pack em `world/datapacks/nds_balance.zip`. Ele
substitui os trades de villager do vanilla e o pool de encantamentos das armas
vendidas por ferreiros. **Nada de plugin**: é data-driven, o servidor não ganha
um jar novo por causa disso.

## O que ele muda

### Vender para o villager (esmeraldas mais caras)

O preço é a quantidade que o jogador entrega por **1 esmeralda**. O `uses` é o
estoque diário (o vanilla é 12–16).

| trade | antes | agora |
| --- | ---: | ---: |
| `smith/2/iron_ingot_emerald` (armorer/toolsmith/weaponsmith) | 4 ferro | **16 ferro** |
| `armorer/3`, `toolsmith/4`, `weaponsmith/4` `diamond_emerald` | 1 diamante | **8 diamantes** |
| `cleric/2/gold_ingot_emerald` | 3 ouro | **12 ouro** |
| `librarian/1/paper_emerald` | 24 papel | **32 papel** |
| `fletcher/2/flint_emerald` | 26 sílex | **32 sílex** |
| `mason/4/quartz_emerald` | 12 quartzo | **24 quartzo** |

Também sobem papel, livro, tinta, vidro, bússola, pena, barbante, carvão,
pedra, coelho, escama de tartaruga, lã e corante. `fletcher/1/stick_emerald`
foi **removido**: graveto não vira mais esmeralda.

### Comprar do villager (ferramenta de diamante é investimento)

| trade | antes | preço no JSON | estoque |
| --- | ---: | ---: | ---: |
| `toolsmith/5/emerald_enchanted_diamond_pickaxe` | 13 | **64** | 1 |
| `armorer/5/emerald_enchanted_diamond_chestplate` | 20 | **80** | 1 |
| `armorer/5/emerald_enchanted_diamond_helmet` | 13 | **48** | 1 |
| `armorer/4/emerald_enchanted_diamond_leggings` | 17 | **64** | 1 |
| `weaponsmith/5/emerald_enchanted_diamond_sword` | 13 | **48** | 1 |
| `toolsmith/3/emerald_enchanted_iron_pickaxe` | 5 | **24** | 2 |

O preço que o villager mostra no primeiro trade (sem reputação) foi medido em
**64** (picareta), **64** (peitoral) e **51** (capacete): o
`include_additional_cost_component` do encantamento entra na conta do jogo. Todos
seguem muito acima dos 13–20 do vanilla. Pedra continua barata (3 esmeraldas)
para o começo de jogo; ferro e diamante custam de verdade.

### Encantamentos: só os não raros, no máximo II

A lista é a dos encantamentos com `weight >= 5` no 26.3:

```
protection, efficiency, sharpness, unbreaking, power, piercing,
fire_protection, feather_falling, projectile_protection, smite,
bane_of_arthropods, knockback, loyalty, quick_charge, density, lunge
```

- **Mending não entra** (weight 2). Frost Walker, Silk Touch, Fortune, Looting,
  Silk Touch e as maldições também ficam fora.
- Os livros do bibliotecário são trocas **fixas** (`nds_book_<ench>_<level>`),
  não mais o `enchant_randomly` do vanilla. O nível máximo é **II**:
  Eficiência V/IV/III não existem na mesa do villager.
- As armas/armaduras `emerald_enchanted_*` usavam `enchant_with_levels` 5..19 e
  o pool `#on_traded_equipment` (todo encantamento não-tesouro). Agora o poder
  é **1..4** e o pool é substituído pela mesma lista acima — a armadura sai com
  Proteção I/II, no máximo.

### O que NÃO mudou

- Os trades de comida do farmer, as flechas do fletcher e o resto da tabela que
  não aparece acima continuam vanilla.
- O andarilho continua existindo; a picareta de ferro encantada dele custa 32
  esmeraldas (era 1).

## Como o pack chega ao mundo

```
balance-pack/generate.py   → data/minecraft/**.json  (161 arquivos, versionados)
balance-pack/build.py      → dist/nds_balance.zip    (determinístico)
kustomization.yaml         → ConfigMap minecraft-nds-dev-balance-pack
deployment.yaml (dataprep) → /data/.datapacks/nds_balance.zip  (stash)
                           → /data/world/datapacks/nds_balance.zip
```

O zip é a fonte; o `data/` fica no git só para revisão. O `dataprep` roda a
cada boot e copia o zip **antes** de o servidor abrir o mundo, então um restart
não perde o pack.

## Como regerar

O `generate.py` lê os JSONs vanilla de uma árvore extraída do jar do Paper
(`data/minecraft`). O caminho é `VANILLA_DATA`:

```bash
# uma vez: extraia data/minecraft do paper-26.3.jar
unzip -q paper-26.3.jar 'data/minecraft/*' -d /tmp/paper-data

cd k8s/apps/applications-dev/minecraft-nds-dev
VANILLA_DATA=/tmp/paper-data/data/minecraft python3 balance-pack/generate.py
python3 balance-pack/build.py
```

`build.py` ordena as entradas e zera timestamps: o mesmo conteúdo gera o mesmo
sha256, então o commit do zip só muda quando o balanceamento muda.

## Como foi testado

1. **Boot de verdade.** Um Paper 26.3 isolado (`level-type=flat`) com o zip em
   `world/datapacks/` sobe sem `Failed to parse` nem `Couldn't load tag`.
2. **Trades gerados, não só o JSON.** Um plugin de probe (`tradeprobe`) chama
   `Villager#getRecipes()`, que força o `getOffers()` do servidor — o mesmo
   caminho que abrir a GUI do villager usa. Resultado medido:

   ```
   librarian nível 5 → Eficiência II (32 esmeraldas + livro),
                       Inquebrável II (32), vela (3). Sem Mending.
   librarian nível 1 → Perfuração I (16), Eficiência I (16).
   toolsmith nível 5 → picareta de diamante Eficiência I por 64, 1 uso.
   armorer nível 5   → peitoral de diamante Proteção I + Inquebrável I
                       por 64, 1 uso.
   ```

3. **Sem encantamento fora da lista.** O probe imprime os encantamentos do
   item resultante; só apareceram `protection`, `unbreaking` e `efficiency`.

4. **Com os 8 datapacks juntos**, na mesma ordem de carga do dev (D&T antes,
   `nds_balance` depois), 30 villagers de nível 5 (bibliotecário, ferramenteiro,
   armeiro, armeiro de armas, flecheiro e fazendeiro) geraram 35 offers. Nenhum
   Mending/Silk Touch/Fortuna/Eficiência III+; livros no máximo II; picareta de
   diamante 64, peitoral 64, capacete 49–51, todos com 1 uso.

O probe não fica no repo: é um jar de 2,7 KB compilado contra a `paper-api` só
para o teste local. O teste que fica é o datapack em si — e o E2E do
`tools/mc-agent`, que entra no servidor de dev depois do reset.
