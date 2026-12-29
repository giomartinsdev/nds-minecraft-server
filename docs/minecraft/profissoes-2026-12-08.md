> **Note (historical, 2026-12-08):** this document records a past production
> release. Provider names, server IDs and exact build hashes were removed; current
> deployment rules are in [`minecraft-hot-reload.md`](minecraft-hot-reload.md) and
> [`minecraft-ops-painel.md`](minecraft-ops-painel.md).

# Professions — what went into the 2026-12-08 restart

Applied overnight, **without touching the running server**. The new jar was uploaded
at `/plugins/NDSProfessions.jar` on the production game server; the old plugin
kept running in memory until the scheduled restart window. At **06:00 BRT** the
panel ran `power stop` and at **06:15** `power start` — there was no backup restore
at that time. The jar entered on boot.

## What changes for the player

| System | Before | Now |
|---|---|---|
| Netherite (sword, axe, spear, pickaxe, armor) | **zero XP** in any profession | pays the profession that owns the item, `netherite` tier (200 XP) |
| Alchemist — sugar cane | 50 XP (renewable per stack) | **5 XP** |
| Alchemist — Nether fungus | 5 XP (gateway to every potion) | **50 XP** |
| Axe | tool (paid Toolsmith) | **weapon and tool** (pays Blacksmith **and** Toolsmith, on craft and at the table) |
| Blacksmith — combat | only went up by crafting | also goes up by killing with a weapon (3/6/9 per dimension) |
| Craft bonus (2nd ability, level 15) | 30% chance | **guaranteed** on every crafted piece |
| Level curve | stuck at level 8 (first ability is level 10) | levels 1–8 with the same total, 9–20 smoother |
| Player without a profession | nothing warned them | chat notice once per session |
| Blacksmith showcase | "Reinforced Weapon" card showed **axe** | shows sword |

Nobody loses a level: the curve only got cheaper in the middle, and `load`
normalizes upward. On the real database, 3 players who were at level 4 went up to
5.

## What was done in the database

On boot, the plugin:
1. takes a copy `professions.db.bak-antes-remover-sub`;
2. removes the `sub_prof` / `sub_level` / `sub_xp` columns (the sub-profession
   returns in v2, in its own table);
3. deletes ghost rows (no profession **and** no XP) and duplicate names.

Run against the real production copy: **53 → 39 rows**, and the **39/39 with a
profession were preserved**. Each step has its own `catch`: if the cleanup fails,
the table stays as it is and the plugin boots normally — a tidy-up never disables
the feature.

## How to roll back (if something goes wrong)

The old jar was kept on the server as `/plugins/NDSProfessions.jar.bak-<timestamp>`
and checked by hash before the restart.

To revert: stop the server, copy that `.bak-...` over `NDSProfessions.jar`, start
it. The database **does not need** to be reverted (the old code reads the 5 columns
that remained), but if you want to, the pre-migration copy is at
`/plugins/NDSProfessions/professions.db.bak-antes-remover-sub`.

## What to check after 06:15

1. `plugins/NDSProfessions/professions.db.bak-antes-remover-sub` exists.
2. In the log: `NDSProfessions ready: 15 professions...` and **no**
   `migration skipped` line (if it appears, the cleanup did not run — the game
   continues normally).
3. `sqlite3 professions.db "select count(*) from player_data;"` → should give ~39
   and only grow with whoever chooses a profession.
4. Professions menu: Blacksmith card with a sword; Alchemist table with fungus 50 /
   cane 5; Blacksmith with the kill lines.
5. Real test: a Blacksmith player upgrades a diamond armor piece to netherite and
   sees XP come in.

## What was NOT done (not requested at the time)

- **PR6** (cost/cooldown to switch professions) — removed from the requirement list.
- **PR11** (unreachable level-25 ability) — the second ability was moved from 25
  to **15** in the following round (see below); 12,150 XP up to there.

## Following round (same date, before the restart)

Three adjustments requested after the first round, all in the same jar:

1. **Axe pays both sides.** Crafting an axe and upgrading to netherite credit
   Blacksmith (`diamante`/`netherite`) **and** Toolsmith in the same action. No
   other item started paying twice.
2. **Second ability at level 15.** All 15 professions had their second node at
   level 25 (215,950 accumulated XP, ~8x the leader at the time). Now the top opens
   at **15** (12,150 accumulated XP), a real target for a regular player.
3. **Netherite confirmed.** Smithing XP (weapon, tool, and armor) was already in
   the production jar since commits `8da513d8`/`1289b111`; nothing was missing. The
   CSV marked P3 as pending by mistake.
- **PR9/PR10/PR14** already existed in the code (XP table in the menu,
   actionbar/level-up sound, profession ranking) — they needed no change.

## Verification done before uploading

- **36 JUnit tests** in the plugin (pure rules: material → profession, XP tiers,
  curve, migration, trim does not pay).
- Migration run against a **copy of the production database**.
- **Two real boots** of a local Paper 26.3 with the exact jar that is in production:
  the plugin enables, the migration applies and is idempotent on the second boot,
  zero exceptions. Bytecode checked identical to the file in production.
- API mirror tests (`modules/api/tests`) green.
