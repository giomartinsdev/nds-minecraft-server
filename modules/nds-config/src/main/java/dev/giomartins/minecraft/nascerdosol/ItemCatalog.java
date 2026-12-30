package dev.giomartins.minecraft.nascerdosol;

import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import org.bukkit.Material;

/**
 * The item catalog sent with Orders clicks.
 *
 * <p>Why this lives in the plugin and not in the API: whether a Material is an
 * item, and what it is called, only exists inside Paper and changes with the
 * game version. A static copy in the API would age with every upgrade. The list
 * is built once and cached; it is sent only on {@code shop_order*} clicks, where
 * the Orders name search needs it.
 */
public final class ItemCatalog {

    private static final List<Dto.Material> ITEMS = build();

    private ItemCatalog() {}

    public static List<Dto.Material> items() {
        return ITEMS;
    }

    private static List<Dto.Material> build() {
        List<Dto.Material> out = new ArrayList<>();
        for (Material material : Material.values()) {
            if (material.isLegacy() || material.isAir() || !material.isItem()) {
                continue;
            }
            String id = material.name();
            out.add(new Dto.Material(id, displayName(id)));
        }
        return List.copyOf(out);
    }

    private static String displayName(String id) {
        String[] words = id.toLowerCase(Locale.ROOT).split("_");
        StringBuilder name = new StringBuilder();
        for (String word : words) {
            if (word.isEmpty()) {
                continue;
            }
            if (name.length() > 0) {
                name.append(' ');
            }
            name.append(Character.toUpperCase(word.charAt(0))).append(word.substring(1));
        }
        return name.length() == 0 ? id : name.toString();
    }
}
