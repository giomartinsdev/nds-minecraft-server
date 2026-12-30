package dev.giomartins.minecraft.professions;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.NamedTextColor;
import net.kyori.adventure.text.format.TextDecoration;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;
import org.bukkit.Bukkit;
import org.bukkit.Material;
import org.bukkit.Tag;
import org.bukkit.NamespacedKey;
import org.bukkit.inventory.ItemFlag;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.RecipeChoice;
import org.bukkit.inventory.ShapedRecipe;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.persistence.PersistentDataType;

/**
 * Items, recipes and the tiny tags the third abilities put on gear.
 *
 * <p>Every craftable third ability is a custom item: base block in the centre
 * and eight diamonds around it. The item carries its own id in the persistent
 * data container, so a renamed or re-lored item is still recognised and a
 * player cannot forge one with an anvil rename.
 */
final class ThirdAbilityItems {

    record Def(String kind, String profession, Material base, String name, String hint) {
        boolean block() {
            return !"knife".equals(kind);
        }
    }

    private static final Map<String, Def> DEFS = new LinkedHashMap<>();

    static {
        def("diamond_furnace", "cozinheiro", Material.FURNACE,
                "Forno de Diamante", "Funde e cozinha 4x mais rápido.");
        def("diamond_greenhouse", "agricultor", Material.COMPOSTER,
                "Estufa de Diamante", "Plantações num raio de 8 crescem 2x mais rápido.");
        def("tide_trap", "pescador", Material.BARREL,
                "Armadilha de Maré", "Coloque na água; acumula até 3 capturas.");
        def("extraction_altar", "encantador", Material.ENCHANTING_TABLE,
                "Altar de Extração", "Transfere 1 encantamento (1 nível abaixo) por 10 níveis.");
        def("knife", "acougueiro", Material.IRON_SWORD,
                "Faca de Corte Nobre", "Abate animais: drops cozidos direto no inventário.");
        def("diamond_stable", "pastor", Material.HAY_BLOCK,
                "Estábulo de Diamante", "Recolhe lã, ovos, leite e mel num ciclo automático.");
        def("mix_cauldron", "alquimista", Material.CAULDRON,
                "Caldeirão de Mistura", "Combina duas poções em uma só, sem debuff.");
        def("plating_table", "armeiro", Material.SMITHING_TABLE,
                "Mesa de Blindagem", "Aplica Blindagem de Diamante uma vez por armadura.");
        def("tool_bench", "ferramenteiro", Material.GRINDSTONE,
                "Bancada de Ferramentas", "Aplica Ponta de Diamante uma vez por ferramenta.");
        def("forge_table", "ferreiro", Material.ANVIL,
                "Mesa de Forja", "Restaura e aplica Têmpera uma vez por arma.");
        def("watch_tower", "flecheiro", Material.TARGET,
                "Torre de Vigia", "Atira em hostis no raio de 12; consome flechas.");
        def("diamond_nursery", "lenhador", Material.OAK_LOG,
                "Viveiro de Diamante", "Planta e aduba mudas num raio de 8.");
        def("hunt_altar", "cacador", Material.BONE_BLOCK,
                "Altar de Caça", "Suga drops de hostis mortos em até 12 blocos.");
    }

    private static void def(String kind, String profession, Material base, String name, String hint) {
        DEFS.put(kind, new Def(kind, profession, base, name, hint));
    }

    private final NdsProfessionsPlugin plugin;
    final NamespacedKey itemKey;
    final NamespacedKey platingKey;
    final NamespacedKey toolTipKey;
    final NamespacedKey temperedKey;
    private final List<NamespacedKey> recipes = new ArrayList<>();

    ThirdAbilityItems(NdsProfessionsPlugin plugin) {
        this.plugin = plugin;
        this.itemKey = new NamespacedKey(plugin, "ability_item");
        this.platingKey = new NamespacedKey(plugin, "prof_plating");
        this.toolTipKey = new NamespacedKey(plugin, "prof_tool_tip");
        this.temperedKey = new NamespacedKey(plugin, "prof_tempered");
    }

    static Def def(String kind) {
        return DEFS.get(kind);
    }

    static Map<String, Def> defs() {
        return DEFS;
    }

    /** Registers the thirteen recipes, all in the 8-diamonds-around pattern. */
    void registerRecipes() {
        removeRecipes();
        for (Def def : DEFS.values()) {
            NamespacedKey key = new NamespacedKey(plugin, "third_" + def.kind());
            ShapedRecipe recipe = new ShapedRecipe(key, create(def.kind()));
            recipe.shape("DDD", "DBD", "DDD");
            recipe.setIngredient('D', Material.DIAMOND);
            if ("diamond_nursery".equals(def.kind())) {
                recipe.setIngredient('B', new RecipeChoice.MaterialChoice(Tag.LOGS));
            } else {
                recipe.setIngredient('B', def.base());
            }
            Bukkit.removeRecipe(key);
            Bukkit.addRecipe(recipe);
            recipes.add(key);
        }
    }

    void removeRecipes() {
        for (NamespacedKey key : recipes) {
            Bukkit.removeRecipe(key);
        }
        recipes.clear();
    }

    NamespacedKey recipeKey(String kind) {
        return new NamespacedKey(plugin, "third_" + kind);
    }

    ItemStack create(String kind) {
        Def def = DEFS.get(kind);
        if (def == null) {
            return new ItemStack(Material.AIR);
        }
        ItemStack stack = new ItemStack(def.base(), 1);
        ItemMeta meta = stack.getItemMeta();
        if (meta == null) {
            return stack;
        }
        meta.displayName(Component.text(def.name(), NamedTextColor.GOLD)
                .decoration(TextDecoration.ITALIC, false));
        List<Component> lore = new ArrayList<>();
        lore.add(Component.text(def.hint(), NamedTextColor.GRAY)
                .decoration(TextDecoration.ITALIC, false));
        lore.add(Component.text("Só " + professionName(def.profession())
                + " nível 25 pode craftar, usar" + (def.block() ? " e quebrar." : "."),
                NamedTextColor.DARK_GRAY).decoration(TextDecoration.ITALIC, false));
        meta.lore(lore);
        meta.addItemFlags(ItemFlag.HIDE_ATTRIBUTES);
        // The pack draws every level-25 ability with its own sprite
        // (`nascerdosol:icons/hab_<kind>`). The material stays as the fallback
        // for a client without the pack; the PDC stays as the identity.
        NamespacedKey model = NamespacedKey.fromString("nascerdosol:icons/hab_" + def.kind());
        if (model != null) {
            meta.setItemModel(model);
        }
        meta.getPersistentDataContainer().set(itemKey, PersistentDataType.STRING, def.kind());
        stack.setItemMeta(meta);
        return stack;
    }

    private static String professionName(String id) {
        Catalog.Profession p = Catalog.mainProfession(id);
        return p == null ? id : p.name();
    }

    String kindOf(ItemStack stack) {
        if (stack == null || stack.getType().isAir() || !stack.hasItemMeta()) {
            return null;
        }
        ItemMeta meta = stack.getItemMeta();
        if (meta == null) {
            return null;
        }
        return meta.getPersistentDataContainer().get(itemKey, PersistentDataType.STRING);
    }

    String professionOfKind(String kind) {
        Def def = DEFS.get(kind);
        return def == null ? null : def.profession();
    }

    boolean has(ItemStack stack, NamespacedKey key) {
        if (stack == null || stack.getType().isAir() || !stack.hasItemMeta()) {
            return false;
        }
        ItemMeta meta = stack.getItemMeta();
        return meta != null && meta.getPersistentDataContainer().has(key, PersistentDataType.BYTE);
    }

    void mark(ItemStack stack, NamespacedKey key, String... loreLines) {
        if (stack == null || stack.getType().isAir()) {
            return;
        }
        ItemMeta meta = stack.getItemMeta();
        if (meta == null) {
            return;
        }
        meta.getPersistentDataContainer().set(key, PersistentDataType.BYTE, (byte) 1);
        if (loreLines != null && loreLines.length > 0) {
            List<Component> lore = meta.lore() == null
                    ? new ArrayList<>() : new ArrayList<>(meta.lore());
            for (String line : loreLines) {
                if (line != null && !line.isEmpty()) {
                    lore.add(LegacyComponentSerializer.legacySection()
                            .deserialize("§8" + line));
                }
            }
            meta.lore(lore);
        }
        stack.setItemMeta(meta);
    }
}
