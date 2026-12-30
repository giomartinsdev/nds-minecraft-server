package dev.giomartins.minecraft.nascerdosol;

import java.util.Map;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.player.PlayerMoveEvent;
import org.bukkit.event.player.PlayerQuitEvent;
import org.bukkit.plugin.java.JavaPlugin;
import org.bukkit.scheduler.BukkitTask;

/**
 * Anti-kick — a minimum nudge for players who stopped moving.
 *
 * <p>## Why this exists
 *
 * <p>The live log is full of {@code <player> was kicked due to keepalive
 * timeout!}. Vanilla only kicks when the client stops answering the keepalive
 * packets, and the usual trigger is a client that went to sleep, a phone that
 * suspended the app, or a connection that silently died. A player standing
 * perfectly still for a long time is the common case: the client and the server
 * stop exchanging movement, and a hiccup is enough to lose the keepalive.
 *
 * <p>A plugin cannot answer the keepalive for the client, but it can give the
 * server ONE movement update from the player's own session. A rotation of a
 * hundredth of a degree is invisible on screen and enough to keep the session
 * alive. It only ever touches a player who has not moved for at least
 * {@link #IDLE_BEFORE_NUDGE_MS}, and never more than once per configured
 * interval — an active player is never touched.
 *
 * <p>{@code anti-kick.minutes: 0} disables the whole thing: no listener, no
 * task, no packet.
 */
public final class AntiKick implements Listener {

    /**
     * Only players idle for this long are candidates. One minute is short
     * enough to catch an AFK player before the first kick and long enough that
     * "I stopped to type in chat" is not a nudge.
     */
    private static final long IDLE_BEFORE_NUDGE_MS = 60_000L;

    private final JavaPlugin plugin;
    private volatile long intervalMs;
    /** Last instant the player sent any movement/rotation. */
    private final Map<UUID, Long> lastActivity = new ConcurrentHashMap<>();
    /** Last instant we nudged, so a 5-minute setting really means 5 minutes. */
    private final Map<UUID, Long> lastNudge = new ConcurrentHashMap<>();
    /** Alternates the sign of the nudge so the view stays centred. */
    private final Map<UUID, Boolean> direction = new ConcurrentHashMap<>();

    private BukkitTask task;

    public AntiKick(JavaPlugin plugin, int minutes) {
        this.plugin = plugin;
        this.intervalMs = Math.max(0, minutes) * 60_000L;
    }

    public void start() {
        Bukkit.getPluginManager().registerEvents(this, plugin);
        if (intervalMs <= 0) {
            plugin.getLogger().info("Anti-kick desligado (anti-kick.minutes = 0).");
            return;
        }
        startTask();
        plugin.getLogger().info("Anti-kick ligado: jogador parado recebe um nudge a cada "
                + (intervalMs / 60_000L) + " min.");
    }

    private void startTask() {
        if (task != null) {
            return;
        }
        // Every 60 seconds is fine: the interval check below is what enforces
        // the configured gap, and one timer for the whole server is cheaper than
        // one task per player.
        this.task = Bukkit.getScheduler().runTaskTimer(plugin, this::tick, 20L * 60L, 20L * 60L);
    }

    /** Applies a live interval change from the central domain settings. */
    public void updateMinutes(int minutes) {
        long next = Math.max(0, minutes) * 60_000L;
        if (next == intervalMs) {
            return;
        }
        this.intervalMs = next;
        if (next <= 0) {
            stop();
            plugin.getLogger().info("Anti-kick desligado (anti-kick.minutes = 0).");
            return;
        }
        startTask();
        plugin.getLogger().info("Anti-kick reconfigurado: nudge a cada "
                + (intervalMs / 60_000L) + " min.");
    }

    public void stop() {
        if (task != null) {
            task.cancel();
            task = null;
        }
    }

    private void tick() {
        if (intervalMs <= 0) {
            return;
        }
        long now = System.currentTimeMillis();
        for (Player player : Bukkit.getOnlinePlayers()) {
            UUID id = player.getUniqueId();
            // `getOrDefault(now)` means a player who joined and never moved is
            // still measured from now — the first nudge happens only after a
            // full idle window, never on the first tick.
            long last = lastActivity.getOrDefault(id, now);
            if (now - last < IDLE_BEFORE_NUDGE_MS) {
                continue;
            }
            long nudged = lastNudge.getOrDefault(id, 0L);
            if (now - nudged < intervalMs) {
                continue;
            }
            nudge(player);
            lastNudge.put(id, now);
        }
    }

    /**
     * A hundredth of a degree, alternating direction. Paper's
     * {@code setRotation} sends the update to the player's own session, which is
     * exactly the movement the keepalive path is missing — and the amount is
     * below what the eye notices.
     */
    private void nudge(Player player) {
        Location location = player.getLocation();
        boolean positive = direction.merge(player.getUniqueId(), Boolean.TRUE, (old, unused) -> !old);
        float delta = positive ? 0.02f : -0.02f;
        player.setRotation(location.getYaw() + delta, location.getPitch());
    }

    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onMove(PlayerMoveEvent event) {
        Location from = event.getFrom();
        Location to = event.getTo();
        if (from.getX() != to.getX() || from.getY() != to.getY() || from.getZ() != to.getZ()
                || from.getYaw() != to.getYaw() || from.getPitch() != to.getPitch()) {
            lastActivity.put(event.getPlayer().getUniqueId(), System.currentTimeMillis());
        }
    }

    @EventHandler
    public void onQuit(PlayerQuitEvent event) {
        UUID id = event.getPlayer().getUniqueId();
        lastActivity.remove(id);
        lastNudge.remove(id);
        direction.remove(id);
    }
}
