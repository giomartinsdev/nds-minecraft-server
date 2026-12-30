package dev.giomartins.minecraft.ndshearts;

import java.util.List;
import java.util.UUID;
import java.util.logging.Logger;

/**
 * Self-check of what breaks silently. No framework, no server, no network.
 *
 * <pre>
 *   mvn -q test-compile
 *   mvn -q dependency:build-classpath -Dmdep.outputFile=target/cp.txt
 *   java -cp "target/test-classes:target/classes:$(cat target/cp.txt)" \
 *       dev.giomartins.minecraft.ndshearts.StoreCheck
 * </pre>
 *
 * <p>What it covers is credential conversion: it is the only place where a
 * wrong character produces a pod that boots, logs "collection DOES NOT persist" and carries on
 * happily — a failure no health check catches. It also covers partial theft in
 * memory (HE1): the cache is the same type that runs on the server.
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
        // A password with ':' must survive: only the FIRST ':' separates.
        ok(c != null && c[1].equals("se:nh"), "senha com ':' inteira");
        ok(Store.credentials("jdbc:postgresql://h/db") == null, "jdbc não tem credencial embutida");
        ok(Store.credentials("postgres://host/db") == null, "url sem '@' não tem credencial");

        grantNeverTakesFromAnotherOwner();
        releaseReturnsThePreviousOwner();
        tradeStopsAtTheLimit();
        tradeRefusesAStranger();

        System.out.println("StoreCheck OK");
    }

    /** PvP does not steal: `grant` never takes a heart from whoever already owns it. */
    private static void grantNeverTakesFromAnotherOwner() {
        Store store = new Store(Logger.getLogger("StoreCheck"));
        if (store.configured()) {
            // Environment with a real database/API: not the target of this offline check.
            return;
        }
        UUID first = UUID.randomUUID();
        UUID second = UUID.randomUUID();
        ok(store.grant("a", first), "grant a");
        ok(!store.grant("a", second), "grant não toma de quem já tem");
        ok(store.owns("a", first), "a posse continua com o primeiro");
        ok(store.ownedBy(second).isEmpty(), "o segundo não recebeu nada");
    }

    /** HE4/HE5: `release` returns the previous owner (or null if already free). */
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

    /** The market rule: after MAX_TRADES trades, only letting go is possible. */
    private static void tradeStopsAtTheLimit() {
        Store store = new Store(Logger.getLogger("StoreCheck"));
        if (store.configured()) {
            return;
        }
        UUID first = UUID.randomUUID();
        UUID second = UUID.randomUUID();
        ok(store.grant("y", first), "grant y");
        ok(store.transfers("y") == 0, "coração novo começa com 0 trocas");
        UUID from = first;
        UUID to = second;
        for (int i = 1; i <= Store.MAX_TRADES; i++) {
            ok(store.trade("y", from, to) == Store.Trade.OK, "troca " + i);
            ok(store.transfers("y") == i, "contador depois da troca " + i);
            UUID swapped = from;
            from = to;
            to = swapped;
        }
        ok(store.trade("y", from, to) == Store.Trade.RETIRED, "a sexta troca é recusada");
        ok(store.transfers("y") == Store.MAX_TRADES, "o limite não estoura");
        ok(store.ownerOf("y").equals(from), "a recusa não muda o dono");
        ok(store.release("y").equals(from), "release devolve o dono atual");
        ok(store.transfers("y") == Store.MAX_TRADES, "release NÃO zera o contador");
        ok(store.grant("y", first), "o coração volta ao pool conquistável");
        ok(store.transfers("y") == Store.MAX_TRADES, "quem conquista de novo herda o limite");
        // The cycle the separate table prevents: hitting the limit, letting go,
        // recrafting and trying to trade again.
        ok(store.trade("y", first, second) == Store.Trade.RETIRED,
                "coração aposentado continua aposentado depois do pool");
    }

    /** Only the owner trades: a request from someone else does not move ownership. */
    private static void tradeRefusesAStranger() {
        Store store = new Store(Logger.getLogger("StoreCheck"));
        if (store.configured()) {
            return;
        }
        UUID owner = UUID.randomUUID();
        UUID stranger = UUID.randomUUID();
        ok(store.grant("z", owner), "grant z");
        ok(store.trade("z", stranger, UUID.randomUUID()) == Store.Trade.NOT_OWNER,
                "quem não é dono não troca");
        ok(store.ownerOf("z").equals(owner), "o dono de z não mudou");
        ok(store.transfers("z") == 0, "pedido recusado não gasta troca");
    }

    private static void ok(boolean condition, String what) {
        if (!condition) {
            throw new AssertionError(what);
        }
    }
}
