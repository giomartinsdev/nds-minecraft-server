package dev.giomartins.minecraft.nascerdosol;

import org.bukkit.Bukkit;
import org.bukkit.plugin.Plugin;

/**
 * The poll results the server owes its players, delivered on the Action Bar.
 *
 * <p>A poll ends by the CLOCK: nobody clicks for it. So this feed polls the API
 * on its own, exactly like {@link IconCache} polls the icons — but unlike an
 * icon, a result is news the players are waiting for, and it goes out to the
 * whole server, not to the player holding a chest open.
 *
 * <p>The "already said it" mark lives in Postgres ({@code polls.announced_at}),
 * not in this plugin: a deploy restarts the plugin, and an in-memory mark would
 * replay the result of every poll that ever ended on the next boot.
 *
 * <p>Delivery order is broadcast THEN mark. A crash in between replays one line;
 * the other order would silently swallow the result of a poll the players answered
 * on. When in doubt, say it twice.
 */
public final class AnnouncementFeed {

    /** Cadence: a poll ends at a minute's precision, so a minute here is exact enough. */
    private static final long POLL_TICKS = 20L * 60;

    private final Plugin plugin;
    private final ApiClient api;
    /** Guards against two overlapping ticks broadcasting the same line. */
    private boolean busy;

    public AnnouncementFeed(Plugin plugin, ApiClient api) {
        this.plugin = plugin;
        this.api = api;
    }

    /** Polls once now and every minute after. */
    public void start() {
        poll();
        Bukkit.getScheduler().runTaskTimerAsynchronously(plugin, this::poll,
                POLL_TICKS, POLL_TICKS);
    }

    private void poll() {
        if (busy) {
            return;
        }
        busy = true;
        api.announcements().whenComplete((queue, error) -> {
            if (error != null || queue == null || queue.items() == null) {
                // A dead API says nothing instead of inventing news: the next
                // tick tries again, and an ended poll is not time-sensitive to
                // the second.
                busy = false;
                return;
            }
            // The broadcast touches the server, so it runs on the MAIN thread —
            // the same rule every inventory access follows.
            Bukkit.getScheduler().runTask(plugin, () -> {
                try {
                    for (Dto.Announcement announcement : queue.items()) {
                        if (announcement == null || announcement.line() == null) {
                            continue;
                        }
                        ActionBar.broadcast(plugin, announcement.line());
                        mark(announcement.slug());
                    }
                } finally {
                    busy = false;
                }
            });
        });
    }

    private void mark(String slug) {
        if (slug == null || slug.isBlank()) {
            return;
        }
        api.markAnnounced(slug).whenComplete((result, error) -> {
            if (error != null) {
                plugin.getLogger().warning("poll result announced but not marked ("
                        + slug + "): " + error.getMessage());
            }
        });
    }
}
