package dev.giomartins.minecraft.professions;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.nio.file.Files;
import java.nio.file.Path;
import java.sql.Connection;
import java.sql.DriverManager;
import java.sql.ResultSet;
import java.sql.Statement;
import java.util.HashSet;
import java.util.Set;
import java.util.UUID;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;

/**
 * The one-time migration that runs on the NEXT boot, tested against a database
 * shaped exactly like production's: the sub columns still present, a legacy
 * ghost row, and a duplicated name.
 *
 * <p>## Why this is the test that matters most
 *
 * <p>{@link ProfessionStore#open} now DROPS three columns and DELETES rows. It
 * runs unattended at 6h on a live server. A bug here does not degrade a feature —
 * it erases progress. So the shape is reproduced from the real file (same
 * {@code CREATE TABLE} the previous build wrote) and every promise is asserted:
 * the columns go, the good rows survive untouched, the ghosts go, and running it
 * twice is a no-op.
 */
class ProfessionStoreMigrationTest {

    private static final UUID KEEPER = UUID.fromString("11111111-1111-1111-1111-111111111111");
    private static final UUID GHOST = UUID.fromString("22222222-2222-2222-2222-222222222222");
    private static final UUID TWIN_OLD = UUID.fromString("33333333-3333-3333-3333-333333333333");
    private static final UUID TWIN_BEST = UUID.fromString("44444444-4444-4444-4444-444444444444");

    /** The exact schema the previous build created, sub columns included. */
    private static void seedLegacy(Path db) throws Exception {
        try (Connection c = DriverManager.getConnection("jdbc:sqlite:" + db);
             Statement st = c.createStatement()) {
            st.execute("CREATE TABLE player_data ("
                    + "uuid TEXT PRIMARY KEY, name TEXT, main_prof TEXT,"
                    + " main_level INTEGER DEFAULT 1, main_xp INTEGER DEFAULT 0,"
                    + " sub_prof TEXT, sub_level INTEGER DEFAULT 1, sub_xp INTEGER DEFAULT 0)");
            st.execute("CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT)");
            // A real player with a trade: must survive exactly.
            st.execute("INSERT INTO player_data VALUES ('" + KEEPER + "','Lilyh_','minerador',8,356,'',1,0)");
            // A legacy ghost: no trade, no XP.
            st.execute("INSERT INTO player_data VALUES ('" + GHOST + "','Fantasma','',1,0,'',1,0)");
            // Two rows, one name: the ghost of the old plugin must lose.
            st.execute("INSERT INTO player_data VALUES ('" + TWIN_OLD + "','Gemeo','minerador',2,10,'',1,0)");
            st.execute("INSERT INTO player_data VALUES ('" + TWIN_BEST + "','Gemeo','minerador',7,300,'',1,0)");
            st.execute("INSERT INTO settings VALUES ('xp.minerador.pedra','9')");
        }
    }

    private static Set<String> tableColumns(Path db) throws Exception {
        Set<String> out = new HashSet<>();
        try (Connection c = DriverManager.getConnection("jdbc:sqlite:" + db);
             Statement st = c.createStatement();
             ResultSet rs = st.executeQuery("PRAGMA table_info(player_data)")) {
            while (rs.next()) {
                out.add(rs.getString("name").toLowerCase(java.util.Locale.ROOT));
            }
        }
        return out;
    }

    private static int count(Path db, String sql) throws Exception {
        try (Connection c = DriverManager.getConnection("jdbc:sqlite:" + db);
             Statement st = c.createStatement();
             ResultSet rs = st.executeQuery(sql)) {
            return rs.next() ? rs.getInt(1) : -1;
        }
    }

    @Test
    @DisplayName("the migration drops the sub columns and keeps the real rows intact")
    void dropsSubAndKeepsGoodRows(@TempDir Path dir) throws Exception {
        Path db = dir.resolve("professions.db");
        seedLegacy(db);

        ProfessionStore store = new ProfessionStore(dir);
        store.open();
        try {
            Set<String> columns = tableColumns(db);
            assertFalse(columns.contains("sub_prof"), "sub_prof survived");
            assertFalse(columns.contains("sub_level"), "sub_level survived");
            assertFalse(columns.contains("sub_xp"), "sub_xp survived");
            assertTrue(columns.contains("main_prof"));
            assertTrue(columns.contains("main_xp"));

            PlayerData keeper = store.load(KEEPER, "Lilyh_");
            assertNotNull(keeper);
            assertEquals("minerador", keeper.mainProfId());
            assertEquals(8, keeper.mainLevel());
            assertEquals(356, keeper.mainXp());

            // The custom XP override is a setting, not a column: it must survive.
            assertEquals("9", store.setting("xp.minerador.pedra"));
        } finally {
            store.close();
        }
    }

    @Test
    @DisplayName("the ghost row is gone and the duplicated name keeps the better row")
    void cleansGhosts(@TempDir Path dir) throws Exception {
        Path db = dir.resolve("professions.db");
        seedLegacy(db);

        ProfessionStore store = new ProfessionStore(dir);
        store.open();
        try {
            assertNull(store.load(GHOST, "Fantasma"), "the no-trade, no-XP row must be deleted");
            assertEquals(1, count(db, "SELECT COUNT(*) FROM player_data WHERE name = 'Gemeo'"),
                    "exactly one of the two same-name rows must remain");
            PlayerData best = store.load(TWIN_BEST, "Gemeo");
            assertNotNull(best, "the higher-level twin must be the one kept");
            assertEquals(7, best.mainLevel());
            assertNull(store.load(TWIN_OLD, "Gemeo"));
            // The keeper is untouched by the cleanup.
            assertEquals(1, count(db, "SELECT COUNT(*) FROM player_data WHERE uuid = '" + KEEPER + "'"));
        } finally {
            store.close();
        }
    }

    @Test
    @DisplayName("a backup copy is written before the columns are dropped")
    void writesBackup(@TempDir Path dir) throws Exception {
        Path db = dir.resolve("professions.db");
        seedLegacy(db);

        ProfessionStore store = new ProfessionStore(dir);
        store.open();
        store.close();

        Path backup = dir.resolve("professions.db.bak-antes-remover-sub");
        assertTrue(Files.exists(backup), "no undo copy was written");
        try (Connection c = DriverManager.getConnection("jdbc:sqlite:" + backup);
             Statement st = c.createStatement();
             ResultSet rs = st.executeQuery("SELECT COUNT(*) FROM player_data")) {
            assertTrue(rs.next());
            assertEquals(4, rs.getInt(1), "the backup must be the PRE-migration snapshot");
        }
    }

    @Test
    @DisplayName("running the migration twice is a no-op and does not fail")
    void idempotent(@TempDir Path dir) throws Exception {
        Path db = dir.resolve("professions.db");
        seedLegacy(db);

        new ProfessionStore(dir).open();
        ProfessionStore second = new ProfessionStore(dir);
        second.open();
        try {
            assertEquals(2, count(db, "SELECT COUNT(*) FROM player_data"),
                    "keeper + one twin");
            PlayerData keeper = second.load(KEEPER, "Lilyh_");
            assertEquals(8, keeper.mainLevel());
            assertEquals(356, keeper.mainXp());
        } finally {
            second.close();
        }
    }

    @Test
    @DisplayName("a brand new database gets the clean schema and no backup")
    void freshDatabase(@TempDir Path dir) throws Exception {
        ProfessionStore store = new ProfessionStore(dir);
        store.open();
        try {
            Set<String> columns = tableColumns(dir.resolve("professions.db"));
            assertEquals(Set.of("uuid", "name", "main_prof", "main_level", "main_xp"), columns);
            assertFalse(Files.exists(dir.resolve("professions.db.bak-antes-remover-sub")));
        } finally {
            store.close();
        }
    }
}
