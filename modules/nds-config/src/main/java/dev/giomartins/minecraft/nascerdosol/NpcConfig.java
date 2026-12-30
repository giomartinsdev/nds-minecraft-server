package dev.giomartins.minecraft.nascerdosol;

import org.bukkit.configuration.file.FileConfiguration;

/**
 * One villager NPC that opens a menu screen on right-click.
 *
 * @param id short name used in logs
 * @param tag persistent marker suffix; changing it spawns a new villager
 * @param screen screen id opened by the villager
 * @param enabled whether the villager should exist
 * @param world world of the villager
 * @param x villager X
 * @param y villager Y
 * @param z villager Z
 * @param yaw villager yaw
 * @param pitch villager pitch
 * @param name display name of the villager
 */
public record NpcConfig(
        String id,
        String tag,
        String screen,
        boolean enabled,
        String world,
        double x,
        double y,
        double z,
        float yaw,
        float pitch,
        String name) {

    public static NpcConfig load(FileConfiguration config, String path, String id, String tag,
                          String screen, String defaultName) {
        return new NpcConfig(
                id,
                tag,
                screen,
                config.getBoolean(path + ".enabled", false),
                trim(config.getString(path + ".world", "world")),
                config.getDouble(path + ".x", 0.0),
                config.getDouble(path + ".y", 64.0),
                config.getDouble(path + ".z", 0.0),
                (float) config.getDouble(path + ".yaw", 0.0),
                (float) config.getDouble(path + ".pitch", 0.0),
                config.getString(path + ".name", defaultName));
    }

    private static String trim(String value) {
        return value == null ? "" : value.trim();
    }
}
