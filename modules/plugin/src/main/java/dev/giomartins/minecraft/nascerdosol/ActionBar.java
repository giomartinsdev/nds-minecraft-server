package dev.giomartins.minecraft.nascerdosol;

import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.entity.Player;
import org.bukkit.plugin.Plugin;

/**
 * Action Bar delivery for every in-game notice of the server.
 *
 * <p>Chat is for conversation; menus, results, broadcasts and notifications
 * belong above the hotbar. A message is sent ONCE: the client keeps it visible
 * for its own window and fades it out naturally. Re-sending it after a delay
 * made the line fade away and then pop back as a duplicate notice.
 */
final class ActionBar {

    private ActionBar() {}

    static void send(Player player, Component component) {
        if (player == null || component == null || !player.isOnline()) {
            return;
        }
        player.sendActionBar(component);
    }

    static void send(Plugin plugin, Player player, Component component) {
        send(player, component);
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
