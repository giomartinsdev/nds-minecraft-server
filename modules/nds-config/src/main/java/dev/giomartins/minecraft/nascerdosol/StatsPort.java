package dev.giomartins.minecraft.nascerdosol;

import java.util.UUID;
import org.bukkit.OfflinePlayer;
import org.bukkit.entity.Player;

/** Statistics snapshot and play-time capability exposed by {@code nds-stats}. */
public interface StatsPort {

    /** The player's portrait, recomputed at most once per short TTL. */
    Dto.Stats get(Player player);

    /** Fresh read, bypassing the cache. */
    Dto.Stats read(OfflinePlayer player);

    /** Fresh read on the main thread for a click payload. */
    Dto.Stats fresh(Player player);

    /** Drops the per-player cache entry on quit. */
    void forget(UUID player);

    /** Empty fallback used only when the stats module is not installed. */
    final class None implements StatsPort {
        @Override
        public Dto.Stats get(Player player) {
            return null;
        }

        @Override
        public Dto.Stats read(OfflinePlayer player) {
            return null;
        }

        @Override
        public Dto.Stats fresh(Player player) {
            return null;
        }

        @Override
        public void forget(UUID player) {
        }
    }
}
