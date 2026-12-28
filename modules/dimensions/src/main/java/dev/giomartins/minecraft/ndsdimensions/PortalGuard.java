package dev.giomartins.minecraft.ndsdimensions;

import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.World;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.EntityPortalEvent;
import org.bukkit.event.player.PlayerPortalEvent;
import org.bukkit.event.player.PlayerTeleportEvent;
import org.bukkit.event.player.PlayerTeleportEvent.TeleportCause;

/**
 * Blocks vanilla NETHER/THE_END portals unless the player has an active pass
 * for that dimension or the {@code ndsdimensions.bypass} permission.
 */
final class PortalGuard implements Listener {

    private static final String BYPASS = "ndsdimensions.bypass";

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
     * Extra guard for server code paths that emit only a generic teleport with
     * a portal cause (Nether portal, End portal or End gateway) instead of a
     * PlayerPortalEvent. Plugin teleports are never touched.
     */
    @EventHandler(priority = EventPriority.HIGHEST)
    public void onPortalTeleport(PlayerTeleportEvent event) {
        if (event.isCancelled() || event instanceof PlayerPortalEvent) {
            return;
        }
        TeleportCause cause = event.getCause();
        if (cause != TeleportCause.NETHER_PORTAL
                && cause != TeleportCause.END_PORTAL
                && cause != TeleportCause.END_GATEWAY) {
            return;
        }
        guardPortalTravel(event.getPlayer(), event.getTo(), event.getFrom(), event);
    }

    @EventHandler(priority = EventPriority.HIGHEST)
    public void onEntityPortal(EntityPortalEvent event) {
        if (event.isCancelled() || !(event.getEntity() instanceof Player player)) {
            return;
        }
        String destination = destinationDimension(event.getTo(), event.getFrom());
        if (destination == null) {
            return;
        }
        if (player.hasPermission(BYPASS)) {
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
        if (player.hasPermission(BYPASS)) {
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
