package dev.giomartins.minecraft.ndshearts;

import java.util.List;
import java.util.UUID;
import org.bukkit.GameMode;
import org.bukkit.entity.Player;
import org.bukkit.event.Event;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.block.Action;
import org.bukkit.event.player.PlayerInteractEvent;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;

/**
 * Acquisition by item use — the owner's creeper head example.
 *
 * <p>## Why {@code PlayerInteractEvent}
 *
 * The item can be any material (head, scute, rabbit's foot). Consuming it
 * would require {@code FoodComponent} and turn the item into food. Interaction
 * covers clicking in the air and on a block without inventing food.
 *
 * <p>## Why cancel the use
 *
 * A creeper head would place a block; a turtle scute would equip a shell.
 * Cancelling guarantees that the only effect of the click is trying to acquire the
 * heart. If the player already has it (or the heart belongs to someone else), the item is NOT consumed —
 * only the click is cancelled.
 *
 * <p>BLOCK material: only while sneaking
 *
 * A block in hand has an obvious use that is not the heart: placing it. Therefore, for
 * block material, acquisition requires {@code shift} and a normal click passes
 * straight through to the server — otherwise decorating with amethyst became impossible. The
 * default catalog no longer uses `use_item` (every heart is craftable); this
 * guard remains for when a new heart goes back to using a world material.
 */
final class UseListener implements Listener {

    private final NdsHeartsPlugin plugin;

    UseListener(NdsHeartsPlugin plugin) {
        this.plugin = plugin;
    }

    @EventHandler
    public void onInteract(PlayerInteractEvent e) {
        // Interaction fires twice (main hand and offhand).
        if (e.getHand() != EquipmentSlot.HAND) {
            return;
        }
        Action a = e.getAction();
        if (a != Action.RIGHT_CLICK_AIR && a != Action.RIGHT_CLICK_BLOCK) {
            return;
        }
        ItemStack stack = e.getItem();
        if (stack == null) {
            return;
        }

        // Craftable: the item carries `kind` in the PDC (see HeartItems). This comes
        // BEFORE matching by material because the material of both is
        // NETHER_STAR — a vanilla `NETHER_STAR` must remain placeable.
        String crafted = plugin.items.kindOf(stack);
        if (crafted != null) {
            Heart h = plugin.catalog.get(crafted);
            if (h != null) {
                e.setUseItemInHand(Event.Result.DENY);
                e.setUseInteractedBlock(Event.Result.DENY);
                e.setCancelled(true);
                absorb(e.getPlayer(), h, stack);
                return;
            }
        }

        List<Heart> candidates = plugin.catalog.itemAcquisitions(stack.getType());
        if (candidates.isEmpty()) {
            return;
        }

        // `use_item` remains in the schema, but the default catalog today is all
        // craftable. If a heart goes back to using a BLOCK as material, this
        // guard prevents the old bug: placing the block is the DEFAULT use, so
        // acquisition requires SNEAKING and a normal click goes to the server.
        Player p = e.getPlayer();
        if (stack.getType().isBlock() && !p.isSneaking()) {
            return;
        }

        e.setUseItemInHand(Event.Result.DENY);
        e.setUseInteractedBlock(Event.Result.DENY);
        e.setCancelled(true);

        if (p.getGameMode() == GameMode.SPECTATOR || p.getCooldown(stack.getType()) > 0) {
            return;
        }

        UUID id = p.getUniqueId();
        for (Heart h : candidates) {
            UUID owner = plugin.store.ownerOf(h.kind());
            if (owner != null) {
                p.sendActionBar(Catalog.MM.deserialize(owner.equals(id)
                        ? "<gray>Você já tem o " + h.name() + "<gray>."
                        : "<red>O " + h.name() + " <red>já pertence a outro jogador."));
                return;
            }
            if (plugin.atCap(id)) {
                p.sendActionBar(Catalog.MM.deserialize(
                        "<red>Teto de " + plugin.rules.maxHearts + " corações atingido."));
                return;
            }

            int need = h.acquire().count();
            if (stack.getAmount() < need) {
                p.sendActionBar(Catalog.MM.deserialize("<gray>Precisa de <white>" + need
                        + "x " + stack.getType().name().toLowerCase(java.util.Locale.ROOT)
                                .replace('_', ' ')
                        + " <gray>(você tem " + stack.getAmount() + ")"));
                return;
            }

            // Only consumes the item when ownership is actually granted.
            stack.setAmount(stack.getAmount() - need);
            if (plugin.store.grant(h.kind(), id)) {
                plugin.applyState(p);
                plugin.celebrate(p, List.of(h));
                plugin.announce("<white>" + p.getName() + " <gray>conquistou " + h.name()
                        + "<gray>!");
            }
            return;
        }
    }

    /**
     * Absorbs the crafted heart: consumes 1 item and records ownership.
     *
     * <p>Item is "one per craft": the recipe produces 1, so 1 click = 1 ownership.
     * If the heart already has an owner, nothing is consumed — the player keeps the item for
     * when the current owner dies.
     */
    private void absorb(Player p, Heart h, ItemStack stack) {
        if (p.getGameMode() == GameMode.SPECTATOR) {
            return;
        }
        UUID id = p.getUniqueId();
        UUID owner = plugin.store.ownerOf(h.kind());
        if (owner != null) {
            p.sendActionBar(Catalog.MM.deserialize(owner.equals(id)
                    ? "<gray>Você já tem o " + h.name() + "<gray>."
                    : "<red>O " + h.name() + " <red>já pertence a outro jogador."));
            return;
        }
        if (plugin.atCap(id)) {
            p.sendActionBar(Catalog.MM.deserialize(
                    "<red>Teto de " + plugin.rules.maxHearts + " corações atingido."));
            return;
        }

        stack.setAmount(stack.getAmount() - 1);
        if (plugin.store.grant(h.kind(), id)) {
            plugin.applyState(p);
            plugin.celebrate(p, List.of(h));
            plugin.announce("<white>" + p.getName() + " <gray>forjou " + h.name() + "<gray>!");
        }
    }
}
