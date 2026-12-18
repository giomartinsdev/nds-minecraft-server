# Professions — Poção Potente (Alchemist) at the vanilla cap

Fixed on **12/13/2026**, in dev, via `tools/ndshot/nds-hotdeploy.sh --dev
ndsprofessions` (`/plugman reload NDSProfessions`, no restart and no kick).
Production was not touched.

## The bug

The Alchemist's level 15 ability ("Poção Potente", `BREW_STRONGER`) did nothing on
the potions the player brews. `AbilityEngine.strengthen()` read
`PotionMeta.getCustomEffects()`, and a vanilla potion **has no** custom effects:
the effect lives in the base type (`PotionMeta.getBasePotionType()`). The list came
back empty and the ability did not pay out.

Where it did pay out (a plugin-made potion, with custom effects) it raised
`Math.min(10, amplifier + 1)`: you could reach level XI, something the game never
has. It was the opposite of the Enchanter, which caps at the vanilla ceiling.

## What now applies

The upgrade is the **vanilla item**, not a hand-built effect:

| Before | Now |
|---|---|
| empty `getCustomEffects()` → nothing happens | reads the potion's **base type** |
| `amplifier + 1` up to 10 | switches to the potion's `strong_*` variant (`strength` → `strong_strength`) |
| item with custom effects (does not stack with a normal potion) | 100% vanilla item: stacks, Geyser/Bedrock understands it, the tooltip is the game's |
| — | potion already at the cap (any `strong_*`) has no `strong_strong_*` and stays as is |
| +25% duration | duration is the strong variant's (the +25% remains only for plugin potions, which have no vanilla tier above) |

The cap is the game's own, looked up in `Registry.POTION` by the name
`strong_<base>`. It is the same rule as the Enchanter's — `min(vanilla cap, level
+ 1)` — with the table Minecraft already has: a new potion in a future version
joins on its own.

## What changes for the player

- 40% per brew; when the roll passes, **the three potions at the table** come out
  in the strong variant (it is the same brew).
- Strength I → Strength II, Speed I → II, Healing I → II, Turtle → Strong Turtle
  Master (Resistance IV, Slowness VI) — exactly what a **glowstone dust** would do.
- A potion with no vanilla strong variant (Weakness, Water, Awkward) does not go
  up; the ability does not invent a level.
- The duration is the strong variant's (half the normal one), as in vanilla. The
  "and 25% more duration" line left the card.
- Cost: the ability became "40% chance of a free glowstone" per brew.

## Card

The text comes from the plugin's `Catalog.java` (the menu draws what it sends):

```
Antes: 40% de chance de preparar poções com +1 nível e 25% mais duração.
Agora: 40% de chance de +1 nível na poção, até o teto vanilla.
```

The renderer fixture in `modules/api/tests/professions_steps_test.go` was updated
along with it (it is what the API test compares).

## Verification

- `mvn -o test` — 8 classes, all green; `ProfessionBalanceTest` pins the new card
  and the duration rule (`stretched`: 1800 → 2250, instant stays 1).
- `go test ./tests/ -count=1` — green (menu fixture).
- Live in dev (`tools/mc-agent/live-potion.mjs`): level 15 bot next to the table,
  RCON fills the three `awkward` bottles and adds blaze powder; the brew came out
  with all three in `minecraft:strong_strength` and **without**
  `custom_effects`. 4 PASS / 0 FAIL.

## What was not done

- Production: the dev jar **did not** go to the panel. Uploading requires an
  explicit order from the owner; the path is the same (`--panel ndsprofessions
  --sim-eu-sei`) or the next window restart.
- `BREW_SAVE` (Economic Ingredient) and attributing the table by proximity
  (`AbilityEngine.nearby`) did not change.
