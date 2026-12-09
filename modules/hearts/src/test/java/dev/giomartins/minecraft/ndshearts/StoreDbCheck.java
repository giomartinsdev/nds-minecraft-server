package dev.giomartins.minecraft.ndshearts;

import java.util.List;
import java.util.UUID;
import java.util.logging.Logger;

/**
 * Self-check do {@link Store} contra um Postgres de verdade.
 *
 * <p>Sem framework e sem servidor de jogo: o plugin inteiro depende de o banco
 * responder o que este arquivo afirma. O que ele cobre é a regra mais cara:
 * **um coração pertence a um jogador só**, e PvP transfere em vez de copiar.
 *
 * <pre>
 *   docker run -d --name hstest -e POSTGRES_PASSWORD=pw -e POSTGRES_USER=minecraft \
 *       -e POSTGRES_DB=hearts -p 55432:5432 postgres:16-alpine
 *   NDS_HEARTS_DATABASE_URL='postgres://minecraft:pw@127.0.0.1:55432/hearts?sslmode=disable' \
 *   java -cp "target/test-classes:target/classes:$(cat target/cp.txt)" \
 *       dev.giomartins.minecraft.ndshearts.StoreDbCheck
 * </pre>
 *
 * <p>Ele APAGA as linhas que cria: rodar duas vezes não acumula lixo.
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

        // 1. Ninguém começa com nada.
        ok(store.ownedBy(a).isEmpty() && store.ownedBy(b).isEmpty(), "jogador novo começa vazio");
        ok(store.ownerOf(kind) == null, "coração novo não tem dono");

        // 2. Concessão respeita a posse única: o primeiro leva, o segundo não.
        ok(store.grant(kind, a), "primeiro jogador ganha o coração livre");
        ok(store.grant(kind, a), "conceder de novo ao mesmo dono é idempotente");
        ok(!store.grant(kind, b), "segundo jogador NÃO pode tomar sem PvP");
        ok(store.ownerOf(kind).equals(a), "dono em cache é o primeiro");

        // 3. Persistiu de verdade, não só no ConcurrentHashMap.
        store.flush();
        store.loadOwners();
        ok(store.ownedBy(a).contains(kind), "posse persistiu no banco");
        ok(store.ownedBy(b).isEmpty(), "o segundo continua sem nada");

        // 4. PvP não rouba: um `grant` para outro jogador não tira a posse.
        ok(!store.grant(kind, b), "grant não toma de quem já tem");
        ok(store.ownedBy(a).contains(kind) && store.ownedBy(b).isEmpty(),
                "a posse continua com o dono original");

        // 5. Progresso sobrevive a releitura e não é posse.
        ok(store.addProgress(a, kind, 1) == 1, "progresso começa e soma");
        ok(store.addProgress(a, kind, 2) == 3, "progresso acumula");
        store.flush();
        store.loadProgress(a);
        ok(store.progress(a, kind) == 3, "progresso persistiu");
        store.resetProgress(a, kind);
        store.flush();
        store.loadProgress(a);
        ok(store.progress(a, kind) == 0, "reset limpou o progresso");

        // 6. Admin transfere (assign), mesmo com dono atual.
        UUID previous = store.assign(kind, a);
        ok(previous.equals(b), "assign devolve o dono anterior");
        ok(store.ownedBy(a).contains(kind) && store.ownedBy(b).isEmpty(),
                "assign move a posse, sem cópia");
        store.flush();
        store.loadOwners();
        ok(store.ownedBy(a).contains(kind), "assign persistiu");

        // Limpeza: apaga o que este check criou.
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
