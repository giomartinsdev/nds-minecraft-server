/**
 * The live test agent: a real Minecraft client that walks the professions.
 *
 * <p>## Why a bot and not a unit test
 *
 * <p>A `BlockBreakEvent` only exists once a client swings at a block, and an
 * attribute modifier only matters once a client aims. Everything this suite
 * asserts is a fact about the world after a player acted — so the only honest
 * test is a player. This is that player.
 *
 * <p>## Usage
 *
 * <pre>
 *   npm install
 *   node agent.mjs                 # every scenario
 *   node agent.mjs catalog          # one scenario by name
 *   node agent.mjs --list           # names, in order
 * </pre>
 *
 * <p>Environment: `MC_HOST` (default `mc.giomartins.dev`), `MC_PORT` (25566),
 * `MC_USER` (nds-agent), `MC_VERSION` (the CLIENT protocol the agent speaks —
 * the dev server runs ViaVersion, so an older client is translated up), and
 * `MC_PASSWORD` when the server is in online mode.
 *
 * <p>The bot must be whitelisted and op: the scenarios build their own arena
 * with `/fill`, put themselves in creative, and set the profession through
 * `/ndsa profissao` — the same doors a staff member uses, no database poking.
 */

import mineflayer from "mineflayer";
import { Agent, installTickEnd, plain, sleep } from "./lib.mjs";
import { scenarios } from "./scenarios.mjs";

const HOST = process.env.MC_HOST ?? "mc.giomartins.dev";
const PORT = Number(process.env.MC_PORT ?? 25566);
const USER = process.env.MC_USER ?? "nds-agent";
const VERSION = process.env.MC_VERSION ?? "1.21.4";
const auth = process.env.MC_PASSWORD ? "microsoft" : "offline";

const args = process.argv.slice(2);
if (args.includes("--list")) {
  for (const scenario of scenarios) {
    console.log(scenario.name);
  }
  process.exit(0);
}

const selected = args.filter((arg) => !arg.startsWith("-"));
const suite = selected.length
  ? scenarios.filter((scenario) => selected.includes(scenario.name))
  : scenarios;

if (suite.length === 0) {
  console.error(`unknown scenario: ${selected.join(", ")}`);
  console.error(`available: ${scenarios.map((s) => s.name).join(", ")}`);
  process.exit(2);
}

/**
 * Closes the configuration phase despite CraftEngine's pack.
 *
 * <p>mineflayer's resource pack plugin answers `ACCEPTED` and
 * `SUCCESSFULLY_LOADED` on the same tick. On this server (CraftEngine + Via)
 * `finish_configuration` only arrives when "loaded" comes after "accepted";
 * on the same tick login stays in `configuration` until timeout. Rejecting
 * the pack drops the connection with `multiplayer.requiredTexturePrompt.disconnect`
 * even with `require-resource-pack=false`. The pack is cosmetic only, so
 * we answer "accepted" and, half a second later, "loaded", without downloading anything.
 */
function acceptResourcePack(bot) {
  bot._client.removeAllListeners("add_resource_pack");
  bot._client.on("add_resource_pack", ({ uuid }) => {
    bot._client.write("resource_pack_receive", { uuid, result: 3 });
    setTimeout(() => {
      if (bot._client.state === "configuration") {
        bot._client.write("resource_pack_receive", { uuid, result: 0 });
      }
    }, 500);
  });
}

/** Connects and waits for the world, or throws with the kick reason. */
function connect() {
  return new Promise((resolve, reject) => {
    const bot = mineflayer.createBot({
      host: HOST,
      port: PORT,
      username: USER,
      auth,
      version: VERSION,
      hideErrors: true,
    });

    acceptResourcePack(bot);
    installTickEnd(bot);

    const timer = setTimeout(() => {
      bot.end();
      reject(new Error(`login at ${HOST}:${PORT} took longer than 90s`));
    }, 90_000);

    bot.once("spawn", () => {
      clearTimeout(timer);
      // Chunks arrive after the spawn packet; a scenario that digs immediately
      // would read "unknown" for every block.
      bot.waitForChunksToLoad().then(
        () => resolve(bot),
        () => resolve(bot),
      );
    });

    bot.on("kicked", (reason) => {
      clearTimeout(timer);
      reject(new Error(`kicked: ${plain(typeof reason === "string" ? reason : JSON.stringify(reason))}`));
    });

    bot.on("error", (error) => {
      clearTimeout(timer);
      reject(new Error(`connection error: ${error.message}`));
    });

    bot.on("end", (reason) => {
      clearTimeout(timer);
      reject(new Error(`connection closed: ${reason ?? "no reason"}`));
    });
  });
}

/**
 * Clears the stone platforms that `resetArena` scatters across the sky.
 *
 * <p>They live in NOT loaded chunks (x=200..1700, z≈200), so `/fill`
 * without `forceload` answers "not loaded" and does nothing — that is how the
 * platforms survived to the end of the suite and showed up for anyone who joined the
 * server. Each arena is 4 chunks, below Paper's limit; a single huge range
 * is rejected and fails silently.
 */
async function clearArenas(agent) {
  for (let i = 0; i <= 25; i++) {
    const x = 200 + i * 60;
    const y = 250;
    const z = 200;
    const corner = `${x - 2} ${z - 2} ${x + 16} ${z + 16}`;
    await agent.command(`forceload add ${corner}`, { settle: 700 });
    await agent.command(
      `execute positioned ${x} ${y} ${z} run minecraft:kill @e[type=item,distance=..30]`,
      { settle: 150 },
    );
    await agent.command(
      `execute positioned ${x} ${y} ${z} run minecraft:kill @e[type=!player,distance=..24]`,
      { settle: 150 },
    );
    await agent.fill(
      { x: x - 2, y: y - 8, z: z - 2 },
      { x: x + 16, y: y + 12, z: z + 16 },
      "air",
    );
    await agent.command(`forceload remove ${corner}`, { settle: 150 });
  }
  console.log("  · arenas cleared");
}

/**
 * Grants `grim.exempt` to the bot. Grim runs simulation and sets back any
 * fake client: the bot flies/teleports in creative and, without the exemption, is sent
 * back to the ground halfway through a scenario — the click on the workbench arrives out of reach
 * and the window never opens. The permission is by UUID because LuckPerms rejects names
 * with a hyphen (`nds-agent` is not a valid Minecraft username); the bot is OP, so
 * it can grant it to itself. If the plugin does not exist, the command just does nothing.
 */
async function exemptFromGrim(agent) {
  const uuid = agent.bot.player?.uuid ?? agent.bot.entity?.uuid;
  if (!uuid) return;
  await agent.command(`lp user ${uuid} permission set grim.exempt true`, {
    settle: 600,
  });
}

async function main() {
  console.log(`agent ${USER} → ${HOST}:${PORT} (client ${VERSION})`);
  const bot = await connect();
  console.log(
    `connected: ${bot.game.version?.minecraftVersion ?? "?"} | world ${bot.game.dimension} | health ${bot.health}`,
  );

  const agent = new Agent(bot);
  await exemptFromGrim(agent);
  const results = [];
  let failed = 0;

  for (const scenario of suite) {
    const started = Date.now();
    process.stdout.write(`\n▶ ${scenario.name}\n`);
    try {
      // 21 digs cost ~50s on this dev server (mineflayer's dig time is
      // computed at 2.3s for every pickaxe tier), so the drop scenario alone
      // needs ~3 minutes. The ceiling is a hang detector, not a budget.
      const limit = scenario.timeoutMs ?? 420_000;
      const detail = await Promise.race([
        scenario.run(agent),
        sleep(limit).then(() => {
          throw new Error(`scenario exceeded ${limit / 1000}s`);
        }),
      ]);
      const ms = Date.now() - started;
      results.push({ name: scenario.name, ok: true, ms, detail });
      console.log(`  ✔ ${detail} (${(ms / 1000).toFixed(1)}s)`);
    } catch (error) {
      failed++;
      const ms = Date.now() - started;
      results.push({ name: scenario.name, ok: false, ms, detail: error.message });
      console.log(`  ✘ ${error.message}`);
      // A dead bot cannot run the next scenario; a failed assertion can.
      if (agent.closed || !bot.entity) {
        console.log(`  ⚠ connection dropped (${agent.closed ?? "no entity"}); stopping the suite`);
        break;
      }
      // Leave the world in a known state for the next scenario.
      try {
        await agent.gamemode("creative");
        await agent.clearEffects();
      } catch {
        /* the next scenario resets its own arena anyway */
      }
    }
  }

  const passed = results.filter((result) => result.ok).length;
  console.log(`\n${passed}/${results.length} scenarios passed`);
  for (const result of results.filter((r) => !r.ok)) {
    console.log(`  ✘ ${result.name}: ${result.detail}`);
  }
  process.stdout.write(`RESULT ${JSON.stringify(results)}\n`);

  // Leave nothing behind: the arena is at y=250 and the bot was in creative.
  try {
    await agent.gamemode("creative");
    await agent.clearEffects();
  } catch {
    /* shutting down anyway */
  }
  if (!agent.closed && bot.entity) {
    try {
      await clearArenas(agent);
    } catch (error) {
      console.log(`  ⚠ arena cleanup failed: ${error.message}`);
    }
  }
  bot.quit();
  process.exit(failed === 0 ? 0 : 1);
}

main().catch((error) => {
  console.error(`failed: ${error.message}`);
  process.exit(1);
});
