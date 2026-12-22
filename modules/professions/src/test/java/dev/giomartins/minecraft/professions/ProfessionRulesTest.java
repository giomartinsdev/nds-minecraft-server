package dev.giomartins.minecraft.professions;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertTrue;

import io.papermc.paper.event.inventory.ItemCraftedEvent;
import java.lang.reflect.Method;
import java.util.List;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.event.EventHandler;
import org.bukkit.event.inventory.CraftItemEvent;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;

/**
 * The profession rules that do not need a running server: which material pays
 * which trade, which brewing ingredient pays which band, and what each tier of
 * netherite smithing is worth.
 *
 * <p>## Why these live in plain JUnit and not a server test
 *
 * <p>Everything asserted here is a PURE function of a {@link Material} or a
 * string. Spinning a Paper server to learn that {@code IRON_SWORD} is a weapon
 * would test the server, not this plugin — and a regression in the tables (the
 * netherite hole, the swapped brewing band) is exactly what nobody notices
 * until a player complains. The listener wiring is covered separately.
 *
 * <p>## The regressions these pin down
 *
 * <p>1. Netherite gear is made in the SMITHING TABLE, and the plugin paid
 * nothing for it because no listener existed. The smithing rows below are the
 * fix's contract.
 *
 * <p>2. The Alquimista's two brewing rows were swapped: the farmable sugar cane
 * paid 50 and Nether wart paid 5. The table below pins the intended direction
 * (wart is the gate to every potion, so it pays more).
 *
 * <p>3. An axe is a WEAPON for the Ferreiro, not a tool for the Ferramenteiro —
 * the catalog card was a diamond axe while the classifier said "tool".
 */
class ProfessionRulesTest {

    @Nested
    @DisplayName("activity classification (what pays which trade)")
    class Classification {

        @Test
        @DisplayName("a spear is a weapon, so it pays the Ferreiro")
        void spearIsWeapon() {
            assertTrue(Activities.isWeapon(Material.IRON_SPEAR));
            assertTrue(Activities.isWeapon(Material.DIAMOND_SPEAR));
            assertTrue(Activities.isWeapon(Material.NETHERITE_SPEAR));
            assertFalse(Activities.isTool(Material.IRON_SPEAR));
        }

        @Test
        @DisplayName("an axe is a weapon, not a tool")
        void axeIsWeaponNotTool() {
            assertTrue(Activities.isWeapon(Material.IRON_AXE));
            assertTrue(Activities.isWeapon(Material.NETHERITE_AXE));
            assertFalse(Activities.isTool(Material.DIAMOND_AXE));
            // The pickaxe is still the Ferramenteiro's bread and butter.
            assertFalse(Activities.isWeapon(Material.DIAMOND_PICKAXE));
            assertTrue(Activities.isTool(Material.DIAMOND_PICKAXE));
        }

        @Test
        @DisplayName("the shield and the arrows pay the Ferreiro's craft band")
        void combatCraftPaysFerreiro() {
            // Um escudo custa 6 tábuas + 1 ferro e uma flecha custa 1 pedra +
            // 1 pena + 1 graveto. Nenhum dos dois era classificado: craftar
            // escudo ou flecha não pagava XP em profissão nenhuma.
            assertTrue(Activities.craftsForFerreiro(Material.SHIELD));
            assertTrue(Activities.craftsForFerreiro(Material.ARROW));
            assertTrue(Activities.craftsForFerreiro(Material.TIPPED_ARROW));
            assertTrue(Activities.craftsForFerreiro(Material.SPECTRAL_ARROW));
            assertEquals("ferro", Activities.craftTier(Material.SHIELD));
            assertEquals("ferro", Activities.craftTier(Material.ARROW));
            assertEquals("ferro", Activities.craftTier(Material.TIPPED_ARROW));
            assertEquals("ferro", Activities.craftTier(Material.SPECTRAL_ARROW));
            // A arma continua na faixa do proprio material: o predicado novo
            // nao pode achatar diamante/netherite em ferro.
            assertEquals("diamante", Activities.craftTier(Material.DIAMOND_SWORD));
            assertEquals("netherite", Activities.craftTier(Material.NETHERITE_SPEAR));
        }

        @Test
        @DisplayName("the shield and the arrow are NOT weapons of the hunt")
        void combatCraftIsNotAHuntWeapon() {
            // `isWeapon` alimenta o XP por ABATE e a habilidade WEAPON_SAVE, que
            // devolve todos os ingredientes do craft. Uma flecha custa 3 itens:
            // classificá-la como arma de abate seria um reembolso infinito.
            // Por isso o craft de combate é um predicado SEPARADO.
            assertFalse(Activities.isWeapon(Material.SHIELD));
            assertFalse(Activities.isWeapon(Material.ARROW));
            assertNull(Activities.gearTier(Material.SHIELD));
        }

        @Test
        @DisplayName("the turtle helmet pays the Armeiro instead of nothing")
        void turtleHelmetPays() {
            // TURTLE_HELMET nao tem prefixo de material (nao e LEATHER_, IRON_,
            // ...), entao armorTier devolvia null e o Armeiro nao pagava nada —
            // a mesma falha silenciosa do escudo. E' a unica armadura do jogo
            // nessa situacao.
            assertTrue(Activities.isArmor(Material.TURTLE_HELMET));
            assertEquals("couro", Activities.armorTier(Material.TURTLE_HELMET));
            assertEquals(10, XpTable.defaultXp("armeiro", "couro"));
        }

        @Test
        @DisplayName("a shift-click batch pays every craft, not just one")
        void batchPaysEveryCraft() {
            // Um shift-click de N crafts dispara UM CraftItemEvent. O numero de
            // crafts e' o menor stack entre os slots ocupados da grade, limitado
            // pelo stack maximo do resultado.
            assertEquals(6, Activities.batchSize(new int[]{6, 12}),
                    "6 lingotes + 12 gravetos craftam 6 itens num unico evento");
            assertEquals(64, Activities.batchSize(new int[]{64, 64}),
                    "uma pilha cheia em cada slot e' 64 crafts");
            assertEquals(1, Activities.batchSize(new int[]{1, 2}),
                    "uma unidade de cada slot e' um craft so");
            assertEquals(1, Activities.batchSize(new int[]{0, 0}),
                    "grade vazia nunca vira zero crafts");
            // Ferramenta empilha em 1, mas o lote pode ter 6: o stack do
            // RESULTADO nao limita o lote, so os ingredientes limitam.
            assertTrue(Activities.batchSize(new int[]{6, 12}) > 1);
        }

        @Test
        @DisplayName("shovel, hoe, shears and rod stay tools")
        void otherToolsStayTools() {
            assertTrue(Activities.isTool(Material.DIAMOND_SHOVEL));
            assertTrue(Activities.isTool(Material.DIAMOND_HOE));
            assertTrue(Activities.isTool(Material.SHEARS));
            assertTrue(Activities.isTool(Material.FISHING_ROD));
        }

        @Test
        @DisplayName("craft XP and refund only settle after the result is really taken")
        void craftRewardsWaitForItemCraftedEvent() throws Exception {
            // CraftItemEvent dispara ANTES do Paper validar o clique. Com o
            // inventario cheio o shift-click nao consome nada, mas o evento
            // ja chegou. XP e reembolso agora so saem em ItemCraftedEvent,
            // que e disparado pelo ResultSlot apenas quando o item sai da
            // grade — e uma vez por craft no lote.
            Method xp = XpListener.class.getDeclaredMethod("onCraft", ItemCraftedEvent.class);
            assertNotNull(xp.getAnnotation(EventHandler.class),
                    "XpListener.onCraft precisa escutar ItemCraftedEvent");
            Method refund = AbilityEngine.class.getDeclaredMethod(
                    "onItemCrafted", ItemCraftedEvent.class);
            assertNotNull(refund.getAnnotation(EventHandler.class),
                    "AbilityEngine.onItemCrafted confirma o reembolso");

            assertTrue(java.util.Arrays.stream(XpListener.class.getDeclaredMethods())
                    .noneMatch(m -> m.getName().equals("onCraft")
                            && java.util.Arrays.asList(m.getParameterTypes())
                                    .contains(CraftItemEvent.class)),
                    "XpListener nao pode pagar XP no CraftItemEvent");
        }

        @Test
        @DisplayName("the craft bonus has one stable key and replaces old stacked keys")
        void craftBonusKeyIsIdempotent() {
            // O exploit da lança: cada clique no resultado (mesmo sem consumir)
            // chamava boostAttribute com uma chave prof_bonus_..._<nanoTime>, então
            // o mesmo item ganhava +20% de dano por clique. A chave agora é
            // estável e qualquer chave antiga nossa é descartada antes da soma.
            assertEquals("prof_bonus_attack_damage",
                    AbilityEngine.craftBonusKey("attack_damage"));
            assertTrue(AbilityEngine.isOwnCraftBonus(
                    new NamespacedKey("ndsprofessions", "prof_bonus_attack_damage"),
                    "ndsprofessions"));
            assertTrue(AbilityEngine.isOwnCraftBonus(
                    new NamespacedKey("ndsprofessions", "prof_bonus_attack_damage_987654321"),
                    "NDSProfessions"),
                    "chaves antigas com nanoTime também são nossas e saem na reaplicação");
            assertFalse(AbilityEngine.isOwnCraftBonus(
                    new NamespacedKey("minecraft", "base_attack_damage"), "ndsprofessions"),
                    "o atributo vanilla não pode ser confundido com o bônus");
            assertFalse(AbilityEngine.isOwnCraftBonus(
                    new NamespacedKey("outroplugin", "prof_bonus_attack_damage"),
                    "ndsprofessions"));
        }

        @Test
        @DisplayName("the smithing tier of every gear piece is knowable")
        void smithingTiers() {
            assertEquals("diamante", Activities.gearTier(Material.DIAMOND_SWORD));
            assertEquals("netherite", Activities.gearTier(Material.NETHERITE_AXE));
            assertEquals("netherite", Activities.gearTier(Material.NETHERITE_PICKAXE));
            assertNull(Activities.gearTier(Material.NETHERITE_INGOT));
        }
    }

    @Nested
    @DisplayName("smithing: what the netherite upgrade pays")
    class Smithing {

        @Test
        @DisplayName("a netherite weapon pays the Ferreiro at the netherite band")
        void netheriteWeapon() {
            assertEquals("ferreiro", Activities.smithProfession(Material.NETHERITE_SWORD));
            assertEquals("ferreiro", Activities.smithProfession(Material.NETHERITE_AXE));
            assertEquals("ferreiro", Activities.smithProfession(Material.NETHERITE_SPEAR));
            assertEquals("netherite", Activities.smithTier(Material.NETHERITE_SWORD));
        }

        @Test
        @DisplayName("a netherite tool pays the Ferramenteiro")
        void netheriteTool() {
            assertEquals("ferramenteiro", Activities.smithProfession(Material.NETHERITE_PICKAXE));
            assertEquals("ferramenteiro", Activities.smithProfession(Material.NETHERITE_SHOVEL));
            assertEquals("ferramenteiro", Activities.smithProfession(Material.NETHERITE_HOE));
        }

        @Test
        @DisplayName("a netherite armour piece pays the Armeiro")
        void netheriteArmor() {
            assertEquals("armeiro", Activities.smithProfession(Material.NETHERITE_CHESTPLATE));
            assertEquals("armeiro", Activities.smithProfession(Material.NETHERITE_HELMET));
            assertEquals("couro", Activities.smithTier(Material.LEATHER_CHESTPLATE));
        }

        @Test
        @DisplayName("anything that is not gear pays nobody")
        void notGear() {
            assertNull(Activities.smithProfession(Material.NETHERITE_INGOT));
            assertNull(Activities.smithProfession(Material.DIAMOND));
            assertNull(Activities.smithProfession(Material.STICK));
        }
    }

    @Nested
    @DisplayName("alchemy: the brewing bands")
    class Brewing {

        @Test
        @DisplayName("nether wart is the fungo band")
        void wartIsFungo() {
            assertEquals("fungo", Activities.brewActivityOf(Material.NETHER_WART));
        }

        @Test
        @DisplayName("sugar is the cana band")
        void sugarIsCana() {
            assertEquals("cana", Activities.brewActivityOf(Material.SUGAR));
        }

        @Test
        @DisplayName("every other Vanilla ingredient names the ingrediente band")
        void otherIngredients() {
            assertEquals("ingrediente", Activities.brewActivityOf(Material.GUNPOWDER));
            assertEquals("ingrediente", Activities.brewActivityOf(Material.GLOWSTONE_DUST));
            assertEquals("ingrediente", Activities.brewActivityOf(Material.FERMENTED_SPIDER_EYE));
            assertEquals("ingrediente", Activities.brewActivityOf(Material.PHANTOM_MEMBRANE));
            // A stick is not a brewing ingredient: the table has no row for it.
            assertNull(Activities.brewActivityOf(Material.STICK));
        }

        @Test
        @DisplayName("one finished brew pays the potion row and the ingredient band")
        void brewPaysPotionAndBand() {
            // A server without a Nether still levels: the potion itself pays.
            assertEquals(List.of("pocao", "cana"),
                    Activities.brewActivities(Material.SUGAR));
            assertEquals(List.of("pocao", "fungo"),
                    Activities.brewActivities(Material.NETHER_WART));
            assertEquals(List.of("pocao", "ingrediente"),
                    Activities.brewActivities(Material.GLOWSTONE_DUST));
            // Not an ingredient: no row at all.
            assertEquals(List.of(), Activities.brewActivities(Material.STICK));
            assertEquals(List.of(), Activities.brewActivities((Material) null));
        }

        @Test
        @DisplayName("nether wart pays more than farmable cana, not less")
        void wartIsWorthMoreThanCane() {
            int wart = XpTable.defaultXp("alquimista", "fungo");
            int cane = XpTable.defaultXp("alquimista", "cana");
            assertTrue(wart > cane,
                    "nether wart (" + wart + ") must pay more than sugar cane (" + cane + ")");
        }
    }

    @Nested
    @DisplayName("the level curve")
    class Curve {

        @Test
        @DisplayName("the first ten levels are reachable, the top is not cheap")
        void curveShape() {
            assertEquals(200, PlayerData.xpRequired(1));
            // The old table made 8->9 cost 1300 and 9->10 cost 1700 on top of
            // everything before; the whole server stalled at level 8, two levels
            // short of the first ability.
            assertTrue(PlayerData.xpRequired(9) <= 900,
                    "9 -> 10 must stay inside the first-ability reach");
            // The last ten levels keep the prestige: level 30 is a long road.
            assertTrue(PlayerData.xpRequired(29) >= 150_000);
        }

        @Test
        @DisplayName("the curve is monotonically non-decreasing up to level 20")
        void monotonicEarly() {
            int previous = 0;
            for (int level = 1; level <= 20; level++) {
                int need = PlayerData.xpRequired(level);
                assertTrue(need >= previous,
                        "level " + level + " costs " + need + ", below " + previous);
                previous = need;
            }
        }

        @Test
        @DisplayName("the cap costs nothing")
        void capIsFree() {
            assertEquals(0, PlayerData.xpRequired(NdsProfessionsPlugin.MAX_LEVEL));
        }
    }

    @Nested
    @DisplayName("profession catalog")
    class CatalogRules {

        @Test
        @DisplayName("every profession has a three-node trail at 10, 15 and 25")
        void trails() {
            for (Catalog.Profession profession : Catalog.mains().values()) {
                assertEquals(3, profession.trail().size(), profession.id());
                List<Ability> trail = profession.trail();
                assertEquals(Catalog.TRAIL_LEVELS[0], trail.get(0).level(), profession.id());
                assertEquals(Catalog.TRAIL_LEVELS[1], trail.get(1).level(), profession.id());
                assertEquals(Catalog.TRAIL_LEVELS[2], trail.get(2).level(), profession.id());
                assertEquals(25, trail.get(2).level(), profession.id());
                assertTrue(trail.get(2).description().contains("nível 25"),
                        profession.id() + " third ability must say it is level-25 exclusive");
            }
        }

        @Test
        @DisplayName("the Ferreiro's card shows a sword, never an axe")
        void ferreiroCardIsNotAnAxe() {
            Catalog.Profession ferreiro = Catalog.mainProfession("ferreiro");
            assertNotNull(ferreiro);
            for (Ability ability : ferreiro.trail()) {
                assertFalse(ability.icon().name().endsWith("_AXE"),
                        ability.id() + " still shows an axe");
            }
        }

        @Test
        @DisplayName("every profession id the table pays for exists in the catalog")
        void tableMatchesCatalog() {
            for (String id : Catalog.mains().keySet()) {
                assertFalse(XpTable.activities(id).isEmpty(),
                        "profession " + id + " has no XP row");
            }
        }
    }
}
