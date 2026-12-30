package dev.giomartins.minecraft.ndsdimensions;

import java.util.ArrayList;
import java.util.List;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.TextDecoration;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;
import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer;

/** Adventure formatting shared by the inventory, chat and action bar. */
final class Text {

    private static final LegacyComponentSerializer LEGACY =
            LegacyComponentSerializer.legacyAmpersand();

    private Text() {}

    static Component component(String legacy) {
        if (legacy == null || legacy.isEmpty()) {
            return Component.empty();
        }
        return LEGACY.deserialize(legacy);
    }

    static Component itemText(String legacy) {
        return component(legacy).decoration(TextDecoration.ITALIC, false);
    }

    static List<Component> itemLore(List<String> lines) {
        List<Component> out = new ArrayList<>(lines.size());
        for (String line : lines) {
            out.add(itemText(line));
        }
        return out;
    }

    static String plain(String legacy) {
        return PlainTextComponentSerializer.plainText().serialize(component(legacy));
    }
}
