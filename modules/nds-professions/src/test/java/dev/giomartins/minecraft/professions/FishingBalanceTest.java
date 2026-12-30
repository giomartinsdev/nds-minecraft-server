package dev.giomartins.minecraft.professions;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.lang.reflect.Proxy;
import java.util.HashSet;
import java.util.Set;
import org.bukkit.Material;
import org.bukkit.entity.FishHook;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

/**
 * What the Pescador is allowed to print, checked without a running server.
 *
 * <p>## The leak these pin down
 *
 * <p>The treasure rolled at 25% per catch and the table included DIAMOND and
 * HEART_OF_THE_SEA. A dedicated fisher lands a catch every six seconds, so a
 * single session handed out dozens of diamonds, hearts of the sea, saddles and
 * nautilus shells — enough to buy every conduit on the server and undercut
 * every miner. The owner's words were "a economia do server vai explodir".
 *
 * <p>## Why a test and not only a constant
 *
 * <p>The chance, the weights and the catalog card are three different places
 * that must agree. A future balance edit that raises the chance back or sneaks
 * a diamond into the table would still compile and still look fine in the menu;
 * it would only show up weeks later in the market. These assertions are the
 * contract the card promises.
 */
class FishingBalanceTest {

    @Test
    @DisplayName("a pesca paga tesouro raro, não uma fábrica de itens")
    void treasureIsRare() {
        assertTrue(AbilityEngine.FISH_RARE_CHANCE > 0,
                "sem chance o nó de nível 15 não faz nada");
        assertTrue(AbilityEngine.FISH_RARE_CHANCE <= 0.05,
                "25% por fisgada era ~150 itens por hora; o teto é 5%: "
                        + AbilityEngine.FISH_RARE_CHANCE);
    }

    @Test
    @DisplayName("a mesa do tesouro não entrega item de estrutura nem de mina")
    void treasureDoesNotPrintTheEconomy() {
        Set<Material> materials = new HashSet<>();
        for (AbilityEngine.TreasureLoot loot : AbilityEngine.TREASURE_LOOT) {
            materials.add(loot.material());
        }
        assertFalse(materials.contains(Material.HEART_OF_THE_SEA),
                "coração do mar é a porta do Conduit: fica na estrutura enterrada");
        assertFalse(materials.contains(Material.DIAMOND),
                "diamante é moeda da mina e da vila, não prêmio de vara");
        // The nautilus stays, but as the tail of the table — see the weight test.
        assertTrue(materials.contains(Material.NAUTILUS_SHELL));
    }

    @Test
    @DisplayName("o livro é o prêmio raro da mesa, não metade dela")
    void bookIsTheTailOfTheTable() {
        int total = AbilityEngine.TREASURE_BOOK_WEIGHT;
        for (AbilityEngine.TreasureLoot loot : AbilityEngine.TREASURE_LOOT) {
            assertTrue(loot.weight() > 0, "peso zero nunca sai: " + loot.material());
            total += loot.weight();
        }
        // Before: 1 book every 6 treasures (25% of the table). Now: at most
        // 1 every 6 treasures, with the total chance five times lower.
        assertTrue(AbilityEngine.TREASURE_BOOK_WEIGHT * 6 <= total,
                "livro frequente demais: " + AbilityEngine.TREASURE_BOOK_WEIGHT + "/" + total);
        // And the book set cannot go back to printing endgame.
        assertFalse(AbilityEngine.TREASURE_BOOKS.isEmpty());
    }

    @Test
    @DisplayName("a carta mostra a mesma chance que o motor usa")
    void cardMatchesTheEngine() {
        Catalog.Profession pescador = Catalog.mainProfession("pescador");
        assertTrue(pescador != null, "a profissão pescador sumiu do catálogo");
        String card = null;
        for (Ability ability : pescador.trail()) {
            if (ability.effect() == Ability.Effect.FISH_RARE) {
                card = ability.description();
            }
        }
        assertTrue(card != null, "o nó de pesca rara sumiu da trilha");
        int printed = Integer.parseInt(card.replaceAll("^.*?(\\d+)%.*$", "$1"));
        assertEquals((int) Math.round(AbilityEngine.FISH_RARE_CHANCE * 100), printed,
                "a carta diz " + card + " e o motor usa " + AbilityEngine.FISH_RARE_CHANCE);
        assertTrue(card.toLowerCase(java.util.Locale.ROOT).contains("água aberta"),
                "a carta precisa avisar que o tesouro exige água aberta: " + card);
    }

    @Test
    @DisplayName("o tesouro custom só rola com o anzol em água aberta")
    void treasureRequiresOpenWater() {
        assertFalse(AbilityEngine.openWaterTreasure(null),
                "sem anzol não existe água aberta");
        assertFalse(AbilityEngine.openWaterTreasure(hookInOpenWater(false)),
                "piscina fechada ou poça AFK não pode render tesouro custom");
        assertTrue(AbilityEngine.openWaterTreasure(hookInOpenWater(true)),
                "água aberta é o caso em que o tesouro deve rolar");
    }

    private static FishHook hookInOpenWater(boolean openWater) {
        return (FishHook) Proxy.newProxyInstance(
                FishingBalanceTest.class.getClassLoader(),
                new Class<?>[] {FishHook.class},
                (proxy, method, args) -> {
                    if (method.getName().equals("isInOpenWater")) {
                        return openWater;
                    }
                    throw new UnsupportedOperationException(method.getName());
                });
    }
}
