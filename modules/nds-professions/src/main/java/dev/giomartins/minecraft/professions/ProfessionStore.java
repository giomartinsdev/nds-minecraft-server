package dev.giomartins.minecraft.professions;

import java.nio.file.Files;
import java.nio.file.Path;
import java.sql.Connection;
import java.sql.DriverManager;
import java.sql.PreparedStatement;
import java.sql.ResultSet;
import java.sql.SQLException;
import java.sql.Statement;
import java.util.ArrayList;
import java.util.List;
import java.util.UUID;

/**
 * The local SQLite file used when the API is not configured and as the one-time
 * source of the legacy import.
 *
 * <p>## Why SQLite is no longer the durable production store
 *
 * <p>Production now keeps profession rows, settings and placed blocks in
 * Postgres behind the public API ({@link ApiProfessionStore}). This file stays
 * on disk as the offline fallback for a local/test server without API
 * credentials, and as the snapshot read once to seed the API. It is never
 * deleted by the migration.
 *
 * <p>## Why SQLite and not YAML for the local mode
 *
 * <p>XP arrives dozens of times per minute. A YAML file would be rewritten whole
 * on every save, which is exactly the shape that truncates a file when the
 * server dies mid-write. One row per player is a transaction the database either
 * commits or does not.
 *
 * <p>## Why the sub columns are GONE
 *
 * <p>A database from before the change carried {@code sub_prof},
 * {@code sub_level} and {@code sub_xp}, the second trade the menu no longer
 * offers. Keeping three columns nobody reads invites a future writer to fill
 * them again, so {@link #open} drops them — after taking a one-time copy of the
 * file, because dropping a column is destructive and the copy is the only undo.
 * The sub profession returns in a v2 as its own table, not as three orphan
 * integers on every row.
 *
 * <p>Every method is {@code synchronized}: Bukkit calls the joiner on the main
 * thread and the flush on an async one, and one JDBC connection is not
 * concurrent.
 */
final class ProfessionStore implements ProfessionBackend {

    private final Path file;
    private Connection connection;

    ProfessionStore(Path dataFolder) {
        this.file = dataFolder.resolve("professions.db");
    }

    /** Opens (or creates) the database and runs the one-time migrations. */
    @Override
    public synchronized void open() throws SQLException {
        try {
            Files.createDirectories(file.getParent());
        } catch (Exception e) {
            throw new SQLException("cannot create data folder " + file.getParent(), e);
        }
        connection = DriverManager.getConnection("jdbc:sqlite:" + file);
        try (Statement st = connection.createStatement()) {
            // WAL lets the ranking SELECT run while the flush writes; NORMAL
            // drops the fsync per row (a crash can lose the last seconds, which
            // the five-minute flush already allows) and keeps the main thread
            // out of the disk entirely.
            st.execute("PRAGMA journal_mode=WAL");
            st.execute("PRAGMA synchronous=NORMAL");
            st.execute("PRAGMA busy_timeout=5000");
            st.execute("CREATE TABLE IF NOT EXISTS player_data ("
                    + "uuid TEXT PRIMARY KEY,"
                    + "name TEXT,"
                    + "main_prof TEXT,"
                    + "main_level INTEGER DEFAULT 1,"
                    + "main_xp INTEGER DEFAULT 0)");
            // Server-wide switches. One row today (the XP cap); a table instead
            // of a second column keeps adding one a migration that is an INSERT.
            st.execute("CREATE TABLE IF NOT EXISTS settings ("
                    + "key TEXT PRIMARY KEY,"
                    + "value TEXT)");
            // The ranking is "top level, then top XP": without the index the
            // SELECT sorts every row the server ever wrote.
            st.execute("CREATE INDEX IF NOT EXISTS player_data_rank"
                    + " ON player_data(main_level DESC, main_xp DESC)");
            // Third-ability blocks: a block with a menu or a periodic cycle owns
            // state (inventory, toggles, captures, arrows). It lives here and not
            // in a YAML because the same SQLite file already owns the world side
            // of NDSProfessions and a reload must not lose a storage chest.
            st.execute("CREATE TABLE IF NOT EXISTS ability_blocks ("
                    + "world TEXT NOT NULL,"
                    + "x INTEGER NOT NULL,"
                    + "y INTEGER NOT NULL,"
                    + "z INTEGER NOT NULL,"
                    + "kind TEXT NOT NULL,"
                    + "owner TEXT NOT NULL,"
                    + "data TEXT,"
                    + "PRIMARY KEY(world, x, y, z))");
        }
        // The migration is a CLEANUP, not a precondition. If it fails for any
        // reason — an old SQLite, a locked file, a disk that refuses the VACUUM —
        // the plugin still opens and every player keeps their progress; the table
        // is simply cleaner next boot. Escaping here would call `disablePlugin`
        // and take the profession screen away from 100 people at 6h in the
        // morning because a tidy-up did not run.
        try {
            migrate();
        } catch (SQLException | RuntimeException e) {
            warn("migration skipped, database kept as-is: " + e);
        }
    }

    /**
     * The one-time cleanups: sub columns out, orphan rows out, duplicate names out.
     *
     * <p>Each step is guarded by what the table actually holds, so a fresh
     * database pays nothing and a second boot does no work. The whole set is
     * idempotent by construction — a migration that is safe to re-run is the only
     * kind that survives a crash halfway through.
     *
     * <p>{@code VACUUM} runs last and only when something changed: it rewrites the
     * file, and doing that on every boot would turn a restart into a full rewrite
     * of a database nobody touched.
     */
    private void migrate() throws SQLException {
        boolean changed = false;
        java.util.Set<String> columns = columns();
        boolean hasSub = columns.contains("sub_prof")
                || columns.contains("sub_level") || columns.contains("sub_xp");
        if (hasSub) {
            backup("antes-remover-sub");
            try (Statement st = connection.createStatement()) {
                for (String column : List.of("sub_prof", "sub_level", "sub_xp")) {
                    if (columns.contains(column)) {
                        try {
                            st.execute("ALTER TABLE player_data DROP COLUMN " + column);
                        } catch (SQLException e) {
                            // An old SQLite or a column an index depends on: the
                            // sub line staying is harmless (nothing reads it), and
                            // refusing to load the plugin over three unused
                            // integers would cost every player their progress
                            // screen. Loud, and carry on.
                            warn("cannot drop " + column + " (keeping it): " + e.getMessage());
                        }
                    }
                }
            }
            changed = true;
        }
        // A row with no trade and no XP is not a player who "has no profession":
        // it is a leftover from the legacy import (or a join that never chose).
        // The screen already filters these; deleting them keeps the ranking query
        // and the import honest.
        //
        // ## Why every cleanup step swallows its own failure
        //
        // This runs unattended on the boot after a deploy. None of the tidy-ups is
        // needed for the plugin to WORK — a ghost row costs one line of a query, a
        // duplicate name is invisible on the menu. An exception escaping here would
        // reach `open()` and disable the whole feature for every player, which is a
        // far worse outcome than a messy table. So each step is loud and optional.
        try (Statement st = connection.createStatement()) {
            changed |= st.executeUpdate(
                    "DELETE FROM player_data WHERE (main_prof IS NULL OR main_prof = '')"
                            + " AND (main_xp IS NULL OR main_xp = 0)") > 0;
        } catch (SQLException e) {
            warn("ghost-row cleanup skipped: " + e.getMessage());
        }
        // The same name pointing at two UUIDs cannot happen in vanilla, but the
        // legacy import and a cracked server can produce it. Keep the row that
        // played the most (level, then XP): the other is the ghost. `ROW_NUMBER`
        // needs SQLite 3.25+; on anything older the whole step is skipped instead
        // of taking the plugin down with it.
        try (Statement st = connection.createStatement()) {
            changed |= st.executeUpdate(
                    "DELETE FROM player_data WHERE rowid NOT IN ("
                            + "SELECT rowid FROM ("
                            + "SELECT rowid, ROW_NUMBER() OVER ("
                            + "PARTITION BY lower(name) ORDER BY main_level DESC, main_xp DESC, rowid ASC"
                            + ") AS rn FROM player_data WHERE name IS NOT NULL AND name <> ''"
                            + ") WHERE rn = 1)") > 0;
        } catch (SQLException e) {
            warn("duplicate-name cleanup skipped: " + e.getMessage());
        }
        if (changed) {
            // Shrinking the file and truncating the WAL are TIDYING, never
            // correctness: a busy checkpoint or a filesystem that refuses the
            // rewrite must not keep the server from booting with its professions.
            try (Statement st = connection.createStatement()) {
                st.execute("VACUUM");
            } catch (SQLException e) {
                warn("vacuum skipped: " + e.getMessage());
            }
            try (Statement st = connection.createStatement()) {
                st.execute("PRAGMA wal_checkpoint(TRUNCATE)");
            } catch (SQLException e) {
                warn("wal checkpoint skipped: " + e.getMessage());
            }
        }
    }

    /** The logger is owned by the plugin; this keeps the store free of a field. */
    private static void warn(String message) {
        java.util.logging.Logger.getLogger("NDSProfessions").warning(message);
    }

    /** The column names of {@code player_data}, read from the catalog. */
    private java.util.Set<String> columns() throws SQLException {
        java.util.Set<String> out = new java.util.HashSet<>();
        try (Statement st = connection.createStatement();
             ResultSet rs = st.executeQuery("PRAGMA table_info(player_data)")) {
            while (rs.next()) {
                out.add(rs.getString("name").toLowerCase(java.util.Locale.ROOT));
            }
        }
        return out;
    }

    /**
     * Copies the database next to itself before a destructive migration.
     *
     * <p>SQLite cannot copy itself with {@code Files.copy} while the connection is
     * open and the WAL holds pages, so the copy is made through the engine's own
     * {@code VACUUM INTO}, which writes a single consistent file. A failed copy is
     * not fatal: the migration still runs, and the daily world backup is the
     * fallback.
     */
    private void backup(String tag) {
        try {
            Path copy = file.resolveSibling(file.getFileName() + ".bak-" + tag);
            if (Files.exists(copy)) {
                return;
            }
            try (PreparedStatement ps = connection.prepareStatement("VACUUM INTO ?")) {
                ps.setString(1, copy.toString());
                ps.execute();
            }
        } catch (SQLException e) {
            // Logged by the caller's logger is not available here; a silent skip
            // keeps a backup failure from blocking the migration.
        }
    }

    /** One row as it will be written, snapshotted under the game lock. */
    record Row(UUID uuid, String name, String prof, int level, int xp, long version) {
    }

    /** Reads one setting, or {@code null} when it was never written. */
    @Override
    public synchronized String setting(String key) {
        if (connection == null) {
            return null;
        }
        try (PreparedStatement ps = connection.prepareStatement(
                "SELECT value FROM settings WHERE key = ?")) {
            ps.setString(1, key);
            try (ResultSet rs = ps.executeQuery()) {
                return rs.next() ? rs.getString(1) : null;
            }
        } catch (SQLException e) {
            throw new IllegalStateException("cannot read setting " + key, e);
        }
    }

    /** Writes one setting. The caller already owns the in-memory copy. */
    @Override
    public synchronized void setting(String key, String value) {
        if (connection == null) {
            return;
        }
        try (PreparedStatement ps = connection.prepareStatement(
                "INSERT INTO settings (key, value) VALUES (?, ?)"
                        + " ON CONFLICT(key) DO UPDATE SET value = excluded.value")) {
            ps.setString(1, key);
            ps.setString(2, value);
            ps.executeUpdate();
        } catch (SQLException e) {
            throw new IllegalStateException("cannot write setting " + key, e);
        }
    }

    /** Removes one setting. Missing is not an error: reset is idempotent. */
    @Override
    public synchronized void deleteSetting(String key) {
        if (connection == null) {
            return;
        }
        try (PreparedStatement ps = connection.prepareStatement(
                "DELETE FROM settings WHERE key = ?")) {
            ps.setString(1, key);
            ps.executeUpdate();
        } catch (SQLException e) {
            throw new IllegalStateException("cannot delete setting " + key, e);
        }
    }

    /**
     * Removes every setting whose key starts with {@code prefix}. Returns how
     * many rows were deleted, so the admin answer can say "3 voltaram ao padrão".
     */
    @Override
    public synchronized int deleteSettingsPrefix(String prefix) {
        if (connection == null) {
            return 0;
        }
        try (PreparedStatement ps = connection.prepareStatement(
                "DELETE FROM settings WHERE key LIKE ?")) {
            ps.setString(1, prefix + "%");
            return ps.executeUpdate();
        } catch (SQLException e) {
            throw new IllegalStateException("cannot delete settings " + prefix, e);
        }
    }

    /**
     * Every setting whose key starts with {@code prefix}, read once on enable.
     *
     * <p>The XP overrides are resolved from memory on every block break; loading
     * them in one query here keeps the first break of each activity from paying
     * for a disk read on the main thread.
     */
    @Override
    public synchronized java.util.Map<String, String> settingsWithPrefix(String prefix) {
        java.util.Map<String, String> out = new java.util.HashMap<>();
        if (connection == null) {
            return out;
        }
        try (PreparedStatement ps = connection.prepareStatement(
                "SELECT key, value FROM settings WHERE key LIKE ?")) {
            ps.setString(1, prefix + "%");
            try (ResultSet rs = ps.executeQuery()) {
                while (rs.next()) {
                    out.put(rs.getString(1), rs.getString(2));
                }
            }
        } catch (SQLException e) {
            throw new IllegalStateException("cannot read settings " + prefix, e);
        }
        return out;
    }


    /** One placed third-ability block as it lives on disk. */
    record BlockRow(String world, int x, int y, int z, String kind, String owner, String data) {
    }

    @Override
    public synchronized List<BlockRow> loadAbilityBlocks() {
        List<BlockRow> out = new ArrayList<>();
        if (connection == null) {
            return out;
        }
        try (Statement st = connection.createStatement();
             ResultSet rs = st.executeQuery(
                     "SELECT world, x, y, z, kind, owner, data FROM ability_blocks")) {
            while (rs.next()) {
                out.add(new BlockRow(rs.getString(1), rs.getInt(2), rs.getInt(3),
                        rs.getInt(4), rs.getString(5), rs.getString(6), rs.getString(7)));
            }
        } catch (SQLException e) {
            warn("cannot read ability blocks: " + e.getMessage());
        }
        return out;
    }

    @Override
    public synchronized void saveAbilityBlock(BlockRow row) {
        if (connection == null) {
            return;
        }
        try (PreparedStatement ps = connection.prepareStatement(
                "INSERT INTO ability_blocks (world, x, y, z, kind, owner, data)"
                        + " VALUES (?,?,?,?,?,?,?)"
                        + " ON CONFLICT(world, x, y, z) DO UPDATE SET kind = excluded.kind,"
                        + " owner = excluded.owner, data = excluded.data")) {
            ps.setString(1, row.world());
            ps.setInt(2, row.x());
            ps.setInt(3, row.y());
            ps.setInt(4, row.z());
            ps.setString(5, row.kind());
            ps.setString(6, row.owner());
            ps.setString(7, row.data());
            ps.executeUpdate();
        } catch (SQLException e) {
            warn("cannot save ability block: " + e.getMessage());
        }
    }

    @Override
    public synchronized void deleteAbilityBlock(String world, int x, int y, int z) {
        if (connection == null) {
            return;
        }
        try (PreparedStatement ps = connection.prepareStatement(
                "DELETE FROM ability_blocks WHERE world = ? AND x = ? AND y = ? AND z = ?")) {
            ps.setString(1, world);
            ps.setInt(2, x);
            ps.setInt(3, y);
            ps.setInt(4, z);
            ps.executeUpdate();
        } catch (SQLException e) {
            warn("cannot delete ability block: " + e.getMessage());
        }
    }

    @Override
    public synchronized void close() {
        try {
            if (connection != null) {
                connection.close();
            }
        } catch (SQLException ignored) {
            // Closing twice on shutdown is not an error worth a stack trace.
        }
        connection = null;
    }

    /** One player's row, or {@code null} for someone who never played. */
    @Override
    public synchronized PlayerData load(UUID uuid, String name) throws SQLException {
        if (connection == null) {
            return null;
        }
        try (PreparedStatement ps = connection.prepareStatement(
                "SELECT name, main_prof, main_level, main_xp"
                        + " FROM player_data WHERE uuid = ?")) {
            ps.setString(1, uuid.toString());
            try (ResultSet rs = ps.executeQuery()) {
                if (!rs.next()) {
                    return null;
                }
                PlayerData data = new PlayerData(uuid, rs.getString(1));
                data.load(rs.getString(2), rs.getInt(3), rs.getInt(4));
                return data;
            }
        }
    }

    /**
     * Every stored row, best first — what the "profession of each player" screen
     * lists. The cache only holds who is ONLINE, and the screen is exactly about
     * who is not.
     *
     * <p>The limit is pushed into SQL: the screen shows five pages, and loading
     * a hundred thousand builders to print the first 180 would turn one click
     * into a full table scan.
     */
    @Override
    public synchronized List<PlayerData> all(int limit) throws SQLException {
        List<PlayerData> out = new ArrayList<>();
        if (connection == null) {
            return out;
        }
        try (PreparedStatement ps = connection.prepareStatement(
                "SELECT uuid, name, main_prof, main_level, main_xp FROM player_data"
                        + " WHERE main_prof IS NOT NULL AND main_prof <> ''"
                        + " ORDER BY main_level DESC, main_xp DESC, lower(name) ASC"
                        + " LIMIT ?")) {
            ps.setInt(1, Math.max(1, limit));
            try (ResultSet rs = ps.executeQuery()) {
                while (rs.next()) {
                    PlayerData data = new PlayerData(UUID.fromString(rs.getString(1)), rs.getString(2));
                    data.load(rs.getString(3), rs.getInt(4), rs.getInt(5));
                    data.clean();
                    out.add(data);
                }
            }
        }
        return out;
    }

    /** Kept for the admin lookups that do not care about the screen's cap. */
    @Override
    public synchronized List<PlayerData> all() throws SQLException {
        return all(Integer.MAX_VALUE);
    }

    /**
     * Every stored row, including players with no profession, for the one-time
     * legacy import into the API. Unlike {@link #all(int)}, the empty rows are
     * kept so the mirror can preserve them.
     */
    synchronized List<Row> allRows() throws SQLException {
        List<Row> out = new ArrayList<>();
        if (connection == null) {
            return out;
        }
        try (Statement st = connection.createStatement();
             ResultSet rs = st.executeQuery(
                     "SELECT uuid, name, main_prof, main_level, main_xp FROM player_data"
                             + " ORDER BY uuid")) {
            while (rs.next()) {
                out.add(new Row(UUID.fromString(rs.getString(1)), rs.getString(2),
                        rs.getString(3), rs.getInt(4), rs.getInt(5), 0L));
            }
        }
        return out;
    }

    /**
     * Writes a batch of snapshotted rows in ONE transaction.
     *
     * <p>Twenty hundred autocommits take seconds and hold the SQLite lock the
     * whole time; one transaction takes milliseconds. Called outside the game
     * lock, from the async flush or the quit executor.
     */
    @Override
    public synchronized void saveAll(List<Row> rows) throws SQLException {
        if (connection == null || rows.isEmpty()) {
            return;
        }
        boolean auto = connection.getAutoCommit();
        connection.setAutoCommit(false);
        try (PreparedStatement ps = connection.prepareStatement(
                "INSERT INTO player_data (uuid, name, main_prof, main_level, main_xp)"
                        + " VALUES (?,?,?,?,?)"
                        + " ON CONFLICT(uuid) DO UPDATE SET name = excluded.name,"
                        + " main_prof = excluded.main_prof, main_level = excluded.main_level,"
                        + " main_xp = excluded.main_xp")) {
            for (Row row : rows) {
                ps.setString(1, row.uuid().toString());
                ps.setString(2, row.name());
                ps.setString(3, row.prof());
                ps.setInt(4, row.level());
                ps.setInt(5, row.xp());
                ps.addBatch();
            }
            ps.executeBatch();
            connection.commit();
        } catch (SQLException e) {
            try {
                connection.rollback();
            } catch (SQLException ignored) {
                // The commit failure is the one worth reporting.
            }
            throw e;
        } finally {
            connection.setAutoCommit(auto);
        }
    }

    /** One row, used by the quit executor and the legacy import. */
    @Override
    public synchronized void save(Row row) throws SQLException {
        saveAll(List.of(row));
    }

    /**
     * Copies the rows of the old plugin's database into this one, keeping level
     * and XP. Returns how many rows were imported.
     *
     * <p>Why import and not "keep both plugins": two listeners granting XP for
     * the same block doubles the rate and makes every level meaningless. One
     * owner, one curve.
     */
    @Override
    public synchronized int importFrom(Path oldDatabase) throws SQLException {
        int imported = 0;
        try (Connection old = DriverManager.getConnection("jdbc:sqlite:" + oldDatabase);
             Statement st = old.createStatement();
             ResultSet rs = st.executeQuery(
                     "SELECT uuid, name, main_prof, main_level, main_xp FROM player_data")) {
            while (rs.next()) {
                UUID uuid = UUID.fromString(rs.getString(1));
                String name = rs.getString(2);
                PlayerData data = new PlayerData(uuid, name);
                data.load(rs.getString(3), rs.getInt(4), rs.getInt(5));
                // The import writes the NORMALIZED row (level capped, XP inside
                // the curve); the in-memory object is not in the cache, so its
                // version never reaches a flush.
                save(new Row(uuid, name, data.mainProfId(), data.mainLevel(),
                        data.mainXp(), 0L));
                imported++;
            }
        }
        return imported;
    }
}
