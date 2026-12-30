package dev.giomartins.minecraft.nascerdosol;

import java.util.Map;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.atomic.AtomicLong;

/**
 * Drops out-of-order responses and remembers the last screen drawn.
 *
 * <p>Every request gets a per-player sequence number; only the response for the
 * newest number is applied. Without it, two fast clicks whose responses arrive
 * swapped draw the OLD click's menu on top of the new one — and the player sees
 * a poll count that is no longer theirs.
 *
 * <p>The last screen lives here (and not in a plugin field) for the same
 * reason: it is per-player state that dies with the connection, and it is what
 * sends a chat prompt answer back to the screen that asked the question.
 *
 * <p>The map is concurrent because a {@code CompletableFuture} may complete on
 * the HttpClient thread (before the {@code runTask}); increments happen on the
 * main thread, reads do not.
 *
 * <p>Leak safety: entries are removed on disconnect, and any entry untouched for
 * {@link #TTL_MILLIS} is pruned by {@link #begin}. A player who vanishes without
 * a quit event (server kill, proxy hiccup) therefore cannot grow the map
 * forever.
 */
final class Pending {

    /** State older than this belongs to nobody: the player is long gone. */
    private static final long TTL_MILLIS = 10 * 60_000L;

    private static final class State {
        private final AtomicLong sequence = new AtomicLong();
        private volatile String screen;
        private volatile long touchedAt = System.currentTimeMillis();
    }

    private final Map<UUID, State> byPlayer = new ConcurrentHashMap<>();

    /** Starts a request and returns its sequence number. */
    long begin(UUID player) {
        long now = System.currentTimeMillis();
        prune(now);
        State state = byPlayer.computeIfAbsent(player, key -> new State());
        state.touchedAt = now;
        return state.sequence.incrementAndGet();
    }

    /** {@code true} when no newer request started after this one. */
    boolean isLatest(UUID player, long token) {
        State state = byPlayer.get(player);
        return state != null && state.sequence.get() == token;
    }

    /** Stores the screen of the last applied render for this player. */
    void rememberScreen(UUID player, String screen) {
        State state = byPlayer.get(player);
        if (state != null) {
            state.screen = screen;
            state.touchedAt = System.currentTimeMillis();
        }
    }

    /** Last screen drawn, or {@code null} if none. */
    String lastScreen(UUID player) {
        State state = byPlayer.get(player);
        return state == null ? null : state.screen;
    }

    void forget(UUID player) {
        byPlayer.remove(player);
    }

    /** Drops entries nobody has touched for a while. Runs on the main thread. */
    private void prune(long now) {
        byPlayer.entrySet().removeIf(entry -> now - entry.getValue().touchedAt > TTL_MILLIS);
    }
}
