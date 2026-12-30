package dev.giomartins.minecraft.professions;

import java.nio.file.Path;
import java.sql.Connection;
import java.sql.DriverManager;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Statement;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;
import java.util.concurrent.Future;
import java.util.concurrent.TimeUnit;
import java.util.logging.Logger;

/**
 * Durable profession state through the public API (Postgres behind it).
 *
 * <p>## One snapshot in memory, one writer to the API
 *
 * <p>The plugin reads settings on every block break, looks a player's row on
 * join and lists the ranking from offline players. All those reads hit this
 * in-memory snapshot, loaded once on enable; none of them block the game thread
 * on HTTP. Writes are serialized through one executor, just like the other
 * mirrored plugins: setting/block writes are fire-and-forget and player batches
 * wait for the response so a failed flush keeps the dirty flags for retry.
 *
 * <p>## Why the API is authoritative here
 *
 * <p>When credentials are configured the API is configured too; the SQLite file
 * is only read once to seed the API on the first boot after this migration and
 * is never written again. A write failure is logged and retried by the next
 * flush for player rows; the in-memory snapshot remains the session truth, the
 * same contract the HTTP mirror of NDSHearts uses.
 */
final class ApiProfessionStore implements ProfessionBackend {

    private final Logger log;
    private final HttpBackend http;
    private final ExecutorService writer = Executors.newSingleThreadExecutor(task -> {
        Thread thread = new Thread(task, "NDSProfessions-api");
        thread.setDaemon(true);
        return thread;
    });

    private final Map<UUID, ProfessionStore.Row> players = new HashMap<>();
    private final Map<String, String> settings = new HashMap<>();
    private final Map<BlockKey, ProfessionStore.BlockRow> blocks = new HashMap<>();

    private record BlockKey(String world, int x, int y, int z) {
    }

    ApiProfessionStore(
            Logger log,
            HttpBackend http,
            List<ProfessionStore.Row> players,
            Map<String, String> settings,
            List<ProfessionStore.BlockRow> blocks) {
        this.log = log;
        this.http = http;
        for (ProfessionStore.Row row : players) {
            this.players.put(row.uuid(), row);
        }
        this.settings.putAll(settings);
        for (ProfessionStore.BlockRow row : blocks) {
            this.blocks.put(new BlockKey(row.world(), row.x(), row.y(), row.z()), row);
        }
    }

    @Override
    public void open() {
        // Everything is loaded by the factory before the constructor.
    }

    // ---------------------------------------------------------------- settings

    @Override
    public synchronized String setting(String key) {
        return settings.get(key);
    }

    @Override
    public void setting(String key, String value) {
        synchronized (this) {
            settings.put(key, value);
        }
        writer.execute(() -> {
            if (!http.putSetting(key, value)) {
                log.warning("professions: falha ao salvar a configuração " + key + " na API");
            }
        });
    }

    @Override
    public void deleteSetting(String key) {
        synchronized (this) {
            settings.remove(key);
        }
        writer.execute(() -> {
            if (!http.deleteSetting(key)) {
                log.warning("professions: falha ao remover a configuração " + key + " na API");
            }
        });
    }

    @Override
    public int deleteSettingsPrefix(String prefix) {
        int removed;
        synchronized (this) {
            List<String> keys = new ArrayList<>();
            for (String key : settings.keySet()) {
                if (key.startsWith(prefix)) {
                    keys.add(key);
                }
            }
            removed = keys.size();
            for (String key : keys) {
                settings.remove(key);
            }
        }
        writer.execute(() -> {
            if (!http.deleteSettingsPrefix(prefix)) {
                log.warning("professions: falha ao limpar as configurações " + prefix
                        + " na API");
            }
        });
        return removed;
    }

    @Override
    public synchronized Map<String, String> settingsWithPrefix(String prefix) {
        Map<String, String> out = new LinkedHashMap<>();
        for (Map.Entry<String, String> entry : settings.entrySet()) {
            if (entry.getKey().startsWith(prefix)) {
                out.put(entry.getKey(), entry.getValue());
            }
        }
        return out;
    }

    // ----------------------------------------------------------- ability blocks

    @Override
    public synchronized List<ProfessionStore.BlockRow> loadAbilityBlocks() {
        return new ArrayList<>(blocks.values());
    }

    @Override
    public void saveAbilityBlock(ProfessionStore.BlockRow row) {
        BlockKey key = new BlockKey(row.world(), row.x(), row.y(), row.z());
        synchronized (this) {
            blocks.put(key, row);
        }
        writer.execute(() -> {
            if (!http.putBlock(row)) {
                log.warning("professions: falha ao salvar o bloco " + key + " na API");
            }
        });
    }

    @Override
    public void deleteAbilityBlock(String world, int x, int y, int z) {
        BlockKey key = new BlockKey(world, x, y, z);
        synchronized (this) {
            blocks.remove(key);
        }
        writer.execute(() -> {
            if (!http.deleteBlock(world, x, y, z)) {
                log.warning("professions: falha ao remover o bloco " + key + " na API");
            }
        });
    }

    // ----------------------------------------------------------------- players

    @Override
    public PlayerData load(UUID uuid, String name) {
        ProfessionStore.Row row;
        synchronized (this) {
            row = players.get(uuid);
        }
        if (row == null) {
            return null;
        }
        PlayerData data = new PlayerData(uuid, row.name());
        data.load(row.prof(), row.level(), row.xp());
        return data;
    }

    @Override
    public List<PlayerData> all(int limit) {
        List<ProfessionStore.Row> rows;
        synchronized (this) {
            rows = new ArrayList<>(players.values());
        }
        rows.removeIf(row -> row.prof() == null || row.prof().isBlank());
        rows.sort(Comparator
                .comparingInt(ProfessionStore.Row::level).reversed()
                .thenComparing(Comparator.comparingInt(ProfessionStore.Row::xp).reversed())
                .thenComparing(row -> row.name() == null ? "" : row.name().toLowerCase(Locale.ROOT)));
        int cap = Math.max(1, limit);
        List<PlayerData> out = new ArrayList<>(Math.min(cap, rows.size()));
        for (int i = 0; i < rows.size() && i < cap; i++) {
            ProfessionStore.Row row = rows.get(i);
            PlayerData data = new PlayerData(row.uuid(), row.name());
            data.load(row.prof(), row.level(), row.xp());
            data.clean();
            out.add(data);
        }
        return out;
    }

    @Override
    public List<PlayerData> all() {
        return all(Integer.MAX_VALUE);
    }

    @Override
    public void saveAll(List<ProfessionStore.Row> rows) throws SQLException {
        if (rows.isEmpty()) {
            return;
        }
        // The in-memory snapshot is the session truth: publish the new rows
        // before the HTTP call so a player reconnecting while the write is in
        // flight still sees the latest progress. If the API rejects the batch
        // the caller keeps the dirty flags and the next flush retries the same
        // (already newer) snapshot.
        synchronized (this) {
            for (ProfessionStore.Row row : rows) {
                players.put(row.uuid(), row);
            }
        }
        Boolean ok = awaitWrite(() -> http.writePlayers(rows));
        if (ok == null || !ok) {
            throw new SQLException("API não aceitou o lote de " + rows.size()
                    + " jogador(es) de profissão");
        }
    }

    @Override
    public void save(ProfessionStore.Row row) throws SQLException {
        saveAll(List.of(row));
    }

    @Override
    public int importFrom(Path oldDatabase) throws SQLException {
        List<ProfessionStore.Row> rows = readAdventureProfessions(oldDatabase);
        if (!rows.isEmpty()) {
            Boolean ok = awaitWrite(() -> http.writePlayers(rows));
            if (ok == null || !ok) {
                throw new SQLException("API não aceitou a importação de " + rows.size()
                        + " jogador(es) de profissão");
            }
            synchronized (this) {
                for (ProfessionStore.Row row : rows) {
                    players.put(row.uuid(), row);
                }
            }
        }
        return rows.size();
    }

    /** Reads the old plugin database with the same normalization as the SQLite store. */
    private static List<ProfessionStore.Row> readAdventureProfessions(Path oldDatabase)
            throws SQLException {
        List<ProfessionStore.Row> rows = new ArrayList<>();
        try (Connection old = DriverManager.getConnection("jdbc:sqlite:" + oldDatabase);
             Statement st = old.createStatement();
             ResultSet rs = st.executeQuery(
                     "SELECT uuid, name, main_prof, main_level, main_xp FROM player_data")) {
            while (rs.next()) {
                UUID uuid = UUID.fromString(rs.getString(1));
                String name = rs.getString(2);
                PlayerData data = new PlayerData(uuid, name);
                data.load(rs.getString(3), rs.getInt(4), rs.getInt(5));
                rows.add(new ProfessionStore.Row(uuid, name, data.mainProfId(),
                        data.mainLevel(), data.mainXp(), 0L));
            }
        }
        return rows;
    }

    // --------------------------------------------------------------- lifecycle

    /** Drops nothing; waits for every queued remote write to be attempted. */
    @Override
    public void drain() {
        try {
            awaitWrite(() -> true);
        } catch (SQLException e) {
            log.warning("professions: falha ao aguardar os envios para a API: " + e.getMessage());
        }
    }

    /**
     * Runs one write on the single writer and waits for the result. A timeout or
     * a failed task becomes a null/false answer; the caller decides whether to
     * keep dirty rows for the next flush.
     */
    private Boolean awaitWrite(java.util.concurrent.Callable<Boolean> task) throws SQLException {
        try {
            Future<Boolean> future = writer.submit(task);
            return future.get(30, TimeUnit.SECONDS);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new SQLException("interrompido ao falar com a API de profissões", e);
        } catch (ExecutionException e) {
            throw new SQLException("falha ao falar com a API de profissões", e.getCause());
        } catch (java.util.concurrent.TimeoutException e) {
            throw new SQLException("tempo esgotado ao falar com a API de profissões", e);
        }
    }

    /** Flushes every queued async write, then stops the writer. */
    @Override
    public void close() {
        drain();
        writer.shutdown();
        try {
            if (!writer.awaitTermination(15, TimeUnit.SECONDS)) {
                writer.shutdownNow();
            }
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            writer.shutdownNow();
        }
    }
}
