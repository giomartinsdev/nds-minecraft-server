package dev.giomartins.minecraft.ndshearts;

import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import com.google.gson.JsonParser;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.time.Duration;
import java.util.LinkedHashMap;
import java.util.Map;

/**
 * Reads the central domain overrides from {@code GET /v1/nds-domain/config}.
 *
 * <p>The endpoint answers both the resolved catalogue and the explicit
 * {@code overrides} map. This client reads only {@code overrides}: a row the
 * admin never edited in {@code /ndsa} keeps falling back to this plugin's
 * {@code config.yml}, so an existing installation is not silently rewritten by
 * the catalogue defaults.
 *
 * <p>The HTTP call blocks, so callers always run {@link #fetchOverrides()} from
 * an asynchronous scheduler thread. The API is optional: when the URL/key are
 * blank (or still the template placeholder) the plugin runs on local config.
 */
final class DomainConfigClient {

    private static final String PLACEHOLDER_KEY = "troque-me";

    private final String baseUrl;
    private final String apiKey;
    private final Duration timeout;
    private final HttpClient http;

    DomainConfigClient(String baseUrl, String apiKey, int timeoutSeconds) {
        this.baseUrl = stripSlash(baseUrl);
        this.apiKey = apiKey == null ? "" : apiKey.trim();
        this.timeout = Duration.ofSeconds(Math.max(1, timeoutSeconds));
        this.http = HttpClient.newBuilder()
                .connectTimeout(this.timeout)
                .followRedirects(HttpClient.Redirect.NORMAL)
                .build();
    }

    boolean configured() {
        return !baseUrl.isBlank()
                && !apiKey.isBlank()
                && !PLACEHOLDER_KEY.equalsIgnoreCase(apiKey);
    }

    /**
     * Fetches the explicit overrides. Returns an empty map when nothing was set
     * in the panel; throws when the API is configured but unreachable or
     * answered unexpectedly, so the caller can keep the previous snapshot.
     */
    Map<String, String> fetchOverrides() throws Exception {
        if (!configured()) {
            return Map.of();
        }
        HttpRequest request = HttpRequest.newBuilder()
                .uri(URI.create(baseUrl + "/v1/nds-domain/config"))
                .timeout(timeout)
                .header("Accept", "application/json")
                .header("X-Api-Key", apiKey)
                .GET()
                .build();
        HttpResponse<String> response = http.send(request, HttpResponse.BodyHandlers.ofString());
        if (response.statusCode() != 200) {
            throw new IllegalStateException("API respondeu " + response.statusCode()
                    + truncate(response.body()));
        }
        JsonElement parsed = JsonParser.parseString(response.body());
        if (!parsed.isJsonObject()) {
            throw new IllegalStateException("resposta inválida da API de domínio");
        }
        JsonObject root = parsed.getAsJsonObject();
        JsonObject overrides = root.getAsJsonObject("overrides");
        if (overrides == null) {
            return Map.of();
        }
        Map<String, String> out = new LinkedHashMap<>();
        for (Map.Entry<String, JsonElement> entry : overrides.entrySet()) {
            JsonElement value = entry.getValue();
            if (value != null && value.isJsonPrimitive()) {
                out.put(entry.getKey(), value.getAsString());
            }
        }
        return out;
    }

    private static String truncate(String body) {
        if (body == null || body.isBlank()) {
            return "";
        }
        String text = body.replace('\n', ' ').trim();
        return ": " + (text.length() <= 160 ? text : text.substring(0, 160));
    }

    private static String stripSlash(String url) {
        if (url == null) {
            return "";
        }
        String trimmed = url.trim();
        while (trimmed.endsWith("/")) {
            trimmed = trimmed.substring(0, trimmed.length() - 1);
        }
        return trimmed;
    }
}
