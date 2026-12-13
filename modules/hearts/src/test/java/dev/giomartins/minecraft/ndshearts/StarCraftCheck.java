package dev.giomartins.minecraft.ndshearts;

import org.bukkit.NamespacedKey;

/**
 * Self-check da guarda que impede um coração de virar nether star.
 *
 * <p>## O caso (2026-12-13)
 *
 * O item de coração é um {@code NETHER_STAR} com o {@code kind} no PDC. A
 * receita do beacon casa por MATERIAL, então aceitava o vale do coração — e a
 * receita do coração continua disponível enquanto ninguém absorveu aquele
 * coração. Resultado: estrela infinita e beacon infinito num servidor sem
 * Nether.
 *
 * <p>A guarda em {@link Recipes#onPrepareStar} só age em receita que NÃO é
 * deste plugin ({@link Recipes#foreignRecipe}). Essa decisão é lógica pura e é
 * aqui que ela é provada: a parte que precisa do servidor é o evento, e essa já
 * roda no jogo (testada no dev com uma bancada de verdade).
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
        // 1. Receita do próprio NDSHearts: a guarda NÃO age (é o craft do coração).
        eq(false, Recipes.foreignRecipe(new NamespacedKey("ndshearts", "gardener"), "NDSHearts"),
                "receita de coração não é bloqueada");

        // 2. Receita do vanilla: a guarda age (o beacon é o caso real).
        eq(true, Recipes.foreignRecipe(new NamespacedKey("minecraft", "beacon"), "NDSHearts"),
                "beacon é receita de fora");

        // 3. Receita de outro plugin também é de fora.
        eq(true, Recipes.foreignRecipe(new NamespacedKey("customcrafting", "qualquer"), "NDSHearts"),
                "receita de terceiro é de fora");

        // 4. Sem chave (receita inventada): o conservador é bloquear.
        eq(true, Recipes.foreignRecipe(null, "NDSHearts"), "receita sem chave é de fora");
        eq(true, Recipes.foreignRecipe(new NamespacedKey("minecraft", "beacon"), null),
                "sem nome de plugin, tudo é de fora");

        // 5. Namespace é minúsculo no Bukkit, nome do plugin não: comparar assim
        //    é o que impede a guarda de bloquear as PRÓPRIAS receitas.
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
