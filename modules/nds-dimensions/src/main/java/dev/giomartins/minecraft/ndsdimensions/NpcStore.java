package dev.giomartins.minecraft.ndsdimensions;

import java.io.File;
import java.io.IOException;
import java.util.logging.Level;
import org.bukkit.configuration.file.YamlConfiguration;
import org.bukkit.plugin.java.JavaPlugin;

/** Local override for the NPC position, written by {@code /ndsa dimensoes setnpc}. */
final class NpcStore {

    private final JavaPlugin plugin;
    private final File file;

    NpcStore(JavaPlugin plugin) {
        this.plugin = plugin;
        this.file = new File(plugin.getDataFolder(), "npc.yml");
    }

    DimensionSettings.Npc load(DimensionSettings.Npc fallback) {
        if (!file.isFile()) {
            return fallback;
        }
        YamlConfiguration yaml = YamlConfiguration.loadConfiguration(file);
        String world = yaml.getString("world");
        if (world == null || world.isBlank()) {
            return fallback;
        }
        return new DimensionSettings.Npc(
                world.trim(),
                yaml.getDouble("x", fallback.x()),
                yaml.getDouble("y", fallback.y()),
                yaml.getDouble("z", fallback.z()),
                (float) yaml.getDouble("yaw", fallback.yaw()),
                (float) yaml.getDouble("pitch", fallback.pitch()),
                yaml.getString("name", fallback.name()));
    }

    void save(DimensionSettings.Npc npc) {
        try {
            if (!plugin.getDataFolder().exists() && !plugin.getDataFolder().mkdirs()) {
                plugin.getLogger().warning("dimensions: could not create plugin data folder");
                return;
            }
            YamlConfiguration yaml = new YamlConfiguration();
            yaml.set("world", npc.world());
            yaml.set("x", npc.x());
            yaml.set("y", npc.y());
            yaml.set("z", npc.z());
            yaml.set("yaw", npc.yaw());
            yaml.set("pitch", npc.pitch());
            yaml.set("name", npc.name());
            yaml.save(file);
        } catch (IOException e) {
            plugin.getLogger().log(Level.WARNING, "dimensions: could not save npc.yml", e);
        }
    }
}
