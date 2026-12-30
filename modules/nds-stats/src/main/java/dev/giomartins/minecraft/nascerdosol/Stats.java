package dev.giomartins.minecraft.nascerdosol;

import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import org.bukkit.Material;
import org.bukkit.OfflinePlayer;
import org.bukkit.Statistic;
import org.bukkit.entity.EntityType;

/**
 * Reads the player's statistics from Paper and translates them into the numbers
 * the profile draws.
 *
 * <p>Why this lives in the plugin and not in the API: statistics belong to the
 * WORLD, which belongs to the Paper server. The API has no access to the world —
 * and should not have, because it exists to serve menus, not to read server
 * files. The plugin is the only point that talks to both sides, so it reads and
 * sends.
 *
 * <p>Nothing is cached per player: every profile opening re-reads Paper. A
 * counter that "syncs now and then" shows a stale number exactly when the player
 * is proud of what they just did.
 *
 * <p>It takes an {@link OfflinePlayer} because the same code serves online and
 * offline players (which makes validation possible with nobody on the server).
 * In production the caller is always an ONLINE player, where the read is served
 * from memory.
 *
 * <h2>Why the ~1,200 materials cannot be scanned per call</h2>
 *
 * <p>Measured on the server: the OFFLINE path
 * ({@code CraftOfflinePlayer.getStatistic}) re-reads {@code stats/<uuid>.json}
 * from disk on EVERY call — about 3.5 ms each. Since the profile needs one pass
 * over materials and mobs, that added up to <b>7 to 10 seconds blocking the main
 * thread</b> (the game freezes for everyone). For an online player the value
 * comes from a map in memory, but the cost difference between the two paths is
 * three orders of magnitude, so the code cannot depend on it.
 *
 * <p>Three defences:
 * <ol>
 *   <li><b>Keys validated once.</b> Only some materials/types accept
 *       {@code MINE_BLOCK}/{@code USE_ITEM}/{@code KILL_ENTITY}. Discovering
 *       that costs one exception per invalid key, and the answer never changes
 *       during the JVM's life: the valid list is built on first use and reused
 *       (static cache). After that there is no exception on the hot path.</li>
 *   <li><b>One pass per axis.</b> Mined total and "most mined block" come from
 *       the SAME pass — they used to be two.</li>
 *   <li><b>Only the profile pays.</b> {@code statsIfNeeded} reads only when the
 *       requested screen is a profile screen.</li>
 * </ol>
 *
 * <p>Threading: called on the main thread (the Bukkit API is not thread-safe).
 */
public final class Stats {

    /** Keys that actually accept each sub-statistic, validated once. */
    private static volatile Material[] minedKeys;
    private static volatile Material[] usedKeys;
    private static volatile EntityType[] killKeys;

    private Stats() {}

    /** The player's portrait right now, using the tick counter as play time. */
    public static Dto.Stats of(OfflinePlayer player) {
        return of(player, null);
    }

    /** The player's portrait right now. */
    public static Dto.Stats of(OfflinePlayer player, PlaytimeClock clock) {
        int playSeconds;
        if (clock == null) {
            playSeconds = ticksToSeconds(player.getStatistic(Statistic.PLAY_ONE_MINUTE));
        } else {
            // Wall clock, seeded once from the statistic. The statistic keeps
            // incrementing per TICK, so under lag it credits less than the time
            // the player was actually online.
            long seconds = clock.seconds(player.getUniqueId(),
                    ticksToSeconds(player.getStatistic(Statistic.PLAY_ONE_MINUTE)));
            playSeconds = seconds > Integer.MAX_VALUE ? Integer.MAX_VALUE : (int) seconds;
        }

        // One pass over materials resolves the mined total, the highlight AND
        // the ranking: every material is visited anyway.
        int mined = 0;
        List<Dto.StatLine> blockLines = new ArrayList<>();
        for (Material material : minedKeys(player)) {
            int count = player.getStatistic(Statistic.MINE_BLOCK, material);
            if (count <= 0) {
                continue;
            }
            mined += count;
            blockLines.add(new Dto.StatLine(pretty(material.name()), count, iconOf(material)));
        }

        int used = 0;
        List<Dto.StatLine> itemLines = new ArrayList<>();
        for (Material material : usedKeys(player)) {
            int count = player.getStatistic(Statistic.USE_ITEM, material);
            if (count <= 0) {
                continue;
            }
            used += count;
            itemLines.add(new Dto.StatLine(pretty(material.name()), count, iconOf(material)));
        }

        int mobsKilled = player.getStatistic(Statistic.MOB_KILLS);
        List<Dto.StatLine> mobLines = new ArrayList<>();
        for (EntityType type : killKeys(player)) {
            int count = player.getStatistic(Statistic.KILL_ENTITY, type);
            if (count <= 0) {
                continue;
            }
            mobLines.add(new Dto.StatLine(pretty(type.name()), count, iconOf(type)));
        }

        // The ranking is sorted HERE and not in the API: the API draws what it
        // received, and sorting there would re-sort a list that could arrive
        // ready — besides implying the API knows how many mobs exist.
        sortDesc(mobLines);
        sortDesc(blockLines);
        sortDesc(itemLines);

        return new Dto.Stats(
                playSeconds,
                mobsKilled,
                mined,
                used,
                player.getStatistic(Statistic.DEATHS),
                player.getStatistic(Statistic.WALK_ONE_CM),
                mobLines.isEmpty() ? null : mobLines.get(0).name(),
                mobLines.isEmpty() ? 0 : mobLines.get(0).count(),
                blockLines.isEmpty() ? null : blockLines.get(0).name(),
                blockLines.isEmpty() ? 0 : blockLines.get(0).count(),
                mobLines,
                blockLines,
                itemLines,
                player.getStatistic(Statistic.PLAYER_KILLS),
                player.getStatistic(Statistic.FISH_CAUGHT));
    }

    /**
     * The GAME icon for a ranking row.
     *
     * <p>Mob, block and item used to share one drawing (a player head), so the
     * mob list looked like a wall of Steve heads with mob names. The right icon
     * exists in the game and is cheap to find here, where {@link Material} and
     * {@link EntityType} are at hand — the API cannot translate "Enderman" into
     * a material without keeping a ~800-entry table.
     *
     * <p>A mob uses the <b>spawn egg</b>: the game only has heads for five mobs
     * (zombie, creeper, skeleton, piglin, dragon), so the egg is the only icon
     * that exists for all of them and still shows the mob's face.
     */
    private static String iconOf(EntityType type) {
        Material egg = Material.matchMaterial(type.name() + "_SPAWN_EGG");
        return egg == null ? null : egg.name();
    }

    /**
     * Block and item use their OWN material.
     *
     * <p>With one caveat that cost a broken screen: the block ranking comes from
     * the world, and the world stores the BLOCK — {@code CARROTS} (the crop),
     * {@code FIRE}, {@code KELP_PLANT}. Those names exist as {@link Material}
     * but not as items, and sending them as an icon made the plugin throw while
     * building the {@link org.bukkit.inventory.ItemStack}. {@code toItem}
     * translates to what remains when harvested (a carrot, glow berries) and
     * falls back to BARRIER when there is no equivalent.
     */
    private static String iconOf(Material material) {
        return Materials.toItem(material).name();
    }

    /**
     * Sorts highest first.
     *
     * <p>Ties break by NAME and not by enum order: two lists with the same count
     * must come out in the same order on every opening, otherwise the menu
     * "shuffles by itself" and the player thinks the number changed.
     */
    private static void sortDesc(List<Dto.StatLine> lines) {
        lines.sort((a, b) -> {
            int byCount = Integer.compare(b.count(), a.count());
            return byCount != 0 ? byCount : a.name().compareTo(b.name());
        });
    }

    /* ------------------------------------------------------- valid keys */

    private static Material[] minedKeys(OfflinePlayer probe) {
        Material[] local = minedKeys;
        if (local != null) {
            return local;
        }
        List<Material> valid = new ArrayList<>(900);
        for (Material material : Material.values()) {
            if (material.isBlock() && accepts(probe, Statistic.MINE_BLOCK, material)) {
                valid.add(material);
            }
        }
        local = valid.toArray(new Material[0]);
        minedKeys = local;
        return local;
    }

    private static Material[] usedKeys(OfflinePlayer probe) {
        Material[] local = usedKeys;
        if (local != null) {
            return local;
        }
        List<Material> valid = new ArrayList<>(1000);
        for (Material material : Material.values()) {
            if (material.isItem() && accepts(probe, Statistic.USE_ITEM, material)) {
                valid.add(material);
            }
        }
        local = valid.toArray(new Material[0]);
        usedKeys = local;
        return local;
    }

    private static EntityType[] killKeys(OfflinePlayer probe) {
        EntityType[] local = killKeys;
        if (local != null) {
            return local;
        }
        List<EntityType> valid = new ArrayList<>(180);
        for (EntityType type : EntityType.values()) {
            if (accepts(probe, Statistic.KILL_ENTITY, type)) {
                valid.add(type);
            }
        }
        local = valid.toArray(new EntityType[0]);
        killKeys = local;
        return local;
    }

    private static boolean accepts(OfflinePlayer probe, Statistic statistic, Material material) {
        try {
            probe.getStatistic(statistic, material);
            return true;
        } catch (IllegalArgumentException | UnsupportedOperationException ignored) {
            // Key that does not exist in this game version (removed material,
            // or one with no sub-statistic). Kept out of the cache.
            return false;
        }
    }

    private static boolean accepts(OfflinePlayer probe, Statistic statistic, EntityType type) {
        try {
            probe.getStatistic(statistic, type);
            return true;
        } catch (IllegalArgumentException | UnsupportedOperationException ignored) {
            return false;
        }
    }

    /**
     * Converts ticks to seconds.
     *
     * <p>The trap worth the comment: {@code Statistic.PLAY_ONE_MINUTE} does NOT
     * return minutes. Despite the name, the value is in game TICKS (20 per
     * second) — the name is inherited from vanilla, whose {@code play_time} is
     * also in ticks. Multiplying by 60 (what the name suggests) would turn 18h of
     * play into 3 years.
     *
     * <p>Measured on the server: {@code play_time} 1299094 in the player file,
     * which is ~18h — not 1.3 million minutes.
     */
    static int ticksToSeconds(int ticks) {
        if (ticks <= 0) {
            return 0;
        }
        // Ticks → seconds. AFK detectors and frozen-tick servers make the number
        // drift from the wall clock; it is the game metric, and the one the
        // player recognises.
        return ticks / 20;
    }

    /**
     * Enum name to what the player reads: {@code ENDERMAN} → "Enderman".
     *
     * <p>No translation on purpose: block and mob names come from the CLIENT
     * (a Portuguese player sees "Pedregulho", an English one sees
     * "Cobblestone"). Sending the raw enum ("COBBLESTONE") would be ugly in both
     * languages; translating for real would need a ~800-entry table that goes
     * stale with every game version. Title Case is the honest middle ground.
     */
    static String pretty(String enumName) {
        String lower = enumName.toLowerCase(Locale.ROOT).replace('_', ' ');
        StringBuilder out = new StringBuilder(lower.length());
        boolean startOfWord = true;
        for (char c : lower.toCharArray()) {
            out.append(startOfWord ? Character.toUpperCase(c) : c);
            startOfWord = c == ' ';
        }
        return out.toString();
    }
}
