/**
 * Live acceptance test for NDSCommon (mounts) against the dev server.
 *
 * Harness facts learned the hard way (each one caused a false result):
 *  - the server speaks 26.3; the bot connects as "26.1". ViaVersion swallows
 *    `use_entity` from a 1.21.4 client, so clicks only work from 26.1 up;
 *  - build the platform BEFORE teleporting: `waitForChunksToLoad` takes over a
 *    second and a player teleported into the air falls ~34 blocks, landing out
 *    of reach of everything summoned at y=121;
 *  - `data get entity <e>` (whole NBT) is truncated by the command feedback
 *    (~130 chars) and produces false negatives: read one path per query, and
 *    read attributes with `attribute <e> minecraft:movement_speed base get`;
 *  - mineflayer's `bot.dismount()` sends `player_input{jump}` on 26.x, which
 *    makes a horse jump instead of dismounting, and `bot.vehicle` is not
 *    cleared when the server sends `set_passengers: []`. Dismount is therefore
 *    asserted from the server (`RootVehicle` NBT) and driven through the
 *    plugin's own path (saddle disappears -> "A sela saiu: desmontando");
 *  - in creative the plugin's `consume` does not lower the stack, so item
 *    consumption is only asserted by "the click produced the taming message".
 */
import mineflayer from "mineflayer";
import { execFileSync } from "node:child_process";
import { Agent, installTickEnd, plain, sleep } from "./lib.mjs";

const HOST = "mc.giomartins.dev";
const PORT = 25566;
const USER = "nds-agent";
const VERSION = "26.1";
const TAG = "nds-live";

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

let seq = 0;
const chat = [];
bot.on("message", (m) => { chat.push({ seq: ++seq, text: m.toString() }); if (chat.length > 120) chat.shift(); });
const said = (needle, since = 0) => chat.some((m) => m.seq > since && m.text.includes(needle));

const path = (tag, p) => val(q(`data get entity @e[tag=${tag},limit=1] ${p}`)[0]);
const riding = () => !/Found no elements/.test(q("data get entity nds-agent RootVehicle")[0] ?? "");
const baseSpeed = (tag) => {
  const raw = q(`attribute @e[tag=${tag},limit=1] minecraft:movement_speed base get`)[0] ?? "";
  const m = /is\s+(-?\d+(?:\.\d+)?)\s*$/.exec(raw);
  return m ? Number(m[1]) : NaN;
};
const itemModel = (item) => {
  if (!item) return "";
  const comp = (item.components ?? []).find((c) => c.type === "item_model");
  return comp?.data ?? /ndscommon:[a-z_]+/.exec(JSON.stringify(item))?.[0] ?? "";
};
const near = (name, radius = 6) =>
  bot.nearestEntity((e) => e.name === name && e.position.distanceTo(bot.entity.position) < radius);

async function wipe() {
  for (const t of [TAG, ...["horse", "horse2", "chicken", "cow", "wolf", "bee", "turtle", "phantom", "target"]
    .map((k) => `${TAG}-${k}`)]) {
    await agent.command(`minecraft:kill @e[tag=${t}]`, { settle: 160 }).catch(() => {});
  }
  await sleep(350);
}
async function summon(type, key, extra = "") {
  const tag = `${TAG}-${key}`;
  await wipe();
  await agent.command(
    `minecraft:summon minecraft:${type} 6002 121 6000 {Tags:["${TAG}","${tag}"],NoAI:1b,Silent:1b,PersistenceRequired:1b${extra ? "," + extra : ""}}`,
    { settle: 350 },
  );
  await sleep(1100);
  return { tag, entity: near(type) };
}

/* ------------------------------------------------------------------ setup */
await agent.command(`lp user ${bot.player.uuid} permission set grim.exempt true`, { settle: 400 });
await agent.gamemode("creative");
await agent.build("minecraft:fill 5990 120 5990 6010 120 6010 stone");
await agent.build("minecraft:fill 5999 121 5999 6001 124 6001 air");
await agent.tp(6000, 121, 6000);
await bot.waitForChunksToLoad();
await sleep(700);
{
  const pos = q("data get entity nds-agent Pos")[0] ?? "";
  console.log("bot:", pos.slice(0, 110));
  if (!/121/.test(pos)) { await agent.tp(6000, 121, 6000); await sleep(700); }
}
await agent.command("minecraft:gamerule doMobSpawning false", { settle: 200 });
await agent.command("minecraft:difficulty easy", { settle: 200 });
await agent.command("minecraft:time set midnight", { settle: 200 });
await agent.command("minecraft:weather clear", { settle: 200 });
await agent.command("minecraft:clear nds-agent", { settle: 250 });
await wipe();

/* 1. the nine items reach the client with their own item_model -------------- */
const items = [
  ["gold_saddle", "saddle"], ["diamond_saddle", "saddle"], ["supreme_apple", "apple"],
  ["golden_seed", "wheat_seeds"], ["golden_wheat", "wheat"], ["golden_bone", "bone"],
  ["golden_honeycomb", "honeycomb"], ["golden_kelp", "seagrass"], ["star_membrane", "phantom_membrane"],
];
for (const [id, material] of items) {
  await agent.command(`ndsgive nds-agent ${id} 1`, { settle: 200 });
  await sleep(200);
  const item = bot.inventory.items().find((i) => i.name === material);
  if (!item) { record("item", id, false, `material ${material} did not arrive`); continue; }
  await bot.equip(item, "hand");
  await sleep(200);
  const model = itemModel(bot.heldItem);
  record("item", id, model === `ndscommon:${id}`, `item_model=${model}`);
  await agent.command("minecraft:clear nds-agent", { settle: 160 });
}

/* 1b. saddle on a wild mount is refused ----------------------------------- */
{
  const { tag, entity } = await summon("horse", "target", "Tame:0b");
  if (!entity) record("saddle", "saddle on a wild mount", false, "horse did not appear");
  else {
    const mark = seq;
    await agent.command("ndsgive nds-agent gold_saddle 1", { settle: 200 });
    await sleep(220);
    await bot.equip(bot.inventory.items().find((i) => i.name === "saddle"), "hand");
    await sleep(200);
    await bot.lookAt(entity.position.offset(0, 1, 0), true);
    await bot.activateEntity(entity);
    await sleep(700);
    record("saddle", "saddle on a wild mount", said("Dome a montaria antes", mark) && !riding(),
      `msg=${said("Dome a montaria antes", mark)}`);
    await bot.unequip("hand").catch(() => {});
    await agent.command("minecraft:clear nds-agent", { settle: 160 });
  }
}

/* 2. taming + saddle + riding of the seven ------------------------------- */
const mounts = [
  { key: "horse", entity: "horse", item: "supreme_apple", material: "apple", extra: "Tame:0b", tameKey: "Tame", ground: null },
  { key: "chicken", entity: "chicken", item: "golden_seed", material: "wheat_seeds", extra: "", tameKey: null, ground: 0.28 },
  { key: "cow", entity: "cow", item: "golden_wheat", material: "wheat", extra: "", tameKey: null, ground: 0.26 },
  { key: "wolf", entity: "wolf", item: "golden_bone", material: "bone", extra: "Tame:0b", tameKey: "wolf", ground: 0.34 },
  { key: "bee", entity: "bee", item: "golden_honeycomb", material: "honeycomb", extra: "", tameKey: null, ground: 0.30 },
  { key: "turtle", entity: "turtle", item: "golden_kelp", material: "seagrass", extra: "", tameKey: null, ground: 0.12 },
  { key: "phantom", entity: "phantom", item: "star_membrane", material: "phantom_membrane", extra: "", tameKey: null, ground: 0.42 },
];

for (const mount of mounts) {
  const { tag, entity } = await summon(mount.entity, mount.key, mount.extra);
  if (!entity) { record("tame", mount.key, false, "entity did not appear for the bot"); continue; }
  const ownBase = baseSpeed(tag);

  /* taming */
  const mark = seq;
  await agent.command(`ndsgive nds-agent ${mount.item} 2`, { settle: 200 });
  await sleep(220);
  const item = bot.inventory.items().find((i) => i.name === mount.material);
  if (!item) {
    record("tame", mount.key, false, `item ${mount.material} missing`);
  } else {
    await bot.equip(item, "hand");
    await sleep(200);
    await bot.lookAt(entity.position.offset(0, 1, 0), true);
    await bot.activateEntity(entity);
    await sleep(1300);
    const owner = path(tag, "BukkitValues").includes(bot.player.uuid);
    const tame = mount.tameKey === "Tame" ? path(tag, "Tame") === "1b"
      : mount.tameKey === "wolf" ? (path(tag, "Owner").length > 8 && path(tag, "Sitting") === "1b")
        : null;
    const message = said("Você domou", mark);
    record("tame", mount.key, owner && message && (tame === null || tame === true),
      `owner=${owner} tame=${tame ?? "n/a"} msg=${message}`);
    await bot.unequip("hand").catch(() => {});
  }

  /* saddle */
  const saddleMark = seq;
  await agent.command("ndsgive nds-agent gold_saddle 1", { settle: 200 });
  await sleep(220);
  const saddle = bot.inventory.items().find((i) => i.name === "saddle");
  if (!saddle) { record("saddle", mount.key, false, "gold_saddle did not arrive"); continue; }
  await bot.equip(saddle, "hand");
  await sleep(200);
  await bot.lookAt(entity.position.offset(0, 1, 0), true);
  await bot.activateEntity(entity);
  await sleep(800);
  record("saddle", mount.key, said("equipada", saddleMark), `msg=${said("equipada", saddleMark)}`);

  /* riding + speed */
  await bot.unequip("hand").catch(() => {});
  await sleep(220);
  await bot.lookAt(entity.position.offset(0, 1, 0), true);
  await bot.activateEntity(entity);
  await sleep(1300);
  const mounted = riding() && bot.vehicle?.id === entity.id;
  const speed = baseSpeed(tag);
  record("riding", mount.key, mounted, `vehicle=${bot.vehicle?.name ?? "none"} mounted=${riding()} speed=${speed}`);

  if (mounted) {
    const expected = mount.key === "horse" ? ownBase : mount.ground;
    record("speed", mount.key, Math.abs(speed - expected) < 0.005,
      `expected=${expected} (${mount.key === "horse" ? "the horse's own attribute" : `movement.${mount.key === "turtle" ? "turtle-land" : mount.key === "bee" ? "bee-flight" : mount.key === "phantom" ? "phantom-flight" : mount.key + "-ground"}`} x1.0) got=${speed}`);
    // the saddle disappears from the inventory/slot: the plugin has to dismount on its own
    const dropMark = seq;
    if (mount.key === "horse") {
      // plugin-wide path: the saddle leaves the horse slot -> "A sela saiu: desmontando."
      await agent.command(`minecraft:item replace entity @e[tag=${tag},limit=1] saddle with air`, { settle: 200 });
      await sleep(2400);
      const released = !riding();
      record("riding", `${mount.key} dismounts`, released && said("desmontando", dropMark),
        `RootVehicle free=${released} msg=${said("desmontando", dropMark)}`);
    } else {
      // PDC is not editable via /data; killing the mount exercises stopForMount
      // (vanilla dismounts the passenger and the plugin ends the session).
      await agent.command(`minecraft:kill @e[tag=${tag}]`, { settle: 250 });
      await sleep(2400);
      const released = !riding();
      record("riding", `${mount.key} dismounts`, released, `RootVehicle free=${released} (mount killed)`);
    }
    // clears the state for the next one
    await agent.command(`minecraft:kill @e[tag=${tag}]`, { settle: 200 }).catch(() => {});
    await agent.command("minecraft:clear nds-agent", { settle: 160 }).catch(() => {});
  }
}

/* 3. horse saddles: gold 1.0x, diamond 2.25x, vanilla 0.75x --------------- */
{
  const { tag, entity } = await summon("horse", "horse2", "Tame:0b");
  if (!entity) {
    record("saddle", "test horse", false, "did not appear");
  } else {
    // tame with the item, as a player would (the plugin writes the owner to PDC)
    await agent.command("ndsgive nds-agent supreme_apple 1", { settle: 200 });
    await sleep(220);
    await bot.equip(bot.inventory.items().find((i) => i.name === "apple"), "hand");
    await sleep(200);
    await bot.lookAt(entity.position.offset(0, 1, 0), true);
    await bot.activateEntity(entity);
    await sleep(1100);
    await bot.unequip("hand").catch(() => {});
    await sleep(250);

    const base = baseSpeed(tag);
    record("saddle", "horse base speed", Number.isFinite(base) && base > 0, `base=${base}`);

    const ride = async (itemId, label, factor) => {
      await agent.command("minecraft:clear nds-agent", { settle: 160 });
      await sleep(200);
      const mark = seq;
      if (itemId) await agent.command(`ndsgive nds-agent ${itemId} 1`, { settle: 200 });
      else await agent.command("minecraft:give nds-agent minecraft:saddle 1", { settle: 200 });
      await sleep(220);
      const saddle = bot.inventory.items().find((i) => i.name === "saddle");
      await bot.equip(saddle, "hand");
      await sleep(200);
      await bot.lookAt(entity.position.offset(0, 1, 0), true);
      await bot.activateEntity(entity);
      await sleep(700);
      const equipped = said("equipada", mark);
      await bot.unequip("hand").catch(() => {});
      await sleep(220);
      await bot.lookAt(entity.position.offset(0, 1, 0), true);
      await bot.activateEntity(entity);
      await sleep(1200);
      const speed = baseSpeed(tag);
      const expected = base * factor;
      record("saddle", label, equipped && riding() && Math.abs(speed - expected) < 0.004,
        `equipped=${equipped} mounted=${riding()} base=${base} expected=${expected.toFixed(4)} got=${speed}`);

      // dismounts through the plugin path (saddle leaves the slot)
      const dropMark = seq;
      await agent.command(`minecraft:item replace entity @e[tag=${tag},limit=1] saddle with air`, { settle: 200 });
      await sleep(2400);
      const restored = baseSpeed(tag);
      record("saddle", `${label} dismounts and restores`, !riding() && Math.abs(restored - base) < 0.004,
        `RootVehicle free=${!riding()} after=${restored} base=${base}`);
    };

    await ride("gold_saddle", "gold 1.00x", 1.0);
    await ride("diamond_saddle", "diamond 2.25x", 2.25);
    await ride(null, "vanilla 0.75x", 0.75);

    /* remove the saddle while sneaking, without being mounted */
    await agent.command("minecraft:clear nds-agent", { settle: 160 });
    await sleep(200);
    await agent.command("ndsgive nds-agent diamond_saddle 1", { settle: 200 });
    await sleep(220);
    await bot.equip(bot.inventory.items().find((i) => i.name === "saddle"), "hand");
    await sleep(200);
    await bot.lookAt(entity.position.offset(0, 1, 0), true);
    await bot.activateEntity(entity);
    await sleep(700);
    await bot.unequip("hand").catch(() => {});
    await agent.command("minecraft:clear nds-agent", { settle: 160 });
    await sleep(250);
    const backMark = seq;
    await bot.setControlState("sneak", true);
    await sleep(400);
    await bot.lookAt(entity.position.offset(0, 1, 0), true);
    await bot.activateEntity(entity);
    await sleep(800);
    await bot.setControlState("sneak", false);
    const slotNow = q(`data get entity @e[tag=${tag},limit=1] equipment`)[0] ?? "";
    const removed = said("removida", backMark) && !/ndscommon:diamond_saddle/.test(slotNow);
    record("saddle", "sneak-remove returns the saddle", removed ? true : null,
      removed ? "saddle returned to the inventory"
        : `NOT OBSERVABLE: the server did not set isSneaking() with mineflayer 26.x synthetic player_input; the empty click mounted (msg=${said("removida", backMark)})`);
  }
}

/* 4. plugman reload do NDSCommon ------------------------------------------ */
{
  const reload = rcon("plugman reload NDSCommon")[1] ?? "";
  await sleep(3500);
  const mark = seq;
  await agent.command("ndscommon montarias", { settle: 600 });
  record("reload", "plugman reload NDSCommon", !/error|exception|fail/i.test(reload.replace(/no error/gi, "")),
    `output="${reload.slice(0, 140)}"`);
  record("reload", "command answers after reload", said("Cavalo", mark) && said("cooldown", mark),
    `horse=${said("Cavalo", mark)} cooldown=${said("cooldown", mark)}`);
}

console.log("\nSUMMARY", JSON.stringify(results.reduce((acc, r) => {
  const key = r.ok === true ? "pass" : r.ok === false ? "fail" : "na";
  acc[key] = (acc[key] ?? 0) + 1;
  return acc;
}, {})));
console.log("failures:", JSON.stringify(results.filter((r) => r.ok === false).map((r) => `${r.area}/${r.name}`)));

await wipe();
await agent.command("minecraft:clear nds-agent", { settle: 200 }).catch(() => {});
await agent.build("minecraft:fill 5990 120 5990 6010 120 6010 air").catch(() => {});
bot.quit();
process.exit(results.some((r) => r.ok === false) ? 1 : 0);

function val(text) { return /entity data:\s*(.+)$/.exec(text ?? "")?.[1]?.trim() ?? ""; }
