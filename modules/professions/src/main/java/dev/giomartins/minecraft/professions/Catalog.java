package dev.giomartins.minecraft.professions;

import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import org.bukkit.Material;

/**
 * The fifteen professions, each with TWO abilities: level 10 and level 15.
 *
 * <p>## What changed and why
 *
 * <p>The old catalog had four nodes per trade (10/25/40/50) and ten professions,
 * several of which were mechanics nobody asked for ("walk on water", "+3 reach").
 * The server owner replaced the whole table with fifteen trades, two nodes each
 * and a level ceiling of 30. A node is still a MECHANIC, never an abstract bonus:
 * the description states exactly what the engine does, chance included.
 *
 * <p>## Why the abilities live in code and not a YAML
 *
 * <p>The tools, the blocks and the categories an ability requires are
 * {@link Material} constants. A config file would hold names that age with every
 * game version — a string nobody type-checks. The RATE of XP is configurable (it
 * is a number); the mechanic is not (it is code that has to compile).
 *
 * <p>## Why the ids are stable
 *
 * <p>The id travels to the menu API and comes back in a click. Renaming one
 * orphans everyone who had it, so ids are lowercase and frozen.
 */
public final class Catalog {

    /** The levels at which a trail node unlocks. */
    public static final int[] TRAIL_LEVELS = {10, 15};

    /** One profession and its two-node trail. Immutable, safe to share. */
    public record Profession(
            String id,
            String name,
            String description,
            Material icon,
            List<Ability> trail) {

        /** The abilities unlocked at or below {@code level}, in trail order. */
        public List<Ability> unlocked(int level) {
            return trail.stream().filter(ability -> ability.level() <= level).toList();
        }

        /** The next locked node, or {@code null} at the end of the trail. */
        public Ability next(int level) {
            for (Ability ability : trail) {
                if (ability.level() > level) {
                    return ability;
                }
            }
            return null;
        }
    }

    /** The professions, in menu order — curation, not the hash of a name. */
    private static final Map<String, Profession> MAIN = new LinkedHashMap<>();

    private Catalog() {
    }

    static {
        main("lenhador", "Lenhador", "Extração de madeira e recursos de árvores.",
                Material.IRON_AXE,
                List.of(
                        ability("corte_rapido", 10, "Corte Rápido",
                                "15% mais rápido quebrando madeira com machado.",
                                Material.IRON_AXE, Ability.Effect.WOOD_SPEED),
                        ability("derrubada", 15, "Derrubada",
                                "50% de chance de derrubar a árvore inteira com machado e agachado.",
                                Material.OAK_LOG, Ability.Effect.TREE_FELL)));

        main("minerador", "Minerador", "Mineração e extração de minérios.",
                Material.IRON_PICKAXE,
                List.of(
                        ability("mineracao_rapida", 10, "Mineração Rápida",
                                "15% mais rápido minerando minérios com picareta.",
                                Material.GOLDEN_PICKAXE, Ability.Effect.ORE_SPEED),
                        ability("veio_mine", 15, "Veio Mine",
                                "50% de chance de abrir o veio inteiro com picareta e agachado.",
                                Material.DIAMOND_ORE, Ability.Effect.VEIN_MINE)));

        main("agricultor", "Agricultor", "Cultivo e colheita de plantações e alimentos.",
                Material.WHEAT,
                List.of(
                        ability("colheita_farta", 10, "Colheita Farta",
                                "15% de chance de recurso extra ao colher plantação madura.",
                                Material.WHEAT, Ability.Effect.CROP_EXTRA),
                        ability("replantio", 15, "Replantio",
                                "50% de chance de replantar a plantação ao quebrá-la.",
                                Material.IRON_HOE, Ability.Effect.AUTO_REPLANT)));

        main("pescador", "Pescador", "Pesca de peixes e tesouros aquáticos.",
                Material.FISHING_ROD,
                List.of(
                        ability("anzol_rapido", 10, "Anzol Rápido",
                                "25% mais rápido para fisgar.",
                                Material.FISHING_ROD, Ability.Effect.FISH_SPEED),
                        ability("aguas_raras", 15, "Águas Raras",
                                "5% de chance de um tesouro extra na pesca.",
                                Material.NAUTILUS_SHELL, Ability.Effect.FISH_RARE)));

        main("acougueiro", "Açougueiro", "Abate de animais e obtenção de carnes.",
                Material.BEEF,
                List.of(
                        ability("abate_limpo", 10, "Abate Limpo",
                                "15% de chance de recurso extra ao abater animais.",
                                Material.PORKCHOP, Ability.Effect.ANIMAL_EXTRA),
                        ability("dobro_de_carne", 15, "Dobro de Carne",
                                "25% de chance de dobrar os recursos do abate.",
                                Material.COOKED_BEEF, Ability.Effect.ANIMAL_DOUBLE)));

        main("florista", "Florista", "Coleta de flores e recursos florais.",
                Material.POPPY,
                List.of(
                        ability("buque", 10, "Buquê",
                                "30% de chance de flor extra ao coletar.",
                                Material.DANDELION, Ability.Effect.FLOWER_EXTRA),
                        ability("ima_floral", 15, "Ímã Floral",
                                "O dobro de alcance para coletar itens no chão.",
                                Material.ALLIUM, Ability.Effect.PICKUP_RANGE)));

        main("pastor", "Pastor", "Criação e recursos de animais vivos: lã, leite e ovos.",
                Material.SHEARS,
                List.of(
                        ability("la_extra", 10, "Lã Extra",
                                "25% de chance de lã extra ao tosquiar ovelhas.",
                                Material.WHITE_WOOL, Ability.Effect.SHEAR_EXTRA),
                        ability("tosa_dupla", 15, "Tosa Dupla",
                                "40% de chance de dobrar a lã tosquiada.",
                                Material.SHEEP_SPAWN_EGG, Ability.Effect.SHEAR_DOUBLE)));

        main("cacador", "Caçador", "Combate e caça de criaturas hostis.",
                Material.IRON_SWORD,
                List.of(
                        ability("golpe_selvagem", 10, "Golpe Selvagem",
                                "25% de dano contra criaturas hostis corpo a corpo.",
                                Material.IRON_SWORD, Ability.Effect.MELEE_HOSTILE_DAMAGE),
                        ability("trofeu", 15, "Troféu",
                                "25% de chance de recursos extras ao matar hostis corpo a corpo.",
                                Material.BONE, Ability.Effect.MELEE_HOSTILE_LOOT)));

        main("flecheiro", "Flecheiro", "Combate com arcos e bestas.",
                Material.BOW,
                List.of(
                        ability("tiro_certeiro", 10, "Tiro Certeiro",
                                "25% de dano contra hostis com arco ou besta.",
                                Material.ARROW, Ability.Effect.RANGED_HOSTILE_DAMAGE),
                        ability("cacada_distancia", 15, "Caçada à Distância",
                                "25% de chance de recursos extras ao matar hostis à distância.",
                                Material.SPECTRAL_ARROW, Ability.Effect.RANGED_HOSTILE_LOOT)));

        main("armeiro", "Armeiro", "Fabricação de armaduras e equipamentos de proteção.",
                Material.IRON_CHESTPLATE,
                List.of(
                        ability("economia_couro", 10, "Economia de Couro",
                                "25% de chance de não consumir material ao fabricar armadura.",
                                Material.LEATHER_CHESTPLATE, Ability.Effect.ARMOR_SAVE),
                        ability("armadura_reforcada", 15, "Armadura Reforçada",
                                "Toda armadura craftada sai com +20% de durabilidade e +20% de defesa.",
                                Material.DIAMOND_CHESTPLATE, Ability.Effect.ARMOR_BONUS)));

        main("ferramenteiro", "Ferramenteiro", "Fabricação de ferramentas de mineração, construção e coleta.",
                Material.SMITHING_TABLE,
                List.of(
                        ability("economia_ferramenta", 10, "Economia de Ferramenta",
                                "25% de chance de não consumir material ao fabricar ferramenta.",
                                Material.IRON_PICKAXE, Ability.Effect.TOOL_SAVE),
                        ability("ferramenta_reforcada", 15, "Ferramenta Reforçada",
                                "Toda ferramenta craftada sai com +20% de durabilidade e Eficiência I.",
                                Material.DIAMOND_PICKAXE, Ability.Effect.TOOL_BONUS)));

        main("ferreiro", "Ferreiro", "Fabricação de armas para combate.",
                Material.NETHERITE_SWORD,
                List.of(
                        ability("economia_arma", 10, "Economia de Arma",
                                "25% de chance de não consumir material ao fabricar arma.",
                                Material.DIAMOND_SWORD, Ability.Effect.WEAPON_SAVE),
                        ability("arma_reforcada", 15, "Arma Reforçada",
                                "Toda arma craftada sai com +20% de durabilidade e +20% de dano corpo a corpo.",
                                Material.DIAMOND_SWORD, Ability.Effect.WEAPON_BONUS)));

        main("cozinheiro", "Cozinheiro", "Preparação de alimentos e refeições.",
                Material.COOKED_BEEF,
                List.of(
                        ability("porcao_extra", 10, "Porção Extra",
                                "25% de chance de produzir uma unidade extra de comida.",
                                Material.BREAD, Ability.Effect.FOOD_EXTRA),
                        ability("tempero", 15, "Tempero",
                                "25% de chance de produzir comida com mais fome e saturação.",
                                Material.CAKE, Ability.Effect.FOOD_BETTER)));

        main("alquimista", "Alquimista", "Preparação de poções e misturas alquímicas.",
                Material.BREWING_STAND,
                List.of(
                        ability("ingrediente_economico", 10, "Ingrediente Econômico",
                                "25% de chance de não consumir o ingrediente ao preparar poções.",
                                Material.NETHER_WART, Ability.Effect.BREW_SAVE),
                        ability("pocao_potente", 15, "Poção Potente",
                                "40% de chance de preparar poções com +1 nível e 25% mais duração.",
                                Material.GLOWSTONE_DUST, Ability.Effect.BREW_STRONGER)));

        main("encantador", "Encantador", "Encantamento de equipamentos e livros.",
                Material.ENCHANTING_TABLE,
                List.of(
                        ability("encantamento_economico", 10, "Encantamento Econômico",
                                "25% de chance de gastar menos lápis-lazúli e XP ao encantar.",
                                Material.LAPIS_LAZULI, Ability.Effect.ENCHANT_SAVE),
                        ability("encantamento_superior", 15, "Encantamento Superior",
                                "25% de chance de +1 nível no encantamento, até o teto vanilla.",
                                Material.ENCHANTED_BOOK, Ability.Effect.ENCHANT_PLUS)));
    }

    private static Ability ability(String id, int level, String name, String description,
            Material icon, Ability.Effect effect) {
        return new Ability(id, level, name, description, icon, effect);
    }

    private static void main(String id, String name, String description, Material icon,
            List<Ability> trail) {
        MAIN.put(id, new Profession(id, name, description, icon, trail));
    }

    /**
     * A profession by id. {@code null} for an id the catalog does not know, which
     * callers treat as "no profession" — inventing a default would pick a trade
     * for the player.
     */
    public static Profession mainProfession(String id) {
        if (id == null || id.isBlank()) {
            return null;
        }
        return MAIN.get(id.toLowerCase(Locale.ROOT));
    }

    /** The catalog as it is today, in display order. */
    public static Map<String, Profession> mains() {
        return java.util.Collections.unmodifiableMap(MAIN);
    }
}
