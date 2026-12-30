package dev.giomartins.minecraft.nascerdosol;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import org.bukkit.configuration.file.FileConfiguration;

/**
 * An example pet (FreeMinecraftModels species) displayed next to an NPC.
 *
 * <p>It is only a showcase: the plugin grants no ownership and creates no PetRecord. FMM creates the
 * model as a static prop, which persists by itself in the chunk and is restored on
 * load; the species and position identify the prop so it is not duplicated on
 * reload.
 *
 * @param species species id in the FMM catalog (e.g. capivara)
 * @param world world of the example
 * @param x X coordinate
 * @param y Y coordinate
 * @param z Z coordinate
 */
public record PetExampleConfig(String species, String world, double x, double y, double z) {

    public static List<PetExampleConfig> load(FileConfiguration config, String path) {
        List<PetExampleConfig> out = new ArrayList<>();
        if (!config.getBoolean(path + ".enabled", false)) {
            return out;
        }
        String world = trim(config.getString(path + ".world", "world"));
        for (Map<?, ?> row : config.getMapList(path + ".entities")) {
            String species = trim(row.get("species") == null ? "" : String.valueOf(row.get("species")));
            if (species.isEmpty()) {
                continue;
            }
            out.add(new PetExampleConfig(
                    species,
                    world,
                    number(row.get("x"), 0.0),
                    number(row.get("y"), 64.0),
                    number(row.get("z"), 0.0)));
        }
        return out;
    }

    private static String trim(String value) {
        return value == null ? "" : value.trim();
    }

    private static double number(Object value, double fallback) {
        if (value instanceof Number number) {
            return number.doubleValue();
        }
        if (value != null) {
            try {
                return Double.parseDouble(String.valueOf(value).trim());
            } catch (NumberFormatException ignored) {
                // falls back to the default, like a missing config
            }
        }
        return fallback;
    }
}
