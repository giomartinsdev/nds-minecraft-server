package dev.giomartins.minecraft.professions;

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
 * Reads explicit central-domain overrides from {@code GET /v1/nds-domain/config}.
 *
 * <p>Only the {@code overrides} map is consumed: a row that was never edited in
 * {@code /ndsa} keeps falling back to local {@code config.yml}/stored state.
 * The request blocks, so callers always invoke {@link #fetchOverrides()} on an
 * asynchronous scheduler thread and keep the previous snapshot on failure.
 *
 * <p>The API is optional: blank credentials (or the template placeholder) leave
 * the plugin running on its local configuration.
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
            throw new IllegalStateException("API respondeu " + response.statusCode());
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
