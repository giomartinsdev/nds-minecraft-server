package dev.giomartins.minecraft.ndscommon;

import java.util.LinkedHashMap;
import java.util.Map;

/**
 * The NDSCommon game table, resolved into an immutable snapshot.
 *
 * <p>## Why the plugin does not read {@code config.yml} on every click
 *
 * <p>The source of truth is Postgres, delivered by the API at
 * {@code GET /v1/ndscommon/config}. The plugin swaps the whole snapshot when the
 * panel writes; a click never pays for a YAML/HTTP read. The local
 * {@code config.yml} is only the boot fallback (API down) and the credentials.
 *
 * <p>## Why validation lives here too
 *
 * <p>The panel validates before writing, but the plugin cannot trust even the
 * database: a hand-edited row could become {@code 999999} and turn taming into
 * one click. Every read goes through {@link #clamp}, and an out-of-range value
 * falls back to the default — the same rule as the server.
 */
public final class Settings {

    /** Prefix of the rows in {@code server_settings}. */
    public static final String PREFIX = "ndscommon.";

    private static final Map<String, String> DEFAULTS = defaultMap();
    private static final Map<String, double[]> BOUNDS = bounds();

    private final Map<String, String> values;

    private Settings(Map<String, String> values) {
        this.values = Map.copyOf(values);
    }

    public static Settings defaults() {
        return new Settings(DEFAULTS);
    }

    /**
     * Applies an overrides map (keys WITH or WITHOUT the
     * {@code ndscommon.} prefix) on top of the defaults.
     */
    public static Settings fromOverrides(Map<String, String> overrides) {
        return defaults().merged(overrides);
    }

    /** Applies overrides on top of THIS snapshot, returning a new one. */
    public Settings merged(Map<String, String> overrides) {
        Map<String, String> next = new LinkedHashMap<>(values);
        if (overrides != null) {
            for (Map.Entry<String, String> entry : overrides.entrySet()) {
                String key = normalize(entry.getKey());
                if (!DEFAULTS.containsKey(key) || entry.getValue() == null) {
                    continue;
                }
                String value = clean(key, entry.getValue());
                if (value != null) {
                    next.put(key, value);
                }
            }
        }
        return new Settings(next);
    }

    private static String normalize(String key) {
        if (key == null) {
            return "";
        }
        String trimmed = key.trim();
        return trimmed.startsWith(PREFIX) ? trimmed.substring(PREFIX.length()) : trimmed;
    }

    /** Converts, validates and canonicalizes; {@code null} when the value is unusable. */
    private static String clean(String key, String raw) {
        double value;
        try {
            value = Double.parseDouble(raw.trim().replace(',', '.'));
        } catch (NumberFormatException e) {
            return null;
        }
        if (!Double.isFinite(value)) {
            return null;
        }
        double[] bound = BOUNDS.get(key);
        if (bound != null) {
            value = Math.max(bound[0], Math.min(bound[1], value));
        }
        // "900.0" and "900" become the same row; the panel shows no noise.
        if (value == Math.rint(value)) {
            return Long.toString((long) value);
        }
        return Double.toString(value);
    }

    public String raw(String key) {
        return values.getOrDefault(key, DEFAULTS.getOrDefault(key, "0"));
    }

    public double number(String key) {
        try {
            return Double.parseDouble(raw(key));
        } catch (NumberFormatException e) {
            return Double.parseDouble(DEFAULTS.getOrDefault(key, "0"));
        }
    }

    public int integer(String key) {
        return (int) Math.round(number(key));
    }

    /* ----------------------------------------------------------- taming */

    public int cooldownMs() {
        return integer("taming.cooldown-ms");
    }

    /** The chance in PERCENTAGE (2.0 = two in a hundred). */
    public double chance(MountType type, boolean golden) {
        String suffix = golden ? "golden" : "base";
        return number("taming." + type.id() + "." + suffix);
    }

    /* ---------------------------------------------------------- saddles */

    public SaddleSpec saddle(SaddleKind kind) {
        String base = "saddle." + (kind == SaddleKind.NONE ? "normal" : kind.id()) + ".";
        return new SaddleSpec(
                number(base + "speed"),
                number(base + "jump"),
                integer(base + "ability-level"));
    }

    /* -------------------------------------------------------- movement */

    public double movement(String key) {
        return number("movement." + key);
    }

    /* ---------------------------------------------------------- stamina */

    public double stamina(String key) {
        return number("stamina." + key);
    }

    /* --------------------------------------------------------- passives */

    public double passive(String key) {
        return number("passives." + key);
    }

    public int passiveInt(String key) {
        return (int) Math.round(passive(key));
    }

    public record SaddleSpec(double speed, double jump, int abilityLevel) {
        public boolean hasAbility() {
            return abilityLevel > 0;
        }
    }

    /* --------------------------------------------------------- defaults */

    private static Map<String, String> defaultMap() {
        Map<String, String> map = new LinkedHashMap<>();
        // taming
        map.put("taming.cooldown-ms", "900");
        putChance(map, "horse", "2.0", "7.0");
        putChance(map, "chicken", "1.0", "6.0");
        putChance(map, "cow", "1.5", "6.5");
        putChance(map, "wolf", "1.5", "6.5");
        putChance(map, "bee", "1.0", "6.0");
        putChance(map, "turtle", "1.5", "6.5");
        putChance(map, "phantom", "0.8", "5.8");
        // saddles
        putSaddle(map, "normal", "0.75", "0.75", "0");
        putSaddle(map, "gold", "1.00", "1.00", "1");
        putSaddle(map, "diamond", "2.25", "2.25", "2");
        // movement
        map.put("movement.chicken-ground", "0.28");
        map.put("movement.chicken-glide", "0.26");
        map.put("movement.cow-ground", "0.26");
        map.put("movement.wolf-ground", "0.34");
        map.put("movement.bee-flight", "0.30");
        map.put("movement.turtle-water", "0.38");
        map.put("movement.turtle-land", "0.12");
        map.put("movement.phantom-flight", "0.42");
        // stamina
        map.put("stamina.bee-max", "120.0");
        map.put("stamina.phantom-max", "160.0");
        map.put("stamina.gold-multiplier", "1.4");
        map.put("stamina.diamond-multiplier", "2.0");
        map.put("stamina.drain-idle", "0.10");
        map.put("stamina.drain-moving", "0.35");
        map.put("stamina.drain-ascend", "0.45");
        map.put("stamina.regen-ground", "2.0");
        map.put("stamina.regen-threshold", "0.40");
        // passives
        map.put("passives.horse.atropelo-damage-gold", "2.0");
        map.put("passives.horse.atropelo-damage-diamond", "4.0");
        map.put("passives.horse.atropelo-radius-gold", "1.4");
        map.put("passives.horse.atropelo-radius-diamond", "2.0");
        map.put("passives.cow.hunger-chance-gold", "0.25");
        map.put("passives.cow.hunger-chance-diamond", "0.50");
        map.put("passives.wolf.strength-amplifier-gold", "0");
        map.put("passives.wolf.strength-amplifier-diamond", "1");
        map.put("passives.wolf.glow-radius-gold", "18.0");
        map.put("passives.wolf.glow-radius-diamond", "28.0");
        map.put("passives.phantom.sun-damage", "2.0");
        return map;
    }

    private static void putChance(Map<String, String> map, String type, String base, String golden) {
        map.put("taming." + type + ".base", base);
        map.put("taming." + type + ".golden", golden);
    }

    private static void putSaddle(Map<String, String> map, String kind, String speed, String jump, String ability) {
        map.put("saddle." + kind + ".speed", speed);
        map.put("saddle." + kind + ".jump", jump);
        map.put("saddle." + kind + ".ability-level", ability);
    }

    private static Map<String, double[]> bounds() {
        Map<String, double[]> map = new LinkedHashMap<>();
        map.put("taming.cooldown-ms", new double[] {0, 60_000});
        for (MountType type : MountType.values()) {
            map.put("taming." + type.id() + ".base", new double[] {0, 100});
            map.put("taming." + type.id() + ".golden", new double[] {0, 100});
        }
        for (SaddleKind kind : new SaddleKind[] {SaddleKind.NORMAL, SaddleKind.GOLD, SaddleKind.DIAMOND}) {
            map.put("saddle." + kind.id() + ".speed", new double[] {0, 10});
            map.put("saddle." + kind.id() + ".jump", new double[] {0, 10});
            map.put("saddle." + kind.id() + ".ability-level", new double[] {0, 3});
        }
        for (String key : DEFAULTS.keySet()) {
            if (key.startsWith("movement.")) {
                map.put(key, new double[] {0, 10});
            }
        }
        map.put("stamina.bee-max", new double[] {1, 10_000});
        map.put("stamina.phantom-max", new double[] {1, 10_000});
        map.put("stamina.gold-multiplier", new double[] {0.1, 10});
        map.put("stamina.diamond-multiplier", new double[] {0.1, 10});
        map.put("stamina.drain-idle", new double[] {0, 100});
        map.put("stamina.drain-moving", new double[] {0, 100});
        map.put("stamina.drain-ascend", new double[] {0, 100});
        map.put("stamina.regen-ground", new double[] {0, 100});
        map.put("stamina.regen-threshold", new double[] {0, 1});
        map.put("passives.horse.atropelo-damage-gold", new double[] {0, 100});
        map.put("passives.horse.atropelo-damage-diamond", new double[] {0, 100});
        map.put("passives.horse.atropelo-radius-gold", new double[] {0, 64});
        map.put("passives.horse.atropelo-radius-diamond", new double[] {0, 64});
        map.put("passives.cow.hunger-chance-gold", new double[] {0, 1});
        map.put("passives.cow.hunger-chance-diamond", new double[] {0, 1});
        map.put("passives.wolf.strength-amplifier-gold", new double[] {0, 10});
        map.put("passives.wolf.strength-amplifier-diamond", new double[] {0, 10});
        map.put("passives.wolf.glow-radius-gold", new double[] {0, 64});
        map.put("passives.wolf.glow-radius-diamond", new double[] {0, 64});
        map.put("passives.phantom.sun-damage", new double[] {0, 100});
        return map;
    }
}
