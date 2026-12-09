package dev.giomartins.minecraft.nascerdosol;

import java.lang.reflect.Method;
import java.util.UUID;
import org.bukkit.Bukkit;
import org.bukkit.entity.Player;
import org.bukkit.plugin.Plugin;

/**
 * Answers one question — is this player on Bedrock? — and builds the form
 * surface for them.
 *
 * <p>Every Floodgate call here is reflective and cached. The Cumulus classes
 * live in Floodgate's jar; loading {@code BedrockPortal} eagerly would make a
 * server without Floodgate fail at class-load time, before it could even log
 * why. {@code Class.forName} behind a plugin check is the boundary.
 */
final class PortalSurfaces {

    /** Resolved once: the {@code FloodgateApi} instance, or null when absent. */
    private static volatile boolean floodgateResolved;
    private static volatile Object floodgateInstance;
    private static volatile Method floodgateIsBedrock;

    private PortalSurfaces() {}

    /**
     * Whether Floodgate says this player connected through Bedrock.
     *
     * <p>The Java surface is the resource-pack chest and the Bedrock surface is
     * the native form, so this decides which one a player gets. A server without
     * Floodgate (or a failure to ask) is Java.
     */
    static boolean isBedrock(Player player) {
        if (!resolveFloodgate()) {
            return false;
        }
        try {
            return Boolean.TRUE.equals(floodgateIsBedrock.invoke(floodgateInstance, player.getUniqueId()));
        } catch (Throwable failed) {
            return false;
        }
    }

    /**
     * The Bedrock form, or null when Floodgate's Cumulus is not reachable.
     *
     * <p>Call only for a player {@link #isBedrock(Player)} said yes to. A null
     * answer is not fatal: the caller falls back to the chest, so the menu opens
     * even on a Floodgate build this plugin does not understand.
     */
    static PortalSurface forBedrock(Plugin plugin) {
        if (!resolveFloodgate()) {
            return null;
        }
        try {
            return (PortalSurface) Class.forName(
                            "dev.giomartins.minecraft.nascerdosol.BedrockPortal")
                    .getDeclaredConstructor(Plugin.class)
                    .newInstance(plugin);
        } catch (Throwable failed) {
            plugin.getLogger().warning("Bedrock form unavailable, using the chest: " + failed);
            return null;
        }
    }

    private static boolean resolveFloodgate() {
        if (floodgateResolved) {
            return floodgateInstance != null;
        }
        synchronized (PortalSurfaces.class) {
            if (!floodgateResolved) {
                try {
                    if (Bukkit.getPluginManager().getPlugin("floodgate") == null) {
                        throw new ClassNotFoundException("floodgate not installed");
                    }
                    Class<?> api = Class.forName("org.geysermc.floodgate.api.FloodgateApi");
                    floodgateInstance = api.getMethod("getInstance").invoke(null);
                    floodgateIsBedrock = api.getMethod("isFloodgatePlayer", UUID.class);
                } catch (Throwable absent) {
                    floodgateInstance = null;
                    floodgateIsBedrock = null;
                }
                floodgateResolved = true;
            }
            return floodgateInstance != null;
        }
    }
}
