package dev.giomartins.minecraft.ndscommon;

import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.EntityDamageEvent;
import org.bukkit.event.entity.EntityDeathEvent;
import org.bukkit.event.entity.EntityDismountEvent;
import org.bukkit.event.player.PlayerInteractEntityEvent;
import org.bukkit.event.player.PlayerQuitEvent;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;

/**
 * The entry point for mounts: right-click, dismount and cleanup.
 *
 * <p>The listener decides no rule: it translates the event to {@link Mounts}.
 * That way the same rule applies on click, on command and at world end, and a new
 * event (for example an NPC that mounts) enters without duplicating the table.
 */
public final class MountListener implements Listener {

    private final Mounts mounts;

    public MountListener(Mounts mounts) {
        this.mounts = mounts;
    }

    @EventHandler(priority = EventPriority.HIGH, ignoreCancelled = true)
    public void onInteract(PlayerInteractEntityEvent event) {
        if (event.getHand() != EquipmentSlot.HAND) {
            return;
        }
        Player player = event.getPlayer();
        Entity clicked = event.getRightClicked();
        MountType type = MountType.of(clicked);
        if (type == null || player.getUniqueId().equals(clicked.getUniqueId())) {
            return;
        }
        ItemStack hand = player.getInventory().getItemInMainHand();
        if (mounts.interact(player, clicked, type, hand)) {
            event.setCancelled(true);
        }
    }

    @EventHandler(priority = EventPriority.MONITOR)
    public void onDismount(EntityDismountEvent event) {
        if (event.getEntity() instanceof Player player) {
            mounts.stop(player.getUniqueId(), false);
        }
    }

    @EventHandler(priority = EventPriority.MONITOR)
    public void onDeath(EntityDeathEvent event) {
        Entity entity = event.getEntity();
        if (entity instanceof Player player) {
            mounts.stop(player.getUniqueId(), false);
            return;
        }
        mounts.stopForMount(entity.getUniqueId());
    }

    @EventHandler(priority = EventPriority.MONITOR)
    public void onQuit(PlayerQuitEvent event) {
        mounts.stop(event.getPlayer().getUniqueId(), false);
    }

    /**
     * A tamed mount does not die from falling. A vanilla horse already absorbs the
     * player's fall; a chicken and a turtle do not, and losing the animal to a
     * jump would be a punishment the player does not see coming.
     */
    @EventHandler(priority = EventPriority.HIGH, ignoreCancelled = true)
    public void onFallDamage(EntityDamageEvent event) {
        if (event.getCause() != EntityDamageEvent.DamageCause.FALL) {
            return;
        }
        if (mounts.isTamedMount(event.getEntity())) {
            event.setCancelled(true);
        }
    }
}
