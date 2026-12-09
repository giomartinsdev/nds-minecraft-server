package dev.giomartins.minecraft.professions;

import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.Location;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.block.BlockPlaceEvent;

/**
 * Remembers which blocks a player PLACED, so breaking them pays no XP.
 *
 * <p>## The exploit this closes
 *
 * <p>Place a stone, break it, repeat: with an infinite stack in creative (or a
 * stack bought from the market) that is two XP per click with no world progress.
 * Every serious profession plugin tracks placements; the alternative is a
 * server where the fastest miner is someone standing still.
 *
 * <p>## Why a TTL and not an exact set forever
 *
 * <p>A placed block that is never broken (a wall, a floor) would keep a row
 * forever. Ten minutes is longer than any place-and-break farm and short enough
 * that a builder's old wall stops mattering; the sweep runs once a minute on the
 * main thread and the set is cleared wholesale if it ever grows past
 * {@link #MAX_ENTRIES}, which keeps an attack from becoming a memory leak.
 *
 * <p>## Why the key is a Location
 *
 * <p>{@link Location#hashCode()} is (world, x, y, z) for a block location; the
 * yaw/pitch of {@link org.bukkit.block.Block#getLocation()} are zero, so the
 * key placed in {@link BlockPlaceEvent} matches the key read in the break.
 */
final class PlacedBlocks implements Listener {

    /** How long a placement is remembered. */
    private static final long TTL_MS = 10L * 60_000;
    /** Hard ceiling; past it the set is cleared instead of grown. */
    private static final int MAX_ENTRIES = 200_000;

    private final Map<Location, Long> placed = new ConcurrentHashMap<>();

    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onPlace(BlockPlaceEvent event) {
        if (placed.size() >= MAX_ENTRIES) {
            // An attacker filling the world: keeping the farm blocked matters
            // more than remembering every old wall for ten minutes.
            placed.clear();
        }
        placed.put(event.getBlock().getLocation(), System.currentTimeMillis());
    }

    /** True (and forgets) when this exact block was placed by a player. */
    boolean consume(Location at) {
        return placed.remove(at) != null;
    }

    /** Drops entries older than the TTL; runs on the main thread once a minute. */
    void sweep() {
        long cutoff = System.currentTimeMillis() - TTL_MS;
        placed.entrySet().removeIf(entry -> entry.getValue() < cutoff);
        if (placed.size() > MAX_ENTRIES) {
            placed.clear();
        }
    }
}
