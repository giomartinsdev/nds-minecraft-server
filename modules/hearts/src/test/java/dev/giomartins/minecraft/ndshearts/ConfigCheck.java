package dev.giomartins.minecraft.ndshearts;

import java.io.File;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import org.bukkit.configuration.ConfigurationSection;
import org.bukkit.configuration.file.YamlConfiguration;

/**
 * Self-check of the {@code config.yml} packaged in the jar.
 *
 * <p>## Why this check does NOT use {@code Material} or {@code Registry}
 *
 * Because both require a running server ({@code No RegistryAccess implementation
 * found} outside Paper). A check that only runs with the game running does not catch the error
 * before deploy, which is the point. So it validates the TEXT: the schema and the
 * references that, when missing, make a heart exist and do nothing.
 *
 * <p>## The two rules that avoid a boring catalog
 *
 * Repeated passive and repeated cast are REJECTED. It was the real problem: seven
 * hearts gave "não toma dano de queda" and the player felt they collected the same
 * heart seven times.
 *
 * <pre>
 *   java -cp "target/test-classes:target/classes:$(cat target/cp.txt)" \
 *       dev.giomartins.minecraft.ndshearts.ConfigCheck src/main/resources/config.yml
 * </pre>
 */
public final class ConfigCheck {

    public static void main(String[] args) {
        File file = args.length > 0 ? new File(args[0]) : new File("src/main/resources/config.yml");
        YamlConfiguration cfg = YamlConfiguration.loadConfiguration(file);

        ConfigurationSection root = cfg.getConfigurationSection("hearts");
        ok(root != null && !root.getKeys(false).isEmpty(), "config.yml tem seções em `hearts:`");

        Set<String> kinds = new HashSet<>(root.getKeys(false));
        Set<String> passives = new HashSet<>();
        Set<String> casts = new HashSet<>();
        int mobKills = 0;
        int encounters = 0;
        int useItems = 0;
        int crafts = 0;
        int passiveCount = 0;
        int effectCount = 0;

        for (String kind : kinds) {
            ConfigurationSection s = root.getConfigurationSection(kind);
            ok(s != null, kind + ": seção válida");
            ok(!s.getString("name", "").isBlank(), kind + ": name presente");
            ok(s.getString("icon", "").matches("[A-Z_]+"), kind + ": icon em CAIXA_ALTA");
            ok(s.getInt("hearts", 0) >= 1, kind + ": hearts >= 1");

            ConfigurationSection acquire = s.getConfigurationSection("acquire");
            ok(acquire != null, kind + ": acquire presente");
            String type = acquire.getString("type", "");
            if (type.equals("mob_kill")) {
                ok(acquire.getString("entity", "").matches("[A-Z_]+"),
                        kind + ": acquire.entity em CAIXA_ALTA");
                ok(acquire.getInt("count", 0) >= 1, kind + ": acquire.count >= 1");
                mobKills++;
            } else if (type.equals("encounter")) {
                ok(acquire.getString("entity", "").matches("[A-Z_]+"),
                        kind + ": acquire.entity em CAIXA_ALTA");
                double chance = acquire.getDouble("chance", 0);
                ok(chance > 0 && chance <= 1, kind + ": acquire.chance entre 0 e 1");
                String source = acquire.getString("source", "wild");
                ok(source.equals("wild") || source.equals("any"),
                        kind + ": acquire.source deve ser wild ou any (era '" + source + "')");
                encounters++;
            } else if (type.equals("use_item")) {
                ok(acquire.getString("item", "").matches("[A-Z_]+"),
                        kind + ": acquire.item em CAIXA_ALTA");
                ok(acquire.getInt("count", 1) >= 1, kind + ": acquire.count >= 1");
                useItems++;
            } else if (type.equals("craft")) {
                checkRecipe(kind, s.getConfigurationSection("recipe"));
                crafts++;
            } else {
                throw new AssertionError(kind + ": acquire.type deve ser encounter, mob_kill,"
                        + " use_item ou craft (era '" + type + "')");
            }

            // ONE passive, and never the same on two hearts.
            List<String> own = s.getStringList("passive");
            ok(!own.isEmpty(), kind + ": ao menos uma passiva");
            for (String passive : own) {
                ok(passive.matches("[a-z_]+"), kind + ": passive '" + passive + "' em minúsculas");
                ok(Abilities.known(passive), kind + ": passiva conhecida ('" + passive + "')");
                ok(passives.add(passive), kind + ": passiva '" + passive
                        + "' repetida (já usada em outro coração)");
                passiveCount++;
            }

            // ONE cast, and never the same on two hearts.
            ConfigurationSection cast = s.getConfigurationSection("cast");
            ok(cast != null, kind + ": cast presente (todo coração tem botão)");
            String castId = cast.getString("type", "");
            ok(Casts.known(castId), kind + ": cast conhecido ('" + castId + "')");
            ok(casts.add(castId), kind + ": cast '" + castId
                    + "' repetido (já usado em outro coração)");
            ok(cast.getInt("cooldown", 0) >= 5, kind + ": cast.cooldown >= 5 segundos");
            for (Map<?, ?> fx : cast.getMapList("effects")) {
                ok(Casts.knownEffect(String.valueOf(fx.get("type"))),
                        kind + ": efeito de cast conhecido ('" + fx.get("type") + "')");
            }

            int actives = checkEffects(kind, s.getMapList("on_hit"), Heart.ON_HIT)
                    + checkEffects(kind, s.getMapList("on_crit"), Heart.ON_HIT)
                    + checkEffects(kind, s.getMapList("on_damaged"), Heart.ON_DAMAGED);
            ok(actives > 0, kind + ": ao menos um efeito ativo");
            effectCount += actives;
        }

        ok(mobKills + encounters + useItems + crafts == kinds.size(),
                "todo coração tem uma origem (encounter, PvE, item ou craft)");

        System.out.println("ConfigCheck OK: " + kinds.size() + " corações ("
                + encounters + " por encounter, " + mobKills + " por morte, "
                + useItems + " por item, " + crafts + " por craft, "
                + passiveCount + " passivas únicas, " + casts.size() + " casts únicos, "
                + effectCount + " efeitos ativos)");
    }

    /**
     * Bench recipe: 1–3 rows, equal widths, every character with a
     * material, and no trailing space (it is a silent error: the grid
     * looks right and does not match).
     */
    private static void checkRecipe(String kind, ConfigurationSection recipe) {
        ok(recipe != null, kind + ": acquire 'craft' exige `recipe`");
        List<String> shape = recipe.getStringList("shape");
        ok(!shape.isEmpty() && shape.size() <= 3, kind + ": recipe.shape com 1–3 linhas");
        int width = shape.get(0).length();
        ok(width >= 1 && width <= 3, kind + ": recipe com 1–3 colunas");
        for (String row : shape) {
            ok(row.length() == width, kind + ": linhas da receita com larguras diferentes");
        }
        ConfigurationSection keys = recipe.getConfigurationSection("keys");
        ok(keys != null && !keys.getKeys(false).isEmpty(), kind + ": recipe.keys presente");
        for (String row : shape) {
            for (char c : row.toCharArray()) {
                if (c == ' ') {
                    continue;
                }
                ok(keys.isString(String.valueOf(c)),
                        kind + ": receita usa '" + c + "' sem material em recipe.keys");
            }
        }
    }

    private static int checkEffects(String kind, List<Map<?, ?>> raw, Set<String> known) {
        for (Map<?, ?> m : raw) {
            String type = String.valueOf(m.get("type")).toLowerCase();
            ok(known.contains(type), kind + ": efeito conhecido ('" + type + "')");
            Object chance = m.get("chance");
            if (chance instanceof Number n) {
                ok(n.doubleValue() >= 0 && n.doubleValue() <= 1,
                        kind + ": chance de '" + type + "' entre 0 e 1");
            }
        }
        return raw.size();
    }

    private static void ok(boolean condition, String what) {
        if (!condition) {
            throw new AssertionError(what);
        }
    }
}
