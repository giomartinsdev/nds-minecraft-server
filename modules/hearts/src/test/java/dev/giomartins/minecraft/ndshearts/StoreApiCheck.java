package dev.giomartins.minecraft.ndshearts;

import java.util.List;
import java.util.UUID;
import java.util.logging.Logger;

/**
 * Self-check do {@link Store} contra a API pública do NDS.
 *
 * <p>É o gêmeo do {@link StoreDbCheck} para o modo HTTP: o mesmo roteiro de
 * posse, roubo, progresso e recarga, mas passando pelo {@code /v1/nds-hearts/*}
 * em vez do Postgres direto. Existe porque o servidor restaurado (Blaze) usa
 * exatamente este caminho, e o que pode dar errado nele é o que não aparece no
 * JDBC: nome de campo, URL, header de chave, encoding do kind.
 *
 * <p>Para provar que gravou de verdade, ele abre uma SEGUNDA instância do
 * {@link Store} depois do flush. Reusar a mesma instância leria a memória e um
 * PUT que nunca chegou passaria no check.
 *
 * <pre>
 *   NDS_HEARTS_API_URL='https://minecraft-api-dev.giomartins.dev' \
 *   NDS_HEARTS_API_KEY='…' \
 *   java -cp "target/test-classes:target/classes:$(cat target/cp.txt)" \
 *       dev.giomartins.minecraft.ndshearts.StoreApiCheck
 * </pre>
 *
 * <p>Ele APAGA a posse e o progresso que cria. A recarga usa um uuid fixo e é
 * upsert, então rodar duas vezes não acumula linha.
 */
public final class StoreApiCheck {

    /** Fixo de propósito: a recarga não tem rota de delete e não pode acumular. */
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

        // 1. estado inicial limpo (de uma execução anterior, inclusive)
        store.release(kind);
        store.deleteProgress(ID);
        store.setCooldown(ID, ability, 0);
        store.flush();

        Store fresh = new Store(log);
        fresh.loadOwners();
        ok(fresh.ownerOf(kind) == null, "coração de teste começa sem dono");

        // 2. posse persiste e é única
        ok(store.grant(kind, ID), "primeiro jogador ganha o coração livre");
        ok(!store.grant(kind, OTHER), "segundo jogador NÃO pode tomar sem PvP");
        store.flush();

        fresh = new Store(log);
        fresh.loadOwners();
        ok(ID.equals(fresh.ownerOf(kind)), "posse persistiu pela API");

        // 3. PvP não rouba: `grant` para outro jogador não tira a posse
        ok(!store.grant(kind, OTHER), "grant não toma de quem já tem");
        store.flush();

        fresh = new Store(log);
        fresh.loadOwners();
        ok(ID.equals(fresh.ownerOf(kind)), "a posse continuou com o dono");
        ok(fresh.ownedBy(OTHER).isEmpty(), "o outro jogador não recebeu nada");

        // 4. progresso persiste
        ok(store.addProgress(ID, kind, 3) == 3, "progresso soma");
        store.flush();

        fresh = new Store(log);
        fresh.loadProgress(ID);
        fresh.flush();
        ok(fresh.progress(ID, kind) == 3, "progresso persistiu pela API");

        // 5. recarga persiste (é o que impede relog de virar exploit)
        store.setCooldown(ID, ability, 123456789L);
        store.flush();

        fresh = new Store(log);
        fresh.loadProgress(ID);
        fresh.flush();
        ok(fresh.cooldownReady(ID, ability) == 123456789L, "recarga persistiu pela API");

        // 6. admin transfere e o estado final é consistente
        store.assign(kind, ID);
        store.flush();
        fresh = new Store(log);
        fresh.loadOwners();
        ok(ID.equals(fresh.ownerOf(kind)), "assign persistiu pela API");

        // limpeza
        store.release(kind);
        store.deleteProgress(ID);
        store.flush();

        System.out.println("StoreApiCheck OK");
    }

    private static void ok(boolean condition, String what) {
        if (!condition) {
            throw new AssertionError(what);
        }
    }
}
