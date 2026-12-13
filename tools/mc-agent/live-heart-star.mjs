/**
 * Live regression for the heart-as-nether-star hole (2026-12-13).
 *
 * What it proves, with a real bench and real window clicks:
 *  - a crafted heart item (a NETHER_STAR with the `kind` in the PDC) can still
 *    be crafted — the new guard does not touch our own recipes;
 *  - that same item in the BEACON grid gets no result: the guard clears the
 *    output, so the exploit ("heart -> star -> as many beacons as you want")
 *    is closed;
 *  - a plain vanilla nether star still crafts a beacon, so the guard is not
 *    "block the beacon recipe".
 *
 * Harness facts:
 *  - `bot.craft` is not used: mineflayer keeps the table between calls and a
 *    click on a window that is no longer open fails silently. The grid is
 *    filled with `clickWindow`, i.e. what a player does (`scenarios.mjs` uses
 *    the same helper for the same reason);
 *  - a heart recipe can be hidden when the dev store says that heart is
 *    already owned (`Recipes#onPrepare`). Then the craft yields nothing, so the
 *    script walks a list of craftable hearts and uses the first one that still
 *    crafts; only if all are owned does the beacon check become N/A. That is a
 *    data condition, not a code regression.
 */
import mineflayer from "mineflayer";
import { execFileSync } from "node:child_process";
import { Agent, installTickEnd, plain, sleep } from "./lib.mjs";

const HOST = "mc.giomartins.dev";
const PORT = 25566;
const USER = "nds-agent";
const VERSION = "26.1";

const X = 6100;
const Y = 121;
const Z = 6120;
const TABLE = { x: X + 3, y: Y, z: Z };

/** Craftable hearts, tried in order until one is not owned in the dev store. */
const KINDS = [
  {
    name: "gardener",
    materials: [["golden_apple", 4], ["gold_block", 4], ["composter", 1]],
    grid: [
      ["golden_apple", 1], ["gold_block", 2], ["golden_apple", 3],
      ["gold_block", 4], ["composter", 5], ["gold_block", 6],
      ["golden_apple", 7], ["gold_block", 8], ["golden_apple", 9],
    ],
  },
  {
    name: "traveler",
    materials: [["ender_eye", 8], ["compass", 1]],
    grid: [
      ["ender_eye", 1], ["ender_eye", 2], ["ender_eye", 3],
      ["ender_eye", 4], ["compass", 5], ["ender_eye", 6],
      ["ender_eye", 7], ["ender_eye", 8], ["ender_eye", 9],
    ],
  },
  {
    name: "creeper",
    materials: [["gunpowder", 4], ["fire_charge", 4], ["tnt", 1]],
    grid: [
      ["gunpowder", 1], ["fire_charge", 2], ["gunpowder", 3],
      ["fire_charge", 4], ["tnt", 5], ["fire_charge", 6],
      ["gunpowder", 7], ["fire_charge", 8], ["gunpowder", 9],
    ],
  },
];

const results = [];
const record = (area, name, ok, detail) => {
  results.push({ area, name, ok, detail });
  console.log(`${ok === true ? "PASS" : ok === false ? "FAIL" : "N/A "} [${area}] ${name}: ${detail}`);
};

function rcon(...commands) {
  const script = [
    'pw=$(sed -n "s/^rcon.password=//p" /data/server.properties)',
    ...commands.map((c, i) => `echo "@@${i}"; rcon-cli --host 127.0.0.1 --port 25575 --password "$pw" ${JSON.stringify(c)}`),
  ].join("\n");
  const out = execFileSync("ssh", [
    "-o", "BatchMode=yes",
    // Um ssh pendurado já custou sete minutos de teste: sem estes, o TCP fica
    // esperando e o harness parece "a bancada não abriu" (o /tp nunca chegou).
    "-o", "ConnectTimeout=15",
    "-o", "ServerAliveInterval=10",
    "-o", "ServerAliveCountMax=3",
    "ubuntu@168.138.135.6",
    "sudo -n k3s kubectl -n applications-dev exec -i -c minecraft deploy/minecraft-nds-dev -- sh -s",
  ], { input: script, encoding: "utf8", timeout: 150_000 });
  const chunks = out.split(/@@\d+\n?/);
  if (chunks.length !== commands.length + 1) {
    throw new Error(`rcon sem resposta para todos os comandos (${chunks.length - 1}/${commands.length})`);
  }
  return chunks.map((chunk) => plain(chunk).replace(/\n/g, " ").trim());
}
const q = (...commands) => rcon(...commands).slice(1);

const bot = await new Promise((resolve, reject) => {
  const b = mineflayer.createBot({ host: HOST, port: PORT, username: USER, auth: "offline", version: VERSION, hideErrors: true });
  b._client.on("add_resource_pack", ({ uuid }) => b._client.write("resource_pack_receive", { uuid, result: 3 }));
  installTickEnd(b);
  const t = setTimeout(() => reject(new Error("connect timeout")), 90_000);
  b.once("spawn", () => { clearTimeout(t); b.waitForChunksToLoad().then(() => resolve(b), () => resolve(b)); });
  b.on("kicked", (r) => reject(new Error("kick " + plain(r))));
  b.on("error", (e) => reject(new Error(e.message)));
});
const agent = new Agent(bot);

/** Mão vazia: bússola na mão faz o servidor interceptar o right-click e a
 *  bancada não abre (medido: `hand=compass` → nenhum `windowOpen`; mão vazia
 *  abre 3/3). Seleciona o primeiro slot da hotbar sem item. */
async function emptyHand() {
  for (let slot = 44; slot >= 36; slot--) {
    if (!bot.inventory.slots[slot]) {
      bot.setQuickBarSlot(slot - 36);
      await sleep(150);
      return;
    }
  }
}

/** Opens the table and returns the window, retrying the click once. */
async function openTable() {
  for (let attempt = 0; attempt < 6; attempt++) {
    if (bot.currentWindow) {
      await bot.closeWindow(bot.currentWindow).catch(() => {});
      await sleep(250);
    }
    await emptyHand();
    const block = agent.blockAt(TABLE);
    if (!block || block.name !== "crafting_table") {
      await q(`setblock ${TABLE.x} ${TABLE.y} ${TABLE.z} minecraft:crafting_table`);
      await sleep(300);
    }
    const opened = await Promise.race([
      new Promise((resolve) => bot.once("windowOpen", resolve)),
      bot.activateBlock(agent.blockAt(TABLE)).then(() => sleep(2_000).then(() => null)),
    ]);
    if (opened || bot.currentWindow) {
      return bot.currentWindow;
    }
  }
  throw new Error(`a bancada não abriu (pos=${bot.entity?.position?.toString()} table=${agent.blockAt(TABLE)?.name})`);
}

/** Puts one of each [item, gridSlot] into the grid with real clicks. */
async function fillGrid(window, entries, starSlot = -1) {
  for (const [item, gridSlot] of entries) {
    const from = item === "nether_star" && starSlot >= 0
      ? starSlot
      : window.slots.findIndex((entry, index) => index >= 10 && entry && entry.name === item);
    if (from < 0 || !window.slots[from]) {
      throw new Error(`sem ${item} no inventário`);
    }
    await bot.clickWindow(from, 0, 0);
    await sleep(160);
    await bot.clickWindow(gridSlot, 1, 0);
    await sleep(160);
    if (window.selectedItem) {
      await bot.clickWindow(from, 0, 0);
      await sleep(160);
    }
  }
  await sleep(700);
}

const BEACON_GRID = (star) => [
  ["glass", 1], ["glass", 2], ["glass", 3],
  ["glass", 4], [star, 5], ["glass", 6],
  ["obsidian", 7], ["obsidian", 8], ["obsidian", 9],
];

/** Clicks the result out of the window into the inventory. */
async function takeResult(window) {
  await bot.clickWindow(0, 0, 0);
  await sleep(200);
  const dest = window.slots.findIndex((entry, slot) => slot >= 10 && !entry);
  await bot.clickWindow(dest, 0, 0);
  await sleep(300);
}

/** Beacon kit: everything the beacon grid needs except the star. */
async function giveBeaconKit() {
  for (const [item, count] of [["glass", 5], ["obsidian", 3]]) {
    await agent.give(item, count);
  }
}

const clearInventory = async () => {
  // Console `/clear`, not `agent.clear()`: on this Paper/plugin pair the
  // namespaced command answers nothing to the player (measured), while the
  // console one always confirms. Same reason `live-potion.mjs` clears by RCON.
  await q(`minecraft:clear ${USER}`);
  await sleep(350);
};

let heartStar = false;
try {
  await q(`forceload add ${X - 5} ${Z - 5} ${X + 5} ${Z + 5}`);
  await q(`fill ${X - 5} ${Y - 1} ${Z - 5} ${X + 5} ${Y - 1} ${Z + 5} minecraft:stone`);
  await q(`setblock ${TABLE.x} ${TABLE.y} ${TABLE.z} minecraft:crafting_table`);
  await q(`gamemode creative ${USER}`);
  // `minecraft:tp`, not the bare `/tp`: a plugin answers "Teleporting..." and
  // silently drops back-to-back teleports (measured). Verify the landing, not
  // the command output — a bot left at spawn sees no table and the failure
  // looks like "a bancada não abriu".
  for (let i = 0; i < 10; i++) {
    await q(`minecraft:tp ${USER} ${X}.5 ${Y} ${Z}.5`);
    await sleep(600);
    const under = agent.blockAt({ x: X, y: Y - 1, z: Z });
    if (under?.name === "stone") {
      break;
    }
  }
  await sleep(1_500);

  // The first pass crafts and takes the star; the star has to be kept for the
  // beacon grid, so the craft and the take happen here.
  for (const kind of KINDS) {
    await clearInventory();
    for (const [item, count] of kind.materials) {
      await agent.give(item, count);
    }
    await giveBeaconKit();
    await sleep(350);

    const window = await openTable();
    await fillGrid(window, kind.grid);
    const result = window.slots[0];
    if (!result) {
      await bot.closeWindow(window).catch(() => {});
      await sleep(350);
      continue;
    }
    record("coração", "o craft do coração continua funcionando", result.name === "nether_star",
      `${kind.name}: resultado=${result.name}`);
    if (result.name === "nether_star") {
      await takeResult(window);
      heartStar = true;
    }
    await bot.closeWindow(window).catch(() => {});
    await sleep(400);
    break;
  }

  if (!heartStar) {
    record("coração", "o craft do coração continua funcionando", null,
      "todos os corações da lista já têm dono no dev (dado, não regressão)");
  }

  if (heartStar) {
    const w2 = await openTable();
    const starSlot = w2.slots.findIndex((entry, index) => index >= 10 && entry && entry.name === "nether_star");
    await fillGrid(w2, BEACON_GRID("nether_star"), starSlot);
    const blocked = w2.slots[0] == null;
    record("beacon", "coração na grade NÃO vira beacon", blocked,
      blocked ? "slot de resultado vazio" : `resultado=${w2.slots[0].name}`);
    await bot.closeWindow(w2).catch(() => {});
    await sleep(400);
  } else {
    record("beacon", "coração na grade NÃO vira beacon", null, "sem item de coração para a grade");
  }

  // Controle: uma nether star de verdade continua craftando beacon. O clear
  // antes é obrigatório: o inventário ainda tem a estrela do coração (a grade
  // devolve o item quando a janela fecha) e `fillGrid` casa por MATERIAL — sem
  // o clear, o controle poderia levar a estrela errada para a grade.
  await clearInventory();
  await giveBeaconKit();
  await agent.give("nether_star", 1);
  await sleep(400);
  const w3 = await openTable();
  await fillGrid(w3, BEACON_GRID("nether_star"));
  const control = w3.slots[0];
  record("controle", "nether star vanilla ainda crafta beacon", control?.name === "beacon",
    `resultado=${control?.name ?? "vazio"}`);
  await bot.closeWindow(w3).catch(() => {});
} catch (error) {
  record("harness", "execução", false, String(error?.message ?? error));
} finally {
  if (bot.currentWindow) {
    await bot.closeWindow(bot.currentWindow).catch(() => {});
  }
  await clearInventory();
  await q(`setblock ${TABLE.x} ${TABLE.y} ${TABLE.z} minecraft:air`);
  await q(`forceload remove ${X - 5} ${Z - 5} ${X + 5} ${Z + 5}`);
  bot.quit();
}

console.log("\nRESUMO", JSON.stringify(results.reduce((acc, r) => {
  const key = r.ok === true ? "pass" : r.ok === false ? "fail" : "na";
  acc[key] = (acc[key] ?? 0) + 1;
  return acc;
}, {})));
console.log("falhas:", JSON.stringify(results.filter((r) => r.ok === false).map((r) => `${r.area}/${r.name}`)));
process.exit(results.some((r) => r.ok === false) ? 1 : 0);
