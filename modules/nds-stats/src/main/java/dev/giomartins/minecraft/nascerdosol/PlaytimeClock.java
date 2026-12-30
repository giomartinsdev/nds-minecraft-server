package dev.giomartins.minecraft.nascerdosol;

import com.google.gson.Gson;
import com.google.gson.JsonParseException;
import com.google.gson.reflect.TypeToken;
import java.io.IOException;
import java.lang.reflect.Type;
import java.nio.charset.StandardCharsets;
import java.nio.file.AtomicMoveNotSupportedException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.StandardCopyOption;
import java.util.HashMap;
import java.util.Map;
import java.util.UUID;
import org.bukkit.Statistic;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.player.PlayerJoinEvent;
import org.bukkit.event.player.PlayerQuitEvent;
import org.bukkit.plugin.Plugin;

/**
 * Play time measured by the WALL CLOCK, not by the tick counter.
 *
 * <h2>Why the statistic undercounts</h2>
 *
 * <p>{@code minecraft:play_time} is incremented once per SERVER TICK. A server
 * that runs at 12 TPS instead of 20 increments it 12 times a second, so a player
 * who was online for an hour is credited ~36 minutes. The same document also
 * feeds the ranking, so the loss compounds: the busier the server, the fewer
 * hours everybody "played".
 *
 * <h2>Why seeding is not double counting</h2>
 *
 * <p>The first time this class sees a player it copies the EXISTING statistic
 * (ticks / 20) as the base, so nobody loses the hours they already had. From
 * that instant the statistic is ignored for that player and only the wall clock
 * grows: base + elapsed online. Adding both would count the same session twice,
 * which is why the seed is a one-time snapshot, not a running contribution.
 *
 * <h2>Why a file</h2>
 *
 * <p>The base has to survive a restart, otherwise the plugin would reseed from
 * the (under-counting) statistic on every boot and the drift would come back.
 * The file is small JSON keyed by uuid; it is folded and rewritten when a sweep
 * lands, on quit and on disable, so a crash loses at most the last interval.
 */
public final class PlaytimeClock implements Listener {

    private static final Gson GSON = new Gson();
    private static final Type FILE_TYPE = new TypeToken<Map<String, Long>>() {}.getType();

    private final Plugin plugin;
    private final Path file;

    /** uuid → seconds already credited (seed + finished sessions). */
    private final Map<String, Long> totals = new HashMap<>();
    /** uuid → wall-clock instant (ms) the current session started. */
    private final Map<String, Long> sessions = new HashMap<>();

    public PlaytimeClock(Plugin plugin, Path file) {
        this.plugin = plugin;
        this.file = file;
        load();
    }

    /**
     * Seeds the players already online when the plugin enables.
     *
     * <p>They will never fire {@link PlayerJoinEvent} for this login, so without
     * this pass their current session would start at 0 and only the next login
     * would be counted.
     */
    public void seedOnline() {
        for (Player player : plugin.getServer().getOnlinePlayers()) {
            join(player);
        }
    }

    @EventHandler(priority = EventPriority.MONITOR)
    public void onJoin(PlayerJoinEvent event) {
        join(event.getPlayer());
    }

    @EventHandler(priority = EventPriority.MONITOR)
    public void onQuit(PlayerQuitEvent event) {
        synchronized (this) {
            stop(event.getPlayer().getUniqueId());
        }
        persist();
    }

    /** Starts (or restarts) the wall-clock session of one player. */
    synchronized void join(Player player) {
        String id = player.getUniqueId().toString();
        if (!totals.containsKey(id)) {
            // The ONE read of the tick counter: from here on wall clock is truth.
            totals.put(id, (long) Stats.ticksToSeconds(
                    player.getStatistic(Statistic.PLAY_ONE_MINUTE)));
        }
        sessions.put(id, System.currentTimeMillis());
    }

    private void stop(UUID uuid) {
        String id = uuid.toString();
        Long start = sessions.remove(id);
        if (start != null) {
            totals.merge(id, elapsedSeconds(start, System.currentTimeMillis()), Long::sum);
        }
    }

    /**
     * Seconds this player has played, by wall clock.
     *
     * @param fallbackSeconds the file's {@code play_time / 20}, used ONLY to seed
     *     a player this class has never seen (offline since the deploy). It is
     *     never added on top of a tracked total.
     */
    synchronized long seconds(UUID uuid, long fallbackSeconds) {
        String id = uuid.toString();
        Long base = totals.get(id);
        if (base == null) {
            base = Math.max(0L, fallbackSeconds);
            totals.put(id, base);
        }
        Long start = sessions.get(id);
        return base + (start == null ? 0L : elapsedSeconds(start, System.currentTimeMillis()));
    }

    /** The profile path: the statistic is the seed, the wall clock is the answer. */
    long seconds(Player player) {
        return seconds(player.getUniqueId(),
                Stats.ticksToSeconds(player.getStatistic(Statistic.PLAY_ONE_MINUTE)));
    }

    /**
     * Folds live sessions into the totals and writes the file.
     *
     * <p>Folding resets each session's start to now, so calling this while the
     * player stays online does not double count: the elapsed part is moved into
     * {@code totals} exactly once. Safe from the async sweep thread.
     */
    public synchronized void persist() {
        long now = System.currentTimeMillis();
        for (Map.Entry<String, Long> entry : sessions.entrySet()) {
            long elapsed = elapsedSeconds(entry.getValue(), now);
            if (elapsed > 0) {
                totals.merge(entry.getKey(), elapsed, Long::sum);
                entry.setValue(now);
            }
        }
        write();
    }

    private void load() {
        if (!Files.isRegularFile(file)) {
            return;
        }
        try {
            String json = Files.readString(file, StandardCharsets.UTF_8);
            Map<String, Long> loaded = GSON.fromJson(json, FILE_TYPE);
            if (loaded == null) {
                return;
            }
            loaded.forEach((key, value) -> {
                if (key != null && value != null && value >= 0) {
                    totals.put(key, value);
                }
            });
        } catch (IOException | JsonParseException | NumberFormatException e) {
            plugin.getLogger().warning("playtime: cannot read " + file + ": " + e.getMessage());
        }
    }

    private void write() {
        try {
            Path parent = file.getParent();
            if (parent != null) {
                Files.createDirectories(parent);
            }
            Path tmp = file.resolveSibling(file.getFileName() + ".tmp");
            Files.writeString(tmp, GSON.toJson(totals), StandardCharsets.UTF_8);
            try {
                Files.move(tmp, file, StandardCopyOption.REPLACE_EXISTING,
                        StandardCopyOption.ATOMIC_MOVE);
            } catch (AtomicMoveNotSupportedException e) {
                Files.move(tmp, file, StandardCopyOption.REPLACE_EXISTING);
            }
        } catch (IOException e) {
            plugin.getLogger().warning("playtime: cannot write " + file + ": " + e.getMessage());
        }
    }

    /** Whole seconds between two instants, never negative. */
    static long elapsedSeconds(long startMs, long nowMs) {
        long delta = nowMs - startMs;
        return delta <= 0 ? 0L : delta / 1000L;
    }
}
