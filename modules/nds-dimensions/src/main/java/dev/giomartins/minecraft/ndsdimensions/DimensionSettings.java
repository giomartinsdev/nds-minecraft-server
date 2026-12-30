package dev.giomartins.minecraft.ndsdimensions;

import com.google.gson.annotations.SerializedName;
import java.util.LinkedHashMap;
import java.util.Map;
import org.bukkit.configuration.file.FileConfiguration;
import org.bukkit.plugin.java.JavaPlugin;

/**
 * Resolved configuration of the dimension passes.
 *
 * <p>The API owns the truth. This record starts with the local config.yml
 * fallback and is replaced atomically when the API answers
 * {@code GET /v1/nds-dimensions/config}. The plugin never evaluates prices or
 * durations itself; it only displays and executes what this record carries.
 */
record DimensionSettings(
        String apiUrl,
        String apiKey,
        int timeoutSeconds,
        Map<String, Long> prices,
        Map<String, Integer> durations,
        String guiTitle,
        Map<String, String> messages,
        Map<String, Spawn> spawns,
        Npc npc) {

    static final String NETHER = "nether";
    static final String END = "end";
    static final String MAIN = "main";
    private static final String PLACEHOLDER_KEY = "troque-me";

    static final Map<String, String> DEFAULT_MESSAGES = Map.ofEntries(
            Map.entry("no_access", "&cO acesso ao %dimension% é exclusivo pelo Guardião das Dimensões no spawn."),
            Map.entry("purchase_success", "&aVocê comprou o ingresso para o %dimension%! Aproveite por %duration%."),
            Map.entry("enter_warning", "&c&lATENÇÃO: &cse você morrer no %dimension%, todos os seus itens e XP serão apagados para sempre. Não haverá baú de morte para recuperar."),
            Map.entry("insufficient_funds", "&cSaldo insuficiente. Você precisa de %price% NDSCoins."),
            Map.entry("already_active", "&eVocê já tem um ingresso ativo para o %dimension%."),
            Map.entry("api_error", "&cNão consegui falar com a API agora. Tente de novo."),
            Map.entry("unavailable", "&cO %dimension% está indisponível no momento. Tente novamente mais tarde."),
            Map.entry("warning_5m", "&eAtenção: faltam 5 minutos para o seu ingresso expirar."),
            Map.entry("warning_1m", "&eAtenção: falta 1 minuto para o seu ingresso expirar."),
            Map.entry("warning_10s", "&cAtenção: faltam 10 segundos para o seu ingresso expirar."),
            Map.entry("timeout", "&cSeu ingresso expirou. Você foi levado ao spawn."),
            Map.entry("death", "&cVocê morreu no %dimension%. Todos os seus itens e XP foram perdidos e seu ingresso foi encerrado."),
            Map.entry("quit", "&eVocê saiu do servidor. Seu ingresso foi encerrado."),
            Map.entry("kick", "&cSeu ingresso foi encerrado por um administrador."),
            Map.entry("travel_enter", "&6%player% viajou para o %dimension%!"),
            Map.entry("travel_return", "&6%player% retornou ao spawn."),
            Map.entry("nether_name", "Nether"),
            Map.entry("end_name", "The End"),
            Map.entry("main_name", "Spawn"),
            Map.entry("button_nether", "&cIngresso para o Nether"),
            Map.entry("button_end", "&5Ingresso para o The End"),
            Map.entry("gui_price_line", "&7Preço: &6%price% NDSCoins"),
            Map.entry("gui_duration_line", "&7Duração: &f%duration%"),
            Map.entry("gui_death_warning", "&cMorrer no %dimension% apaga todos os itens e XP para sempre (sem baú de morte)."),
            Map.entry("gui_status_active", "&aAcesso ativo: %time% restantes"),
            Map.entry("gui_status_none", "&7Sem acesso ativo"));

    DimensionSettings {
        prices = Map.copyOf(prices);
        durations = Map.copyOf(durations);
        messages = Map.copyOf(messages);
        spawns = Map.copyOf(spawns);
    }

    record Npc(String world, double x, double y, double z, float yaw, float pitch, String name) {}

    record Spawn(String world, double x, double y, double z, float yaw, float pitch) {
        boolean configured() {
            return world != null && !world.isBlank();
        }
    }

    /** Wire shape returned by {@code GET /v1/nds-dimensions/config}. */
    static final class ApiConfigPayload {
        Map<String, Long> prices;
        Map<String, Integer> durations;
        @SerializedName("gui_title")
        String guiTitle;
        Map<String, String> messages;
        Map<String, ApiSpawnPayload> spawns;
    }

    /** One spawn entry of the API payload. */
    static final class ApiSpawnPayload {
        String world;
        double x;
        double y;
        double z;
        float yaw;
        float pitch;

        Spawn toSpawn() {
            return new Spawn(world == null ? "" : world.trim(), x, y, z, yaw, pitch);
        }
    }

    static DimensionSettings load(JavaPlugin plugin) {
        FileConfiguration config = plugin.getConfig();
        String apiUrl = trim(config.getString("api-url", ""));
        String apiKey = trim(config.getString("api-key", ""));
        int timeout = Math.max(1, config.getInt("timeout-seconds", 5));

        Map<String, Long> prices = new LinkedHashMap<>();
        prices.put(NETHER, clampPrice(config.getLong("prices.nether", 9999L)));
        prices.put(END, clampPrice(config.getLong("prices.end", 9999L)));

        Map<String, Integer> durations = new LinkedHashMap<>();
        durations.put(NETHER, clampDuration(config.getInt("durations.nether-seconds", 1800)));
        durations.put(END, clampDuration(config.getInt("durations.end-seconds", 1800)));

        String guiTitle = trim(config.getString("gui.title", "&8Guardião das Dimensões"));
        if (guiTitle.isEmpty()) {
            guiTitle = "&8Guardião das Dimensões";
        }

        Map<String, String> messages = new LinkedHashMap<>(DEFAULT_MESSAGES);
        for (String key : DEFAULT_MESSAGES.keySet()) {
            String value = config.getString("messages." + key);
            if (value != null && !value.isEmpty()) {
                messages.put(key, value);
            }
        }

        Map<String, Spawn> spawns = new LinkedHashMap<>();
        spawns.put(MAIN, readSpawn(config, "spawns.main", "world", 0.5, 64.0, 0.5));
        spawns.put(NETHER, readSpawn(config, "spawns.nether", "world_nether", 0.0, 64.0, 0.0));
        spawns.put(END, readSpawn(config, "spawns.end", "world_the_end", 0.0, 64.0, 0.0));

        Npc npc = new Npc(
                trim(config.getString("npc.world", "world")),
                config.getDouble("npc.x", -2.5),
                config.getDouble("npc.y", 64.0),
                config.getDouble("npc.z", 343.0),
                (float) config.getDouble("npc.yaw", 180.0),
                (float) config.getDouble("npc.pitch", 0.0),
                config.getString("npc.name", "&6&lGuardião das Dimensões"));

        return new DimensionSettings(apiUrl, apiKey, timeout, prices, durations,
                guiTitle, messages, spawns, npc);
    }

    private static Spawn readSpawn(FileConfiguration config, String path, String defaultWorld,
                                   double defaultX, double defaultY, double defaultZ) {
        return new Spawn(
                trim(config.getString(path + ".world", defaultWorld)),
                config.getDouble(path + ".x", defaultX),
                config.getDouble(path + ".y", defaultY),
                config.getDouble(path + ".z", defaultZ),
                (float) config.getDouble(path + ".yaw", 0.0),
                (float) config.getDouble(path + ".pitch", 0.0));
    }

    boolean hasApi() {
        return !apiUrl.isBlank() && !apiKey.isBlank() && !PLACEHOLDER_KEY.equals(apiKey);
    }

    String normalizedApiUrl() {
        return apiUrl.endsWith("/") ? apiUrl.substring(0, apiUrl.length() - 1) : apiUrl;
    }

    long price(String dimension) {
        return prices.getOrDefault(dimension, 9999L);
    }

    int durationSeconds(String dimension) {
        return durations.getOrDefault(dimension, 1800);
    }

    Spawn spawn(String dimension) {
        return spawns.getOrDefault(dimension,
                new Spawn("", 0.0, 64.0, 0.0, 0.0f, 0.0f));
    }

    String message(String key) {
        return messages.getOrDefault(key, DEFAULT_MESSAGES.getOrDefault(key, key));
    }

    String dimensionName(String dimension) {
        if (NETHER.equals(dimension)) {
            return message("nether_name");
        }
        if (END.equals(dimension)) {
            return message("end_name");
        }
        return message("main_name");
    }

    String formatMessage(String key, String... placeholders) {
        return replace(message(key), placeholders);
    }

    static String replace(String template, String... placeholders) {
        String out = template == null ? "" : template;
        for (int i = 0; i + 1 < placeholders.length; i += 2) {
            out = out.replace(placeholders[i], placeholders[i + 1]);
        }
        return out;
    }

    static String formatDuration(int seconds) {
        if (seconds <= 0) {
            return "0 segundos";
        }
        if (seconds % 60 == 0) {
            int minutes = seconds / 60;
            return minutes + (minutes == 1 ? " minuto" : " minutos");
        }
        int minutes = seconds / 60;
        int rest = seconds % 60;
        StringBuilder out = new StringBuilder();
        if (minutes > 0) {
            out.append(minutes).append(minutes == 1 ? " minuto" : " minutos");
            if (rest > 0) {
                out.append(' ');
            }
        }
        if (rest > 0) {
            out.append(rest).append(rest == 1 ? " segundo" : " segundos");
        }
        return out.toString();
    }

    static String formatTime(long totalSeconds) {
        long seconds = Math.max(0, totalSeconds);
        long minutes = seconds / 60;
        long rest = seconds % 60;
        return String.format("%02d:%02d", minutes, rest);
    }

    /** Applies one API answer over the local fallback. Unknown or invalid values keep local defaults. */
    DimensionSettings withApi(ApiConfigPayload payload) {
        if (payload == null) {
            return this;
        }
        Map<String, Long> updatedPrices = new LinkedHashMap<>(prices);
        if (payload.prices != null) {
            for (String dim : new String[] {NETHER, END}) {
                Long value = payload.prices.get(dim);
                if (value != null && value >= 0 && value <= 1_000_000_000L) {
                    updatedPrices.put(dim, value);
                }
            }
        }

        Map<String, Integer> updatedDurations = new LinkedHashMap<>(durations);
        if (payload.durations != null) {
            for (String dim : new String[] {NETHER, END}) {
                Integer value = payload.durations.get(dim);
                if (value != null && value >= 1 && value <= 86_400) {
                    updatedDurations.put(dim, value);
                }
            }
        }

        String updatedTitle = payload.guiTitle != null && !payload.guiTitle.isBlank()
                ? payload.guiTitle
                : guiTitle;

        Map<String, String> updatedMessages = new LinkedHashMap<>(messages);
        if (payload.messages != null) {
            payload.messages.forEach((key, value) -> {
                if (key != null && value != null && !value.isEmpty()) {
                    updatedMessages.put(key, value);
                }
            });
        }

        Map<String, Spawn> updatedSpawns = new LinkedHashMap<>(spawns);
        if (payload.spawns != null) {
            for (String dim : new String[] {MAIN, NETHER, END}) {
                ApiSpawnPayload remote = payload.spawns.get(dim);
                if (remote != null) {
                    Spawn candidate = remote.toSpawn();
                    if (candidate.configured()) {
                        updatedSpawns.put(dim, candidate);
                    }
                }
            }
        }

        return new DimensionSettings(apiUrl, apiKey, timeoutSeconds, updatedPrices,
                updatedDurations, updatedTitle, updatedMessages, updatedSpawns, npc);
    }

    DimensionSettings withNpc(Npc updatedNpc) {
        return new DimensionSettings(apiUrl, apiKey, timeoutSeconds, prices, durations,
                guiTitle, messages, spawns, updatedNpc);
    }

    DimensionSettings withSpawn(String dimension, Spawn spawn) {
        Map<String, Spawn> updated = new LinkedHashMap<>(spawns);
        updated.put(dimension, spawn);
        return new DimensionSettings(apiUrl, apiKey, timeoutSeconds, prices, durations,
                guiTitle, messages, updated, npc);
    }

    private static long clampPrice(long value) {
        return Math.max(0L, Math.min(1_000_000_000L, value));
    }

    private static int clampDuration(int value) {
        return Math.max(1, Math.min(86_400, value));
    }

    private static String trim(String value) {
        return value == null ? "" : value.trim();
    }
}
