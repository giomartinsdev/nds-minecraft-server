# `nds_balance` — the balancing datapack

The validation world runs this pack at `world/datapacks/nds_balance.zip`. It
replaces vanilla villager trades and the enchantment pool of weapons sold by
toolsmiths. **No plugin**: it's data-driven, the server doesn't gain a new jar
because of it.

## What it changes

### Selling to the villager (more expensive emeralds)

The price is the quantity the player hands over per **1 emerald**. `uses` is the
daily stock (vanilla is 12–16).

| trade | before | now |
| --- | ---: | ---: |
| `smith/2/iron_ingot_emerald` (armorer/toolsmith/weaponsmith) | 4 iron | **16 iron** |
| `armorer/3`, `toolsmith/4`, `weaponsmith/4` `diamond_emerald` | 1 diamond | **8 diamonds** |
| `cleric/2/gold_ingot_emerald` | 3 gold | **12 gold** |
| `librarian/1/paper_emerald` | 24 paper | **32 paper** |
| `fletcher/2/flint_emerald` | 26 flint | **32 flint** |
| `mason/4/quartz_emerald` | 12 quartz | **24 quartz** |

Paper, book, ink, glass, compass, feather, string, coal, stone, rabbit, turtle
scute, wool and dye also go up. `fletcher/1/stick_emerald` was **removed**:
sticks no longer turn into emeralds.

### Buying from the villager (a diamond tool is an investment)

| trade | before | price in JSON | stock |
| --- | ---: | ---: | ---: |
| `toolsmith/5/emerald_enchanted_diamond_pickaxe` | 13 | **64** | 1 |
| `armorer/5/emerald_enchanted_diamond_chestplate` | 20 | **80** | 1 |
| `armorer/5/emerald_enchanted_diamond_helmet` | 13 | **48** | 1 |
| `armorer/4/emerald_enchanted_diamond_leggings` | 17 | **64** | 1 |
| `weaponsmith/5/emerald_enchanted_diamond_sword` | 13 | **48** | 1 |
| `toolsmith/3/emerald_enchanted_iron_pickaxe` | 5 | **24** | 2 |

The price the villager shows on the first trade (no reputation) was measured at
**64** (pickaxe), **64** (chestplate) and **51** (helmet): the enchantment's
`include_additional_cost_component` enters the game's calculation. All remain
well above vanilla's 13–20. Stone stays cheap (3 emeralds) for early game; iron
and diamond actually cost something.

### Enchantments: only the non-rare ones, at most II

The list is the one of enchantments with `weight >= 5` in 26.3:

```
protection, efficiency, sharpness, unbreaking, power, piercing,
fire_protection, feather_falling, projectile_protection, smite,
bane_of_arthropods, knockback, loyalty, quick_charge, density, lunge
```

- **Mending doesn't enter** (weight 2). Frost Walker, Silk Touch, Fortune,
  Looting, Silk Touch and curses also stay out.
- The librarian's books are **fixed** trades (`nds_book_<ench>_<level>`), no
  longer vanilla's `enchant_randomly`. The max level is **II**: Efficiency
  V/IV/III don't exist at the villager's table.
- The `emerald_enchanted_*` weapons/armor used `enchant_with_levels` 5..19 and
  the `#on_traded_equipment` pool (every non-treasure enchantment). Now the
  power is **1..4** and the pool is replaced by the same list above — armor
  comes out with Protection I/II, at most.

### What did NOT change

- The farmer's food trades, the fletcher's arrows and the rest of the table not
  shown above stay vanilla.
- The wandering trader still exists; his enchanted iron pickaxe costs 32
  emeralds (it was 1).

## How the pack reaches the world

```
balance-pack/generate.py   → data/minecraft/**.json  (161 files, versioned)
balance-pack/build.py      → dist/nds_balance.zip    (deterministic)
kustomization.yaml         → ConfigMap nds-minecraft-server-balance-pack
deployment.yaml (dataprep) → /data/.datapacks/nds_balance.zip  (stash)
                           → /data/world/datapacks/nds_balance.zip
```

The zip is the source; `data/` stays in git only for review. `dataprep` runs on
every boot and copies the zip **before** the server opens the world, so a
restart doesn't lose the pack.

## How to regenerate

`generate.py` reads the vanilla JSONs from a tree extracted from the Paper jar
(`data/minecraft`). The path is `VANILLA_DATA`:

```bash
# once: extract data/minecraft from paper-26.3.jar
unzip -q paper-26.3.jar 'data/minecraft/*' -d /tmp/paper-data

cd deploy/apps/dev/nds-minecraft-server
VANILLA_DATA=/tmp/paper-data/data/minecraft python3 balance-pack/generate.py
python3 balance-pack/build.py
```

`build.py` sorts entries and zeroes timestamps: the same content produces the
same sha256, so the zip commit only changes when the balancing changes.

## How it was tested

1. **Real boot.** An isolated Paper 26.3 (`level-type=flat`) with the zip in
   `world/datapacks/` boots without `Failed to parse` or `Couldn't load tag`.
2. **Generated trades, not just the JSON.** A probe plugin (`tradeprobe`) calls
   `Villager#getRecipes()`, which forces the server's `getOffers()` — the same
   path that opening the villager GUI uses. Measured result:

   ```
   librarian nível 5 → Eficiência II (32 esmeraldas + livro),
                       Inquebrável II (32), vela (3). Sem Mending.
   librarian nível 1 → Perfuração I (16), Eficiência I (16).
   toolsmith nível 5 → picareta de diamante Eficiência I por 64, 1 uso.
   armorer nível 5   → peitoral de diamante Proteção I + Inquebrável I
                       por 64, 1 uso.
   ```

3. **No enchantment outside the list.** The probe prints the resulting item's
   enchantments; only `protection`, `unbreaking` and `efficiency` showed up.

4. **With all 8 datapacks together**, in dev's same load order (D&T first,
   `nds_balance` after), 30 level 5 villagers (librarian, toolsmith, armorer,
   weaponsmith, fletcher and farmer) generated 35 offers. No
   Mending/Silk Touch/Fortune/Efficiency III+; books at most II; diamond pickaxe
   64, chestplate 64, helmet 49–51, all with 1 use.

The probe isn't in the repo: it's a 2.7 KB jar compiled against `paper-api` just
for the local test. What stays is the datapack itself — and the `tools/mc-agent`
E2E, which joins the dev server after the reset.
