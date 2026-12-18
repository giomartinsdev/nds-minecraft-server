> **Note (2026-12):** this document came from `gio-random-projects` along with
> the Minecraft stack. Paths were rewritten for this repository's layout
> (`deploy/`, `modules/`); passages recounting old incidents may still use the
> names from back then.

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
cd modules/professions && mvn -o test       # 38 tests, 1 skip
cd modules/api && go test ./tests -run TestProfessions
```

The two new tests in `ProfessionRulesTest` pin down both sides of the decision:

- `combatCraftPaysFerreiro` — shield and the three arrows pay `ferreiro`/`ferro`;
- `combatCraftIsNotAHuntWeapon` — `isWeapon` remains **false** for them and
  `gearTier(SHIELD)` remains `null` (the refund trap does not come back).

## Deploy

The jar enters through the `professions.yml` workflow (the same one that publishes
`NDSProfessions.jar`), and the server picks up the new jar **on the next restart** —
there is no PlugMan. Until then, the in-memory plugin keeps the old behavior
(shield and arrow without XP).

State on 2026-12-08 17:54Z (server running, **no restart**):

| item | value |
|---|---|
| `/plugins/NDSProfessions.jar` | 93,635 bytes, `md5 a4d17ff692f587fda4eaafd2ef660c27` |
| backup of the previous one | `/plugins/NDSProfessions.jar.bak-20261208T1753Z` (93,448 bytes) |
| digest published by CI | `sha256:9280b79daf60ba40fcf723ff5980f37f068fe5e28b92d953cfe7f62bc004d9be` |

Checked in the jar that stayed on the server: `Activities.craftsForFerreiro` and
`craftTier` exist, `XpListener.onCraft` calls `craftsForFerreiro` via `invokestatic`,
and `XpTable` carries the string `por arma, escudo ou flecha`.

## Rollback

Copy `.bak-20261208T1753Z` over `NDSProfessions.jar` (with the server stopped or
before boot) and start it. No database involved.
