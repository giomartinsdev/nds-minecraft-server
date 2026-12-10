package dev.giomartins.minecraft.ndshearts;

import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;

/**
 * Self-check do reload do catálogo: quais receitas saem e quais ficam.
 *
 * <p>## Por que este check existe
 *
 * Reload de plugin passou a ser o caminho normal de atualização do NDSHearts
 * (o jar novo entra com {@code /plugman reload}). O {@code Catalog.load()} já
 * reconstrói o mapa de corações, mas {@code Recipes.register()} só percorre o
 * catálogo NOVO: um coração removido do {@code config.yml} continuaria com a
 * receita registrada no servidor e craftaria um item que o plugin não conhece
 * mais. O reload precisa LEMBRAR o que registrou e apagar o que sumiu.
 *
 * <p>## O que é testado, e o que não é
 *
 * A diferença de conjuntos é lógica pura: dá para provar sem servidor. A
 * chamada em si ({@code Bukkit.removeRecipe}) exige o jogo de pé; ela é a mesma
 * da primeira carga, que já funciona em produção. O check cobre os casos que
 * mudam a resposta: catálogo que cresce, que encolhe, kind renomeado, reload
 * repetido e catálogo vazio.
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
        // 1. Nada mudou: um reload não apaga e não recria receita à toa.
        eq(Set.of(), Recipes.staleKeys(List.of("zumbi", "blaze"), List.of("blaze", "zumbi")),
                "mesmo catálogo -> nenhuma receita órfã");

        // 2. Catálogo cresceu: só o kind novo entra; os antigos ficam.
        eq(Set.of(), Recipes.staleKeys(List.of("zumbi"), List.of("zumbi", "blaze")),
                "kind novo não é órfão");

        // 3. Catálogo encolheu: o kind removido é apagado.
        eq(Set.of("blaze"), Recipes.staleKeys(List.of("zumbi", "blaze"), List.of("zumbi")),
                "kind removido vira órfão");

        // 4. Kind renomeado é remoção + inclusão, não duplicata.
        eq(Set.of("zumbi"), Recipes.staleKeys(List.of("zumbi"), List.of("zumbi_antigo")),
                "renomear apaga o nome velho");

        // 5. Primeira carga (conjunto anterior vazio) não apaga nada.
        eq(Set.of(), Recipes.staleKeys(List.of(), List.of("zumbi")),
                "primeira carga -> nada a apagar");

        // 6. Remover todos os hearts apaga todas as receitas.
        eq(Set.of("zumbi", "blaze"), Recipes.staleKeys(List.of("zumbi", "blaze"), List.of()),
                "catálogo vazio -> tudo órfão");

        // 7. Sem repetição e em ordem estável (o LinkedHashSet da origem manda).
        Set<String> previous = new LinkedHashSet<>(List.of("zumbi", "zumbi", "blaze"));
        eq(List.of("zumbi", "blaze"),
                List.copyOf(Recipes.staleKeys(previous, List.of())),
                "sem duplicata, ordem do catálogo anterior");

        // 8. Nada nulo explode: catálogo ausente é tratado como vazio.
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
