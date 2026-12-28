package dev.giomartins.minecraft.ndsdimensions;

import java.io.File;
import java.io.IOException;
import java.util.ArrayList;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import java.util.UUID;
import java.util.logging.Level;
import org.bukkit.configuration.file.YamlConfiguration;
import org.bukkit.plugin.java.JavaPlugin;

/**
 * Durable local "send to spawn on next login" set.
 *
 * <p>The API's {@code return_on_join} flag is the normal path. This file is the
 * guard for the one case where the API may be unreachable: shutdown or a
 * disconnect while the server/API is going down. A player is sent home by
 * either source and the local entry is removed as soon as it is consumed.
 */
final class PendingReturns {

    private final JavaPlugin plugin;
    private final File file;
    private final Set<UUID> pending = new LinkedHashSet<>();

    PendingReturns(JavaPlugin plugin) {
        this.plugin = plugin;
        this.file = new File(plugin.getDataFolder(), "pending_returns.yml");
        load();
    }

    synchronized void add(UUID uuid) {
        if (uuid != null && pending.add(uuid)) {
            save();
        }
    }

    synchronized boolean remove(UUID uuid) {
        boolean had = uuid != null && pending.remove(uuid);
        if (had) {
            save();
        }
        return had;
    }

    synchronized boolean contains(UUID uuid) {
        return uuid != null && pending.contains(uuid);
    }

    private void load() {
        if (!file.isFile()) {
            return;
        }
        YamlConfiguration yaml = YamlConfiguration.loadConfiguration(file);
        List<String> values = yaml.getStringList("pending");
        for (String raw : values) {
            try {
                pending.add(UUID.fromString(raw));
            } catch (IllegalArgumentException ignored) {
                // A corrupted entry is ignored; the API marker still has a chance.
            }
        }
    }

    private void save() {
        try {
            if (!plugin.getDataFolder().exists() && !plugin.getDataFolder().mkdirs()) {
                plugin.getLogger().warning("dimensions: could not create plugin data folder");
                return;
            }
            YamlConfiguration yaml = new YamlConfiguration();
            List<String> values = new ArrayList<>(pending.size());
            for (UUID uuid : pending) {
                values.add(uuid.toString());
            }
            yaml.set("pending", values);
            yaml.save(file);
        } catch (IOException e) {
            plugin.getLogger().log(Level.WARNING, "dimensions: could not save pending_returns.yml", e);
        }
    }
}
