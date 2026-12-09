package dev.giomartins.minecraft.professions;

import java.util.LinkedHashMap;
import java.util.Locale;
import java.util.Map;
import java.util.UUID;

/**
 * One player's profession: the id, the level and the XP inside it.
 *
 * <p>Why mutable and not a record: XP arrives one event at a time, dozens of
 * times per minute. A record would allocate on every block broken. The cache
 * holds one instance per online player and the store writes it on change.
 *
 * <p>Why there is no "abilities" field: an ability is DERIVED from the level
 * ({@link Catalog.Profession#unlocked(int)}). Storing it would be a second truth
 * that the admin's {@code definir} would not update.
 *
 * <p>The level curve lives in {@link #xpRequired(int)} and nowhere else: the
 * thirty-step table the server owner specified (level 1 → 2 costs 200, level
 * 29 → 30 costs 227 000, one million accumulated at the top). It is a TABLE and
 * not a formula on purpose — the requirement was exact numbers, and a formula
 * would drift on the first "make level 12 a little cheaper" request.
 *
 * <p>## Why the fields are volatile
 *
 * <p>The menu API reads {@link #snapshot()} from an HTTP thread while the main
 * thread grants XP. Every field is a 32-bit primitive or an immutable reference,
 * so {@code volatile} is enough to publish the current value; the alternative
 * (a lock on every block break) would serialize two thousand miners.
 */
public final class PlayerData {

    private final UUID uuid;
    private volatile String playerName;
    private volatile String mainProfId;
    private volatile int mainLevel;
    private volatile int mainXp;
    /** Set by any mutation; the store writes only dirty rows. */
    private volatile boolean dirty;
    /**
     * Incremented on every mutation. The flush snapshots this number and only
     * clears the dirty flag when the row it wrote is still the current one — an
     * XP grant that lands during the disk write must not be swallowed.
     */
    private volatile long version;
    /**
     * The last percentage of the level already announced above the hotbar. It is
     * intentionally NOT persisted: a restart may repeat one message, which is
     * harmless, while persisting it would add a write per ten percent.
     */
    private int lastHudPercent;

    public PlayerData(UUID uuid, String playerName) {
        this.uuid = uuid;
        this.playerName = playerName == null ? "" : playerName;
        // A new player starts with NO profession. Choosing is a gesture, not a
        // default: a server that assigns one silently would decide for the
        // player and then charge them a reset to change their mind.
        this.mainLevel = 1;
    }

    /**
     * XP needed to go from {@code level} to {@code level + 1}.
     *
     * <p>The server owner's table: index 0 is level 1 → 2. The sum of the first
     * {@code n} entries is the "XP acumulado" column, so the two columns of the
     * table can never disagree. Level {@link NdsProfessionsPlugin#MAX_LEVEL} is
     * the top and costs nothing.
     *
     * <p>## Why levels 9..15 were softened
     *
     * <p>The first edition of the table jumped too hard in the middle: 800, 1300
     * and 1700 made the stretch that opens the FIRST ability (level 10) cost more
     * than everything before it, and the whole server stalled at level 8 — two
     * levels short of any reward. The early game (levels 1..8) was already cheap,
     * so the fix is a gentler middle: the first ability arrives in a session or
     * two of real work, and levels 21..30 keep the original prestige curve
     * untouched, so nobody who reached the top is demoted.
     *
     * <p>The change is a pure GROWTH slowdown: the total to reach any level up to
     * 8 is identical, levels 9..20 are cheaper than before, and 21..30 are exactly
     * the old numbers. Stored XP is normalized on load, so an existing row simply
     * advances or stays put — it never loses a level.
     */
    public static final int[] XP_TO_NEXT = {
            200, 200, 400, 500, 600, 700, 800, 850, 900, 1000,
            1150, 1350, 1600, 1900, 2300, 2800, 3400, 4200, 5200, 8500,
            28900, 37500, 48400, 62600, 81100, 104800, 135700, 175500, 227000
    };

    public static int xpRequired(int level) {
        if (level < 1 || level >= NdsProfessionsPlugin.MAX_LEVEL) {
            return 0;
        }
        return XP_TO_NEXT[level - 1];
    }

    /**
     * Fills the object from a stored row. Called by the store and the import.
     *
     * <p>The stored XP is normalized against the current curve: a row written
     * by the old {@code 100 * level^1.5} formula can carry a level above 30 or
     * more XP than the level costs, and a snapshot must never print "50/400".
     * When normalization changes anything the row is marked dirty so the next
     * flush writes the fixed value.
     */
    void load(String mainId, int mainLvl, int mainXpValue) {
        String id = blankToNull(mainId);
        int level = clampLevel(mainLvl);
        int xp = Math.max(0, mainXpValue);
        while (level < NdsProfessionsPlugin.MAX_LEVEL && xp >= xpRequired(level)) {
            xp -= xpRequired(level);
            level++;
        }
        if (level >= NdsProfessionsPlugin.MAX_LEVEL) {
            xp = 0;
        }
        // Only NORMALIZATION counts as a change; a plain read of a clean row
        // must not make every online player dirty on every flush.
        boolean changed = level != mainLvl || xp != Math.max(0, mainXpValue);
        this.mainProfId = id;
        this.mainLevel = level;
        this.mainXp = xp;
        this.dirty = changed;
        if (changed) {
            this.version++;
        }
        syncHud();
    }

    private static String blankToNull(String id) {
        return id == null || id.isBlank() ? null : id.toLowerCase(Locale.ROOT);
    }

    /** A stored level outside 1..MAX is data rot; it must not break the curve. */
    private static int clampLevel(int level) {
        return Math.max(1, Math.min(NdsProfessionsPlugin.MAX_LEVEL, level));
    }

    /** Adds XP to the profession; returns true when it levelled up. */
    public boolean addMainXp(int amount) {
        if (mainProfId == null || amount <= 0) {
            return false;
        }
        mainXp += amount;
        boolean up = false;
        while (mainLevel < NdsProfessionsPlugin.MAX_LEVEL
                && mainXp >= xpRequired(mainLevel)) {
            mainXp -= xpRequired(mainLevel);
            mainLevel++;
            up = true;
        }
        if (mainLevel >= NdsProfessionsPlugin.MAX_LEVEL) {
            // The top has no next level to pay for; XP there would only make the
            // card print "9.999 / 0". The trail is complete, so nothing is lost.
            mainXp = 0;
        }
        // A level-up moves the goalpost: the percentage of the NEW level is what
        // the next actionbar should compare against. Without this the bar would
        // pop on the first block after every level-up. A plain XP gain inside
        // the same level must NOT touch the watermark — {@link #lastHudPercent}
        // is the last percentage ANNOUNCED, and moving it here would make
        // {@link Professions#progress} think the step was already shown.
        if (up) {
            syncHud();
        }
        markChanged();
        return up;
    }

    /**
     * Removes XP, dropping levels when the current one is no longer paid for.
     *
     * <p>The inverse of {@link #addMainXp}: the XP inside the level goes down,
     * and while it is negative the level falls and the cost of the level it
     * fell into is added back. Level 1 is the floor; XP never goes negative.
     */
    public boolean removeMainXp(int amount) {
        if (mainProfId == null || amount <= 0) {
            return false;
        }
        mainXp -= amount;
        boolean down = false;
        while (mainXp < 0 && mainLevel > 1) {
            mainLevel--;
            mainXp += xpRequired(mainLevel);
            down = true;
        }
        if (mainXp < 0) {
            mainXp = 0;
        }
        // A level DROP also moves the goalpost. A loss inside the same level
        // leaves the watermark where it was, so regaining the lost XP does not
        // replay a message the player already saw.
        if (down) {
            syncHud();
        }
        markChanged();
        return down;
    }

    /**
     * Sets the level directly, zeroing the XP inside it.
     *
     * <p>This is the staff door: a level is a number the trail derives from, so
     * an admin testing a level 25 node must be able to put the player AT 25
     * without paying 12 500 XP first. Nothing else changes — the profession and
     * the name stay.
     */
    public void setLevel(int level) {
        int clamped = clampLevel(level);
        if (clamped == mainLevel && mainXp == 0) {
            return;
        }
        mainLevel = clamped;
        mainXp = 0;
        syncHud();
        markChanged();
    }

    /**
     * Sets the profession, keeping everything else.
     *
     * <p>Choosing a DIFFERENT profession is a reset of the line: the level and
     * the XP belong to the trade, not to the player. The menu's "Trocar" is the
     * explicit "lose everything" gesture and calls {@link #reset()} first.
     */
    public void setMain(String id) {
        if (id != null && id.equalsIgnoreCase(mainProfId)) {
            return;
        }
        mainProfId = id == null ? null : id.toLowerCase(Locale.ROOT);
        mainLevel = 1;
        mainXp = 0;
        syncHud();
        markChanged();
    }

    /**
     * Points a stored id at its successor without touching the level.
     *
     * <p>Called on load when the catalog retired the id the player holds. The
     * level and the XP are the player's; only the name of the trade changed.
     */
    void remapMain(String successorId) {
        if (successorId == null || successorId.equalsIgnoreCase(mainProfId)) {
            return;
        }
        mainProfId = successorId.toLowerCase(Locale.ROOT);
        syncHud();
        markChanged();
    }

    /** Clears the profession. The "trocar de profissão perde tudo" contract. */
    public void reset() {
        mainProfId = null;
        mainLevel = 1;
        mainXp = 0;
        syncHud();
        markChanged();
    }

    public UUID uuid() { return uuid; }

    public String playerName() { return playerName; }

    public void playerName(String name) {
        if (name != null && !name.equals(playerName)) {
            playerName = name;
            markChanged();
        }
    }

    public String mainProfId() { return mainProfId; }

    public int mainLevel() { return mainLevel; }

    public int mainXp() { return mainXp; }

    /** XP still missing for the next level; 0 at the cap. */
    public int mainXpMissing() {
        return mainProfId == null || mainLevel >= NdsProfessionsPlugin.MAX_LEVEL
                ? 0
                : Math.max(0, xpRequired(mainLevel) - mainXp);
    }

    public boolean dirty() { return dirty; }

    /** The mutation counter the flush compares against. */
    public long version() { return version; }

    /** Marks the row for the next flush without changing any value. */
    public void touch() {
        dirty = true;
        version++;
    }

    public void clean() { dirty = false; }

    /**
     * Clears the dirty flag only when no mutation happened since the snapshot.
     * The flush calls this AFTER the disk write, outside any game-thread lock.
     */
    public void cleanIf(long writtenVersion) {
        if (version == writtenVersion) {
            dirty = false;
        }
    }

    /** The last percentage already shown above the hotbar (0..100, main thread). */
    public int lastHudPercent() { return lastHudPercent; }

    public void lastHudPercent(int percent) {
        this.lastHudPercent = Math.max(0, Math.min(100, percent));
    }

    /**
     * Sets the HUD watermark to the CURRENT percentage without a message.
     *
     * <p>Used when the goalpost moves (load, level change, trade change) so the
     * bar only speaks again when a new {@code step} is crossed. It must never run
     * on a plain within-level gain: that would swallow the very step the player
     * just earned.
     */
    private void syncHud() {
        int required = mainProfId == null ? 0 : xpRequired(mainLevel);
        lastHudPercent = required <= 0 ? 100
                : (int) Math.min(99, (long) mainXp * 100 / required);
    }

    private void markChanged() {
        dirty = true;
        version++;
    }

    /**
     * The read-only portrait the menu API renders.
     *
     * <p>A plain {@link Map} instead of a shared record on purpose: the
     * NascerDoSol reads this through reflection and forwards it as JSON, so the
     * two jars share a WIRE format and not a class. A shared class would mean a
     * third jar, and a version skew between the two would be a
     * {@code NoSuchMethodError} at runtime instead of a missing field.
     */
    public Map<String, Object> snapshot() {
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("uuid", uuid.toString());
        out.put("name", playerName);
        out.put("main_id", mainProfId == null ? "" : mainProfId);
        out.put("main_level", mainLevel);
        out.put("main_xp", mainXp);
        out.put("main_xp_required", mainProfId == null ? 0 : xpRequired(mainLevel));
        return out;
    }
}
