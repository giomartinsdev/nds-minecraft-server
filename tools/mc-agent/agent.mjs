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
  console.error(`cenário desconhecido: ${selected.join(", ")}`);
  console.error(`disponíveis: ${scenarios.map((s) => s.name).join(", ")}`);
  process.exit(2);
}

/**
 * Fecha a fase de configuração apesar do pacote do CraftEngine.
 *
 * <p>O plugin de resource pack do mineflayer responde `ACCEPTED` e
 * `SUCCESSFULLY_LOADED` no mesmo tick. Neste servidor (CraftEngine + Via) o
 * `finish_configuration` só chega quando o "loaded" vem depois do "accepted";
 * no mesmo tick o login fica parado em `configuration` até o timeout. Recusar
 * o pacote derruba a conexão com `multiplayer.requiredTexturePrompt.disconnect`
 * mesmo com `require-resource-pack=false`. O pacote é só cosmético, então
 * respondemos "aceito" e, meio segundo depois, "carregado", sem baixar nada.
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
      reject(new Error(`login em ${HOST}:${PORT} demorou mais de 90s`));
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
      reject(new Error(`kickado: ${plain(typeof reason === "string" ? reason : JSON.stringify(reason))}`));
    });

    bot.on("error", (error) => {
      clearTimeout(timer);
      reject(new Error(`erro de conexão: ${error.message}`));
    });

    bot.on("end", (reason) => {
      clearTimeout(timer);
      reject(new Error(`conexão encerrada: ${reason ?? "sem motivo"}`));
    });
  });
}

/**
 * Apaga as plataformas de pedra que `resetArena` espalha pelo céu.
 *
 * <p>Elas vivem em chunks NÃO carregados (x=200..1700, z≈200), então `/fill`
 * sem `forceload` responde "not loaded" e não faz nada — foi assim que as
 * plataformas sobreviveram ao fim do suite e apareceram para quem entrou no
 * servidor. Por arena é 4 chunks, abaixo do limite do Paper; uma range só
 * grande é recusada e falha em silêncio.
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
  console.log("  · arenas limpas");
}

/**
 * Dá `grim.exempt` ao bot. O Grim roda simulação e dá setback em qualquer
 * cliente fake: o bot voa/teleporta em creative e, sem a isenção, é devolvido
 * para o chão no meio de um cenário — o clique na bancada chega fora de alcance
 * e a janela nunca abre. A permissão é por UUID porque o LuckPerms recusa nomes
 * com hífen (`nds-agent` não é username válido do Minecraft); o bot é OP, então
 * pode se autoconceder. Se o plugin não existir, o comando só não faz nada.
 */
async function exemptFromGrim(agent) {
  const uuid = agent.bot.player?.uuid ?? agent.bot.entity?.uuid;
  if (!uuid) return;
  await agent.command(`lp user ${uuid} permission set grim.exempt true`, {
    settle: 600,
  });
}

async function main() {
  console.log(`agente ${USER} → ${HOST}:${PORT} (cliente ${VERSION})`);
  const bot = await connect();
  console.log(
    `conectado: ${bot.game.version?.minecraftVersion ?? "?"} | mundo ${bot.game.dimension} | vida ${bot.health}`,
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
          throw new Error(`o cenário passou de ${limit / 1000}s`);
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
        console.log(`  ⚠ conexão caiu (${agent.closed ?? "sem entidade"}); parando o suite`);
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
  console.log(`\n${passed}/${results.length} cenários passaram`);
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
      console.log(`  ⚠ limpeza das arenas falhou: ${error.message}`);
    }
  }
  bot.quit();
  process.exit(failed === 0 ? 0 : 1);
}

main().catch((error) => {
  console.error(`falhou: ${error.message}`);
  process.exit(1);
});
