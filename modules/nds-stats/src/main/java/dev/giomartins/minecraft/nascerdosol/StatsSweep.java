package dev.giomartins.minecraft.nascerdosol;

import com.google.gson.Gson;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import com.google.gson.JsonParseException;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.stream.Stream;
import org.bukkit.plugin.Plugin;

/**
 * The statistics of EVERY player, read from the world files and sent in one batch.
 *
 * <h2>Why the files and not {@code Player#getStatistic}</h2>
 *
 * <p>The ranking needs everybody, and most of them are offline. Reading an offline
 * player through Paper re-reads {@code stats/<uuid>.json} from disk on EVERY call —
 * measured at ~3.5 ms each, times ~2,000 materials, times every player. That is
 * minutes of main thread and a frozen server, which is the exact thing this
 * feature must not do.
 *
 * <p>So it reads the FILE the server already keeps, and does it on an ASYNC
 * thread: plain file I/O, no Bukkit call, no tick, no inventory. The server does
 * not notice this class exists — the worst case of a failure is a ranking 15
 * minutes old.
 *
 * <h2>Why one batch</h2>
 *
 * <p>Fifty players would be fifty round trips and fifty transactions for ONE
 * portrait of the server. The API writes the batch in a single transaction: the
 * whole portrait lands, or none of it does.
 *
 * <h2>Why the numbers are summed from categories</h2>
 *
 * <p>{@code minecraft:custom} holds the aggregates ({@code play_time},
 * {@code mob_kills}, {@code deaths}, {@code walk_one_cm}, {@code player_kills}),
 * but mined blocks, used items and killed mobs live in SEPARATE categories keyed
 * by material/entity. The ranking's axis is the total, so the total is what is
 * summed here — the per-item lists stay where they belong, in the profile render
 * that reads them from Paper directly.
 */
public final class StatsSweep {

    private static final Gson GSON = new Gson();
    private static final String CUSTOM = "minecraft:custom";
    private static final String MINED = "minecraft:mined";
    private static final String USED = "minecraft:used";

    private final Plugin plugin;
    private final ApiClient api;
    private final long periodMillis;
    /** The wall-clock play timer, so a lagging tick does not shrink the hours. */
    private final PlaytimeClock clock;
    /** The server root (holds {@code usercache.json}); captured on the MAIN thread. */
    private final Path serverRoot;

    /** Guards against two overlapping runs: a slow POST must not stack. */
    private volatile boolean busy;

    /** Wall-clock instant the next sweep is due. Set on {@link #start()}. */
    private volatile long nextSweepMs;

    public StatsSweep(Plugin plugin, ApiClient api, long periodTicks, Path serverRoot,
            PlaytimeClock clock) {
        this.plugin = plugin;
        this.api = api;
        // Ticks → milliseconds at the nominal rate. This is the DESIRED interval:
        // the scheduler only checks "is it due yet", so a slow tick delays the
        // check but never stretches the interval by a factor of ten.
        this.periodMillis = Math.max(1L, periodTicks) * 50L;
        this.clock = clock;
        this.serverRoot = serverRoot;
    }

    /**
     * Checks the wall clock once a second and sweeps when the interval elapsed.
     *
     * <p>The old code passed {@code periodTicks} to {@code runTaskTimer}: under
     * lag the task fires after that many TICKS, which can be hours of real time
     * for a 15-minute period. The delay here is a fixed 60 seconds, and the
     * "due" test is real time, so the ranking is never older than one interval
     * plus one scheduler check.
     */
    public void start() {
        nextSweepMs = System.currentTimeMillis() + 60_000L;
        plugin.getServer().getScheduler().runTaskTimerAsynchronously(
                plugin, this::tick, 20L, 20L);
    }

    private void tick() {
        if (busy) {
            return;
        }
        long now = System.currentTimeMillis();
        if (!due(now, nextSweepMs)) {
            return;
        }
        nextSweepMs = now + periodMillis;
        sweep();
    }

    /** True when {@code now} reached the instant the sweep is due. */
    static boolean due(long nowMs, long nextDueMs) {
        return nowMs >= nextDueMs;
    }

    private void sweep() {
        if (busy) {
            return;
        }
        List<Dto.StatsPortrait> players = read();
        // Persist the folded play-time totals with every sweep: a crash loses at
        // most one interval, and the file never reseeds from the lagging ticks.
        if (clock != null) {
            clock.persist();
        }
        if (players.isEmpty()) {
            // A fresh world is legitimate, but so is a wrong path — and the two are
            // indistinguishable from the outside. One line says which it was, so the
            // next time this fails it is not silent.
            plugin.getLogger().warning("stats sweep found no player to send (root="
                    + serverRoot + "): ranking stays as it is");
            return;
        }
        busy = true;
        api.statsBatch(new Dto.StatsBatch(players)).whenComplete((answer, error) -> {
            try {
                if (error != null) {
                    // Not fatal: the next run sends a NEWER portrait anyway, so a
                    // retry would only deliver a staler one. One line in the log.
                    plugin.getLogger().warning("stats sweep failed ("
                            + players.size() + " players): " + error.getMessage());
                    return;
                }
                if (answer != null) {
                    plugin.getLogger().info("stats sweep: " + answer.players()
                            + " players, " + answer.changed() + " changed");
                }
            } finally {
                busy = false;
            }
        });
    }

    /** The portrait of everybody the world files can name. */
    private List<Dto.StatsPortrait> read() {
        Map<String, String> names = names();
        List<Dto.StatsPortrait> players = new ArrayList<>();
        for (Path file : statFiles()) {
            String fileName = file.getFileName().toString();
            String uuid = fileName.substring(0, fileName.length() - ".json".length()).toLowerCase();
            String name = names.get(uuid);
            if (name == null || name.isBlank()) {
                // No name in the user cache: nothing legible to draw in a ranking.
                continue;
            }
            try {
                String json = Files.readString(file, StandardCharsets.UTF_8);
                JsonObject root = GSON.fromJson(json, JsonObject.class);
                if (root == null) {
                    continue;
                }
                JsonElement stats = root.get("stats");
                if (stats == null || !stats.isJsonObject()) {
                    continue;
                }
                players.add(portrait(uuid, name, stats.getAsJsonObject(), clock));
            } catch (IOException | JsonParseException | IllegalStateException e) {
                // One bad file does not cost the whole portrait: the player is out
                // of THIS run and the next one tries again.
                plugin.getLogger().warning("stats sweep: ignoring " + fileName + ": " + e.getMessage());
            }
        }
        return players;
    }

    /**
     * One player, in the same vocabulary the API uses for a click.
     *
     * <p>Package-private and static so the numbers can be checked without a server.
     */
    static Dto.StatsPortrait portrait(String uuid, String name, JsonObject stats) {
        return portrait(uuid, name, stats, null);
    }

    /**
     * The same portrait, with the wall clock as the play-time source.
     *
     * <p>The file's {@code play_time} is TICKS (20 per second), like the
     * Statistic of the same name; dividing by 20 is the seed. When a clock is
     * given, its accumulator wins — and for an untracked offline player it seeds
     * itself from this same file value, so nobody loses the hours before the
     * deploy.
     */
    static Dto.StatsPortrait portrait(String uuid, String name, JsonObject stats,
            PlaytimeClock clock) {
        JsonObject custom = object(stats, CUSTOM);
        long fileSeconds = count(custom, "minecraft:play_time") / 20;
        long playSeconds = fileSeconds;
        if (clock != null) {
            try {
                playSeconds = clock.seconds(java.util.UUID.fromString(uuid), fileSeconds);
            } catch (IllegalArgumentException notAUuid) {
                // A synthetic/legacy file name: keep the tick-derived number.
            }
        }
        return new Dto.StatsPortrait(
                uuid,
                name,
                playSeconds,
                count(custom, "minecraft:mob_kills"),
                total(object(stats, MINED)),
                total(object(stats, USED)),
                count(custom, "minecraft:deaths"),
                count(custom, "minecraft:walk_one_cm"),
                count(custom, "minecraft:player_kills"));
    }

    private static JsonObject object(JsonObject parent, String key) {
        JsonElement element = parent.get(key);
        return element != null && element.isJsonObject() ? element.getAsJsonObject() : new JsonObject();
    }

    private static long count(JsonObject parent, String key) {
        JsonElement element = parent.get(key);
        if (element == null || !element.isJsonPrimitive()) {
            return 0L;
        }
        return element.getAsLong();
    }

    /** One axis total: every material/entity of the category added up. */
    private static long total(JsonObject category) {
        long sum = 0L;
        for (Map.Entry<String, JsonElement> entry : category.entrySet()) {
            JsonElement value = entry.getValue();
            if (value != null && value.isJsonPrimitive()) {
                sum += value.getAsLong();
            }
        }
        return sum;
    }

    /**
     * uuid → name, from the {@code usercache.json} the server maintains.
     *
     * <p>It is the ONLY name source for an offline player: the stats file carries
     * no name at all. A player who never entered since the cache was written stays
     * out of the ranking — without a name there is nothing to draw.
     *
     * <p>The file lives in the SERVER ROOT, beside the {@code world} folder — not
     * inside it. Looking for it under the world found nothing on the first real
     * run, and the whole sweep went blind while the log looked almost healthy.
     */
    private Map<String, String> names() {
        Path cache = serverRoot.resolve("usercache.json");
        Map<String, String> names = new HashMap<>();
        try {
            String json = Files.readString(cache, StandardCharsets.UTF_8);
            JsonElement root = GSON.fromJson(json, JsonElement.class);
            if (root == null || !root.isJsonArray()) {
                return names;
            }
            for (JsonElement element : root.getAsJsonArray()) {
                if (!element.isJsonObject()) {
                    continue;
                }
                JsonObject entry = element.getAsJsonObject();
                String uuid = string(entry, "uuid");
                String name = string(entry, "name");
                if (uuid != null && name != null) {
                    names.put(uuid.toLowerCase(), name);
                }
            }
        } catch (IOException | JsonParseException e) {
            // The cache is a vanilla file, so this means a permission problem or a
            // world that never had a player. Loud, because the sweep is blind
            // without it and silence would look like "the ranking is fine".
            plugin.getLogger().warning("stats sweep: cannot read " + cache + ": " + e.getMessage());
        }
        return names;
    }

    private static String string(JsonObject object, String key) {
        JsonElement element = object.get(key);
        return element == null || !element.isJsonPrimitive() ? null : element.getAsString();
    }

    /**
     * The stats files, whichever layout this game version uses.
     *
     * <p>Paper moved per-player data under {@code world/players/} at some point,
     * and the live server has {@code world/players/stats}. Vanilla and older builds
     * have {@code world/stats}. Looking at both costs one existence check and
     * survives either version — a hardcoded path would silently sweep zero players
     * on the other one.
     */
    private List<Path> statFiles() {
        Path world = serverRoot.resolve("world");
        for (String candidate : new String[] {"players/stats", "stats"}) {
            Path dir = world.resolve(candidate);
            if (!Files.isDirectory(dir)) {
                continue;
            }
            try (Stream<Path> files = Files.list(dir)) {
                return files
                        .filter(path -> path.getFileName().toString().endsWith(".json"))
                        .toList();
            } catch (IOException e) {
                plugin.getLogger().warning("stats sweep: cannot list " + dir + ": " + e.getMessage());
            }
        }
        return List.of();
    }

    /** Only for the log: the folder being swept, without any player data. */
    @Override
    public String toString() {
        return "StatsSweep[" + serverRoot + ", every " + (periodMillis / 60_000L) + "min]";
    }
}
