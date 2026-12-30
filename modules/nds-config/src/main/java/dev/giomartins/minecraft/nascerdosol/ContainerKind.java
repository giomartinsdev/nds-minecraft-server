package dev.giomartins.minecraft.nascerdosol;

import java.util.Locale;

/**
 * The native containers the storage layer knows how to open and save.
 *
 * <p>Lives in the shared contract module so the HTTP client can build the route
 * without depending on the storage module, and the UI can map a screen id to a
 * container kind.
 */
public enum ContainerKind {
    /** The virtual chest: {@code /v1/storage}. */
    STORAGE("/v1/storage", "/v1/storage/sync", "&d&lBaú virtual", "", "baú", "refresh_chest"),
    /** The selling bench: {@code /v1/shelf}. */
    SHELF("/v1/shelf", "/v1/shelf/sync", "&6&lPrateleira de venda", "-shelf", "prateleira", "refresh_shelf");

    public final String getPath;
    public final String syncPath;
    public final String title;
    /** Journal file suffix. Storage keeps the original name (old journals). */
    public final String journalSuffix;
    /** The word the messages use. */
    public final String label;
    /** The player command that un-sticks this container. */
    public final String refreshCommand;

    ContainerKind(String getPath, String syncPath, String title, String journalSuffix, String label,
                  String refreshCommand) {
        this.getPath = getPath;
        this.syncPath = syncPath;
        this.title = title;
        this.journalSuffix = journalSuffix;
        this.label = label;
        this.refreshCommand = refreshCommand;
    }

    /** Parses the admin's word for a container; null when it is not one. */
    public static ContainerKind kindOf(String raw) {
        String value = raw == null ? "" : raw.trim().toLowerCase(Locale.ROOT);
        return switch (value) {
            case "", "bau", "baú", "storage" -> STORAGE;
            case "prateleira", "shelf" -> SHELF;
            default -> null;
        };
    }
}
