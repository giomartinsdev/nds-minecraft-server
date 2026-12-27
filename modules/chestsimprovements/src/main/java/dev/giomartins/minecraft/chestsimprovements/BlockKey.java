package dev.giomartins.minecraft.chestsimprovements;

import org.bukkit.Location;
import org.bukkit.World;
import org.bukkit.block.Block;

/** Stable coordinates key shared with the API. */
public record BlockKey(String world, int x, int y, int z) {

    public static BlockKey of(Block block) {
        return new BlockKey(block.getWorld().getName(), block.getX(), block.getY(), block.getZ());
    }

    public static BlockKey of(Location loc) {
        return new BlockKey(loc.getWorld().getName(), loc.getBlockX(), loc.getBlockY(), loc.getBlockZ());
    }

    public Location toLocation(World w) {
        return new Location(w, x, y, z);
    }

    @Override
    public String toString() {
        return world + ":" + x + ":" + y + ":" + z;
    }
}
