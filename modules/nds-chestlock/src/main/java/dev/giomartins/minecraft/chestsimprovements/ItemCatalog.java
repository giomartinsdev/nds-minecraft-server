package dev.giomartins.minecraft.chestsimprovements;

import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;

/** Shared chat/GUI text formatting. */
public final class ItemCatalog {

    private static final LegacyComponentSerializer LEGACY =
            LegacyComponentSerializer.legacyAmpersand();

    private ItemCatalog() {}

    public static Component text(String input) {
        return LEGACY.deserialize(input == null ? "" : input);
    }
}
