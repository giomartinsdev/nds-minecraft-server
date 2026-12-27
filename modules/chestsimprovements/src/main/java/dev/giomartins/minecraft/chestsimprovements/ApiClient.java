package dev.giomartins.minecraft.chestsimprovements;

import com.google.gson.Gson;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import com.google.gson.JsonParser;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.time.Duration;
import java.util.concurrent.CompletableFuture;
import org.bukkit.plugin.Plugin;

/** Async HTTP bridge to the Go API. Never blocks the server thread. */
public final class ApiClient {

    public static final class ApiException extends RuntimeException {
        private final int status;
        private final String detail;

        public ApiException(int status, String detail) {
            super("API " + status + ": " + detail);
            this.status = status;
            this.detail = detail;
        }

        public int status() {
            return status;
        }

        public String detail() {
            return detail;
        }

        public boolean isUnauthorized() {
            return status == 401 || status == 403;
        }

        public boolean isNotFound() {
            return status == 404;
        }
    }

    private final Plugin plugin;
    private final Gson gson = new Gson();
    private final HttpClient http;
    private final String baseUrl;
    private final String apiKey;
    private final Duration timeout;

    public ApiClient(Plugin plugin, String baseUrl, String apiKey, int timeoutSeconds) {
        this.plugin = plugin;
        this.baseUrl = strip(baseUrl);
        this.apiKey = apiKey == null ? "" : apiKey.trim();
        this.timeout = Duration.ofSeconds(Math.max(1, timeoutSeconds));
        this.http = HttpClient.newBuilder().connectTimeout(timeout).build();
    }

    public boolean configured() {
        return !baseUrl.isBlank() && !apiKey.isBlank() && !"__API_KEY__".equals(apiKey);
    }

    public String baseUrl() {
        return baseUrl;
    }

    public CompletableFuture<JsonObject> get(String path) {
        return request("GET", path, null);
    }

    public CompletableFuture<JsonObject> post(String path, JsonObject body) {
        return request("POST", path, body);
    }

    public CompletableFuture<JsonObject> put(String path, JsonObject body) {
        return request("PUT", path, body);
    }

    private CompletableFuture<JsonObject> request(String method, String path, JsonObject body) {
        if (!configured()) {
            return CompletableFuture.failedFuture(new ApiException(0, "api não configurada"));
        }
        HttpRequest.Builder builder = HttpRequest.newBuilder()
                .uri(URI.create(baseUrl + path))
                .timeout(timeout)
                .header("Accept", "application/json")
                .header("X-Api-Key", apiKey)
                .header("Content-Type", "application/json");
        if (body == null) {
            builder.method(method, HttpRequest.BodyPublishers.noBody());
        } else {
            builder.method(method, HttpRequest.BodyPublishers.ofString(gson.toJson(body)));
        }
        return http.sendAsync(builder.build(), HttpResponse.BodyHandlers.ofString())
                .thenApply(response -> {
                    JsonObject parsed = parseObject(response.body());
                    if (response.statusCode() < 200 || response.statusCode() >= 300) {
                        String msg = parsed != null && parsed.has("error")
                                ? parsed.get("error").getAsString()
                                : (response.body() == null ? "" : response.body());
                        throw new ApiException(response.statusCode(), msg);
                    }
                    return parsed == null ? new JsonObject() : parsed;
                });
    }

    private JsonObject parseObject(String text) {
        if (text == null || text.isBlank()) {
            return null;
        }
        try {
            JsonElement el = JsonParser.parseString(text);
            return el.isJsonObject() ? el.getAsJsonObject() : null;
        } catch (RuntimeException e) {
            return null;
        }
    }

    public void logFailure(String context, Throwable error) {
        plugin.getLogger().warning("NDSChestsImprovements: " + context + ": " + error.getMessage());
    }

    private static String strip(String url) {
        if (url == null) {
            return "";
        }
        String s = url.trim();
        while (s.endsWith("/")) {
            s = s.substring(0, s.length() - 1);
        }
        return s;
    }
}
