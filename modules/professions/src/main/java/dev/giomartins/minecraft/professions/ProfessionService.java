package dev.giomartins.minecraft.professions;

import java.util.List;
import java.util.Map;
import java.util.UUID;

/**
 * The read layer the menu plugin consumes, plus the mutations a menu click
 * performs. There is no command in this jar: the menu is the only door.
 *
 * <p>Why this exists as an interface with no second implementation: it is the
 * published surface of this jar. {@code NascerDoSol} finds the plugin through
 * {@code Bukkit.getPluginManager()} and reads {@link #snapshot(UUID)}. Keeping
 * the surface to plain values (a {@code Map} and a {@code List} of them) means
 * the two jars share a WIRE format, not a class — a version skew shows up as a
 * missing field, never a {@code NoSuchMethodError}.
 *
 * <p>The read methods are NOT main-thread-only: the API answers asynchronously,
 * and a snapshot that needs the main thread would have to be cached and would be
 * stale exactly when a level just went up. The cache is a concurrent map and the
 * writes go through the service's lock.
 */
public interface ProfessionService {

    /** One player's portrait, or {@code null} when unknown. Never null-valued. */
    Map<String, Object> snapshot(UUID uuid);

    /** Same portrait, by name — for the offline lookup the menu does. */
    Map<String, Object> snapshotByName(String name);

    /**
     * The professions as plain maps: {@code id}, {@code name},
     * {@code description}, {@code icon} (a Material NAME) and {@code trail} —
     * the four nodes with their level, name, description and icon.
     *
     * <p>It is here and not in the menu plugin because the icon is a
     * {@code Material}: only this jar can map a profession to a game item, and a
     * copy over there would age with every game version.
     */
    List<Map<String, Object>> catalog();

    /**
     * Every player with a profession, best first: the "profession of each
     * player" list. Each entry has the same keys as {@link #snapshot(UUID)}.
     */
    List<Map<String, Object>> ranking();

    /**
     * Defines the profession, resetting the line.
     *
     * <p>The level and the XP belong to the TRADE, not to the player: picking a
     * different profession starts at level 1, and that is why the menu's "Trocar"
     * asks for a typed confirmation before calling here.
     *
     * @return the applied profession id, or {@code null} when the id is unknown
     */
    String setMain(UUID uuid, String name, String professionId);

    /** Clears the line: the "loss" of a profession change. */
    void reset(UUID uuid, String name);

    /** Adds XP and returns the (possibly new) level. Public for the admin. */
    int grantMainXp(UUID uuid, String name, int amount);

    /** Flushes every dirty row now. Called on disable and by the admin reload. */
    void flush();
}
