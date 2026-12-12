package dev.giomartins.minecraft.nascerdosol;

import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.bukkit.Bukkit;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Player;
import org.bukkit.plugin.Plugin;

/**
 * Reads the profession portrait from the {@code NDSProfessions} jar.
 *
 * <p>## Why reflection and not an interface
 *
 * <p>Two plugin jars live in two classloaders. Handing this jar the
 * {@code ProfessionService} type would give the SAME source class two different
 * {@code Class} objects, and the cast would fail at runtime — the classic pitfall
 * of a "shared" plugin API. So the contract here is the WIRE: the other jar's
 * read methods return {@code Map}/{@code List} of plain values, and this class
 * copies through reflection, method by method. A version skew drops a field
 * instead of throwing.
 *
 * <p>## Why nothing is cached
 *
 * <p>A snapshot is five ints and two strings read from a concurrent map — cheaper
 * than deciding whether the cache is fresh. A cache here would show a level one
 * behind exactly when a player just levelled up, which is the one moment the
 * screen matters.
 *
 * <p>## Why the ranking only rides the CLICK
 *
 * <p>A menu GET carries everything in the URL, and the ingress buffers ~8 KB of
 * it. The catalog is twelve rows (~5 KB encoded); the ranking is up to 180 rows
 * — forty times that on a busy server, and the request would simply fail. A
 * click has a 64 KB BODY, so the ranking travels there, which is also the only
 * way it is ever read: the ranking screen opens from a click, and the API renders
 * it inside that same click.
 */
final class ProfessionsBridge {

    /**
     * The ranking keys the screen reads. Anything else is dropped before sending.
     *
     * <p>{@code main_xp} and {@code main_xp_required} are here because the
     * profession ranking is a Placar axis: it shows the XP inside the level, not
     * only the level. Without them the row would say "Nível 6" and nothing about
     * how close the next one is.
     */
    private static final List<String> RANKING_KEYS =
            List.of("uuid", "name", "main_id", "main_level", "main_xp", "main_xp_required");

    private final Plugin plugin;
    /** Resolved once, then trusted: a plugin does not appear mid-session. */
    private Plugin source;

    ProfessionsBridge(Plugin plugin) {
        this.plugin = plugin;
    }

    /**
     * The professions payload of a menu GET: who is looking and what can be
     * chosen.
     *
     * <p>The HOME is NOT in the list on purpose. Its only relation to professions
     * is the door, and a click on it answers with {@code open: professions} —
     * the API renders that menu inside the click, carrying the portrait in the
     * BODY. Putting the catalog (≈3,6 KB encoded) on the hottest screen of the
     * server would pay for data nothing draws.
     */
    Map<String, Object> payload(Player player, String screen) {
        if (!relevant(screen)) {
            return null;
        }
        return core(player);
    }

    /**
     * The portrait of a CLICK.
     *
     * <p>Sent on EVERY click, not only on professions screens: the click on the
     * home's door opens the professions menu, and the API renders it inside this
     * same answer. A click body has 64 KB, so the catalog fits with room to spare.
     *
     * <p>The ranking is the exception: it only travels when the click STARTS on a
     * professions screen, because that is the only click that can open the
     * ranking. Sending 180 rows on every vote click would be work for a screen
     * nobody asked for.
     */
    Map<String, Object> clickPayload(Player player, String screen) {
        return clickPayload(player, screen, false);
    }

    /**
     * The click portrait, optionally forcing the ranking.
     *
     * <p>The v2 menu is the exception that needs the flag: its buttons open ANY
     * screen, including {@code rank_professions}, so "the click starts on a
     * professions screen" is no longer a safe test. One flag beats making the
     * portal duplicate the ranking rule.
     */
    Map<String, Object> clickPayload(Player player, String screen, boolean withRanking) {
        Map<String, Object> out = core(player);
        if (out == null) {
            return null;
        }
        if (withRanking || relevant(screen) || startsRanking(screen)) {
            out.put("ranking", ranking(invoke(source(), "professionRanking")));
        }
        return out;
    }

    /** The viewer and the catalog: what every professions screen draws. */
    private Map<String, Object> core(Player player) {
        Plugin jar = source();
        if (jar == null) {
            return null;
        }
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("self", self(jar, player));
        out.put("catalog", invoke(jar, "professionCatalog"));
        // The admin panel shows the cap in force; it is a server setting the
        // plugin owns, so it rides the same portrait instead of a second call.
        Object cap = invoke(jar, "professionCapLevel");
        if (cap instanceof Number number) {
            out.put("cap", number.intValue());
        }
        return out;
    }

    /**
     * Runs a menu click that changes a profession, through the professions jar.
     *
     * <p>Why through reflection and not a command: the API sends the verb and
     * the id ({@code escolher}, {@code trocar}, {@code confirmar}), and the jar that
     * owns the world applies it. Before, the API answered with a
     * {@code prof escolher X} line that this plugin dispatched; that line no
     * longer exists — {@code prof} was removed from the {@code plugin.yml} so
     * that it stops showing up as {@code ndsprofessions:prof}.
     *
     * <p>Returns the lines to show. An empty list means the jar is absent or
     * does not publish the method (an older build): the menu still works, it
     * just cannot write.
     */
    List<String> apply(Player player, String action, String ref) {
        Plugin jar = source();
        if (jar == null) {
            return List.of();
        }
        try {
            Method method = jar.getClass()
                    .getMethod("professionApply", Player.class, String.class, String.class);
            return lines(method.invoke(jar, player, action, ref));
        } catch (ReflectiveOperationException | RuntimeException e) {
            plugin.getLogger().fine("professions bridge: professionApply unavailable: " + e);
            return List.of();
        }
    }

    /** The staff verbs ({@code ver}, {@code definir}, ...) through the same jar. */
    List<String> admin(CommandSender staff, String verb, String... args) {
        Plugin jar = source();
        if (jar == null) {
            return List.of("§cO plugin NDSProfessions não está instalado.");
        }
        try {
            Method method = jar.getClass()
                    .getMethod("professionAdmin", CommandSender.class, String.class,
                            String[].class);
            return lines(method.invoke(jar, staff, verb, args));
        } catch (ReflectiveOperationException | RuntimeException e) {
            plugin.getLogger().fine("professions bridge: professionAdmin unavailable: " + e);
            return List.of();
        }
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

    /** Every professions screen: the hub, the catalog, the trail, the compare. */
    private static boolean relevant(String screen) {
        if (screen == null) {
            return false;
        }
        String base = baseOf(screen);
        return base.startsWith("professions") || base.equals("admin_professions");
    }

    /**
     * A screen a click can open the profession ranking FROM.
     *
     * <p>The Placar hub is one: "XP de profissão" is a button there, and the
     * answer renders {@code rank_professions} inside the same click. Opening the
     * ranking from a link instead of a click lands on the honest empty notice,
     * which is the same behaviour every other Placar axis has.
     *
     * <p>The guild Placar is the other one: its "Carisma por guilda" button
     * opens {@code rank_guild_professions}, which sums the members' levels. The
     * click starts on {@code rank_guilds}, so the portrait has to travel with
     * EVERY click of that hub — the axis is read inside the same answer.
     */
    private static boolean startsRanking(String screen) {
        if (screen == null) {
            return false;
        }
        String base = baseOf(screen);
        return base.equals("ranks") || base.startsWith("rank_guild") || base.equals("rank_professions");
    }

    private static String baseOf(String screen) {
        return screen.contains(":") ? screen.substring(0, screen.indexOf(':')) : screen;
    }

    /**
     * The viewer's own line. A player the professions plugin has not loaded yet
     * still gets a portrait with uuid and name: the screen then says "sem
     * profissão" instead of failing to render.
     */
    private Map<String, Object> self(Plugin jar, Player player) {
        Object snapshot = invoke(jar, "professionSnapshot", UUID.class, player.getUniqueId());
        if (snapshot instanceof Map<?, ?> map) {
            return copy(map);
        }
        Map<String, Object> empty = new LinkedHashMap<>();
        empty.put("uuid", player.getUniqueId().toString());
        empty.put("name", player.getName());
        empty.put("main_id", "");
        return empty;
    }

    private Plugin source() {
        Plugin cached = source;
        if (cached != null && cached.isEnabled()) {
            return cached;
        }
        source = null;
        Plugin found = Bukkit.getPluginManager().getPlugin("NDSProfessions");
        if (found == null || !found.isEnabled()) {
            return null;
        }
        source = found;
        return found;
    }

    private Object invoke(Plugin jar, String name, Class<?> parameter, Object argument) {
        try {
            Method method = jar.getClass().getMethod(name, parameter);
            return method.invoke(jar, argument);
        } catch (ReflectiveOperationException | RuntimeException e) {
            // A jar that does not publish the method is an OLDER professions
            // plugin: the screen loses a field, the menu keeps working.
            plugin.getLogger().fine("professions bridge: " + name + " unavailable: " + e);
            return null;
        }
    }

    private Object invoke(Plugin jar, String name) {
        try {
            Method method = jar.getClass().getMethod(name);
            return method.invoke(jar);
        } catch (ReflectiveOperationException | RuntimeException e) {
            plugin.getLogger().fine("professions bridge: " + name + " unavailable: " + e);
            return null;
        }
    }

    /**
     * The ranking rows, cut down to the fields the screen draws.
     *
     * <p>A full snapshot per player carries XP and the next-level cost; the list
     * shows a name, a profession and two levels. Sending the rest would be bytes
     * the API drops.
     */
    private static List<Map<String, Object>> ranking(Object value) {
        if (!(value instanceof List<?> rows)) {
            return List.of();
        }
        List<Map<String, Object>> out = new ArrayList<>(rows.size());
        for (Object row : rows) {
            if (!(row instanceof Map<?, ?> map)) {
                continue;
            }
            Map<String, Object> trimmed = new LinkedHashMap<>();
            for (String key : RANKING_KEYS) {
                Object field = map.get(key);
                if (field != null) {
                    trimmed.put(key, field);
                }
            }
            out.add(trimmed);
        }
        return out;
    }

    /** A defensive copy: the other jar's map must not be mutated by Gson. */
    private static Map<String, Object> copy(Map<?, ?> map) {
        Map<String, Object> out = new LinkedHashMap<>();
        for (Map.Entry<?, ?> entry : map.entrySet()) {
            out.put(String.valueOf(entry.getKey()), entry.getValue());
        }
        return out;
    }
}
