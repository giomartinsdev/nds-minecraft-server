package dev.giomartins.minecraft.ndshearts;

import java.util.List;
import java.util.UUID;
import java.util.logging.Logger;

/**
 * Self-check of {@link Store} against a real Postgres.
 *
 * <p>Without a framework and without a game server: the entire plugin depends on the database
 * answering what this file claims. What it covers is the most expensive rule:
 * **one heart belongs to only one player**, and PvP transfers instead of copying.
 *
 * <pre>
 *   docker run -d --name hstest -e POSTGRES_PASSWORD=pw -e POSTGRES_USER=minecraft \
 *       -e POSTGRES_DB=hearts -p 55432:5432 postgres:16-alpine
 *   NDS_HEARTS_DATABASE_URL='postgres://minecraft:pw@127.0.0.1:55432/hearts?sslmode=disable' \
 *   java -cp "target/test-classes:target/classes:$(cat target/cp.txt)" \
 *       dev.giomartins.minecraft.ndshearts.StoreDbCheck
 * </pre>
 *
 * <p>It DELETES the rows it creates: running twice does not accumulate trash.
 */
public final class StoreDbCheck {

    public static void main(String[] args) {
        if (System.getenv("NDS_HEARTS_DATABASE_URL") == null) {
            System.out.println("StoreDbCheck PULADO: sem NDS_HEARTS_DATABASE_URL");
            return;
        }
        Store store = new Store(Logger.getLogger("check"));
        store.migrate();
        store.loadOwners();

        UUID a = UUID.randomUUID();
        UUID b = UUID.randomUUID();
        String kind = "check-" + a;

        // 1. Nobody starts with anything.
        ok(store.ownedBy(a).isEmpty() && store.ownedBy(b).isEmpty(), "jogador novo começa vazio");
        ok(store.ownerOf(kind) == null, "coração novo não tem dono");

        // 2. Grant respects single ownership: the first takes it, the second does not.
        ok(store.grant(kind, a), "primeiro jogador ganha o coração livre");
        ok(store.grant(kind, a), "conceder de novo ao mesmo dono é idempotente");
        ok(!store.grant(kind, b), "segundo jogador NÃO pode tomar sem PvP");
        ok(store.ownerOf(kind).equals(a), "dono em cache é o primeiro");

        // 3. It really persisted, not just in the ConcurrentHashMap.
        store.flush();
        store.loadOwners();
        ok(store.ownedBy(a).contains(kind), "posse persistiu no banco");
        ok(store.ownedBy(b).isEmpty(), "o segundo continua sem nada");

        // 4. PvP does not steal: a `grant` to another player does not take ownership.
        ok(!store.grant(kind, b), "grant não toma de quem já tem");
        ok(store.ownedBy(a).contains(kind) && store.ownedBy(b).isEmpty(),
                "a posse continua com o dono original");

        // 5. Progress survives a reread and is not ownership.
        ok(store.addProgress(a, kind, 1) == 1, "progresso começa e soma");
        ok(store.addProgress(a, kind, 2) == 3, "progresso acumula");
        store.flush();
        store.loadProgress(a);
        ok(store.progress(a, kind) == 3, "progresso persistiu");
        store.resetProgress(a, kind);
        store.flush();
        store.loadProgress(a);
        ok(store.progress(a, kind) == 0, "reset limpou o progresso");

        // 6. admin transfers (assign), even with a current owner.
        UUID previous = store.assign(kind, a);
        ok(previous.equals(b), "assign returns the previous owner");
        ok(store.ownedBy(a).contains(kind) && store.ownedBy(b).isEmpty(),
                "assign moves ownership without copying");
        store.flush();
        store.loadOwners();
        ok(store.ownedBy(a).contains(kind), "assign persisted");

        // 7. returning to the pool resets the trade counter, both in memory and in
        // the database; the next owner starts at 0/5.
        store.assign(kind, b);
        UUID current = b;
        UUID other = a;
        for (int i = 1; i <= Store.MAX_TRADES; i++) {
            ok(store.trade(kind, current, other) == Store.Trade.OK, "trade " + i);
            UUID swapped = current;
            current = other;
            other = swapped;
        }
        ok(store.trade(kind, current, other) == Store.Trade.RETIRED,
                "the sixth trade is refused");
        ok(store.transfers(kind) == Store.MAX_TRADES, "the heart reached the limit");
        store.release(kind);
        ok(store.transfers(kind) == 0, "release resets the counter in memory");
        store.flush();
        store.loadOwners();
        ok(store.ownerOf(kind) == null, "the released heart is free in the database");
        ok(store.grant(kind, current), "the heart can be acquired again");
        ok(store.transfers(kind) == 0, "the next ownership starts at 0 trades");
        store.flush();
        store.loadOwners();
        ok(store.transfers(kind) == 0, "the reset persisted in the database");

        // Cleanup: deletes what this check created.
        store.release(kind);
        store.deleteProgress(a);
        store.flush();
        store.loadOwners();
        ok(store.ownerOf(kind) == null, "cleanup removeu a posse de teste");

        System.out.println("StoreDbCheck OK");
    }

    private static void ok(boolean condition, String what) {
        if (!condition) {
            throw new AssertionError(what);
        }
    }
}
