package dev.giomartins.minecraft.ndscommon;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.TextDecoration;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;
import org.bukkit.Bukkit;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.inventory.ItemFlag;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.RecipeChoice;
import org.bukkit.inventory.ShapedRecipe;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.plugin.Plugin;

/**
 * The nine custom items, the crafts and their identity in the PDC.
 *
 * <p>## Why PDC and not just CustomModelData
 *
 * <p>CMD is the bridge to Bedrock/Geyser: the Geyser mapping swaps the vanilla
 * item for the Bedrock item by number. The PDC is the identity in JAVA: a
 * player can rename the item, enchant it, or a plugin can change the CMD. The
 * {@code ndscommon:item} string travels with the stack and says what it IS; the CMD
 * only says how it LOOKS.
 *
 * <p>## Why the crafts are registered on boot
 *
 * <p>A Bukkit recipe does not persist in the world: it lives in the server's
 * memory. Registering again on every boot is normal; the {@code removeRecipe}
 * beforehand avoids duplication when the plugin is reloaded by hot reload.
 */
public final class Items {

    public static final String GOLD_SADDLE = "gold_saddle";
    public static final String DIAMOND_SADDLE = "diamond_saddle";
    public static final String GOLDEN_SEED = "golden_seed";
    public static final String GOLDEN_WHEAT = "golden_wheat";
    public static final String SUPREME_APPLE = "supreme_apple";
    public static final String GOLDEN_BONE = "golden_bone";
    public static final String GOLDEN_HONEYCOMB = "golden_honeycomb";
    public static final String GOLDEN_KELP = "golden_kelp";
    public static final String STAR_MEMBRANE = "star_membrane";

    private static final LegacyComponentSerializer LEGACY =
            LegacyComponentSerializer.legacyAmpersand();

    private static final Map<String, Def> DEFS = defs();

    private final Plugin plugin;
    private final NamespacedKey itemKey;
    private final NamespacedKey ownerKey;
    private final NamespacedKey saddleKey;
    private final NamespacedKey baseSpeedKey;
    private final NamespacedKey baseJumpKey;

    public Items(Plugin plugin) {
        this.plugin = plugin;
        this.itemKey = new NamespacedKey(plugin, "item");
        this.ownerKey = new NamespacedKey(plugin, "owner");
        this.saddleKey = new NamespacedKey(plugin, "saddle");
        this.baseSpeedKey = new NamespacedKey(plugin, "base_speed");
        this.baseJumpKey = new NamespacedKey(plugin, "base_jump");
    }

    public NamespacedKey itemKey() {
        return itemKey;
    }

    public NamespacedKey ownerKey() {
        return ownerKey;
    }

    public NamespacedKey saddleKey() {
        return saddleKey;
    }

    public NamespacedKey baseSpeedKey() {
        return baseSpeedKey;
    }

    public NamespacedKey baseJumpKey() {
        return baseJumpKey;
    }

    /** All ids, in the order {@code /ndsgive} lists them. */
    public List<String> ids() {
        return List.copyOf(DEFS.keySet());
    }

    public boolean exists(String id) {
        return DEFS.containsKey(normalize(id));
    }

    /** A catalog item, with the PDC and item_model already applied. */
    public ItemStack create(String id) {
        Def def = DEFS.get(normalize(id));
        if (def == null) {
            return null;
        }
        ItemStack stack = new ItemStack(def.material());
        ItemMeta meta = stack.getItemMeta();
        meta.displayName(text(def.name()));
        List<Component> lore = new ArrayList<>(def.lore().size());
        for (String line : def.lore()) {
            lore.add(text(line));
        }
        meta.lore(lore);
        meta.setCustomModelData(def.customModelData());
        // 26.3: the `item_model` points to the item DEFINITION
        // (`assets/ndscommon/items/<id>.json`), which in turn references the
        // model (`models/item/<id>.json`). The CMD stays for Geyser, which
        // still speaks the v1 mapping vocabulary.
        meta.setItemModel(new NamespacedKey(plugin, def.id()));
        meta.setEnchantmentGlintOverride(def.glint());
        meta.addItemFlags(ItemFlag.HIDE_ATTRIBUTES, ItemFlag.HIDE_ENCHANTS);
        meta.getPersistentDataContainer().set(itemKey, PersistentDataType.STRING, def.id());
        stack.setItemMeta(meta);
        return stack;
    }

    public ItemStack create(String id, int amount) {
        ItemStack stack = create(id);
        if (stack != null) {
            stack.setAmount(Math.max(1, Math.min(64, amount)));
        }
        return stack;
    }

    /** The custom id of the stack, or {@code null} on a vanilla item. */
    public String idOf(ItemStack stack) {
        if (stack == null || stack.getType().isAir() || !stack.hasItemMeta()) {
            return null;
        }
        ItemMeta meta = stack.getItemMeta();
        String id = meta.getPersistentDataContainer().get(itemKey, PersistentDataType.STRING);
        if (id != null) {
            return id;
        }
        // Legacy item (before the PDC) or reissued by another plugin: the CMD
        // still identifies it. Without that, a gold saddle from a chest would become vanilla.
        if (meta.hasCustomModelData()) {
            int cmd = meta.getCustomModelData();
            for (Def def : DEFS.values()) {
                if (def.customModelData() == cmd) {
                    return def.id();
                }
            }
        }
        return null;
    }

    public boolean isCustom(ItemStack stack, String id) {
        return id.equals(idOf(stack));
    }

    /** The saddle the stack represents: custom by PDC, vanilla by material. */
    public SaddleKind saddleOf(ItemStack stack) {
        String id = idOf(stack);
        SaddleKind custom = SaddleKind.byItemId(id);
        if (custom != SaddleKind.NONE) {
            return custom;
        }
        if (stack != null && stack.getType() == Material.SADDLE) {
            return SaddleKind.NORMAL;
        }
        return SaddleKind.NONE;
    }

    public boolean isSaddle(ItemStack stack) {
        return saddleOf(stack) != SaddleKind.NONE;
    }

    public ItemStack saddleItem(SaddleKind kind) {
        return kind.custom() ? create(kind.itemId()) : new ItemStack(Material.SADDLE);
    }

    /* ----------------------------------------------------------- crafts */

    public void registerRecipes() {
        register(GOLD_SADDLE, Material.GOLD_INGOT,
                new RecipeChoice.MaterialChoice(Material.SADDLE));
        register(DIAMOND_SADDLE, Material.DIAMOND,
                new RecipeChoice.ExactChoice(create(GOLD_SADDLE)));
        register(SUPREME_APPLE, Material.GOLD_INGOT,
                new RecipeChoice.MaterialChoice(Material.APPLE));
        register(GOLDEN_SEED, Material.GOLD_NUGGET,
                new RecipeChoice.MaterialChoice(Material.WHEAT_SEEDS));
        register(GOLDEN_WHEAT, Material.GOLD_NUGGET,
                new RecipeChoice.MaterialChoice(Material.WHEAT));
        register(GOLDEN_BONE, Material.GOLD_NUGGET,
                new RecipeChoice.MaterialChoice(Material.BONE));
        register(GOLDEN_HONEYCOMB, Material.GOLD_INGOT,
                new RecipeChoice.MaterialChoice(Material.HONEYCOMB));
        register(GOLDEN_KELP, Material.GOLD_NUGGET,
                new RecipeChoice.MaterialChoice(Material.SEAGRASS));
        register(STAR_MEMBRANE, Material.AMETHYST_SHARD,
                new RecipeChoice.MaterialChoice(Material.PHANTOM_MEMBRANE));
    }

    public void unregisterRecipes() {
        for (String id : DEFS.keySet()) {
            Bukkit.removeRecipe(new NamespacedKey(plugin, id));
        }
    }

    private void register(String id, Material edge, RecipeChoice center) {
        NamespacedKey key = new NamespacedKey(plugin, id);
        ShapedRecipe recipe = new ShapedRecipe(key, create(id));
        recipe.shape("EEE", "ECE", "EEE");
        recipe.setIngredient('E', edge);
        recipe.setIngredient('C', center);
        Bukkit.removeRecipe(key);
        Bukkit.addRecipe(recipe);
    }

    /* --------------------------------------------------------- internos */

    private static String normalize(String id) {
        return id == null ? "" : id.trim().toLowerCase(Locale.ROOT);
    }

    private static Component text(String legacy) {
        return LEGACY.deserialize(legacy).decoration(TextDecoration.ITALIC, false);
    }

    private record Def(
            String id,
            Material material,
            int customModelData,
            String name,
            List<String> lore,
            boolean glint) {
    }

    private static Map<String, Def> defs() {
        Map<String, Def> map = new LinkedHashMap<>();
        add(map, GOLD_SADDLE, Material.SADDLE, 1001, "&6Sela de Ouro", true,
                "&7A sela padrão do servidor.",
                "&7Velocidade e pulo em &f100%&7.",
                "&7Ativa a habilidade da montaria.",
                "",
                "&8Craft: 8 barras de ouro + 1 sela.");
        add(map, DIAMOND_SADDLE, Material.SADDLE, 1002, "&bSela de Diamante", true,
                "&7125% melhor que a de ouro.",
                "&7Velocidade e pulo em &f225%&7.",
                "&7Habilidade no nível máximo.",
                "",
                "&8Craft: 8 diamantes + 1 sela de ouro.");
        add(map, SUPREME_APPLE, Material.APPLE, 2003, "&6Maçã Dourada Suprema", true,
                "&7Item de doma para &fCavalos&7.",
                "&7Chance alta de domar.",
                "",
                "&8Craft: 8 barras de ouro + 1 maçã.");
        add(map, GOLDEN_SEED, Material.WHEAT_SEEDS, 2001, "&6Semente de Ouro", true,
                "&7Item de doma para &fGalinhas&7.",
                "&7Chance alta de domar.",
                "",
                "&8Craft: 8 pepitas de ouro + 1 semente.");
        add(map, GOLDEN_WHEAT, Material.WHEAT, 2002, "&6Trigo Dourado", true,
                "&7Item de doma para &fVacas&7.",
                "&7Chance alta de domar.",
                "",
                "&8Craft: 8 pepitas de ouro + 1 trigo.");
        add(map, GOLDEN_BONE, Material.BONE, 2004, "&6Osso Dourado", true,
                "&7Item de doma para &fLobos&7.",
                "&7Chance alta de domar.",
                "",
                "&8Craft: 8 pepitas de ouro + 1 osso.");
        add(map, GOLDEN_HONEYCOMB, Material.HONEYCOMB, 2005, "&6Favo Dourado", true,
                "&7Item de doma para &fAbelhas&7.",
                "&7Chance alta de domar.",
                "",
                "&8Craft: 8 barras de ouro + 1 favo.");
        add(map, GOLDEN_KELP, Material.SEAGRASS, 2006, "&6Alga Dourada", true,
                "&7Item de doma para &fTartarugas&7.",
                "&7Chance alta de domar.",
                "",
                "&8Craft: 8 pepitas de ouro + 1 erva marinha.");
        add(map, STAR_MEMBRANE, Material.PHANTOM_MEMBRANE, 2007, "&5Membrana Estelar", true,
                "&7Item de doma para &fPhantoms&7.",
                "&7Chance alta de domar.",
                "",
                "&8Craft: 8 fragmentos de ametista + 1 membrana.");
        return map;
    }

    private static void add(Map<String, Def> map, String id, Material material, int cmd,
            String name, boolean glint, String... lore) {
        map.put(id, new Def(id, material, cmd, name, List.of(lore), glint));
    }
}
