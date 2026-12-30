package dev.giomartins.minecraft.professions;

import java.util.Base64;
import java.util.UUID;
import org.bukkit.Material;
import org.bukkit.inventory.ItemStack;

/**
 * One placed third-ability block and its small state.
 *
 * <p>The state is persisted as a tiny key=value text (API/Postgres online,
 * SQLite offline fallback) so a reload or a server restart never eats a stable's
 * wool or a trap's captures. Inventories are encoded with Paper's own item
 * serializer and Base64, so the same codec covers every slot and every item
 * component.
 */
final class AbilityBlock {

    record Key(UUID world, int x, int y, int z) {
    }

    final Key key;
    final String kind;
    final UUID owner;
    boolean enabled = true;
    boolean targetPlayers = false;
    int arrows;
    int captures;
    long lastCycle;
    ItemStack[] inventory;

    AbilityBlock(Key key, String kind, UUID owner) {
        this.key = key;
        this.kind = kind;
        this.owner = owner;
        int size = inventorySize(kind);
        if (size > 0) {
            this.inventory = new ItemStack[size];
        }
    }

    static int inventorySize(String kind) {
        return switch (kind) {
            case "diamond_stable", "hunt_altar" -> 27;
            case "diamond_nursery" -> 9;
            default -> 0;
        };
    }

    String encode() {
        StringBuilder out = new StringBuilder();
        out.append("enabled=").append(enabled ? 1 : 0).append('\n');
        out.append("targetPlayers=").append(targetPlayers ? 1 : 0).append('\n');
        out.append("arrows=").append(arrows).append('\n');
        out.append("captures=").append(captures).append('\n');
        out.append("lastCycle=").append(lastCycle).append('\n');
        if (inventory != null) {
            ItemStack[] flat = new ItemStack[inventory.length];
            for (int i = 0; i < inventory.length; i++) {
                flat[i] = inventory[i] == null ? new ItemStack(Material.AIR) : inventory[i];
            }
            out.append("inventory=")
                    .append(Base64.getEncoder().encodeToString(ItemStack.serializeItemsAsBytes(flat)))
                    .append('\n');
        }
        return out.toString();
    }

    static AbilityBlock decode(Key key, String kind, UUID owner, String data) {
        AbilityBlock block = new AbilityBlock(key, kind, owner);
        if (data == null || data.isBlank()) {
            return block;
        }
        for (String line : data.split("\\n")) {
            int eq = line.indexOf('=');
            if (eq <= 0) {
                continue;
            }
            String name = line.substring(0, eq);
            String value = line.substring(eq + 1);
            try {
                switch (name) {
                    case "enabled" -> block.enabled = "1".equals(value);
                    case "targetPlayers" -> block.targetPlayers = "1".equals(value);
                    case "arrows" -> block.arrows = Math.max(0, Math.min(64, Integer.parseInt(value)));
                    case "captures" -> block.captures = Math.max(0, Math.min(3, Integer.parseInt(value)));
                    case "lastCycle" -> block.lastCycle = Long.parseLong(value);
                    case "inventory" -> {
                        if (block.inventory != null) {
                            ItemStack[] items = ItemStack.deserializeItemsFromBytes(
                                    Base64.getDecoder().decode(value));
                            for (int i = 0; i < block.inventory.length && i < items.length; i++) {
                                ItemStack item = items[i];
                                block.inventory[i] = item == null || item.getType().isAir()
                                        ? null : item;
                            }
                        }
                    }
                    default -> {
                    }
                }
            } catch (RuntimeException ignored) {
                // A corrupt line loses only that field; the block still loads.
            }
        }
        return block;
    }

    /** First empty-like slot, or -1 when the storage is full. */
    int firstFreeSlot() {
        if (inventory == null) {
            return -1;
        }
        for (int i = 0; i < inventory.length; i++) {
            if (inventory[i] == null || inventory[i].getType().isAir()) {
                return i;
            }
        }
        return -1;
    }

    /** Inserts as much of {@code stack} as fits; returns what did not fit. */
    ItemStack addItem(ItemStack stack) {
        if (stack == null || stack.getType().isAir()) {
            return null;
        }
        if (inventory == null) {
            return stack;
        }
        ItemStack rest = stack.clone();
        // Merge into matching stacks first.
        for (int i = 0; i < inventory.length && rest.getAmount() > 0; i++) {
            ItemStack slot = inventory[i];
            if (slot != null && slot.isSimilar(rest)
                    && slot.getAmount() < slot.getMaxStackSize()) {
                int move = Math.min(rest.getAmount(), slot.getMaxStackSize() - slot.getAmount());
                slot.setAmount(slot.getAmount() + move);
                rest.setAmount(rest.getAmount() - move);
            }
        }
        for (int i = 0; i < inventory.length && rest.getAmount() > 0; i++) {
            if (firstFreeSlot() < 0) {
                break;
            }
            if (inventory[i] == null || inventory[i].getType().isAir()) {
                int move = Math.min(rest.getAmount(), rest.getMaxStackSize());
                ItemStack one = rest.clone();
                one.setAmount(move);
                inventory[i] = one;
                rest.setAmount(rest.getAmount() - move);
            }
        }
        return rest.getAmount() <= 0 ? null : rest;
    }

    /** Removes up to {@code amount} of {@code material}; returns how many went. */
    int takeMaterial(Material material, int amount) {
        if (inventory == null || amount <= 0) {
            return 0;
        }
        int taken = 0;
        for (int i = 0; i < inventory.length && taken < amount; i++) {
            ItemStack slot = inventory[i];
            if (slot == null || slot.getType() != material) {
                continue;
            }
            int move = Math.min(amount - taken, slot.getAmount());
            slot.setAmount(slot.getAmount() - move);
            taken += move;
            if (slot.getAmount() <= 0) {
                inventory[i] = null;
            }
        }
        return taken;
    }

    int countMaterial(Material material) {
        if (inventory == null) {
            return 0;
        }
        int count = 0;
        for (ItemStack slot : inventory) {
            if (slot != null && slot.getType() == material) {
                count += slot.getAmount();
            }
        }
        return count;
    }
}
