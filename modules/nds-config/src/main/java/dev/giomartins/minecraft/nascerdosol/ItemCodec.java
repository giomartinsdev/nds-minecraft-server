package dev.giomartins.minecraft.nascerdosol;

import java.util.Base64;
import org.bukkit.Material;
import org.bukkit.inventory.ItemStack;

/**
 * Serializes an {@link ItemStack} into the opaque payload the API stores.
 *
 * <p>The API never parses this string — it is bytes in a column that come back
 * exactly as they left. That is the whole point: an enchantment, a custom name,
 * a damage value or a banner pattern lives in the item's NBT, and any
 * "material + amount" contract would silently drop all of it.
 *
 * <p>Paper's {@code serializeAsBytes}/{@code deserializeBytes} is the versioned
 * format: it survives a server upgrade better than the old
 * {@code ConfigurationSerializable} map, and it is one call instead of a
 * recursion over nested meta.
 *
 * <p>{@link #encode} always stores ONE unit. Quantity is {@code Result.item.amount},
 * a separate field, so 64 identical units are 64 copies of the same small
 * payload instead of one bigger one — and a partial delivery (a purchase of 4
 * from a listing of 64) is still the same bytes.
 */
public final class ItemCodec {

    private ItemCodec() {}

    /**
     * The payload of one unit, base64.
     *
     * <p>{@code null} for an empty hand: a listing without a payload would be a
     * promise the shop cannot keep, and the API refuses it. Encoding "air" would
     * make that refusal impossible.
     */
    public static String encode(ItemStack stack) {
        if (stack == null || stack.getType().isAir()) {
            return null;
        }
        ItemStack one = stack.clone();
        one.setAmount(1);
        return Base64.getEncoder().encodeToString(one.serializeAsBytes());
    }

    /**
     * Rebuilds one unit from the payload.
     *
     * <p>Returns {@code null} when the payload cannot be read: an item serialized
     * by a newer server version, or a corrupted row. The caller treats
     * {@code null} as "cannot deliver" and compensates — which is the honest
     * answer, because the alternative is dropping a barrier into the player's
     * inventory and calling it a delivery.
     */
    public static ItemStack decode(String data) {
        if (data == null || data.isBlank()) {
            return null;
        }
        try {
            ItemStack stack = ItemStack.deserializeBytes(Base64.getDecoder().decode(data));
            if (stack == null || stack.getType().isAir()) {
                return null;
            }
            stack.setAmount(1);
            return stack;
        } catch (RuntimeException e) {
            // Base64 error, unknown material, a format this server does not know:
            // all the same from here.
            return null;
        }
    }

    /** The display material, for the icon the menu draws. Never null. */
    public static String materialOf(ItemStack stack) {
        return stack == null ? "STONE" : stack.getType().name();
    }

    /**
     * The display name, for the menu and for the broadcast.
     *
     * <p>A renamed item keeps its name ({@code &6Espada do Alex}); an unnamed one
     * uses the material's readable form. The API truncates it and the renderer
     * shows it, so it is text, not a Component.
     */
    public static String nameOf(ItemStack stack) {
        if (stack == null) {
            return "Item";
        }
        var meta = stack.getItemMeta();
        if (meta != null && meta.hasDisplayName()) {
            var name = meta.displayName();
            if (name != null) {
                String plain = net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer
                        .plainText().serialize(name);
                if (!plain.isBlank()) {
                    return plain;
                }
            }
        }
        return readable(stack.getType());
    }

    /**
     * {@code GOLDEN_APPLE} becomes "Golden Apple".
     *
     * <p>Not every material has a clean name in this server version, so the split
     * is the portable fallback instead of a call that may return {@code null}.
     */
    public static String readable(Material material) {
        String[] words = material.name().toLowerCase(java.util.Locale.ROOT).split("_");
        StringBuilder out = new StringBuilder(material.name().length());
        for (String word : words) {
            if (word.isEmpty()) {
                continue;
            }
            if (!out.isEmpty()) {
                out.append(' ');
            }
            out.append(Character.toUpperCase(word.charAt(0))).append(word.substring(1));
        }
        return out.isEmpty() ? "Item" : out.toString();
    }
}
