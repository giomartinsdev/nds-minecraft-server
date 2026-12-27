package dev.giomartins.minecraft.chestsimprovements;

import java.util.Base64;
import org.bukkit.inventory.ItemStack;

/** Opaque Base64 codec: one format for stored stacks and for pipe identity. */
public final class ItemCodec {

    private ItemCodec() {}

    /** Full stack (amount included) for upgraded chest storage. */
    public static String encodeStack(ItemStack stack) {
        if (stack == null || stack.getType().isAir()) {
            return null;
        }
        return Base64.getEncoder().encodeToString(stack.serializeAsBytes());
    }

    public static ItemStack decodeStack(String encoded) {
        if (encoded == null || encoded.isEmpty()) {
            return null;
        }
        try {
            return ItemStack.deserializeBytes(Base64.getDecoder().decode(encoded));
        } catch (RuntimeException e) {
            return null;
        }
    }

    /** Identity of one item (amount 1) plus the count, for pipe planning. */
    public static String encodeIdentity(ItemStack stack) {
        if (stack == null || stack.getType().isAir()) {
            return null;
        }
        ItemStack one = stack.clone();
        one.setAmount(1);
        return encodeStack(one);
    }

    public static ItemStack decodeWithCount(String identity, int count) {
        ItemStack stack = decodeStack(identity);
        if (stack != null) {
            stack.setAmount(Math.max(1, Math.min(stack.getMaxStackSize(), count)));
        }
        return stack;
    }
}
