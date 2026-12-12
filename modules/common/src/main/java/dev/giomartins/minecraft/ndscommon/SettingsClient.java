package dev.giomartins.minecraft.ndscommon;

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
import org.bukkit.plugin.Plugin;

/**
 * A leitura das configurações que moram no Postgres, pela API.
 *
 * <p>O plugin NUNCA fala com o Postgres: o servidor pode estar fora do cluster
 * (é o caso de produção) e o banco não é público. A API é a ponte, com a mesma
 * {@code X-Api-Key} do menu.
 *
 * <p>A chamada é síncrona de propósito, mas SEMPRE roda numa thread assíncrona
 * do agendador. {@code HttpClient.send} numa thread do tick pararia o servidor
 * por até {@code timeout-seconds} quando a API estivesse fora.
 */
public final class SettingsClient {

    private final Plugin plugin;
    private final HttpClient http;
    private final String baseUrl;
    private final String apiKey;
    private final Duration timeout;

    private volatile long lastSyncEpochMs;
    private volatile boolean lastOk;
    private volatile String lastError = "";

    public SettingsClient(Plugin plugin, String baseUrl, String apiKey, int timeoutSeconds) {
        this.plugin = plugin;
        this.baseUrl = stripTrailingSlash(baseUrl);
        this.apiKey = apiKey == null ? "" : apiKey.trim();
        this.timeout = Duration.ofSeconds(Math.max(1, timeoutSeconds));
        this.http = HttpClient.newBuilder()
                .connectTimeout(timeout)
                .build();
    }

    /** {@code false} quando o operador esqueceu de configurar a API. */
    public boolean configured() {
        return !baseUrl.isBlank()
                && !apiKey.isBlank()
                && !"troque-me".equalsIgnoreCase(apiKey);
    }

    /**
     * Busca as linhas {@code ndscommon.*}. Devolve um mapa vazio quando a API
     * não está configurada; lança quando ela está e falhou, para o chamador
     * distinguir "não uso API" de "API caiu".
     */
    public Map<String, String> fetch() throws Exception {
        if (!configured()) {
            return Map.of();
        }
        HttpRequest request = HttpRequest.newBuilder()
                .uri(URI.create(baseUrl + "/v1/ndscommon/config"))
                .timeout(timeout)
                .header("Accept", "application/json")
                .header("X-Api-Key", apiKey)
                .GET()
                .build();
        HttpResponse<String> response = http.send(request, HttpResponse.BodyHandlers.ofString());
        if (response.statusCode() != 200) {
            throw new IllegalStateException("API respondeu " + response.statusCode());
        }
        Map<String, String> out = new LinkedHashMap<>();
        JsonObject root = JsonParser.parseString(response.body()).getAsJsonObject();
        JsonObject settings = root.getAsJsonObject("settings");
        if (settings != null) {
            for (Map.Entry<String, JsonElement> entry : settings.entrySet()) {
                if (entry.getValue() != null && entry.getValue().isJsonPrimitive()) {
                    out.put(entry.getKey(), entry.getValue().getAsString());
                }
            }
        }
        lastSyncEpochMs = System.currentTimeMillis();
        lastOk = true;
        lastError = "";
        return out;
    }

    public void markFailure(Throwable error) {
        lastOk = false;
        lastError = error == null ? "erro desconhecido" : String.valueOf(error.getMessage());
        plugin.getLogger().warning("NDSCommon: não consegui ler a config da API: " + lastError);
    }

    public long lastSyncEpochMs() {
        return lastSyncEpochMs;
    }

    public boolean lastOk() {
        return lastOk;
    }

    public String lastError() {
        return lastError;
    }

    private static String stripTrailingSlash(String url) {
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
