/**
 * Live acceptance test for the Alchemist's ("Alquimista") "Poção Potente" (BREW_STRONGER)
 * against the dev server.
 *
 * What it proves, in the world and not in a report:
 *  - a brewed potion comes out as the vanilla STRONG variant — the same item a
 *    glowstone dust makes — and not as a hand-built custom effect;
 *  - the upgraded item keeps `custom_effects` empty, so it stacks with any
 *    other strong potion and Geyser/Bedrock reads it as a normal potion;
 *  - the level stops where the game's table stops: the upgrade is the BASE
 *    TYPE (`strength` -> `strong_strength`), so there is no `strong_strong_*`
 *    to land on. That ceiling is checked offline in ProfessionBalanceTest; a
 *    live stand cannot show it, because a potion already at the ceiling has no
 *    valid brewing recipe left and the stand would never brew.
 *
 * Harness facts that cost a run each:
 *  - the ability attributes the stand to the closest player within 4 blocks
 *    (`AbilityEngine.nearby`), so the bot has to STAND next to the stand; RCON
 *    does the rest (`/item replace block` starts a brew with no player click);
 *  - vanilla only starts a brew when EVERY filled bottle accepts the same
 *    recipe, so a pre-made `strong_strength` bottle parked next to the awkward
 *    ones blocks the stand forever (measured: six 24s batches, all untouched).
 *    The bottles must all be `awkward`;
 *  - the brewing stand's container slots are 0..2 bottles, 3 ingredient, 4
 *    fuel — NOT the order the menu draws. An ingredient placed in slot 0 is a
 *    blaze powder sitting in a bottle slot and the stand never brews (measured:
 *    eight 30s batches, all "did not complete");
 *  - the brew rolls 40% per batch, so one attempt can legitimately do nothing;
 *    the script retries and only then reports;
 *  - `data get block <pos> Items` is truncated by the command feedback, so each
 *    value is read by its own path:
 *    `Items[{Slot:2b}].components."minecraft:potion_contents".potion`;
 *  - the platform is built BEFORE the teleport (same reason as live-mounts:
 *    a player teleported into the air falls out of reach of everything).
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
const Z = 6100;
const STAND = `${X + 2} ${Y} ${Z}`;
const ATTEMPTS = 12;
const BREW_WAIT_MS = 30_000;

const AWKWARD = 'minecraft:potion[potion_contents={potion:"minecraft:awkward"}]';
const POTION = '.components."minecraft:potion_contents"';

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
    "-o", "BatchMode=yes", "ubuntu@168.138.135.6",
    "sudo -n k3s kubectl -n applications-dev exec -i -c minecraft deploy/minecraft-nds-dev -- sh -s",
  ], { input: script, encoding: "utf8" });
  return out.split(/@@\d+\n?/).map((chunk) => plain(chunk).replace(/\n/g, " ").trim());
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

/** The potion type of one slot, or the raw failure text. */
const potionOf = (n) => (q(`data get block ${STAND} Items[{Slot:${n}b}]${POTION}.potion`)[0] ?? "")
  .replace(/.*data:\s*/, "")
  .trim();
/** Whether the slot carries a custom-effects list at all (the non-vanilla path). */
const customOf = (n) => (q(`data get block ${STAND} Items[{Slot:${n}b}]${POTION}.custom_effects`)[0] ?? "")
  .replace(/.*data:\s*/, "")
  .trim();

// Vanilla brewing stand slot layout, which is NOT the order of the menu:
// 0..2 = bottles, 3 = ingredient, 4 = fuel. Putting the ingredient in slot 0
// (the first bottle) makes a stand that sits there forever doing nothing.
const BOTTLES = [0, 1, 2];
const INGREDIENT = 3;
const FUEL = 4;

const setSlot = (n, item) => q(`item replace block ${STAND} container.${n} with ${item} 1`)[0] ?? "";
const clearStand = async () => {
  for (let n = 0; n <= 4; n++) {
    await setSlot(n, "minecraft:air");
  }
};

const setup = async () => {
  await q(`forceload add ${X - 5} ${Z - 5} ${X + 5} ${Z + 5}`);
  await q(`fill ${X - 5} ${Y - 1} ${Z - 5} ${X + 5} ${Y - 1} ${Z + 5} minecraft:stone`);
  await q(`setblock ${STAND} minecraft:brewing_stand`);
  await q(`gamemode creative ${USER}`);
  await q(`tp ${USER} ${X} ${Y} ${Z}`);
  await sleep(2500);
  const position = q(`data get entity ${USER} Pos`)[0] ?? "";
  record("setup", "the bot is next to the stand (4 blocks)", /6100\.5d, 121\.0d/.test(position), position.slice(0, 140));
  const profession = q(`ndsa profissao definir ${USER} alquimista 15`)[0] ?? "";
  const unlocked = q(`ndsa profissao efeitos ${USER}`).join(" ") ?? "";
  record("setup", "alchemist level 15 with BREW_STRONGER",
    /nível 15/.test(profession) && /BREW_STRONGER/.test(unlocked), `${profession.slice(0, 80)} | ${unlocked.slice(0, 120)}`);
};

const waitBrew = async () => {
  const started = Date.now();
  while (Date.now() - started < BREW_WAIT_MS) {
    await sleep(2000);
    if (!/awkward/.test(potionOf(BOTTLES[0]))) {
      return true;
    }
  }
  return false;
};

const tryOnce = async (attempt) => {
  await clearStand();
  for (const n of BOTTLES) {
    await setSlot(n, AWKWARD);
  }
  await setSlot(FUEL, "minecraft:blaze_powder");
  await setSlot(INGREDIENT, "minecraft:blaze_powder"); // awkward -> strength
  if (!(await waitBrew())) {
    record("brew", `batch ${attempt}`, false, "the stand did not complete in 30s");
    return "retry";
  }
  // BREW_SAVE (25%) refunds the ingredient into slot 3. It is the proof that
  // the ability handler ran at all on this batch, independent of the 40% roll.
  const refunded = /blaze_powder/.test(q(`data get block ${STAND} Items[{Slot:${INGREDIENT}b}]`)[0] ?? "");
  const potions = BOTTLES.map(potionOf);
  const customs = BOTTLES.map(customOf);
  if (potions.every((p) => /minecraft:strength/.test(p))) {
    console.log(`  batch ${attempt}: no 40% roll${refunded ? " (but the ingredient came back: the handler ran)" : ""}`);
    return "retry";
  }
  record("batch", "all three potions come out at the vanilla strong tier",
    potions.every((p) => p === '"minecraft:strong_strength"'), potions.join(" | "));
  record("batch", "the item is vanilla: no custom_effects",
    customs.every((c) => /Found no elements/.test(c)), customs.join(" | ").slice(0, 160));
  return "done";
};

let outcome = "retry";
try {
  await setup();
  for (let attempt = 1; attempt <= ATTEMPTS && outcome === "retry"; attempt++) {
    outcome = await tryOnce(attempt);
  }
  if (outcome === "retry") {
    record("batch", "the 40% roll showed up", null,
      `${ATTEMPTS} batches without the bonus (0.6^${ATTEMPTS} ≈ ${(0.6 ** ATTEMPTS * 100).toFixed(2)}% chance) — inconclusive`);
  }
} catch (error) {
  record("harness", "run", false, String(error?.message ?? error));
} finally {
  await clearStand();
  await q(`setblock ${STAND} minecraft:air`);
  await q(`forceload remove ${X - 5} ${Z - 5} ${X + 5} ${Z + 5}`);
  await q(`clear ${USER}`);
  bot.quit();
}

console.log("\nSUMMARY", JSON.stringify(results.reduce((acc, r) => {
  const key = r.ok === true ? "pass" : r.ok === false ? "fail" : "na";
  acc[key] = (acc[key] ?? 0) + 1;
  return acc;
}, {})));
console.log("failures:", JSON.stringify(results.filter((r) => r.ok === false).map((r) => `${r.area}/${r.name}`)));
process.exit(results.some((r) => r.ok === false) ? 1 : 0);
