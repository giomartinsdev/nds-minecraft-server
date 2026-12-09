package dev.giomartins.minecraft.ndshearts;

import java.util.List;
import java.util.UUID;
import java.util.logging.Logger;

/**
 * Self-check do que quebra em silêncio. Sem framework, sem servidor, sem rede.
 *
 * <pre>
 *   mvn -q test-compile
 *   mvn -q dependency:build-classpath -Dmdep.outputFile=target/cp.txt
 *   java -cp "target/test-classes:target/classes:$(cat target/cp.txt)" \
 *       dev.giomartins.minecraft.ndshearts.StoreCheck
 * </pre>
 *
 * <p>O que ele cobre é a conversão de credencial: é o único lugar onde um
 * caractere errado produz um pod que sobe, loga "coleção NÃO persiste" e segue
 * feliz — falha que nenhum health check pega. Também cobre o roubo parcial em
 * memória (HE1): o cache é o mesmo tipo que roda no servidor.
 */
public final class StoreCheck {

    public static void main(String[] args) {
        ok(Store.jdbcUrl("jdbc:postgresql://postgres:5432/db").equals("jdbc:postgresql://postgres:5432/db"),
                "jdbc passa intacto");
        ok(Store.jdbcUrl("postgres://u:p@postgres-dev.persistence-dev:5432/db?sslmode=disable")
                        .equals("jdbc:postgresql://postgres-dev.persistence-dev:5432/db?sslmode=disable"),
                "lib/pq -> jdbc, credencial fora, query preservada");
        ok(Store.jdbcUrl(null) == null, "sem url continua sem url");
        ok(Store.jdbcUrl("") .isEmpty(), "string vazia não vira jdbc");

        String[] c = Store.credentials("postgres://minecraft_api:se:nh@a:5432/b");
        ok(c != null && c[0].equals("minecraft_api"), "usuário separado");
        // Senha com ':' precisa sobreviver: só o PRIMEIRO ':' separa.
        ok(c != null && c[1].equals("se:nh"), "senha com ':' inteira");
        ok(Store.credentials("jdbc:postgresql://h/db") == null, "jdbc não tem credencial embutida");
        ok(Store.credentials("postgres://host/db") == null, "url sem '@' não tem credencial");

        grantNeverTakesFromAnotherOwner();
        releaseReturnsThePreviousOwner();

        System.out.println("StoreCheck OK");
    }

    /** PvP não rouba: `grant` nunca toma um coração de quem já é dono. */
    private static void grantNeverTakesFromAnotherOwner() {
        Store store = new Store(Logger.getLogger("StoreCheck"));
        if (store.configured()) {
            // Ambiente com banco/API real: não é o alvo deste check offline.
            return;
        }
        UUID first = UUID.randomUUID();
        UUID second = UUID.randomUUID();
        ok(store.grant("a", first), "grant a");
        ok(!store.grant("a", second), "grant não toma de quem já tem");
        ok(store.owns("a", first), "a posse continua com o primeiro");
        ok(store.ownedBy(second).isEmpty(), "o segundo não recebeu nada");
    }

    /** HE4/HE5: `release` devolve o dono anterior (ou null se já estava livre). */
    private static void releaseReturnsThePreviousOwner() {
        Store store = new Store(Logger.getLogger("StoreCheck"));
        if (store.configured()) {
            return;
        }
        UUID owner = UUID.randomUUID();
        ok(store.grant("x", owner), "grant x");
        ok(owner.equals(store.release("x")), "release devolve o dono");
        ok(store.release("x") == null, "release de coração livre é null");
        ok(store.ownerOf("x") == null, "coração voltou ao pool");
    }

    private static void ok(boolean condition, String what) {
        if (!condition) {
            throw new AssertionError(what);
        }
    }
}
