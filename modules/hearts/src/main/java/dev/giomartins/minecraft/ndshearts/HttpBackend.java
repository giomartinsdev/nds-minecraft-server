package dev.giomartins.minecraft.ndshearts;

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
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.UUID;
import java.util.logging.Level;
import java.util.logging.Logger;

/**
 * O espelho HTTP do que o NDSHearts possui.
 *
 * <p>## Por que existe, se o plugin já fala JDBC
 *
 * O plugin continua dono da regra: posse, progresso e recarga são decididos
 * aqui, não na API. Mas o servidor de jogo pode rodar fora do cluster
 * (EnxadaHost) e não resolve `postgres-dev.persistence-dev.svc.cluster.local`.
 * A API pública é a ponte; as tabelas continuam sendo um banco só, e a regra de
 * "um dono por coração" continua numa chave primária.
 *
 * <p>## Por que toda escrita é idempotente
 *
 * O {@link Store} tem um escritor único e pode repetir uma operação depois de um
 * timeout. `put` é upsert e o delete guardado nomeia o dono no WHERE. Repetir
 * qualquer um não duplica um coração nem tira de quem não é dono.
 *
 * <p>## O que uma falha faz
 *
 * Nada além de log. A memória do {@link Store} continua sendo a verdade da
 * sessão e o jogo não para porque a API está fora — o mesmo contrato que o
 * Postgres direto já tinha.
 */
final class HttpBackend {

    private static final Duration CONNECT_TIMEOUT = Duration.ofSeconds(5);
    private static final Duration REQUEST_TIMEOUT = Duration.ofSeconds(8);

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
        return !baseUrl.isBlank() && !apiKey.isBlank();
    }

    /** O schema é da API (embutido no binário dela e aplicado no boot dela). */
    void migrate() {
        // Nada a criar deste lado.
    }

    // ------------------------------------------------------------------ leitura

    /** Uma linha de `nds_hearts_owners`: o dono e quantas trocas a posse já teve. */
    record OwnerRow(UUID owner, int transfers) {}

    /**
     * O retrato da posse que o jar carrega no boot.
     *
     * <p>{@code transfers} é o contador PERMANENTE de cada coração, inclusive os
     * que estão no pool. É separado de {@code owners} porque um coração
     * devolvido ao mundo não tem dono, mas continua aposentado — e quem craftar
     * de novo não pode começar do zero.
     */
    record Snapshot(Map<String, OwnerRow> owners, Map<String, Integer> transfers) {}

    Snapshot loadOwners() {
        JsonObject body = get("/v1/nds-hearts/owners");
        if (body == null) {
            return null;
        }
        return new Snapshot(parseOwners(body), parseTransfers(body));
    }

    private Map<String, OwnerRow> parseOwners(JsonObject body) {
        Map<String, OwnerRow> out = new LinkedHashMap<>();
        JsonArray rows = array(body, "owners");
        if (rows == null) {
            return out;
        }
        for (JsonElement row : rows) {
            if (!row.isJsonObject()) {
                continue;
            }
            JsonObject o = row.getAsJsonObject();
            try {
                int transfers = o.has("transfers") ? o.get("transfers").getAsInt() : 0;
                out.put(o.get("kind").getAsString(),
                        new OwnerRow(UUID.fromString(o.get("owner").getAsString()), transfers));
            } catch (RuntimeException e) {
                log.warning("dono de coração inválido na API: " + row);
            }
        }
        return out;
    }

    /**
     * O contador permanente de cada coração. Uma API antiga não manda a lista;
     * nesse caso volta vazio e o jar só conhece o contador dos corações que
     * estão com dono (o que ainda é o caso de todo coração aposentado hoje).
     */
    private Map<String, Integer> parseTransfers(JsonObject body) {
        Map<String, Integer> out = new LinkedHashMap<>();
        JsonArray rows = array(body, "transfers");
        if (rows == null) {
            log.warning("a API não devolveu o contador permanente de trocas;"
                    + " corações no pool podem parecer novos até o próximo deploy");
            return out;
        }
        for (JsonElement row : rows) {
            if (!row.isJsonObject()) {
                continue;
            }
            JsonObject o = row.getAsJsonObject();
            try {
                out.put(o.get("kind").getAsString(), o.get("transfers").getAsInt());
            } catch (RuntimeException e) {
                log.warning("contador de trocas inválido na API: " + row);
            }
        }
        return out;
    }

    Map<String, Integer> loadProgress(UUID id) {
        JsonObject body = get("/v1/nds-hearts/progress/" + id);
        if (body == null) {
            return null;
        }
        Map<String, Integer> out = new LinkedHashMap<>();
        JsonArray rows = array(body, "progress");
        if (rows == null) {
            return out;
        }
        for (JsonElement row : rows) {
            if (!row.isJsonObject()) {
                continue;
            }
            JsonObject o = row.getAsJsonObject();
            try {
                out.put(o.get("kind").getAsString(), o.get("progress").getAsInt());
            } catch (RuntimeException e) {
                log.warning("progresso de coração inválido na API: " + row);
            }
        }
        return out;
    }

    Map<String, Long> loadCooldowns(UUID id) {
        JsonObject body = get("/v1/nds-hearts/cooldowns/" + id);
        if (body == null) {
            return null;
        }
        Map<String, Long> out = new LinkedHashMap<>();
        JsonArray rows = array(body, "cooldowns");
        if (rows == null) {
            return out;
        }
        for (JsonElement row : rows) {
            if (!row.isJsonObject()) {
                continue;
            }
            JsonObject o = row.getAsJsonObject();
            try {
                out.put(o.get("ability").getAsString(), o.get("ready_at").getAsLong());
            } catch (RuntimeException e) {
                log.warning("recarga inválida na API: " + row);
            }
        }
        return out;
    }

    // ------------------------------------------------------------------ escrita

    void writeOwner(String kind, UUID owner, int transfers) {
        JsonObject body = new JsonObject();
        body.addProperty("owner", owner.toString());
        // O contador viaja junto: sem ele a API não consegue desenhar "Trocas:
        // n/5" nem recusar a sexta troca antes de emitir o comando.
        body.addProperty("transfers", transfers);
        put("/v1/nds-hearts/owners/" + encode(kind), body);
    }

    void deleteOwner(UUID owner, String kind) {
        delete("/v1/nds-hearts/owners/" + encode(kind) + "?owner=" + owner);
    }

    void deleteOwners(UUID owner) {
        delete("/v1/nds-hearts/owners?owner=" + owner);
    }

    void writeProgress(UUID id, String kind, int value) {
        JsonObject body = new JsonObject();
        body.addProperty("progress", value);
        put("/v1/nds-hearts/progress/" + id + "/" + encode(kind), body);
    }

    void deleteProgress(UUID id, String kind) {
        delete("/v1/nds-hearts/progress/" + id + "/" + encode(kind));
    }

    void deleteProgress(UUID id) {
        delete("/v1/nds-hearts/progress/" + id);
    }

    void writeCooldown(UUID id, String ability, long readyAt) {
        JsonObject body = new JsonObject();
        body.addProperty("ready_at", readyAt);
        put("/v1/nds-hearts/cooldowns/" + id + "/" + encode(ability), body);
    }

    // --------------------------------------------------------------- transporte

    private JsonObject get(String path) {
        HttpResponse<String> response = send("GET", path, null);
        return response == null ? null : parse(response);
    }

    private void put(String path, JsonObject body) {
        send("PUT", path, body);
    }

    private void post(String path, JsonObject body) {
        send("POST", path, body);
    }

    private void delete(String path) {
        send("DELETE", path, null);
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
                log.warning("NDSHearts API " + method + " " + path + " -> "
                        + response.statusCode() + ": " + response.body());
                return null;
            }
            return response;
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            log.log(Level.WARNING, "interrompido ao falar com a API do NDSHearts ("
                    + method + " " + path + ")", e);
            return null;
        } catch (Exception e) {
            log.log(Level.WARNING, "falha ao falar com a API do NDSHearts ("
                    + method + " " + path + ")", e);
            return null;
        }
    }

    private JsonObject parse(HttpResponse<String> response) {
        try {
            JsonElement parsed = JsonParser.parseString(response.body());
            return parsed.isJsonObject() ? parsed.getAsJsonObject() : null;
        } catch (RuntimeException e) {
            log.warning("resposta não-JSON da API do NDSHearts: " + response.body());
            return null;
        }
    }

    private static JsonArray array(JsonObject body, String key) {
        JsonElement value = body.get(key);
        return value != null && value.isJsonArray() ? value.getAsJsonArray() : null;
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
