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
 * Heart ownership, in Postgres.
 *
 * <p>## Three tables and one rule
 *
 * <pre>
 *   nds_hearts_owners    (kind pk, owner, acquired_at)  — "who owns this heart"
 *   nds_hearts_transfers (kind pk, transfers)           — "trades in the current ownership"
 *   nds_hearts_progress  (uuid, kind, progress)         — "how much is left to acquire"
 * </pre>
 *
 * {@code kind} is the primary key: a heart belongs to ONE player in the entire
 * world. There is no row for "two owners", no item on the ground, no
 * duplicate. Killing another player is an {@code update ... where owner = vezima}
 * and exclusivity lives in the database, not in a check.
 *
 * <p>The trade counter is reset when the heart returns to the pool. A heart released at the
 * limit and acquired again starts at 0/5; the limit applies only to the current
 * ownership. See {@link #transfers}.
 *
 * <p>## Why the cache is authoritative and writes are asynchronous
 *
 * The GUI and health reapplication read on the same tick as the click. A SELECT per
 * screen open would be latency in the player's face; an INSERT in the middle of an
 * {@code EntityDeathEvent} would block the game thread. So memory is the
 * snapshot of the moment and a single writer persists in order. {@link #flush()}
 * closes the queue on shutdown.
 *
 * <p>Single-server for now: the cache loads the entire table at boot. If
 * two servers shared the database, the constraint would still prevent double ownership,
 * but each cache would need to reload — noted here so it is not a surprise.
 */
final class Store {

    /**
     * How many times the CURRENT ownership can change owner before the heart
     * can only be released back to the pool.
     *
     * <p>It is a mechanic rule, not configuration: the API draws the same number on the
     * button ("Trocas: 2/5"), so changing it here requires changing the contract with it.
     */
    static final int MAX_TRADES = 5;

    /** Result of an ownership change requested by the game (donation or sale). */
    enum Trade {
        /** Ownership passed to the new owner. */
        OK,
        /** The heart is no longer with whoever requested the change. */
        NOT_OWNER,
        /** The heart has already spent all trades: only letting go. */
        RETIRED
    }

    private final java.util.logging.Logger log;
    private final String url;
    private final String user;
    private final String password;
    /** HTTP mirror; {@code null} when direct Postgres (or memory) is the backend. */
    private final HttpBackend http;

    /** A single writer: writes arrive in order, and the last to arrive wins. */
    private final java.util.concurrent.ExecutorService writer =
            java.util.concurrent.Executors.newSingleThreadExecutor(r -> {
                Thread t = new Thread(r, "NDSHearts-store");
                t.setDaemon(true);
                return t;
            });

    /**
     * Background reader: a join cannot pay for an HTTP round trip on the game thread.
     * Separate from {@link #writer} so a slow GET does not delay the writing
     * of a theft that is in the queue.
     */
    private final java.util.concurrent.ExecutorService loader =
            java.util.concurrent.Executors.newSingleThreadExecutor(r -> {
                Thread t = new Thread(r, "NDSHearts-loader");
                t.setDaemon(true);
                return t;
            });

    /** kind -> owner. The in-memory truth, mirror of {@code nds_hearts_owners}. */
    private final Map<String, UUID> owners = new ConcurrentHashMap<>();
    /**
     * kind -> how many times ownership has changed in the current cycle.
     *
     * <p>The trade limit is a mechanic rule: after {@link #MAX_TRADES}
     * the heart is no longer donated or sold, only returned to the world
     * ({@link #release}). Returning to the pool resets the counter to 0: the next
     * acquisition starts fresh, because there is no crafting path to launder a retired heart.
     * The durable mirror is {@code nds_hearts_transfers}.
     */
    private final Map<String, Integer> transfers = new ConcurrentHashMap<>();
    /** owner -> kinds. Reverse index to apply health without scanning the table. */
    private final Map<UUID, Set<String>> byOwner = new ConcurrentHashMap<>();
    /** (player, kind) -> progress. Only for online players; loaded on join. */
    private final Map<UUID, Map<String, Integer>> progress = new ConcurrentHashMap<>();
    /** "uuid|ability" -> instant (ms) when the cooldown ends. */
    private final Map<String, Long> cooldowns = new ConcurrentHashMap<>();
    /**
     * Did the owner table arrive in full? A {@code grant} with this false would become
     * a silent transfer on top of whoever already had the heart.
     */
    private volatile boolean ownersLoaded;

    Store(java.util.logging.Logger log) {
        this(log, null);
    }

    /**
     * @param config the plugin's {@code config.yml}, or {@code null} to read only
     *               environment variables (the self-check uses it this way)
     */
    Store(java.util.logging.Logger log, org.bukkit.configuration.file.FileConfiguration config) {
        this.log = log;

        // Precedence: environment > config.yml > memory. Dev in Kubernetes
        // keeps using `NDS_HEARTS_DATABASE_URL`; the restored server, which
        // cannot export env, points to the API through the file.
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

    /** Creates the schema. Idempotent; runs once at boot. */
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
                delete from nds_hearts_transfers
                where kind not in (select kind from nds_hearts_owners)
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
            // An external database cannot stop the game from booting. The session cache
            // keeps applying; persistence waits for when the database returns.
            log.log(Level.SEVERE, "falha ao migrar o schema do NDSHearts", e);
        }
    }

    // ------------------------------------------------------------------ read

    /** Loads the entire owner table. Once at boot; cheap by definition. */
    void loadOwners() {
        owners.clear();
        byOwner.clear();
        transfers.clear();

        if (http != null) {
            // Without the table, "free" is a lie: a `grant` would pass over the
            // real owner. Tries three times and, if it does not arrive, leaves
            // `ownersLoaded` false — then only admin (`assign`) writes.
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
            // Heart counters in the pool: without them, crafting a heart that
            // hit the cap would make it look new.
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
                    """
                    select t.kind, t.transfers
                    from nds_hearts_transfers t
                    join nds_hearts_owners o on o.kind = t.kind
                    """);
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
     * Loads a player's progress. Called on join.
     *
     * <p>In JDBC mode it is synchronous: a trip to the local database is cheap and was already the
     * behavior before. In API mode it queues in {@link #loader}, because an
     * HTTP request on the game thread would freeze the entire server on join.
     */
    void loadProgress(UUID id) {
        if (http != null) {
            loadProgressAsync(id);
            return;
        }
        progress.put(id, new ConcurrentHashMap<>(loadProgressLocal(id)));
    }

    /**
     * Variant that never blocks the game thread.
     *
     * <p>The merge is {@code max}, not replacement: if the player killed a mob
     * while the GET was still in flight, the in-memory increment is newer than the
     * response and cannot be overwritten by it. The same goes for cooldown:
     * using the ability during preloading records a later instant.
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

    /** How many times this heart's ownership has changed owner (0 = new). */
    int transfers(String kind) {
        return transfers.getOrDefault(kind, 0);
    }

    /** Does the player own this kind? Check by ownership, not by progress. */
    boolean owns(String kind, UUID id) {
        return id != null && id.equals(owners.get(kind));
    }

    int progress(UUID id, String kind) {
        Map<String, Integer> map = progress.get(id);
        return map == null ? 0 : map.getOrDefault(kind, 0);
    }

    // ------------------------------------------------------------------ write

    /**
     * Grants the heart if it is free.
     *
     * @return {@code true} if the player became the owner (or already was);
     *         {@code false} if the heart belongs to someone else
     */
    synchronized boolean grant(String kind, UUID owner) {
        UUID current = owners.get(kind);
        if (current != null) {
            return current.equals(owner);
        }
        if (configured() && !ownersLoaded) {
            // An empty cache due to a read failure is not a "free heart". Writing
            // here would transfer ownership from whoever is offline.
            return false;
        }
        index(kind, owner);
        // A free heart is starting a new ownership cycle: any counter from the
        // previous owner must not follow it out of the pool.
        transfers.remove(kind);
        writeOwnerAsync(kind, owner);
        return true;
    }

    /**
     * Delivers the heart to a player, taking it from whoever had it — `/ndsa dar`.
     *
     * <p>Unlike {@link #grant}, which respects ownership: here it is an admin act,
     * and the explicit intention is to transfer.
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
        } else {
            // Taking a heart from the pool starts the new owner at 0/MAX_TRADES.
            // Taking directly from another owner preserves the current cycle.
            transfers.remove(kind);
        }
        index(kind, owner);
        writeOwnerAsync(kind, owner);
        return previous;
    }

    /**
     * Transfers ownership of a heart and spends one of its trades.
     *
     * <p>It is the GAME path (donation and sale), different from {@link #assign}, which
     * is an admin act and does not charge a trade: a staff correction cannot burn the
     * current ownership cycle of a heart.
     *
     * @return {@link Trade#NOT_OWNER} if {@code from} is no longer the owner,
     *         {@link Trade#RETIRED} if the heart already spent all
     *         {@link #MAX_TRADES} trades, {@link Trade#OK} if ownership passed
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
     * Removes a heart from a player, if they are the owner.
     *
     * <p>It is the "take" from the admin tab of {@code /ndsa}: only deletes ownership from whoever
     * really has it, so a repeated click does not touch another player's heart.
     *
     * @return {@code true} if the player had the heart and it was removed
     */
    synchronized boolean revoke(UUID owner, String kind) {
        UUID current = owners.get(kind);
        if (current == null || !current.equals(owner)) {
            return false;
        }
        owners.remove(kind);
        transfers.remove(kind);
        Set<String> set = byOwner.get(owner);
        if (set != null) {
            set.remove(kind);
        }
        deleteOwnerAsync(owner, kind);
        return true;
    }

    /**
     * Removes ALL hearts from a player — the "Tirar todos" button of the admin
     * tab.
     *
     * <p>It is not a game path: in the game, a heart only leaves through PvP. Deletion is
     * intentional, and that is why it lives behind {@code /ndsa}.
     */
    synchronized void revokeAll(UUID owner) {
        Set<String> owned = byOwner.remove(owner);
        if (owned == null || owned.isEmpty()) {
            return;
        }
        for (String kind : owned) {
            owners.remove(kind);
            transfers.remove(kind);
        }
        deleteOwnersAsync(owner);
    }

    /**
     * When the ability is ready again (epoch ms; 0 = ready).
     *
     * <p>Cooldown belongs to the PLAYER + ability, not the heart: donating and receiving it
     * back does not reset the wait. It lives in Postgres so a restart does not become an
     * exploit — reading is synchronous because it only happens on use (rare).
     */
    long cooldownReady(UUID id, String ability) {
        String key = id + "|" + ability;
        Long memory = cooldowns.get(key);
        if (memory != null) {
            return memory;
        }
        if (http != null) {
            // Join already copied the player's table into memory. A miss here
            // means the row does not exist — or that preloading
            // failed because the API was down, and in that case the write also
            // fails. Paying a GET on the game thread for that does not pay off.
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

    /** Writes the cooldown — memory immediately, database/API queued. */
    void setCooldown(UUID id, String ability, long readyAt) {
        String key = id + "|" + ability;
        cooldowns.put(key, readyAt);
        writeCooldownAsync(id, ability, readyAt);
    }

    /** Acquisition progress; returns the new value. */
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

    /** Releases progress and cooldowns from memory (not the database) for whoever left. */
    void forget(UUID id) {
        progress.remove(id);
        cooldowns.keySet().removeIf(key -> key.startsWith(id + "|"));
    }

    /**
     * Removes ownership and returns the heart to the pool.
     *
     * <p>Used by inactivity and natural death, besides the self-check.
     *
     * @return the previous owner, or {@code null} if the heart was already free
     */
    synchronized UUID release(String kind) {
        UUID previous = owners.remove(kind);
        if (previous == null) {
            return null;
        }
        // Returning to the pool resets the ownership cycle: the next player to
        // conquer this heart starts at 0/5 trades.
        transfers.remove(kind);
        Set<String> set = byOwner.get(previous);
        if (set != null) {
            set.remove(kind);
        }
        deleteOwnerAsync(previous, kind);
        return previous;
    }

    /** Snapshot of the owner table (kind -> owner), for the inactivity sweep. */
    Map<String, UUID> allOwners() {
        return Map.copyOf(owners);
    }

    void deleteProgress(UUID id) {
        progress.remove(id);
        deleteProgressAsync(id);
    }

    /**
     * Waits for the queue to empty. Called in {@code onDisable}: without this a restart
     * with a pending write would lose the last change.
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
     * Flush + shutdown of both executors.
     *
     * <p>## Why shutdown, and not just flush
     *
     * {@code writer} and {@code loader} are their OWN threads (to avoid paying HTTP
     * on the game thread). A {@code /plugman reload} disables the plugin but does not
     * kill threads: without shutdown, each reload would leave two live threads
     * holding the {@code Store} and, consequently, the entire classloader. It is the
     * classic reload leak — invisible in 1, obvious in 50.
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

    // ------------------------------------------------------------------ write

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
            writer.execute(() -> deleteOwner(owner, kind));
        }
    }

    private void deleteOwnersAsync(UUID owner) {
        if (http != null) {
            writer.execute(() -> http.deleteOwners(owner));
        } else if (configured()) {
            writer.execute(() -> deleteOwners(owner));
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
                // The counter belongs to the current ownership cycle and resets
                // when the heart returns to the pool, so a fresh write of 0 is
                // legitimate and must replace the old value.
                try (PreparedStatement ps = c.prepareStatement("""
                        insert into nds_hearts_transfers (kind, transfers)
                        values (?, ?)
                        on conflict (kind) do update
                          set transfers = excluded.transfers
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

    private void deleteOwner(UUID owner, String kind) {
        try (Connection c = connect()) {
            boolean auto = c.getAutoCommit();
            c.setAutoCommit(false);
            try {
                // Only reset the counter if the guarded owner row really exists:
                // a stale release must not clear somebody else's trade cycle.
                try (PreparedStatement ps = c.prepareStatement("""
                        delete from nds_hearts_transfers t
                        using nds_hearts_owners o
                        where o.kind = ? and o.owner = ? and t.kind = o.kind
                        """)) {
                    ps.setString(1, kind);
                    ps.setObject(2, owner);
                    ps.executeUpdate();
                }
                try (PreparedStatement ps = c.prepareStatement(
                        "delete from nds_hearts_owners where kind = ? and owner = ?")) {
                    ps.setString(1, kind);
                    ps.setObject(2, owner);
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
            log.log(Level.WARNING, "falha ao remover o dono de " + kind, e);
        }
    }

    private void deleteOwners(UUID owner) {
        try (Connection c = connect()) {
            boolean auto = c.getAutoCommit();
            c.setAutoCommit(false);
            try {
                try (PreparedStatement ps = c.prepareStatement("""
                        delete from nds_hearts_transfers t
                        using nds_hearts_owners o
                        where o.owner = ? and t.kind = o.kind
                        """)) {
                    ps.setObject(1, owner);
                    ps.executeUpdate();
                }
                try (PreparedStatement ps = c.prepareStatement(
                        "delete from nds_hearts_owners where owner = ?")) {
                    ps.setObject(1, owner);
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
            log.log(Level.WARNING, "falha ao remover os donos de " + owner, e);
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

    // ------------------------------------------------------------------ connection

    private Connection connect() throws SQLException {
        // `Class.forName` is NOT redundant with the `libraries:` in plugin.yml: the
        // Paper loads the lib in THIS plugin's classloader, and `DriverManager`
        // only accepts a driver whose class is loadable by the classloader of
        // whoever called it.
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

    /** Splits user and password when they came embedded in the URL. */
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
