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
 * Uma entrada do catálogo, lida do {@code config.yml}.
 *
 * <p>Catálogo é DADO, não classe: adicionar coração é uma seção no YAML. O
 * código nunca precisa saber que "creeper" existe.
 *
 * <p>## O que um coração é agora
 *
 * Não existe item. Um coração é POSSE: quem tem, tem — sempre ativo. Cada um
 * vale {@link #hearts()} corações de vida (1 = +2 HP) e carrega:
 *
 * <ul>
 *   <li>{@link #potions()} — passivas de poção infinita (resistência, visão
 *       noturna, queda lenta...), aplicadas em {@code applyState};
 *   <li>{@link #abilities()} — passivas de código (escalar parede, teleportar,
 *       não sentir fome...), executadas pelo {@link PassiveListener};
 *   <li>{@link #onHit()} / {@link #onDamaged()} / {@link #onCrit()} — efeitos de
 *       combate com chance.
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
     * Como o coração é conquistado.
     *
     * <p>{@code ENCOUNTER} é o modelo "Pokémon": cada abate do mob rola uma
     * {@link #chance()} de o coração cair direto como posse (sem item no chão).
     * {@code anySource} libera spawner/ovo/`/summon` — só os corações de mobs que
     * não existem no overworld usam isso, senão a conquista seria impossível.
     *
     * <p>{@code MOB_KILL} (contador) e {@code USE_ITEM}/{@code CRAFT} continuam
     * aceitos pelo schema para configs antigas; o catálogo novo não usa mais.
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
     * A receita de bancada de um coração craftável.
     *
     * <p>{@code shape} são as 1–3 linhas da grade, cada uma com o mesmo tamanho e
     * no máximo 3 caracteres; espaço é vazio. {@code keys} liga cada caractere a
     * um material. Tudo material do vanilla de propósito: receita com item
     * customizado de outro plugin vira dependência invisível.
     */
    record Recipe(List<String> shape, Map<Character, Material> keys) {
    }

    /**
     * Um efeito de combate.
     *
     * <p>Os campos são deliberadamente um superconjunto: cada {@code type} usa
     * só os que fazem sentido ({@code chance}, {@code ticks}, {@code amplifier},
     * {@code power}, {@code amount}). Um efeito com campo a mais é ignorado, não
     * é erro — assim o YAML de um coração novo não precisa de schema rígido.
     */
    record Effect(String type, double chance, int ticks, int amplifier, double power, double amount) {
        boolean rolls() {
            return Math.random() < chance;
        }
    }

    /**
     * Um efeito do CAST (o botão do coração: F no PC, 3 agachadas no celular).
     *
     * <p>Reusa os mesmos {@code type} de combate onde faz sentido, e
     * {@code self} diz se a poção cai no próprio jogador (Buff) ou no alvo à
     * frente/em volta. {@code radius} 0 = só o alvo à frente.
     */
    record CastEffect(String type, int ticks, int amplifier, double amount, double radius,
            boolean self) {
    }

    /** Efeitos de "eu acertei" (e do crítico, que é o mesmo alvo). */
    static final Set<String> ON_HIT =
            Set.of("fire", "slow", "poison", "wither", "levitation", "mining_fatigue",
                    "blindness", "weakness", "nausea", "hunger", "darkness", "glowing",
                    "explosion", "knockback", "damage", "heal", "lifesteal");

    /** Efeitos de "eu levei dano". */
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

    /** É a habilidade de código {@code id}? Usada pelos listeners. */
    boolean has(String id) {
        return abilities.contains(id);
    }

    /**
     * A receita, se o YAML declarar uma. {@code null} = coração não craftável.
     *
     * <p>Erro na receita (material inexistente, caractere sem chave) vira aviso e
     * receita {@code null}: o coração continua existindo, só não é craftável.
     * Receita quebrada não pode derrubar o catálogo inteiro.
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

        // Todo caractere usado na grade precisa de material; espaço é vazio.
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
            // `count` existe para diferenciar um punhado de um stack inteiro:
            // 2 cabeças de creeper não podem valer o mesmo que 1 bússola.
            return new Acquire(type, null, Math.max(1, s.getInt("count", 1)),
                    material(s.getString("item"), kind), 1.0, true);
        }
        if (type.equals(Acquire.CRAFT)) {
            // Craftável: não há mob nem material de "uso" — a posse vem do item
            // que a bancada produz (ver HeartItems).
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
     * Os efeitos de um cast. Mesmos ids do combate onde faz sentido.
     *
     * <p>{@code self: true} é buff no jogador; sem ele o efeito cai no alvo em
     * volta ({@code radius}) ou à frente.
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
