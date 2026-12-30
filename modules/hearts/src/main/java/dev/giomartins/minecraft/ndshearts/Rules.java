package dev.giomartins.minecraft.ndshearts;

import java.util.ArrayList;
import java.util.Collection;
import java.util.Comparator;
import java.util.List;
import java.util.function.ToIntFunction;
import org.bukkit.configuration.file.FileConfiguration;

/**
 * The server's coexistence rules, read from {@code config.yml}.
 *
 * <p>## Why a class of numbers alone
 *
 * Ownership cap, natural death risk, inactivity and price are decisions of the
 * server owner that change from time to time. Isolated here,
 * they have a single source, safe default values (the production server has
 * an old {@code config.yml} without these sections — the plugin must boot even
 * so) and become testable without a server ({@link RulesCheck}).
 *
 * <p>## The defaults
 *
 * The default is the approved design: nobody goes past 3 hearts (the excess is
 * sealed), natural death can cost 1 heart (never the last), owner offline
 * for 3 days releases the hearts and each return makes kills 20% more expensive (crafting does not
 * change). PvP does not transfer a heart — killing a player steals nothing.
 */
final class Rules {

    /** One day in ms. Used by inactivity. */
    static final long DAY_MS = 86_400_000L;

    // Ownership
    final int maxHearts;

    // Natural death
    final boolean naturalLoss;
    final double baseChance;
    final double maxChance;
    final int minHearts;

    // HE9 — death anti-grief
    final double guardRadius;
    final int guardWindowSeconds;
    final int graceSeconds;

    // Inactivity
    final boolean inactivityEnabled;
    final int inactivityDays;

    // Price per return to the pool
    final boolean priceEnabled;
    final double priceStep;
    final double priceCap;
    final boolean priceResetOnAcquire;

    // Risk board
    final boolean boardEnabled;
    final int boardIntervalMinutes;

    // Seal of excess over the cap
    final boolean sealEnabled;
    final int sealDays;

    // Shiny — rare cosmetic variant of a heart
    final boolean shinyEnabled;
    final double shinyChance;

    private Rules(int maxHearts, boolean naturalLoss, double baseChance, double maxChance, int minHearts,
            double guardRadius, int guardWindowSeconds, int graceSeconds,
            boolean inactivityEnabled, int inactivityDays,
            boolean priceEnabled, double priceStep, double priceCap, boolean priceResetOnAcquire,
            boolean boardEnabled, int boardIntervalMinutes,
            boolean sealEnabled, int sealDays,
            boolean shinyEnabled, double shinyChance) {
        this.maxHearts = maxHearts;
        this.naturalLoss = naturalLoss;
        this.baseChance = baseChance;
        this.maxChance = maxChance;
        this.minHearts = minHearts;
        this.guardRadius = guardRadius;
        this.guardWindowSeconds = guardWindowSeconds;
        this.graceSeconds = graceSeconds;
        this.inactivityEnabled = inactivityEnabled;
        this.inactivityDays = inactivityDays;
        this.priceEnabled = priceEnabled;
        this.priceStep = priceStep;
        this.priceCap = priceCap;
        this.priceResetOnAcquire = priceResetOnAcquire;
        this.boardEnabled = boardEnabled;
        this.boardIntervalMinutes = boardIntervalMinutes;
        this.sealEnabled = sealEnabled;
        this.sealDays = sealDays;
        this.shinyEnabled = shinyEnabled;
        this.shinyChance = shinyChance;
    }

    static Rules of(FileConfiguration c) {
        return new Rules(
                Math.max(0, c.getInt("pvp.max-hearts", 3)),
                c.getBoolean("death.natural-loss", true),
                clamp(c.getDouble("death.base-chance", 0.10)),
                clamp(c.getDouble("death.max-chance", 0.60)),
                Math.max(0, c.getInt("death.min-hearts", 1)),
                Math.max(0, c.getDouble("guard.witness-radius", 10)),
                Math.max(0, c.getInt("guard.witness-seconds", 15)),
                Math.max(0, c.getInt("guard.grace-seconds", 10)),
                c.getBoolean("inactivity.enabled", true),
                Math.max(0, c.getInt("inactivity.days", 3)),
                c.getBoolean("price.enabled", true),
                Math.max(0, c.getDouble("price.step", 0.20)),
                Math.max(1, c.getDouble("price.cap", 3.0)),
                c.getBoolean("price.reset-on-acquire", true),
                c.getBoolean("board.enabled", true),
                Math.max(0, c.getInt("board.interval-minutes", 60)),
                c.getBoolean("seal.enabled", true),
                Math.max(1, c.getInt("seal.days", 3)),
                c.getBoolean("shiny.enabled", true),
                clamp(c.getDouble("shiny.chance", 1.0 / 16.0)));
    }

    /**
     * Encounter: effective chance of the heart dropping on this kill.
     *
     * <p>The reclaim price (HE5) DIVIDES the chance: whoever has traded a lot
     * reclaims with more difficulty. Only applies to hearts from kills.
     */
    static double encounterChance(double base, boolean kill, double price) {
        if (base <= 0) {
            return 0;
        }
        double penalty = kill && price > 1.0 ? price : 1.0;
        return Math.max(0, Math.min(1, base / penalty));
    }

    /** Has the ownership cap been reached? {@code maxHearts} 0 = no cap. */
    boolean capReached(int owned) {
        return maxHearts > 0 && owned >= maxHearts;
    }

    /**
     * Chance of losing 1 heart on a natural death.
     *
     * <p>{@code base × (owned − minHearts)}, with a floor at {@code minHearts}: whoever
     * has the minimum (1) loses nothing, and the cap prevents 100%. With the defaults:
     * 1 heart 0%, 2 → 10%, 3 → 20%, 4 → 30%, 5 → 40%.
     */
    double naturalChance(int owned) {
        if (!naturalLoss || owned <= minHearts) {
            return 0;
        }
        return Math.min(maxChance, baseChance * (owned - minHearts));
    }

    /**
     * HE9: a death without a killer only counts if the victim was alone.
     *
     * <p>{@code hitRecently} = player damage (or TNT lit by a player) in the
     * last {@code guard.witness-seconds}. {@code nearest} = distance of the nearest
     * player at the moment of death, in blocks. Pushing someone into
     * lava requires being close; lighting TNT and leaving falls in the damage window.
     */
    static boolean naturalAllowed(boolean hitRecently, double nearest, double radius) {
        return !hitRecently && nearest > radius;
    }

    /**
     * How many kills/crafts the acquisition asks for.
     *
     * <p>The price only raises {@code mob_kill}; crafting stays as it is, on purpose
     * (owner's decision: crafting must not get harder). {@code ceil} because
     * there is no half kill.
     */
    static int requiredCount(int base, boolean mobKill, double price) {
        int b = Math.max(1, base);
        if (!mobKill || price <= 1.0) {
            return b;
        }
        return Math.max(b, (int) Math.ceil(b * price));
    }

    /** Next price: adds {@code step}, without exceeding the cap and without going below 1. */
    static double nextPrice(double current, double step, double cap) {
        double next = Math.max(1, current) + Math.max(0, step);
        return Math.min(Math.max(1, cap), next);
    }

    /**
     * Cap normalization order: whoever has MORE health bonus stays; ties
     * are broken by catalog order. Deterministic on purpose — the same
     * collection always releases the same kinds, and the player can check the rule.
     *
     * @param value health bonus of the kind (hearts)
     * @param order position of the kind in the catalog
     */
    static List<String> normalizeOrder(Collection<String> kinds,
            ToIntFunction<String> value, ToIntFunction<String> order) {
        List<String> sorted = new ArrayList<>(kinds);
        sorted.sort(Comparator
                .comparingInt(value).reversed()
                .thenComparingInt(order));
        return sorted;
    }

    /**
     * The ACTIVE set of a collection larger than the cap.
     *
     * <p>Whoever has more than {@code cap} hearts can only use {@code cap}: the
     * others remain sealed (ownership preserved, without health/passives/abilities). The
     * player's choice comes first; the rest is filled by the deterministic order
     * of {@link #normalizeOrder}. Thus the same collection always
     * results in the same active set and the rule is auditable.
     *
     * <p>{@code cap <= 0} (no cap) returns everything: nothing is sealed.
     */
    static List<String> activeSet(Collection<String> owned, Collection<String> preferred,
            int cap, ToIntFunction<String> value, ToIntFunction<String> order) {
        List<String> all = new ArrayList<>(owned);
        if (cap <= 0 || all.size() <= cap) {
            return all;
        }
        List<String> chosen = new ArrayList<>(cap);
        if (preferred != null) {
            for (String kind : preferred) {
                if (chosen.size() >= cap) {
                    break;
                }
                if (all.contains(kind) && !chosen.contains(kind)) {
                    chosen.add(kind);
                }
            }
        }
        for (String kind : normalizeOrder(all, value, order)) {
            if (chosen.size() >= cap) {
                break;
            }
            if (!chosen.contains(kind)) {
                chosen.add(kind);
            }
        }
        return chosen;
    }

    /** When the seal expires (epoch ms). {@code days <= 0} = never. */
    static long sealDeadline(long now, int days) {
        return days <= 0 ? 0L : now + days * DAY_MS;
    }

    /** Has the seal expired? {@code deadline <= 0} = no deadline, never expires. */
    static boolean sealExpired(long deadline, long now) {
        return deadline > 0 && now >= deadline;
    }

    private static double clamp(double value) {
        return Math.max(0, Math.min(1, value));
    }
}
