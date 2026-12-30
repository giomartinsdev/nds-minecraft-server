package dev.giomartins.minecraft.professions;

import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryHolder;

/** The inventory holder behind every third-ability menu. */
final class AbilityMenu implements InventoryHolder {

    enum Type {
        EXTRACTION, MIX, PLATING, TOOL_BENCH, FORGE, TOWER, STORAGE, GREENHOUSE
    }

    final Type type;
    final AbilityBlock block;
    final Inventory inventory;

    AbilityMenu(Type type, AbilityBlock block, String title, int size) {
        this.type = type;
        this.block = block;
        this.inventory = Bukkit.createInventory(this, size, Component.text(title));
    }

    @Override
    public Inventory getInventory() {
        return inventory;
    }
}
