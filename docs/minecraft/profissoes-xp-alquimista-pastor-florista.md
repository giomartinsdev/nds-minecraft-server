# Professions — Alchemist, Shepherd, and Florist XP (12/12/2026)

Applied via **hot reload** (`/plugman reload NDSProfessions`), no restart and no
kick. The server never generated the Nether: the Alchemist had no way to level up,
and Shepherd and Florist had one XP line each.

## Alchemist — now levels up without the Nether

| Key | XP | When it pays |
|---|---|---|
| `fungo` | 50 | nether wart used at the table (the expensive line remains) |
| `pocao` | 25 | **every brew the table finishes** (3 potions, any ingredient) |
| `bruxa` | 15 | killing a witch (glowstone, redstone, sugar, eye, gunpowder) |
| `ingrediente` | 5 | glowstone, redstone, gunpowder, dragon's breath, fermented eye, rabbit's foot, glistering melon, spider eye, pufferfish, magma cream, blaze powder, golden carrot, turtle shell, membrane |
| `cana` | **2** | sugar used at the table (the owner asked for 2: sugar cane is renewable per stack) |

The path for whoever never went to the Nether: gather sugar cane, brew, fill
bottles, and use the table. Each brew pays 27 (25 + 2). The witch in the Overworld
pays 15 and still drops an ingredient. Brew abilities still apply — the table now
has something to brew.

**Why pay the brew and not the potion:** the table only starts with a valid
ingredient, and the work is the same with or without the Nether (3 bottles, fuel,
20 s). Without that line, the server without the Nether had only one way to level
up: sugar cane.

## Shepherd — four lines

| Key | XP | When it pays |
|---|---|---|
| `la` | **6** | shearing a sheep |
| `cria` | 12 | breeding an animal (the breeder is a player, not a dispenser) |
| `leite` | 4 | milking a cow/mooshroom with a bucket, main hand |
| `ovo` | 2 | picking up an egg laid by a chicken from the ground (an egg dropped by a player does not count) |

## Florist — three lines

| Key | XP | When it pays |
|---|---|---|
| `flor` | **6** | breaking a flower (includes tall plant, flowering cactus, spore blossom) |
| `mel` | 6 | harvesting a **full** beehive/bee nest with a bottle or shears |
| `cogumelo` | 3 | small mushroom, giant mushroom block, and stem (a placed block does not pay) |

## Adjusted abilities (the card shows the new number)

| Profession | Level | Ability | Before | Now |
|---|---|---|---|---|
| Shepherd | 10 | Extra Wool | 15% | **25%** extra wool |
| Shepherd | 15 | Double Shearing | 25% | **40%** to double the wool |
| Florist | 10 | Bouquet | 15% | **30%** extra flower |
| Florist | 15 | Floral Magnet | +50% | **double** the gathering range (~3.5 blocks) |

## Why it does not become a farm

- A placed block does not pay (a guard that already existed): mushroom and sapling
  are not farms.
- An egg only pays when it **has no owner** — dropping your own stack and picking
  it back up earns nothing.
- Honey requires a full hive: the bee's time is the cooldown, and dispensers do not
  fire the event.
- Milk only in the main hand (the event fires twice, once per hand).
- Breeding requires a player as the breeder; a dispenser feeding two animals does
  not pay.
- Everything still applies **only in survival** (`earning`) and only to the
  player's main profession; an admin using `/ndsa profissao darxp` is not affected.

## Admin

The rates remain adjustable without compiling:

```
/ndsa profissao xp alquimista             # lists the keys and the current value
/ndsa profissao xp pastor               # same
/ndsa profissao xp florista mel 3       # nerfs one line
/ndsa profissao xp reset                # everything to default
```

The keys are frozen: an override saved earlier keeps applying (the old keys
`fungo` and `cana` did not change names). The default for `cana` dropped from 5 to
2 — whoever had an explicit override keeps the override's value.
