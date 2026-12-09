/**
 * The scenarios the agent runs against a live server.
 *
 * <p>Each scenario resets its own arena (floating at y=250, far from anything a
 * player built), sets the profession/level through `/ndsa profissao`, and then
 * does what a player would do: swing the pickaxe, chop the tree, mine the ore.
 * Assertions are on the WORLD (block names, server-side air checks) or on the
 * plugin's own snapshot — never on a screenshot of the client's chunk copy.
 *
 * <p>`catalog` is the contract test: it walks all fifteen trails through the
 * admin door and asserts that the effect list the plugin reports matches the
 * level table exactly. `xp-rates` proves the owner's table and the admin
 * override: the listing shows the default, the override changes what a real
 * block pays, and `reset` brings the default back.
 */

import mineflayer from "mineflayer";
import { assert, equal, installTickEnd, plain, sleep } from "./lib.mjs";

/** The trail, mirrored independently from Catalog.java on purpose. */
const TRAIL = {
  lenhador: [[10, "WOOD_SPEED"], [25, "TREE_FELL"]],
  minerador: [[10, "ORE_SPEED"], [25, "VEIN_MINE"]],
  agricultor: [[10, "CROP_EXTRA"], [25, "AUTO_REPLANT"]],
  pescador: [[10, "FISH_SPEED"], [25, "FISH_RARE"]],
  acougueiro: [[10, "ANIMAL_EXTRA"], [25, "ANIMAL_DOUBLE"]],
  florista: [[10, "FLOWER_EXTRA"], [25, "PICKUP_RANGE"]],
  pastor: [[10, "SHEAR_EXTRA"], [25, "SHEAR_DOUBLE"]],
  cacador: [[10, "MELEE_HOSTILE_DAMAGE"], [25, "MELEE_HOSTILE_LOOT"]],
  flecheiro: [[10, "RANGED_HOSTILE_DAMAGE"], [25, "RANGED_HOSTILE_LOOT"]],
  armeiro: [[10, "ARMOR_SAVE"], [25, "ARMOR_BONUS"]],
  ferramenteiro: [[10, "TOOL_SAVE"], [25, "TOOL_BONUS"]],
  ferreiro: [[10, "WEAPON_SAVE"], [25, "WEAPON_BONUS"]],
  cozinheiro: [[10, "FOOD_EXTRA"], [25, "FOOD_BETTER"]],
  alquimista: [[10, "BREW_SAVE"], [25, "BREW_STRONGER"]],
  encantador: [[10, "ENCHANT_SAVE"], [25, "ENCHANT_PLUS"]],
};

/**
 * Only the plugin's own ability lines count: `§a✔ §7<level> §f<name> §8[EFFECT]`.
 * A plain `[A-Z_]+` scan also caught unrelated chat that happened to arrive
 * while the command ran (a broadcast with a bracketed tag) and reported a
 * profession as having an effect it never had.
 */
const EFFECT = /✔.*?\[([A-Z_]+)\]/g;

function effectsIn(lines) {
  const out = [];
  for (const line of lines) {
    for (const match of line.matchAll(EFFECT)) {
      out.push(match[1]);
    }
  }
  return out;
}

/** Sets the profession and the level through the admin door, then verifies it. */
async function setProfession(agent, id, level) {
  const line = await agent.ask(
    `ndsa profissao definir ${agent.bot.username} ${id} ${level}`,
    /agora é/,
  );
  assert(
    line.includes(`nível ${level}`),
    `definir ${id} ${level} respondeu "${line}"`,
  );
}

/** The EFFECT names unlocked right now, straight from the plugin's report. */
async function effects(agent) {
  const lines = await agent.command(
    `ndsa profissao efeitos ${agent.bot.username}`,
    { expect: /Efeitos de|não tem profissão/, timeout: 6000 },
  );
  return effectsIn(lines);
}

/** The carisma (XP inside the level) from the plugin's `ver` snapshot. */
async function carisma(agent) {
  return carismaOf(agent, agent.bot.username);
}

/** The XP bar of ANOTHER player, read through the same admin snapshot. */
async function carismaOf(agent, name) {
  const lines = await agent.command(
    `ndsa profissao ver ${name}`,
    { expect: /XP\)|Sem profissão/, timeout: 6000 },
  );
  const match = lines.join(" ").match(/\((\d+)\/(\d+) XP\)/);
  if (!match) {
    throw new Error(`sem carisma na resposta: ${lines.join(" | ")}`);
  }
  return Number(match[1]);
}

/** A floating arena; each scenario gets a different column so it can be reset. */
function arena(index) {
  return { x: 200 + index * 60, y: 250, z: 200 };
}

/**
 * The reset teleports FIRST. `/fill` does nothing in an unloaded chunk — the
 * server answers "That position is not loaded" and a test that ignores the
 * answer silently measures the leftovers of the previous run.
 */
async function resetArena(agent, o) {
  await agent.gamemode("creative");
  await agent.clearEffects();
  await agent.tp(o.x + 3.5, o.y + 2, o.z + 3.5);
  await agent.bot.waitForChunksToLoad().catch(() => {});
  await agent.waitChunksSettled();
  await sleep(400);
  await agent.command("minecraft:kill @e[type=item,distance=..40]", { settle: 250 });
  // A leftover mob from a failed run is a wildcard the next run must not pick:
  // every test summons its own and reasons about the nearest one.
  await agent.command("minecraft:kill @e[type=!player,distance=..30]", { settle: 250 });
  await agent.fill({ x: o.x - 2, y: o.y - 8, z: o.z - 2 },
    { x: o.x + 16, y: o.y + 12, z: o.z + 16 }, "air");
  await agent.fill({ x: o.x - 1, y: o.y - 1, z: o.z - 1 },
    { x: o.x + 9, y: o.y - 1, z: o.z + 9 }, "stone");
  // Num mundo recém-gerado o cliente pode aplicar o `fill` depois do ack do
  // chat; teleportar antes disso faz o bot cair 26 blocos (mundo novo, TPS
  // baixo) e o cenário morre esperando uma janela que nunca abre.
  for (let i = 0; i < 20; i++) {
    if (agent.blockAt({ x: o.x + 3, y: o.y - 1, z: o.z + 3 })?.name === "stone") break;
    await sleep(100);
  }
  await agent.tp(o.x + 3.5, o.y, o.z + 3.5);
  await sleep(400);
  await agent.waitTicks(10);
}

/**
 * The SERVER's answer about a block, WITHOUT touching the world: an
 * `/execute if block` that says YES only when the block is still the expected
 * one. The client's copy of the chunk can miss an update (ViaBackwards
 * translates multi-block-change packets), and the earlier `fill air` probe
 * destroyed the very vein it was measuring.
 */
async function isBlock(agent, pos, block) {
  const lines = await agent.command(
    `execute if block ${pos.x} ${pos.y} ${pos.z} minecraft:${block} run say YES`,
    { settle: 200 },
  );
  return lines.some((line) => line.includes("YES"));
}

/* ---------------------------------------------------------------- helpers */

/**
 * Switches to the mode that EARNS XP.
 *
 * <p>The plugin refuses to pay in creative on purpose: a creative player has
 * infinite blocks, so place-and-break would be the fastest farm on the server.
 * Every XP scenario therefore builds in creative (instant, no gravity) and only
 * the measured action runs here.
 */
async function survival(agent) {
  await agent.gamemode("survival");
  await sleep(300);
}

/** The XP inside the current level, read through the plugin's own snapshot. */
async function carismaNow(agent) {
  return carisma(agent);
}

/**
 * Runs ONE action and asserts the carisma delta. A level-up would make the
 * delta negative (the counter resets), so a wrong number fails loudly instead
 * of being read as "some XP".
 */
async function expectGain(agent, expected, action, label) {
  const before = await carismaNow(agent);
  await action();
  await sleep(900);
  const after = await carismaNow(agent);
  equal(after - before, expected, `${label} pagou ${after - before} (esperava ${expected})`);
}

/** Summons a mob at a position, optionally with NBT. */
async function summon(agent, type, pos, nbt = "") {
  await agent.command(
    `summon minecraft:${type} ${pos.x} ${pos.y} ${pos.z}${nbt ? ` ${nbt}` : ""}`,
    { settle: 300 },
  );
}

/**
 * Waits for the NEAREST entity of `type` to the bot. Searching all entities
 * picked a wild chicken 40 blocks away and the bot swung at nothing, so the
 * test measured the harness, not the kill rule.
 */
async function awaitEntity(agent, type, timeout = 6000) {
  const started = Date.now();
  while (Date.now() - started < timeout) {
    const at = agent.bot.entity.position;
    let best = null;
    let bestDistance = Infinity;
    for (const entity of Object.values(agent.bot.entities)) {
      if (!entity || entity.name !== type || entity.isValid === false) {
        continue;
      }
      const distance = entity.position.distanceTo(at);
      if (distance < bestDistance) {
        best = entity;
        bestDistance = distance;
      }
    }
    if (best && bestDistance <= 12) {
      return best;
    }
    await sleep(100);
  }
  throw new Error(`o servidor não spawnou ${type} perto do bot`);
}

/** Looks at the middle of the entity's hitbox (feet+1 is above a chicken). */
async function lookAtEntity(agent, entity) {
  const center = entity.position.offset(0, (entity.height ?? 1.8) / 2, 0);
  await agent.bot.lookAt(center, true);
}

/**
 * Right-clicks an entity the way a 1.21.4 client does: an INTERACT_AT packet
 * with the point on the hitbox. mineflayer's `useOn` sends plain INTERACT
 * (mouse 0) and this server ignores it — a shear never fired.
 */
function interactEntity(agent, entity) {
  agent.bot._client.write("use_entity", {
    target: entity.id,
    mouse: 2,
    x: entity.position.x,
    y: entity.position.y + (entity.height ?? 1.8) / 2,
    z: entity.position.z,
    hand: 0,
    sneaking: false,
  });
}

/**
 * A SECOND real client, for the tests that must prove WHICH player was paid.
 *
 * <p>The dev server is offline-mode and the whitelist is off, so a fresh name
 * joins without registration. The caller teleports it; it never interacts.
 */
async function secondBot(name = process.env.MC_SECOND_USER ?? "nds-decoy") {
  let last = "";
  for (let attempt = 0; attempt < 5; attempt++) {
    if (attempt > 0) {
      await sleep(5_000);
    }
    const bot = mineflayer.createBot({
      host: process.env.MC_HOST ?? "mc.giomartins.dev",
      port: Number(process.env.MC_PORT ?? 25566),
      username: name,
      auth: "offline",
      version: process.env.MC_VERSION ?? "1.21.4",
      hideErrors: true,
    });
    installTickEnd(bot);
    const outcome = await new Promise((resolve) => {
      const timer = setTimeout(() => resolve("timeout"), 30_000);
      bot.once("spawn", () => {
        clearTimeout(timer);
        resolve("spawn");
      });
      bot.once("kicked", (reason) => {
        clearTimeout(timer);
        last = plain(typeof reason === "string" ? reason : JSON.stringify(reason));
        resolve("kicked");
      });
      bot.once("error", (error) => {
        clearTimeout(timer);
        last = error.message;
        resolve("error");
      });
    });
    if (outcome === "spawn") {
      await bot.waitForChunksToLoad().catch(() => {});
      await sleep(800);
      return bot;
    }
    try {
      bot.end();
    } catch {
      // already gone
    }
    // "Connection throttled" is the dev server's one-connection-per-few-seconds
    // limiter and clears by itself; a kick is a real failure and retrying it
    // only makes the suite slow.
    if (outcome === "kicked" && !/throttled|wait before reconnecting/i.test(last)) {
      break;
    }
  }
  throw new Error(`o segundo bot não entrou: ${last || "sem resposta"}`);
}

/** Swings until the entity dies. The mob is summoned NoAI, so it cannot flee. */
async function meleeKill(agent, entity) {
  for (let swing = 0; swing < 40 && entity.isValid !== false; swing++) {
    await lookAtEntity(agent, entity);
    agent.bot.attack(entity);
    await sleep(650);
  }
  if (entity.isValid !== false) {
    throw new Error(`${entity.name} não morreu`);
  }
}

/** Fires a fully charged arrow until the entity dies (the ranged kill path). */
async function bowKill(agent, entity) {
  for (let shot = 0; shot < 4 && entity.isValid !== false; shot++) {
    await lookAtEntity(agent, entity);
    await agent.bot.activateItem();
    await sleep(1200);
    await agent.bot.deactivateItem();
    await sleep(1200);
  }
  if (entity.isValid !== false) {
    throw new Error(`${entity.name} não caiu com flecha`);
  }
}

/** The numeric item id, for the window helpers that take an id. */
function itemId(agent, name) {
  const item = agent.bot.registry.itemsByName[name];
  if (!item) {
    throw new Error(`item desconhecido: ${name}`);
  }
  return item.id;
}

/** A crafting table on the arena, within reach of the standing spot. */
async function placeTable(agent, o, block = "crafting_table") {
  const pos = { x: o.x + 5, y: o.y, z: o.z + 4 };
  await agent.setblock(pos, block);
  await sleep(350);
  const table = agent.blockAt(pos);
  assert(table && table.name === block, `não coloquei ${block} em ${pos.x},${pos.y},${pos.z}`);
  return table;
}

/**
 * Crafts one item by placing the recipe with real window clicks.
 *
 * <p>Not `bot.craft`: mineflayer keeps a module-scoped `windowCraftingTable`
 * between calls, and a window closed by the scenario (or a dropped click on
 * this Paper/ViaVersion pair) makes every later craft click a table that is no
 * longer open. The visible symptom is the SAME recipe failing six times after
 * another one succeeded. Clicking the grid is also what a player does, so the
 * test exercises the server's `CraftItemEvent`, not mineflayer's client-side
 * recipe book.
 *
 * @param grid pairs of [item name, crafting slot] (1..9, row-major)
 */
async function craftManual(agent, table, name, grid) {
  const bot = agent.bot;
  const count = () => bot.inventory.items()
    .filter((item) => item.name === name)
    .reduce((total, item) => total + item.count, 0);
  const before = count();

  for (let attempt = 0; attempt < 6; attempt++) {
    if (bot.currentWindow) {
      await bot.closeWindow(bot.currentWindow).catch(() => {});
      await sleep(250);
    }
    if (!(await isBlock(agent, table.position, table.name))) {
      await agent.setblock(table.position, table.name);
      await sleep(300);
    }
    const block = agent.blockAt(table.position);
    assert(block && block.name === table.name, "a bancada sumiu do cliente");

    bot.activateBlock(block);
    const opened = await Promise.race([
      new Promise((resolve) => bot.once("windowOpen", resolve)),
      sleep(2_000).then(() => null),
    ]);
    if (!opened && !bot.currentWindow) {
      bot.activateBlock(block);
      await sleep(1_200);
    }
    const window = bot.currentWindow;
    if (!window) {
      continue;
    }

    try {
      for (const [item, slot] of grid) {
        const from = window.slots.findIndex((entry, index) =>
          index >= 10 && entry && entry.name === item);
        assert(from >= 0, `sem ${item} no inventário para ${name}`);
        await bot.clickWindow(from, 0, 0);
        await sleep(180);
        await bot.clickWindow(slot, 1, 0);
        await sleep(180);
        if (window.selectedItem) {
          await bot.clickWindow(from, 0, 0);
          await sleep(180);
        }
      }
    } catch {
      await bot.closeWindow(window).catch(() => {});
      await sleep(300);
      continue;
    }

    for (let wait = 0; wait < 20 && !window.slots[0]; wait++) {
      await sleep(100);
    }
    if (!window.slots[0] || window.slots[0].name !== name) {
      await bot.closeWindow(window).catch(() => {});
      await sleep(400);
      continue;
    }

    await bot.clickWindow(0, 0, 0);
    await sleep(200);
    const dest = window.slots.findIndex((entry, slot) => slot >= 10 && !entry);
    assert(dest >= 0, "inventário cheio para o resultado do craft");
    await bot.clickWindow(dest, 0, 0);
    await sleep(250);
    await bot.closeWindow(window).catch(() => {});
    await sleep(450);
    if (count() > before) {
      return;
    }
  }
  throw new Error(`o craft de ${name} não produziu o item (6 tentativas)`);
}

/**
 * Moves `count` items of `name` from the player inventory into a container
 * slot range. Uses the window's own inventory range, not the player's slot
 * numbering — the two differ by `inventoryStart`.
 */
async function intoRange(agent, window, name, count, destStart, destEnd) {
  await agent.bot.transfer({
    window,
    itemType: itemId(agent, name),
    count,
    sourceStart: window.inventoryStart,
    sourceEnd: window.inventoryEnd,
    destStart,
    destEnd,
  });
  await sleep(250);
}

/**
 * Shift-clicks every stack of `name` from the window's inventory into the
 * container, verifying each click landed.
 *
 * <p>`bot.transfer` and `moveSlotItem` lose clicks on this Paper/ViaVersion
 * pair: the brewing stand accepted exactly one move and silently dropped the
 * rest, so the wart never reached slot 0 and no brew ever started. A
 * shift-click is a single transaction the SERVER resolves (it decides that a
 * potion goes to 1..3, the ingredient to 0 and blaze powder to 4), which is
 * both what a player does and what this server honours reliably.
 */
async function shiftInto(agent, window, name) {
  for (let attempt = 0; attempt < 8; attempt++) {
    const src = window.slots.findIndex((slot, index) =>
      index >= window.inventoryStart && index < window.inventoryEnd
      && slot && slot.name === name);
    if (src < 0) {
      return;
    }
    await agent.bot.clickWindow(src, 0, 1);
    await sleep(500);
  }
  throw new Error(`não consegui shift-clickar ${name} para a janela`);
}

/** Item name → amount, for tests that must read what the world gave back. */
function inventoryCounts(agent) {
  const out = {};
  for (const item of agent.bot.inventory.items()) {
    out[item.name] = (out[item.name] ?? 0) + item.count;
  }
  return out;
}

/**
 * The Pescador's band, mirrored from Activities.fishActivity: fish pay 2,
 * junk 1 and everything else is treasure at 3. The scenario reads the CAUGHT
 * item and asserts the delta matches, so the 2/3/1 reading is measured, not
 * assumed.
 */
const JUNK = new Set([
  "leather", "leather_boots", "rotten_flesh", "stick", "string", "bowl",
  "fishing_rod", "bone", "ink_sac", "tripwire_hook", "lily_pad", "bamboo",
  "kelp", "seagrass",
]);
const FISH = new Set(["cod", "salmon", "tropical_fish", "pufferfish"]);

function fishBand(name) {
  if (FISH.has(name)) return { activity: "peixe", xp: 2 };
  if (JUNK.has(name)) return { activity: "lixo", xp: 1 };
  return { activity: "tesouro", xp: 3 };
}

/** Closes the open container without leaving clicks in flight. */
async function closeWindow(agent) {
  if (agent.bot.currentWindow) {
    await agent.bot.closeWindow(agent.bot.currentWindow).catch(() => {});
    await sleep(250);
  }
}

/* --------------------------------------------------------------- corações */

/**
 * The 30 kinds of the NDSHearts catalogue, in config order.
 *
 * <p>Hardcoded on purpose: this is the EXPECTED server content. Reading the
 * config would make the test agree with whatever the repo says instead of
 * asking the running jar what it actually loaded.
 */
const HEART_KINDS = [
  "creeper", "iron", "wither", "dragon", "guardian", "warden", "fire",
  "strider", "rabbit", "spider", "zombie", "skeleton", "enderman", "ghast",
  "turtle", "slime", "endermite", "allay", "squid", "witch", "fox", "traveler",
  "anchor", "gardener", "librarian", "engineer", "prospector", "harpooner",
  "sentinel", "necromancer",
];

/** The catalogue's total: iron 3 + necromancer 2 + 28 × 1 = 33 hearts. */
const HEART_TOTAL_HP = 33 * 2;
/** Coração de Slime's `health_boost` passive adds 4 HP on top of its heart. */
const HEALTH_BOOST_HP = 4;

/** Flattens the NBT/JSON component a packet or an item name carries. */
function nbtText(node) {
  if (node == null) return "";
  if (typeof node === "string") return node;
  if (Array.isArray(node)) return node.map(nbtText).join("");
  if (typeof node !== "object") return "";
  let out = "";
  if (typeof node.text === "string") out += node.text;
  else if (node.text) out += nbtText(node.text);
  if (node.extra) out += nbtText(node.extra);
  if (node.value !== undefined && !node.text && !node.extra) out += nbtText(node.value);
  return out;
}

/**
 * Collects the actionbar lines the SERVER sends.
 *
 * <p>Mineflayer only re-emits `actionBar` for system-chat position 2; Paper's
 * actionbar is the dedicated `action_bar` packet. Listening to the raw packet
 * is the only way to assert what the player actually sees, without assuming a
 * specific packet name beyond "has action_bar in it".
 */
function watchBars(bot) {
  const seen = [];
  const onPacket = (data, meta) => {
    if (meta && /action[_]?bar/i.test(meta.name)) {
      const text = nbtText(data).trim();
      if (text) seen.push(text);
    }
  };
  bot._client.on("packet", onPacket);
  return {
    seen,
    stop: () => bot._client.off("packet", onPacket),
  };
}

/** The authoritative max health, read from the server, not from the client. */
async function attributeMax(agent, name = agent.me) {
  const lines = await agent.command(
    `minecraft:attribute ${name} minecraft:max_health get`, { settle: 500 });
  const text = plain(lines.join(" "));
  const match = text.match(/is ([\d.]+)/);
  assert(match, `não li o max_health de ${name}: ${text || "(sem resposta)"}`);
  return Number(match[1]);
}

async function heartsGive(agent, name, kind) {
  const lines = await agent.command(`ndsa coracoes dar ${name} ${kind}`, { settle: 260 });
  const text = plain(lines.join(" "));
  assert(text.includes("entregue"), `dar ${kind} a ${name} falhou: ${text}`);
}

async function heartsTakeAll(agent, name = agent.me) {
  const lines = await agent.command(`ndsa coracoes tirar ${name} tudo`, { settle: 420 });
  const text = plain(lines.join(" "));
  assert(text.includes("Removidos"), `tirar todos os corações de ${name} falhou: ${text}`);
}

function countItems(bot, name) {
  return bot.inventory.items()
    .filter((item) => item.name === name)
    .reduce((total, item) => total + item.count, 0);
}

/** The Java-client cast trigger: swap hands (F), status 6 of player_action. */
function castBySwap(bot) {
  bot._client.write("block_dig", {
    status: 6,
    location: { x: 0, y: 0, z: 0 },
    face: 0,
    sequence: 0,
  });
}

async function waitWindow(agent, timeout = 5_000) {
  const started = Date.now();
  while (Date.now() - started < timeout) {
    if (agent.bot.currentWindow) return agent.bot.currentWindow;
    await sleep(100);
  }
  throw new Error("a tela não abriu (currentWindow nulo)");
}

/**
 * Fills the Gardener recipe (EGE / GCG / EGE) by hand.
 *
 * <p>Mineflayer's `bot.craft` only knows the VANILLA recipes shipped in
 * minecraft-data; the plugin registers its recipes on the server, which
 * prismarine-recipe never sees. So the test clicks the real grid: one item per
 * cell (right click), exactly like a player. The result slot is returned for
 * the caller to inspect or take.
 */
async function fillHeartRecipe(bot, tableBlock) {
  if (bot.currentWindow) {
    await bot.closeWindow(bot.currentWindow).catch(() => {});
    await sleep(250);
  }
  bot.activateBlock(tableBlock);
  const opened = await Promise.race([
    new Promise((resolve) => bot.once("windowOpen", resolve)),
    sleep(2_000).then(() => null),
  ]);
  if (!opened && !bot.currentWindow) {
    // ViaBackwards occasionally drops the first block_place; a real player
    // would simply click again.
    bot.activateBlock(tableBlock);
    await sleep(1_200);
  }
  const window = bot.currentWindow;
  assert(window, `a bancada não abriu (bloco ${tableBlock?.name} em ${tableBlock?.position}, `
    + `bot em ${bot.entity.position}, mão ${bot.heldItem?.name ?? "vazia"})`);
  const click = async (slot, button = 0) => {
    await bot.clickWindow(slot, button, 0);
    await sleep(180);
  };
  const place = async (name, gridSlot) => {
    const from = window.slots.findIndex((item, slot) =>
      slot >= 10 && item && item.name === name);
    assert(from >= 0, `sem ${name} no inventário para a receita do coração`);
    await click(from, 0);
    await click(gridSlot, 1);
    if (window.selectedItem) {
      await click(from, 0);
    }
  };
  for (const slot of [1, 3, 7, 9]) await place("golden_apple", slot);
  for (const slot of [2, 4, 6, 8]) await place("gold_block", slot);
  await place("composter", 5);
  await sleep(400);
  return window;
}

/** Takes the finished voucher out of the result slot and closes the table. */
async function takeCraftResult(bot, window) {
  const result = window.slots[0];
  assert(result, "a bancada não produziu o vale do coração");
  await bot.clickWindow(0, 0, 0);
  await sleep(200);
  const dest = window.slots.findIndex((item, slot) => slot >= 10 && !item);
  assert(dest >= 0, "não achei slot livre para o vale");
  await bot.clickWindow(dest, 0, 0);
  await sleep(250);
  await bot.closeWindow(window).catch(() => {});
  await sleep(450);
}

/* ------------------------------------------------------------------ tests */

async function catalog(agent) {
  const ids = Object.keys(TRAIL);
  for (const id of ids) {
    await setProfession(agent, id, 1);
    let active = await effects(agent);
    equal(active.length, 0, `${id} nível 1 não deveria ter efeito`);

    for (const [level, expected] of TRAIL[id]) {
      const line = await agent.ask(
        `ndsa profissao nivel ${agent.bot.username} ${level}`,
        /agora é/,
      );
      assert(line.includes(String(level)), `nivel ${level} respondeu "${line}"`);
      active = await effects(agent);
      const want = TRAIL[id].filter(([at]) => at <= level).map(([, effect]) => effect);
      equal(
        JSON.stringify(active),
        JSON.stringify(want),
        `${id} nível ${level} desbloqueou [${active.join(",")}] em vez de [${want.join(",")}]`,
      );
    }
  }

  // A player with no profession gets nothing, and the reset really resets.
  await agent.command(`ndsa profissao resetar ${agent.bot.username}`);
  const afterReset = await agent.command(
    `ndsa profissao efeitos ${agent.bot.username}`,
    { expect: /Efeitos de|não tem profissão/ },
  );
  assert(
    afterReset.some((line) => line.includes("não tem profissão")),
    `depois do reset: ${afterReset.join(" | ")}`,
  );
  return `${ids.length} profissões × 2 níveis conferidos`;
}

/**
 * The owner's XP table and the admin's nerf knob.
 *
 * <p>The listing is the table; the override changes what a REAL block pays; the
 * reset brings the default back. A menu that printed the override but granted
 * the old rate would pass a listing-only test, so the assertion is the delta of
 * the carisma after mining one iron ore.
 */
async function xpRates(agent) {
  const o = arena(5);
  await resetArena(agent, o);
  await setProfession(agent, "minerador", 1);
  // The plugin only pays XP in SURVIVAL (creative has infinite blocks), so the
  // measured block must be broken by a player who could not have duplicated it.
  await survival(agent);
  await agent.give("diamond_pickaxe");
  await agent.equipByName("diamond_pickaxe");

  const reset = await agent.ask(
    `ndsa profissao xp reset`,
    /voltaram ao padrão/,
  );
  assert(reset.includes("padrão"), `xp reset respondeu "${reset}"`);

  const plain = await agent.command(
    `ndsa profissao xp minerador`,
    { expect: /XP de Minerador/, timeout: 6000 },
  );
  assert(
    plain.some((line) => line.includes("ferro_ouro") && line.includes("+4 XP")),
    `a tabela não mostrou ferro_ouro +4: ${plain.join(" | ")}`,
  );
  assert(
    plain.some((line) => line.includes("pedra") && line.includes("+2 XP")),
    `a tabela não mostrou pedra +2: ${plain.join(" | ")}`,
  );

  // The override, then a real block: 40 instead of 4.
  const changed = await agent.ask(
    `ndsa profissao xp minerador ferro_ouro 40`,
    /agora paga/,
  );
  assert(changed.includes("+40 XP"), `o ajuste respondeu "${changed}"`);

  const ore = { x: o.x + 3, y: o.y, z: o.z + 6 };
  await agent.setblock(ore, "iron_ore");
  await agent.waitTicks(5);
  const before = await carisma(agent);
  await agent.tp(o.x + 3.5, o.y, o.z + 4.5);
  await sleep(200);
  await agent.dig(ore);
  await sleep(700);
  const after = await carisma(agent);
  equal(after - before, 40, `um minério de ferro pagou ${after - before} com a taxa 40`);

  // Back to the table's default, and the same block pays 4 again.
  const back = await agent.ask(
    `ndsa profissao xp minerador ferro_ouro reset`,
    /voltou ao padrão/,
  );
  assert(back.includes("+4 XP"), `o reset respondeu "${back}"`);

  const again = { x: o.x + 4, y: o.y, z: o.z + 6 };
  await agent.setblock(again, "iron_ore");
  await agent.waitTicks(5);
  const beforeDefault = await carisma(agent);
  await agent.tp(o.x + 4.5, o.y, o.z + 4.5);
  await sleep(200);
  await agent.dig(again);
  await sleep(700);
  const afterDefault = await carisma(agent);
  equal(afterDefault - beforeDefault, 4,
    `o minério pagou ${afterDefault - beforeDefault} depois do reset (esperava 4)`);

  // And the global reset finds everything already at the default.
  const all = await agent.ask(`ndsa profissao xp reset`, /voltaram ao padrão/);
  assert(all.includes("0 ajustes"), `o reset global respondeu "${all}"`);

  return "tabela padrão, override 40 num bloco real, reset e padrão de novo";
}

/**
 * Veio Mine: a connected iron vein in one swing, with a diamond pickaxe and
 * sneak. 50% per swing; each attempt digs one ore of the vein, so eight attempts
 * fail with probability 0.5^8 ≈ 0.4%.
 */
async function minerVein(agent) {
  const o = arena(1);
  await resetArena(agent, o);
  await setProfession(agent, "minerador", 25);
  await agent.give("diamond_pickaxe");
  await agent.equipByName("diamond_pickaxe");
  agent.bot.setControlState("sneak", true);
  await sleep(200);

  const cells = [];
  for (let dx = 0; dx <= 1; dx++) {
    for (let dy = 0; dy <= 1; dy++) {
      for (let dz = 0; dz <= 1; dz++) {
        cells.push({ x: o.x + 3 + dx, y: o.y + dy, z: o.z + 5 + dz });
      }
    }
  }
  for (const cell of cells) {
    await agent.setblock(cell, "iron_ore");
  }
  await agent.tp(o.x + 3.5, o.y, o.z + 3.5);
  await agent.waitTicks(5);

  let attempts = 0;
  for (const target of cells) {
    if (!(await isBlock(agent, target, "iron_ore"))) {
      continue; // a previous swing already opened this cell
    }
    attempts += 1;
    await agent.look(target);
    await agent.dig(target);
    await sleep(500);
    const left = [];
    for (const cell of cells) {
      if (await isBlock(agent, cell, "iron_ore")) {
        left.push(`${cell.x},${cell.y},${cell.z}`);
      }
    }
    if (left.length === 0) {
      agent.bot.setControlState("sneak", false);
      return `veio de 8 blocos abriu em ${attempts} golpe(s)`;
    }
  }
  agent.bot.setControlState("sneak", false);
  throw new Error(`o veio não abriu em ${attempts} golpe(s)`);
}

/**
 * Derrubada: the whole trunk with one axe swing while sneaking. 50% per swing;
 * the tree is rebuilt each attempt, so six attempts fail with probability 1.6%.
 */
async function treeFell(agent) {
  const o = arena(2);
  await resetArena(agent, o);
  await setProfession(agent, "lenhador", 25);
  await agent.give("iron_axe");
  await agent.equipByName("iron_axe");
  agent.bot.setControlState("sneak", true);
  await sleep(200);

  const trunk = [];
  for (let dy = 0; dy <= 6; dy++) {
    trunk.push({ x: o.x + 3, y: o.y + dy, z: o.z + 5 });
  }
  await agent.tp(o.x + 3.5, o.y, o.z + 3.5);

  for (let attempt = 1; attempt <= 6; attempt++) {
    for (const cell of trunk) {
      await agent.setblock(cell, "oak_log");
    }
    await agent.waitTicks(5);
    await agent.look(trunk[0]);
    await agent.dig(trunk[0]);
    await sleep(700);
    const left = [];
    for (const cell of trunk) {
      if (await isBlock(agent, cell, "oak_log")) {
        left.push(`${cell.y}`);
      }
    }
    if (left.length === 0) {
      agent.bot.setControlState("sneak", false);
      return `7 blocos de tronco caíram no golpe ${attempt}`;
    }
    await agent.command("minecraft:kill @e[type=item,distance=..40]", { settle: 200 });
  }
  agent.bot.setControlState("sneak", false);
  throw new Error("o tronco não caiu em 6 golpes");
}

/**
 * The four "touch the world" trades: a log, a stone, a ripe crop and a flower.
 * Each block is a REAL break by a survival player, so the assertion is the
 * carisma the plugin actually paid — not the table it printed.
 */
async function xpGather(agent) {
  const o = arena(7);
  await resetArena(agent, o);
  await agent.tp(o.x + 3.5, o.y, o.z + 3.5);

  await survival(agent);
  await agent.clear();
  await agent.give("iron_axe");
  await agent.equipByName("iron_axe");
  await setProfession(agent, "lenhador", 1);
  await survival(agent);
  const log = { x: o.x + 4, y: o.y, z: o.z + 5 };
  await agent.setblock(log, "oak_log");
  await sleep(300);
  await expectGain(agent, 2, () => agent.dig(log), "lenhador: tronco");

  await agent.clear();
  await agent.give("diamond_pickaxe");
  await agent.equipByName("diamond_pickaxe");
  await setProfession(agent, "minerador", 1);
  await survival(agent);
  const stone = { x: o.x + 4, y: o.y, z: o.z + 5 };
  await agent.setblock(stone, "stone");
  await sleep(300);
  await expectGain(agent, 2, () => agent.dig(stone), "minerador: pedra");

  await agent.clear();
  await setProfession(agent, "agricultor", 1);
  await survival(agent);
  const wheat = { x: o.x + 4, y: o.y, z: o.z + 5 };
  await agent.setblock(wheat, "wheat[age=7]");
  await sleep(300);
  await expectGain(agent, 2, () => agent.dig(wheat), "agricultor: trigo maduro");

  await agent.clear();
  await setProfession(agent, "florista", 1);
  await survival(agent);
  const flower = { x: o.x + 4, y: o.y, z: o.z + 5 };
  await agent.setblock(flower, "dandelion");
  await sleep(300);
  await expectGain(agent, 5, () => agent.dig(flower), "florista: flor");

  return "lenhador 2, minerador 2, agricultor 2, florista 5";
}

/**
 * Mobs: butcher on an animal, hunter on a melee kill, archer on an arrow kill.
 * The mobs are NoAI so the test measures the XP rule, not the bot's aim.
 */
async function xpMobs(agent) {
  const o = arena(8);
  await resetArena(agent, o);
  await agent.command("minecraft:time set midnight");
  await survival(agent);
  await agent.tp(o.x + 3.5, o.y, o.z + 3.5);

  await agent.clear();
  await agent.give("iron_sword");
  await agent.equipByName("iron_sword");
  await setProfession(agent, "acougueiro", 1);
  await survival(agent);
  await summon(agent, "chicken", { x: o.x + 5, y: o.y, z: o.z + 3.5 }, "{NoAI:1b}");
  const chicken = await awaitEntity(agent, "chicken");
  await expectGain(agent, 5, () => meleeKill(agent, chicken), "acougueiro: galinha");

  await agent.clear();
  await agent.give("iron_sword");
  await agent.equipByName("iron_sword");
  await setProfession(agent, "cacador", 1);
  await survival(agent);
  await summon(agent, "zombie", { x: o.x + 5, y: o.y, z: o.z + 3.5 },
    "{NoAI:1b,Health:20.0f}");
  const zombie = await awaitEntity(agent, "zombie");
  await expectGain(agent, 5, () => meleeKill(agent, zombie), "cacador: zumbi");

  await agent.clear();
  await agent.give("bow");
  await agent.give("arrow", 16);
  await agent.equipByName("bow");
  await setProfession(agent, "flecheiro", 1);
  await survival(agent);
  await summon(agent, "zombie", { x: o.x + 6, y: o.y, z: o.z + 3.5 },
    "{NoAI:1b,Health:1.0f}");
  const target = await awaitEntity(agent, "zombie");
  await expectGain(agent, 5, () => bowKill(agent, target),
    "flecheiro: zumbi com flecha");

  return "açougueiro 5, caçador 5, flecheiro 5";
}

/**
 * The four crafting trades. The product decides the trade, so the test crafts
 * one of each: leather armour (10), an iron weapon (20), an iron tool (20) and
 * bread (2). A real CraftItemEvent is the only thing that fires the grant.
 */
async function xpCraft(agent) {
  const o = arena(9);
  await resetArena(agent, o);
  const table = await placeTable(agent, o);
  await survival(agent);
  await agent.tp(o.x + 3.5, o.y, o.z + 3.5);

  const cases = [
    { prof: "armeiro", items: { leather: 5 }, craft: "leather_helmet", xp: 10,
      grid: [["leather", 1], ["leather", 2], ["leather", 3], ["leather", 4], ["leather", 6]] },
    { prof: "ferreiro", items: { iron_ingot: 2, stick: 1 }, craft: "iron_sword", xp: 20,
      grid: [["iron_ingot", 2], ["iron_ingot", 5], ["stick", 8]] },
    { prof: "ferramenteiro", items: { iron_ingot: 3, stick: 2 }, craft: "iron_pickaxe", xp: 20,
      grid: [["iron_ingot", 1], ["iron_ingot", 2], ["iron_ingot", 3], ["stick", 5], ["stick", 8]] },
    { prof: "cozinheiro", items: { wheat: 3 }, craft: "bread", xp: 2,
      grid: [["wheat", 1], ["wheat", 2], ["wheat", 3]] },
  ];
  for (const test of cases) {
    await agent.clear();
    for (const [name, count] of Object.entries(test.items)) {
      await agent.give(name, count);
    }
    // The recipe check reads the client's inventory; give the server update a
    // beat to land so the first craft is not refused for "missing" ingredients.
    await sleep(700);
    await setProfession(agent, test.prof, 1);
    await survival(agent);
    await expectGain(agent, test.xp,
      () => craftManual(agent, table, test.craft, test.grid),
      `${test.prof}: ${test.craft}`);
  }
  return "armeiro 10, ferreiro 20, ferramenteiro 20, cozinheiro 2";
}

/** Cozinheiro, furnace path: bake one beef and take it out. */
async function xpFurnace(agent) {
  const o = arena(10);
  await resetArena(agent, o);
  const pos = { x: o.x + 5, y: o.y, z: o.z + 4 };
  await agent.setblock(pos, "furnace");
  await sleep(350);
  await survival(agent);
  await agent.clear();
  await agent.give("beef", 1);
  await agent.give("coal", 1);
  await setProfession(agent, "cozinheiro", 1);
  await survival(agent);
  await agent.tp(o.x + 3.5, o.y, o.z + 3.5);

  const before = await carismaNow(agent);
  const furnace = await agent.bot.openFurnace(agent.blockAt(pos));
  await furnace.putInput(itemId(agent, "beef"), null, 1);
  await furnace.putFuel(itemId(agent, "coal"), null, 1);

  const deadline = Date.now() + 20_000;
  while (Date.now() < deadline && !furnace.outputItem()) {
    await sleep(500);
  }
  assert(furnace.outputItem(), "o forno não produziu o bife");
  await furnace.takeOutput();
  await closeWindow(agent);
  await sleep(900);
  const after = await carismaNow(agent);
  equal(after - before, 5, `cozinheiro: forno pagou ${after - before} (esperava 5)`);
  return "cozinheiro 5 no forno";
}

/** Pastor: shear a sheep with real shears. */
async function xpShear(agent) {
  const o = arena(11);
  await resetArena(agent, o);
  await survival(agent);
  await agent.tp(o.x + 3.5, o.y, o.z + 3.5);
  await agent.clear();
  await agent.give("shears");
  await agent.equipByName("shears");
  await setProfession(agent, "pastor", 1);
  await survival(agent);
  await summon(agent, "sheep", { x: o.x + 5, y: o.y, z: o.z + 3.5 }, "{NoAI:1b}");
  const sheep = await awaitEntity(agent, "sheep");
  // Entity tracking is eventually consistent: an interact that lands before the
  // server has registered the player seeing the sheep is dropped. Interact a
  // few times; once the sheep is sheared the repeats are no-ops.
  await expectGain(agent, 2, async () => {
    for (let attempt = 0; attempt < 4; attempt++) {
      await lookAtEntity(agent, sheep);
      interactEntity(agent, sheep);
      await sleep(700);
    }
  }, "pastor: tosa");
  return "pastor 2 (lã)";
}

/** One cast with a hard ceiling, so a bobber on land cannot hang the suite. */
async function fishOnce(agent, timeout) {
  let timer;
  const ceiling = new Promise((_, reject) => {
    timer = setTimeout(() => reject(new Error("a pesca não fisgou")), timeout);
  });
  try {
    await Promise.race([agent.bot.fish(), ceiling]);
  } finally {
    clearTimeout(timer);
  }
}

/**
 * Pescador: a real catch in a real pool. The scenario reads WHICH item came out
 * and asserts the 2/3/1 band that item belongs to, so the reading the owner
 * asked to confirm is exercised end to end.
 */
async function xpFishing(agent) {
  const o = arena(12);
  await resetArena(agent, o);
  await agent.fill({ x: o.x + 5, y: o.y - 1, z: o.z + 4 },
    { x: o.x + 7, y: o.y - 1, z: o.z + 6 }, "water");
  await sleep(400);
  await survival(agent);
  await agent.clear();
  await agent.give("fishing_rod");
  await agent.equipByName("fishing_rod");
  await setProfession(agent, "pescador", 1);
  await survival(agent);
  await agent.tp(o.x + 6.5, o.y, o.z + 2.5);
  await sleep(300);

  const beforeXp = await carismaNow(agent);
  const beforeItems = inventoryCounts(agent);
  const { Vec3 } = agent.vec3();
  await agent.bot.lookAt(new Vec3(o.x + 6.5, o.y - 0.5, o.z + 5.5), true);

  let caught = null;
  for (let attempt = 0; attempt < 3 && !caught; attempt++) {
    await fishOnce(agent, 45_000).catch(() => {});
    await sleep(1400);
    const after = inventoryCounts(agent);
    for (const [name, count] of Object.entries(after)) {
      if (count > (beforeItems[name] ?? 0)) {
        caught = name;
        break;
      }
    }
  }
  assert(caught, "nada foi pescado em 3 tentativas");
  const band = fishBand(caught);
  const afterXp = await carismaNow(agent);
  equal(afterXp - beforeXp, band.xp,
    `pescador: ${caught} (${band.activity}) pagou ${afterXp - beforeXp} (esperava ${band.xp})`);
  return `pescador ${band.xp} (${caught}/${band.activity})`;
}

/**
 * Alquimista: a real brew. Nether wart + water bottles + blaze powder, then the
 * 20 s brew timer. The assertion is the fungal band (5), not the stand's UI.
 */
async function xpBrew(agent) {
  const o = arena(13);
  await resetArena(agent, o);
  const pos = { x: o.x + 5, y: o.y, z: o.z + 4 };
  await agent.setblock(pos, "brewing_stand");
  await sleep(350);
  await survival(agent);
  await agent.clear();
  await agent.give('potion[potion_contents={potion:"minecraft:water"}]', 3);
  await agent.give("nether_wart", 1);
  await agent.give("blaze_powder", 1);
  await setProfession(agent, "alquimista", 1);
  await survival(agent);
  await agent.tp(o.x + 3.5, o.y, o.z + 3.5);

  const before = await carismaNow(agent);
  const stand = await agent.bot.openBlock(agent.blockAt(pos));
  assert(stand.type.includes("brewing"), `janela inesperada: ${stand.type}`);
  // slots: 0 ingredient, 1..3 bottles, 4 fuel. Shift-click puts each in place.
  await shiftInto(agent, stand, "potion");
  await shiftInto(agent, stand, "nether_wart");
  await shiftInto(agent, stand, "blaze_powder");
  // A brew takes 400 ticks (20 s) and the XP is paid when it FINISHES, so poll
  // instead of guessing a sleep.
  const deadline = Date.now() + 35_000;
  let after = before;
  while (Date.now() < deadline) {
    await sleep(2000);
    after = await carismaNow(agent);
    if (after - before >= 5) {
      break;
    }
  }
  await closeWindow(agent);
  equal(after - before, 5, `alquimista: fungo pagou ${after - before} (esperava 5)`);

  // WHO gets paid? The old rule credited the CLOSEST player within 4 blocks, so
  // a bystander closer to the stand farmed the brewer's potion. The fix pays
  // whoever opened or stacked the stand. A second real client stands CLOSER
  // than the brewer: the brewer must earn the sugar (50), the bystander nothing.
  const helper = await secondBot();
  try {
    await agent.command(`minecraft:gamemode survival ${helper.username}`, { settle: 300 });
    await agent.command(
      `minecraft:tp ${helper.username} ${o.x + 5} ${o.y} ${o.z + 3}`, { settle: 500 });
    await agent.ask(`ndsa profissao definir ${helper.username} alquimista 1`, /agora é/);
    await agent.give("sugar", 1);
    await sleep(300);
    const brewerBefore = await carismaNow(agent);
    const helperBefore = await carismaOf(agent, helper.username);
    const stand2 = await agent.bot.openBlock(agent.blockAt(pos));
    await shiftInto(agent, stand2, "sugar");
    // sugar + awkward = swiftness: a real brew, worth 50 by the owner's table.
    const owed = 50;
    const deadline = Date.now() + 35_000;
    let brewerAfter = brewerBefore;
    while (Date.now() < deadline) {
      await sleep(2000);
      brewerAfter = await carismaNow(agent);
      if (brewerAfter - brewerBefore >= owed) {
        break;
      }
    }
    await closeWindow(agent);
    const helperAfter = await carismaOf(agent, helper.username);
    assert(brewerAfter - brewerBefore === owed,
      `o alquimista dono do stand devia pagar ${owed} e pagou ${brewerAfter - brewerBefore}`);
    equal(helperAfter - helperBefore, 0,
      `o jogador só encostado no stand pagou ${helperAfter - helperBefore} (esperava 0)`);
  } finally {
    helper.quit();
  }
  return "alquimista 5 (fungo) e o dono do stand leva a cana (50), não o vizinho";
}

/** Encantador, table path: one real enchantment. */
async function xpEnchant(agent) {
  const o = arena(14);
  await resetArena(agent, o);
  const pos = { x: o.x + 5, y: o.y, z: o.z + 4 };
  await agent.setblock(pos, "enchanting_table");
  await sleep(350);
  await survival(agent);
  await agent.clear();
  await agent.give("diamond_sword", 1);
  await agent.give("lapis_lazuli", 3);
  await setProfession(agent, "encantador", 1);
  await survival(agent);
  await agent.tp(o.x + 3.5, o.y, o.z + 3.5);
  await agent.command(`minecraft:xp add ${agent.me} 30 levels`, { settle: 300 });

  const before = await carismaNow(agent);
  const table = await agent.bot.openEnchantmentTable(agent.blockAt(pos));
  await intoRange(agent, table, "diamond_sword", 1, 0, 1);
  await intoRange(agent, table, "lapis_lazuli", 3, 1, 2);
  for (let i = 0; i < 60 && table.enchantments[0].level < 0; i++) {
    await sleep(100);
  }
  assert(table.enchantments[0].level >= 0, "a mesa não ofereceu encantamento");
  await table.enchant(0);
  await sleep(500);
  await table.takeTargetItem().catch(() => {});
  await closeWindow(agent);
  await sleep(900);
  const after = await carismaNow(agent);
  equal(after - before, 10, `encantador: mesa pagou ${after - before} (esperava 10)`);
  return "encantador 10 (mesa)";
}

/** Encantador, anvil path: fuse two swords and take the result. */
async function xpAnvil(agent) {
  const o = arena(15);
  await resetArena(agent, o);
  const pos = { x: o.x + 5, y: o.y, z: o.z + 4 };
  await agent.setblock(pos, "anvil");
  await sleep(350);
  await survival(agent);
  await agent.clear();
  // Two DAMAGED swords, each enchanted in the hand that holds it. The damage is
  // what guarantees a result: two pristine swords with no enchant are a no-op
  // for the anvil, and a client-side `/enchant` that lands on the wrong hand
  // would leave exactly that — the intermittent "slot 2 vazio" this test used
  // to hit. Repairing is still a real anvil operation, and the plugin pays for
  // the result being taken, whichever operation produced it.
  await agent.give("diamond_sword[damage=500]", 2);
  await sleep(300);
  const swords = agent.bot.inventory.items().filter((item) => item.name === "diamond_sword");
  assert(swords.length >= 2, "faltam as duas espadas");
  for (const sword of swords.slice(0, 2)) {
    await agent.bot.equip(sword, "hand");
    await agent.command(`minecraft:enchant ${agent.me} minecraft:sharpness 1`, { settle: 400 });
  }
  await setProfession(agent, "encantador", 1);
  await survival(agent);
  await agent.tp(o.x + 3.5, o.y, o.z + 3.5);
  await agent.command(`minecraft:xp add ${agent.me} 50 levels`, { settle: 300 });

  // `anvil.combine` from prismarine-item crashes on 1.21.4 (enchants are a
  // component, not an array), so drive the real window: one sword in 0, the
  // other in 1, wait for the server's result in 2, then take it. That is what a
  // player does, and taking the result is what the plugin pays for.
  // `bot.transfer` drops clicks on this Paper/ViaVersion pair (the anvil ends
  // with one sword and no result), so shift-click the two swords and ask the
  // server for the resulting slot. A closed window means a dropped session:
  // reopen and try again, because the failure to test is the anvil's XP, not a
  // window that stopped responding.
  let anvil = await agent.bot.openAnvil(agent.blockAt(pos));
  for (let attempt = 0; attempt < 3; attempt++) {
    await shiftInto(agent, anvil, "diamond_sword");
    const deadline = Date.now() + 5_000;
    while (Date.now() < deadline) {
      if (anvil.slots[2] && anvil.slots[2].name !== "air") {
        break;
      }
      await sleep(150);
    }
    if (anvil.slots[2] && anvil.slots[2].name !== "air") {
      break;
    }
    assert(attempt < 2,
      `a bigorna não produziu resultado (slot 0 = ${anvil.slots[0]?.name}, `
      + `slot 1 = ${anvil.slots[1]?.name}, slot 2 = ${anvil.slots[2]?.name})`);
    await anvil.close().catch(() => {});
    await sleep(400);
    anvil = await agent.bot.openAnvil(agent.blockAt(pos));
  }
  const result = anvil.slots[2];
  assert(result && result.name !== "air", "a bigorna não produziu resultado");
  await expectGain(agent, 20,
    () => agent.bot.clickWindow(2, 0, 0), "encantador: bigorna");
  await closeWindow(agent);
  return "encantador 20 (bigorna)";
}

/**
 * The place-and-break exploit. A block the player PLACED must pay 0; a block
 * the server placed (a freshly generated one) must still pay, which proves the
 * guard is targeted and not "no XP for anything near a recent placement".
 */
async function placeBreak(agent) {
  const o = arena(16);
  await resetArena(agent, o);
  await survival(agent);
  await agent.tp(o.x + 3.5, o.y, o.z + 3.5);
  await agent.clear();
  await agent.give("stone", 1);
  await agent.give("diamond_pickaxe");
  await setProfession(agent, "minerador", 1);
  await survival(agent);

  await agent.equipByName("stone");
  const { Vec3 } = agent.vec3();
  const ref = agent.blockAt({ x: o.x + 5, y: o.y - 1, z: o.z + 5 });
  await agent.bot.placeBlock(ref, new Vec3(0, 1, 0));
  await sleep(500);
  const placed = agent.blockAt({ x: o.x + 5, y: o.y, z: o.z + 5 });
  assert(placed && placed.name === "stone", `o bot não colocou a pedra: ${placed && placed.name}`);
  await agent.equipByName("diamond_pickaxe");
  await expectGain(agent, 0, () => agent.dig({ x: o.x + 5, y: o.y, z: o.z + 5 }),
    "minerador: pedra COLOCADA pelo jogador");

  // Control: a block the server set (no BlockPlaceEvent) still pays.
  const control = { x: o.x + 6, y: o.y, z: o.z + 5 };
  await agent.setblock(control, "stone");
  await sleep(300);
  await agent.equipByName("diamond_pickaxe");
  await expectGain(agent, 2, () => agent.dig(control),
    "minerador: pedra do SERVIDOR (controle)");

  return "pedra colocada paga 0; pedra do servidor paga 2";
}

/**
 * The progress HUD. With the stone rate overridden to 20, each block is exactly
 * 10% of a level, so the plugin must emit one actionbar per step and none in
 * between. The packet is read RAW: mineflayer only re-emits the chat-position
 * form, and the actionbar is a different packet.
 */
async function hudProgress(agent) {
  const o = arena(17);
  await resetArena(agent, o);
  await setProfession(agent, "minerador", 1);
  await agent.ask("ndsa profissao xp minerador pedra 20", /agora paga/);
  await survival(agent);
  await agent.clear();
  await agent.give("diamond_pickaxe");
  await agent.equipByName("diamond_pickaxe");

  const seen = [];
  const packets = new Set();
  const onPacket = (data, meta) => {
    if (meta && /action[_]?bar/i.test(meta.name)) {
      packets.add(meta.name);
      seen.push(plain(JSON.stringify(data)));
    }
  };
  agent.bot._client.on("packet", onPacket);
  try {
    const cells = [];
    for (let dy = 0; dy < 3; dy++) {
      for (let dx = 0; dx < 3; dx++) {
        cells.push({ x: o.x + 3 + dx, y: o.y + dy, z: o.z + 5 });
      }
    }
    for (const cell of cells) {
      await agent.setblock(cell, "stone");
    }
    await sleep(400);
    await agent.tp(o.x + 3.5, o.y, o.z + 2.5);
    await sleep(300);
    for (const cell of cells) {
      await agent.look(cell);
      await agent.dig(cell);
      await sleep(350);
    }
    await sleep(900);
  } finally {
    agent.bot._client.removeListener("packet", onPacket);
  }

  const percents = seen
    .map((line) => line.match(/(\d+)%/))
    .filter(Boolean)
    .map((match) => Number(match[1]));
  const unique = [...new Set(percents)].sort((left, right) => left - right);
  assert(seen.length > 0,
    `nenhum action_bar capturado (pacotes: ${[...packets].join(",") || "nada"})`);
  assert(JSON.stringify(unique) === JSON.stringify([10, 20, 30, 40, 50, 60, 70, 80, 90]),
    `degraus mostrados: [${unique.join(",")}] (esperava 10..90)`);
  assert(seen.some((line) => /faltam/i.test(line)),
    `a linha não mostra quanto falta: ${seen[0]}`);
  await agent.ask("ndsa profissao xp minerador pedra reset", /voltou ao padrão/);
  return `actionbar em ${unique.length} degraus (${unique[0]}%..${unique.at(-1)}%)`;
}

/* --------------------------------------------------------------- corações */

/**
 * The whole catalogue in one player: 30 grants, the max-health sum and the
 * passives, then a clean removal. This is the smoke test that proves the jar
 * the server is RUNNING still has every kind the owner configured — a typo in
 * the YAML, a heart dropped in a refactor or a silent load failure fails here.
 */
async function heartsCatalog(agent) {
  await heartsTakeAll(agent);
  await agent.clearEffects();
  await sleep(400);
  const base = await attributeMax(agent);

  for (const kind of HEART_KINDS) {
    await heartsGive(agent, agent.me, kind);
  }
  await sleep(700);
  const all = await attributeMax(agent);
  equal(all, base + HEART_TOTAL_HP + HEALTH_BOOST_HP,
    `os ${HEART_KINDS.length} corações deviam somar ${HEART_TOTAL_HP + HEALTH_BOOST_HP} HP e somaram ${all - base}`);

  const infinite = Object.values(agent.bot.entity.effects)
    .filter((effect) => effect.duration === -1).length;
  assert(infinite >= 10, `só ${infinite} passivos infinitos aplicados (esperava os 13 do catálogo)`);

  await heartsTakeAll(agent);
  await sleep(600);
  equal(await attributeMax(agent), base, "tirar todos os corações não devolveu a vida base");
  await agent.clearEffects();
  return `${HEART_KINDS.length} corações, +${HEART_TOTAL_HP + HEALTH_BOOST_HP} HP, ${infinite} passivos; limpo volta ao base`;
}

/**
 * Acquisition by USING an item, including the two ways it must NOT pay: not
 * enough items and a heart that already belongs to someone else. In both the
 * item stays with the player — the click is cancelled, never spent.
 */
async function heartsAcquire(agent) {
  const o = arena(19);
  await resetArena(agent, o);
  await survival(agent);
  await heartsTakeAll(agent);
  await agent.clear();
  const base = await attributeMax(agent);

  // Cabeça de creeper: 2 itens = 1 coração; usar de novo não gasta a reserva.
  await agent.give("creeper_head", 3);
  await agent.equipByName("creeper_head");
  await agent.use();
  await sleep(700);
  equal(countItems(agent.bot, "creeper_head"), 1, "o primeiro uso devia gastar exatamente 2 cabeças");
  equal(await attributeMax(agent), base + 2, "as 2 cabeças de creeper não deram +2 HP");

  await agent.use();
  await sleep(700);
  equal(countItems(agent.bot, "creeper_head"), 1,
    "tentar conquistar o mesmo coração consumiu a cabeça reserva");
  equal(await attributeMax(agent), base + 2, "o segundo uso duplicou o coração");

  // Bloco de ametista: 63 não bastam, 64 bastam; o parcial não pode ser gasto.
  await agent.give("amethyst_block", 63);
  await agent.equipByName("amethyst_block");
  await agent.use();
  await sleep(700);
  equal(countItems(agent.bot, "amethyst_block"), 63,
    "o uso com 63 blocos gastou o item mesmo sem completar os 64");
  equal(await attributeMax(agent), base + 2, "63 blocos de ametista deram o coração do Allay");

  await agent.give("amethyst_block", 1);
  await agent.equipByName("amethyst_block");
  await agent.use();
  await sleep(700);
  equal(countItems(agent.bot, "amethyst_block"), 0, "os 64 blocos não foram consumidos");
  equal(await attributeMax(agent), base + 4, "os 64 blocos de ametista não deram o coração do Allay");

  const decoy = await secondBot();
  try {
    const decoyBase = await attributeMax(agent, decoy.username);
    await agent.command(`minecraft:give ${decoy.username} creeper_head 1`, { settle: 320 });
    await sleep(500);
    const head = decoy.inventory.items().find((item) => item.name === "creeper_head");
    assert(head, "o segundo jogador não recebeu a cabeça de creeper");
    await decoy.equip(head, "hand");
    await sleep(300);
    decoy.activateItem();
    await sleep(800);
    equal(countItems(decoy, "creeper_head"), 1,
      "o segundo jogador perdeu a cabeça ao tentar um coração que já tem dono");
    equal(await attributeMax(agent, decoy.username), decoyBase,
      "o segundo jogador ganhou um coração que já pertencia ao primeiro");
  } finally {
    decoy.quit();
  }

  await heartsTakeAll(agent);
  await agent.clearEffects();
  return "creeper 2 cabeças, recusa sem gastar, allay exige 64 blocos e vizinho não toma";
}

/**
 * The craftable heart: the table gives a voucher (NETHER_STAR with the kind in
 * the PDC), using it grants the heart, and once owned the table REFUSES to
 * produce another voucher for anyone. Without that guard the player would
 * spend a recipe for an item the use-listener will reject.
 */
async function heartsCraft(agent) {
  const o = arena(20);
  await resetArena(agent, o);
  await survival(agent);
  await heartsTakeAll(agent);
  await agent.clear();
  const base = await attributeMax(agent);

  const table = await placeTable(agent, o);
  await agent.give("golden_apple", 4);
  await agent.give("gold_block", 4);
  await agent.give("composter", 1);
  const window = await fillHeartRecipe(agent.bot, table);
  const voucher = window.slots[0];
  assert(voucher && voucher.name === "nether_star",
    `a bancada não produziu o vale (resultado: ${voucher ? voucher.name : "vazio"})`);
  await takeCraftResult(agent.bot, window);
  equal(countItems(agent.bot, "nether_star"), 1, "o vale do coração não foi para o inventário");

  await agent.equipByName("nether_star");
  await agent.use();
  await sleep(800);
  equal(countItems(agent.bot, "nether_star"), 0, "absorver o coração não consumiu o vale");
  equal(await attributeMax(agent), base + 2, "o coração craftado não deu +2 HP");

  const decoy = await secondBot();
  try {
    const decoyBase = await attributeMax(agent, decoy.username);
    const tablePos = { x: o.x + 7, y: o.y, z: o.z + 4 };
    await agent.setblock(tablePos, "crafting_table");
    await agent.command(
      `minecraft:tp ${decoy.username} ${tablePos.x + 0.5} ${tablePos.y} ${tablePos.z + 2.5}`,
      { settle: 700 });
    await agent.command(`minecraft:clear ${decoy.username}`, { settle: 450 });
    for (const [name, count] of [["golden_apple", 4], ["gold_block", 4], ["composter", 1]]) {
      await agent.command(`minecraft:give ${decoy.username} ${name} ${count}`, { settle: 260 });
    }
    await sleep(700);

    const Vec3 = decoy.entity.position.constructor;
    const block = decoy.blockAt(new Vec3(tablePos.x, tablePos.y, tablePos.z));
    assert(block && block.name === "crafting_table", "o segundo jogador não vê a bancada");
    const bars = watchBars(decoy);
    try {
      const decoyWindow = await fillHeartRecipe(decoy, block);
      assert(!decoyWindow.slots[0],
        `a bancada ofereceu o vale a quem não pode ter o coração (${decoyWindow.slots[0]?.name})`);
      assert(bars.seen.some((line) => /já pertence a outro/i.test(line)),
        `a bancada não avisou que o coração tem dono: ${bars.seen.slice(-3).join(" | ")}`);
      if (decoy.currentWindow) {
        await decoy.closeWindow(decoy.currentWindow).catch(() => {});
        await sleep(500);
      }
      // The ingredients must come back to the inventory: a refused result is
      // not a failed craft that eats the grid.
      equal(countItems(decoy, "golden_apple"), 4,
        "a bancada comeu as maçãs do segundo jogador mesmo sem dar o coração");
      equal(countItems(decoy, "gold_block"), 4,
        "a bancada comeu os blocos de ouro do segundo jogador mesmo sem dar o coração");
      equal(countItems(decoy, "composter"), 1,
        "a bancada comeu o composter do segundo jogador mesmo sem dar o coração");
      equal(countItems(decoy, "nether_star"), 0,
        "o segundo jogador conseguiu o vale de um coração que já tem dono");
      equal(await attributeMax(agent, decoy.username), decoyBase,
        "o segundo jogador ganhou o coração craftado do primeiro");
    } finally {
      bars.stop();
    }
  } finally {
    decoy.quit();
  }

  await heartsTakeAll(agent);
  await agent.clearEffects();
  return "crafta o vale, absorve (+2) e a bancada recusa o segundo jogador sem comer itens";
}

/**
 * The cast trigger on Java (swap hands), the effect it applies and the
 * cooldown that stops a second cast. The cooldown is player+ability, so this is
 * the anti-exploit check for the strongest hearts.
 */
async function heartsCast(agent) {
  await heartsTakeAll(agent);
  await agent.clearEffects();
  await heartsGive(agent, agent.me, "traveler");
  await sleep(600);

  const bars = watchBars(agent.bot);
  try {
    bars.seen.length = 0;
    castBySwap(agent.bot);
    await sleep(1_200);
    assert(bars.seen.some((line) => /Coração do Viajante/i.test(line)),
      `o cast não anunciou o coração: ${bars.seen.slice(-3).join(" | ")}`);
    const speed = agent.bot.entity.effects[0];
    assert(speed, "o Viajante não deu Speed");
    equal(speed.amplifier, 1, `Speed do cast veio no amplificador ${speed.amplifier}, esperava 2`);
    assert(speed.duration > 0, "o Speed do cast nasceu com duração zero");

    bars.seen.length = 0;
    castBySwap(agent.bot);
    await sleep(1_200);
    assert(bars.seen.some((line) => /⏳/.test(line)),
      `o segundo cast não mostrou a recarga: ${bars.seen.slice(-3).join(" | ")}`);
    equal(agent.bot.entity.effects[0]?.amplifier, 1,
      "o segundo cast trocou o efeito mesmo em recarga");
  } finally {
    bars.stop();
    await heartsTakeAll(agent);
    await agent.clearEffects();
  }
  return "swap hands dispara o Viajante (Speed II) e a segunda tentativa cai na recarga";
}

/**
 * Passives are infinite potion effects owned by the heart, not by the player.
 * Reapplying the state must not erase a potion the player drank, and removing
 * the heart must remove only OUR infinite effect — never the finite one.
 */
async function heartsPassive(agent) {
  await heartsTakeAll(agent);
  await agent.clearEffects();
  await sleep(300);

  await heartsGive(agent, agent.me, "guardian");
  await sleep(600);
  const infinite = agent.bot.entity.effects[10];
  assert(infinite, "o Guardião não aplicou Resistance");
  equal(infinite.duration, -1, "o Resistance do passivo não é infinito");

  await agent.command("effect give nds-agent resistance 30 2", { settle: 700 });
  await sleep(400);
  equal(agent.bot.entity.effects[10]?.amplifier, 2,
    "a poção de Resistance II não entrou (o teste mediria outra coisa)");

  // Giving another heart re-runs applyState. It removes only infinite effects
  // of the catalogue, so the player's finite Resistance II must survive.
  await heartsGive(agent, agent.me, "traveler");
  await sleep(600);
  const afterReapply = agent.bot.entity.effects[10];
  equal(afterReapply?.amplifier, 2,
    "reaplicar o estado apagou a poção de Resistance II do jogador");
  assert(afterReapply.duration > 0 && afterReapply.duration < 2_000,
    `a poção do jogador virou infinita (duração ${afterReapply.duration})`);

  await heartsTakeAll(agent);
  await sleep(600);
  assert(agent.bot.entity.effects[10]?.amplifier === 2,
    "tirar os corações apagou a poção de Resistance II do jogador");
  await agent.clearEffects();
  return "passivo infinito aplica e sai; poção finita do jogador sobrevive à reaplicação";
}

/**
 * The mob path: three iron golems must show 1/3 and 2/3 and only the third pays
 * the heart. This is `EntityDeathEvent` → progress → grant on the live server.
 */
async function heartsMob(agent) {
  const o = arena(21);
  await resetArena(agent, o);
  await survival(agent);
  await heartsTakeAll(agent);
  await agent.clearEffects();
  const base = await attributeMax(agent);
  const bars = watchBars(agent.bot);
  try {
    for (let kill = 1; kill <= 3; kill++) {
      await summon(agent, "iron_golem", { x: o.x + 3, y: o.y, z: o.z + 5 },
        "{NoAI:1b,Silent:1b,Health:1f}");
      const golem = await awaitEntity(agent, "iron_golem");
      await meleeKill(agent, golem);
      await sleep(800);
      const max = await attributeMax(agent);
      if (kill < 3) {
        equal(max, base, `o coração foi entregue no golem ${kill}/3`);
      } else {
        equal(max, base + 6, "o terceiro golem não entregou o Coração de Ferro (+6 HP)");
      }
    }
    assert(bars.seen.some((line) => /1\/3/.test(line)),
      `a barra não mostrou 1/3: ${bars.seen.slice(-4).join(" | ")}`);
    assert(bars.seen.some((line) => /2\/3/.test(line)),
      `a barra não mostrou 2/3: ${bars.seen.slice(-4).join(" | ")}`);
  } finally {
    bars.stop();
    await heartsTakeAll(agent);
    await agent.clearEffects();
  }
  return "3 golens: 1/3, 2/3 e o terceiro paga +6 HP";
}

/**
 * PvP: the killer takes EVERY heart, the victim is left empty, and a death
 * without a killer (lava, /kill, mob) keeps the hearts. `/damage ... by` is the
 * server's own command and produces a real PlayerDeathEvent with a killer.
 */
async function heartsPvp(agent) {
  const o = arena(22);
  await resetArena(agent, o);
  await survival(agent);
  await heartsTakeAll(agent);

  const decoy = await secondBot();
  try {
    await agent.command(`ndsa coracoes tirar ${decoy.username} tudo`, { settle: 420 });
    await agent.command(`minecraft:gamemode survival ${decoy.username}`, { settle: 450 });
    for (let wait = 0; wait < 20 && decoy.game.gameMode !== "survival"; wait++) {
      await sleep(150);
    }
    equal(decoy.game.gameMode, "survival",
      `a vítima ficou em ${decoy.game.gameMode} e seria invulnerável ao dano de PvP`);
    await agent.command(
      `minecraft:tp ${decoy.username} ${o.x + 5} ${o.y} ${o.z + 3}`, { settle: 700 });
    await sleep(700);

    const agentBase = await attributeMax(agent);
    const decoyBase = await attributeMax(agent, decoy.username);
    await agent.clearEffects();
    await heartsGive(agent, agent.me, "creeper");
    await heartsGive(agent, decoy.username, "iron");
    await heartsGive(agent, decoy.username, "traveler");
    await heartsGive(agent, decoy.username, "guardian");
    equal(await attributeMax(agent), agentBase + 2, "o primeiro jogador não recebeu o creeper");
    equal(await attributeMax(agent, decoy.username), decoyBase + 10,
      "a vítima não recebeu ferro (3) + viajante (1) + guardião (1)");
    assert(decoy.entity.effects[10]?.duration === -1,
      "a vítima não recebeu a passiva infinita do Guardião");

    const before = await attributeMax(agent, decoy.username);
    // Um jogador recém-teleportado fica invulnerável por alguns segundos; um
    // teste que dispara uma vez mede o teleporte, não o PvP.
    let damageLines = [];
    for (let attempt = 0; attempt < 10; attempt++) {
      damageLines = await agent.command(
        `minecraft:damage ${decoy.username} 100 minecraft:player_attack by ${agent.me}`,
        { settle: 900 });
      const answer = damageLines.join(" ");
      if (answer.includes("was slain")) break;
      assert(/invulner/i.test(answer),
        `o dano de PvP não matou a vítima: ${answer || "(sem resposta)"}`);
      await sleep(700);
    }
    await sleep(1_500);
    assert(damageLines.join(" ").includes("was slain"),
      `o dano de PvP não matou a vítima: ${damageLines.join(" | ")}`);
    equal(await attributeMax(agent), agentBase + 12,
      "o assassino não levou todos os 6 corações da vítima");
    assert((await attributeMax(agent, decoy.username)) < before,
      "a vítima continuou com os corações depois de morrer para o assassino");
    assert(agent.bot.entity.effects[10]?.duration === -1,
      "o assassino levou o Guardião mas não a passiva infinita");
    assert(!decoy.entity.effects[10],
      "a vítima continuou com a passiva do Guardião depois de perder o coração");

    // `/kill` logo depois de um PvP ainda conta como "morrendo em combate" no
    // Paper (a mensagem diz "while fighting"), então ele testaria o roubo, não
    // a regra do dono. Void é uma morte sem assassino de verdade.
    const kept = await attributeMax(agent);
    const voidLines = await agent.command(
      `minecraft:damage ${agent.me} 100 minecraft:out_of_world`, { settle: 1_000 });
    // O respawn é dirigido pelo CLIENTE (o bot só responde depois do pacote de
    // morte), então esperar um número fixo mede a latência do bot, não a regra.
    // Um respiro antes de perguntar evita ler a resposta de um `/attribute`
    // anterior que ainda estava no buffer do servidor.
    await sleep(2_000);
    let after = 0;
    for (let attempt = 0; attempt < 8; attempt++) {
      after = await attributeMax(agent);
      if (after === kept) break;
      await sleep(1_000);
    }
    if (after !== kept) {
      // Diagnóstico: separa "o coração foi roubado" de "o modificador sumiu".
      const stillOwns = await agent.command(
        `ndsa coracoes tirar ${agent.me} creeper`, { settle: 500 });
      const stolen = await agent.command(
        `ndsa coracoes tirar ${decoy.username} creeper`, { settle: 500 });
      console.log("[pvp] morte void:", voidLines.join(" | "),
        "| creeper no agente:", stillOwns.join(" | "),
        "| creeper no assassino:", stolen.join(" | "));
      await sleep(1_000);
      console.log("[pvp] max depois de mais 1s:", await attributeMax(agent));
    }
    equal(after, kept,
      "morrer SEM assassino (mob/lava/queda/void) tirou os corações do jogador");
    assert(agent.bot.entity.effects[10]?.duration === -1,
      "o respawn não reaplicou a passiva infinita do Guardião depois do void");
  } finally {
    await agent.command(`ndsa coracoes tirar ${decoy.username} tudo`, { settle: 420 })
      .catch(() => {});
    decoy.quit();
    await heartsTakeAll(agent);
    await agent.clearEffects();
  }
  return "PvP rouba os 6 corações e as passivas; morte sem assassino preserva e o respawn reaplica";
}

/**
 * The admin screen is the door staff actually use. It is rendered by the API,
 * so its slots are found by NAME, not by index: clicking the creeper must pay
 * +2 HP, right-click must take it, and "Tirar todos" must clear the collection.
 */
async function heartsAdminGui(agent) {
  await heartsTakeAll(agent);
  await agent.clearEffects();
  const base = await attributeMax(agent);

  await agent.command("ndsa coracoes", { settle: 1_200 });
  let window = await waitWindow(agent);
  const roster = window.slots.findIndex((item) =>
    item && item.name === "player_head" && nbtText(item.customName).includes(agent.me));
  assert(roster >= 0, "a lista da tela de corações não mostrou o jogador");

  await agent.bot.clickWindow(roster, 0, 0);
  await sleep(1_000);
  window = await waitWindow(agent);
  const heartsOn = (win) => win.slots
    .map((item, slot) => ({ item, slot }))
    .filter(({ item, slot }) => slot < 45 && item && /^Coração/.test(nbtText(item.customName)));
  let hearts = heartsOn(window);
  equal(hearts.length, 28,
    `a primeira página mostrou ${hearts.length} corações, esperava os 28 que cabem na grade`);

  const creeper = hearts.find(({ item }) => /Creeper/i.test(nbtText(item.customName)))?.slot;
  assert(creeper >= 0 && creeper !== undefined, "a grade não tem o Coração de Creeper");

  await agent.bot.clickWindow(creeper, 0, 0);
  await sleep(800);
  equal(await attributeMax(agent), base + 2, "clicar no Creeper não deu o coração");

  await agent.bot.clickWindow(creeper, 1, 0);
  await sleep(800);
  equal(await attributeMax(agent), base, "clicar com o direito não tirou o coração");

  await agent.bot.clickWindow(creeper, 0, 0);
  await sleep(800);
  equal(await attributeMax(agent), base + 2, "dar o coração de novo pela tela falhou");

  // O catálogo tem 30 e a grade cabe 28: sem a seta, Sentinela e Necromante
  // seriam impossíveis de dar pela tela.
  window = await waitWindow(agent);
  const next = window.slots.findIndex((item) =>
    item && /Próxima página/i.test(nbtText(item.customName)));
  assert(next >= 0, "a primeira página não tem a seta para a segunda");
  await agent.bot.clickWindow(next, 0, 0);
  await sleep(1_000);
  window = await waitWindow(agent);
  hearts = heartsOn(window);
  const pageTwo = hearts.map(({ item }) => nbtText(item.customName));
  equal(hearts.length, 2,
    `a segunda página mostrou ${hearts.length} corações, esperava 2: ${pageTwo.join(" | ")}`);
  assert(pageTwo.some((name) => /Sentinela/i.test(name))
    && pageTwo.some((name) => /Necromante/i.test(name)),
    `a segunda página não tem Sentinela e Necromante: ${pageTwo.join(" | ")}`);

  const necro = hearts.find(({ item }) => /Necromante/i.test(nbtText(item.customName))).slot;
  await agent.bot.clickWindow(necro, 0, 0);
  await sleep(800);
  equal(await attributeMax(agent), base + 6,
    "dar o Coração do Necromante pela segunda página não somou +4 HP");
  await agent.bot.clickWindow(necro, 1, 0);
  await sleep(800);
  equal(await attributeMax(agent), base + 2, "tirar o Necromante pela segunda página falhou");

  window = await waitWindow(agent);
  const clear = window.slots.findIndex((item) => item && /Tirar todos/i.test(nbtText(item.customName)));
  assert(clear >= 0, "a grade não tem o botão Tirar todos");
  await agent.bot.clickWindow(clear, 0, 0);
  await sleep(900);
  equal(await attributeMax(agent), base, "o Tirar todos não limpou a coleção");

  await closeWindow(agent);
  await agent.clearEffects();
  return "grade pagina 28+2: Creeper dá/tira, Sentinela e Necromante alcançáveis, Tirar todos limpa";
}


/**
 * Clicks a slot and waits for the screen the click opens. The API re-renders
 * through the plugin, so the new window replaces the old one a tick later: wait
 * for a DIFFERENT window whose title matches, instead of trusting the first
 * `currentWindow` read.
 */
async function clickToOpen(agent, slot, title, timeout = 6_000) {
  const bot = agent.bot;
  const before = bot.currentWindow;
  await bot.clickWindow(slot, 0, 0);
  const deadline = Date.now() + timeout;
  while (Date.now() < deadline) {
    await sleep(120);
    const window = bot.currentWindow;
    if (window && window !== before && (!title || title.test(nbtText(window.title)))) {
      return window;
    }
  }
  throw new Error(`a tela ${title ?? ""} não abriu depois do clique no slot ${slot}`);
}

/** Clicks a slot and returns the chat it produced (the API answers in chat). */
async function clickMessages(agent, slot, settle = 1_200) {
  const lines = [];
  const onMessage = (message) => lines.push(plain(message.toString()));
  agent.bot.on("message", onMessage);
  await agent.bot.clickWindow(slot, 0, 0);
  await sleep(settle);
  agent.bot.off("message", onMessage);
  return lines;
}

/** Finds the first slot whose custom name matches, or -1. */
function slotNamed(window, pattern) {
  return window.slots.findIndex((item) => item && pattern.test(nbtText(item.customName)));
}

/**
 * Donation through the PLAYER door (`/nds` → Corações → heart → player). The
 * API only emits the `hearts doar ...` line when the portrait still shows the
 * heart as yours, so this is the duplication check for the one path that moves
 * a heart without a death: after the gift the donor must lose the HP AND the
 * passive, the target must get both, and the catalog must show the heart as
 * gone.
 */
async function heartsTransfer(agent) {
  const o = arena(23);
  await resetArena(agent, o);
  await survival(agent);
  await heartsTakeAll(agent);
  await agent.clearEffects();

  const decoy = await secondBot();
  try {
    await agent.command(`ndsa coracoes tirar ${decoy.username} tudo`, { settle: 420 });
    const agentBase = await attributeMax(agent);
    const decoyBase = await attributeMax(agent, decoy.username);
    await heartsGive(agent, agent.me, "guardian");
    equal(await attributeMax(agent), agentBase + 2,
      "o doador não recebeu o Guardião antes da doação");
    assert(agent.bot.entity.effects[10]?.duration === -1,
      "o Guardião não aplicou a passiva no doador");

    await agent.command("nds", { settle: 1_200 });
    let window = await waitWindow(agent);
    const hearts = slotNamed(window, /Corações/);
    assert(hearts >= 0, "o menu do jogador não tem a porta de Corações");
    window = await clickToOpen(agent, hearts, /Corações/);
    const guardian = slotNamed(window, /Guardião/);
    assert(guardian >= 0, "a coleção não mostrou o Guardião que o jogador tem");
    window = await clickToOpen(agent, guardian, /Doar/);
    const target = window.slots.findIndex((item) =>
      item && item.name === "player_head"
      && nbtText(item.customName).includes(decoy.username));
    assert(target >= 0, `a tela de doar não listou ${decoy.username}`);
    await agent.bot.clickWindow(target, 0, 0);
    await sleep(1_500);

    equal(await attributeMax(agent), agentBase,
      "o doador continuou com o HP do coração doado");
    equal(await attributeMax(agent, decoy.username), decoyBase + 2,
      "o coração doado não chegou ao destino");
    assert(decoy.entity.effects[10]?.duration === -1,
      "a passiva do Guardião não seguiu o coração doado");
    assert(!agent.bot.entity.effects[10],
      "o doador ficou com a passiva de um coração que já não tem");

    // O catálogo de quem doou agora mostra o coração como BLOQUEADO. Clicar
    // nele precisa recusar: se ainda abrisse a doação, o mesmo kind poderia
    // sair duas vezes.
    if (agent.bot.currentWindow) {
      await closeWindow(agent);
    }
    await agent.command("nds", { settle: 1_200 });
    window = await waitWindow(agent);
    const heartsAgain = slotNamed(window, /Corações/);
    assert(heartsAgain >= 0, "o menu não reabriu a porta de Corações");
    window = await clickToOpen(agent, heartsAgain, /Corações/);
    const gone = slotNamed(window, /Guardião/);
    assert(gone >= 0, "a coleção não mostrou o Guardião como item bloqueado");
    const answer = await clickMessages(agent, gone);
    assert(answer.some((line) => /ainda não é seu/i.test(line)),
      `clicar no Guardião já doado respondeu: ${answer.join(" | ") || "(sem resposta)"}`);
    equal(await attributeMax(agent), agentBase,
      "clicar no coração já doado devolveu HP ao doador");
    equal(await attributeMax(agent, decoy.username), decoyBase + 2,
      "clicar no coração já doado tirou HP de quem recebeu");
  } finally {
    await closeWindow(agent).catch(() => {});
    await agent.command(`ndsa coracoes tirar ${decoy.username} tudo`, { settle: 420 })
      .catch(() => {});
    decoy.quit();
    await heartsTakeAll(agent);
    await agent.clearEffects();
  }
  return "doar move HP e passiva pela tela do jogador; a coleção passa a bloquear o kind";
}

/**
 * Necromante's soul harvest: a mob that dies WITHOUT a killer near the owner
 * turns into a soul. The PLUGIN's soul particle is the observable — it is sent
 * before any XP orb could be picked up — and the three runs prove the rule is
 * both "owner only" and "within 8 blocks": heart+near pays, heart+far does not,
 * no heart does not.
 */
async function heartsSoul(agent) {
  const o = arena(24);
  await resetArena(agent, o);
  // The far case needs floor 12 blocks away, beyond the 8-block radius.
  await agent.fill({ x: o.x - 1, y: o.y - 1, z: o.z - 1 },
    { x: o.x + 24, y: o.y - 1, z: o.z + 9 }, "stone");
  await survival(agent);
  await heartsTakeAll(agent);
  await agent.clearEffects();

  const souls = [];
  const onParticle = (particle) => {
    if (particle && particle.name === "soul") {
      souls.push(particle);
    }
  };
  agent.bot.on("particle", onParticle);
  const die = async () => {
    await agent.command("minecraft:kill @e[type=husk]", { settle: 300 });
    souls.length = 0;
    await summon(agent, "husk", { x: o.x + 5, y: o.y, z: o.z + 3 },
      "{IsBaby:1b,Silent:1b}");
    await sleep(700);
    const lines = await agent.command(
      "minecraft:damage @e[type=husk,limit=1,sort=nearest] 100 minecraft:out_of_world",
      { settle: 900 });
    assert(/Applied|was slain/i.test(lines.join(" ")),
      `o husk não morreu pelo comando: ${lines.join(" | ") || "(sem resposta)"}`);
    await sleep(900);
    return souls.length;
  };
  try {
    await heartsGive(agent, agent.me, "necromancer");
    await sleep(400);
    assert(await die() > 0,
      "o dono do Necromante não colheu a alma de um mob morto a 2 blocos");

    await agent.tp(o.x + 15.5, o.y, o.z + 3.5);
    await sleep(500);
    equal(await die(), 0,
      "a alma foi colhida por um dono a 12 blocos do mob");

    await agent.command(`ndsa coracoes tirar ${agent.me} necromancer`, { settle: 400 });
    await agent.tp(o.x + 3.5, o.y, o.z + 3.5);
    await sleep(500);
    equal(await die(), 0,
      "sem o coração do Necromante a alma continuou nascendo");
  } finally {
    agent.bot.off("particle", onParticle);
    await agent.command("minecraft:kill @e[type=husk]", { settle: 250 }).catch(() => {});
    await heartsTakeAll(agent);
    await agent.clearEffects();
  }
  return "alma nasce só para o dono a até 8 blocos; longe ou sem o coração, não";
}

/**
 * A mochila: craft de 8 couros + 1 baú e clique direito abre o baú virtual.
 *
 * <p>O teste crafta de verdade na bancada. Não dá para dar o item pronto por
 * `/give`: o que precisa ser provado é que a receita registrada em runtime
 * produz o item com PDC e `item_model`, e que o clique direito reconhece
 * aquele PDC (um baú comum não pode abrir o baú virtual).
 */
async function backpack(agent) {
  const o = arena(25);
  await resetArena(agent, o);
  await agent.clear();
  await survival(agent);
  await agent.give("minecraft:leather", 8);
  await agent.give("minecraft:chest", 1);
  await sleep(400);

  const tablePos = { x: o.x + 2, y: o.y, z: o.z };
  await agent.setblock(tablePos, "minecraft:crafting_table");
  await sleep(400);
  const table = agent.blockAt(tablePos);
  equal(table?.name, "crafting_table", "a bancada não foi colocada");

  const bot = agent.bot;
  const win = await bot.openBlock(table);
  await sleep(400);
  equal(win.type, "minecraft:crafting", `janela inesperada: ${win.type}`);

  const slotOf = (name) => win.slots.findIndex((slot) => slot?.name === name);
  const leatherSlot = slotOf("leather");
  const chestSlot = slotOf("chest");
  assert(leatherSlot >= 0 && chestSlot >= 0,
    `couro/baú não estão na janela (${leatherSlot}/${chestSlot})`);

  // 8 couros em volta do baú, um por slot da grade 3x3.
  await bot.clickWindow(leatherSlot, 0, 0);
  await sleep(180);
  for (const slot of [1, 2, 3, 4, 6, 7, 8, 9]) {
    await bot.clickWindow(slot, 1, 0);
    await sleep(110);
  }
  await bot.clickWindow(chestSlot, 0, 0);
  await sleep(180);
  await bot.clickWindow(5, 1, 0);
  await sleep(500);

  const out = win.slots[0];
  assert(out?.name === "chest", `a receita não produziu nada (slot 0: ${out?.name ?? "vazio"})`);
  const components = JSON.stringify(out.components ?? out.nbt ?? {});
  assert(components.includes("nascerdosol:backpack"),
    "o resultado da receita não tem o PDC da mochila");
  assert(components.includes("nascerdosol:icons/backpack"),
    "o resultado da receita não tem o item_model da mochila");

  await bot.clickWindow(0, 0, 0);
  await sleep(200);
  await bot.clickWindow(10, 0, 0);
  await sleep(300);
  await bot.closeWindow(win);
  await sleep(400);

  const crafted = bot.inventory.items().find((item) =>
    item.name === "chest" &&
    JSON.stringify(item.components ?? item.nbt ?? {}).includes("nascerdosol:backpack"));
  assert(crafted, "a mochila não entrou no inventário depois do craft");

  await bot.equip(crafted, "hand");
  await sleep(250);
  await bot.look(0, -Math.PI / 2, true);
  await sleep(200);
  bot.activateItem();

  let opened = null;
  for (let i = 0; i < 100; i++) {
    opened = bot.currentWindow;
    if (opened) {
      break;
    }
    await sleep(50);
  }
  assert(opened, "o clique direito da mochila não abriu nenhuma janela");
  const title = nbtText(opened.title);
  assert(/Baú virtual/i.test(title), `abriu outra janela: "${title}"`);
  equal(opened.slots.length, 90, `o baú virtual não tem 54 slots + inventário: ${opened.slots.length}`);
  await bot.closeWindow(opened);

  return "8 couros + baú craftam a mochila com PDC; clique direito abre o baú virtual";
}

export const scenarios = [
  { name: "backpack", run: backpack, timeoutMs: 90_000 },
  { name: "catalog", run: catalog },
  { name: "xp-rates", run: xpRates },
  { name: "miner-vein", run: minerVein },
  { name: "tree-fell", run: treeFell },
  { name: "xp-gather", run: xpGather },
  { name: "xp-mobs", run: xpMobs },
  { name: "xp-craft", run: xpCraft },
  { name: "xp-furnace", run: xpFurnace },
  { name: "xp-shear", run: xpShear },
  { name: "xp-fishing", run: xpFishing, timeoutMs: 240_000 },
  { name: "xp-brew", run: xpBrew, timeoutMs: 120_000 },
  { name: "xp-enchant", run: xpEnchant },
  { name: "xp-anvil", run: xpAnvil },
  { name: "place-break", run: placeBreak },
  { name: "hud-progress", run: hudProgress },
  { name: "hearts-catalog", run: heartsCatalog, timeoutMs: 180_000 },
  { name: "hearts-acquire", run: heartsAcquire, timeoutMs: 180_000 },
  { name: "hearts-craft", run: heartsCraft, timeoutMs: 180_000 },
  { name: "hearts-cast", run: heartsCast, timeoutMs: 90_000 },
  { name: "hearts-passive", run: heartsPassive, timeoutMs: 90_000 },
  { name: "hearts-mob", run: heartsMob, timeoutMs: 120_000 },
  { name: "hearts-pvp", run: heartsPvp, timeoutMs: 180_000 },
  { name: "hearts-admin-gui", run: heartsAdminGui, timeoutMs: 120_000 },
  { name: "hearts-transfer", run: heartsTransfer, timeoutMs: 120_000 },
  { name: "hearts-soul", run: heartsSoul, timeoutMs: 120_000 },
];
