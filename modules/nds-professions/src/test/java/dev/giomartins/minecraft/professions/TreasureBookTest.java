package dev.giomartins.minecraft.professions;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.util.Map;
import java.util.Set;
import java.util.TreeSet;
import java.util.concurrent.ThreadLocalRandom;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

/**
 * The Pescador's treasure book, checked without a running server.
 *
 * <p>## The bug these pin down
 *
 * <p>The treasure used to hand out {@code new ItemStack(Material.ENCHANTED_BOOK)}:
 * a real item, but with NO stored enchantment. The client draws a book with no
 * enchantment line and the anvil rejects it ("Couldn't find a compatible
 * enchantment"), so the "rare treasure" of the fisherman was worthless. The fix
 * stores an enchantment in the book, and the table below is the contract.
 *
 * <p>## Why the levels are randomized, with a ceiling
 *
 * <p>The first version of the table was level I only. The fishermen read that as
 * a bug: the rare prize of the trade paid the same as the first villager trade,
 * at every profession level. The book now rolls a level between I and a
 * ceiling that follows the profession — level 15–16 (the node itself and just
 * above) rolls I, 17–18 rolls up to II, 19 and above rolls up to III — and the
 * ceiling is three, never a free Fortune V.
 *
 * <p>The table still never carries the other endgame keys (Fortune, Silk
 * Touch, Infinity, the mace enchants): a book is worth the anvil copy stack it
 * replaces, and the fisherman prints one every ~220 catches. The owner asked
 * for Mending to be included like a normal book, so it sits at level I in the
 * same pool; the custom treasure only rolls in open water, matching vanilla.
 *
 * <p>## Why plain JUnit
 *
 * <p>The registry of enchantments only exists on a running server, so the book
 * itself cannot be built here. What CAN be pinned is the data the build reads:
 * vanilla keys (a typo silently degrades to a plain book), the vanilla ceiling
 * per key, and no curses. That is exactly the part a refactor breaks
 * unnoticed.
 */
class TreasureBookTest {

    /** Every key the treasure may use; all exist in vanilla. */
    private static final Set<String> VANILLA_KEYS = Set.of(
            "unbreaking", "efficiency", "protection", "sharpness", "power",
            "respiration", "depth_strider", "aqua_affinity", "feather_falling",
            "projectile_protection", "fire_protection", "blast_protection",
            "smite", "bane_of_arthropods", "looting", "knockback", "lure",
            "luck_of_the_sea", "loyalty", "impaling", "mending");

    /** The vanilla max level of each key, straight from the game. */
    private static final Map<String, Integer> VANILLA_MAX_LEVEL = Map.ofEntries(
            Map.entry("unbreaking", 3),
            Map.entry("efficiency", 5),
            Map.entry("protection", 4),
            Map.entry("sharpness", 5),
            Map.entry("power", 5),
            Map.entry("respiration", 3),
            Map.entry("depth_strider", 3),
            Map.entry("aqua_affinity", 1),
            Map.entry("feather_falling", 4),
            Map.entry("projectile_protection", 4),
            Map.entry("fire_protection", 4),
            Map.entry("blast_protection", 4),
            Map.entry("smite", 5),
            Map.entry("bane_of_arthropods", 5),
            Map.entry("looting", 3),
            Map.entry("knockback", 2),
            Map.entry("lure", 3),
            Map.entry("luck_of_the_sea", 3),
            Map.entry("loyalty", 3),
            Map.entry("impaling", 5),
            Map.entry("mending", 1));

    /**
     * What a fishing book must NEVER carry: the enchants whose whole price is
     * the grind. Silk Touch/Fortune/Infinity are villager or structure loot,
     * and the mace enchants are 1.21 endgame. A book is worth the copy stack it
     * replaces; handing these out for a rod would collapse the book market.
     *
     * <p>Mending used to be on this list; the owner chose to include it as a
     * normal row in the open-water treasure table.
     */
    private static final Set<String> ENDGAME_KEYS = Set.of(
            "silk_touch", "fortune", "infinity", "multishot",
            "channeling", "riptide", "flame", "density", "breach", "wind_burst");

    @Test
    @DisplayName("the treasure book pool is not empty")
    void poolIsNotEmpty() {
        assertFalse(AbilityEngine.TREASURE_BOOKS.isEmpty(),
                "sem livros na tabela, o tesouro voltaria a ser um livro vazio");
    }

    @Test
    @DisplayName("every rolled key is a vanilla enchantment, never a typo")
    void keysAreVanilla() {
        for (AbilityEngine.TreasureBook spec : AbilityEngine.TREASURE_BOOKS) {
            assertNotNull(spec.id());
            assertFalse(spec.id().isBlank(), "id vazio nunca resolve no registry");
            assertFalse(spec.id().contains(":"),
                    "o registry resolve sem namespace: " + spec.id());
            assertEqualsLowercase(spec.id());
            assertTrue(VANILLA_KEYS.contains(spec.id()),
                    "chave desconhecida (typo?) seria descartada em silêncio: " + spec.id());
        }
    }

    @Test
    @DisplayName("no curse ever rolls from a treasure")
    void noCurses() {
        for (AbilityEngine.TreasureBook spec : AbilityEngine.TREASURE_BOOKS) {
            assertFalse(spec.id().contains("curse"),
                    "presente não é praga: " + spec.id());
        }
    }

    @Test
    @DisplayName("o tesouro nunca entrega encantamento de fim de jogo, exceto Mending")
    void treasureIsEntryLevelOnly() {
        for (AbilityEngine.TreasureBook spec : AbilityEngine.TREASURE_BOOKS) {
            assertFalse(ENDGAME_KEYS.contains(spec.id()),
                    "livro de tesouro não pode imprimir o endgame: " + spec.id());
        }
    }

    @Test
    @DisplayName("Mending entra como livro normal da tabela, sempre nível I")
    void mendingIsANormalRow() {
        long rows = AbilityEngine.TREASURE_BOOKS.stream()
                .filter(spec -> spec.id().equals("mending"))
                .count();
        assertEquals(1, rows, "Mending precisa aparecer exatamente uma vez na tabela");
        AbilityEngine.TreasureBook mending = AbilityEngine.TREASURE_BOOKS.stream()
                .filter(spec -> spec.id().equals("mending"))
                .findFirst()
                .orElseThrow();
        assertEquals(1, mending.maxLevel(), "Mending vanilla é sempre nível I");
    }

    @Test
    @DisplayName("o teto de cada livro é o teto vanilla do encantamento")
    void ceilingsAreVanilla() {
        for (AbilityEngine.TreasureBook spec : AbilityEngine.TREASURE_BOOKS) {
            Integer expected = VANILLA_MAX_LEVEL.get(spec.id());
            assertNotNull(expected, "sem teto conhecido para " + spec.id());
            assertEquals(expected, spec.maxLevel(),
                    spec.id() + ": teto " + spec.maxLevel() + " não é o vanilla " + expected);
        }
    }

    @Test
    @DisplayName("o teto do livro segue o nível da profissão, com máximo 3")
    void ceilingFollowsTheProfession() {
        // Without the node (or missing data) the cap is I — the effect is not even active.
        assertEquals(1, AbilityEngine.maxTreasureBookLevel(0));
        assertEquals(1, AbilityEngine.maxTreasureBookLevel(14));
        // Level 15 node: the first book is level I.
        assertEquals(1, AbilityEngine.maxTreasureBookLevel(15));
        assertEquals(1, AbilityEngine.maxTreasureBookLevel(16));
        // Level 17: it already comes out level II.
        assertEquals(2, AbilityEngine.maxTreasureBookLevel(17));
        assertEquals(2, AbilityEngine.maxTreasureBookLevel(18));
        // Level 19+: the cap, III. Never above that.
        assertEquals(3, AbilityEngine.maxTreasureBookLevel(19));
        assertEquals(3, AbilityEngine.maxTreasureBookLevel(20));
        assertEquals(3, AbilityEngine.maxTreasureBookLevel(30));
        assertEquals(3, AbilityEngine.maxTreasureBookLevel(99));
    }

    @Test
    @DisplayName("o nó que libera o tesouro é o nível em que o teto começa")
    void ceilingIsAnchoredOnTheNode() {
        Catalog.Profession pescador = Catalog.mainProfession("pescador");
        assertTrue(pescador != null, "a profissão pescador sumiu do catálogo");
        int node = -1;
        for (Ability ability : pescador.trail()) {
            if (ability.effect() == Ability.Effect.FISH_RARE) {
                node = ability.level();
            }
        }
        assertTrue(node > 0, "o nó de pesca rara sumiu da trilha");
        assertEquals(1, AbilityEngine.maxTreasureBookLevel(node));
        assertEquals(2, AbilityEngine.maxTreasureBookLevel(node + 2));
        assertEquals(3, AbilityEngine.maxTreasureBookLevel(node + 4));
    }

    @Test
    @DisplayName("o nível sorteado fica entre I e o teto do livro")
    void rolledLevelsStayInsideTheCeiling() {
        ThreadLocalRandom random = ThreadLocalRandom.current();
        for (AbilityEngine.TreasureBook spec : AbilityEngine.TREASURE_BOOKS) {
            int vanilla = Math.min(spec.maxLevel(), AbilityEngine.maxTreasureBookLevel(30));
            for (int i = 0; i < 200; i++) {
                int level = AbilityEngine.rollTreasureBookLevel(random, vanilla);
                assertTrue(level >= 1, spec.id() + " nível " + level);
                assertTrue(level <= vanilla,
                        spec.id() + " nível " + level + " acima do teto " + vanilla);
            }
        }
    }

    @Test
    @DisplayName("o nível varia: não é mais tudo nível I")
    void levelsAreRandomized() {
        ThreadLocalRandom random = ThreadLocalRandom.current();
        Set<Integer> seen = new TreeSet<>();
        for (int i = 0; i < 1000; i++) {
            seen.add(AbilityEngine.rollTreasureBookLevel(random, 3));
        }
        assertEquals(Set.of(1, 2, 3), seen,
                "com teto 3 o sorteio precisa alcançar I, II e III: " + seen);
    }

    @Test
    @DisplayName("aqua_affinity é vanilla nível I e nunca sobe")
    void aquaAffinityStaysLevelOne() {
        ThreadLocalRandom random = ThreadLocalRandom.current();
        int ceiling = Math.min(1, AbilityEngine.maxTreasureBookLevel(30));
        for (int i = 0; i < 200; i++) {
            assertEquals(1, AbilityEngine.rollTreasureBookLevel(random, ceiling));
        }
    }

    @Test
    @DisplayName("a thousand rolls always land on a table row")
    void rollsAlwaysLand() {
        ThreadLocalRandom random = ThreadLocalRandom.current();
        for (int i = 0; i < 1000; i++) {
            AbilityEngine.TreasureBook spec = AbilityEngine.rollTreasureBook(random);
            assertNotNull(spec, "roll nulo devolveria um livro vazio");
            assertTrue(VANILLA_KEYS.contains(spec.id()), "roll fora da tabela: " + spec.id());
        }
    }

    private static void assertEqualsLowercase(String id) {
        assertTrue(id.equals(id.toLowerCase(java.util.Locale.ROOT)),
                "o registry compara em minúsculas: " + id);
    }
}
