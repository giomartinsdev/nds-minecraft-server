package dev.giomartins.minecraft.nascerdosol;

import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.entity.Player;
import org.bukkit.plugin.Plugin;
import org.bukkit.scheduler.BukkitTask;

/**
 * Action Bar delivery for every in-game notice of the server.
 *
 * <p>Chat is for conversation; menus, results, broadcasts and notifications
 * belong above the hotbar. The client keeps an action bar message on screen for
 * a couple of seconds; we refresh it once after that window so every notice
 * stays readable for one extra second without leaking a permanent overlay.
 */
final class ActionBar {

    /** Refresh delay: keeps the message visible for the vanilla window + 1s. */
    private static final long EXTEND_TICKS = 60L;

    private ActionBar() {}

    static void send(Player player, Component component) {
        if (player == null || component == null || !player.isOnline()) {
            return;
        }
        player.sendActionBar(component);
        Plugin plugin = Bukkit.getPluginManager().getPlugin("NascerDoSol");
        if (plugin == null || !plugin.isEnabled()) {
            return;
        }
        // One refresh extends the vanilla action bar duration by ~1 second.
        Bukkit.getScheduler().runTaskLater(plugin, () -> {
            if (player.isOnline()) {
                player.sendActionBar(component);
            }
        }, EXTEND_TICKS);
    }

    static void send(Plugin plugin, Player player, Component component) {
        if (player == null || component == null || !player.isOnline()) {
            return;
        }
        player.sendActionBar(component);
        if (plugin != null && plugin.isEnabled()) {
            Bukkit.getScheduler().runTaskLater(plugin, () -> {
                if (player.isOnline()) {
                    player.sendActionBar(component);
                }
            }, EXTEND_TICKS);
        }
    }

    static void send(Player player, String legacy) {
        send(player, Renderer.text(legacy));
    }

    static void send(Plugin plugin, Player player, String legacy) {
        send(plugin, player, Renderer.text(legacy));
    }

    static void broadcast(Plugin plugin, String legacy) {
        Component component = Renderer.text(legacy);
        if (Bukkit.isPrimaryThread()) {
            deliver(plugin, component);
            return;
        }
        Bukkit.getScheduler().runTask(plugin, () -> deliver(plugin, component));
    }

    static void broadcast(Plugin plugin, Component component) {
        if (Bukkit.isPrimaryThread()) {
            deliver(plugin, component);
            return;
        }
        Bukkit.getScheduler().runTask(plugin, () -> deliver(plugin, component));
    }

    private static void deliver(Plugin plugin, Component component) {
        for (Player online : Bukkit.getOnlinePlayers()) {
            send(plugin, online, component);
        }
    }
}
