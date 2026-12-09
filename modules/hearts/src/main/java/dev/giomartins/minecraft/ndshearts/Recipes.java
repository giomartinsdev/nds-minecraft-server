package dev.giomartins.minecraft.ndshearts;

import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.NamespacedKey;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.inventory.PrepareItemCraftEvent;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.RecipeChoice;
import org.bukkit.inventory.ShapedRecipe;
import org.bukkit.plugin.Plugin;

/**
 * Registra na bancada as receitas dos corações craftáveis.
 *
 * <p>## Por que registrar no boot
 *
 * O Paper guarda receitas numa tabela global do servidor. Elas somem no restart,
 * então o {@code onEnable} reinscreve todas — o catálogo é a fonte, a receita é
 * derivada dele. Uma coisa a menos para dessincronizar.
 *
 * <p>## A chave é {@code ndshearts:<kind>}
 *
 * Estável entre restarts, então {@code removeRecipe} limpa sem sobrar receita
 * órfã de um coração removido do YAML.
 *
 * <p>## Por que o resultado some quando o coração já tem dono
 *
 * A posse é única no MUNDO. Sem esta trava, o jogador gastaria a receita para
 * craftar um item que o {@link UseListener} vai recusar. Aqui o slot de
 * resultado fica vazio e a bancada mostra o motivo, antes de gastar nada.
 */
final class Recipes implements Listener {

    private final Plugin plugin;
    private final HeartItems items;

    Recipes(Plugin plugin, HeartItems items) {
        this.plugin = plugin;
        this.items = items;
    }

    /** (Re)registra todas as receitas do catálogo. */
    void register(Catalog catalog) {
        int count = 0;
        for (Heart h : catalog.all()) {
            if (h.recipe() == null) {
                continue;
            }
            NamespacedKey key = new NamespacedKey(plugin, h.kind());
            Bukkit.removeRecipe(key);

            ShapedRecipe recipe = new ShapedRecipe(key, items.make(h));
            recipe.shape(h.recipe().shape().toArray(String[]::new));
            for (var entry : h.recipe().keys().entrySet()) {
                recipe.setIngredient(entry.getKey(),
                        new RecipeChoice.MaterialChoice(entry.getValue()));
            }
            Bukkit.addRecipe(recipe, true);
            count++;
        }
        if (count > 0) {
            plugin.getLogger().info("receitas de coração registradas: " + count);
        }
    }

    /**
     * Põe as receitas de coração no LIVRO da bancada do jogador.
     *
     * <p>{@code Bukkit.addRecipe} registra a receita no servidor mas NÃO a
     * descobre para ninguém: ela existe e não aparece no livro, então o jogador
     * não tem como descobrir a grade. {@code discoverRecipe} é o que liga as
     * duas coisas — e precisa ser chamado a cada login, porque o que fica salvo
     * no playerdata é a lista de receitas descobertas, não a receita.
     */
    void discover(Player p) {
        for (Heart h : ((NdsHeartsPlugin) plugin).catalog.all()) {
            if (h.recipe() == null) {
                continue;
            }
            NamespacedKey key = new NamespacedKey(plugin, h.kind());
            if (!p.hasDiscoveredRecipe(key)) {
                p.discoverRecipe(key);
            }
        }
    }

    /** uuid -> instante do último aviso na bancada (o evento dispara por slot). */
    private final java.util.Map<java.util.UUID, Long> nagged = new java.util.concurrent.ConcurrentHashMap<>();

    /**
     * Bancada: some com o resultado se o coração já pertence a alguém.
     *
     * <p>Só age em coração craftável; receita do vanilla passa intacta.
     *
     * <p>O aviso é limitado a um por 3s: {@code PrepareItemCraftEvent} dispara a
     * cada mudança de slot, então sem o limite a barra de ação ficaria piscando
     * enquanto o jogador arruma a grade.
     */
    @EventHandler
    public void onPrepare(PrepareItemCraftEvent e) {
        ItemStack result = e.getInventory().getResult();
        if (result == null) {
            return;
        }
        String kind = items.kindOf(result);
        if (kind == null) {
            return;
        }
        if (!(e.getView().getPlayer() instanceof Player p)) {
            return;
        }
        NdsHeartsPlugin hearts = (NdsHeartsPlugin) plugin;
        java.util.UUID owner = hearts.store.ownerOf(kind);
        if (owner == null) {
            return;
        }
        e.getInventory().setResult(null);

        long now = System.currentTimeMillis();
        Long last = nagged.get(p.getUniqueId());
        if (last != null && now - last < 3_000) {
            return;
        }
        nagged.put(p.getUniqueId(), now);
        p.sendActionBar(Component.text(owner.equals(p.getUniqueId())
                ? "✖ Você já tem esse coração."
                : "✖ Esse coração já pertence a outro jogador."));
    }
}
