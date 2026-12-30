package dev.giomartins.minecraft.professions;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.junit.jupiter.api.Assertions.assertTrue;

import com.google.gson.JsonArray;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import com.google.gson.JsonParser;
import com.sun.net.httpserver.HttpExchange;
import com.sun.net.httpserver.HttpServer;
import java.io.IOException;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.nio.file.Path;
import java.sql.Connection;
import java.sql.DriverManager;
import java.sql.Statement;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.logging.Logger;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;

@DisplayName("profession API store")
class ApiProfessionStoreTest {

    private static final Logger LOG = Logger.getLogger("NDSProfessionsTest");
    private static final String KEY = "test-key";
    private static final UUID ALEX = UUID.fromString("11111111-1111-1111-1111-111111111111");
    private static final UUID WORLD = UUID.fromString("55555555-5555-5555-5555-555555555555");

    private HttpServer server;
    private State state;
    private HttpBackend http;

    static final class State {
        final Map<String, JsonObject> players = new LinkedHashMap<>();
        final Map<String, String> settings = new LinkedHashMap<>();
        final Map<String, JsonObject> blocks = new LinkedHashMap<>();
        final List<String> calls = new CopyOnWriteArrayList<>();
    }

    @BeforeEach
    void start() throws IOException {
        state = new State();
        server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/", this::handle);
        server.start();
        http = new HttpBackend(LOG, "http://127.0.0.1:" + server.getAddress().getPort(), KEY);
    }

    @AfterEach
    void stop() {
        if (server != null) {
            server.stop(0);
        }
    }

    private void handle(HttpExchange exchange) throws IOException {
        try {
            String key = exchange.getRequestHeaders().getFirst("X-Api-Key");
            if (!KEY.equals(key)) {
                reply(exchange, 401, "{}");
                return;
            }
            String method = exchange.getRequestMethod();
            String path = exchange.getRequestURI().getPath();
            String query = exchange.getRequestURI().getQuery();
            String raw = new String(exchange.getRequestBody().readAllBytes(), StandardCharsets.UTF_8);
            JsonObject body = raw.isBlank() ? new JsonObject() : JsonParser.parseString(raw).getAsJsonObject();
            state.calls.add(method + " " + path + (query == null ? "" : "?" + query));

            if (method.equals("GET") && path.equals("/v1/nds-professions/players")) {
                JsonObject out = new JsonObject();
                JsonArray rows = new JsonArray();
                state.players.values().forEach(rows::add);
                out.add("players", rows);
                reply(exchange, 200, out.toString());
            } else if (method.equals("PUT") && path.equals("/v1/nds-professions/players")) {
                for (JsonElement row : body.getAsJsonArray("players")) {
                    JsonObject o = row.getAsJsonObject();
                    state.players.put(o.get("uuid").getAsString(), o);
                }
                reply(exchange, 204, "");
            } else if (method.equals("GET") && path.equals("/v1/nds-professions/settings")) {
                JsonObject out = new JsonObject();
                JsonArray rows = new JsonArray();
                state.settings.forEach((k, v) -> {
                    JsonObject o = new JsonObject();
                    o.addProperty("key", k);
                    o.addProperty("value", v);
                    rows.add(o);
                });
                out.add("settings", rows);
                reply(exchange, 200, out.toString());
            } else if (method.equals("PUT") && path.startsWith("/v1/nds-professions/settings/")) {
                state.settings.put(decode(path.substring("/v1/nds-professions/settings/".length())),
                        body.get("value").getAsString());
                reply(exchange, 204, "");
            } else if (method.equals("DELETE") && path.startsWith("/v1/nds-professions/settings/")) {
                state.settings.remove(decode(path.substring("/v1/nds-professions/settings/".length())));
                reply(exchange, 204, "");
            } else if (method.equals("DELETE") && path.equals("/v1/nds-professions/settings")) {
                String prefix = query == null ? "" : decode(query.substring("prefix=".length()));
                state.settings.keySet().removeIf(k -> k.startsWith(prefix));
                JsonObject out = new JsonObject();
                out.addProperty("deleted", 0);
                reply(exchange, 200, out.toString());
            } else if (method.equals("GET") && path.equals("/v1/nds-professions/blocks")) {
                JsonObject out = new JsonObject();
                JsonArray rows = new JsonArray();
                state.blocks.values().forEach(rows::add);
                out.add("blocks", rows);
                reply(exchange, 200, out.toString());
            } else if (method.equals("PUT") && path.equals("/v1/nds-professions/blocks")) {
                String id = body.get("world").getAsString() + "|" + body.get("x").getAsInt()
                        + "|" + body.get("y").getAsInt() + "|" + body.get("z").getAsInt();
                state.blocks.put(id, body);
                reply(exchange, 204, "");
            } else if (method.equals("DELETE") && path.startsWith("/v1/nds-professions/blocks/")) {
                String[] parts = path.substring("/v1/nds-professions/blocks/".length()).split("/");
                state.blocks.remove(parts[0] + "|" + parts[1] + "|" + parts[2] + "|" + parts[3]);
                reply(exchange, 204, "");
            } else if (method.equals("POST") && path.equals("/v1/nds-professions/import")) {
                boolean imported = !state.settings.containsKey("migration.sqlite_imported");
                int playersAdded = 0;
                int settingsAdded = 0;
                int blocksAdded = 0;
                if (imported) {
                    for (JsonElement row : body.getAsJsonArray("players")) {
                        JsonObject o = row.getAsJsonObject();
                        if (state.players.putIfAbsent(o.get("uuid").getAsString(), o) == null) {
                            playersAdded++;
                        }
                    }
                    for (JsonElement row : body.getAsJsonArray("settings")) {
                        JsonObject o = row.getAsJsonObject();
                        if (state.settings.putIfAbsent(
                                o.get("key").getAsString(), o.get("value").getAsString()) == null) {
                            settingsAdded++;
                        }
                    }
                    for (JsonElement row : body.getAsJsonArray("blocks")) {
                        JsonObject o = row.getAsJsonObject();
                        String id = o.get("world").getAsString() + "|" + o.get("x").getAsInt()
                                + "|" + o.get("y").getAsInt() + "|" + o.get("z").getAsInt();
                        if (state.blocks.putIfAbsent(id, o) == null) {
                            blocksAdded++;
                        }
                    }
                    state.settings.put("migration.sqlite_imported", "now");
                }
                JsonObject out = new JsonObject();
                out.addProperty("imported", imported);
                out.addProperty("players", playersAdded);
                out.addProperty("settings", settingsAdded);
                out.addProperty("blocks", blocksAdded);
                reply(exchange, 200, out.toString());
            } else {
                reply(exchange, 404, "{}");
            }
        } catch (RuntimeException e) {
            reply(exchange, 500, "{}");
        }
    }

    private static void reply(HttpExchange exchange, int status, String body) throws IOException {
        byte[] bytes = body.getBytes(StandardCharsets.UTF_8);
        exchange.getResponseHeaders().set("Content-Type", "application/json");
        exchange.sendResponseHeaders(status, bytes.length == 0 ? -1 : bytes.length);
        if (bytes.length > 0) {
            exchange.getResponseBody().write(bytes);
        }
        exchange.close();
    }

    private static String decode(String raw) {
        return java.net.URLDecoder.decode(raw, StandardCharsets.UTF_8);
    }

    @Test
    @DisplayName("loads the API snapshot and writes settings, players and blocks")
    void roundTrip() throws Exception {
        state.players.put(ALEX.toString(), JsonParser.parseString("""
                {"uuid":"%s","name":"Alex","main_prof":"minerador","main_level":8,"main_xp":356}
                """.formatted(ALEX)).getAsJsonObject());
        state.settings.put("xp.minerador.pedra", "9");

        List<ProfessionStore.Row> players = http.loadPlayers();
        Map<String, String> settings = http.loadSettings();
        List<ProfessionStore.BlockRow> blocks = http.loadBlocks();
        assertNotNull(players);
        assertNotNull(settings);
        assertNotNull(blocks);

        ApiProfessionStore store = new ApiProfessionStore(LOG, http, players, settings, blocks);
        assertEquals("9", store.setting("xp.minerador.pedra"));
        assertEquals("minerador", store.load(ALEX, "Alex").mainProfId());
        assertEquals(1, store.all().size());

        store.setting("xp.minerador.pedra", "11");
        store.setting("xp_cap_level", "30");
        assertEquals(1, store.deleteSettingsPrefix("xp.minerador."));
        assertFalse(store.settingsWithPrefix("xp.minerador.").containsKey("xp.minerador.pedra"));

        ProfessionStore.Row updated = new ProfessionStore.Row(
                ALEX, "Alex", "minerador", 9, 12, 0L);
        store.saveAll(List.of(updated));

        store.saveAbilityBlock(new ProfessionStore.BlockRow(
                WORLD.toString(), 10, 64, -20, "tide_trap", ALEX.toString(), "enabled=1"));
        store.deleteAbilityBlock(WORLD.toString(), 10, 64, -20);
        store.close();

        assertEquals("minerador", state.players.get(ALEX.toString()).get("main_prof").getAsString());
        assertEquals(9, state.players.get(ALEX.toString()).get("main_level").getAsInt());
        assertEquals(12, state.players.get(ALEX.toString()).get("main_xp").getAsInt());
        assertEquals("30", state.settings.get("xp_cap_level"));
        assertFalse(state.settings.containsKey("xp.minerador.pedra"));
        assertTrue(state.blocks.isEmpty());
        assertTrue(state.calls.contains("PUT /v1/nds-professions/players"));
    }

    @Test
    @DisplayName("the legacy import is idempotent and imports players, settings and blocks")
    void legacyImport() {
        List<ProfessionStore.Row> legacyRows = List.of(
                new ProfessionStore.Row(ALEX, "Alex", "minerador", 8, 356, 0L));
        Map<String, String> legacySettings = Map.of("xp.minerador.pedra", "9");
        List<ProfessionStore.BlockRow> legacyBlocks = List.of(
                new ProfessionStore.BlockRow(WORLD.toString(), 10, 64, -20, "tide_trap",
                        ALEX.toString(), "enabled=1"));

        HttpBackend.ImportOutcome first =
                http.importLegacy(legacyRows, legacySettings, legacyBlocks);
        assertNotNull(first);
        assertTrue(first.imported());
        assertEquals(1, first.players());

        HttpBackend.ImportOutcome second =
                http.importLegacy(legacyRows, legacySettings, legacyBlocks);
        assertNotNull(second);
        assertFalse(second.imported());
        assertEquals(1, state.players.size());
        assertEquals(1, state.blocks.size());
        assertEquals("9", state.settings.get("xp.minerador.pedra"));

        ApiProfessionStore store = new ApiProfessionStore(
                LOG, http, new ArrayList<>(), new LinkedHashMap<>(), new ArrayList<>());
        store.close();
    }

    @Test
    @DisplayName("AdventureProfessions import upserts rows through the API")
    void adventureImport(@TempDir Path dir) throws Exception {
        Path db = dir.resolve("adventureprofessions.db");
        try (Connection c = DriverManager.getConnection("jdbc:sqlite:" + db);
             Statement st = c.createStatement()) {
            st.execute("CREATE TABLE player_data (uuid TEXT PRIMARY KEY, name TEXT,"
                    + " main_prof TEXT, main_level INTEGER, main_xp INTEGER)");
            st.execute("INSERT INTO player_data VALUES ('" + ALEX
                    + "','Alex','minerador',8,356)");
        }
        ApiProfessionStore store = new ApiProfessionStore(
                LOG, http, new ArrayList<>(), new LinkedHashMap<>(), new ArrayList<>());
        assertEquals(1, store.importFrom(db));
        assertEquals("minerador", store.load(ALEX, "Alex").mainProfId());
        store.close();
        assertEquals(1, state.players.size());
        assertEquals(356, state.players.get(ALEX.toString()).get("main_xp").getAsInt());
    }
}
