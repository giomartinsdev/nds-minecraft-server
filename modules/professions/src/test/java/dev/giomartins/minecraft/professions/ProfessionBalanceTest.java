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
        assertEquals(5, XpTable.defaultXp("alquimista", "cana"),
                "sugar cane is renewable by the stack and must pay little");
    }

    @Test
    @DisplayName("the table the menu shows lists both alchemy bands in that order")
    void alchemyRatesListed() {
        List<XpTable.Activity> rates = XpTable.activities("alquimista");
        assertEquals(2, rates.size());
        assertEquals("fungo", rates.get(0).key());
        assertEquals(50, rates.get(0).xp());
        assertEquals("cana", rates.get(1).key());
        assertEquals(5, rates.get(1).xp());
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
    @DisplayName("the top ability unlocks at 15, not at the unreachable 25")
    void abilityTrailTopIsFifteen() {
        assertEquals(15, Catalog.TRAIL_LEVELS[1]);
        for (Catalog.Profession profession : Catalog.mains().values()) {
            assertEquals(List.of(10, 15),
                    profession.trail().stream().map(Ability::level).toList(),
                    profession.id() + " must unlock at 10 and 15");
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
