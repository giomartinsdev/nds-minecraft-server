package dev.giomartins.minecraft.professions;

import java.nio.file.Path;
import java.sql.SQLException;
import java.util.List;
import java.util.Map;
import java.util.UUID;

/**
 * The persistence boundary of NDSProfessions.
 *
 * <p>Two implementations live behind this interface:
 * <ul>
 *   <li>{@link ApiProfessionStore} — the online path: an in-memory mirror loaded
 *       from the public API and written back asynchronously. Postgres behind the
 *       API is the durable source of truth.</li>
 *   <li>{@link ProfessionStore} — the local SQLite file kept for offline runs
 *       without API credentials and as the one-time legacy import source. It is
 *       never deleted by the migration.</li>
 * </ul>
 *
 * <p>The rules (XP curve, level, abilities) still live in this jar. The store
 * only persists rows the game already decided.
 */
interface ProfessionBackend {

    void open() throws SQLException;

    // ---------------------------------------------------------------- settings

    String setting(String key);

    void setting(String key, String value);

    void deleteSetting(String key);

    int deleteSettingsPrefix(String prefix);

    Map<String, String> settingsWithPrefix(String prefix);

    // ----------------------------------------------------------- ability blocks

    List<ProfessionStore.BlockRow> loadAbilityBlocks();

    void saveAbilityBlock(ProfessionStore.BlockRow row);

    void deleteAbilityBlock(String world, int x, int y, int z);

    // ----------------------------------------------------------------- players

    PlayerData load(UUID uuid, String name) throws SQLException;

    List<PlayerData> all(int limit) throws SQLException;

    List<PlayerData> all() throws SQLException;

    void saveAll(List<ProfessionStore.Row> rows) throws SQLException;

    void save(ProfessionStore.Row row) throws SQLException;

    /** Imports the old AdventureProfessions SQLite database. */
    int importFrom(Path oldDatabase) throws SQLException;

    // ------------------------------------------------------------------ lifecycle

    /** Waits for queued remote writes; a no-op for the local SQLite store. */
    default void drain() {
    }

    void close();
}
