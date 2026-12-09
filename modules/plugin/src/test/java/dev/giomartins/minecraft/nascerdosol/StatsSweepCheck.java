package dev.giomartins.minecraft.nascerdosol;

import com.google.gson.JsonObject;
import com.google.gson.JsonParser;
import java.io.IOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.List;
import java.util.stream.Stream;

/**
 * Self-check for the sweep's arithmetic. No framework, no server, no network.
 *
 * <pre>
 *   mvn -q -o test-compile
 *   mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
 *   java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
 *       dev.giomartins.minecraft.nascerdosol.StatsSweepCheck /caminho/do/mundo
 * </pre>
 *
 * <p>What is at risk: the whole ranking. The sweep does not ask Paper for a
 * number — it re-derives the number from the file Paper wrote, and three things
 * there are easy to get silently wrong:
 *
 * <ol>
 *   <li>{@code play_time} is in TICKS (20 per second), despite the name of the
 *       Statistic it comes from. Dividing by 60 turns 18h into 3 years.</li>
 *   <li>{@code minecraft:mined}/{@code used} are categories keyed by material, not
 *       totals. Reading only {@code minecraft:custom} makes every block and item
 *       axis zero — a ranking that looks empty instead of wrong.</li>
 *   <li>{@code usercache.json} is the only name source for an offline player. A
 *       uuid that does not match the cache by exact lowercase fails to join.</li>
 * </ol>
 *
 * <p>With a world folder as an argument it runs over the REAL files and prints what
 * it found; with none it checks the arithmetic on a synthetic document. Both are
 * useful: the synthetic one proves the rules, the real one proves the rules match
 * this server's files.
 */
public final class StatsSweepCheck {

    public static void main(String[] args) throws IOException {
        synthetic();
        if (args.length > 0) {
            real(Path.of(args[0]));
        }
        System.out.println("StatsSweepCheck ok");
    }

    /** The three traps, on a document shaped like vanilla's. */
    private static void synthetic() {
        JsonObject stats = JsonParser.parseString("""
                {
                  "minecraft:custom": {
                    "minecraft:play_time": 100000,
                    "minecraft:mob_kills": 7,
                    "minecraft:deaths": 3,
                    "minecraft:walk_one_cm": 12345,
                    "minecraft:player_kills": 2,
                    "minecraft:jump": 999
                  },
                  "minecraft:mined": { "minecraft:stone": 40, "minecraft:dirt": 2 },
                  "minecraft:used": { "minecraft:bread": 5 },
                  "minecraft:killed": { "minecraft:zombie": 7 }
                }
                """).getAsJsonObject();

        Dto.StatsPortrait portrait = StatsSweep.portrait("uuid-1", "Alex", stats);

        // Ticks, not minutes: 100000 / 20 = 5000 seconds.
        same("play_seconds", 5000L, portrait.playSeconds());
        // The mined axis is the SUM of the category, not one entry.
        same("blocks_mined", 42L, portrait.blocksMined());
        same("items_used", 5L, portrait.itemsUsed());
        same("mobs_killed", 7L, portrait.mobsKilled());
        same("deaths", 3L, portrait.deaths());
        same("distance_cm", 12345L, portrait.distanceCm());
        same("players_killed", 2L, portrait.playersKilled());

        // A document with no stats at all (a brand-new player): zeros, not a crash.
        Dto.StatsPortrait empty = StatsSweep.portrait("uuid-2", "Bia", new JsonObject());
        same("empty play_seconds", 0L, empty.playSeconds());
        same("empty blocks_mined", 0L, empty.blocksMined());

        // A category that is not an object (corrupt file): still zeros.
        JsonObject weird = JsonParser.parseString("""
                { "minecraft:custom": 5, "minecraft:mined": "nope" }
                """).getAsJsonObject();
        same("corrupt play_seconds", 0L, StatsSweep.portrait("uuid-3", "Caio", weird).playSeconds());

        // The sweep is due on WALL CLOCK. Counting ticks made a 15-minute
        // interval become hours on a server running at 5 TPS.
        if (!StatsSweep.due(1_000L, 1_000L)) {
            fail("sweep must be due at its instant");
        }
        if (StatsSweep.due(999L, 1_000L)) {
            fail("sweep must not be due before its instant");
        }
        // Wall-clock seconds between two instants, clamped at zero.
        same("elapsed seconds", 90L, PlaytimeClock.elapsedSeconds(1_000L, 91_000L));
        same("elapsed clamp", 0L, PlaytimeClock.elapsedSeconds(5_000L, 1_000L));
    }

    /**
     * The same rules against the files of a real server.
     *
     * <p>The argument is the SERVER ROOT (the folder holding {@code world/} and
     * {@code usercache.json}), which is what the plugin captures at enable.
     *
     * <p>Prints the totals it derived so a human can compare against the profile
     * screen of one of the players — the numbers must agree, since both come from
     * the same file (one via Paper, one via this class).
     */
    private static void real(Path serverRoot) throws IOException {
        Path world = serverRoot.resolve("world");
        Path dir = null;
        for (String candidate : new String[] {"players/stats", "stats"}) {
            Path probe = world.resolve(candidate);
            if (Files.isDirectory(probe)) {
                dir = probe;
                break;
            }
        }
        if (dir == null) {
            fail("no stats folder under " + world);
        }
        // The name source: without this file the sweep can read every number and
        // still send nobody.
        Path cache = serverRoot.resolve("usercache.json");
        if (!Files.isRegularFile(cache)) {
            fail("no usercache.json in " + serverRoot + " (the sweep would go blind)");
        }
        List<Path> files;
        try (Stream<Path> list = Files.list(dir)) {
            files = list.filter(p -> p.getFileName().toString().endsWith(".json")).toList();
        }
        if (files.isEmpty()) {
            fail("no stats file in " + dir);
        }

        System.out.println("== " + files.size() + " stats files in " + dir);
        long totalSeconds = 0;
        int withPlay = 0;
        for (Path file : files) {
            JsonObject root = JsonParser.parseString(Files.readString(file)).getAsJsonObject();
            JsonObject stats = root.has("stats") && root.get("stats").isJsonObject()
                    ? root.getAsJsonObject("stats")
                    : new JsonObject();
            String uuid = file.getFileName().toString().replace(".json", "");
            Dto.StatsPortrait portrait = StatsSweep.portrait(uuid, "?", stats);
            // A read of a real file must never produce a negative axis: a negative
            // number in the ranking is a bug the database would happily store.
            for (long value : new long[] {portrait.playSeconds(), portrait.mobsKilled(),
                    portrait.blocksMined(), portrait.itemsUsed(), portrait.deaths(),
                    portrait.distanceCm(), portrait.playersKilled()}) {
                if (value < 0) {
                    fail(file.getFileName() + " produced a negative axis: " + value);
                }
            }
            totalSeconds += portrait.playSeconds();
            if (portrait.playSeconds() > 0) {
                withPlay++;
            }
        }
        if (withPlay == 0) {
            fail("every file has zero play_time: the key or the ticks rule is wrong");
        }

        // The join that failed on the first real run: the stats files carry no name,
        // so the sweep is blind unless every UUID finds its name in the cache.
        java.util.Map<String, String> names = new java.util.HashMap<>();
        com.google.gson.JsonArray cacheRoot =
                JsonParser.parseString(Files.readString(cache)).getAsJsonArray();
        for (com.google.gson.JsonElement element : cacheRoot) {
            JsonObject entry = element.getAsJsonObject();
            names.put(entry.get("uuid").getAsString().toLowerCase(),
                    entry.get("name").getAsString());
        }
        int named = 0;
        for (Path file : files) {
            String uuid = file.getFileName().toString().replace(".json", "").toLowerCase();
            if (names.containsKey(uuid)) {
                named++;
            }
        }
        if (named == 0) {
            fail("no stats file matches a name in " + cache + " (the sweep would send nobody)");
        }

        System.out.println("   " + withPlay + " files with play_time, "
                + named + " of " + files.size() + " named, " + (totalSeconds / 3600) + "h total");
    }

    private static void same(String what, long want, long got) {
        if (want != got) {
            fail(what + " = " + got + ", expected " + want);
        }
    }

    private static void fail(String message) {
        throw new AssertionError(message);
    }
}
