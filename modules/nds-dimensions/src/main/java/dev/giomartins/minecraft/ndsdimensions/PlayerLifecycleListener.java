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

    /**
     * Paid dimensions are permadeath for items: dying in Nether/The End must
     * destroy the whole inventory and XP. Runs at LOWEST so DeathChest
     * (EventPriority.HIGH) sees an empty drops list and does not create a
     * chest.
     */
    @EventHandler(priority = EventPriority.LOWEST)
    public void onDimensionDeathItems(PlayerDeathEvent event) {
        Player player = event.getEntity();
        if (!SessionManager.isDimensionWorld(player.getWorld())) {
            return;
        }
        event.getDrops().clear();
        event.setDroppedExp(0);
        event.setKeepInventory(false);
        event.setKeepLevel(false);
        player.getInventory().clear();
        player.getInventory().setHelmet(null);
        player.getInventory().setChestplate(null);
        player.getInventory().setLeggings(null);
        player.getInventory().setBoots(null);
        player.getInventory().setItemInOffHand(null);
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
