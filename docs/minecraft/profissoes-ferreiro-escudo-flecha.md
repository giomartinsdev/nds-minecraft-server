> **Note (historical, 2026-12-08):** this document records a past release.
> Provider names and exact build hashes were removed; follow the current
> [`minecraft-hot-reload.md`](minecraft-hot-reload.md) procedure for deploys.

# Blacksmith: shields and arrows pay XP on craft

Change in `NDSProfessions` (Java plugin), applied on 2026-12-08. It does not touch
the database, does not change anyone's accumulated XP, and needs no migration: they
are `Material` lists in the code.

## The hole

Craft XP decided the profession through three closed lists:

| list | matches | pays |
|---|---|---|
| `isArmor` | `_HELMET`, `_CHESTPLATE`, `_LEGGINGS`, `_BOOTS`, `WOLF_ARMOR` | Armorer |
| `isWeapon` | `_SWORD`, `_SPEAR`, `_AXE`, `BOW`, `CROSSBOW`, `TRIDENT`, `MACE` | Blacksmith |
| `isTool` | `_PICKAXE`, `_SHOVEL`, `_HOE`, `SHEARS`, `FISHING_ROD`, `FLINT_AND_STEEL`, `BRUSH` | Toolsmith |

`SHIELD`, `ARROW`, `TIPPED_ARROW`, and `SPECTRAL_ARROW` match none. The result was
silent: crafting a shield (6 planks + 1 iron) or a bundle of arrows did not pay XP
in any profession — while the **bow**, which the arrow feeds, paid Blacksmith.

There was no error message, so nobody complained: the XP simply did not drop in.

## The trap the fix had to avoid

The obvious way — putting `SHIELD` and `ARROW` inside `isWeapon` — would be wrong,
because `isWeapon` answers **two other questions** besides crafting:

1. **Kill XP** (`XpListener.onMonsterKill`): killing a monster with a weapon in
   hand pays the Blacksmith's kill line. An arrow is not a melee weapon.
2. **Craft abilities** (`AbilityEngine.onCraft`): `WEAPON_SAVE` refunds **the whole
   grid** (25% chance) and `WEAPON_BONUS` gives +20% damage. An arrow costs 3 items;
   classifying it as a weapon would turn arrow crafting into an almost infinite
   refund of feather, stick, and flint.

That is why the fix **separates the two concepts** instead of widening `isWeapon`:

```java
// pays Blacksmith when CRAFTED, without becoming a kill weapon
static boolean craftsForFerreiro(Material type)  // isWeapon || SHIELD || ARROW*
static String  craftTier(Material type)          // craft tier (iron for shield/arrow)
static String  craftProfession(Material type)    // armeiro | ferreiro | ferramenteiro | null
```

The craft listener now asks `craftsForFerreiro`/`craftTier`; `isWeapon` remains
**false** for shields and arrows, so kills and abilities do not change.

## What pays now

| item | profession | tier | XP |
|---|---|---|---|
| `SHIELD` | Blacksmith | iron | 20 |
| `ARROW` | Blacksmith | iron | 20 |
| `TIPPED_ARROW` | Blacksmith | iron | 20 |
| `SPECTRAL_ARROW` | Blacksmith | iron | 20 |

Shield and arrows have no material prefix (`SHIELD`, `ARROW`), so `gearTier` cannot
name the tier. `craftTier` returns `ferro` — the same tier as the crossbow, the
nearest craft that was already on that line.

## The menu label

The `ferro` row of the Blacksmith table said **"por arma de ferro"**. After the
change it covers weapon, shield, and arrow, so the text started to lie. The label
became **"por arma, escudo ou flecha"** (`XpTable`), and the API mirror
(`modules/api/tests/professions_steps_test.go`) was updated along with it — it is
what proves the menu shows what the plugin sends.

## Verification

```bash
cd modules/nds-professions && mvn -o test       # 38 tests, 1 skip
cd modules/api && go test ./tests -run TestProfessions
```

The two new tests in `ProfessionRulesTest` pin down both sides of the decision:

- `combatCraftPaysFerreiro` — shield and the three arrows pay `ferreiro`/`ferro`;
- `combatCraftIsNotAHuntWeapon` — `isWeapon` remains **false** for them and
  `gearTier(SHIELD)` remains `null` (the refund trap does not come back).

## Deploy

At the time, the jar entered through the `professions.yml` workflow and the
server picked it up on the next restart because that release window predated the
hot-reload flow. For current changes, use `tools/ndshot/nds-hotdeploy.sh` under
the rules in [`minecraft-hot-reload.md`](minecraft-hot-reload.md).

State on 2026-12-08 17:54Z (server running, **no restart**): the new jar was
uploaded, a `.bak-<timestamp>` copy of the previous jar was kept, and the CI digest
was recorded. Exact hashes/sizes stay in private operator logs.

Checked in the jar that stayed on the server: `Activities.craftsForFerreiro` and
`craftTier` exist, `XpListener.onCraft` calls `craftsForFerreiro` via `invokestatic`,
and `XpTable` carries the string `por arma, escudo ou flecha`.

## Rollback

Restore the `.bak-<timestamp>` copy over `NDSProfessions.jar` following the
offline-jar or hot-reload procedure, and start/reload it. No database migration is
involved.
