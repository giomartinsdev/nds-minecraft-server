package dev.giomartins.minecraft.ndshearts;

import org.bukkit.NamespacedKey;

/**
 * Self-check of the guard that prevents a heart from becoming a nether star.
 *
 * <p>## The case (2026-12-13)
 *
 * The heart item is a {@code NETHER_STAR} with the {@code kind} in the PDC. The
 * beacon recipe matches by MATERIAL, so it accepted the heart voucher — and the
 * heart recipe remains available as long as nobody absorbed that
 * heart. Result: infinite star and infinite beacon on a server without
 * Nether.
 *
 * <p>The guard in {@link Recipes#onPrepareStar} only acts on a recipe that is NOT
 * from this plugin ({@link Recipes#foreignRecipe}). That decision is pure logic and is
 * proved here: the part that needs the server is the event, and that already
 * runs in the game (tested in dev with a real bench).
 *
 * <pre>
 *   mvn -q -o test-compile
 *   mvn -q -o dependency:build-classpath -Dmdep.outputFile=target/cp.txt
 *   java -cp "target/test-classes:target/classes:$(cat target/cp.txt)" \
 *       dev.giomartins.minecraft.ndshearts.StarCraftCheck
 * </pre>
 */
public final class StarCraftCheck {

    public static void main(String[] args) {
        // 1. NDSHearts' own recipe: the guard does NOT act (it is the heart craft).
        eq(false, Recipes.foreignRecipe(new NamespacedKey("ndshearts", "gardener"), "NDSHearts"),
                "receita de coração não é bloqueada");

        // 2. Vanilla recipe: the guard acts (the beacon is the real case).
        eq(true, Recipes.foreignRecipe(new NamespacedKey("minecraft", "beacon"), "NDSHearts"),
                "beacon é receita de fora");

        // 3. Another plugin's recipe is also foreign.
        eq(true, Recipes.foreignRecipe(new NamespacedKey("customcrafting", "qualquer"), "NDSHearts"),
                "receita de terceiro é de fora");

        // 4. No key (made-up recipe): the conservative action is to block.
        eq(true, Recipes.foreignRecipe(null, "NDSHearts"), "receita sem chave é de fora");
        eq(true, Recipes.foreignRecipe(new NamespacedKey("minecraft", "beacon"), null),
                "sem nome de plugin, tudo é de fora");

        // 5. Namespace is lowercase in Bukkit, plugin name is not: comparing like this
        //    is what keeps the guard from blocking its OWN recipes.
        eq(false, Recipes.foreignRecipe(new NamespacedKey("ndshearts", "zumbi"), "ndshearts"),
                "namespace minúsculo continua sendo nosso");

        System.out.println("StarCraftCheck OK: 6 casos");
    }

    private static void eq(Object expected, Object actual, String label) {
        if (!expected.equals(actual)) {
            throw new AssertionError(label + ": esperado " + expected + ", veio " + actual);
        }
        System.out.println("  ok  " + label);
    }
}
