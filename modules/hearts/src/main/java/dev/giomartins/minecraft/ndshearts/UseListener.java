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
 * Conquista por uso de item — a cabeça de creeper do exemplo do dono.
 *
 * <p>## Por que {@code PlayerInteractEvent}
 *
 * O item pode ser qualquer material (cabeça, escama, pé de coelho). Consumir
 * exigiria {@code FoodComponent} e transformaria o item em comida. A interação
 * cobre clique no ar e em bloco sem inventar comida.
 *
 * <p>## Por que cancelar o uso
 *
 * Cabeça de creeper colocaria um bloco; escama de tartaruga equiparia um casco.
 * O cancelamento garante que o único efeito do clique é tentar conquistar o
 * coração. Se o jogador já tem (ou o coração é de outro), o item NÃO é gasto —
 * só o clique é cancelado.
 *
 * <p>## Material de BLOCO: só agachado
 *
 * Um bloco na mão tem um uso óbvio que não é o coração: colocar. Por isso, para
 * material de bloco, a conquista exige {@code shift} e o clique normal passa
 * direto para o servidor — senão decorar com ametista ficava impossível. O
 * catálogo padrão não usa mais `use_item` (todo coração é craftável); esta
 * guarda fica para quando um coração novo voltar a usar um material do mundo.
 */
final class UseListener implements Listener {

    private final NdsHeartsPlugin plugin;

    UseListener(NdsHeartsPlugin plugin) {
        this.plugin = plugin;
    }

    @EventHandler
    public void onInteract(PlayerInteractEvent e) {
        // A interação dispara duas vezes (mão principal e offhand).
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

        // Craftável: o item carrega o `kind` no PDC (ver HeartItems). Isso vem
        // ANTES do casamento por material porque o material dos dois é
        // NETHER_STAR — um `NETHER_STAR` do vanilla deve continuar colocável.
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

        // `use_item` continua no schema, mas o catálogo padrão hoje é todo
        // craftável. Se um coração voltar a usar um BLOCO como material, esta
        // guarda evita o defeito antigo: colocar o bloco é o uso PADRÃO, então a
        // conquista exige AGACHADO e o clique normal segue para o servidor.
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

            // Só gasta o item quando a posse é realmente concedida.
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
     * Absorve o coração craftado: consome 1 item e registra a posse.
     *
     * <p>Item é "um por craft": a receita produz 1, então 1 clique = 1 posse.
     * Se o coração já tem dono, nada é consumido — o jogador guarda o item para
     * quando o dono atual morrer.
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
