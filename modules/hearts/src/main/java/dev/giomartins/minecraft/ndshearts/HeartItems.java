package dev.giomartins.minecraft.ndshearts;

import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import net.kyori.adventure.text.Component;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.plugin.Plugin;

/**
 * The CRAFTABLE heart ITEM — the bridge between the crafting table and ownership.
 *
 * <p>## Why an item exists, if "a heart is not an item"
 *
 * The rule remains: the effect is OWNERSHIP. The item is only what leaves the bench. Without it
 * there is no craft: a recipe needs a result, and the player has to carry
 * that result to the click that consumes it.
 *
 * <p>What leaves the bench is a renamed {@code NETHER_STAR}, with the key
 * {@link #KEY} written to the PDC. The appearance comes from the catalog icon, the name/lore
 * text from YAML. None of this is the heart — it is a voucher.
 *
 * <p>## Why PDC and not comparing material
 *
 * Because {@code NETHER_STAR} is a vanilla item: any Wither star
 * would turn into a heart for free. The PDC carries the {@code kind}, so
 * {@link UseListener} knows exactly which heart that item is worth, and a common
 * {@code NETHER_STAR} matches nothing.
 */
final class HeartItems {

    /** Key in the PDC of every heart item: value = {@code kind}. */
    static final String KEY = "heart";

    private final Plugin plugin;
    private final NamespacedKey key;

    HeartItems(Plugin plugin) {
        this.plugin = plugin;
        this.key = new NamespacedKey(plugin, KEY);
    }

    NamespacedKey key() {
        return key;
    }

    /** The item the bench produces for {@code h}. */
    ItemStack make(Heart h) {
        ItemStack item = new ItemStack(Material.NETHER_STAR);
        ItemMeta meta = item.getItemMeta();

        meta.displayName(Catalog.MM.deserialize("<!italic>" + h.name()));
        List<Component> lore = new ArrayList<>();
        lore.add(Catalog.MM.deserialize("<dark_gray>Use com o botão direito para absorver."));
        for (String line : h.lore()) {
            lore.add(Catalog.MM.deserialize(line));
        }
        lore.add(Catalog.MM.deserialize("<dark_gray>Coração craftável."));
        meta.lore(lore);

        // Heart appearance: the glint is purely visual. `setEnchantmentGlintOverride`
        // exists in 26.3 and does not invent a real enchantment on the item.
        meta.setEnchantmentGlintOverride(Boolean.TRUE);
        meta.getPersistentDataContainer().set(key, PersistentDataType.STRING, h.kind());

        item.setItemMeta(meta);
        return item;
    }

    /**
     * The {@code kind} stored in this item, or {@code null} if it is not a heart.
     *
     * <p>Null-tolerant: called on every click, including with an empty
     * hand.
     */
    String kindOf(ItemStack stack) {
        if (stack == null || stack.getType() != Material.NETHER_STAR || !stack.hasItemMeta()) {
            return null;
        }
        ItemMeta meta = stack.getItemMeta();
        if (meta == null) {
            return null;
        }
        String kind = meta.getPersistentDataContainer().get(key, PersistentDataType.STRING);
        return kind == null ? null : kind.toLowerCase(Locale.ROOT);
    }
}
