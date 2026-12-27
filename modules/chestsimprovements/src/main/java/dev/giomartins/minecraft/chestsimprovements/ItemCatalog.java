package dev.giomartins.minecraft.chestsimprovements;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.TextDecoration;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.inventory.ItemFlag;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.RecipeChoice;
import org.bukkit.inventory.ShapedRecipe;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.plugin.Plugin;

/** Custom items, PDC identity and crafts of the chest/pipes module. */
public final class ItemCatalog {

    public static final String CHEST_COPPER = "chest_copper";
    public static final String CHEST_IRON = "chest_iron";
    public static final String CHEST_GOLD = "chest_gold";
    public static final String CHEST_DIAMOND = "chest_diamond";
    public static final String CHEST_NETHERITE = "chest_netherite";
    public static final String PIPE = "pipe";
    public static final String WRENCH = "wrench";

    private static final LegacyComponentSerializer LEGACY =
            LegacyComponentSerializer.legacyAmpersand();

    private record Def(String id, Material material, String name, List<String> lore,
                       int cmd, boolean glint, String tier) {}

    private static final Map<String, Def> DEFS = defs();
    private static final Map<Integer, String> BY_CMD = byCmd();

    private static Map<String, Def> defs() {
        Map<String, Def> m = new LinkedHashMap<>();
        m.put(CHEST_COPPER, new Def(CHEST_COPPER, Material.CHEST, "&6&lBaú de Cobre",
                List.of("&7Capacidade: &f45 slots", "&7Estilo Iron Chests", "", "&eColoque para usar."),
                7001, false, "copper"));
        m.put(CHEST_IRON, new Def(CHEST_IRON, Material.CHEST, "&f&lBaú de Ferro",
                List.of("&7Capacidade: &f54 slots", "&7Estilo Iron Chests", "", "&eColoque para usar."),
                7002, false, "iron"));
        m.put(CHEST_GOLD, new Def(CHEST_GOLD, Material.CHEST, "&e&lBaú de Ouro",
                List.of("&7Capacidade: &f72 slots", "&7Estilo Iron Chests", "", "&eColoque para usar."),
                7003, true, "gold"));
        m.put(CHEST_DIAMOND, new Def(CHEST_DIAMOND, Material.CHEST, "&b&lBaú de Diamante",
                List.of("&7Capacidade: &f90 slots", "&7Estilo Iron Chests", "", "&eColoque para usar."),
                7004, true, "diamond"));
        m.put(CHEST_NETHERITE, new Def(CHEST_NETHERITE, Material.CHEST, "&8&lBaú de Netherita",
                List.of("&7Capacidade: &f108 slots", "&7Estilo Iron Chests", "", "&eColoque para usar."),
                7005, true, "netherite"));
        m.put(PIPE, new Def(PIPE, Material.IRON_BARS, "&7&lPipe",
                List.of("&7Transporta itens entre inventários.", "&7Use a Wrench para configurar:", "&fExtract &7/ &fInsert &7/ &fDisabled", "", "&eColoque para conectar."),
                7006, false, ""));
        m.put(WRENCH, new Def(WRENCH, Material.SHEARS, "&c&lWrench",
                List.of("&7Clique com botão direito em um Pipe", "&7para alternar o modo:", "&fExtract &8→ &fInsert &8→ &fDisabled"),
                7007, false, ""));
        return m;
    }

    private static Map<Integer, String> byCmd() {
        Map<Integer, String> m = new LinkedHashMap<>();
        for (Def d : DEFS.values()) {
            m.put(d.cmd(), d.id());
        }
        return m;
    }

    private final Plugin plugin;
    private final NamespacedKey itemKey;

    public ItemCatalog(Plugin plugin) {
        this.plugin = plugin;
        this.itemKey = new NamespacedKey(plugin, "item");
    }

    public NamespacedKey itemKey() {
        return itemKey;
    }

    public List<String> ids() {
        return new ArrayList<>(DEFS.keySet());
    }

    public boolean exists(String id) {
        return DEFS.containsKey(normalize(id));
    }

    public ItemStack create(String id) {
        Def def = DEFS.get(normalize(id));
        if (def == null) {
            return null;
        }
        ItemStack stack = new ItemStack(def.material());
        ItemMeta meta = stack.getItemMeta();
        meta.displayName(text(def.name()).decoration(TextDecoration.ITALIC, false));
        List<Component> lore = new ArrayList<>();
        for (String line : def.lore()) {
            lore.add(text(line).decoration(TextDecoration.ITALIC, false));
        }
        meta.lore(lore);
        meta.setCustomModelData(def.cmd());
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

    public String idOf(ItemStack stack) {
        if (stack == null || stack.getType().isAir() || !stack.hasItemMeta()) {
            return null;
        }
        ItemMeta meta = stack.getItemMeta();
        String id = meta.getPersistentDataContainer().get(itemKey, PersistentDataType.STRING);
        if (id != null && DEFS.containsKey(id)) {
            return id;
        }
        if (meta.hasCustomModelData()) {
            return BY_CMD.get(meta.getCustomModelData());
        }
        return null;
    }

    public boolean is(ItemStack stack, String id) {
        return id.equals(idOf(stack));
    }

    public String tierOfChest(ItemStack stack) {
        Def d = DEFS.get(idOf(stack));
        return d == null ? null : (d.tier().isEmpty() ? null : d.tier());
    }

    public String chestItemForTier(String tier) {
        for (Def d : DEFS.values()) {
            if (d.tier().equalsIgnoreCase(tier) && !d.tier().isEmpty()) {
                return d.id();
            }
        }
        return null;
    }

    public void registerRecipes() {
        List<String> ids = List.of(CHEST_COPPER, CHEST_IRON, CHEST_GOLD, CHEST_DIAMOND, CHEST_NETHERITE, PIPE, WRENCH);
        for (String id : ids) {
            NamespacedKey key = new NamespacedKey(plugin, "recipe_" + id);
            plugin.getServer().removeRecipe(key);
        }
        chestRecipe(CHEST_COPPER, 'C', Material.COPPER_INGOT, null);
        chestRecipe(CHEST_IRON, 'I', Material.IRON_INGOT, CHEST_COPPER);
        chestRecipe(CHEST_GOLD, 'G', Material.GOLD_INGOT, CHEST_IRON);
        chestRecipe(CHEST_DIAMOND, 'D', Material.DIAMOND, CHEST_GOLD);
        chestRecipe(CHEST_NETHERITE, 'N', Material.NETHERITE_INGOT, CHEST_DIAMOND);

        ShapedRecipe pipe = new ShapedRecipe(new NamespacedKey(plugin, "recipe_" + PIPE), create(PIPE));
        pipe.shape("I I", "IGI", "I I");
        pipe.setIngredient('I', Material.IRON_INGOT);
        pipe.setIngredient('G', Material.GLASS);
        plugin.getServer().addRecipe(pipe);

        ShapedRecipe wrench = new ShapedRecipe(new NamespacedKey(plugin, "recipe_" + WRENCH), create(WRENCH));
        wrench.shape("I I", "III", " S ");
        wrench.setIngredient('I', Material.IRON_INGOT);
        wrench.setIngredient('S', Material.STICK);
        plugin.getServer().addRecipe(wrench);
    }

    private void chestRecipe(String id, char symbol, Material material, String previous) {
        ShapedRecipe recipe = new ShapedRecipe(new NamespacedKey(plugin, "recipe_" + id), create(id));
        String row = String.valueOf(symbol).repeat(3);
        String mid = symbol + "X" + symbol;
        recipe.shape(row, mid, row);
        recipe.setIngredient(symbol, material);
        recipe.setIngredient('X', previous == null
                ? new RecipeChoice.MaterialChoice(Material.CHEST)
                : new RecipeChoice.ExactChoice(create(previous)));
        plugin.getServer().addRecipe(recipe);
    }

    public static Component text(String input) {
        return LEGACY.deserialize(input == null ? "" : input);
    }

    private static String normalize(String id) {
        return id == null ? "" : id.trim().toLowerCase(Locale.ROOT);
    }
}
