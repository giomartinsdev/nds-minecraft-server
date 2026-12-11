package dev.giomartins.minecraft.ndshearts;

import java.sql.Connection;
import java.sql.DriverManager;
import java.sql.PreparedStatement;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import java.util.logging.Level;

/**
 * A posse dos corações, no Postgres.
 *
 * <p>## Três tabelas e uma regra
 *
 * <pre>
 *   nds_hearts_owners    (kind pk, owner, acquired_at)  — “este coração é de quem”
 *   nds_hearts_transfers (kind pk, transfers)           — “quantas vezes já trocou”
 *   nds_hearts_progress  (uuid, kind, progress)         — “quanto falta para conquistar”
 * </pre>
 *
 * {@code kind} é chave primária: um coração pertence a UM jogador no mundo
 * inteiro. Não existe linha para “dois donos”, não existe item no chão, não
 * existe duplicata. Matar outro jogador é um {@code update ... where owner = vezima}
 * e a exclusividade fica no banco, não numa checagem.
 *
 * <p>O contador fica em tabela própria porque a posse e a vida útil têm ciclos
 * diferentes: a posse volta ao pool, o contador não. Ver {@link #transfers}.
 *
 * <p>## Por que o cache é autoritativo e a escrita é assíncrona
 *
 * A GUI e a reaplicação de vida leem no mesmo tick do clique. Um SELECT por
 * abertura de tela seria latência na cara do jogador; um INSERT no meio de um
 * {@code EntityDeathEvent} bloquearia a thread do jogo. Então a memória é o
 * retrato do momento e um escritor único persiste em ordem. {@link #flush()}
 * fecha a fila no desligamento.
 *
 * <p>Single-server por enquanto: o cache carrega a tabela inteira no boot. Se
 * dois servidores compartilharem o banco, a constraint ainda impede posse dupla,
 * mas cada cache precisaria recarregar — está anotado aqui para não ser surpresa.
 */
final class Store {

    /**
     * Quantas vezes um coração pode trocar de dono antes de virar intocável.
     *
     * <p>É regra do mecanismo, não configuração: a API desenha o mesmo número no
     * botão ("Trocas: 2/5"), então mudar aqui exige mudar o contrato com ela.
     */
    static final int MAX_TRADES = 5;

    /** Resultado de uma troca de dono pedida pelo jogo (doação ou venda). */
    enum Trade {
        /** A posse passou para o novo dono. */
        OK,
        /** O coração não está mais com quem pediu a troca. */
        NOT_OWNER,
        /** O coração já gastou todas as trocas: só abrir mão. */
        RETIRED
    }

    private final java.util.logging.Logger log;
    private final String url;
    private final String user;
    private final String password;
    /** Espelho HTTP; {@code null} quando o Postgres direto (ou a memória) é o backend. */
    private final HttpBackend http;

    /** Um escritor só: as escritas chegam em ordem, e a última a chegar vence. */
    private final java.util.concurrent.ExecutorService writer =
            java.util.concurrent.Executors.newSingleThreadExecutor(r -> {
                Thread t = new Thread(r, "NDSHearts-store");
                t.setDaemon(true);
                return t;
            });

    /**
     * Leitor de fundo: um join não pode pagar uma ida HTTP na thread do jogo.
     * Separado do {@link #writer} para que um GET lento não atrase a gravação
     * de um roubo que está na fila.
     */
    private final java.util.concurrent.ExecutorService loader =
            java.util.concurrent.Executors.newSingleThreadExecutor(r -> {
                Thread t = new Thread(r, "NDSHearts-loader");
                t.setDaemon(true);
                return t;
            });

    /** kind -> dono. A verdade em memória, espelho de {@code nds_hearts_owners}. */
    private final Map<String, UUID> owners = new ConcurrentHashMap<>();
    /**
     * kind -> quantas vezes a posse já trocou de dono.
     *
     * <p>O limite de trocas é regra do mecanismo: depois de {@link #MAX_TRADES}
     * o coração não é mais doado nem vendido, só devolvido ao mundo
     * ({@link #release}). O contador é do CORAÇÃO, não da posse: ele NÃO zera
     * quando o coração volta ao pool. Sem isso, um coração craftável teria a
     * volta mais óbvia do mundo — guardar os ingredientes, bater o limite,
     * abrir mão e recraftar. O espelho durável é {@code nds_hearts_transfers}.
     */
    private final Map<String, Integer> transfers = new ConcurrentHashMap<>();
    /** dono -> kinds. Índice reverso para aplicar vida sem varrer a tabela. */
    private final Map<UUID, Set<String>> byOwner = new ConcurrentHashMap<>();
    /** (jogador, kind) -> progresso. Só de quem está online; carregado no join. */
    private final Map<UUID, Map<String, Integer>> progress = new ConcurrentHashMap<>();
    /** "uuid|habilidade" -> instante (ms) em que a recarga termina. */
    private final Map<String, Long> cooldowns = new ConcurrentHashMap<>();
    /**
     * A tabela de donos veio inteira? Um {@code grant} com isto falso viraria
     * transferência silenciosa em cima de quem já tinha o coração.
     */
    private volatile boolean ownersLoaded;

    Store(java.util.logging.Logger log) {
        this(log, null);
    }

    /**
     * @param config o {@code config.yml} do plugin, ou {@code null} para ler só
     *               as variáveis de ambiente (o self-check usa assim)
     */
    Store(java.util.logging.Logger log, org.bukkit.configuration.file.FileConfiguration config) {
        this.log = log;

        // Precedência: ambiente > config.yml > memória. O dev no Kubernetes
        // continua usando `NDS_HEARTS_DATABASE_URL`; o servidor restaurado, que
        // não consegue exportar env, aponta para a API pelo arquivo.
        String apiUrl = setting("NDS_HEARTS_API_URL", config, "storage.api-url");
        String apiKey = setting("NDS_HEARTS_API_KEY", config, "storage.api-key");
        if (!apiUrl.isBlank() && apiKey.isBlank()) {
            log.warning("NDS_HEARTS_API_URL sem NDS_HEARTS_API_KEY — a API não será usada");
        }
        this.http = apiUrl.isBlank() || apiKey.isBlank()
                ? null
                : new HttpBackend(log, apiUrl, apiKey);

        this.url = setting("NDS_HEARTS_DATABASE_URL", config, "storage.database-url");
        String[] fromUrl = credentials(url);
        this.user = fromUrl != null
                ? fromUrl[0]
                : setting("NDS_HEARTS_DATABASE_USER", config, "storage.database-user");
        this.password = fromUrl != null
                ? fromUrl[1]
                : setting("NDS_HEARTS_DATABASE_PASSWORD", config, "storage.database-password");

        if (http != null) {
            log.info("NDSHearts vai persistir pela API " + apiUrl);
        }
    }

    private static String setting(
            String env, org.bukkit.configuration.file.FileConfiguration config, String path) {
        String value = System.getenv(env);
        if (value != null && !value.isBlank()) {
            return value.trim();
        }
        if (config == null) {
            return "";
        }
        return config.getString(path, "").trim();
    }

    boolean configured() {
        return http != null || (url != null && !url.isBlank());
    }

    /** Cria o schema. Idempotente; roda uma vez no boot. */
    void migrate() {
        if (http != null) {
            http.migrate();
            log.info("persistência do NDSHearts pela API");
            return;
        }
        if (!configured()) {
            log.warning("sem NDS_HEARTS_API_URL nem NDS_HEARTS_DATABASE_URL"
                    + " — a posse NÃO persiste");
            return;
        }
        try (Connection c = connect()) {
            for (String ddl : new String[] {
                """
                create table if not exists nds_hearts_owners (
                  kind        text primary key,
                  owner       uuid not null,
                  transfers   integer not null default 0,
                  acquired_at timestamptz not null default now()
                )
                """,
                """
                alter table nds_hearts_owners
                  add column if not exists transfers integer not null default 0
                """,
                """
                create table if not exists nds_hearts_progress (
                  uuid     uuid not null,
                  kind     text not null,
                  progress integer not null default 0,
                  primary key (uuid, kind)
                )
                """,
                """
                create table if not exists nds_hearts_transfers (
                  kind      text primary key,
                  transfers integer not null default 0
                )
                """,
                """
                insert into nds_hearts_transfers (kind, transfers)
                select kind, transfers from nds_hearts_owners
                on conflict (kind) do update
                  set transfers = greatest(nds_hearts_transfers.transfers, excluded.transfers)
                """,
                """
                create table if not exists nds_hearts_cooldowns (
                  uuid     uuid not null,
                  ability  text not null,
                  ready_at bigint not null,
                  primary key (uuid, ability)
                )
                """
            }) {
                try (PreparedStatement ps = c.prepareStatement(ddl)) {
                    ps.execute();
                }
            }
            log.info("schema de posse do NDSHearts pronto");
        } catch (SQLException e) {
            // Banco fora não pode impedir o jogo de subir. O cache da sessão
            // continua valendo; a persistência fica para quando o banco voltar.
            log.log(Level.SEVERE, "falha ao migrar o schema do NDSHearts", e);
        }
    }

    // ------------------------------------------------------------------ leitura

    /** Carrega a tabela de donos inteira. Uma vez no boot; barata por definição. */
    void loadOwners() {
        owners.clear();
        byOwner.clear();
        transfers.clear();

        if (http != null) {
            // Sem a tabela, "livre" é mentira: um `grant` passaria por cima do
            // dono de verdade. Tenta três vezes e, se não vier, deixa
            // `ownersLoaded` falso — aí só o admin (`assign`) escreve.
            HttpBackend.Snapshot loaded = null;
            for (int attempt = 1; attempt <= 3 && loaded == null; attempt++) {
                loaded = http.loadOwners();
                if (loaded == null && attempt < 3) {
                    try {
                        Thread.sleep(1000);
                    } catch (InterruptedException e) {
                        Thread.currentThread().interrupt();
                        break;
                    }
                }
            }
            if (loaded == null) {
                log.severe("não consegui carregar a posse dos corações pela API —"
                        + " conquista PvE fica bloqueada até o próximo restart");
                return;
            }
            loaded.owners().forEach((kind, row) -> {
                index(kind, row.owner());
                transfers.put(kind, row.transfers());
            });
            // Contadores de corações no pool: sem eles, craftar um coração que
            // bateu o limite o faria parecer novo.
            loaded.transfers().forEach((kind, count) -> transfers.merge(kind, count, Math::max));
            ownersLoaded = true;
            return;
        }

        if (!configured()) {
            return;
        }
        try (Connection c = connect()) {
            try (PreparedStatement ps = c.prepareStatement(
                    "select kind, owner, transfers from nds_hearts_owners");
                    ResultSet rs = ps.executeQuery()) {
                while (rs.next()) {
                    String kind = rs.getString(1);
                    index(kind, rs.getObject(2, UUID.class));
                    transfers.put(kind, rs.getInt(3));
                }
            }
            try (PreparedStatement ps = c.prepareStatement(
                    "select kind, transfers from nds_hearts_transfers");
                    ResultSet rs = ps.executeQuery()) {
                while (rs.next()) {
                    transfers.merge(rs.getString(1), rs.getInt(2), Math::max);
                }
            }
            ownersLoaded = true;
        } catch (SQLException e) {
            log.log(Level.SEVERE, "falha ao carregar os donos dos corações —"
                    + " conquista PvE fica bloqueada até o próximo restart", e);
        }
    }

    /**
     * Carrega o progresso de um jogador. Chamado no join.
     *
     * <p>No modo JDBC é síncrono: uma ida ao banco local é barata e já era o
     * comportamento antes. No modo API enfileira no {@link #loader}, porque uma
     * requisição HTTP na thread do jogo congelaria o servidor inteiro no join.
     */
    void loadProgress(UUID id) {
        if (http != null) {
            loadProgressAsync(id);
            return;
        }
        progress.put(id, new ConcurrentHashMap<>(loadProgressLocal(id)));
    }

    /**
     * Variante que nunca bloqueia a thread do jogo.
     *
     * <p>O merge é {@code max}, não substituição: se o jogador matou um mob
     * enquanto o GET ainda voava, o incremento em memória é mais novo que a
     * resposta e não pode ser sobrescrito por ela. O mesmo vale para a recarga:
     * usar a habilidade durante o pré-carregamento grava um instante maior.
     */
    private void loadProgressAsync(UUID id) {
        loader.execute(() -> {
            Map<String, Integer> loaded = http.loadProgress(id);
            if (loaded != null) {
                Map<String, Integer> target =
                        progress.computeIfAbsent(id, k -> new ConcurrentHashMap<>());
                loaded.forEach((kind, value) -> target.merge(kind, value, Math::max));
            }

            Map<String, Long> rows = http.loadCooldowns(id);
            if (rows == null) {
                return;
            }
            for (Map.Entry<String, Long> e : rows.entrySet()) {
                cooldowns.merge(id + "|" + e.getKey(), e.getValue(), Math::max);
            }
        });
    }

    private Map<String, Integer> loadProgressLocal(UUID id) {
        Map<String, Integer> map = new LinkedHashMap<>();
        if (!configured()) {
            return map;
        }
        try (Connection c = connect();
                PreparedStatement ps = c.prepareStatement(
                        "select kind, progress from nds_hearts_progress where uuid = ?")) {
            ps.setObject(1, id);
            try (ResultSet rs = ps.executeQuery()) {
                while (rs.next()) {
                    map.put(rs.getString(1), rs.getInt(2));
                }
            }
        } catch (SQLException e) {
            log.log(Level.WARNING, "falha ao ler o progresso de " + id, e);
        }
        return map;
    }

    Set<String> ownedBy(UUID id) {
        return Set.copyOf(byOwner.getOrDefault(id, Set.of()));
    }

    UUID ownerOf(String kind) {
        return owners.get(kind);
    }

    /** Quantas vezes a posse deste coração já trocou de dono (0 = novo). */
    int transfers(String kind) {
        return transfers.getOrDefault(kind, 0);
    }

    /** O jogador é dono deste kind? Checagem por posse, não por progresso. */
    boolean owns(String kind, UUID id) {
        return id != null && id.equals(owners.get(kind));
    }

    int progress(UUID id, String kind) {
        Map<String, Integer> map = progress.get(id);
        return map == null ? 0 : map.getOrDefault(kind, 0);
    }

    // ------------------------------------------------------------------ escrita

    /**
     * Concede o coração se ele estiver livre.
     *
     * @return {@code true} se o jogador passou a ser o dono (ou já era);
     *         {@code false} se o coração pertence a outra pessoa
     */
    synchronized boolean grant(String kind, UUID owner) {
        UUID current = owners.get(kind);
        if (current != null) {
            return current.equals(owner);
        }
        if (configured() && !ownersLoaded) {
            // Cache vazio por falha de leitura não é "coração livre". Deixar
            // gravar aqui transferiria a posse de quem está offline.
            return false;
        }
        index(kind, owner);
        // Conquista NÃO zera o contador: se o coração já bateu o limite e voltou
        // ao pool, quem o conquista de novo recebe um coração aposentado. É o
        // que impede "abrir mão e recraftar" de virar troca infinita.
        writeOwnerAsync(kind, owner);
        return true;
    }

    /**
     * Entrega o coração a um jogador, tirando de quem tinha — o `/ndsa dar`.
     *
     * <p>Diferente de {@link #grant}, que respeita a posse: aqui é ato de admin,
     * e a intenção explícita é transferir.
     */
    synchronized UUID assign(String kind, UUID owner) {
        UUID previous = owners.get(kind);
        if (owner.equals(previous)) {
            return previous;
        }
        if (previous != null) {
            Set<String> set = byOwner.get(previous);
            if (set != null) {
                set.remove(kind);
            }
        }
        index(kind, owner);
        writeOwnerAsync(kind, owner);
        return previous;
    }

    /**
     * Passa a posse de um coração e gasta uma das trocas dele.
     *
     * <p>É o caminho do JOGO (doação e venda), diferente de {@link #assign}, que
     * é ato de admin e não cobra troca: uma correção de staff não pode queimar a
     * vida útil de um coração.
     *
     * @return {@link Trade#NOT_OWNER} se {@code from} já não é o dono,
     *         {@link Trade#RETIRED} se o coração já gastou as
     *         {@link #MAX_TRADES} trocas, {@link Trade#OK} se a posse passou
     */
    synchronized Trade trade(String kind, UUID from, UUID to) {
        UUID current = owners.get(kind);
        if (current == null || !current.equals(from)) {
            return Trade.NOT_OWNER;
        }
        if (from.equals(to)) {
            return Trade.OK;
        }
        int done = transfers.getOrDefault(kind, 0);
        if (done >= MAX_TRADES) {
            return Trade.RETIRED;
        }
        Set<String> set = byOwner.get(from);
        if (set != null) {
            set.remove(kind);
        }
        index(kind, to);
        transfers.put(kind, done + 1);
        writeOwnerAsync(kind, to);
        return Trade.OK;
    }

    /**
     * Remove um coração de um jogador, se ele for o dono.
     *
     * <p>É o "tirar" da aba de admin do {@code /ndsa}: só apaga a posse de quem
     * realmente a tem, então um clique repetido não mexe no coração de outro.
     *
     * @return {@code true} se o jogador tinha o coração e ele foi removido
     */
    synchronized boolean revoke(UUID owner, String kind) {
        UUID current = owners.get(kind);
        if (current == null || !current.equals(owner)) {
            return false;
        }
        owners.remove(kind);
        Set<String> set = byOwner.get(owner);
        if (set != null) {
            set.remove(kind);
        }
        deleteOwnerAsync(owner, kind);
        return true;
    }

    /**
     * Remove TODOS os corações de um jogador — o botão "Tirar todos" da aba de
     * admin.
     *
     * <p>Não é um caminho de jogo: no jogo, coração só sai por PvP. A exclusão é
     * de propósito, e por isso mora atrás do {@code /ndsa}.
     */
    synchronized void revokeAll(UUID owner) {
        Set<String> owned = byOwner.remove(owner);
        if (owned == null || owned.isEmpty()) {
            return;
        }
        for (String kind : owned) {
            owners.remove(kind);
        }
        deleteOwnersAsync(owner);
    }

    /**
     * Quando a habilidade fica pronta de novo (epoch ms; 0 = pronta).
     *
     * <p>Recarga é do JOGADOR + habilidade, não do coração: doar e receber de
     * volta não zera a espera. Fica no Postgres para um restart não virar
     * exploit — a leitura é síncrona porque só acontece no uso (raro).
     */
    long cooldownReady(UUID id, String ability) {
        String key = id + "|" + ability;
        Long memory = cooldowns.get(key);
        if (memory != null) {
            return memory;
        }
        if (http != null) {
            // O join já copiou a tabela do jogador para a memória. Um miss aqui
            // significa que a linha não existe — ou que o pré-carregamento
            // falhou porque a API estava fora, e nesse caso a escrita também
            // falha. Pagar um GET na thread do jogo por causa disso não se paga.
            return 0;
        }
        if (!configured()) {
            return 0;
        }
        try (Connection c = connect();
                PreparedStatement ps = c.prepareStatement(
                        "select ready_at from nds_hearts_cooldowns where uuid = ? and ability = ?")) {
            ps.setObject(1, id);
            ps.setString(2, ability);
            try (ResultSet rs = ps.executeQuery()) {
                long ready = rs.next() ? rs.getLong(1) : 0;
                cooldowns.put(key, ready);
                return ready;
            }
        } catch (SQLException e) {
            log.log(Level.WARNING, "falha ao ler a recarga de " + ability + " de " + id, e);
            return 0;
        }
    }

    /** Grava a recarga — memória na hora, banco/API na fila. */
    void setCooldown(UUID id, String ability, long readyAt) {
        String key = id + "|" + ability;
        cooldowns.put(key, readyAt);
        writeCooldownAsync(id, ability, readyAt);
    }

    /** Progresso de conquista; devolve o valor novo. */
    int addProgress(UUID id, String kind, int delta) {
        Map<String, Integer> map =
                progress.computeIfAbsent(id, k -> new ConcurrentHashMap<>());
        int next = map.merge(kind, delta, Integer::sum);
        writeProgressAsync(id, kind, next);
        return next;
    }

    void resetProgress(UUID id, String kind) {
        Map<String, Integer> map = progress.get(id);
        if (map != null) {
            map.remove(kind);
        }
        deleteProgressAsync(id, kind);
    }

    /** Solta o progresso e as recargas da memória (não do banco) de quem saiu. */
    void forget(UUID id) {
        progress.remove(id);
        cooldowns.keySet().removeIf(key -> key.startsWith(id + "|"));
    }

    /**
     * Remove a posse e devolve o coração ao pool.
     *
     * <p>Usado pela inatividade e pela morte natural, além do self-check.
     *
     * @return o dono anterior, ou {@code null} se o coração já estava livre
     */
    synchronized UUID release(String kind) {
        UUID previous = owners.remove(kind);
        if (previous == null) {
            return null;
        }
        // O contador FICA. O coração pode voltar a ser conquistado/craftado, mas
        // não volta a ser negociável: 5 trocas é o fim da vida dele no mercado.
        Set<String> set = byOwner.get(previous);
        if (set != null) {
            set.remove(kind);
        }
        deleteOwnerAsync(previous, kind);
        return previous;
    }

    /** Foto da tabela de donos (kind -> dono), para a varredura de inatividade. */
    Map<String, UUID> allOwners() {
        return Map.copyOf(owners);
    }

    void deleteProgress(UUID id) {
        progress.remove(id);
        deleteProgressAsync(id);
    }

    /**
     * Espera a fila esvaziar. Chamado no {@code onDisable}: sem isto um restart
     * com uma gravação pendente perderia a última mudança.
     */
    void flush() {
        if (!configured()) {
            return;
        }
        try {
            writer.submit(() -> {}).get(10, java.util.concurrent.TimeUnit.SECONDS);
            loader.submit(() -> {}).get(10, java.util.concurrent.TimeUnit.SECONDS);
        } catch (Exception e) {
            log.log(Level.WARNING, "fila de escrita não esvaziou antes do desligamento", e);
        }
    }

    /**
     * Flush + fim dos dois executores.
     *
     * <p>## Por que shutdown, e não só flush
     *
     * {@code writer} e {@code loader} são threads PRÓPRIAS (para não pagar HTTP
     * na thread do jogo). Um {@code /plugman reload} desliga o plugin mas não
     * mata thread: sem shutdown, cada reload deixaria duas threads vivas
     * segurando o {@code Store} e, por consequência, o classloader inteiro. É o
     * vazamento clássico de reload — invisível em 1, óbvio em 50.
     */
    void close() {
        flush();
        writer.shutdown();
        loader.shutdown();
        try {
            if (!writer.awaitTermination(5, java.util.concurrent.TimeUnit.SECONDS)) {
                writer.shutdownNow();
            }
            if (!loader.awaitTermination(5, java.util.concurrent.TimeUnit.SECONDS)) {
                loader.shutdownNow();
            }
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            writer.shutdownNow();
            loader.shutdownNow();
        }
    }

    // ------------------------------------------------------------------ escrita

    private void writeOwnerAsync(String kind, UUID owner) {
        int count = transfers.getOrDefault(kind, 0);
        if (http != null) {
            writer.execute(() -> http.writeOwner(kind, owner, count));
        } else if (configured()) {
            writer.execute(() -> writeOwner(kind, owner, count));
        }
    }

    private void deleteOwnerAsync(UUID owner, String kind) {
        if (http != null) {
            writer.execute(() -> http.deleteOwner(owner, kind));
        } else if (configured()) {
            writer.execute(() -> run2(
                    "delete from nds_hearts_owners where kind = ? and owner = ?", kind, owner));
        }
    }

    private void deleteOwnersAsync(UUID owner) {
        if (http != null) {
            writer.execute(() -> http.deleteOwners(owner));
        } else if (configured()) {
            writer.execute(() -> run("delete from nds_hearts_owners where owner = ?", owner));
        }
    }

    private void writeProgressAsync(UUID id, String kind, int value) {
        if (http != null) {
            writer.execute(() -> http.writeProgress(id, kind, value));
        } else if (configured()) {
            writer.execute(() -> writeProgress(id, kind, value));
        }
    }

    private void deleteProgressAsync(UUID id, String kind) {
        if (http != null) {
            writer.execute(() -> http.deleteProgress(id, kind));
        } else if (configured()) {
            writer.execute(() -> deleteProgress(id, kind));
        }
    }

    private void deleteProgressAsync(UUID id) {
        if (http != null) {
            writer.execute(() -> http.deleteProgress(id));
        } else if (configured()) {
            writer.execute(() -> run("delete from nds_hearts_progress where uuid = ?", id));
        }
    }

    private void writeCooldownAsync(UUID id, String ability, long readyAt) {
        if (http != null) {
            writer.execute(() -> http.writeCooldown(id, ability, readyAt));
            return;
        }
        if (!configured()) {
            return;
        }
        writer.execute(() -> {
            try (Connection c = connect();
                    PreparedStatement ps = c.prepareStatement("""
                            insert into nds_hearts_cooldowns (uuid, ability, ready_at)
                            values (?, ?, ?)
                            on conflict (uuid, ability) do update set ready_at = excluded.ready_at
                            """)) {
                ps.setObject(1, id);
                ps.setString(2, ability);
                ps.setLong(3, readyAt);
                ps.executeUpdate();
            } catch (SQLException e) {
                log.log(Level.WARNING, "falha ao gravar a recarga de " + ability + " de " + id, e);
            }
        });
    }

    // ------------------------------------------------------------------ SQL

    private void index(String kind, UUID owner) {
        UUID previous = owners.put(kind, owner);
        if (previous != null) {
            Set<String> old = byOwner.get(previous);
            if (old != null) {
                old.remove(kind);
            }
        }
        byOwner.computeIfAbsent(owner, k -> ConcurrentHashMap.newKeySet()).add(kind);
    }

    private void writeOwner(String kind, UUID owner, int count) {
        try (Connection c = connect()) {
            boolean auto = c.getAutoCommit();
            c.setAutoCommit(false);
            try {
                try (PreparedStatement ps = c.prepareStatement("""
                        insert into nds_hearts_owners (kind, owner, transfers)
                        values (?, ?, ?)
                        on conflict (kind) do update
                          set owner = excluded.owner,
                              transfers = excluded.transfers,
                              acquired_at = now()
                        """)) {
                    ps.setString(1, kind);
                    ps.setObject(2, owner);
                    ps.setInt(3, count);
                    ps.executeUpdate();
                }
                // O contador nunca desce: um jar antigo (ou uma escrita
                // atrasada) com 0 não pode "desaposentar" um coração.
                try (PreparedStatement ps = c.prepareStatement("""
                        insert into nds_hearts_transfers (kind, transfers)
                        values (?, ?)
                        on conflict (kind) do update
                          set transfers = greatest(nds_hearts_transfers.transfers, excluded.transfers)
                        """)) {
                    ps.setString(1, kind);
                    ps.setInt(2, count);
                    ps.executeUpdate();
                }
                c.commit();
            } catch (SQLException e) {
                c.rollback();
                throw e;
            } finally {
                c.setAutoCommit(auto);
            }
        } catch (SQLException e) {
            log.log(Level.WARNING, "falha ao gravar o dono de " + kind, e);
        }
    }

    private void writeProgress(UUID id, String kind, int value) {
        try (Connection c = connect();
                PreparedStatement ps = c.prepareStatement("""
                        insert into nds_hearts_progress (uuid, kind, progress)
                        values (?, ?, ?)
                        on conflict (uuid, kind) do update set progress = excluded.progress
                        """)) {
            ps.setObject(1, id);
            ps.setString(2, kind);
            ps.setInt(3, value);
            ps.executeUpdate();
        } catch (SQLException e) {
            log.log(Level.WARNING, "falha ao gravar o progresso de " + id, e);
        }
    }

    private void deleteProgress(UUID id, String kind) {
        try (Connection c = connect();
                PreparedStatement ps = c.prepareStatement(
                        "delete from nds_hearts_progress where uuid = ? and kind = ?")) {
            ps.setObject(1, id);
            ps.setString(2, kind);
            ps.executeUpdate();
        } catch (SQLException e) {
            log.log(Level.WARNING, "falha ao limpar o progresso de " + id, e);
        }
    }

    private void run(String sql, Object value) {
        try (Connection c = connect();
                PreparedStatement ps = c.prepareStatement(sql)) {
            ps.setObject(1, value);
            ps.executeUpdate();
        } catch (SQLException e) {
            log.log(Level.WARNING, "falha ao executar limpeza no NDSHearts", e);
        }
    }

    private void run2(String sql, Object first, Object second) {
        try (Connection c = connect();
                PreparedStatement ps = c.prepareStatement(sql)) {
            ps.setObject(1, first);
            ps.setObject(2, second);
            ps.executeUpdate();
        } catch (SQLException e) {
            log.log(Level.WARNING, "falha ao executar limpeza no NDSHearts", e);
        }
    }

    // ------------------------------------------------------------------ conexão

    private Connection connect() throws SQLException {
        // `Class.forName` NÃO é redundante com o `libraries:` do plugin.yml: o
        // Paper carrega a lib no classloader DESTE plugin, e o `DriverManager`
        // só aceita um driver cuja classe seja carregável pelo classloader de
        // quem chamou.
        try {
            Class.forName("org.postgresql.Driver");
        } catch (ClassNotFoundException e) {
            throw new SQLException("driver do Postgres ausente no classloader do plugin", e);
        }
        return DriverManager.getConnection(jdbcUrl(url), user, password);
    }

    /** Aceita `postgres://` (lib/pq) e `jdbc:postgresql://` (JDBC). */
    static String jdbcUrl(String raw) {
        if (raw == null || raw.startsWith("jdbc:")) {
            return raw;
        }
        if (raw.startsWith("postgres://") || raw.startsWith("postgresql://")) {
            String rest = raw.substring(raw.indexOf("://") + 3);
            int at = rest.indexOf('@');
            String hostPart = at >= 0 ? rest.substring(at + 1) : rest;
            return "jdbc:postgresql://" + hostPart;
        }
        return raw;
    }

    /** Separa usuário e senha quando vieram embutidos na URL. */
    static String[] credentials(String raw) {
        if (raw == null || !(raw.startsWith("postgres://") || raw.startsWith("postgresql://"))) {
            return null;
        }
        String rest = raw.substring(raw.indexOf("://") + 3);
        int at = rest.indexOf('@');
        if (at < 0) {
            return null;
        }
        String userInfo = rest.substring(0, at);
        int colon = userInfo.indexOf(':');
        if (colon < 0) {
            return new String[] {userInfo, ""};
        }
        return new String[] {userInfo.substring(0, colon), userInfo.substring(colon + 1)};
    }
}
