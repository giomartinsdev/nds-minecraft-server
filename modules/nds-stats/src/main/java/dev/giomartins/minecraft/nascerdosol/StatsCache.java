package dev.giomartins.minecraft.nascerdosol;

import java.util.Map;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.OfflinePlayer;
import org.bukkit.entity.Player;

/**
 * Per-player cache for {@link Stats#of}, valid for a few seconds.
 *
 * <p>Every click carries the stats because the click may open the profile, and
 * the API renders that menu inside the click. Scanning ~2,000 statistic keys on
 * every menu click is waste: a player's numbers do not move meaningfully in five
 * seconds, and the next opening refreshes them.
 *
 * <p>Leak safety: entries expire on read and are removed on disconnect, so a
 * player who vanishes without a quit event cannot keep a snapshot alive.
 */
public final class StatsCache implements StatsPort {

    private static final long TTL_MILLIS = 5_000L;

    private record Entry(Dto.Stats stats, long createdAt) {}

    private final Map<UUID, Entry> byPlayer = new ConcurrentHashMap<>();
    private final PlaytimeClock playtime;

    public StatsCache(PlaytimeClock playtime) {
        this.playtime = playtime;
    }

    /** The player's stats, recomputed at most once per TTL. */
    @Override
    public Dto.Stats get(Player player) {
        long now = System.currentTimeMillis();
        prune(now);
        Entry entry = byPlayer.get(player.getUniqueId());
        if (entry != null && now - entry.createdAt() < TTL_MILLIS) {
            return entry.stats();
        }
        Dto.Stats stats = Stats.of(player, playtime);
        byPlayer.put(player.getUniqueId(), new Entry(stats, now));
        return stats;
    }

    /** Fresh read, bypassing the cache. Used by the diagnostic command. */
    @Override
    public Dto.Stats read(OfflinePlayer player) {
        return Stats.of(player, playtime);
    }

    @Override
    public void forget(UUID player) {
        byPlayer.remove(player);
    }

    @Override
    public Dto.Stats fresh(Player player) {
        return Stats.of(player, playtime);
    }

    private void prune(long now) {
        byPlayer.entrySet().removeIf(entry -> now - entry.getValue().createdAt() >= TTL_MILLIS);
    }
}
