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
 * Registers the craftable heart recipes in the bench.
 *
 * <p>## Why register at boot
 *
 * Paper keeps recipes in a global server table. They disappear on restart,
 * so {@code onEnable} re-registers all of them — the catalog is the source, the recipe is
 * derived from it. One less thing to get out of sync.
 *
 * <p>## The key is {@code ndshearts:<kind>}
 *
 * Stable across restarts, so {@code removeRecipe} cleans up without leaving an orphan
 * recipe from a heart removed from YAML.
 *
 * <p>## Why the result disappears when the heart already has an owner
 *
 * Ownership is unique in the WORLD. Without this lock, the player would spend the recipe to
 * craft an item that {@link UseListener} will refuse. Here the result
 * slot stays empty and the bench shows the reason, before spending anything.
 */
final class Recipes implements Listener {

    private final Plugin plugin;
    private final HeartItems items;
    /**
     * Kinds with a recipe registered in THIS load.
     *
     * <p>Exists for reload: the new catalog may no longer have a kind that the
     * old one had, and without this memory the old recipe would stay on the server
     * crafting an orphan item. A restart clears Paper's table; a reload does not.
     */
    private final Set<String> registered = new LinkedHashSet<>();

    Recipes(Plugin plugin, HeartItems items) {
        this.plugin = plugin;
        this.items = items;
    }

    /** (Re)registers all catalog recipes, deleting what left it. */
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
        // In a BATCH, always. Each individual `removeRecipe`/`addRecipe` forces
        // Paper to reload the advancements of ALL online players
        // (`RecipeManager.finalizeRecipeLoading` -> `PlayerList.reloadResources`).
        // With 12 recipes that becomes 12 reloads on disable and 12 on enable; on
        // 2026-12-10, with the hourly backup hammering the disk, disable froze
        // the main thread for over 90 s and the watchdog took the server down.
        // The batch does 1 reload per operation — and usually `stale` is empty,
        // so a normal reload only pays `addRecipes`.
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

    /** Removes ALL recipes from this plugin (disable/reload) in one call. */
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
     * The kinds that were registered and are no longer in the catalog.
     *
     * <p>Pure logic on purpose: it is the only part of reload that can be proved
     * without the server running. {@link ReloadCheck} covers the cases that change the
     * answer (grow, shrink, rename, repeated reload, empty).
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
     * Puts the heart recipes in the player's bench BOOK.
     *
     * <p>{@code Bukkit.addRecipe} registers the recipe on the server but does NOT
     * discover it for anyone: it exists and does not appear in the book, so the player
     * has no way to discover the grid. {@code discoverRecipe} is what connects the
     * two — and it must be called on every login, because what is saved
     * in playerdata is the list of discovered recipes, not the recipe.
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

    /** uuid -> instant of the last warning at the bench (the event fires per slot). */
    private final java.util.Map<java.util.UUID, Long> nagged = new java.util.concurrent.ConcurrentHashMap<>();

    /**
     * Bench: removes the result if the heart already belongs to someone.
     *
     * <p>Only acts on a craftable heart; vanilla recipe passes intact.
     *
     * <p>The warning is limited to one per 3s: {@code PrepareItemCraftEvent} fires on
     * every slot change, so without the limit the action bar would blink
     * while the player arranges the grid.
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
     * Bench: the heart does NOT lend the star to another recipe.
     *
     * <p>## The hole this closes (2026-12-13)
     *
     * The heart item is a {@code NETHER_STAR} with the {@code kind} in the PDC
     * ({@link HeartItems}). The PDC is invisible to the vanilla recipe, which
     * matches by MATERIAL: the beacon grid (5 glass + 3 obsidian + 1 nether
     * star) accepted the heart item. And a heart recipe remains
     * available as long as nobody absorbed that heart, so one could
     * craft the item as many times as desired — infinite star, infinite beacon.
     * CoreProtect showed 7 beacons placed by 5 players in
     * 2 days, on a server without a Nether dimension (and without Wither).
     *
     * <p>## Why the guard is generic
     *
     * <p>It is not "block the beacon recipe": it is "the heart voucher is not an
     * ingredient of anything else". Any recipe that is not from this plugin
     * loses its result if the grid has a heart item. No heart recipe
     * uses {@code NETHER_STAR} as an ingredient, so nothing legitimate
     * passes through here.
     *
     * <p>The warning uses the same 3s brake as {@link #onPrepare}: the event
     * fires on every slot change.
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
     * Is the recipe from ANOTHER plugin/vanilla (not this plugin's heart recipes)?
     *
     * <p>Pure on purpose: it is the part that decides whether the guard applies, and it is the one a
     * test can prove without a server. The plugin's own key carries its
     * name as namespace ({@code ndshearts:gardener}); a recipe without a key
     * counts as foreign, because the conservative action here is to block.
     */
    static boolean foreignRecipe(NamespacedKey key, String pluginName) {
        if (key == null || pluginName == null) {
            return true;
        }
        return !key.getNamespace().equalsIgnoreCase(pluginName);
    }
}
