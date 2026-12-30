package dev.giomartins.minecraft.ndshearts;

import java.util.List;
import java.util.UUID;
import java.util.logging.Logger;

/**
 * Self-check of {@link Store} against the public NDS API.
 *
 * <p>It is the twin of {@link StoreDbCheck} for HTTP mode: the same script of
 * ownership, stealing, progress and cooldown, but going through {@code /v1/nds-hearts/*}
 * instead of direct Postgres. It exists because the restored server (Blaze) uses
 * exactly this path, and what can go wrong on it is what does not show up in
 * JDBC: field name, URL, key header, kind encoding.
 *
 * <p>To prove it really wrote, it opens a SECOND {@link Store} instance after
 * the flush. Reusing the same instance would read memory and a
 * PUT that never arrived would pass the check.
 *
 * <pre>
 *   NDS_HEARTS_API_URL='https://minecraft-api-dev.giomartins.dev' \
 *   NDS_HEARTS_API_KEY='…' \
 *   java -cp "target/test-classes:target/classes:$(cat target/cp.txt)" \
 *       dev.giomartins.minecraft.ndshearts.StoreApiCheck
 * </pre>
 *
 * <p>It DELETES the ownership and progress it creates. The cooldown uses a fixed uuid and is
 * an upsert, so running twice does not accumulate a row.
 */
public final class StoreApiCheck {

    /** Fixed on purpose: cooldown has no delete route and cannot accumulate. */
    private static final UUID ID = UUID.fromString("00000000-0000-0000-0000-0000000000aa");
    private static final UUID OTHER = UUID.fromString("00000000-0000-0000-0000-0000000000bb");

    public static void main(String[] args) {
        if (System.getenv("NDS_HEARTS_API_URL") == null
                || System.getenv("NDS_HEARTS_API_KEY") == null) {
            System.out.println("StoreApiCheck PULADO: sem NDS_HEARTS_API_URL/NDS_HEARTS_API_KEY");
            return;
        }
        Logger log = Logger.getLogger("check");
        String kind = "check-" + ID;
        String ability = "check-ability";

        Store store = new Store(log);
        store.migrate();
        store.loadOwners();

        // 1. clean initial state (from a previous run, too)
        store.release(kind);
        store.deleteProgress(ID);
        store.setCooldown(ID, ability, 0);
        store.flush();

        Store fresh = new Store(log);
        fresh.loadOwners();
        ok(fresh.ownerOf(kind) == null, "coração de teste começa sem dono");

        // 2. ownership persists and is unique
        ok(store.grant(kind, ID), "primeiro jogador ganha o coração livre");
        ok(!store.grant(kind, OTHER), "segundo jogador NÃO pode tomar sem PvP");
        store.flush();

        fresh = new Store(log);
        fresh.loadOwners();
        ok(ID.equals(fresh.ownerOf(kind)), "posse persistiu pela API");

        // 3. PvP does not steal: `grant` to another player does not take ownership
        ok(!store.grant(kind, OTHER), "grant não toma de quem já tem");
        store.flush();

        fresh = new Store(log);
        fresh.loadOwners();
        ok(ID.equals(fresh.ownerOf(kind)), "a posse continuou com o dono");
        ok(fresh.ownedBy(OTHER).isEmpty(), "o outro jogador não recebeu nada");

        // 4. progress persists
        ok(store.addProgress(ID, kind, 3) == 3, "progresso soma");
        store.flush();

        fresh = new Store(log);
        fresh.loadProgress(ID);
        fresh.flush();
        ok(fresh.progress(ID, kind) == 3, "progresso persistiu pela API");

        // 5. cooldown persists (it is what prevents relog from becoming an exploit)
        store.setCooldown(ID, ability, 123456789L);
        store.flush();

        fresh = new Store(log);
        fresh.loadProgress(ID);
        fresh.flush();
        ok(fresh.cooldownReady(ID, ability) == 123456789L, "recarga persistiu pela API");

        // 6. admin transfers and the final state is consistent
        store.assign(kind, ID);
        store.flush();
        fresh = new Store(log);
        fresh.loadOwners();
        ok(ID.equals(fresh.ownerOf(kind)), "assign persisted through the API");

        // 7. returning to the pool resets the trade counter for the next owner
        UUID current = ID;
        UUID other = OTHER;
        for (int i = 1; i <= Store.MAX_TRADES; i++) {
            ok(store.trade(kind, current, other) == Store.Trade.OK, "trade " + i);
            UUID swapped = current;
            current = other;
            other = swapped;
        }
        ok(store.trade(kind, current, other) == Store.Trade.RETIRED,
                "the sixth trade is refused");
        ok(store.transfers(kind) == Store.MAX_TRADES, "the test heart reached the limit");
        store.release(kind);
        store.flush();
        fresh = new Store(log);
        fresh.loadOwners();
        ok(fresh.ownerOf(kind) == null, "the heart returned to the pool");
        ok(fresh.transfers(kind) == 0, "the pool reset the trade counter through the API");
        ok(fresh.grant(kind, current), "the next owner acquires the heart");
        ok(fresh.transfers(kind) == 0, "the next ownership starts at 0 trades");
        fresh.flush();
        Store reopened = new Store(log);
        reopened.loadOwners();
        ok(reopened.transfers(kind) == 0, "the next owner starts at 0 trades via the API");

        // cleanup
        fresh.release(kind);
        fresh.deleteProgress(ID);
        fresh.flush();

        System.out.println("StoreApiCheck OK");
    }

    private static void ok(boolean condition, String what) {
        if (!condition) {
            throw new AssertionError(what);
        }
    }
}
