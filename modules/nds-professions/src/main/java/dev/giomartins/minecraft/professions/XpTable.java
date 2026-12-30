package dev.giomartins.minecraft.professions;

import java.util.ArrayList;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;

/**
 * What each activity pays, per profession — the server owner's XP table.
 *
 * <p>## Why a table and not a formula
 *
 * <p>The rate is not one number per profession any more: a miner earns 2 for
 * stone, 3 for coal, 4 for iron and 5 for diamond. The numbers came as a table
 * and the menu has to show them, so they live as a table here.
 *
 * <p>## Why the admin can change it
 *
 * <p>The owner asked for the ability to NERF a trade without recompiling. Every
 * row below is only the DEFAULT: an override is stored in API/Postgres
 * ({@code xp.<profession>.<activity>}) and falls back to the offline SQLite
 * file only when no API is configured; it is read through
 * {@link Professions#xp}. The admin verbs are in {@link ProfActions}
 * ({@code /ndsa profissao xp ...}).
 *
 * <p>## Why the keys are stable
 *
 * <p>The key travels in the menu portrait and in the admin command, not in the
 * database of players. Renaming one would make an override stop applying, so the
 * keys are frozen lowercase; the label can change freely.
 *
 * <p>## Why the labels are the player's words
 *
 * <p>"por carvão ou cobre" is what the catalog prints. A key like
 * {@code carvao_cobre} is the admin's handle, never a sentence.
 */
final class XpTable {

    /** One line of the table: a stable key, the player's words, the default XP. */
    record Activity(String key, String label, int xp) {
    }

    private static final Map<String, List<Activity>> TABLE = new LinkedHashMap<>();

    private XpTable() {
    }

    static {
        put("lenhador",
                a("tronco", "por tronco", 2));

        put("minerador",
                a("pedra", "por pedra ou deepslate", 2),
                a("carvao_cobre", "por carvão ou cobre", 3),
                a("ferro_ouro", "por ferro, ouro, redstone, lápis ou quartzo", 4),
                a("diamante_esmeralda", "por diamante ou esmeralda", 5),
                a("detritos", "por detrito ancestral", 10));

        put("agricultor",
                a("colheita", "por colheita", 2));

        put("pescador",
                a("peixe", "por peixe", 2),
                a("tesouro", "por tesouro", 3),
                a("lixo", "por lixo", 1));

        put("acougueiro",
                a("galinha_porco", "por galinha ou porco", 5),
                a("ovelha_vaca", "por ovelha ou vaca", 10));

        put("florista",
                a("flor", "por flor", 6),
                a("mel", "por mel colhido", 6),
                a("cogumelo", "por cogumelo", 3));

        put("pastor",
                a("la", "por lã tosquiada", 6),
                a("cria", "por animal criado", 12),
                a("leite", "por leite ordenhado", 4),
                a("ovo", "por ovo recolhido", 2));

        for (String combat : List.of("cacador", "flecheiro")) {
            put(combat,
                    a("overworld", "por monstro do Overworld", 5),
                    a("nether", "por monstro do Nether", 10),
                    a("end", "por monstro do End", 15));
        }

        put("armeiro",
                a("couro", "por armadura de couro", 10),
                a("ferro", "por armadura de ferro", 20),
                a("ouro", "por armadura de ouro", 50),
                a("diamante", "por armadura de diamante", 100),
                a("netherite", "por armadura de netherite", 200));

        put("ferramenteiro",
                a("madeira", "por ferramenta de madeira", 10),
                a("ferro", "por ferramenta de ferro", 20),
                a("ouro", "por ferramenta de ouro", 50),
                a("diamante", "por ferramenta de diamante", 100),
                a("netherite", "por ferramenta de netherite", 200));

        put("ferreiro",
                a("madeira", "por arma de madeira", 10),
                a("ferro", "por arma, escudo ou flecha", 20),
                a("ouro", "por arma de ouro", 50),
                a("diamante", "por arma de diamante", 100),
                a("netherite", "por arma de netherite", 200),
                // Fighting with a weapon is the trade's OTHER half: a smith who
                // only crafts is a shop, not a fighter. The kill pays the
                // Ferreiro by dimension, like the Cacador's rows, at a lower
                // rate because a mob dies far more often than an ingot is spent.
                a("overworld", "por abate com arma no Overworld", 3),
                a("nether", "por abate com arma no Nether", 6),
                a("end", "por abate com arma no End", 9));

        put("cozinheiro",
                a("craft", "por comida feita no craft", 2),
                a("forno", "por comida assada", 5));

        put("alquimista",
                a("fungo", "por fungo do Nether", 50),
                // The potion is the trade's product: every brew the stand finishes
                // pays, even without the Nether. It is the leveling path for those without
                // blaze powder nem nether wart.
                a("pocao", "por poção preparada", 25),
                // The witch is the only source of potion ingredients in the Overworld
                // that does not depend on a farm: glowstone, redstone, sugar, eye.
                a("bruxa", "por bruxa derrotada", 15),
                // Potion ingredient that is NOT cane or wart (glowstone,
                // redstone, gunpowder, glistering melon, golden carrot...).
                a("ingrediente", "por ingrediente de poção", 5),
                // Cane is renewable by the stack: the owner asked for 2, not 5.
                a("cana", "por cana-de-açúcar", 2));

        put("encantador",
                a("mesa", "por encantamento na mesa", 10),
                a("bigorna", "por fusão na bigorna", 20));
    }

    private static Activity a(String key, String label, int xp) {
        return new Activity(key, label, xp);
    }

    private static void put(String professionId, Activity... activities) {
        TABLE.put(professionId, List.of(activities));
    }

    /** The rows of one profession, in table order (empty for an unknown id). */
    static List<Activity> activities(String professionId) {
        List<Activity> rows = TABLE.get(normalize(professionId));
        return rows == null ? List.of() : rows;
    }

    /** The row, or {@code null} when the profession has no such activity. */
    static Activity find(String professionId, String activityKey) {
        for (Activity activity : activities(professionId)) {
            if (activity.key().equals(normalize(activityKey))) {
                return activity;
            }
        }
        return null;
    }

    /** The default XP of a row, or 0 when it does not exist. */
    static int defaultXp(String professionId, String activityKey) {
        Activity activity = find(professionId, activityKey);
        return activity == null ? 0 : activity.xp();
    }

    /** Every profession id that has XP rows, in table order. */
    static List<String> professions() {
        return Collections.unmodifiableList(new ArrayList<>(TABLE.keySet()));
    }

    static String normalize(String value) {
        return value == null ? "" : value.toLowerCase(Locale.ROOT).trim();
    }
}
