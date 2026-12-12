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
 * A porta de entrada das montarias: clique direito, desmonte e limpeza.
 *
 * <p>O listener não decide regra: ele traduz o evento para o {@link Mounts}.
 * Assim a mesma regra vale no clique, no comando e no fim do mundo, e um
 * evento novo (por exemplo um NPC que monta) entra sem duplicar a tabela.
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
     * Montaria domada não morre de queda. O cavalo vanilla já absorve a queda
     * do próprio jogador; a galinha e a tartaruga não, e perder o bicho por um
     * salto seria uma punição que o jogador não vê chegando.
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
