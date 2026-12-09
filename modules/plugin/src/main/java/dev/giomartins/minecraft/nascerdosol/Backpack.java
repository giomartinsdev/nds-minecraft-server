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
 * A mochila: um item craftável que abre o baú virtual direto, sem passar pelo
 * menu.
 *
 * <p>## Por que um item, e não outro botão no menu
 *
 * <p>O baú virtual já existe em {@code /nds -> Baú virtual}; a mochila é o
 * atalho para quem está longe do spawn. Ela não guarda nada: o conteúdo
 * continua sendo o mesmo baú da API, então o que o jogador põe pela mochila
 * aparece no menu e vice-versa. O item é só uma porta.
 *
 * <p>## Por que marcamos o item
 *
 * <p>O nome e a textura são cosméticos: qualquer jogador pode renomear um baú
 * ou usar o mesmo {@code item_model}. A identidade vem de uma chave no
 * {@link org.bukkit.persistence.PersistentDataContainer}, que sobrevive a
 * passar pelo baú, pela prateleira e pelo serializador do {@link ItemCodec}.
 * Sem isso, um baú renomeado abriria o baú virtual — e um item que não é nosso
 * poderia ser bloqueado por engano.
 *
 * <p>## Por que a receita é registrada em runtime
 *
 * <p>A receita é do plugin, não do mundo: um reset de mapa não pode levar o
 * craft junto, e um servidor que sobe o jar numa instalação nova ganha a
 * receita sem instalar datapack. O resultado carrega o PDC e o
 * {@code item_model} da mochila, então o que sai da bancada já é o item de
 * verdade.
 */
final class Backpack implements Listener {

    /** Item model definition: `assets/nascerdosol/items/icons/backpack.json`. */
    private static final String MODEL = "nascerdosol:icons/backpack";
    /** The same key names the recipe and the item tag. */
    private static final String ID = "backpack";

    private final Plugin plugin;
    private final ChestService chest;
    private final NamespacedKey key;

    Backpack(Plugin plugin, ChestService chest) {
        this.plugin = plugin;
        this.chest = chest;
        this.key = new NamespacedKey(plugin, ID);
    }

    /**
     * Registers the craft and the right-click. Runs once at enable.
     *
     * <p>{@code removeRecipe} before {@code addRecipe} keeps a plugin reload
     * from logging "recipe already exists" and, more importantly, from leaving
     * the OLD result in the recipe book if the item ever changes.
     */
    void register() {
        Bukkit.removeRecipe(key);

        ShapedRecipe recipe = new ShapedRecipe(key, item());
        // 8 couros em volta de um baú. O baú sozinho é barato; o couro é o
        // custo real (4 vacas) e mantém a mochila como item de meio de jogo.
        recipe.shape("LLL", "LCL", "LLL");
        recipe.setIngredient('L', Material.LEATHER);
        recipe.setIngredient('C', Material.CHEST);
        // Sem categoria a receita não entra na aba do livro de receitas; o
        // craft manual funciona, mas o jogador não descobre o padrão sozinho.
        recipe.setCategory(CraftingBookCategory.EQUIPMENT);
        Bukkit.addRecipe(recipe);

        Bukkit.getPluginManager().registerEvents(this, plugin);
    }

    /** The real item: name, lore, texture, stack size 1 and the tag. */
    ItemStack item() {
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
        // Uma mochila por slot: empilhar duas seria duas portas para o MESMO
        // baú, e o jogador perderia uma sem entender por quê.
        meta.setMaxStackSize(1);
        meta.getPersistentDataContainer().set(key, PersistentDataType.BYTE, (byte) 1);
        stack.setItemMeta(meta);
        return stack;
    }

    /** True only for the item this plugin made, not for a renamed chest. */
    boolean matches(ItemStack stack) {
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
        Bukkit.getScheduler().runTask(plugin, () -> chest.open(player, ChestService.Kind.STORAGE));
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
