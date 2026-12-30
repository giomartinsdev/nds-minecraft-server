package dev.giomartins.minecraft.ndsdimensions;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.Sound;
import org.bukkit.World;
import org.bukkit.entity.Player;
import org.bukkit.scheduler.BukkitTask;
import org.bukkit.util.Vector;

/**
 * Session lifecycle, purchase flow, countdown and return-to-spawn rules.
 *
 * <p>Only one synchronous scheduler runs (once per second) and it iterates only
 * the players with an active session. All HTTP work is done off the main
 * thread and every result is hopped back before touching Bukkit state.
 */
final class SessionManager {

    private final NdsDimensionsPlugin plugin;
    private final SessionSidebar sidebar;
    private final Map<UUID, ActiveSession> active = new ConcurrentHashMap<>();
    private final Map<UUID, Long> deniedAt = new ConcurrentHashMap<>();
    private BukkitTask task;

    SessionManager(NdsDimensionsPlugin plugin, SessionSidebar sidebar) {
        this.plugin = plugin;
        this.sidebar = sidebar;
    }

    void start() {
        stop();
        task = Bukkit.getScheduler().runTaskTimer(plugin, this::tick, 20L, 20L);
    }

    void stop() {
        if (task != null) {
            task.cancel();
            task = null;
        }
    }

    ActiveSession active(UUID uuid) {
        return active.get(uuid);
    }

    boolean isActiveFor(UUID uuid, String dimension) {
        ActiveSession session = active.get(uuid);
        return session != null
                && session.dimension().equals(dimension)
                && session.expiresAtMillis() > System.currentTimeMillis();
    }

    void requestPurchase(Player player, String dimension) {
        if (player == null || !player.isOnline()) {
            return;
        }
        DimensionSettings settings = plugin.settings();
        UUID uuid = player.getUniqueId();
        long now = System.currentTimeMillis();
        ActiveSession existing = active.get(uuid);
        if (existing != null && existing.expiresAtMillis() > now) {
            plugin.feedback(player, settings.formatMessage("already_active",
                    "%dimension%", settings.dimensionName(existing.dimension())),
                    Sound.BLOCK_NOTE_BLOCK_BASS);
            return;
        }
        if (existing != null) {
            active.remove(uuid, existing);
        }
        if (!settings.hasApi()) {
            plugin.feedback(player, settings.message("api_error"), Sound.BLOCK_NOTE_BLOCK_BASS);
            return;
        }
        // Do not charge for a dimension that has no loaded world or no safe
        // entry point. The API debits in the same transaction that opens the
        // session, so the destination must be validated before that request.
        Location entry = plugin.spawns().randomEntry(dimension);
        if (entry == null) {
            plugin.feedback(player, settings.formatMessage("unavailable",
                    "%dimension%", settings.dimensionName(dimension)),
                    Sound.BLOCK_NOTE_BLOCK_BASS);
            return;
        }

        String playerName = player.getName();
        Bukkit.getScheduler().runTaskAsynchronously(plugin, () -> {
            ApiClient.PurchaseResponse response;
            try {
                response = plugin.api().purchase(uuid, playerName, dimension).join();
            } catch (Exception e) {
                plugin.getLogger().warning("dimensions: purchase failed for " + playerName
                        + ": " + ApiClient.rootMessage(e));
                Bukkit.getScheduler().runTask(plugin, () -> {
                    if (player.isOnline()) {
                        plugin.feedback(player, plugin.settings().message("api_error"),
                                Sound.BLOCK_NOTE_BLOCK_BASS);
                    }
                });
                return;
            }
            Bukkit.getScheduler().runTask(plugin,
                    () -> handlePurchase(player, dimension, response, entry));
        });
    }

    private void handlePurchase(Player player, String requestedDimension,
                                ApiClient.PurchaseResponse response, Location entry) {
        DimensionSettings settings = plugin.settings();
        if (response == null) {
            if (player.isOnline()) {
                plugin.feedback(player, settings.message("api_error"),
                        Sound.BLOCK_NOTE_BLOCK_BASS);
            }
            return;
        }
        if (!response.ok) {
            if (!player.isOnline()) {
                return;
            }
            if ("insufficient_funds".equals(response.code)) {
                plugin.feedback(player, settings.formatMessage("insufficient_funds",
                        "%price%", Long.toString(settings.price(requestedDimension))),
                        Sound.BLOCK_NOTE_BLOCK_BASS);
            } else if ("already_active".equals(response.code)) {
                plugin.feedback(player, settings.formatMessage("already_active",
                        "%dimension%", settings.dimensionName(requestedDimension)),
                        Sound.BLOCK_NOTE_BLOCK_BASS);
            } else {
                plugin.feedback(player, settings.message("api_error"),
                        Sound.BLOCK_NOTE_BLOCK_BASS);
            }
            return;
        }

        UUID uuid = player.getUniqueId();
        String dimension = response.dimension;
        if (!DimensionSettings.NETHER.equals(dimension)
                && !DimensionSettings.END.equals(dimension)) {
            dimension = requestedDimension;
        }
        int duration = response.durationSeconds > 0
                ? response.durationSeconds : settings.durationSeconds(dimension);
        long expiresAt = response.expiresAtMillis > 0
                ? response.expiresAtMillis : System.currentTimeMillis() + duration * 1000L;

        if (!player.isOnline()) {
            if (plugin.settings().hasApi()) {
                plugin.pendingReturns().add(uuid);
                endSessionApi(response.sessionId, uuid, "offline", true);
            }
            return;
        }

        ActiveSession session = new ActiveSession(response.sessionId, player.getName(),
                dimension, response.price, duration, expiresAt);
        active.put(uuid, session);

        if (entry == null || entry.getWorld() == null || !player.teleport(entry)) {
            plugin.getLogger().warning("dimensions: could not teleport " + player.getName()
                    + " to safe entry for " + dimension + " after purchase");
        } else {
            player.setFallDistance(0f);
            player.setVelocity(new Vector(0, 0, 0));
        }
        player.playSound(player.getLocation(), Sound.ENTITY_ENDERMAN_TELEPORT, 0.8f, 1f);
        plugin.feedback(player, settings.formatMessage("purchase_success",
                "%dimension%", settings.dimensionName(dimension),
                "%duration%", DimensionSettings.formatDuration(duration),
                "%price%", Long.toString(response.price)),
                null);
        player.sendMessage(Text.component(settings.formatMessage("enter_warning",
                "%dimension%", settings.dimensionName(dimension))));
        sidebar.draw(player, settings, session, System.currentTimeMillis());
        plugin.broadcastMessage(settings.formatMessage("travel_enter",
                "%player%", player.getName(),
                "%dimension%", settings.dimensionName(dimension)));
    }

    private void tick() {
        long now = System.currentTimeMillis();
        DimensionSettings settings = plugin.settings();
        for (UUID uuid : new ArrayList<>(active.keySet())) {
            ActiveSession session = active.get(uuid);
            if (session == null) {
                continue;
            }
            Player player = Bukkit.getPlayer(uuid);
            if (player == null || !player.isOnline()) {
                active.remove(uuid, session);
                sidebar.clearOffline(uuid);
                deniedAt.remove(uuid);
                plugin.pendingReturns().add(uuid);
                endSessionApi(session.sessionId(), uuid, "offline", true);
                continue;
            }
            if (session.expiresAtMillis() <= now) {
                active.remove(uuid, session);
                sidebar.clear(player);
                deniedAt.remove(uuid);
                plugin.feedback(player, settings.formatMessage("timeout",
                        "%player%", player.getName(),
                        "%dimension%", settings.dimensionName(session.dimension())),
                        Sound.BLOCK_NOTE_BLOCK_BASS);
                endSessionApi(session.sessionId(), uuid, "timeout", false);
                if (plugin.spawns().teleportMain(player)) {
                    plugin.broadcastMessage(settings.formatMessage("travel_return",
                            "%player%", player.getName()));
                }
                continue;
            }

            long remaining = session.remainingSeconds(now);
            sidebar.draw(player, settings, session, now);
            if (remaining <= 10) {
                if (!session.warned10s) {
                    session.warned10s = true;
                    plugin.feedback(player, settings.formatMessage("warning_10s",
                            "%time%", DimensionSettings.formatTime(remaining),
                            "%dimension%", settings.dimensionName(session.dimension())),
                            Sound.BLOCK_NOTE_BLOCK_BASS);
                }
            } else if (remaining <= 60) {
                if (!session.warned1m) {
                    session.warned1m = true;
                    plugin.feedback(player, settings.formatMessage("warning_1m",
                            "%time%", DimensionSettings.formatTime(remaining),
                            "%dimension%", settings.dimensionName(session.dimension())),
                            Sound.BLOCK_NOTE_BLOCK_BELL);
                }
            } else if (remaining <= 300) {
                if (!session.warned5m) {
                    session.warned5m = true;
                    plugin.feedback(player, settings.formatMessage("warning_5m",
                            "%time%", DimensionSettings.formatTime(remaining),
                            "%dimension%", settings.dimensionName(session.dimension())),
                            Sound.BLOCK_NOTE_BLOCK_BELL);
                }
            }
        }
    }

    void denyPortal(Player player, String dimension) {
        UUID uuid = player.getUniqueId();
        long now = System.currentTimeMillis();
        Long previous = deniedAt.get(uuid);
        if (previous != null && now - previous < 2000L) {
            return;
        }
        deniedAt.put(uuid, now);
        DimensionSettings settings = plugin.settings();
        plugin.getLogger().info("dimensions: acesso ao " + dimension + " bloqueado para "
                + player.getName() + " (teleporte sem ingresso)");
        plugin.feedback(player, settings.formatMessage("no_access",
                "%dimension%", settings.dimensionName(dimension)),
                Sound.ENTITY_VILLAGER_NO);
    }

    void handleDeath(Player player) {
        UUID uuid = player.getUniqueId();
        ActiveSession session = active.remove(uuid);
        sidebar.clear(player);
        deniedAt.remove(uuid);
        if (session == null) {
            return;
        }
        DimensionSettings settings = plugin.settings();
        player.sendMessage(Text.component(settings.formatMessage("death",
                "%dimension%", settings.dimensionName(session.dimension()),
                "%player%", player.getName())));
        endSessionApi(session.sessionId(), uuid, "death", false);
    }

    void handleQuit(Player player) {
        UUID uuid = player.getUniqueId();
        ActiveSession session = active.remove(uuid);
        if (player.isOnline()) {
            sidebar.clear(player);
        } else {
            sidebar.clearOffline(uuid);
        }
        if (session != null) {
            endSessionApi(session.sessionId(), uuid, "quit", true);
        }
        deniedAt.remove(uuid);
        boolean insideDimension = isDimensionWorld(player.getWorld());
        if (session != null || insideDimension) {
            plugin.pendingReturns().add(uuid);
        }
    }

    boolean kick(Player target) {
        UUID uuid = target.getUniqueId();
        ActiveSession session = active.remove(uuid);
        boolean insideDimension = isDimensionWorld(target.getWorld());
        if (session == null && !insideDimension) {
            return false;
        }
        DimensionSettings settings = plugin.settings();
        if (session != null) {
            endSessionApi(session.sessionId(), uuid, "kick", false);
        }
        sidebar.clear(target);
        deniedAt.remove(uuid);
        plugin.feedback(target, settings.message("kick"), Sound.BLOCK_NOTE_BLOCK_BASS);
        if (plugin.spawns().teleportMain(target)) {
            plugin.broadcastMessage(settings.formatMessage("travel_return",
                    "%player%", target.getName()));
        }
        return true;
    }

    void restoreOnline() {
        if (!plugin.settings().hasApi()) {
            return;
        }
        for (Player player : new ArrayList<>(Bukkit.getOnlinePlayers())) {
            restoreForPlayer(player);
        }
    }

    void restoreForPlayer(Player player) {
        if (player == null || !player.isOnline() || !plugin.settings().hasApi()) {
            return;
        }
        UUID uuid = player.getUniqueId();
        if (active.containsKey(uuid)) {
            return;
        }
        Bukkit.getScheduler().runTaskAsynchronously(plugin, () -> {
            ApiClient.ActiveResponse response;
            try {
                response = plugin.api().active(uuid).join();
            } catch (Exception e) {
                plugin.getLogger().warning("dimensions: active session lookup failed for "
                        + player.getName() + ": " + ApiClient.rootMessage(e));
                return;
            }
            if (response == null || !response.active) {
                return;
            }
            Bukkit.getScheduler().runTask(plugin, () -> {
                if (!player.isOnline() || active.containsKey(uuid)) {
                    return;
                }
                long now = System.currentTimeMillis();
                if (response.expiresAtMillis <= now) {
                    endSessionApi(response.sessionId, uuid, "expired", false);
                    // After a reload the player may still be standing inside
                    // the dimension with a pass that already ran out.
                    if (SessionManager.isDimensionWorld(player.getWorld())) {
                        sidebar.clear(player);
                        plugin.feedback(player, plugin.settings().formatMessage("timeout",
                                "%player%", player.getName(),
                                "%dimension%", plugin.settings().dimensionName(response.dimension)),
                                Sound.BLOCK_NOTE_BLOCK_BASS);
                        if (plugin.spawns().teleportMain(player)) {
                            plugin.broadcastMessage(plugin.settings().formatMessage("travel_return",
                                    "%player%", player.getName()));
                        }
                    }
                    return;
                }
                String dimension = response.dimension;
                if (!DimensionSettings.NETHER.equals(dimension)
                        && !DimensionSettings.END.equals(dimension)) {
                    return;
                }
                int duration = response.durationSeconds > 0
                        ? response.durationSeconds
                        : plugin.settings().durationSeconds(dimension);
                ActiveSession session = new ActiveSession(response.sessionId, player.getName(),
                        dimension, response.price, duration, response.expiresAtMillis);
                active.put(uuid, session);
                sidebar.draw(player, plugin.settings(), session, now);
            });
        });
    }

    /** Called from onDisable. {@code stopping} separates a real stop from /plugman reload. */
    void handleDisable(boolean stopping) {
        stop();
        if (stopping) {
            for (UUID uuid : new ArrayList<>(active.keySet())) {
                ActiveSession session = active.remove(uuid);
                if (session == null) {
                    continue;
                }
                Player player = Bukkit.getPlayer(uuid);
                if (player != null && player.isOnline()) {
                    sidebar.clear(player);
                } else {
                    sidebar.clearOffline(uuid);
                }
                boolean insideDimension = player != null && isDimensionWorld(player.getWorld());
                boolean returnOnJoin = insideDimension || player == null;
                if (returnOnJoin) {
                    plugin.pendingReturns().add(uuid);
                }
                if (plugin.settings().hasApi()) {
                    plugin.api().endSessionBlocking(session.sessionId(), uuid,
                            "shutdown", returnOnJoin);
                }
            }
            // Mark every player physically inside Nether/The End, with or
            // without a session row.
            for (Player online : Bukkit.getOnlinePlayers()) {
                if (isDimensionWorld(online.getWorld())) {
                    plugin.pendingReturns().add(online.getUniqueId());
                }
            }
        } else {
            for (UUID uuid : new ArrayList<>(active.keySet())) {
                ActiveSession session = active.remove(uuid);
                if (session != null) {
                    Player player = Bukkit.getPlayer(uuid);
                    if (player != null && player.isOnline()) {
                        sidebar.clear(player);
                    } else {
                        sidebar.clearOffline(uuid);
                    }
                }
            }
        }
        deniedAt.clear();
    }

    private void endSessionApi(String sessionId, UUID uuid, String reason, boolean returnOnJoin) {
        if (!plugin.settings().hasApi() || sessionId == null || sessionId.isBlank()) {
            return;
        }
        Bukkit.getScheduler().runTaskAsynchronously(plugin, () -> {
            try {
                plugin.api().endSession(sessionId, uuid, reason, returnOnJoin).join();
            } catch (Exception e) {
                plugin.getLogger().warning("dimensions: end session (" + reason
                        + ") failed for " + uuid + ": " + ApiClient.rootMessage(e));
            }
        });
    }

    static boolean isDimensionWorld(World world) {
        return world != null && isDimensionEnvironment(world.getEnvironment());
    }

    static boolean isDimensionEnvironment(World.Environment environment) {
        return environment == World.Environment.NETHER
                || environment == World.Environment.THE_END;
    }
}
