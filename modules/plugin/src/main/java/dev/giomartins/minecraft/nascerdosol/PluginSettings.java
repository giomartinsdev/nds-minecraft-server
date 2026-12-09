package dev.giomartins.minecraft.nascerdosol;

import org.bukkit.configuration.file.FileConfiguration;
import org.bukkit.plugin.java.JavaPlugin;

/**
 * Immutable copy of the plugin configuration.
 *
 * <p>Read once on enable and once per {@code reload} instead of calling
 * {@code getConfig()} on every request: a reload swaps the whole object, so a
 * half-applied configuration is impossible while a menu is being rendered.
 *
 * @param apiUrl base URL of the menu API (no trailing slash)
 * @param apiKey shared secret sent as {@code X-Api-Key}
 * @param timeoutSeconds network timeout for any API call
 * @param rootScreen screen opened by {@code /nds}
 * @param errorMessage player facing text when the API fails
 * @param permissionMessage player facing text for a 403
 * @param shopEnabled whether the shop screens respond at all
 * @param shopClosedMessage player facing text when the shop is closed
 * @param sidebarEnabled whether the coin sidebar is drawn at all
 * @param sidebarTitle heading of the coin sidebar
 * @param statsSweepMinutes how often the whole-ranking sweep runs; 0 disables it
 * @param ironGolemSpawnChance fraction of village-defense golems that may spawn
 * @param ironGolemLimit max village golems inside {@code ironGolemRadius}; 0 disables
 * @param ironGolemRadius block radius used by the golem limit
 * @param antiKickMinutes how often an idle player gets a minimal rotation nudge to
 *                        keep a keepalive/AFK check from kicking them; 0 disables it
 * @param hideArmorEnabled whether {@code /hidearmor} exists at all
 * @param craudeEnabled whether {@code /craude} exists at all
 * @param craudeUrl base URL of the AI gateway (9router), without trailing slash
 * @param craudeKey bearer key used against the AI gateway
 * @param craudeModel model id the gateway should route to
 * @param craudeMaxTokens completion cap: the answer is a few chat lines, not an essay
 * @param craudeCost NDSCoins charged per question (refunded when the gateway fails)
 * @param craudeCooldownSeconds per-player cooldown between questions
 * @param craudeTimeoutSeconds network timeout for the AI call (models are slower than the menu API)
 */
record PluginSettings(
        String apiUrl,
        String apiKey,
        int timeoutSeconds,
        String rootScreen,
        String errorMessage,
        String permissionMessage,
        boolean shopEnabled,
        String shopClosedMessage,
        boolean sidebarEnabled,
        String sidebarTitle,
        int statsSweepMinutes,
        double ironGolemSpawnChance,
        int ironGolemLimit,
        int ironGolemRadius,
        int antiKickMinutes,
        boolean hideArmorEnabled,
        boolean craudeEnabled,
        String craudeUrl,
        String craudeKey,
        String craudeModel,
        int craudeMaxTokens,
        int craudeCost,
        int craudeCooldownSeconds,
        int craudeTimeoutSeconds) {

    /** Placeholder shipped in {@code config.yml}; never a real key. */
    private static final String PLACEHOLDER_KEY = "troque-me";

    static PluginSettings load(JavaPlugin plugin) {
        FileConfiguration config = plugin.getConfig();
        return new PluginSettings(
                trim(config.getString("api-url", "")),
                trim(config.getString("api-key", "")),
                Math.max(1, config.getInt("timeout-seconds", 5)),
                config.getString("root-screen", "nds"),
                config.getString("error-message", "&cO menu está indisponível agora."),
                config.getString("permission-message", "&cVocê não tem permissão para isso."),
                // Default FALSE: the shop is the one feature that moves items and
                // money, so a config generated before this key existed must leave
                // it closed instead of silently opening it on a live server.
                config.getBoolean("shop-enabled", false),
                config.getString("shop-closed-message",
                        "&eA loja volta em breve! Os NDSCoins estão guardados."),
                // Default TRUE: the sidebar is read-only. It shows a number the
                // API already had; it moves no coin and opens no screen, so
                // there is nothing to protect a live server from.
                config.getBoolean("sidebar-enabled", true),
                config.getString("sidebar-title", "&6☀ &e&lNDSCoins"),
                // Default 0: OFF for a server that upgrades the jar without
                // touching config.yml. The sweep reads the world files and writes
                // the ranking in Postgres — harmless, but it is a new stream of
                // requests, and a silent new stream of requests on an unknown
                // server is not the plugin's call to make.
                Math.max(0, config.getInt("stats-sweep-minutes", 0)),
                // Default 1.0 / 0 / 16: a server that upgrades the jar without
                // touching config.yml keeps vanilla spawning. The dev/prod
                // config template is what actually turns the nerf on.
                clamp(config.getDouble("balance.iron-golem-spawn-chance", 1.0)),
                Math.max(0, config.getInt("balance.iron-golem-limit", 0)),
                Math.max(1, config.getInt("balance.iron-golem-radius", 16)),
                // Anti-kick default 5: the "keepalive timeout" kicks in the live
                // log happen to players standing still. Zero disables it, and a
                // server that upgrades without editing config keeps the old
                // behaviour only if the operator sets 0.
                Math.max(0, config.getInt("anti-kick.minutes", 5)),
                config.getBoolean("hidearmor.enabled", true),
                config.getBoolean("craude.enabled", false),
                trailingSlash(trim(config.getString("craude.url",
                        "https://ai.giomartins.dev"))),
                trim(config.getString("craude.api-key", "")),
                trim(config.getString("craude.model", "combo-deepseek")),
                // 600 tokens: the model used here (deepseek-v4.1-flash via the
                // Ollama combo) spends part of the budget on internal
                // reasoning before writing the answer. 180 was enough to leave
                // `content` empty. The prompt still asks for two short lines,
                // so the visible answer stays short.
                Math.max(16, config.getInt("craude.max-tokens", 600)),
                Math.max(1, config.getInt("craude.cost", 5)),
                Math.max(0, config.getInt("craude.cooldown-seconds", 12)),
                Math.max(5, config.getInt("craude.timeout-seconds", 75)));
    }

    /**
     * {@code false} when the operator forgot to configure the API.
     *
     * <p>Checked once at boot so a missing key produces one clear log line
     * instead of one failed request per click.
     */
    boolean hasApi() {
        return !apiUrl.isBlank() && !apiKey.isBlank() && !PLACEHOLDER_KEY.equals(apiKey);
    }

    /** The URL without a trailing slash, so paths concatenate predictably. */
    String normalizedApiUrl() {
        return apiUrl.endsWith("/") ? apiUrl.substring(0, apiUrl.length() - 1) : apiUrl;
    }

    private static String trim(String value) {
        return value == null ? "" : value.trim();
    }

    /** Keeps a fraction inside [0, 1]; a config typo cannot double spawning. */
    private static double clamp(double value) {
        return Math.max(0.0, Math.min(1.0, value));
    }

    /** Drops a trailing slash so paths concatenate as {@code base + "/v1/..."}. */
    private static String trailingSlash(String value) {
        return value.endsWith("/") ? value.substring(0, value.length() - 1) : value;
    }
}
