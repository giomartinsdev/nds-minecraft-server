package dev.giomartins.minecraft.professions;

import java.util.Map;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.Location;
import org.bukkit.block.BrewingStand;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.inventory.InventoryClickEvent;
import org.bukkit.event.inventory.InventoryOpenEvent;

/**
 * Remembers WHO worked a brewing stand, so the brew pays that player.
 *
 * <p>## The bug this closes
 *
 * <p>{@code BrewEvent} names the block, never the player: the API has no
 * "brewer". The old listener credited the closest player within four blocks,
 * which with two people around the same stand paid the wrong one — and let a
 * bystander farm someone else's potions by standing next to them. Proximity is
 * a guess; the window is evidence.
 *
 * <p>## Why open and insert, in that order of strength
 *
 * <p>Opening the stand claims it only if it is unclaimed, so the player who
 * actually stacked the ingredient keeps the next brew even if someone else
 * peeks at the window afterwards. Any click that puts an item IN (a click on
 * the stand's own inventory, or a shift-click from the player's) overwrites the
 * claim: the last person who did the work gets the XP.
 *
 * <p>## Why consume and expire
 *
 * <p>The claim is taken on the brew, so a stand left full cannot keep paying a
 * player who walked away, and a hopper-fed stand — inserted by no one — pays
 * nobody, which is the honest answer for an automatic farm. The map is bounded
 * and swept like {@link PlacedBlocks}: a claim is useless minutes after the
 * stand was touched.
 */
final class BrewOwners implements Listener {

    /** How long a claim survives without another brew. */
    private static final long TTL_MS = 10L * 60_000;
    /** Hard ceiling; past it the map is cleared instead of grown. */
    private static final int MAX_ENTRIES = 8192;

    private record Claim(UUID player, long at) {
    }

    private final Map<Location, Claim> claims = new ConcurrentHashMap<>();

    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onOpen(InventoryOpenEvent event) {
        if (event.getPlayer() instanceof Player player
                && event.getInventory().getHolder() instanceof BrewingStand stand) {
            claims.putIfAbsent(key(stand.getLocation()), new Claim(player.getUniqueId(), now()));
        }
    }

    /**
     * A click that lands INSIDE the stand (or a shift-click from the player's
     * inventory with the stand open) is an insertion: it takes the claim over
     * from whoever merely opened the window before.
     */
    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onInsert(InventoryClickEvent event) {
        if (!(event.getWhoClicked() instanceof Player player)
                || !(event.getInventory().getHolder() instanceof BrewingStand stand)
                || event.getClickedInventory() == null) {
            return;
        }
        if (event.isShiftClick() || event.getClickedInventory().getHolder() instanceof BrewingStand) {
            if (claims.size() >= MAX_ENTRIES) {
                claims.clear();
            }
            claims.put(key(stand.getLocation()), new Claim(player.getUniqueId(), now()));
        }
    }

    /** The player who owns the next brew at this stand, forgetting the claim. */
    UUID consumeOwner(Location at) {
        Claim claim = claims.remove(key(at));
        if (claim == null || claim.at() < now() - TTL_MS) {
            return null;
        }
        return claim.player();
    }

    /** Drops stale claims; runs on the main thread once a minute. */
    void sweep() {
        long cutoff = now() - TTL_MS;
        claims.entrySet().removeIf(entry -> entry.getValue().at() < cutoff);
        if (claims.size() > MAX_ENTRIES) {
            claims.clear();
        }
    }

    /**
     * Block locations hash by (world, x, y, z); the yaw/pitch of a block
     * location are zero, so the claim recorded from the block state matches the
     * one read from {@code BrewEvent.getBlock()}.
     */
    private static Location key(Location at) {
        return new Location(at.getWorld(), at.getBlockX(), at.getBlockY(), at.getBlockZ());
    }

    private static long now() {
        return System.currentTimeMillis();
    }
}
