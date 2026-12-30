package dev.giomartins.minecraft.nascerdosol;

import java.util.Map;
import org.bukkit.Bukkit;
import org.bukkit.plugin.Plugin;

/**
 * The runtime icon overrides, cached.
 *
 * <p>The native chest draws its own control row on the main thread, so the
 * overrides must be available SYNCHRONOUSLY: the cache fetches once at enable
 * and refreshes in the background every minute. An icon is a look, not money —
 * a cache a minute stale is invisible to gameplay.
 *
 * <p>A failed refresh keeps the last known map (empty at first, which means the
 * defaults): a dead API cannot change how a chest looks, and it must never stop
 * a chest from opening.
 */
public final class IconCache {

    /** Refresh cadence: the editor applies instantly server-side; a minute here is fine. */
    private static final long REFRESH_TICKS = 20L * 60;

    private final Plugin plugin;
    private final ApiClient api;
    private volatile Map<String, Dto.IconOverride> overrides = Map.of();

    public IconCache(Plugin plugin, ApiClient api) {
        this.plugin = plugin;
        this.api = api;
    }

    /** Fetches once now and schedules the background refresh. */
    public void start() {
        refresh();
        Bukkit.getScheduler().runTaskTimerAsynchronously(plugin, this::refresh,
                REFRESH_TICKS, REFRESH_TICKS);
    }

    private void refresh() {
        api.icons().whenComplete((icons, error) -> {
            if (error == null && icons != null && icons.icons() != null) {
                this.overrides = icons.icons();
            }
            // A failed refresh keeps the previous map on purpose.
        });
    }

    /**
     * Fetches a fresh map and then runs {@code after} on the MAIN thread —
     * with the new map already in place.
     *
     * <p>This is the hook that makes the native chest instant: the chest opens
     * with the cached look (never waits on the network), and the moment the
     * fresh map lands the caller may redraw. A failed fetch still runs
     * {@code after}: the redraw with the old map is a no-op, not an error.
     */
    public void refreshThen(Runnable after) {
        api.icons().whenComplete((icons, error) -> {
            if (error == null && icons != null && icons.icons() != null) {
                this.overrides = icons.icons();
            }
            // A failed refresh keeps the previous map on purpose — and the
            // callback still runs: whatever the cache has now is what gets drawn.
            Bukkit.getScheduler().runTask(plugin, after);
        });
    }

    /** The override for one icon id, or {@code null} when it keeps the default look. */
    public Dto.IconOverride get(String id) {
        return overrides.get(id);
    }
}
