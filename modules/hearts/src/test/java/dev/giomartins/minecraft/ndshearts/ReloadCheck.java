package dev.giomartins.minecraft.ndshearts;

import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;

/**
 * Self-check of catalog reload: which recipes leave and which stay.
 *
 * <p>## Why this check exists
 *
 * Plugin reload became NDSHearts' normal update path
 * (the new jar enters with {@code /plugman reload}). {@code Catalog.load()} already
 * rebuilds the heart map, but {@code Recipes.register()} only walks the NEW
 * catalog: a heart removed from {@code config.yml} would keep its
 * recipe registered on the server and craft an item the plugin no longer
 * knows. Reload must REMEMBER what it registered and delete what disappeared.
 *
 * <p>## What is tested, and what is not
 *
 * The set difference is pure logic: it can be proved without a server. The
 * call itself ({@code Bukkit.removeRecipe}) requires the game running; it is the same
 * as the first load, which already works in production. The check covers the cases that
 * change the answer: catalog that grows, shrinks, renamed kind, repeated
 * reload and empty catalog.
 *
 * <pre>
 *   mvn -q -o test-compile
 *   mvn -q -o dependency:build-classpath -Dmdep.outputFile=target/cp.txt
 *   java -cp "target/test-classes:target/classes:$(cat target/cp.txt)" \
 *       dev.giomartins.minecraft.ndshearts.ReloadCheck
 * </pre>
 */
public final class ReloadCheck {

    public static void main(String[] args) {
        // 1. Nothing changed: a reload does not delete and recreate recipes for nothing.
        eq(Set.of(), Recipes.staleKeys(List.of("zumbi", "blaze"), List.of("blaze", "zumbi")),
                "mesmo catálogo -> nenhuma receita órfã");

        // 2. Catalog grew: only the new kind enters; the old ones stay.
        eq(Set.of(), Recipes.staleKeys(List.of("zumbi"), List.of("zumbi", "blaze")),
                "kind novo não é órfão");

        // 3. Catalog shrank: the removed kind is deleted.
        eq(Set.of("blaze"), Recipes.staleKeys(List.of("zumbi", "blaze"), List.of("zumbi")),
                "kind removido vira órfão");

        // 4. Renamed kind is removal + addition, not a duplicate.
        eq(Set.of("zumbi"), Recipes.staleKeys(List.of("zumbi"), List.of("zumbi_antigo")),
                "renomear apaga o nome velho");

        // 5. First load (empty previous set) deletes nothing.
        eq(Set.of(), Recipes.staleKeys(List.of(), List.of("zumbi")),
                "primeira carga -> nada a apagar");

        // 6. Removing all hearts deletes all recipes.
        eq(Set.of("zumbi", "blaze"), Recipes.staleKeys(List.of("zumbi", "blaze"), List.of()),
                "catálogo vazio -> tudo órfão");

        // 7. No repetition and in stable order (the source LinkedHashSet decides).
        Set<String> previous = new LinkedHashSet<>(List.of("zumbi", "zumbi", "blaze"));
        eq(List.of("zumbi", "blaze"),
                List.copyOf(Recipes.staleKeys(previous, List.of())),
                "sem duplicata, ordem do catálogo anterior");

        // 8. Nothing null explodes: a missing catalog is treated as empty.
        eq(Set.of(), Recipes.staleKeys(null, null), "null -> vazio");

        System.out.println("ReloadCheck OK: 8 casos");
    }

    private static void eq(Object expected, Object actual, String label) {
        if (!expected.equals(actual)) {
            throw new AssertionError(label + ": esperado " + expected + ", veio " + actual);
        }
        System.out.println("  ok  " + label);
    }
}
