package dev.giomartins.minecraft.nascerdosol;

import java.util.ArrayList;
import java.util.List;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.EnchantmentStorageMeta;
import org.bukkit.inventory.meta.ItemMeta;

/**
 * Builds the {@link ItemStack} of a city item from the recipe the API sent.
 *
 * <p>## Why the recipe and not bytes
 *
 * <p>Every other item in this plugin travels as an opaque base64 payload, because
 * the seller's hand is the only place its NBT exists. An item bought from the
 * MUNICIPALITY has no seller: nothing was ever serialized, and a payload built
 * outside the running server would break on the next upgrade and would not exist
 * for Bedrock at all. So the API describes what the item IS — material, name,
 * enchantments, lore — and this class assembles it with the Paper API.
 *
 * <p>## Why a level above vanilla is allowed
 *
 * <p>{@code addEnchant(enchantment, level, true)} takes any level: the client
 * draws whatever it receives, and Efficiency VI is the reward for reaching level
 * 25. The server caps nothing here on purpose — the catalogue is the ceiling.
 *
 * <p>## Why an unknown id is dropped instead of failing
 *
 * <p>A catalogue row can name an enchantment this server version does not know
 * (a typo, an upgrade, a mod). Losing that one line of the tooltip is a smaller
 * loss than refusing the whole purchase the player already paid for.
 */
public final class ItemBuilder {

    private static final LegacyComponentSerializer LEGACY =
            LegacyComponentSerializer.legacyAmpersand();

    private ItemBuilder() {}

    /**
     * The item described by {@code spec}, or {@code null} when the material does
     * not exist.
     *
     * <p>{@code null} is the honest answer: the caller cannot deliver an item it
     * could not build, and must compensate instead of putting a barrier in the
     * inventory and calling it a delivery.
     */
    public static ItemStack build(Dto.DeliveredItem spec) {
        Material material = Material.matchMaterial(spec.material() == null ? "" : spec.material());
        if (material == null || material.isAir()) {
            return null;
        }
        ItemStack stack = new ItemStack(material);

        ItemMeta meta = stack.getItemMeta();
        if (meta == null) {
            return stack;
        }
        if (spec.name() != null && !spec.name().isEmpty()) {
            meta.displayName(LEGACY.deserialize(spec.name()));
        }
        if (spec.lore() != null && !spec.lore().isEmpty()) {
            List<net.kyori.adventure.text.Component> lore = new ArrayList<>(spec.lore().size());
            for (String line : spec.lore()) {
                lore.add(LEGACY.deserialize(line));
            }
            meta.lore(lore);
        }
        if (spec.enchants() != null) {
            // An enchanted book carries STORED enchantments. `addEnchant` on the
            // book only paints the glint: the anvil then finds nothing to apply
            // and refuses it. Same bug the fisherman's treasure had.
            EnchantmentStorageMeta book =
                    meta instanceof EnchantmentStorageMeta storage ? storage : null;
            for (Dto.Enchant enchant : spec.enchants()) {
                Enchantment found = enchantment(enchant.id());
                if (found == null) {
                    continue;
                }
                int level = Math.max(1, enchant.level());
                // `true` = ignore the vanilla level cap. That flag IS the feature:
                // the top of each catalogue is above what a book can teach.
                if (book != null) {
                    book.addStoredEnchant(found, level, true);
                } else {
                    meta.addEnchant(found, level, true);
                }
            }
        }
        stack.setItemMeta(meta);
        return stack;
    }

    /**
     * The enchantment for a vanilla key, or {@code null} if this server does not
     * have it.
     *
     * <p>A Registry lookup and not a switch over the enum: an enchantment added by
     * a game update works without a code change, and one removed by an update
     * degrades to "not applied" instead of throwing at class load.
     */
    private static Enchantment enchantment(String id) {
        if (id == null || id.isBlank()) {
            return null;
        }
        String key = id.toLowerCase(java.util.Locale.ROOT).trim();
        if (key.contains(":")) {
            key = key.substring(key.indexOf(':') + 1);
        }
        Enchantment found = Registry.ENCHANTMENT.get(NamespacedKey.minecraft(key));
        if (found != null) {
            return found;
        }
        // Legacy names ("DAMAGE_ALL" for sharpness) and the friendly ones the
        // catalogue may carry ("sharpness"): matchMaterial-style resolution.
        for (Enchantment candidate : Registry.ENCHANTMENT) {
            if (candidate.getKey().getKey().equalsIgnoreCase(key)
                    || candidate.getName().equalsIgnoreCase(key)) {
                return candidate;
            }
        }
        return null;
    }
}
