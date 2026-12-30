package dev.giomartins.minecraft.nascerdosol;

import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.bukkit.Bukkit;
import org.bukkit.entity.Player;
import org.bukkit.plugin.Plugin;

/**
 * Bridge to {@code NDSHearts}: reads the hearts portrait, applies ownership lines
 * and runs the admin verbs.
 *
 * <p>## Why the hearts interface lives HERE
 *
 * <p>NDSHearts is a mechanism, not an entry point: it has no command at all.
 * The collection is drawn by the API, inside the menu plugin; this jar only sends
 * the catalog, ownership and the online roster — the same arrangement as professions.
 *
 * <p>"Giving a heart" is an admin action and lives in {@code /ndsa}, which is the other
 * side of this same jar. NDSHearts keeps the cycle (use, collect, die) and no command.
 *
 * <p>## Why reflection and not the {@code HeartsApi} type
 *
 * <p>Two jars, two classloaders: the {@code HeartsApi} that NDSHearts registers is
 * a DIFFERENT class from the one this jar would see. The contract is the method name
 * ({@code hearts() -> heartsPortrait(Player) / heartsApply(Player, String)}), and
 * each call crosses only JDK and server types. Without the jar, the screen says
 * "unavailable" instead of breaking the menu.
 */
final class HeartsBridge {

    /** The collection screen. Clicking the door opens this API screen. */
    static final String SCREEN = "hearts";

    private final Plugin plugin;
    /** Resolved once, then trusted: a plugin does not appear mid-session. */
    private Plugin source;
    /** Has the first failure warning already been emitted? One click does not become 100 lines. */
    private volatile boolean warned;
    /** Has the first failure cause already had a stack trace? */
    private volatile boolean traced;
    /** Has success already been logged once? That is how we prove the portrait goes out. */
    private volatile boolean logged;

    HeartsBridge(Plugin plugin) {
        this.plugin = plugin;
    }

    /**
     * The hearts portrait that API screens draw.
     *
     * <p>It only travels in screens that can show a heart: the collection, the
     * donation screen, the admin panel and the two v2 hubs (from which the collection opens).
     * The catalog has 30 hearts with lore and effects — sending it on every click of the
     * server would cost 20 KB for a poll vote.
     *
     * @return {@code null} when the screen does not use hearts or the jar is not there
     */
    Map<String, Object> payload(Player viewer, String screen) {
        if (!relevant(screen)) {
            return null;
        }
        Object api = api();
        if (api == null) {
            warnOnce("hearts bridge: o jar NDSHearts não respondeu; a coleção abre sem catálogo");
            return null;
        }
        try {
            Method method = api.getClass().getMethod("heartsPortrait", Player.class);
            Object value = method.invoke(api, viewer);
            if (!(value instanceof Map<?, ?> map)) {
                warnOnce("hearts bridge: heartsPortrait devolveu " + value);
                return null;
            }
            if (!logged) {
                logged = true;
                Object catalog = map.get("catalog");
                int count = catalog instanceof java.util.Collection<?> c ? c.size() : -1;
                plugin.getLogger().info("hearts bridge: catálogo com " + count + " corações");
            }
            return copy(map);
        } catch (ReflectiveOperationException | RuntimeException e) {
            // `InvocationTargetException` hides the cause: without unwrapping, the log
            // only says "failed" and the real NDSHearts exception stays invisible.
            Throwable cause = e instanceof java.lang.reflect.InvocationTargetException ite
                    && ite.getCause() != null ? ite.getCause() : e;
            warnOnce("hearts bridge: heartsPortrait falhou: " + cause);
            if (!traced) {
                traced = true;
                cause.printStackTrace();
            }
            return null;
        }
    }

    /** One warning per session: one click cannot become 100 lines of log. */
    private void warnOnce(String message) {
        if (warned) {
            return;
        }
        warned = true;
        plugin.getLogger().warning(message);
    }

    /**
     * Applies a {@code hearts ...} line decided by the API.
     *
     * @param args the text after {@code hearts} ("doar zumbi Alex",
     *             "admin dar Alex zumbi")
     * @return the messages for the player; empty when the jar does not answer
     */
    List<String> apply(Player actor, String args) {
        Object api = api();
        if (api == null) {
            return List.of();
        }
        try {
            Method method = api.getClass()
                    .getMethod("heartsApply", Player.class, String.class);
            Object value = method.invoke(api, actor, args);
            return lines(value);
        } catch (ReflectiveOperationException | RuntimeException e) {
            plugin.getLogger().warning("hearts bridge: heartsApply falhou: " + e);
            return List.of();
        }
    }

    /**
     * Sells OWNERSHIP of a heart by applying the {@code hearts vender} line.
     *
     * <p>Unlike {@link #apply}, the return is BOOLEAN: the API has already charged the
     * buyer, so a refusal here must become a refund of {@code sale_id}.
     * The reflection contract is {@code sellHeart(Player, String, String)} on the
     * {@code HeartsApi} of the other jar.
     *
     * @return {@code false} when the jar refused or did not answer
     */
    boolean sell(Player buyer, String kind, String sellerUUID) {
        Object api = api();
        if (api == null) {
            return false;
        }
        try {
            Method method = api.getClass()
                    .getMethod("sellHeart", Player.class, String.class, String.class);
            Object result = method.invoke(api, buyer, kind, sellerUUID);
            return result instanceof Boolean ok && ok;
        } catch (ReflectiveOperationException | RuntimeException e) {
            plugin.getLogger().warning("hearts bridge: sellHeart falhou: " + e);
            return false;
        }
    }

    /** A screen that can draw (or open) a heart. */
    static boolean relevant(String screen) {
        if (screen == null) {
            return false;
        }
        String base = screen.contains(":")
                ? screen.substring(0, screen.indexOf(':'))
                : screen;
        return base.equals(SCREEN)
                || base.equals("hearts_admin")
                // The "who owns each heart" catalog paginates in ids
                // `hearts_catalog:<n>`: without the portrait the page 2 click
                // would arrive without a catalog and the screen would say "unavailable".
                || base.equals("hearts_catalog")
                || base.startsWith("hearts_transfer")
                // The heart price keypad reads the catalog, ownership and the
                // portrait trade counter: without it the screen would open empty.
                || base.equals("hearts_price")
                // Pix uses the SAME online roster: without the portrait the list of
                // recipients (and the next page) would come empty. The Pix door
                // lives in NDSCoin, so clicking FROM INSIDE it also
                // needs to carry the portrait — it is what opens the screen.
                || base.equals("pix")
                || base.equals("ndscoin")
                || base.equals("nds")
                || base.equals("ndsa")
                // The old hub still exists in the seed and has the door
                // `admin.hearts`; without the portrait it would open an empty grid.
                || base.equals("admin");
    }

    private static Map<String, Object> copy(Map<?, ?> map) {
        Map<String, Object> out = new LinkedHashMap<>();
        for (Map.Entry<?, ?> entry : map.entrySet()) {
            out.put(String.valueOf(entry.getKey()), entry.getValue());
        }
        return out;
    }

    private static List<String> lines(Object value) {
        if (!(value instanceof List<?> raw)) {
            return List.of();
        }
        List<String> out = new ArrayList<>(raw.size());
        for (Object line : raw) {
            if (line != null) {
                out.add(String.valueOf(line));
            }
        }
        return out;
    }

    /**
     * Gives the player a heart item — the admin verb of {@code /ndsa}.
     *
     * @return {@code false} if the jar is missing or the kind does not exist
     */
    boolean give(Player player, String kind) {
        Object api = api();
        if (api == null) {
            return false;
        }
        try {
            Method method = api.getClass()
                    .getMethod("giveHeart", Player.class, String.class);
            Object result = method.invoke(api, player, kind);
            return !(result instanceof Boolean ok) || ok;
        } catch (ReflectiveOperationException | RuntimeException e) {
            plugin.getLogger().warning("hearts bridge: giveHeart falhou: " + e);
            return false;
        }
    }

    /**
     * Removes one heart from the player — the "take" action of the admin tab.
     *
     * @return {@code false} if the jar is missing, the kind does not exist or is not
     *         the player's
     */
    boolean take(Player player, String kind) {
        Object api = api();
        if (api == null) {
            return false;
        }
        try {
            Method method = api.getClass()
                    .getMethod("takeHeart", Player.class, String.class);
            Object result = method.invoke(api, player, kind);
            return result instanceof Boolean ok && ok;
        } catch (ReflectiveOperationException | RuntimeException e) {
            plugin.getLogger().warning("hearts bridge: takeHeart falhou: " + e);
            return false;
        }
    }

    /**
     * Removes ALL hearts from the player.
     *
     * @return how many were removed; {@code -1} if the jar is missing
     */
    int takeAll(Player player) {
        Object api = api();
        if (api == null) {
            return -1;
        }
        try {
            Method method = api.getClass().getMethod("takeAllHearts", Player.class);
            Object result = method.invoke(api, player);
            return result instanceof Integer count ? count : 0;
        } catch (ReflectiveOperationException | RuntimeException e) {
            plugin.getLogger().warning("hearts bridge: takeAllHearts falhou: " + e);
            return -1;
        }
    }

    /**
     * Re-reads the NDSHearts {@code config.yml} without restarting the server.
     *
     * <p>Reflection like the rest of the bridge: the method lives in {@link
     * dev.giomartins.minecraft.ndshearts.HeartsApi} of the other jar, and the contract is
     * the name {@code reloadFromDisk()}. An old jar without the method returns
     * {@code false} instead of breaking the command.
     *
     * @return {@code true} if the jar answered and reloaded
     */
    boolean reload() {
        Object api = api();
        if (api == null) {
            return false;
        }
        try {
            api.getClass().getMethod("reloadFromDisk").invoke(api);
            return true;
        } catch (ReflectiveOperationException | RuntimeException e) {
            plugin.getLogger().warning("hearts bridge: reloadFromDisk falhou: " + e);
            return false;
        }
    }

    /** The NDSHearts jar, or {@code null} when it is not installed. */
    boolean available() {
        return api() != null;
    }
    /**
     * The {@code HeartsApi} object of NDSHearts — the instance of that classloader.
     *
     * <p>We do not keep the object: a reload of NDSHearts replaces the instance, and a
     * pinned field would keep talking to the dead plugin. The cost of resolving it
     * again is two {@code getMethod} calls on an already loaded object.
     */
    private Object api() {
        Plugin jar = source();
        if (jar == null) {
            return null;
        }
        try {
            Method hearts = jar.getClass().getMethod("hearts");
            return hearts.invoke(jar);
        } catch (ReflectiveOperationException | RuntimeException e) {
            warnOnce("hearts bridge: hearts() indisponível: " + e);
            return null;
        }
    }

    private Plugin source() {
        Plugin cached = source;
        if (cached != null && cached.isEnabled()) {
            return cached;
        }
        source = null;
        Plugin found = Bukkit.getPluginManager().getPlugin("NDSHearts");
        if (found == null || !found.isEnabled()) {
            return null;
        }
        source = found;
        return found;
    }
}
