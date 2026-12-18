# Hearts — the craft star does not count as a nether star

Incident on **12/13/2026**: players crafted the heart item, used the star in the
beacon grid, and repeated. The server has no Nether or End dimension, so there is
no Wither — every beacon on the map came from this hole.

Fixed in code (`Recipes#onPrepareStar`), tested in dev, and applied to production
by hot reload (`/plugman reload NDSHearts`, no restart and no kick).

## The hole

The item that comes out of the crafting table for a craftable heart is a
`NETHER_STAR` with `kind` in the PDC (`HeartItems.make`). The PDC distinguishes
the heart's value from a vanilla star for the **plugin**, but the game recipe
matches by **material**: the beacon grid (5 glass + 3 obsidian + 1 nether star)
accepted the heart item.

And the heart recipe stays available while that heart has no owner
(`Recipes#onPrepare` only hides the result after absorption). So the cycle was:

```
craft the heart  ->  item = nether star  ->  beacon grid  ->  beacon
        ^                                                        |
        +------------------- vanilla materials, again -----------+
```

Beacon after beacon with a star the game never gave out.

## What CoreProtect showed (before touching anything)

- **7 beacons placed** by 5 players in ~2 days:
  Tio_Kau (2×, one at `12 -50 -2219`), ShadowSculk, R3zet_ (2×, one at
  `-512 122 -1502`), Noub_047 (`-512 -55 -1502`), and Batata_Universal (only
  broke one). Total `#count` = 7 in `b:beacon a:+block t:365d r:#global`.
- **7 beacons broken**: every placed beacon had already been broken before the
  intervention — there was no beacon block standing.
- **0 `nether_star` item events** in 365 days (`i:nether_star`,
  `a:item` + `a:container`): no Wither star was ever dropped, picked up, or
  stored. The only star that existed went straight into the inventory as the
  craft result (crafting does not generate an item event) — the heart item.
- **0 `/give`** in 365 days (`a:command f:/give`): nobody received a star from
  an admin.
- `execute in minecraft:the_nether` and `...the_end` return **Unknown
  dimension**: there is no Nether or End, hence no Wither, fortress, or wither
  skeleton.
- Live check at the 4 addresses (`forceload` + `execute if block …
  minecraft:beacon`): no beacon block.

Conclusion: the beacons could only have come from the heart craft. The player's
suspicion was correct.

## The fix

`Recipes#onPrepareStar`, alongside the `onPrepare` that already hides the heart
result when it has an owner:

- in **any recipe that is not this plugin's** (namespace other than
  `ndshearts`), if the grid has a heart item, the result slot stays empty and
  the action bar warns `✖ O coração não serve de nether star.`;
- the guard is by **item**, not by recipe: it applies to the beacon and to any
  future recipe (vanilla or from another plugin) that tries to use the star;
- NDSHearts' own recipes are not touched (`foreignRecipe`), so heart crafting
  keeps working;
- vanilla `NETHER_STAR` still crafts a beacon normally — the live test covers
  this control;
- the warning uses the same 3 s throttle as `onPrepare` (the event fires on every
  slot change).

The decision to block or not is `Recipes.foreignRecipe(key, pluginName)`, a pure
function proven by `StarCraftCheck` (6 cases: our recipe, beacon, third-party
plugin, recipe without a key, without a plugin name, namespace casing).

## Verification

- `mvn -o test` in the `hearts` module: green.
- `StarCraftCheck`: 6/6 (`java -cp target/test-classes:target/classes:$(cat target/cp.txt) …`).
- Live in dev (`tools/mc-agent/live-heart-star.mjs`, real crafting table with
  window clicks): heart crafting still yields `nether_star`; the same item in the
  beacon grid leaves the result **empty**; a vanilla nether star still turns
  into a beacon. 3 PASS / 0 FAIL.
- Production: new jar via `nds-hotdeploy.sh --panel ndshearts --sim-eu-sei`
  (backup of the previous jar, byte-by-byte `cmp`, `/plugman reload`, automatic
  rollback on exception). `NDSHearts.jar` ended up
  `1c483829e525dbe4a7ece88d200539efeef1ee8eeeb79f832df63e2e9a769501`
  (162,659 bytes); the previous one is at
  `.nds-hotdeploy/NDSHearts.jar.bak-20261213-030832`.

## What was left out

- **Beacons as ITEMS.** CoreProtect has 18 container transactions and 19
  item/drop transactions with beacon (chest at `-487 129 -1482`, trades between
  ALIAZ2002, Jherson13, R3zet_, Tio_Kau). None of those are blocks: they are
  beacons in hand or in a chest. Confiscating a player's item is the owner's
  decision, not part of this fix.
- **Absorbed hearts.** Whoever absorbed a heart after the exploit has the heart
  under the plugin's normal rule (single ownership). The bug was the star, not
  ownership.
- The heart recipe stays repeatable while the heart has no owner — that is
  intentional (the item is the craft's value), and now the star is good for
  nothing except absorbing the heart.
