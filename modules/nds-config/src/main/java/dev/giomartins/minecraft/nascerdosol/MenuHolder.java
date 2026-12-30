package dev.giomartins.minecraft.nascerdosol;

import java.util.HashMap;
import java.util.Map;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryHolder;

/**
 * The "who am I" of every open inventory: which API screen it represents and
 * which key lives in each slot.
 *
 * <p>It exists because the slot moves: the candidate list is reordered on every
 * poll, so slot 11 may be option B now and option C later. The plugin keeps the map that
 * came with the render and returns the key of the clicked slot — the key is
 * stable, the slot is not.
 *
 * <p>It implements {@link InventoryHolder} without owning an inventory: that is
 * the hook Bukkit gives for hanging state on an inventory, and it is how the
 * listener tells "our menu" from "the player's chest".
 */
public final class MenuHolder implements InventoryHolder {

    private final String screen;
    private final Map<Integer, String> keyBySlot;
    private Inventory inventory;

    public MenuHolder(String screen, Map<Integer, String> keyBySlot) {
        this.screen = screen;
        this.keyBySlot = Map.copyOf(keyBySlot);
    }

    /** Builds the holder from a render, before the inventory exists. */
    public static MenuHolder from(Dto.Render render) {
        return new MenuHolder(render.screen(), keys(render));
    }

    /** Slot to key of a rendered menu. Empty keys are dropped: they identify nothing. */
    public static Map<Integer, String> keys(Dto.Render render) {
        Map<Integer, String> out = new HashMap<>();
        if (render.items() == null) {
            return out;
        }
        for (Dto.Item item : render.items()) {
            if (item.key() != null && !item.key().isBlank()) {
                out.put(item.slot(), item.key());
            }
        }
        return out;
    }

    /** Bukkit requires the holder to return its own inventory. */
    public void attach(Inventory inventory) {
        this.inventory = inventory;
    }

    @Override
    public Inventory getInventory() {
        return inventory;
    }

    public String screen() {
        return screen;
    }

    /** Key of the slot, or {@code null} when the slot has no clickable item. */
    public String keyAt(int slot) {
        return keyBySlot.get(slot);
    }

    /** Recognizes one of our inventories. {@code null} for a chest, a shop, etc. */
    public static MenuHolder of(Inventory inventory) {
        if (inventory == null) {
            return null;
        }
        return inventory.getHolder() instanceof MenuHolder holder ? holder : null;
    }
}
