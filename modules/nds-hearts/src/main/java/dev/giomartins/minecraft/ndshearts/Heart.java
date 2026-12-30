package dev.giomartins.minecraft.ndshearts;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.configuration.ConfigurationSection;
import org.bukkit.potion.PotionEffectType;

/**
 * A catalog entry, read from {@code config.yml}.
 *
 * <p>Catalog is DATA, not a class: adding a heart is a section in YAML. The
 * code never needs to know that "creeper" exists.
 *
 * <p>## What a heart is now
 *
 * There is no item. A heart is OWNERSHIP: whoever has it, has it — always active. Each one
 * is worth {@link #hearts()} hearts of health (1 = +2 HP) and carries:
 *
 * <ul>
 *   <li>{@link #potions()} — infinite potion passives (resistance, night
 *       vision, slow falling...), applied in {@code applyState};
 *   <li>{@link #abilities()} — code passives (climb walls, teleport,
 *       feel no hunger...), run by {@link PassiveListener};
 *   <li>{@link #onHit()} / {@link #onDamaged()} / {@link #onCrit()} — combat
 *       effects with a chance.
 * </ul>
 */
record Heart(
        String kind,
        String name,
        Material icon,
        int hearts,
        List<String> lore,
        Acquire acquire,
        List<Effect> onHit,
        List<Effect> onDamaged,
        List<Effect> onCrit,
        List<PotionEffectType> potions,
        List<String> abilities,
        String cast,
        List<CastEffect> castEffects,
        int castCooldown,
        Integer castHeal,
        String castWorld,
        Recipe recipe) {

    /**
     * How the heart is acquired.
     *
     * <p>{@code ENCOUNTER} is the "Pokémon" model: each mob kill rolls a
     * {@link #chance()} that the heart drops directly as ownership (no item on the ground).
     * {@code anySource} allows spawner/egg/`/summon` — only hearts of mobs that
     * do not exist in the overworld use this, otherwise the acquisition would be impossible.
     *
     * <p>{@code MOB_KILL} (counter) and {@code USE_ITEM}/{@code CRAFT} remain
     * accepted by the schema for old configs; the new catalog no longer uses them.
     */
    record Acquire(String type, String entity, int count, Material item,
            double chance, boolean anySource) {
        static final String MOB_KILL = "mob_kill";
        static final String USE_ITEM = "use_item";
        static final String CRAFT = "craft";
        static final String ENCOUNTER = "encounter";

        boolean encounter() {
            return ENCOUNTER.equals(type);
        }
    }

    /**
     * The crafting table recipe for a craftable heart.
     *
     * <p>{@code shape} is the 1–3 grid rows, each the same width and
     * at most 3 characters; space is empty. {@code keys} binds each character to
     * a material. All vanilla materials on purpose: a recipe with a custom item
     * from another plugin becomes an invisible dependency.
     */
    record Recipe(List<String> shape, Map<Character, Material> keys) {
    }

    /**
     * A combat effect.
     *
     * <p>The fields are deliberately a superset: each {@code type} uses
     * only the ones that make sense ({@code chance}, {@code ticks}, {@code amplifier},
     * {@code power}, {@code amount}). An effect with an extra field is ignored, not
     * an error — so the YAML of a new heart does not need a rigid schema.
     */
    record Effect(String type, double chance, int ticks, int amplifier, double power, double amount) {
        boolean rolls() {
            return Math.random() < chance;
        }
    }

    /**
     * A CAST effect (the heart button: F on PC, 3 sneaks on mobile).
     *
     * <p>Reuses the same combat {@code type}s where it makes sense, and
     * {@code self} says whether the potion lands on the player (Buff) or on the target
     * ahead/around. {@code radius} 0 = only the target ahead.
     */
    record CastEffect(String type, int ticks, int amplifier, double amount, double radius,
            boolean self) {
    }

    /** "I hit" effects (and the crit, which is the same target). */
    static final Set<String> ON_HIT =
            Set.of("fire", "slow", "poison", "wither", "levitation", "mining_fatigue",
                    "blindness", "weakness", "nausea", "hunger", "darkness", "glowing",
                    "explosion", "knockback", "damage", "heal", "lifesteal");

    /** "I took damage" effects. */
    static final Set<String> ON_DAMAGED =
            Set.of("dodge", "deflect", "reflect_fire", "heal", "thorns", "ink");

    static Heart parse(String kind, ConfigurationSection s) {
        Material icon = material(s.getString("icon", "NETHER_STAR"), kind);
        int hearts = Math.max(1, s.getInt("hearts", 1));

        ConfigurationSection castSection = s.getConfigurationSection("cast");
        String cast = null;
        int castCooldown = 30;
        Integer castHeal = null;
        String castWorld = null;
        if (castSection == null) {
            warn(kind + ": sem `cast` — o coração não tem botão (F/3 agachadas)");
        } else {
            cast = castSection.getString("type", "").toLowerCase(Locale.ROOT).trim();
            if (!Casts.known(cast)) {
                warn(kind + ": cast desconhecido '" + cast + "' (ignorado)");
                cast = null;
            }
            castCooldown = Math.max(5, castSection.getInt("cooldown", 30));
            castHeal = castSection.isSet("heal") ? castSection.getInt("heal") : null;
            castWorld = castSection.getString("world");
        }

        List<String> abilities = new ArrayList<>();
        List<PotionEffectType> potions = new ArrayList<>();
        for (String id : s.getStringList("passive")) {
            String clean = id.toLowerCase(Locale.ROOT).trim();
            if (clean.isEmpty()) {
                continue;
            }
            if (!Abilities.known(clean)) {
                warn(kind + ": passivo desconhecido '" + clean + "' (ignorado)");
                continue;
            }
            if (Abilities.custom(clean)) {
                abilities.add(clean);
                continue;
            }
            PotionEffectType type = potion(clean);
            if (type == null) {
                warn(kind + ": poção passiva '" + clean + "' não existe nesta versão (ignorada)");
                continue;
            }
            potions.add(type);
        }

        return new Heart(
                kind.toLowerCase(Locale.ROOT),
                s.getString("name", kind),
                icon,
                hearts,
                List.copyOf(s.getStringList("lore")),
                acquire(kind, s.getConfigurationSection("acquire")),
                effects(kind, s.getMapList("on_hit"), ON_HIT),
                effects(kind, s.getMapList("on_damaged"), ON_DAMAGED),
                effects(kind, s.getMapList("on_crit"), ON_HIT),
                List.copyOf(potions),
                List.copyOf(abilities),
                cast,
                castEffects(kind, castSection),
                castCooldown,
                castHeal,
                castWorld,
                recipe(kind, s.getConfigurationSection("recipe")));
    }

    /** Is it the code ability {@code id}? Used by the listeners. */
    boolean has(String id) {
        return abilities.contains(id);
    }

    /**
     * The recipe, if YAML declares one. {@code null} = heart not craftable.
     *
     * <p>An error in the recipe (nonexistent material, character without a key) becomes a warning and
     * a {@code null} recipe: the heart still exists, it is just not craftable.
     * A broken recipe must not take down the whole catalog.
     */
    private static Recipe recipe(String kind, ConfigurationSection s) {
        if (s == null) {
            return null;
        }
        List<String> shape = new ArrayList<>();
        for (String row : s.getStringList("shape")) {
            String clean = row == null ? "" : row;
            if (clean.isEmpty() || clean.length() > 3) {
                warn(kind + ": linha de receita inválida '" + clean + "' (1–3 chars)");
                return null;
            }
            shape.add(clean);
        }
        if (shape.isEmpty() || shape.size() > 3) {
            warn(kind + ": receita precisa de 1–3 linhas");
            return null;
        }
        int width = shape.get(0).length();
        for (String row : shape) {
            if (row.length() != width) {
                warn(kind + ": linhas da receita com larguras diferentes");
                return null;
            }
        }

        Map<Character, Material> keys = new LinkedHashMap<>();
        ConfigurationSection keySection = s.getConfigurationSection("keys");
        if (keySection != null) {
            for (String raw : keySection.getKeys(false)) {
                if (raw.length() != 1) {
                    warn(kind + ": chave de receita '" + raw + "' deve ter 1 caractere");
                    return null;
                }
                Material m = Material.matchMaterial(
                        String.valueOf(keySection.getString(raw, "")).toUpperCase(Locale.ROOT));
                if (m == null || m.isAir()) {
                    warn(kind + ": material de receita '" + raw + "' não existe");
                    return null;
                }
                keys.put(raw.charAt(0), m);
            }
        }

        // Every character used in the grid needs a material; space is empty.
        for (String row : shape) {
            for (char c : row.toCharArray()) {
                if (c != ' ' && !keys.containsKey(c)) {
                    warn(kind + ": receita usa '" + c + "' sem material em `keys`");
                    return null;
                }
            }
        }
        return new Recipe(List.copyOf(shape), Map.copyOf(keys));
    }

    private static Acquire acquire(String kind, ConfigurationSection s) {
        if (s == null) {
            warn(kind + ": sem `acquire` — o coração nunca é conquistado");
            return new Acquire(Acquire.MOB_KILL, "PIG", 1, null, 1.0, true);
        }
        String type = s.getString("type", Acquire.MOB_KILL).toLowerCase(Locale.ROOT);
        if (type.equals(Acquire.USE_ITEM)) {
            // `count` exists to tell a handful from a whole stack:
            // 2 creeper heads cannot be worth the same as 1 compass.
            return new Acquire(type, null, Math.max(1, s.getInt("count", 1)),
                    material(s.getString("item"), kind), 1.0, true);
        }
        if (type.equals(Acquire.CRAFT)) {
            // Craftable: there is no mob or "use" material — ownership comes from the item
            // the bench produces (see HeartItems).
            return new Acquire(type, null, 1, null, 1.0, true);
        }
        if (type.equals(Acquire.ENCOUNTER)) {
            String entity = s.getString("entity", "PIG").toUpperCase(Locale.ROOT);
            double chance = clamp(s.getDouble("chance", 0.001));
            String source = s.getString("source", "wild");
            boolean anySource = "any".equalsIgnoreCase(
                    source == null ? "wild" : source.trim());
            return new Acquire(Acquire.ENCOUNTER, entity, 1, null, chance, anySource);
        }
        String entity = s.getString("entity", "PIG").toUpperCase(Locale.ROOT);
        int count = Math.max(1, s.getInt("count", 1));
        return new Acquire(Acquire.MOB_KILL, entity, count, null, 1.0, true);
    }

    private static List<Effect> effects(String kind, List<Map<?, ?>> raw, Set<String> known) {
        List<Effect> out = new ArrayList<>();
        for (Map<?, ?> m : raw) {
            String type = String.valueOf(m.get("type")).toLowerCase(Locale.ROOT);
            if (!known.contains(type)) {
                warn(kind + ": efeito desconhecido '" + type + "' (ignorado)");
                continue;
            }
            out.add(new Effect(
                    type,
                    clamp(num(m.get("chance"), 1.0)),
                    (int) num(m.get("ticks"), 60),
                    (int) num(m.get("amplifier"), 0),
                    num(m.get("power"), 1.0),
                    num(m.get("amount"), 0)));
        }
        return List.copyOf(out);
    }

    /**
     * A cast's effects. Same ids as combat where it makes sense.
     *
     * <p>{@code self: true} is a buff on the player; without it the effect lands on the target
     * around ({@code radius}) or ahead.
     */
    private static List<CastEffect> castEffects(String kind, ConfigurationSection cast) {
        if (cast == null) {
            return List.of();
        }
        List<CastEffect> out = new ArrayList<>();
        for (Map<?, ?> m : cast.getMapList("effects")) {
            String type = String.valueOf(m.get("type")).toLowerCase(Locale.ROOT);
            if (!Casts.knownEffect(type)) {
                warn(kind + ": efeito de cast desconhecido '" + type + "' (ignorado)");
                continue;
            }
            Object self = m.get("self");
            out.add(new CastEffect(
                    type,
                    (int) num(m.get("ticks"), 60),
                    (int) num(m.get("amplifier"), 0),
                    num(m.get("amount"), 0),
                    num(m.get("radius"), 0),
                    self instanceof Boolean b ? b : false));
        }
        return List.copyOf(out);
    }

    static PotionEffectType potion(String raw) {
        if (raw == null || raw.isBlank()) {
            return null;
        }
        String id = raw.toLowerCase(Locale.ROOT).replace("minecraft:", "").replace(' ', '_');
        return Registry.EFFECT.get(NamespacedKey.minecraft(id));
    }

    private static Material material(String raw, String kind) {
        Material m = raw == null ? null : Material.matchMaterial(raw.toUpperCase(Locale.ROOT));
        if (m == null || m.isAir()) {
            warn(kind + ": ícone '" + raw + "' não existe — usando NETHER_STAR");
            return Material.NETHER_STAR;
        }
        return m;
    }

    private static double num(Object value, double fallback) {
        if (value instanceof Number n) {
            return n.doubleValue();
        }
        if (value instanceof String s) {
            try {
                return Double.parseDouble(s);
            } catch (NumberFormatException ignored) {
                return fallback;
            }
        }
        return fallback;
    }

    private static double clamp(double chance) {
        return Math.max(0, Math.min(1, chance));
    }

    private static void warn(String message) {
        java.util.logging.Logger.getLogger("NDSHearts").warning(message);
    }
}
