package dev.giomartins.minecraft.ndsdimensions;

import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.World;
import org.bukkit.entity.EnderPearl;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.EntityPortalEvent;
import org.bukkit.event.player.PlayerPortalEvent;
import org.bukkit.event.player.PlayerTeleportEvent;

/**
 * Blocks vanilla NETHER/THE_END portals unless the player has an active pass
 * for that dimension. There is no permission bypass: even operators must buy
 * a ticket to enter through portals.
 */
final class PortalGuard implements Listener {

    private final NdsDimensionsPlugin plugin;

    PortalGuard(NdsDimensionsPlugin plugin) {
        this.plugin = plugin;
    }

    @EventHandler(priority = EventPriority.HIGHEST)
    public void onPlayerPortal(PlayerPortalEvent event) {
        if (event.isCancelled()) {
            return;
        }
        guardPortalTravel(event.getPlayer(), event.getTo(), event.getFrom(), event);
    }

    /**
     * Catches every player teleport into Nether/The End that bypasses the
     * portal event, including the ender pearl exploit (pearl travels through
     * the portal and pulls the player with TeleportCause.ENDER_PEARL), portal
     * teleport causes and command/plugin teleports. The plugin's own purchase
     * teleport is allowed because the active session is stored before
     * {@code Player#teleport}.
     */
    @EventHandler(priority = EventPriority.HIGHEST)
    public void onPlayerTeleport(PlayerTeleportEvent event) {
        if (event.isCancelled() || event instanceof PlayerPortalEvent) {
            return;
        }
        guardPortalTravel(event.getPlayer(), event.getTo(), event.getFrom(), event);
    }

    @EventHandler(priority = EventPriority.HIGHEST)
    public void onEntityPortal(EntityPortalEvent event) {
        if (event.isCancelled()) {
            return;
        }
        String destination = destinationDimension(event.getTo(), event.getFrom());
        if (destination == null) {
            return;
        }
        // An ender pearl crossing a portal would later pull its thrower in
        // with TeleportCause.ENDER_PEARL. Cancel the projectile itself too.
        if (event.getEntity() instanceof EnderPearl) {
            event.setCancelled(true);
            return;
        }
        if (!(event.getEntity() instanceof Player player)) {
            return;
        }
        if (plugin.sessions().isActiveFor(player.getUniqueId(), destination)) {
            return;
        }
        event.setCancelled(true);
        plugin.sessions().denyPortal(player, destination);
    }

    private void guardPortalTravel(Player player, Location to, Location from,
                                   PlayerTeleportEvent event) {
        String destination = destinationDimension(to, from);
        if (destination == null) {
            return;
        }
        if (plugin.sessions().isActiveFor(player.getUniqueId(), destination)) {
            return;
        }
        event.setCancelled(true);
        plugin.sessions().denyPortal(player, destination);
    }

    private static String destinationDimension(Location to, Location from) {
        if (to != null && to.getWorld() != null) {
            World.Environment environment = to.getWorld().getEnvironment();
            if (environment == World.Environment.NETHER) {
                return DimensionSettings.NETHER;
            }
            if (environment == World.Environment.THE_END) {
                return DimensionSettings.END;
            }
        }
        if (from != null && from.getWorld() != null) {
            World.Environment fromEnvironment = from.getWorld().getEnvironment();
            Material block = from.getBlock().getType();
            if (block == Material.NETHER_PORTAL
                    && fromEnvironment == World.Environment.NORMAL) {
                return DimensionSettings.NETHER;
            }
            if ((block == Material.END_PORTAL || block == Material.END_GATEWAY)
                    && fromEnvironment != World.Environment.THE_END) {
                return DimensionSettings.END;
            }
        }
        return null;
    }
}
