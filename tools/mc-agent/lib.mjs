/**
 * Small, boring helpers over mineflayer.
 *
 * <p>The agent is a REAL client: it logs in with a name, receives chunks and
 * sends clicks. That is the only way to exercise a `BlockBreakEvent` — a unit
 * test can call the engine, but it cannot prove that a real pickaxe swing at a
 * real wall breaks 3×3.
 *
 * <p>Everything here is intentionally sequential: the server applies commands on
 * its main thread, and firing ten `/fill`s in the same tick is how a test suite
 * becomes flaky. `command()` throttles, waits for the feedback and returns the
 * text the server sent back.
 */

export const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

/**
 * Sends `tick_end` after every movement packet — the difference between a bot
 * that lives and a bot that is kicked ~1.5s after spawn.
 *
 * <p>Minecraft 26.3 added a rule in `handleMovePlayer`: at most ONE
 * position-bearing packet per client tick, and the counter is reset only by the
 * serverbound `client_tick_end` packet. Real clients (1.21.2+) send it every
 * tick; mineflayer never does, so the second idle position packet is read as
 * cheating and the connection dies with `invalid_player_movement`.
 *
 * <p>ViaVersion/ViaBackwards translates the world and the packets fine — this is
 * the one packet it cannot invent on the client's behalf. Upstream:
 * ViaBackwards#1362, mineflayer#4189. The wrapper is installed before login so
 * the very first movement packet already carries its tick_end.
 *
 * <p>`tick_end` goes BEFORE and AFTER the move (2026-12-04). With GrimAC on the
 * server, `move, move, tick_end` reaches Paper in that order — the second move
 * finds `receivedPositionThisTick = true` and the connection dies with
 * `multiplayer.disconnect.invalid_player_movement` in ~1s. In practice
 * `tick_end` is only applied after the batch of moves; closing the tick on both
 * sides of the move leaves the counter at zero regardless of batching.
 * Measured on 2026-12-04, Grim 2.3.75-e42fa43.
 */
export function installTickEnd(bot) {
  // The server sends CraftEngine's resource pack in the configuration phase and
  // ONLY continues login when the client answers. mineflayer does not answer
  // by itself: without this the bot gets stuck at "Sending configuration packets..."
  // and never reaches spawn. A real player sees the prompt and accepts; the bot accepts.
  bot.on("resourcePack", () => bot.acceptResourcePack());

  // 1.20.5+ sends the pack in the CONFIGURATION phase (`add_resource_pack`) and only
  // finishes login when the client answers. mineflayer's `acceptResourcePack()`
  // only covers the play-phase pack: without this answer the bot gets
  // stuck receiving keep_alive and never reaches spawn. 3 = accepted, 0 = loaded.
  bot._client.on("packet", (data, meta) => {
    if (meta.state !== "configuration" || meta.name !== "add_resource_pack") return;
    const uuid = data.uuid;
    bot._client.write("resource_pack_receive", { uuid, result: 3 });
    setTimeout(() => {
      bot._client.write("resource_pack_receive", { uuid, result: 0 });
    }, 500);
  });

  const raw = bot._client.write.bind(bot._client);
  let inside = false;
  let lastPositionAt = 0;
  let pending = null;
  let pendingTimer = null;

  const sendMove = (name, data) => {
    // The tick closes before and after the move. The server only needs to see
    // a tick_end between two position packets; sending both sides survives
    // PacketEvents batching a whole burst and replaying it in another order.
    raw("tick_end", {});
    const result = raw(name, data);
    raw("tick_end", {});
    return result;
  };

  const flushPending = () => {
    pendingTimer = null;
    if (!pending || bot._client.ended) return;
    const { name, data } = pending;
    pending = null;
    lastPositionAt = Date.now();
    sendMove(name, data);
  };

  bot._client.write = (name, data) => {
    if (inside) {
      return raw(name, data);
    }
    inside = true;
    try {
      if (name === "position" || name === "position_look") {
        // One position-bearing packet per slot, spaced over a server tick: the
        // client sends ~20/s and PacketEvents reorders a burst, which makes the
        // second move arrive before the tick_end and kills the connection with
        // `invalid_player_movement`. Extra moves are coalesced (latest wins),
        // never dropped, so the server still sees the real position.
        const now = Date.now();
        const wait = lastPositionAt + 80 - now;
        if (wait > 0) {
          pending = { name, data };
          pendingTimer ??= setTimeout(flushPending, wait);
          return undefined;
        }
        lastPositionAt = now;
        return sendMove(name, data);
      }
      if (name === "look") {
        return sendMove(name, data);
      }
      return raw(name, data);
    } finally {
      inside = false;
    }
  };
}

const ANSI = /\u001b\[[0-9;]*m/g;
const SECTION = /§./g;

export function plain(text) {
  return String(text).replace(ANSI, "").replace(SECTION, "").trim();
}

export class Agent {
  constructor(bot) {
    this.bot = bot;
    this.buffer = [];
    /**
     * Why the connection died, if it did. `bot.chat()` on a dead connection is
     * a silent no-op, so without this a kick turns every remaining scenario
     * into "no response" and hides the real reason (measured: a second login
     * with the same username kicked the first and produced 13 fake failures).
     */
    this.closed = null;
    bot.on("end", (reason) => {
      this.closed ??= reason || "connection closed by the server";
    });
    bot.on("kicked", (reason) => {
      this.closed ??= plain(typeof reason === "string" ? reason : JSON.stringify(reason));
    });
    this.lastCommandAt = 0;
    /** When the last full chunk arrived; used by `waitChunksSettled`. */
    this.lastChunkAt = 0;
    /** How long the server needs to settle after a command, in ms. */
    this.settle = 220;
    bot._client.on("packet", (_data, meta) => {
      if (meta.name === "map_chunk" || meta.name === "unload_chunk") {
        this.lastChunkAt = Date.now();
      }
    });
    bot.on("message", (message) => {
      this.buffer.push({ at: Date.now(), text: plain(message.toString()) });
    });
  }

  /**
   * Waits until the server STOPS streaming chunks.
   *
   * <p>`bot.waitForChunksToLoad()` resolves when the client's own queue drains,
   * not when the server is done: after a teleport the server keeps sending the
   * whole view distance for seconds (measured: 473 chunks over ~5 s). A late
   * full `map_chunk` overwrites whatever `/fill` had put in the client's copy,
   * so a wall built right after the teleport "disappears" mid-test and the
   * miner only breaks the one or two blocks it managed to hit first.
   */
  async waitChunksSettled(quietMs = 800, timeout = 20_000) {
    const started = Date.now();
    while (Date.now() - started < timeout) {
      if (Date.now() - this.lastChunkAt >= quietMs) {
        return;
      }
      await sleep(100);
    }
  }

  /** Sends a command and returns the lines the server answered with. */
  async command(raw, options = {}) {
    if (this.closed) {
      throw new Error(`bot disconnected (${this.closed}); "${raw}" was not sent`);
    }
    const { settle = this.settle, expect = null, timeout = 6000, drain = settle } =
      options;
    // Chat/command spam is a real kick reason; keep a floor between packets.
    const wait = this.lastCommandAt + settle - Date.now();
    if (wait > 0) {
      await sleep(wait);
    }
    this.buffer = [];
    this.lastCommandAt = Date.now();
    this.bot.chat(raw.startsWith("/") ? raw : `/${raw}`);
    const started = Date.now();
    while (Date.now() - started < (expect ? timeout : settle)) {
      await sleep(40);
      if (expect && this.buffer.some((line) => expect.test(line.text))) {
        // Some answers are several lines (`efeitos` prints a header and one
        // line per ability) and arrive in the same burst: wait for the burst to
        // finish instead of returning only the line that matched.
        await sleep(drain);
        break;
      }
    }
    const lines = this.buffer.map((line) => line.text);
    this.buffer = [];
    return lines;
  }

  /** Runs several commands in order and returns every line. */
  async commands(...list) {
    const out = [];
    for (const command of list) {
      out.push(...(await this.command(command)));
    }
    return out;
  }

  /** A command whose answer matters; fails loudly when nothing matches. */
  async ask(raw, pattern, timeout = 6000) {
    const lines = await this.command(raw, { expect: pattern, timeout });
    const hit = lines.find((line) => pattern.test(line));
    if (hit === undefined) {
      throw new Error(`no response to "${raw}" (expected ${pattern}):\n  ${lines.join("\n  ")}`);
    }
    return hit;
  }

  /**
   * Target by NAME, never by `@s`: the dev server (Paper 26.3) refuses `@s` for
   * `/clear` — "Could not find player @s!" — and the bot's inventory then keeps
   * every leftover from the previous scenario, which silently poisons every
   * item count. Measured, not guessed.
   */
  get me() {
    return this.bot.username;
  }

  async gamemode(mode) {
    await this.command(`gamemode ${mode} ${this.me}`);
  }

  async tp(x, y, z) {
    // Namespaced: the bare `/tp` is handled by a plugin that announces
    // "Teleporting..." and silently drops back-to-back teleports (measured:
    // positions stopped changing mid-sweep). `minecraft:tp` is immediate and
    // every call lands.
    await this.command(`minecraft:tp ${this.me} ${x} ${y} ${z}`);
  }

  /** A build command whose failure means the test is measuring nothing. */
  async build(raw) {
    const lines = await this.command(raw, { settle: 420 });
    const text = lines.join(" ");
    if (/not loaded|outside of (this )?world|Too large|Unknown|Incorrect argument|does not have property|Expected|not a container/i.test(text)) {
      throw new Error(`${raw} failed: ${text}`);
    }
    return text;
  }

  async fill(from, to, block) {
    return this.build(
      `fill ${from.x} ${from.y} ${from.z} ${to.x} ${to.y} ${to.z} ${block}`,
    );
  }

  async setblock(pos, block) {
    return this.build(`setblock ${pos.x} ${pos.y} ${pos.z} ${block}`);
  }

  async give(item, count = 1) {
    // `/give` belongs to EssentialsX on the server and its parser is legacy: it does not accept
    // components (`potion[potion_contents=...]`) and answers "Unknown item
    // name". The vanilla command is still accessible with a namespace.
    await this.command(`minecraft:give ${this.me} ${item} ${count}`, { settle: 320 });
  }

  /** Empties the inventory; throws if the server did not confirm it. */
  async clear() {
    // `/clear` on the server belongs to SIR: it clears the CHAT ("Chat has been cleared"),
    // not the inventory. Without the namespace the bot kept a full inventory
    // from previous scenarios and held Minepacks' backpack in hand.
    const lines = await this.command(`minecraft:clear ${this.me}`, { settle: 420 });
    const text = lines.join(" ");
    if (!/Removed|Cleared|removing|No items were found/i.test(text)) {
      throw new Error(`clear did not work: ${text || "(no response)"}`);
    }
  }

  async effect(effect, seconds = 600, amplifier = 0) {
    await this.command(`effect give ${this.me} ${effect} ${seconds} ${amplifier}`);
  }

  async clearEffects() {
    await this.command(`effect clear ${this.me}`);
  }

  async heal() {
    await this.command(`effect give ${this.me} instant_health 1 5`);
  }

  /**
   * Waits about `ticks` game ticks of wall-clock time.
   *
   * <p>Deliberately NOT `bot.waitForTicks`: that promise depends on the client
   * receiving tick packets, and a 26.3 server behind ViaBackwards does not
   * always deliver them — the agent then dies on "Timeout waiting for 5 ticks
   * after 5250ms" in the middle of a scenario. The scenarios only need "wait a
   * little for the world to settle", which is wall-clock.
   */
  async waitTicks(ticks) {
    await sleep(ticks * 50 + 100);
  }

  /** Looks at the centre of a block. */
  async look(pos) {
    const { Vec3 } = await import("vec3");
    await this.bot.lookAt(new Vec3(pos.x + 0.5, pos.y + 0.5, pos.z + 0.5), true);
  }

  blockAt(pos) {
    const { Vec3 } = this.vec3();
    return this.bot.blockAt(new Vec3(pos.x, pos.y, pos.z));
  }

  /** The block name at a position ("air" when unloaded/empty). */
  nameAt(pos) {
    const block = this.blockAt(pos);
    return block ? block.name : "unknown";
  }

  vec3() {
    // `vec3` is a transitive dependency of mineflayer; require it lazily so the
    // import does not pin the agent to a version.
    return { Vec3: this.bot.entity.position.constructor };
  }

  /** Digs one block, looking at it first (what a player does). */
  async dig(pos) {
    const block = this.blockAt(pos);
    if (!block) {
      throw new Error(`block not loaded at ${pos.x},${pos.y},${pos.z}`);
    }
    if (block.name === "air" || block.name === "cave_air") {
      return false;
    }
    // mineflayer's default dig face is always TOP, which is not what a player
    // does: a player mines the face they can see. The plugin decides the 3×3
    // plane from that face, so the agent has to send the same one a client
    // would — the dominant axis of the eye→block delta.
    const face = this.faceToward(pos).vector;
    try {
      await this.bot.dig(block, true, face);
    } catch (error) {
      // The plugin can break the block in the middle of the animation (Haste/custom speed) and
      // mineflayer aborts with "Digging aborted". If the block became air, the swing
      // worked; only propagate the error when the world disagrees.
      const now = this.blockAt(pos);
      if (!now || now.name === "air" || now.name === "cave_air") {
        return true;
      }
      throw error;
    }
    return true;
  }

  /**
   * The face of `pos` that the player is looking at.
   *
   * <p>Returns both the axis vector mineflayer's `dig()` expects and the
   * protocol index of the face (0 down, 1 up, 2 north, 3 south, 4 west,
   * 5 east) used by the raw `block_dig` packet.
   */
  faceToward(pos) {
    const { Vec3 } = this.vec3();
    const eye = this.bot.entity.position.offset(0, 1.62, 0);
    const centre = new Vec3(pos.x + 0.5, pos.y + 0.5, pos.z + 0.5);
    const d = eye.minus(centre);
    const axis = [
      ["x", Math.abs(d.x)],
      ["y", Math.abs(d.y)],
      ["z", Math.abs(d.z)],
    ].sort((a, b) => b[1] - a[1])[0][0];
    const sign = Math.sign(d[axis]) || 1;
    const vector = { x: 0, y: 0, z: 0 };
    vector[axis] = sign;
    const index = axis === "y"
      ? (sign > 0 ? 1 : 0)
      : axis === "z"
        ? (sign > 0 ? 3 : 2)
        : (sign > 0 ? 5 : 4);
    return { vector, index };
  }

  /**
   * Breaks a block by sending the dig packets itself, then confirms with the
   * world that the block is gone (and retries up to three times).
   *
   * <p>Why not `bot.dig`: mineflayer computes the break time from the block
   * registry of the CLIENT protocol (1.21.4 here) and gets 2.3s for iron ore
   * with ANY pickaxe, Haste included — it ignores the tool tier. A real player
   * with the same tool breaks it in a fraction of that, so waiting the wrong
   * 2.3s per block turns a 63-block sample into five minutes. The server does
   * its own accounting (drops come from the tool it sees in hand), and the
   * confirmation keeps the sample honest: a block that survives is retried, not
   * counted.
   */
  async digFast(pos) {
    for (let attempt = 0; attempt < 4; attempt++) {
      const block = this.blockAt(pos);
      if (!block) {
        throw new Error(`block not loaded at ${pos.x},${pos.y},${pos.z}`);
      }
      if (block.name === "air" || block.name === "cave_air") {
        // Not a break. Returning true here made a wall the client had not seen
        // yet ("air" in its stale chunk copy) count as 21 mined blocks with
        // zero drops, and the drop test reported the ability as broken.
        return false;
      }
      const face = this.faceToward(pos).index;
      const location = { x: pos.x, y: pos.y, z: pos.z };
      this.bot._client.write("block_dig", { status: 0, location, face });
      await sleep(140);
      this.bot._client.write("block_dig", { status: 2, location, face });
      // Wait for the SERVER's block update instead of assuming a fixed delay:
      // the packet that confirms the break is what tells us the dig landed.
      const deadline = Date.now() + 900;
      while (Date.now() < deadline) {
        await sleep(60);
        const now = this.blockAt(pos);
        if (!now || now.name === "air" || now.name === "cave_air") {
          return true;
        }
      }
    }
    const after = this.blockAt(pos);
    return !after || after.name === "air" || after.name === "cave_air";
  }

  /** Counts an item across the inventory, by minecraft name. */
  count(name) {
    return this.bot.inventory
      .items()
      .filter((item) => item.name === name)
      .reduce((total, item) => total + item.count, 0);
  }

  /** Waits until the inventory contains `name`, or times out. */
  async awaitItem(name, timeout = 3000) {
    const started = Date.now();
    while (Date.now() - started < timeout) {
      if (this.count(name) > 0) {
        return true;
      }
      await sleep(100);
    }
    return false;
  }

  async equipByName(name) {
    const item = this.bot.inventory.items().find((candidate) => candidate.name === name);
    if (!item) {
      throw new Error(`item ${name} is not in the inventory`);
    }
    await this.bot.equip(item, "hand");
  }

  /** Drinks/eats the held item and waits for the server to finish it. */
  async consume() {
    await this.bot.consume();
    await sleep(400);
  }

  /** Holds the item and uses it (right click in the air). */
  async use() {
    this.bot.activateItem();
    await sleep(120);
  }

  /** Right-clicks a block while holding the current item. */
  async useOn(pos) {
    const block = this.blockAt(pos);
    if (!block) {
      throw new Error(`block not loaded at ${pos.x},${pos.y},${pos.z}`);
    }
    await this.look(pos);
    await this.bot.activateBlock(block);
    await sleep(200);
  }
}

export function assert(condition, message) {
  if (!condition) {
    throw new Error(message);
  }
}

export function equal(actual, expected, message) {
  if (actual !== expected) {
    throw new Error(`${message} (expected ${expected}, got ${actual})`);
  }
}

/** Extracts the first integer that follows `label` in a line. */
export function numberAfter(line, label) {
  const index = line.indexOf(label);
  if (index < 0) {
    return null;
  }
  const match = line.slice(index + label.length).match(/-?\d+(?:[.,]\d+)?/);
  return match ? Number(match[0].replace(",", ".")) : null;
}
