package dev.giomartins.minecraft.ndsdimensions;

import com.google.gson.Gson;
import com.google.gson.JsonSyntaxException;
import com.google.gson.annotations.SerializedName;
import java.io.IOException;
import java.net.URI;
import java.net.URLEncoder;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.time.Duration;
import java.util.UUID;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.TimeUnit;
import java.util.logging.Logger;

/**
 * The plugin's only HTTP client. Every purchase and session mutation goes
 * through the API so the wallet debit and the session row stay in one
 * transaction.
 */
final class ApiClient {

    private static final Gson GSON = new Gson();

    private final Logger log;
    private final HttpClient http;
    private final String baseUrl;
    private final String apiKey;
    private final Duration timeout;

    ApiClient(DimensionSettings settings, Logger log) {
        this.log = log;
        this.baseUrl = settings.normalizedApiUrl();
        this.apiKey = settings.apiKey();
        this.timeout = Duration.ofSeconds(settings.timeoutSeconds());
        this.http = HttpClient.newBuilder()
                .connectTimeout(timeout)
                .followRedirects(HttpClient.Redirect.NORMAL)
                .build();
    }

    CompletableFuture<DimensionSettings.ApiConfigPayload> fetchConfig() {
        HttpRequest request = request("/v1/nds-dimensions/config").GET().build();
        return send(request, DimensionSettings.ApiConfigPayload.class);
    }

    CompletableFuture<PurchaseResponse> purchase(UUID uuid, String name, String dimension) {
        String body = GSON.toJson(new PurchaseRequest(uuid.toString(), name, dimension));
        HttpRequest request = request("/v1/nds-dimensions/purchase")
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(body))
                .build();
        return send(request, PurchaseResponse.class);
    }

    CompletableFuture<Void> endSession(String sessionId, UUID uuid, String reason,
                                       boolean returnOnJoin) {
        String body = GSON.toJson(new EndSessionRequest(sessionId, uuid.toString(),
                reason, returnOnJoin));
        HttpRequest request = request("/v1/nds-dimensions/sessions/end")
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(body))
                .build();
        return send(request, Void.class);
    }

    /** Blocking variant only for onDisable, with a short cap so shutdown cannot hang. */
    void endSessionBlocking(String sessionId, UUID uuid, String reason, boolean returnOnJoin) {
        try {
            endSession(sessionId, uuid, reason, returnOnJoin)
                    .orTimeout(2, TimeUnit.SECONDS)
                    .join();
        } catch (RuntimeException e) {
            log.warning("dimensions: end session at shutdown failed: " + rootMessage(e));
        }
    }

    CompletableFuture<Boolean> claimReturn(UUID uuid) {
        String body = GSON.toJson(new UuidRequest(uuid.toString()));
        HttpRequest request = request("/v1/nds-dimensions/return/claim")
                .header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString(body))
                .build();
        return send(request, ClaimResponse.class)
                .thenApply(response -> response != null && response.returnToSpawn);
    }

    CompletableFuture<ActiveResponse> active(UUID uuid) {
        String url = baseUrl + "/v1/nds-dimensions/active?uuid="
                + encode(uuid.toString());
        return send(request(url).GET().build(), ActiveResponse.class);
    }

    CompletableFuture<Void> setSpawn(String dimension, DimensionSettings.Spawn spawn) {
        String body = GSON.toJson(new SpawnRequest(
                spawn.world(), spawn.x(), spawn.y(), spawn.z(), spawn.yaw(), spawn.pitch()));
        String url = baseUrl + "/v1/nds-dimensions/spawns/" + encode(dimension);
        HttpRequest request = request(url)
                .header("Content-Type", "application/json")
                .PUT(HttpRequest.BodyPublishers.ofString(body))
                .build();
        return send(request, Void.class);
    }

    private HttpRequest.Builder request(String pathOrUrl) {
        String url = pathOrUrl.startsWith("http") ? pathOrUrl : baseUrl + pathOrUrl;
        return HttpRequest.newBuilder(URI.create(url))
                .timeout(timeout)
                .header("X-Api-Key", apiKey)
                .header("Accept", "application/json");
    }

    private <T> CompletableFuture<T> send(HttpRequest request, Class<T> type) {
        return http.sendAsync(request, HttpResponse.BodyHandlers.ofString())
                .thenApply(response -> {
                    int status = response.statusCode();
                    if (status < 200 || status >= 300) {
                        throw new ApiException(status, response.body());
                    }
                    if (type == Void.class || response.body() == null || response.body().isBlank()) {
                        return null;
                    }
                    try {
                        return GSON.fromJson(response.body(), type);
                    } catch (JsonSyntaxException e) {
                        throw new ApiException(status, "resposta inválida: " + response.body());
                    }
                });
    }

    private static String encode(String value) {
        return URLEncoder.encode(value, StandardCharsets.UTF_8);
    }

    static String rootMessage(Throwable error) {
        Throwable current = error;
        while (current.getCause() != null && current.getCause() != current) {
            current = current.getCause();
        }
        return current.getMessage() == null ? current.getClass().getSimpleName()
                : current.getMessage();
    }

    private static final class ApiException extends RuntimeException {
        ApiException(int status, String body) {
            super("HTTP " + status + ": " + truncate(body));
        }

        private static String truncate(String body) {
            if (body == null) {
                return "";
            }
            return body.length() <= 200 ? body : body.substring(0, 200);
        }
    }

    private record PurchaseRequest(String uuid, String name, String dimension) {}

    private record EndSessionRequest(
            @SerializedName("session_id") String sessionId,
            String uuid,
            String reason,
            @SerializedName("return_on_join") boolean returnOnJoin) {}

    private record UuidRequest(String uuid) {}

    private record SpawnRequest(String world, double x, double y, double z, float yaw, float pitch) {}

    static final class PurchaseResponse {
        boolean ok;
        String code;
        long balance;
        String message;
        @SerializedName("session_id")
        String sessionId;
        String dimension;
        long price;
        @SerializedName("duration_seconds")
        int durationSeconds;
        @SerializedName("expires_at_ms")
        long expiresAtMillis;
    }

    static final class ActiveResponse {
        boolean active;
        @SerializedName("session_id")
        String sessionId;
        String dimension;
        long price;
        @SerializedName("duration_seconds")
        int durationSeconds;
        @SerializedName("expires_at_ms")
        long expiresAtMillis;
    }

    private static final class ClaimResponse {
        @SerializedName("return_to_spawn")
        boolean returnToSpawn;
    }
}
