# mc-agent — the agent that actually tests professions

A real Minecraft client (mineflayer) that joins the dev server, becomes staff,
builds its own arena and **plays**: breaks a wall, fells a tree, falls 10 blocks,
drinks a potion. The assertions are about the world (block, health, durability,
item in inventory) — never about the plugin's own report.

## Why it exists

A unit test calls `AbilityEngine` and proves the method runs. It does not prove
that a real player's `BlockBreakEvent` opens a 3×3, nor that the reach attribute
appears without relogging. That is how previous bugs got through: the code compiled,
the catalog promised, and nobody had logged in to check.

## How to run

```bash
cd tools/mc-agent
npm install
node agent.mjs              # all scenarios
node agent.mjs catalog       # one scenario
node agent.mjs --list        # names
```

| variable | default | what for |
| --- | --- | --- |
| `MC_HOST` | `mc.giomartins.dev` | server host |
| `MC_PORT` | `25566` | dev port |
| `MC_USER` | `nds-agent` | bot name (must be on the whitelist) |
| `MC_VERSION` | `1.21.4` | **client protocol**; dev has ViaBackwards translating 1.21.4 → 26.3 |
| `MC_PASSWORD` | — | when the server is in `online-mode=true` |

The bot needs `whitelist add nds-agent` and `op nds-agent` (level 4): it uses
`/fill`, `/gamemode`, `/effect` and `/ndsa profissao` — the same staff doors,
without touching SQLite.

With **GrimAC** installed the bot self-grants `grim.exempt` on login
(`lp user <uuid> permission set grim.exempt true`). Without that, Grim sends the bot
back to the ground in the middle of a scenario (simulation setback) and clicks like
"open the crafting table" arrive out of reach. The permission is by **UUID** because
`nds-agent` has a hyphen and LuckPerms refuses that name as a username.

At the end of the suite the agent deletes the 26 arenas (stone platforms at `y=250`,
`x=200..1700`). They sit in **unloaded** chunks, so each one gets a `forceload`
before the `fill air` — without that `/fill` answers "not loaded" and the platform
stays in the world for whoever joins later.

## What each scenario proves

| scenario | proves |
| --- | --- |
| `backpack` | crafts 8 leather + 1 chest, checks PDC/`item_model` and right-click opens the virtual chest |
| `catalog` | each of the 10 professions, level 1→10→25→40→50, reports exactly the catalog's effects; `resetar` zeroes them |
| `miner-3x3` | vertical 3×3 on the wall, 3×3 on the floor looking down, iron pickaxe **does not** open, sneaking turns it off |
| `tree-fell` | one hit fells the entire trunk |
| `reach` | `+3` `block_interaction_range` applied on the spot, without relogging |
| `fall-damage` | a 10-block fall hurts less at level 25 |
| `durability-save` | 25% less durability on ~60 blocks |
| `extra-drop` | 66 isolated iron ores: level 1 yields 66, level 40 yields ~76 (15% extra) |
| `compact` | level 50 sometimes drops `raw_iron_block` |
| `scaffold` | shift+click raises 3 blocks and charges 3 |
| `architect` | shift+click places 3×3 and charges 9 |
| `potion-long` | potion lasts ~1.5× at level 40 |
| `growth` | bone meal ripens wheat at 2 blocks |

The server sends the CraftEngine resource pack in the **configuration phase** and
only completes login when the client responds; `installTickEnd` answers
`accepted`/`loaded` for it (mineflayer's `acceptResourcePack` only covers the
game-phase packet). Without that the bot gets stuck in `keep_alive` and never
reaches spawn.

`/ce reload all` in CraftEngine 26.11 answers **via RCON**; in older versions the
command was player-only (log in as op and run it in game).

The arena floats at `y=250`, one column per scenario, and is cleaned with `/fill …
air` at the start of each one. The test world stays as it was.

## Mounts (`live-mounts.mjs`)

End-to-end test of `NDSCommon` (taming by item, saddles, riding). It runs separately
from `agent.mjs` because it needs another protocol:

```bash
node live-mounts.mjs   # 54 assertions; exits != 0 on failure
```

- **`26.1` client, not `1.21.4`.** ViaVersion swallows a 1.21.4 client's
  `use_entity`: neither the plugin nor vanilla sees the right-click (milking,
  shearing and taming go silent; attacking continues). From 26.1 up the click
  arrives.
- **Platform before teleport.** `waitForChunksToLoad` takes more than a second and
  a player teleported into the air falls ~34 blocks in that time, ending up out of
  reach of everything summoned at `y=121`.
- **`data get entity <e>` in full comes back truncated** (~130 chars) by the command
  feedback: read one path per query (`... Tame`, `... BukkitValues`) and the speed
  with `attribute <e> minecraft:movement_speed base get`.
- **`bot.dismount()` does not dismount on 26.x** (sends `player_input{jump}`, the
  horse jumps) and `bot.vehicle` is not cleared when the server sends
  `set_passengers: []`. The test checks dismounting on the server (`RootVehicle`)
  and triggers it through the plugin path (saddle leaves the slot → "A sela saiu:
  desmontando") or by killing the mount (`stopForMount`).
- **Synthetic sneak does not mark `isSneaking()`** on the server, so "remove saddle
  while sneaking" stays as N/A; removing the saddle itself is covered by the slot.
- In creative the plugin's `consume` does not lower the stack; taming is proven by
  the message + owner in the PDC.

## Powerful Potion (`live-potion.mjs`)

End-to-end test of the Alchemist's brew ability (level 15). The bot only **stands
next to** the table — RCON fills and triggers the batch (`/item replace block`), so
it depends on neither a click nor a menu:

```bash
node live-potion.mjs   # exits != 0 on failure
```

- **Container slots are not the menu's slots:** `0..2` bottles, `3` ingredient, `4`
  fuel. An ingredient at `0` is blaze powder inside a bottle slot and the table
  never boils (measured: eight 30 s batches without leaving `awkward`).
- **Vanilla only starts if ALL bottles accept the same recipe.** A
  `strong_strength` potion sitting next to `awkward` bottles locks the table forever.
  That is why the test uses three `awkward` bottles and reads the output.
- **The ability assigns the table to the nearest player within 4 blocks**
  (`AbilityEngine.nearby`), not to whoever clicked — without the bot next to it,
  nothing runs.
- **The roll is 40% per batch**: a dry attempt is a legitimate result, so the script
  repeats (12 attempts ≈ 0.2% false negative). `BREW_SAVE` (25%, ingredient returned
  to slot 3) is the sign that the handler ran on that batch, regardless of the roll.
- **`data get block … Items` comes back truncated** (~130 chars): read the exact
  path, `Items[{Slot:0b}].components."minecraft:potion_contents".potion`.

## Heart at the crafting table (`live-heart-star.mjs`)

End-to-end test of the "heart works as a nether star" hole (12/13/2026).
Crafts the heart at a real crafting table, takes the result and tries to use it in
the beacon grid:

```bash
node live-heart-star.mjs   # exits != 0 on failure
```

- **Three proofs, one crafting table**: the heart craft still comes out
  `nether_star`; the same item in the beacon grid leaves the result empty; a vanilla
  nether star still crafts a beacon (control).
- **Several hearts, in order**: if the gardener's heart already has an owner on dev,
  the result vanishes (`onPrepare`) and the test moves to the next craftable
  (`traveler`, `creeper`). Only if all have an owner does the craft become N/A — it
  is data, not a regression.
- **Empty hand before opening the table**: with a compass selected on the hotbar the
  right-click on the table is intercepted by the server and **no** `windowOpen`
  arrives (measured: `hand=compass`, zero windows; empty hand opens 3/3). The symptom
  looks like "the table did not open" and the bot even gets a `forcedMove` onto the
  table — `emptyHand()` resolves it before each attempt.
- **`agent.clear()` gets no response on this server** (measured: the player's
  `minecraft:clear` comes back with no line at all); the setup clears through the
  console (`minecraft:clear <bot>` via RCON).
- **`bot.blockAt` wants a `Vec3`**: `agent.blockAt({x,y,z})` exists precisely to
  avoid blowing up with `pos.floored is not a function` on a raw object.
- **Window click, not `bot.craft`**: mineflayer keeps the table between calls and a
  click on a closed window fails silently (same reason as the `craftManual` of the
  scenarios).
- **A hung `ssh` becomes "the table did not open"**: the harness's `q()` is `ssh + kubectl exec`; without `ConnectTimeout`/`ServerAliveInterval` a dead TCP holds the
  process for minutes and `/tp` never arrives. The transport exits with a 150 s
  `timeout` and an explicit error when some command gets no response.

## Dev traps that have already cost a test

- **Collection is ~1 block from the feet** (`getNearestPlayer(item, 1.0)`), not from
  the whole body. A wall 3 blocks high only delivers the bottom row: scan the heights
  too, or the test reads "0 drops" while the plugin drops correctly.
- **`COBBLESTONE` is "trash" in TickFlow** (`fast-trash-despawn` + the jar's material
  list). The `stone` drop dies before anyone picks it up; that is why the drop test
  uses `iron_ore`.
- **`/data get` and selector responses do not reach the client translated**
  (ViaBackwards 1.21.4 → 26.3): measure through the world, or through the *effect
  packets* (`bot.entity.effects`) in the potion case.
- **`waitForTicks` depends on tick packets that 26.3 behind ViaBackwards does not
  always send** — the harness counts wall time.
- **With Grim, `tick_end` needs to close on both sides of the move** and position
  packets are spaced ~80ms (`installTickEnd`): Grim's relocated PacketEvents groups
  a burst and Paper sees two moves in the same tick, which drops the connection with
  `invalid_player_movement`. Extra moves are coalesced (the last one wins), never
  discarded.
- Renaming a jar to `.off` **is undone on boot** (the deploy restores the file); to
  actually turn a plugin off it has to leave the image/manifest.
- **`/clear` is intercepted by SIR** ("Chat has been cleared") and does not clear the
  inventory; use `minecraft:clear` (same for `/give` → `minecraft:give`).
- **`/tp` without a namespace has a cooldown** (announces "Teleporting..." and
  ignores consecutive teleports — measured: the position stopped changing in the
  middle of a scan). Use `minecraft:tp`, which applies every call.
- **Only one bot per name**. Two processes with `nds-agent` at the same time kick
  each other ("You logged in from another location") and the survivor stops
  answering everything. The agent now aborts the suite with the reason instead of
  reporting 13 false failures — but the cause is always two identical clients.
- **Veinminer chains `#c:ores` without sneak** (`mustSneak: false`,
  `searchRadius: 1`). A solid `iron_ore` wall is a single vein and disappears with
  one hit; any test that counts drops per block needs ores with 2 blocks of distance
  on all axes (`oreWall` in `scenarios.mjs`).
- **`bot.dig()` lies about success** when the server refuses (out of reach): it marks
  air on the client and returns `true`. The only verdict is the server world (`fill …
air replace <bloco>` ⇒ "Successfully filled N"). That is how a 21-block wall
  "broke 22" with 12 still standing.
- **Leftover drops contaminate the count**. An aborted run leaves `raw_iron` on the
  ground; the next `collectDrops` picks it up and the scenario "yields more than
  possible". `resetArena` kills `@e[type=item]` (does not affect `item_display`) and
  each phase kills them again before counting.
- **Pickup is by AABB**: teleporting on top (sometimes) picks it up, scanning in
  front does not. `collectDrops` teleports to the nearest item (filtered by
  `nbt={Item:{id:"minecraft:raw_iron"}}`) until the server says there is no more —
  scanning `@e[type=item]` without a filter wastes the whole loop on fallen flora.
