package dev.giomartins.minecraft.professions;

import java.sql.SQLException;
import java.util.ArrayList;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;
import java.util.logging.Logger;
import org.bukkit.Bukkit;
import org.bukkit.GameMode;
import org.bukkit.entity.Player;

/**
 * The XP, level and cache logic — the only place that decides what a profession
 * is worth.
 *
 * <p>## One profession, one trail
 *
 * <p>A player has ONE profession and ONE trail of three nodes (levels 10, 15 and 25).
 * There is no sub profession any more: it existed to give half the carisma of a
 * second trade to a city shop that no longer sells anything.
 *
 * <p>## Why the cache is concurrent and the writes are locked
 *
 * <p>The event listeners run on the main thread, the menu plugin <em>reads</em>
 * the snapshot from an HTTP callback thread, and the flush runs async. Reads are
 * lock-free because a snapshot is an immutable read of a handful of ints and a
 * string; everything that WRITES goes through {@link #lock}, because a level-up
 * loop interrupted halfway leaves a player with the XP of two levels.
 *
 * <p>## Why the rate is a table and an override
 *
 * <p>Each profession has several activities, each with its own default XP
 * ({@link XpTable}). The admin can change one number without recompiling; the
 * override lives in the API/Postgres store ({@code settings}, key
 * {@code xp.<profession>.<activity>}) or the offline SQLite fallback. The
 * resolved value is cached so a block break never waits for a read after the
 * first one.
 */
final class Professions implements ProfessionService {

    private final NdsProfessionsPlugin plugin;
    private final ProfessionBackend store;
    private final Logger log;
    private final Map<UUID, PlayerData> cache = new ConcurrentHashMap<>();
    /** Players already reminded that they have no trade, once per session. */
    private final java.util.Set<UUID> nudged = java.util.concurrent.ConcurrentHashMap.newKeySet();
    private final Object lock = new Object();
    /**
     * Local level ceiling stored in the API/Postgres settings (or the offline
     * SQLite fallback). 0 means off. Volatile because the admin writes it from
     * the command thread and every grant reads it.
     */
    private volatile int localCapLevel;
    /**
     * Explicit central-domain ceiling from {@code professions.xp_cap}; null
     * keeps the stored cap as fallback until the panel sets a row.
     */
    private volatile Integer domainCapLevel;
    /** Resolved rates, keyed {@code xp.<profession>.<activity>}. */
    private final Map<String, Integer> rates = new ConcurrentHashMap<>();
    /**
     * The catalog the menu asks for on every click. It only changes when an XP
     * override changes, so rebuilding fifteen professions and their rate lists
     * per request is work with no new information.
     */
    private volatile List<Map<String, Object>> catalogCache;
    /**
     * Saves of players who QUIT. A quit must not make the main thread wait for
     * the API; the row is snapshotted and written by this single writer. The
     * periodic flush uses its own async scheduler task, so two writers only
     * contend on the backend's serialization.
     */
    private final ExecutorService saver = Executors.newSingleThreadExecutor(task -> {
        Thread thread = new Thread(task, "NDSProfessions-save");
        thread.setDaemon(true);
        return thread;
    });

    Professions(NdsProfessionsPlugin plugin, ProfessionBackend store) {
        this.plugin = plugin;
        this.store = store;
        this.log = plugin.getLogger();
        this.localCapLevel = parseCap(store.setting("xp_cap_level"));
        preloadRates();
    }

    /**
     * Reads every XP override once, on enable.
     *
     * <p>Without this the first block of each activity pays for a store read on
     * the main thread; with two thousand players that is a hundred cold reads in
     * the first minute of the server.
     */
    private void preloadRates() {
        for (Map.Entry<String, String> entry : store.settingsWithPrefix("xp.").entrySet()) {
            String key = entry.getKey();
            String rest = key.substring("xp.".length());
            int dot = rest.indexOf('.');
            if (dot <= 0 || dot == rest.length() - 1) {
                continue;
            }
            String profession = rest.substring(0, dot);
            String activity = rest.substring(dot + 1);
            rates.put(key, parseXp(entry.getValue(),
                    XpTable.defaultXp(profession, activity)));
        }
    }

    private static int parseCap(String raw) {
        if (raw == null || raw.isBlank()) {
            return 0;
        }
        try {
            int value = Integer.parseInt(raw.trim());
            return value <= 0 ? 0 : Math.min(NdsProfessionsPlugin.MAX_LEVEL, value);
        } catch (NumberFormatException e) {
            return 0;
        }
    }

    /* ------------------------------------------------------------- the rates */

    /** The setting key of one activity's rate. */
    static String rateKey(String professionId, String activityKey) {
        return "xp." + XpTable.normalize(professionId) + "." + XpTable.normalize(activityKey);
    }

    /**
     * The XP one activity pays: the admin's override when there is one, the
     * table's default otherwise.
     *
     * <p>The result is cached per key. A block break asks this dozens of times a
     * minute; a disk read per block would be the world's slowest profession.
     */
    int xp(String professionId, String activityKey) {
        String key = rateKey(professionId, activityKey);
        Integer cached = rates.get(key);
        if (cached != null) {
            return cached;
        }
        // Not an override: the table's default. The overrides were all loaded
        // on enable; a missing key can only be the first read of a default.
        int value = XpTable.defaultXp(professionId, activityKey);
        rates.put(key, value);
        return value;
    }

    private static int parseXp(String raw, int fallback) {
        try {
            int value = Integer.parseInt(raw.trim());
            return value < 0 ? fallback : value;
        } catch (NumberFormatException e) {
            return fallback;
        }
    }

    /** Applies an override and persists it. Returns the value actually stored. */
    int setXp(String professionId, String activityKey, int value) {
        XpTable.Activity activity = XpTable.find(professionId, activityKey);
        if (activity == null) {
            return -1;
        }
        int applied = Math.max(0, value);
        synchronized (lock) {
            store.setting(rateKey(professionId, activity.key()), String.valueOf(applied));
            rates.put(rateKey(professionId, activity.key()), applied);
            catalogCache = null;
        }
        return applied;
    }

    /** Removes one override: the activity goes back to the table's default. */
    int resetXp(String professionId, String activityKey) {
        XpTable.Activity activity = XpTable.find(professionId, activityKey);
        if (activity == null) {
            return -1;
        }
        synchronized (lock) {
            store.deleteSetting(rateKey(professionId, activity.key()));
            rates.remove(rateKey(professionId, activity.key()));
            catalogCache = null;
        }
        return activity.xp();
    }

    /** Removes every XP override. Returns how many keys were deleted. */
    int resetAllXp() {
        synchronized (lock) {
            int removed = store.deleteSettingsPrefix("xp.");
            rates.clear();
            catalogCache = null;
            return removed;
        }
    }

    /** The activities of a profession with the rate in force, for the menu. */
    List<Map<String, Object>> xpRates(String professionId) {
        List<Map<String, Object>> out = new ArrayList<>();
        for (XpTable.Activity activity : XpTable.activities(professionId)) {
            Map<String, Object> row = new LinkedHashMap<>();
            row.put("activity", activity.label());
            row.put("xp", xp(professionId, activity.key()));
            out.add(row);
        }
        return out;
    }

    /* --------------------------------------------------------------- the cap */

    /** Applies explicit central-domain overrides; absent rows keep stored cap. */
    void applyDomainOverrides(Map<String, String> overrides) {
        String raw = overrides == null ? null : overrides.get("professions.xp_cap");
        if (raw == null || raw.isBlank()) {
            domainCapLevel = null;
            return;
        }
        try {
            int value = Integer.parseInt(raw.trim());
            domainCapLevel = value <= 0 ? 0 : Math.min(NdsProfessionsPlugin.MAX_LEVEL, value);
        } catch (NumberFormatException e) {
            domainCapLevel = null;
        }
    }

    /** True when an explicit central-domain row overrides the stored SQLite/API cap. */
    boolean hasDomainCapOverride() {
        return domainCapLevel != null;
    }

    /** The cap in force; 0 when the admin never set one. */
    int capLevel() {
        Integer remote = domainCapLevel;
        return remote != null ? remote : localCapLevel;
    }

    /**
     * Sets the cap and persists it. Returns the value actually stored.
     *
     * <p>Lowering the cap does NOT touch anybody's level: it is a brake on the
     * GAIN. A player already at 30 stays 30; they just stop earning until the
     * staff raises the ceiling. Dragging people back would punish them for a
     * decision the admin took afterwards.
     */
    int setCap(int level) {
        int value = level <= 0 ? 0 : Math.min(NdsProfessionsPlugin.MAX_LEVEL, level);
        synchronized (lock) {
            localCapLevel = value;
            store.setting("xp_cap_level", String.valueOf(value));
        }
        return capLevel();
    }

    /**
     * How much of {@code amount} may still be earned today.
     *
     * <p>The cap is a CEILING, not a wall after the fact: the grant is clamped
     * so a single lucky event cannot jump the player past it. The XP needed is
     * the sum of the curve from the current level up to the cap, minus the XP
     * already inside the current level.
     */
    private int capped(PlayerData data, int amount) {
        int cap = capLevel();
        if (amount <= 0 || cap <= 0 || data.mainProfId() == null) {
            return amount;
        }
        if (data.mainLevel() >= cap) {
            return 0;
        }
        int room = -data.mainXp();
        for (int level = data.mainLevel(); level < cap; level++) {
            room += PlayerData.xpRequired(level);
        }
        if (room <= 0) {
            return 0;
        }
        return Math.min(amount, room);
    }

    /* ------------------------------------------------------------- reading */

    @Override
    public Map<String, Object> snapshot(UUID uuid) {
        if (uuid == null) {
            return null;
        }
        PlayerData data = cache.get(uuid);
        if (data == null) {
            Player online = Bukkit.getPlayer(uuid);
            if (online == null) {
                return null;
            }
            data = get(uuid, online.getName());
        }
        return data.snapshot();
    }

    @Override
    public Map<String, Object> snapshotByName(String name) {
        if (name == null || name.isBlank()) {
            return null;
        }
        for (PlayerData data : cache.values()) {
            if (data.playerName().equalsIgnoreCase(name)) {
                return data.snapshot();
            }
        }
        return null;
    }

    /**
     * Every player with a profession, best first.
     *
     * <p>Reads the DISK, not the cache: the question is "which profession does
     * each player have", and most of the players are offline. The cap is the
     * same five pages the scoreboard uses.
     */
    @Override
    public List<Map<String, Object>> ranking() {
        List<Map<String, Object>> out = new ArrayList<>(RANKING_CAP);
        try {
            for (PlayerData data : store.all(RANKING_CAP)) {
                out.add(data.snapshot());
            }
        } catch (SQLException e) {
            log.warning("professions: cannot read the ranking: " + e);
        }
        return out;
    }

    /**
     * The catalog as plain maps: what the menu draws to let a player choose and
     * what the trail screen draws to show progress.
     *
     * <p>Each entry carries its TRAIL. The API does not know an ability's name,
     * its level or its icon — those are {@code Material} and game rules, and a
     * copy over there would age with every version. It carries the whole trail
     * with the level and the icon, and the renderer decides which nodes a given
     * player has unlocked.
     */
    @Override
    public List<Map<String, Object>> catalog() {
        List<Map<String, Object>> cached = catalogCache;
        if (cached != null) {
            return cached;
        }
        synchronized (lock) {
            if (catalogCache != null) {
                return catalogCache;
            }
            List<Map<String, Object>> out = new ArrayList<>(Catalog.mains().size());
            for (Catalog.Profession p : Catalog.mains().values()) {
                out.add(entry(p));
            }
            catalogCache = Collections.unmodifiableList(out);
            return catalogCache;
        }
    }

    private Map<String, Object> entry(Catalog.Profession p) {
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("id", p.id());
        out.put("name", p.name());
        out.put("description", p.description());
        out.put("icon", p.icon().name());
        out.put("trail", trailMaps(p));
        // The RATES, not the rule: the API draws every activity and what it
        // pays, so a player choosing a trade sees how fast it fills. The numbers
        // come from the same resolver `grant` uses; a copy in the menu would
        // drift from the world on the first admin edit.
        List<Map<String, Object>> rates = xpRates(p.id());
        out.put("xp_rates", rates);
        // The first rate and its label, for an older API that only knows the
        // single-rate fields. `xp` is the primary line, not a sum.
        if (!rates.isEmpty()) {
            out.put("xp", rates.get(0).get("xp"));
            out.put("xp_activity", rates.get(0).get("activity"));
        } else {
            out.put("xp", 0);
            out.put("xp_activity", "por ação");
        }
        return out;
    }

    private static List<Map<String, Object>> trailMaps(Catalog.Profession p) {
        List<Map<String, Object>> trail = new ArrayList<>(p.trail().size());
        for (Ability ability : p.trail()) {
            Map<String, Object> node = new LinkedHashMap<>();
            node.put("id", ability.id());
            node.put("level", ability.level());
            node.put("name", ability.name());
            node.put("description", ability.description());
            node.put("icon", ability.icon().name());
            trail.add(node);
        }
        return trail;
    }

    /** The number of XP the next level costs; used by the menu's progress bar. */
    int xpForNextLevel(int level) {
        return PlayerData.xpRequired(level);
    }

    /** The player's profession as a {@link Catalog.Profession}, or {@code null}. */
    Catalog.Profession mainOf(UUID uuid) {
        PlayerData data = uuid == null ? null : cache.get(uuid);
        return data == null ? null : Catalog.mainProfession(data.mainProfId());
    }

    /** The player's level, or 1 when they have no profession. */
    int mainLevel(UUID uuid) {
        PlayerData data = uuid == null ? null : cache.get(uuid);
        return data == null ? 1 : data.mainLevel();
    }

    /* ------------------------------------------------------------- writing */

    /**
     * The player's row, created in memory and stored when first touched.
     *
     * <p>Called on join and on every XP grant: a server restart must not hand a
     * level 30 player an empty profession because the cache was cold.
     */
    PlayerData get(UUID uuid, String name) {
        PlayerData existing = cache.get(uuid);
        if (existing != null) {
            if (name != null) {
                existing.playerName(name);
            }
            return existing;
        }
        // The store read happens OUTSIDE the game lock. Holding it here meant a
        // player connecting made every miner wait for persistence; the
        // putIfAbsent below already resolves the race when the pre-login
        // preload and the join event load the same row twice.
        PlayerData loaded = loadFresh(uuid, name);
        PlayerData raced = cache.putIfAbsent(uuid, loaded);
        if (raced != null) {
            if (name != null) {
                raced.playerName(name);
            }
            return raced;
        }
        return loaded;
    }

    /**
     * Reads a row (or invents an empty one) without touching the cache.
     *
     * <p>Called from {@link #get} and from the async pre-login event. A retired
     * profession id is cleared here: the owner replaced the catalog and dev data
     * is disposable, so the row is reset instead of being carried by a remap
     * that no longer exists.
     */
    private PlayerData loadFresh(UUID uuid, String name) {
        PlayerData loaded = null;
        try {
            loaded = store.load(uuid, name);
        } catch (SQLException e) {
            log.warning("professions: cannot load " + uuid + ": " + e);
        }
        if (loaded == null) {
            loaded = new PlayerData(uuid, name);
            loaded.touch();
        }
        if (loaded.mainProfId() != null
                && Catalog.mainProfession(loaded.mainProfId()) == null) {
            loaded.reset();
        }
        return loaded;
    }

    /**
     * Loads a row before the player reaches the world, on the async pre-login
     * thread. By the time {@code PlayerJoinEvent} fires, {@link #get} is a map
     * hit instead of a disk seek.
     */
    void preload(UUID uuid, String name) {
        if (uuid == null || cache.containsKey(uuid)) {
            return;
        }
        cache.putIfAbsent(uuid, loadFresh(uuid, name));
    }

    @Override
    public String setMain(UUID uuid, String name, String professionId) {
        Catalog.Profession profession = Catalog.mainProfession(professionId);
        if (profession == null) {
            return null;
        }
        synchronized (lock) {
            get(uuid, name).setMain(profession.id());
        }
        return profession.id();
    }

    @Override
    public void reset(UUID uuid, String name) {
        synchronized (lock) {
            get(uuid, name).reset();
        }
    }

    /**
     * Sets the level of an existing profession, zeroing the XP inside it.
     *
     * <p>The staff verb ({@code /ndsa profissao nivel} and the optional level of
     * {@code definir}) is the only caller: it exists so an admin can stand a
     * player on a trail node without paying for the whole curve. Returns the
     * applied level, or {@code 0} when the player has no profession.
     */
    int setLevel(UUID uuid, String name, int level) {
        synchronized (lock) {
            PlayerData data = get(uuid, name);
            if (data.mainProfId() == null) {
                return 0;
            }
            data.setLevel(level);
            return data.mainLevel();
        }
    }

    /**
     * Grants XP for one ACTIVITY.
     *
     * <p>The activity key is the world's reading of what happened ({@code tronco},
     * {@code ferro_ouro}, {@code bigorna}); the player's profession decides
     * whether that key is its work at all. A minerador earns nothing from an oak
     * log because {@code tronco} is not in their table.
     *
     * @return true when the activity exists for this player's profession and the
     *         grant was applied (even when the rate is 0)
     */
    boolean grant(UUID uuid, String name, String activityKey) {
        return grant(uuid, name, activityKey, 1);
    }

    /**
     * Grants {@code times} copies of one activity in a single call.
     *
     * <p>One shift-click craft is ONE event for up to a stack of results, so the
     * caller passes the batch size here instead of being paid once. Multiplying
     * before {@link #capped} keeps the level ceiling honest: a batch that would
     * overshoot the cap is trimmed, not paid in full.
     */
    boolean grant(UUID uuid, String name, String activityKey, int times) {
        PlayerData data;
        synchronized (lock) {
            data = get(uuid, name);
            String main = data.mainProfId();
            if (main == null) {
                return false;
            }
            XpTable.Activity activity = XpTable.find(main, activityKey);
            if (activity == null) {
                return false;
            }
            if (!earning(uuid)) {
                return false;
            }
            int amount = xp(main, activity.key()) * Math.max(1, times);
            if (amount <= 0) {
                return true;
            }
            pay(data, main, amount);
            return true;
        }
    }

    /**
     * Grants XP for one activity of ONE profession.
     *
     * <p>The plain {@link #grant} is enough when the activity key belongs to a
     * single trade. Combat is the exception: {@code overworld} exists in both
     * {@code cacador} and {@code flecheiro}, and a hunter should not earn from a
     * bow kill. This overload pins the trade as well as the activity.
     */
    boolean grantFor(UUID uuid, String name, String professionId, String activityKey) {
        return grantFor(uuid, name, professionId, activityKey, 1);
    }

    /**
     * The batched form of {@link #grantFor}: one shift-click craft is one event
     * for up to a stack of results, and every unit in the batch is work.
     */
    boolean grantFor(UUID uuid, String name, String professionId, String activityKey,
            int times) {
        synchronized (lock) {
            PlayerData data = get(uuid, name);
            String main = data.mainProfId();
            if (main == null || !main.equals(XpTable.normalize(professionId))) {
                return false;
            }
            XpTable.Activity activity = XpTable.find(main, activityKey);
            if (activity == null) {
                return false;
            }
            if (!earning(uuid)) {
                return false;
            }
            int amount = xp(main, activity.key()) * Math.max(1, times);
            if (amount <= 0) {
                return true;
            }
            pay(data, main, amount);
            return true;
        }
    }

    /**
     * True when the player may EARN XP right now.
     *
     * <p>Only survival earns. A creative player has infinite blocks, so
     * place-and-break would be the fastest farm in the server; staff can still
     * use {@code /ndsa profissao darxp}, and the menu reads the same state.
     * Adventure/spectator are excluded for the same reason (no real work).
     */
    private static boolean earning(UUID uuid) {
        Player player = Bukkit.getPlayer(uuid);
        return player != null && player.getGameMode() == GameMode.SURVIVAL;
    }

    /**
     * Applies one grant, announces a level-up and, when the level did not
     * change, updates the progress line above the hotbar.
     */
    private void pay(PlayerData data, String main, int amount) {
        int applied = capped(data, amount);
        if (applied <= 0) {
            return;
        }
        boolean up = data.addMainXp(applied);
        if (up) {
            announce(data.uuid(), Catalog.mainProfession(main), data.mainLevel());
        } else {
            progress(data, main);
        }
    }

    /**
     * The line above the hotbar, sent on every STEP percent of the level.
     *
     * <p>The check is "did the bucket change", not "is there a task": at 2 000
     * players a block break is thousands per second and a message per block
     * would be a chat storm. Ten steps per level is the owner's cadence.
     */
    /**
     * Reminds a player who never picked a trade, once per session.
     *
     * <p>## Why a reminder and not a default
     *
     * <p>A new player starts with NO profession on purpose: assigning one silently
     * decides their build for them. But the other side of that choice was a
     * silent dead end — fourteen of the fifty-three rows on the live server had
     * never chosen, and every block they broke paid into a table with no owner.
     * The nudge names the command; it never chooses FOR them.
     *
     * <p>{@code nudged} is a set of UUIDs, not a flag on {@link PlayerData}:
     * a restart may repeat the message once, which is harmless, while persisting
     * it would add a write for a one-line reminder.
     */
    void nudgeUnchosen() {
        for (Player player : Bukkit.getOnlinePlayers()) {
            UUID uuid = player.getUniqueId();
            // The nudge runs on the main thread; it must never wait for the
            // flush's lock. A cache miss here just skips the player this minute,
            // and the next sweep catches them (the message is idempotent anyway).
            PlayerData data = cache.get(uuid);
            if (data == null || data.mainProfId() != null) {
                continue;
            }
            if (!nudged.add(uuid)) {
                continue;
            }
            player.sendMessage(org.bukkit.ChatColor.translateAlternateColorCodes('&',
                    "§6✦ §fVocê ainda não tem profissão. §7Sem ela, nenhuma ação dá XP."));
            player.sendMessage(org.bukkit.ChatColor.translateAlternateColorCodes('&',
                    "§7Abra §f/nds §7› §fProfissões §7e escolha a sua."));
        }
    }

    /** Drops the reminder flag on quit, so a returning player is told again. */
    void forgetNudge(UUID uuid) {
        nudged.remove(uuid);
    }

    private void progress(PlayerData data, String main) {
        int step = plugin.progressStep();
        if (step <= 0) {
            return;
        }
        int required = PlayerData.xpRequired(data.mainLevel());
        if (required <= 0) {
            return;
        }
        int xp = data.mainXp();
        int percent = (int) ((long) xp * 100 / required);
        if (percent < step || percent / step <= data.lastHudPercent() / step) {
            return;
        }
        data.lastHudPercent(percent);
        Player player = Bukkit.getPlayer(data.uuid());
        if (player != null) {
            plugin.deliverProgress(player, Catalog.mainProfession(main),
                    data.mainLevel(), xp, required);
        }
    }

    /**
     * The config key of a profession's primary XP source — the first row of its
     * table. Kept for the command answers and for a reader looking for "the"
     * rate; the menu shows every row.
     */
    static String primaryActivity(String professionId) {
        List<XpTable.Activity> rows = XpTable.activities(professionId);
        return rows.isEmpty() ? "" : rows.get(0).key();
    }

    @Override
    public int grantMainXp(UUID uuid, String name, int amount) {
        synchronized (lock) {
            PlayerData data = get(uuid, name);
            data.addMainXp(capped(data, amount));
            return data.mainLevel();
        }
    }

    /**
     * Admin removal. XP goes down and the level follows when the current level
     * is no longer paid for — the exact inverse of {@link #grantMainXp}.
     */
    int takeMainXp(UUID uuid, String name, int amount) {
        synchronized (lock) {
            PlayerData data = get(uuid, name);
            data.removeMainXp(amount);
            return data.mainLevel();
        }
    }

    /**
     * The level-up line and the ability it unlocked.
     *
     * <p>Called INSIDE the lock, so it must not touch the world: it only builds
     * the text. The sound and the chat go out here because the event is over by
     * the time the level changes, and a line after the fact is the only place a
     * player learns what a level 25 got them.
     */
    private void announce(UUID uuid, Catalog.Profession profession, int level) {
        if (profession == null) {
            return;
        }
        org.bukkit.entity.Player player = org.bukkit.Bukkit.getPlayer(uuid);
        if (player == null) {
            return;
        }
        plugin.deliverLevelUp(player, profession, level);
    }

    /* -------------------------------------------------------------- saving */

    /**
     * Writes every dirty row.
     *
     * <p>Two phases, and the split is the whole point at scale: under the game
     * lock the rows are SNAPSHOTTED (a few field reads each), then the lock is
     * released before the persistence write. The old version wrote inside the
     * lock, so a five-minute flush of two thousand builders froze every block
     * break for seconds.
     */
    @Override
    public void flush() {
        List<ProfessionStore.Row> rows = new ArrayList<>();
        synchronized (lock) {
            for (PlayerData data : cache.values()) {
                if (data.dirty()) {
                    rows.add(row(data));
                }
            }
        }
        if (rows.isEmpty()) {
            return;
        }
        try {
            store.saveAll(rows);
        } catch (SQLException e) {
            // Keeping the flags set means the next flush retries: losing the XP
            // of one interval is bad, losing the row is worse.
            log.warning("professions: cannot save " + rows.size() + " row(s): " + e);
            return;
        }
        synchronized (lock) {
            for (ProfessionStore.Row row : rows) {
                PlayerData data = cache.get(row.uuid());
                if (data != null) {
                    data.cleanIf(row.version());
                }
            }
        }
    }

    /** Queues a flush: the admin verbs and the quit path must not block the game thread. */
    void flushAsync() {
        saver.execute(this::flush);
    }

    private static ProfessionStore.Row row(PlayerData data) {
        return new ProfessionStore.Row(data.uuid(), data.playerName(), data.mainProfId(),
                data.mainLevel(), data.mainXp(), data.version());
    }

    /** Stops the quit writer after the final synchronous flush. */
    void shutdown() {
        saver.shutdown();
        try {
            if (!saver.awaitTermination(5, TimeUnit.SECONDS)) {
                saver.shutdownNow();
            }
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            saver.shutdownNow();
        }
    }

    /**
     * Drops one player from the cache (on quit), saving the row off-thread.
     *
     * <p>The snapshot is taken under the lock and the write happens in the
     * quit executor. On a restart two thousand players leave at once; doing two
     * thousand synchronous writes on the main thread was the longest freeze in
     * the old code.
     */
    void unload(UUID uuid) {
        PlayerData data;
        synchronized (lock) {
            data = cache.remove(uuid);
        }
        if (data == null || !data.dirty()) {
            return;
        }
        ProfessionStore.Row row = row(data);
        saver.execute(() -> {
            try {
                store.save(row);
                data.cleanIf(row.version());
            } catch (SQLException e) {
                log.warning("professions: cannot save " + uuid + " on quit: " + e);
            }
        });
    }

    /**
     * Imports the old plugin's rows. Returns how many moved.
     *
     * <p>Idempotent: it re-saves the same ids and levels, so running it twice is
     * not a duplicating event. Retired ids are dropped on load, not here — the
     * import keeps the stored value byte for byte.
     */
    int importFrom(java.nio.file.Path oldDatabase) throws SQLException {
        int imported = store.importFrom(oldDatabase);
        synchronized (lock) {
            cache.clear();
        }
        return imported;
    }

    /** Display name of an id, for the command answers. */
    static String nameOf(String id) {
        Catalog.Profession p = Catalog.mainProfession(id);
        return p == null ? id : p.name();
    }

    /** Lowercased id or empty, for the command tab completion. */
    static String normalize(String id) {
        return id == null ? "" : id.toLowerCase(Locale.ROOT);
    }

    /** How deep the ranking goes: five pages, the same ceiling as the scoreboard. */
    static final int RANKING_CAP = 180;

    /** One line per online player, for the admin's `/ndsa profissao ver <jogador>`. */
    Map<String, Object> onlineSnapshot(String name) {
        return snapshotByName(name);
    }
}
