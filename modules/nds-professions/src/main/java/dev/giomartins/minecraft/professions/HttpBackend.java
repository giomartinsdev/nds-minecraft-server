package dev.giomartins.minecraft.professions;

import com.google.gson.JsonArray;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import com.google.gson.JsonParser;
import java.net.URI;
import java.net.URLEncoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.logging.Level;
import java.util.logging.Logger;

/**
 * The HTTP mirror of what NDSProfessions owns.
 *
 * <p>The plugin still decides XP, levels, abilities and the placed-block
 * behavior. The public API is the bridge to Postgres because the game server
 * may run outside the cluster and cannot resolve the internal database
 * service. The API route is a dumb mirror: it stores what the plugin sends.
 *
 * <p>Every write is idempotent: player rows upsert by UUID, settings by key,
 * blocks by coordinates, and the one-time legacy import is guarded by a marker
 * on the API side.
 */
final class HttpBackend {

    private static final Duration CONNECT_TIMEOUT = Duration.ofSeconds(5);
    private static final Duration REQUEST_TIMEOUT = Duration.ofSeconds(8);
    private static final String PLACEHOLDER_KEY = "troque-me";
    private static final int WRITE_BATCH = 200;

    /**
     * The settings row written by the one-time SQLite -> API import. When it is
     * present the plugin never reads {@code professions.db} again, so an old
     * local file cannot resurrect deleted rows or serve stale state.
     */
    static final String LEGACY_MARKER = "migration.sqlite_imported";

    private final Logger log;
    private final String baseUrl;
    private final String apiKey;
    private final HttpClient http;

    HttpBackend(Logger log, String baseUrl, String apiKey) {
        this.log = log;
        this.baseUrl = stripSlash(baseUrl);
        this.apiKey = apiKey == null ? "" : apiKey.trim();
        this.http = HttpClient.newBuilder()
                .connectTimeout(CONNECT_TIMEOUT)
                .followRedirects(HttpClient.Redirect.NORMAL)
                .build();
    }

    boolean configured() {
        return !baseUrl.isBlank()
                && !apiKey.isBlank()
                && !PLACEHOLDER_KEY.equalsIgnoreCase(apiKey);
    }

    // ------------------------------------------------------------------ read

    Map<String, String> loadSettings() {
        JsonObject body = get("/v1/nds-professions/settings");
        if (body == null) {
            return null;
        }
        Map<String, String> out = new LinkedHashMap<>();
        JsonArray rows = array(body, "settings");
        if (rows == null) {
            return out;
        }
        for (JsonElement row : rows) {
            if (!row.isJsonObject()) {
                continue;
            }
            JsonObject o = row.getAsJsonObject();
            try {
                out.put(o.get("key").getAsString(), stringOf(o, "value", ""));
            } catch (RuntimeException e) {
                log.warning("configuração de profissão inválida na API: " + row);
            }
        }
        return out;
    }

    List<ProfessionStore.Row> loadPlayers() {
        JsonObject body = get("/v1/nds-professions/players");
        if (body == null) {
            return null;
        }
        List<ProfessionStore.Row> out = new ArrayList<>();
        JsonArray rows = array(body, "players");
        if (rows == null) {
            return out;
        }
        for (JsonElement row : rows) {
            if (!row.isJsonObject()) {
                continue;
            }
            JsonObject o = row.getAsJsonObject();
            try {
                UUID uuid = UUID.fromString(o.get("uuid").getAsString());
                String name = stringOf(o, "name", "");
                String prof = stringOf(o, "main_prof", "");
                int level = intOf(o, "main_level", 1);
                int xp = intOf(o, "main_xp", 0);
                out.add(new ProfessionStore.Row(uuid, name, prof, level, xp, 0L));
            } catch (RuntimeException e) {
                log.warning("linha de profissão inválida na API: " + row);
            }
        }
        return out;
    }

    List<ProfessionStore.BlockRow> loadBlocks() {
        JsonObject body = get("/v1/nds-professions/blocks");
        if (body == null) {
            return null;
        }
        List<ProfessionStore.BlockRow> out = new ArrayList<>();
        JsonArray rows = array(body, "blocks");
        if (rows == null) {
            return out;
        }
        for (JsonElement row : rows) {
            if (!row.isJsonObject()) {
                continue;
            }
            JsonObject o = row.getAsJsonObject();
            try {
                out.add(new ProfessionStore.BlockRow(
                        o.get("world").getAsString(),
                        o.get("x").getAsInt(),
                        o.get("y").getAsInt(),
                        o.get("z").getAsInt(),
                        o.get("kind").getAsString(),
                        o.get("owner").getAsString(),
                        stringOf(o, "data", "")));
            } catch (RuntimeException e) {
                log.warning("bloco de profissão inválido na API: " + row);
            }
        }
        return out;
    }

    // ----------------------------------------------------------------- write

    boolean writePlayers(List<ProfessionStore.Row> rows) {
        if (rows.isEmpty()) {
            return true;
        }
        for (int start = 0; start < rows.size(); start += WRITE_BATCH) {
            int end = Math.min(rows.size(), start + WRITE_BATCH);
            JsonObject payload = new JsonObject();
            JsonArray players = new JsonArray();
            for (int i = start; i < end; i++) {
                ProfessionStore.Row row = rows.get(i);
                JsonObject o = new JsonObject();
                o.addProperty("uuid", row.uuid().toString());
                o.addProperty("name", row.name() == null ? "" : row.name());
                o.addProperty("main_prof", row.prof() == null ? "" : row.prof());
                o.addProperty("main_level", row.level());
                o.addProperty("main_xp", row.xp());
                players.add(o);
            }
            payload.add("players", players);
            if (send("PUT", "/v1/nds-professions/players", payload) == null) {
                return false;
            }
        }
        return true;
    }

    boolean putSetting(String key, String value) {
        JsonObject body = new JsonObject();
        body.addProperty("value", value == null ? "" : value);
        return send("PUT", "/v1/nds-professions/settings/" + encode(key), body) != null;
    }

    boolean deleteSetting(String key) {
        return send("DELETE", "/v1/nds-professions/settings/" + encode(key), null) != null;
    }

    boolean deleteSettingsPrefix(String prefix) {
        return send("DELETE", "/v1/nds-professions/settings?prefix=" + encode(prefix), null) != null;
    }

    boolean putBlock(ProfessionStore.BlockRow row) {
        JsonObject body = new JsonObject();
        body.addProperty("world", row.world());
        body.addProperty("x", row.x());
        body.addProperty("y", row.y());
        body.addProperty("z", row.z());
        body.addProperty("kind", row.kind());
        body.addProperty("owner", row.owner());
        body.addProperty("data", row.data() == null ? "" : row.data());
        return send("PUT", "/v1/nds-professions/blocks", body) != null;
    }

    boolean deleteBlock(String world, int x, int y, int z) {
        return send("DELETE",
                "/v1/nds-professions/blocks/" + encode(world) + "/" + x + "/" + y + "/" + z,
                null) != null;
    }

    record ImportOutcome(boolean imported, int players, int settings, int blocks) {
    }

    /**
     * Posts the one-time SQLite snapshot. The API answers `imported:false` when
     * the marker already exists; that is a successful no-op, not an error.
     */
    ImportOutcome importLegacy(
            List<ProfessionStore.Row> players,
            Map<String, String> settings,
            List<ProfessionStore.BlockRow> blocks) {
        JsonObject payload = new JsonObject();
        JsonArray playerRows = new JsonArray();
        for (ProfessionStore.Row row : players) {
            JsonObject o = new JsonObject();
            o.addProperty("uuid", row.uuid().toString());
            o.addProperty("name", row.name() == null ? "" : row.name());
            o.addProperty("main_prof", row.prof() == null ? "" : row.prof());
            o.addProperty("main_level", row.level());
            o.addProperty("main_xp", row.xp());
            playerRows.add(o);
        }
        payload.add("players", playerRows);

        JsonArray settingRows = new JsonArray();
        for (Map.Entry<String, String> entry : settings.entrySet()) {
            JsonObject o = new JsonObject();
            o.addProperty("key", entry.getKey());
            o.addProperty("value", entry.getValue() == null ? "" : entry.getValue());
            settingRows.add(o);
        }
        payload.add("settings", settingRows);

        JsonArray blockRows = new JsonArray();
        for (ProfessionStore.BlockRow row : blocks) {
            JsonObject o = new JsonObject();
            o.addProperty("world", row.world());
            o.addProperty("x", row.x());
            o.addProperty("y", row.y());
            o.addProperty("z", row.z());
            o.addProperty("kind", row.kind());
            o.addProperty("owner", row.owner());
            o.addProperty("data", row.data() == null ? "" : row.data());
            blockRows.add(o);
        }
        payload.add("blocks", blockRows);

        HttpResponse<String> response = send("POST", "/v1/nds-professions/import", payload);
        if (response == null) {
            return null;
        }
        JsonObject body = parse(response);
        if (body == null) {
            return null;
        }
        try {
            return new ImportOutcome(
                    body.has("imported") && body.get("imported").getAsBoolean(),
                    intOf(body, "players", 0),
                    intOf(body, "settings", 0),
                    intOf(body, "blocks", 0));
        } catch (RuntimeException e) {
            log.warning("resposta inválida da importação de profissões: " + response.body());
            return null;
        }
    }

    // --------------------------------------------------------------- transport

    private JsonObject get(String path) {
        HttpResponse<String> response = send("GET", path, null);
        return response == null ? null : parse(response);
    }

    private HttpResponse<String> send(String method, String path, JsonObject body) {
        try {
            HttpRequest.Builder builder = HttpRequest.newBuilder(URI.create(baseUrl + path))
                    .timeout(REQUEST_TIMEOUT)
                    .header("X-Api-Key", apiKey)
                    .header("Accept", "application/json");
            if (body == null) {
                builder.method(method, HttpRequest.BodyPublishers.noBody());
            } else {
                builder.header("Content-Type", "application/json");
                builder.method(method, HttpRequest.BodyPublishers.ofString(body.toString()));
            }
            HttpResponse<String> response =
                    http.send(builder.build(), HttpResponse.BodyHandlers.ofString());
            if (response.statusCode() / 100 != 2) {
                log.warning("NDSProfessions API " + method + " " + path + " -> "
                        + response.statusCode() + ": " + response.body());
                return null;
            }
            return response;
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            log.log(Level.WARNING, "interrompido ao falar com a API do NDSProfessions ("
                    + method + " " + path + ")", e);
            return null;
        } catch (Exception e) {
            log.log(Level.WARNING, "falha ao falar com a API do NDSProfessions ("
                    + method + " " + path + ")", e);
            return null;
        }
    }

    private JsonObject parse(HttpResponse<String> response) {
        try {
            JsonElement parsed = JsonParser.parseString(response.body());
            return parsed.isJsonObject() ? parsed.getAsJsonObject() : null;
        } catch (RuntimeException e) {
            log.warning("resposta não-JSON da API do NDSProfessions: " + response.body());
            return null;
        }
    }

    private static JsonArray array(JsonObject body, String key) {
        JsonElement value = body.get(key);
        return value != null && value.isJsonArray() ? value.getAsJsonArray() : null;
    }

    private static String stringOf(JsonObject body, String key, String fallback) {
        JsonElement value = body.get(key);
        return value != null && value.isJsonPrimitive() ? value.getAsString() : fallback;
    }

    private static int intOf(JsonObject body, String key, int fallback) {
        JsonElement value = body.get(key);
        if (value == null || !value.isJsonPrimitive()) {
            return fallback;
        }
        try {
            return value.getAsInt();
        } catch (RuntimeException e) {
            return fallback;
        }
    }

    private static String encode(String segment) {
        return URLEncoder.encode(segment, StandardCharsets.UTF_8).replace("+", "%20");
    }

    private static String stripSlash(String url) {
        String trimmed = url == null ? "" : url.trim();
        while (trimmed.endsWith("/")) {
            trimmed = trimmed.substring(0, trimmed.length() - 1);
        }
        return trimmed;
    }
}
