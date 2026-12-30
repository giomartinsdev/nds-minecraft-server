package dev.giomartins.minecraft.nascerdosol;

import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;

/**
 * The module service registry.
 *
 * <p>Modules register narrow contracts (interfaces declared here) on enable and
 * unregister them on disable. Consumers look a contract up lazily, so a missing
 * or disabled module degrades to "feature unavailable" instead of a classloading
 * failure or a load-order dependency between sibling modules.
 */
public final class NdsServices {

    private static final Map<Class<?>, Object> SERVICES = new ConcurrentHashMap<>();

    private NdsServices() { }

    public static <T> void register(Class<T> type, T service) {
        if (type == null || service == null) {
            return;
        }
        SERVICES.put(type, service);
    }

    public static <T> void unregister(Class<T> type, T service) {
        if (type == null) {
            return;
        }
        if (service == null) {
            SERVICES.remove(type);
        } else {
            SERVICES.remove(type, service);
        }
    }

    public static <T> T get(Class<T> type) {
        return type == null ? null : type.cast(SERVICES.get(type));
    }
}
