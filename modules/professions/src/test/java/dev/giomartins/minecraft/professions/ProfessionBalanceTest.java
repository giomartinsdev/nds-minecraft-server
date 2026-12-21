package dev.giomartins.minecraft.professions;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.bukkit.Material;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

/**
 * The player-facing consequences of the changes: what a row of the table now
 * pays, how far a level takes a real player, and what each ability actually
 * does to an item.
 *
 * <p>## Why this file and not only {@link ProfessionRulesTest}
 *
 * <p>That one asserts the CLASSIFIERS. This one asserts the MONEY and the
 * PROGRESS: the values an admin reads in the menu, and the level a stored row
 * lands on after the curve changed. A curve edit that is not reflected here, or
 * a table row the screen prints with the wrong number, is exactly the class of
 * bug that survives a compile.
 */
class ProfessionBalanceTest {

    @Test
    @DisplayName("Alquimista pays the Nether ingredient more than the farmable one")
    void alchemyBandsAreNotInverted() {
        assertEquals(50, XpTable.defaultXp("alquimista", "fungo"),
                "Nether wart is the gate to every potion and must be the expensive band");
        assertEquals(2, XpTable.defaultXp("alquimista", "cana"),
                "sugar cane is renewable by the stack and the owner asked for 2");
    }

    @Test
    @DisplayName("the Alquimista levels without the Nether: the potion and the witch pay")
    void alchemyHasOverworldSources() {
        // The two rows that make the trade playable on a server with no Nether:
        // every finished batch pays, and the witch carries the ingredients.
        assertEquals(25, XpTable.defaultXp("alquimista", "pocao"));
        assertEquals(15, XpTable.defaultXp("alquimista", "bruxa"));
        assertEquals(5, XpTable.defaultXp("alquimista", "ingrediente"));
        assertTrue(XpTable.defaultXp("alquimista", "pocao") > 0,
                "a brew that needs no Nether must still pay");
    }

    @Test
    @DisplayName("the potion ability stops at the vanilla tier, like the Enchantador")
    void potionUpgradeStopsAtVanilla() {
        // "Poção Potente" sets the strong variant of the potion (strength ->
        // strong_strength), so +1 level can never pass the game's own table: a
        // potion already at the top has no strong_strong_ to land on. This is
        // the Enchantador's min(vanilla max, level + 1) with the potion table.
        String card = Catalog.mainProfession("alquimista").trail().get(1).description();
        assertTrue(card.startsWith("40%"), card);
        assertTrue(card.contains("teto vanilla"), card);
        assertFalse(card.contains("duração"),
                "the duration line is gone: the upgraded type carries its own duration");

        // The duration rule kept for plugin-made potions: +25%, never shorter.
        assertEquals(2_250, AbilityEngine.stretched(1_800));
        assertEquals(600, AbilityEngine.stretched(480));
        assertEquals(1, AbilityEngine.stretched(1), "an instant effect lives one tick");
    }

    @Test
    @DisplayName("the table the menu shows lists the alchemy rows in order")
    void alchemyRatesListed() {
        List<XpTable.Activity> rates = XpTable.activities("alquimista");
        assertEquals(List.of("fungo", "pocao", "bruxa", "ingrediente", "cana"),
                rates.stream().map(XpTable.Activity::key).toList());
        assertEquals(List.of(50, 25, 15, 5, 2),
                rates.stream().map(XpTable.Activity::xp).toList());
    }

    @Test
    @DisplayName("the Pastor pays shearing, breeding, milk and eggs")
    void pastorRows() {
        assertEquals(6, XpTable.defaultXp("pastor", "la"));
        assertEquals(12, XpTable.defaultXp("pastor", "cria"));
        assertEquals(4, XpTable.defaultXp("pastor", "leite"));
        assertEquals(2, XpTable.defaultXp("pastor", "ovo"));
        // The old table paid 2 for the only row; shearing alone is not a trade.
        assertEquals(4, XpTable.activities("pastor").size());
    }

    @Test
    @DisplayName("the Florista pays flowers, honey and mushrooms")
    void floristaRows() {
        assertEquals(6, XpTable.defaultXp("florista", "flor"));
        assertEquals(6, XpTable.defaultXp("florista", "mel"));
        assertEquals(3, XpTable.defaultXp("florista", "cogumelo"));
        assertTrue(Activities.isMushroom(Material.RED_MUSHROOM));
        assertTrue(Activities.isMushroom(Material.BROWN_MUSHROOM_BLOCK));
        assertTrue(Activities.isHoneySource(Material.BEEHIVE));
        assertTrue(Activities.isHoneySource(Material.BEE_NEST));
        assertFalse(Activities.isHoneySource(Material.CHEST));
    }

    @Test
    @DisplayName("the Pastor and Florista abilities deliver what the card prints")
    void pastureAndFlowerAbilitiesMatchTheCard() {
        assertEquals(0.25, AbilityEngine.SHEAR_EXTRA_CHANCE, 1e-9);
        assertEquals(0.40, AbilityEngine.SHEAR_DOUBLE_CHANCE, 1e-9);
        assertEquals(0.30, AbilityEngine.FLOWER_EXTRA_CHANCE, 1e-9);
        // Double the vanilla pickup reach (~1.7 blocks).
        assertTrue(AbilityEngine.PICKUP_RADIUS >= 3.3,
                "the magnet must be twice the normal reach, got "
                        + AbilityEngine.PICKUP_RADIUS);

        // The numbers above are what the card shows; a silent edit here would
        // make the description lie.
        String card = Catalog.mainProfession("pastor").trail().get(0).description();
        assertTrue(card.startsWith("25%"), card);
        String doubleCard = Catalog.mainProfession("pastor").trail().get(1).description();
        assertTrue(doubleCard.startsWith("40%"), doubleCard);
        String flowerCard = Catalog.mainProfession("florista").trail().get(0).description();
        assertTrue(flowerCard.startsWith("30%"), flowerCard);
        String magnetCard = Catalog.mainProfession("florista").trail().get(1).description();
        assertTrue(magnetCard.contains("dobro"), magnetCard);
    }

    @Test
    @DisplayName("netherite is a priced row in every trade that can produce it")
    void netheriteRowExists() {
        assertEquals(200, XpTable.defaultXp("ferreiro", "netherite"));
        assertEquals(200, XpTable.defaultXp("armeiro", "netherite"));
        assertEquals(200, XpTable.defaultXp("ferramenteiro", "netherite"));
    }

    @Test
    @DisplayName("the Ferreiro earns from combat in every dimension")
    void ferreiroCombatRows() {
        assertEquals(3, XpTable.defaultXp("ferreiro", "overworld"));
        assertEquals(6, XpTable.defaultXp("ferreiro", "nether"));
        assertEquals(9, XpTable.defaultXp("ferreiro", "end"));
        // The crafting rows are still there — combat is an addition, not a swap.
        assertEquals(100, XpTable.defaultXp("ferreiro", "diamante"));
    }

    @Test
    @DisplayName("a smithing result is routed by what it IS, at the netherite band")
    void smithRouting() {
        assertEquals("ferreiro", Activities.smithProfession(Material.NETHERITE_SPEAR));
        assertEquals("netherite", Activities.smithTier(Material.NETHERITE_SPEAR));
        assertEquals("armeiro", Activities.smithProfession(Material.NETHERITE_BOOTS));
        assertEquals("netherite", Activities.smithTier(Material.NETHERITE_BOOTS));
        assertEquals("ferramenteiro", Activities.smithProfession(Material.NETHERITE_SHOVEL));
        assertEquals("netherite", Activities.smithTier(Material.NETHERITE_SHOVEL));
    }

    @Test
    @DisplayName("an axe pays the Ferreiro, and the Ferreiro still owns the sword and spear")
    void axeBelongsToTheSmith() {
        for (Material axe : List.of(Material.WOODEN_AXE, Material.STONE_AXE,
                Material.IRON_AXE, Material.GOLDEN_AXE, Material.DIAMOND_AXE,
                Material.NETHERITE_AXE)) {
            assertTrue(Activities.isWeapon(axe), axe + " must be a weapon");
            assertFalse(Activities.isTool(axe), axe + " must not be a tool");
            assertEquals("ferreiro", Activities.smithProfession(axe));
        }
        assertTrue(Activities.isWeapon(Material.DIAMOND_SWORD));
        assertTrue(Activities.isWeapon(Material.DIAMOND_SPEAR));
    }

    @Test
    @DisplayName("the axe pays BOTH trades, because it is a weapon and a tool")
    void axePaysBothTrades() {
        // The owner's call: a machado is a weapon (Ferreiro) AND a tool
        // (Ferramenteiro). Crafting one pays both rows; upgrading one at the
        // smithing table pays both netherite rows. No other item overlaps.
        assertEquals(List.of(
                        new Activities.Award("ferreiro", "diamante"),
                        new Activities.Award("ferramenteiro", "diamante")),
                Activities.craftAwards(Material.DIAMOND_AXE));
        assertEquals(List.of(
                        new Activities.Award("ferreiro", "netherite"),
                        new Activities.Award("ferramenteiro", "netherite")),
                Activities.smithAwards(Material.NETHERITE_AXE));

        // The rows that must NOT suddenly pay twice.
        assertEquals(List.of(new Activities.Award("armeiro", "ferro")),
                Activities.craftAwards(Material.IRON_CHESTPLATE));
        assertEquals(List.of(new Activities.Award("ferreiro", "ferro")),
                Activities.craftAwards(Material.SHIELD));
        assertEquals(List.of(new Activities.Award("ferramenteiro", "diamante")),
                Activities.craftAwards(Material.DIAMOND_PICKAXE));
        assertEquals(List.of(new Activities.Award("ferreiro", "diamante")),
                Activities.craftAwards(Material.DIAMOND_SWORD));
        assertEquals(List.of(new Activities.Award("cozinheiro", "craft")),
                Activities.craftAwards(Material.BREAD));
    }

    @Test
    @DisplayName("the trail unlocks at 10, 15 and the third ability at 30")
    void abilityTrailLevels() {
        assertEquals(List.of(10, 15, 30),
                java.util.Arrays.stream(Catalog.TRAIL_LEVELS).boxed().toList());
        for (Catalog.Profession profession : Catalog.mains().values()) {
            assertEquals(List.of(10, 15, 30),
                    profession.trail().stream().map(Ability::level).toList(),
                    profession.id() + " must unlock at 10, 15 and 30");
        }
        // 12.150 XP is reachable by a regular player; the old 215.950 was 8x
        // the current leader and made the second node pure decoration.
        int toFifteen = 0;
        for (int level = 1; level < 15; level++) {
            toFifteen += PlayerData.xpRequired(level);
        }
        assertEquals(12_150, toFifteen);
    }

    @Test
    @DisplayName("the Ferramenteiro keeps pickaxe, shovel, hoe, shears and rod")
    void ferramenteiroKeepsTheRest() {
        for (Material tool : List.of(Material.DIAMOND_PICKAXE, Material.DIAMOND_SHOVEL,
                Material.DIAMOND_HOE, Material.SHEARS, Material.FISHING_ROD)) {
            assertTrue(Activities.isTool(tool), tool + " must stay a tool");
            assertFalse(Activities.isWeapon(tool), tool + " must not be a weapon");
        }
    }

    @Test
    @DisplayName("the whole curve is non-decreasing: no inverted step anywhere")
    void curveHasNoInvertedStep() {
        int previous = 0;
        for (int level = 1; level < NdsProfessionsPlugin.MAX_LEVEL; level++) {
            int need = PlayerData.xpRequired(level);
            assertTrue(need >= previous,
                    "level " + level + " -> " + (level + 1) + " costs " + need
                            + ", below the previous " + previous);
            previous = need;
        }
    }

    @Test
    @DisplayName("the first ability is reachable in a session; the top stays prestigious")
    void curveShape() {
        int toFirst = 0;
        for (int level = 1; level < Catalog.TRAIL_LEVELS[0]; level++) {
            toFirst += PlayerData.xpRequired(level);
        }
        // 5150 XP to level 10: a miner at 2-5 XP per block gets there in real play,
        // unlike the old 5800 that the whole server failed to reach past level 8.
        assertEquals(5150, toFirst,
                "the accumulator to the first ability must stay inside a session");
        // The prestige end is untouched: level 21..30 keeps the owner's numbers.
        assertEquals(28_900, PlayerData.xpRequired(21));
        assertEquals(227_000, PlayerData.xpRequired(29));
    }

    @Test
    @DisplayName("a stored row never loses a level when the curve gets cheaper")
    void storedRowsDoNotRegress() {
        // The live server's real rows: (level, xp inside the level).
        Map<int[], String> rows = Map.of(
                new int[]{8, 356}, "Lilyh_",
                new int[]{8, 339}, "Di3G0NS",
                new int[]{7, 461}, "Tio_Kau",
                new int[]{4, 591}, "Pedrogamer2036");
        for (int[] row : rows.keySet()) {
            PlayerData data = new PlayerData(UUID.randomUUID(), rows.get(row));
            data.load("minerador", row[0], row[1]);
            assertTrue(data.mainLevel() >= row[0],
                    rows.get(row) + " fell from level " + row[0] + " to " + data.mainLevel());
        }
        // The one visible gain: 4 -> 5 became cheaper, so a row sitting on 591 XP
        // inside level 4 now shows level 5 with 91 XP — a gift, never a loss.
        PlayerData pedro = new PlayerData(UUID.randomUUID(), "Pedrogamer2036");
        pedro.load("minerador", 4, 591);
        assertEquals(5, pedro.mainLevel());
        assertEquals(91, pedro.mainXp());
    }

    @Test
    @DisplayName("a non-gear item pays nobody at the smithing table")
    void smithIgnoresNonGear() {
        assertNull(Activities.smithProfession(Material.NETHERITE_INGOT));
        assertNull(Activities.smithProfession(Material.NETHERITE_UPGRADE_SMITHING_TEMPLATE));
        assertNull(Activities.smithTier(Material.ELYTRA));
    }

    @Test
    @DisplayName("tierRank orders the materials and scores non-gear as zero")
    void tierRankOrdersMaterials() {
        assertEquals(0, Activities.tierRank(Material.NETHERITE_INGOT));
        assertEquals(0, Activities.tierRank(Material.DIAMOND));
        assertEquals(0, Activities.tierRank(null));
        assertEquals(1, Activities.tierRank(Material.LEATHER_CHESTPLATE));
        assertEquals(1, Activities.tierRank(Material.STONE_SWORD));
        assertEquals(2, Activities.tierRank(Material.IRON_SWORD));
        assertEquals(3, Activities.tierRank(Material.GOLDEN_SWORD));
        assertEquals(4, Activities.tierRank(Material.DIAMOND_SWORD));
        assertEquals(5, Activities.tierRank(Material.NETHERITE_SWORD));
        // The check the listener uses: only a strict rise pays.
        assertTrue(Activities.tierRank(Material.NETHERITE_SWORD)
                > Activities.tierRank(Material.DIAMOND_SWORD),
                "diamond -> netherite must count as an upgrade");
        assertFalse(Activities.tierRank(Material.DIAMOND_CHESTPLATE)
                > Activities.tierRank(Material.DIAMOND_CHESTPLATE),
                "a trim keeps the tier and must NOT count as an upgrade");
        assertFalse(Activities.tierRank(Material.IRON_SWORD)
                > Activities.tierRank(Material.DIAMOND_SWORD),
                "downgrading must not pay");
    }
}
