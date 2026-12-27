package dev.giomartins.minecraft.nascerdosol;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import org.bukkit.configuration.file.FileConfiguration;

/**
 * Um pet de exemplo (espécie do FreeMinecraftModels) exibido ao lado de um NPC.
 *
 * <p>É só vitrine: o plugin não dá posse nem cria PetRecord. O FMM cria o
 * modelo como prop estático, que persiste sozinho no chunk e é restaurado ao
 * carregar; a espécie e a posição identificam o prop para não duplicar no
 * reload.
 *
 * @param species id da espécie no catálogo do FMM (ex.: capivara)
 * @param world mundo do exemplar
 * @param x coordenada X
 * @param y coordenada Y
 * @param z coordenada Z
 */
record PetExampleConfig(String species, String world, double x, double y, double z) {

    static List<PetExampleConfig> load(FileConfiguration config, String path) {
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
                // cai no default, como um config ausente
            }
        }
        return fallback;
    }
}
