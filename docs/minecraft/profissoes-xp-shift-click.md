> **Note (2026-12):** this document came from `gio-random-projects` along with
> the Minecraft stack. Paths were rewritten for this repository's layout
> (`deploy/`, `modules/`); passages recounting old incidents may still use the
> names from back then.

# Batch craft XP: the plugin paid 1, it should have paid the batch

Change in `NDSProfessions` (Java plugin), applied on 2026-12-08. It does not touch
the database or a migration: it is counting crafts within an event that already
existed.

## The symptom

The owner (`TaldoJovis`, toolsmith) crafted **40 copper shovels** with shift-click
and stayed at level 2: *"I made like 40 shovels and didn't level up to 3, is that
right?"*

It was not right. A copper shovel is `ferro` tier (20 XP) for the Toolsmith, so 40
shovels were worth **800 XP = level 4** — he should have passed level 3 with 20 to
spare.

## The proof of how much paid out

| source | value |
|---|---|
| database backup at 09:15 (before the server came up) | level 2 + 20 XP = **220** |
| current state | level 2 + 160 XP = **360** |
| today's gain | **140 XP = 7 shovels** |
| player stat (`world/players/stats`) | **40 `copper_shovel`** |

The old 220 matches **exactly** his other tools in the current table — which proves
no shovel had paid before today:

```
wooden pickaxe 1 x 10 = 10
stone pickaxe  1 x 10 = 10
copper pickaxe 4 x 20 = 80
iron pickaxe   4 x 20 = 80
iron hoe       2 x 20 = 40
                        ─────
                          220
```

**40 shovels crafted, 7 paid, 33 lost.**

## The cause

A shift-click on the craft output fires **ONE** `CraftItemEvent` for the whole
batch: the server repeats the recipe while there is ingredient in the grid.
`XpListener.onCraft` paid the recipe result — one item — so a batch of 40 shovels
paid one shovel.

The 40 shovels came out in 7 batches (40 ÷ ~6 per shift-click), hence 7 × 20 = 140.

The plugin already knew the behavior, it just did not handle it in XP. A comment
that was already in `AbilityEngine.refundMatrix`:

> *"a shift-click of ten crafts refunds one unit per event, not ten"*

Material refund remains conservative on purpose (1 unit per event); what could not
remain so was XP.

### The trap: a tool stacks to 1

The batch is **not** limited by the result's stack. A shovel stacks to 1 and even
so a shift-click crafts 6, each one in a backpack slot. The limit is the smallest
stack among the grid's **occupied** slots (each craft consumes 1 from each slot).

The first version of the helper capped by the result's stack and the new test caught
the error: `batchSize` returned 1 for 6 ingots + 12 sticks.

## The fix

A pure helper, testable without a server:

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

The listener counts the grid slots when `event.isShiftClick()` and passes the batch
along:

```java
// XpListener.onCraft
int batch = batchOf(event);           // 1 on a normal click
professions.grantFor(uuid, name, "ferramenteiro", tier, batch);
```

`Professions.grant` and `grantFor` got an overload with `times`, which multiplies
the XP **before** `capped` — a batch that would exceed the cap is cut off, not paid
in full. Old calls keep using the form with 1.

## Along with it: turtle helmet

The same `Material` sweep that motivated the shield patch found the only armor in
the game without a tier: `TURTLE_HELMET` has no material prefix, so `armorTier`
returned `null` and the Armorer paid nothing.

Now it goes into the `couro` tier (10 XP), the cheapest one — turtle scute is not
ore, and the helmet costs 5 scutes + 1 helmet.

## Tests

`ProfessionRulesTest`:

- `batchPaysEveryCraft` — 6 ingots + 12 sticks → 6; 64 + 64 → 64; 1 + 2 → 1; empty
  grid → 1.
- `turtleHelmetPays` — `armorTier(TURTLE_HELMET) = couro`, 10 XP.

Suite: **40 tests, 0 failures, 1 skip**.

## Deploy

| item | value |
|---|---|
| commit | (see `git log` — `feat(profissoes): XP de craft em lote`) |
| jar | `/plugins/NDSProfessions.jar` |
| previous backup | `/plugins/NDSProfessions.jar.bak-<stamp>` |
| restart | **required** — the in-memory plugin only swaps on the next start |

The new jar carries **three** fixes pending a restart: shield/arrow, turtle helmet,
and this batch. None requires a database migration.

## Manual fix for the affected player

The lost XP is restored by the plugin's own command (writes through the normal path,
without editing SQLite while the server is running):

```
/ndsa profissao darxp TaldoJovis 660
```

660 = 33 unpaid shovels × 20 XP. Expected total: 360 + 660 = **1020 XP**, that is,
level 4 with 220 XP into it.

## Rollback

Restore the previous jar in `/plugins/` and restart. XP already fixed does not come
back on its own; to undo, `tirarxp` the same amount.
