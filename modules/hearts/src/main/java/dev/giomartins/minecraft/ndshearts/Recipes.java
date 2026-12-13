package dev.giomartins.minecraft.ndshearts;

import java.util.ArrayList;
import java.util.Collection;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.NamespacedKey;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.inventory.PrepareItemCraftEvent;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.Recipe;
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
    /**
     * Kinds com receita registrada NESTA carga.
     *
     * <p>Existe para o reload: o catálogo novo pode não ter mais um kind que o
     * antigo tinha, e sem esta memória a receita velha ficaria no servidor
     * craftando um item órfão. Um restart zera a tabela do Paper; um reload não.
     */
    private final Set<String> registered = new LinkedHashSet<>();

    Recipes(Plugin plugin, HeartItems items) {
        this.plugin = plugin;
        this.items = items;
    }

    /** (Re)registra todas as receitas do catálogo, apagando o que saiu dele. */
    void register(Catalog catalog) {
        Set<String> next = new LinkedHashSet<>();
        List<Recipe> recipes = new ArrayList<>();
        for (Heart h : catalog.all()) {
            if (h.recipe() == null) {
                continue;
            }
            next.add(h.kind());
            NamespacedKey key = new NamespacedKey(plugin, h.kind());
            ShapedRecipe recipe = new ShapedRecipe(key, items.make(h));
            recipe.shape(h.recipe().shape().toArray(String[]::new));
            for (var entry : h.recipe().keys().entrySet()) {
                recipe.setIngredient(entry.getKey(),
                        new RecipeChoice.MaterialChoice(entry.getValue()));
            }
            recipes.add(recipe);
        }
        // Em LOTE, sempre. Cada `removeRecipe`/`addRecipe` individual força o
        // Paper a recarregar as advancements de TODOS os jogadores online
        // (`RecipeManager.finalizeRecipeLoading` -> `PlayerList.reloadResources`).
        // Com 12 receitas isso vira 12 reloads no disable e 12 no enable; em
        // 2026-12-10, com o backup horário martelando o disco, o disable travou
        // a thread principal por mais de 90 s e o watchdog derrubou o servidor.
        // O lote faz 1 reload por operação — e normalmente `stale` está vazio,
        // então o reload normal só paga o `addRecipes`.
        Set<String> stale = staleKeys(registered, next);
        if (!stale.isEmpty()) {
            List<NamespacedKey> keys = new ArrayList<>(stale.size());
            for (String kind : stale) {
                keys.add(new NamespacedKey(plugin, kind));
            }
            Bukkit.removeRecipes(keys);
        }
        registered.clear();
        registered.addAll(next);

        if (!recipes.isEmpty()) {
            Bukkit.addRecipes(recipes);
            plugin.getLogger().info("receitas de coração registradas: " + recipes.size());
        }
    }

    /** Tira TODAS as receitas deste plugin (disable/reload) em uma chamada. */
    void unregisterAll() {
        if (registered.isEmpty()) {
            return;
        }
        List<NamespacedKey> keys = new ArrayList<>(registered.size());
        for (String kind : registered) {
            keys.add(new NamespacedKey(plugin, kind));
        }
        Bukkit.removeRecipes(keys);
        registered.clear();
    }

    /**
     * Os kinds que estavam registrados e não estão mais no catálogo.
     *
     * <p>Lógica pura de propósito: é a única parte do reload que dá para provar
     * sem o servidor de pé. {@link ReloadCheck} cobre os casos que mudam a
     * resposta (crescer, encolher, renomear, reload repetido, vazio).
     */
    static Set<String> staleKeys(Collection<String> previous, Collection<String> next) {
        Set<String> stale = new LinkedHashSet<>();
        if (previous == null || previous.isEmpty()) {
            return stale;
        }
        Set<String> keep = next == null ? Set.of() : new LinkedHashSet<>(next);
        for (String kind : previous) {
            if (kind != null && !keep.contains(kind)) {
                stale.add(kind);
            }
        }
        return stale;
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

    /**
     * Bancada: o coração NÃO empresta a estrela para outra receita.
     *
     * <p>## O buraco que isso fecha (2026-12-13)
     *
     * O item do coração é um {@code NETHER_STAR} com o {@code kind} no PDC
     * ({@link HeartItems}). O PDC é invisível para a receita do vanilla, que
     * casa por MATERIAL: a grade do beacon (5 vidro + 3 obsidiana + 1 nether
     * star) aceitava o item do coração. E a receita de um coração continua
     * disponível enquanto ninguém absorveu aquele coração, então dava para
     * craftar o item quantas vezes quisesse — estrela infinita, beacon
     * infinito. O CoreProtect mostrou 7 beacons colocados por 5 jogadores em
     * 2 dias, num servidor sem dimensão do Nether (e sem Wither).
     *
     * <p>## Por que a guarda é genérica
     *
     * <p>Não é "bloquear a receita do beacon": é "o vale do coração não é
     * ingrediente de outra coisa". Qualquer receita que não seja deste plugin
     * perde o resultado se a grade tiver um item de coração. Nenhuma receita de
     * coração usa {@code NETHER_STAR} como ingrediente, então nada legítimo
     * passa por aqui.
     *
     * <p>O aviso usa o mesmo freio de 3s do {@link #onPrepare}: o evento
     * dispara a cada mudança de slot.
     */
    @EventHandler
    public void onPrepareStar(PrepareItemCraftEvent e) {
        NamespacedKey key = e.getRecipe() instanceof org.bukkit.Keyed keyed
                ? keyed.getKey() : null;
        if (!foreignRecipe(key, plugin.getName())) {
            return;
        }
        boolean spent = false;
        for (ItemStack item : e.getInventory().getMatrix()) {
            if (items.kindOf(item) != null) {
                spent = true;
                break;
            }
        }
        if (!spent) {
            return;
        }
        e.getInventory().setResult(null);

        if (!(e.getView().getPlayer() instanceof Player p)) {
            return;
        }
        long now = System.currentTimeMillis();
        Long last = nagged.get(p.getUniqueId());
        if (last != null && now - last < 3_000) {
            return;
        }
        nagged.put(p.getUniqueId(), now);
        p.sendActionBar(Component.text("✖ O coração não serve de nether star."));
    }

    /**
     * A receita é de OUTRO plugin/vanilla (não das receitas de coração daqui)?
     *
     * <p>Pura de propósito: é a parte que decide se a guarda vale, e é a que um
     * teste consegue provar sem servidor. A chave do próprio plugin carrega o
     * nome dele como namespace ({@code ndshearts:gardener}); receita sem chave
     * conta como de fora, porque o conservador aqui é bloquear.
     */
    static boolean foreignRecipe(NamespacedKey key, String pluginName) {
        if (key == null || pluginName == null) {
            return true;
        }
        return !key.getNamespace().equalsIgnoreCase(pluginName);
    }
}
