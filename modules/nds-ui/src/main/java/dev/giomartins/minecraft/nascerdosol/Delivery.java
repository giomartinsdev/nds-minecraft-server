package dev.giomartins.minecraft.nascerdosol;

import org.bukkit.entity.Player;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.PlayerInventory;

/**
 * Puts an item from custody into a player's inventory — or reports that it does
 * not fit, which is the only step of a purchase the API cannot know about.
 *
 * <p>It exists as its own class because this is the one place where "the API is
 * the source of truth" stops being true: the database says the item is the
 * player's, and only Paper knows whether there is a slot for it. Every rule
 * here answers one question: is it safe to take the item out of custody yet?
 *
 * <p>Order of operations, and why it is this order:
 *
 * <ol>
 *   <li>{@link #fits} runs BEFORE anything is taken out. A player with a full
 *       inventory is refused with a sentence and no transaction happens — the
 *       cheapest possible failure.
 *   <li>{@link #deliver} then puts the stacks in. It re-checks the space it just
 *       measured, because an event between the two calls (another plugin, a
 *       hopper, a shift-click) could have filled it.
 *   <li>If delivery still fails halfway, the caller compensates: a purchase is
 *       refunded via {@code sale_id}, a removal is restored via
 *       {@code listing_id}. Nothing is ever left in limbo.
 * </ol>
 *
 * <p>This class never talks to the API. It answers "delivered / did not fit" and
 * the caller decides which compensation to call.
 */
final class Delivery {

    /** What happened when the item was handed over. */
    enum Outcome {
        /** Every unit is in the inventory. */
        DELIVERED,
        /** Not enough room: nothing was added, the caller must compensate. */
        NO_SPACE,
        /** The payload could not be read: nothing was added, compensate. */
        UNREADABLE
    }

    private Delivery() {}

    /**
     * How many units of {@code unit} fit right now.
     *
     * <p>Counting is not "free slots × 64": an existing partial stack of the
     * same item takes up to its max stack size, and that is space. A player with
     * 63 gunpowder fits 1 more unit in that slot, not 0.
     *
     * <p>Storage contents only — armor and off-hand are not where a purchased
     * item goes, and Paper's {@code getStorageContents} is exactly the 36 slots
     * a player can see in their inventory.
     */
    static int freeSpace(PlayerInventory inventory, ItemStack unit) {
        if (unit == null) {
            return 0;
        }
        int max = Math.max(1, unit.getMaxStackSize());
        int space = 0;
        for (ItemStack slot : inventory.getStorageContents()) {
            if (slot == null || slot.getType().isAir()) {
                space += max;
                continue;
            }
            if (slot.isSimilar(unit)) {
                space += Math.max(0, max - slot.getAmount());
            }
        }
        return space;
    }

    /** {@code true} when {@code amount} units of {@code unit} fit right now. */
    static boolean fits(Player player, ItemStack unit, int amount) {
        return amount > 0 && freeSpace(player.getInventory(), unit) >= amount;
    }

    /**
     * Puts {@code amount} copies of {@code unit} in the inventory.
     *
     * <p>Returns {@link Outcome#NO_SPACE} WITHOUT adding anything when the room
     * is not there: a half-delivered purchase is worse than a refused one,
     * because the refund would return an item the player already has. The space
     * is measured again here for that reason.
     *
     * <p>{@code addItem} drops what does not fit on the ground when called with
     * more than there is room for, which is why the size is checked first and the
     * leftover is checked after: a stack that vanished between the two calls
     * (another CLI, a plugin) still must not become a refund for an item the
     * player is holding.
     */
    static Outcome deliver(Player player, ItemStack unit, int amount) {
        if (unit == null) {
            return Outcome.UNREADABLE;
        }
        if (amount <= 0) {
            return Outcome.NO_SPACE;
        }
        if (!fits(player, unit, amount)) {
            return Outcome.NO_SPACE;
        }

        // Split into stacks of the item's max size. `addItem` takes an array
        // because one call is atomic enough for our purposes: everything that
        // does not fit comes back as `leftover`.
        int max = Math.max(1, unit.getMaxStackSize());
        int stacks = (amount + max - 1) / max;
        ItemStack[] toAdd = new ItemStack[stacks];
        int remaining = amount;
        for (int i = 0; i < stacks; i++) {
            int size = Math.min(max, remaining);
            toAdd[i] = unit.clone();
            toAdd[i].setAmount(size);
            remaining -= size;
        }

        var leftover = player.getInventory().addItem(toAdd);
        int added = amount - leftover.values().stream().mapToInt(ItemStack::getAmount).sum();
        if (leftover.isEmpty()) {
            return Outcome.DELIVERED;
        }

        // A leftover means the inventory changed between the space check and the
        // add (another plugin, a hopper). Part of the stack is in and part is
        // not; a partial delivery cannot be compensated without duplicating, so
        // the units that DID fit are taken back out and the player ends up
        // exactly as before.
        removeUnits(player.getInventory(), unit, added);
        return Outcome.NO_SPACE;
    }

    /**
     * Takes {@code amount} units of {@code unit} out of the inventory.
     *
     * <p>Only used to undo a partial {@link #deliver}. It removes from the same
     * storage slots the delivery used, newest last, and never touches armor.
     */
    private static void removeUnits(PlayerInventory inventory, ItemStack unit, int amount) {
        if (amount <= 0) {
            return;
        }
        int remaining = amount;
        ItemStack[] contents = inventory.getStorageContents();
        for (int slot = contents.length - 1; slot >= 0 && remaining > 0; slot--) {
            ItemStack stack = contents[slot];
            if (stack == null || !stack.isSimilar(unit)) {
                continue;
            }
            int take = Math.min(stack.getAmount(), remaining);
            int left = stack.getAmount() - take;
            if (left <= 0) {
                inventory.setItem(slot, null);
            } else {
                stack.setAmount(left);
                inventory.setItem(slot, stack);
            }
            remaining -= take;
        }
    }
}
