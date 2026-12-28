package dev.giomartins.minecraft.ndsdimensions;

import org.bukkit.Location;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.PlayerDeathEvent;
import org.bukkit.event.player.PlayerJoinEvent;
import org.bukkit.event.player.PlayerQuitEvent;
import org.bukkit.event.player.PlayerRespawnEvent;
import org.bukkit.util.Vector;

/** Join/quit/death/respawn glue for the dimension pass rules. */
final class PlayerLifecycleListener implements Listener {

    private final NdsDimensionsPlugin plugin;

    PlayerLifecycleListener(NdsDimensionsPlugin plugin) {
        this.plugin = plugin;
    }

    @EventHandler
    public void onJoin(PlayerJoinEvent event) {
        plugin.handleJoin(event.getPlayer());
    }

    @EventHandler
    public void onQuit(PlayerQuitEvent event) {
        plugin.handleQuit(event.getPlayer());
    }

    @EventHandler(priority = EventPriority.HIGHEST)
    public void onDeath(PlayerDeathEvent event) {
        Player player = event.getEntity();
        if (!SessionManager.isDimensionWorld(player.getWorld())) {
            return;
        }
        plugin.sessions().handleDeath(player);
        plugin.pendingReturns().add(player.getUniqueId());
        plugin.pendingRespawns().add(player.getUniqueId());
    }

    @EventHandler(priority = EventPriority.HIGHEST)
    public void onRespawn(PlayerRespawnEvent event) {
        Player player = event.getPlayer();
        if (!plugin.pendingRespawns().remove(player.getUniqueId())) {
            return;
        }
        plugin.pendingReturns().remove(player.getUniqueId());
        Location spawn = plugin.spawns().mainSpawn();
        if (spawn != null) {
            event.setRespawnLocation(spawn);
        }
        plugin.broadcastMessage(plugin.settings().formatMessage("travel_return",
                "%player%", player.getName()));
        plugin.getServer().getScheduler().runTask(plugin, () -> {
            if (!player.isOnline()) {
                return;
            }
            player.setFallDistance(0f);
            player.setVelocity(new Vector(0, 0, 0));
            Location target = spawn != null ? spawn : player.getLocation();
            player.playSound(target, org.bukkit.Sound.ENTITY_ENDERMAN_TELEPORT, 0.6f, 1.2f);
        });
    }
}
