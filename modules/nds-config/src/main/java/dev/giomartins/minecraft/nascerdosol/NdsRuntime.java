package dev.giomartins.minecraft.nascerdosol;

import java.nio.file.Path;
import java.util.List;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.function.Consumer;
import org.bukkit.plugin.Plugin;

/**
 * Shared runtime owned by {@code nds-config}: the API credentials, the HTTP
 * client and the effective configuration snapshot.
 *
 * <p>Every module plugin reads this singleton instead of parsing {@code config.yml}
 * itself. Reloads replace the immutable snapshot and notify registered listeners,
 * so modules never observe a half-applied configuration.
 */
public final class NdsRuntime {

    private static volatile Plugin configPlugin;
    private static volatile PluginSettings settings = PluginSettings.loadDefaults();
    private static volatile ApiClient api;
    private static volatile Path serverRoot;
    private static volatile Runnable reloadAction = () -> { };
    private static final List<Consumer<PluginSettings>> RELOAD_LISTENERS = new CopyOnWriteArrayList<>();

    private NdsRuntime() { }

    static void init(Plugin plugin, PluginSettings loaded, ApiClient client) {
        configPlugin = plugin;
        settings = loaded;
        api = client;
        serverRoot = plugin.getServer().getWorldContainer().toPath();
    }

    /** The plugin that owns the shared configuration and transport. */
    public static Plugin configPlugin() {
        return configPlugin;
    }

    /** The current effective configuration snapshot. Never null. */
    public static PluginSettings settings() {
        return settings;
    }

    /** The shared HTTP client; null only before {@code nds-config} enables. */
    public static ApiClient api() {
        return api;
    }

    /** Whether the API URL/key are configured and usable. */
    public static boolean hasApi() {
        return api != null && settings != null && settings.hasApi();
    }

    /** The server root directory captured on the main thread at enable. */
    public static Path serverRoot() {
        return serverRoot;
    }

    /**
     * The legacy {@code plugins/NascerDoSol} directory. Kept as the data path
     * for files that predate the module split (playtime and storage journals),
     * so a deploy finds existing player state instead of starting empty.
     */
    public static Path legacyDataFolder() {
        Plugin plugin = configPlugin;
        if (plugin == null) {
            return Path.of("plugins", "NascerDoSol");
        }
        return plugin.getDataFolder().toPath().getParent().resolve("NascerDoSol");
    }

    static void setSettings(PluginSettings updated) {
        settings = updated;
    }

    static void setReloadAction(Runnable action) {
        reloadAction = action == null ? () -> { } : action;
    }

    /** Asks the config owner to re-read {@code config.yml} and notify listeners. */
    public static void reload() {
        reloadAction.run();
    }

    /** Registers a callback invoked on every config reload/domain override update. */
    public static void onReload(Consumer<PluginSettings> listener) {
        if (listener != null) {
            RELOAD_LISTENERS.add(listener);
        }
    }

    static void notifyReload(PluginSettings updated) {
        for (Consumer<PluginSettings> listener : RELOAD_LISTENERS) {
            try {
                listener.accept(updated);
            } catch (RuntimeException ignored) {
                // One module failing to adapt must not stop the others.
            }
        }
    }
}
