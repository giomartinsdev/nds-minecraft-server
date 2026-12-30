package dev.giomartins.minecraft.nascerdosol;

import java.util.List;
import net.kyori.adventure.text.format.TextDecoration;
import org.bukkit.Bukkit;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.block.Block;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.block.BlockPlaceEvent;
import org.bukkit.event.player.PlayerInteractEvent;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.ShapedRecipe;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.inventory.recipe.CraftingBookCategory;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.plugin.Plugin;

/**
 * The backpack: a craftable item that opens the virtual chest directly, without
 * going through the menu.
 *
 * <p>## Why an item, and not another button in the menu
 *
 * <p>The virtual chest already exists at {@code /nds -> Baú virtual}; the backpack
 * is the shortcut for someone far from spawn. It stores nothing: the content
 * remains the same API chest, so what the player puts in through the backpack
 * appears in the menu and vice versa. The item is just a door.
 *
 * <p>## Why we tag the item
 *
 * <p>The name and the texture are cosmetic: any player can rename a chest or use
 * the same {@code item_model}. Identity comes from a key in the
 * {@link org.bukkit.persistence.PersistentDataContainer}, which survives going
 * through the chest, the shelf and the {@link ItemCodec} serializer.
 * Without that, a renamed chest would open the virtual chest — and an item that
 * is not ours could be blocked by mistake.
 *
 * <p>## Why the recipe is registered at runtime
 *
 * <p>The recipe belongs to the plugin, not to the world: a map reset must not
 * take the craft with it, and a server that starts the jar on a fresh install
 * gets the recipe without installing a datapack. The output carries the PDC and
 * the {@code item_model} of the backpack, so what leaves the crafting table is
 * already the real item.
 */
public final class Backpack implements Listener {

    /** Item model definition: `assets/nascerdosol/items/icons/backpack.json`. */
    private static final String MODEL = "nascerdosol:icons/backpack";
    /** The same key names the recipe and the item tag. */
    private static final String ID = "backpack";

    private final Plugin plugin;
    private final ChestService chest;
    private final NamespacedKey key;

    public Backpack(Plugin plugin, ChestService chest) {
        this.plugin = plugin;
        this.chest = chest;
        this.key = NdsKeys.of(ID);
    }

    /**
     * Registers the craft and the right-click. Runs once at enable.
     *
     * <p>{@code removeRecipe} before {@code addRecipe} keeps a plugin reload
     * from logging "recipe already exists" and, more importantly, from leaving
     * the OLD result in the recipe book if the item ever changes.
     */
    public void register() {
        Bukkit.removeRecipe(key);

        ShapedRecipe recipe = new ShapedRecipe(key, item());
        // 8 leather around a chest. The chest alone is cheap; leather is the
        // real cost (4 cows) and keeps the backpack a mid-game item.
        recipe.shape("LLL", "LCL", "LLL");
        recipe.setIngredient('L', Material.LEATHER);
        recipe.setIngredient('C', Material.CHEST);
        // Without a category the recipe does not enter the recipe book tab; manual
        // crafting works, but the player does not discover the pattern on their own.
        recipe.setCategory(CraftingBookCategory.EQUIPMENT);
        Bukkit.addRecipe(recipe);

        Bukkit.getPluginManager().registerEvents(this, plugin);
    }

    /** The real item: name, lore, texture, stack size 1 and the tag. */
    public ItemStack item() {
        ItemStack stack = new ItemStack(Material.CHEST);
        ItemMeta meta = stack.getItemMeta();
        if (meta == null) {
            // A material that cannot have meta is not a material we chose;
            // returning the bare stack is the least surprising failure.
            return stack;
        }
        meta.displayName(Renderer.text("&d&lMochila NDS")
                .decoration(TextDecoration.ITALIC, false));
        meta.lore(List.of(
                Renderer.text("&7Abre o baú virtual de qualquer lugar.")
                        .decoration(TextDecoration.ITALIC, false),
                Renderer.text("&8Clique direito para usar.")
                        .decoration(TextDecoration.ITALIC, false)));
        NamespacedKey model = NamespacedKey.fromString(MODEL);
        if (model != null) {
            meta.setItemModel(model);
        }
        // One backpack per slot: stacking two would be two doors to the SAME
        // chest, and the player would lose one without understanding why.
        meta.setMaxStackSize(1);
        meta.getPersistentDataContainer().set(key, PersistentDataType.BYTE, (byte) 1);
        stack.setItemMeta(meta);
        return stack;
    }

    /** True only for the item this plugin made, not for a renamed chest. */
    public boolean matches(ItemStack stack) {
        if (stack == null || stack.getType() != Material.CHEST) {
            return false;
        }
        ItemMeta meta = stack.getItemMeta();
        return meta != null
                && meta.getPersistentDataContainer().has(key, PersistentDataType.BYTE);
    }

    /**
     * Right-click opens the virtual chest.
     *
     * <p>An interactable block under the cursor wins: opening a real chest or a
     * crafting table while holding the mochila must do what the block says. To
     * use the mochila on top of one of those, sneak — the same gesture vanilla
     * uses to bypass a block's own action.
     *
     * <p>The open is deferred one tick: {@code PlayerInteractEvent} still has
     * the item in use, and opening an inventory inside it makes the client see
     * "closed, opened" in the same instant.
     */
    @EventHandler(priority = EventPriority.HIGHEST)
    public void onInteract(PlayerInteractEvent event) {
        if (event.getAction() != org.bukkit.event.block.Action.RIGHT_CLICK_AIR
                && event.getAction() != org.bukkit.event.block.Action.RIGHT_CLICK_BLOCK) {
            return;
        }
        Player player = event.getPlayer();
        if (!matches(event.getItem())) {
            return;
        }
        // The client sends the offhand event too. If the main hand also holds
        // a mochila, the main-hand event is the one that opens; without this
        // guard the same click would ask the API twice.
        if (event.getHand() == EquipmentSlot.OFF_HAND
                && matches(player.getInventory().getItemInMainHand())) {
            return;
        }
        Block clicked = event.getClickedBlock();
        if (clicked != null && !player.isSneaking() && clicked.getType().isInteractable()) {
            return;
        }
        event.setCancelled(true);
        Bukkit.getScheduler().runTask(plugin, () -> chest.open(player, ContainerKind.STORAGE));
    }

    /**
     * A safety net for the recipe result: the interact handler already cancels
     * the placement, but a plugin that forces a place (WorldEdit, a schematic
     * tool) must not turn the mochila into a real chest.
     */
    @EventHandler(priority = EventPriority.HIGHEST, ignoreCancelled = true)
    public void onPlace(BlockPlaceEvent event) {
        if (matches(event.getItemInHand())) {
            event.setCancelled(true);
        }
    }
}
