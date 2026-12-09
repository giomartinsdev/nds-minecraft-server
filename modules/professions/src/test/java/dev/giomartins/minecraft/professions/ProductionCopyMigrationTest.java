package dev.giomartins.minecraft.professions;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.Paths;
import java.sql.Connection;
import java.sql.DriverManager;
import java.sql.ResultSet;
import java.sql.Statement;
import java.util.HashSet;
import java.util.Set;
import org.junit.jupiter.api.Assumptions;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;

/**
 * The migration against a COPY of the live {@code professions.db}.
 *
 * <p>## Why this exists next to the synthetic test
 *
 * <p>{@link ProfessionStoreMigrationTest} builds a database from the previous
 * schema, which is what the code CLAIMED to write. This one reads the file the
 * production server actually has, so a column or a value nobody expected
 * (an inherited row from the old AdventureProfessions import, a level above the
 * cap, a NULL name) is exercised too.
 *
 * <p>It is SKIPPED, not failed, when the copy is absent — CI has no production
 * data and never will. The copy is produced by hand before a deploy that touches
 * the store:
 *
 * <pre>
 *   mkdir -p /tmp/migtest && cp /path/to/professions.db* /tmp/migtest/
 *   mvn -Dtest=ProductionCopyMigrationCheck test
 * </pre>
 */
class ProductionCopyMigrationTest {

    private static final Path COPY = Paths.get("/tmp/migtest/professions.db");

    @Test
    @DisplayName("the production copy migrates without losing a single trade")
    void runsAgainstTheProductionCopy() throws Exception {
        Assumptions.assumeTrue(Files.exists(COPY),
                "no production copy at " + COPY + " (expected outside the server)");

        int rowsBefore = rows();
        int withTradeBefore = rowsWithTrade();
        Assumptions.assumeTrue(rowsBefore > 0, "empty copy");

        ProfessionStore store = new ProfessionStore(COPY.getParent());
        store.open();
        store.close();

        assertFalse(columns().contains("sub_prof"), "sub_prof survived on the real file");
        assertFalse(columns().contains("sub_xp"), "sub_xp survived on the real file");
        // The only rows the cleanup may delete are the ones with no trade AND no
        // XP. Every player who ever picked a profession must survive.
        assertEquals(withTradeBefore, rowsWithTrade(),
                "the migration dropped rows that had a profession");
        assertTrue(rows() <= rowsBefore, "the migration invented rows");
        assertTrue(Files.exists(COPY.resolveSibling("professions.db.bak-antes-remover-sub")),
                "the undo copy was not written next to the real database");
    }

    private static int rows() throws Exception {
        return query("SELECT COUNT(*) FROM player_data");
    }

    private static int rowsWithTrade() throws Exception {
        return query("SELECT COUNT(*) FROM player_data WHERE main_prof IS NOT NULL AND main_prof <> ''");
    }

    private static int query(String sql) throws Exception {
        try (Connection c = DriverManager.getConnection("jdbc:sqlite:" + COPY);
             Statement st = c.createStatement();
             ResultSet rs = st.executeQuery(sql)) {
            return rs.next() ? rs.getInt(1) : 0;
        }
    }

    private static Set<String> columns() throws Exception {
        Set<String> out = new HashSet<>();
        try (Connection c = DriverManager.getConnection("jdbc:sqlite:" + COPY);
             Statement st = c.createStatement();
             ResultSet rs = st.executeQuery("PRAGMA table_info(player_data)")) {
            while (rs.next()) {
                out.add(rs.getString("name"));
            }
        }
        return out;
    }
}
