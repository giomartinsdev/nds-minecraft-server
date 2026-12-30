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
 * @param craudeEnabled whether {@code /nds ai} exists at all
 * @param craudeCost NDSCoins charged per question (refunded when the API call fails)
 * @param craudeCooldownSeconds per-player cooldown between questions
 * @param contractsNpc villager that opens the daily contracts screen
 * @param guildsNpc villager that opens the guilds screen
 * @param professionsNpc villager that opens the professions screen
 * @param petsNpc villager that opens the pets screen
 * @param petExamples static FMM pet props displayed beside the pets villager
 * @param changelogBoardEnabled whether the world changelog board (TextDisplay) exists
 * @param changelogBoardWorld world of the changelog board
 * @param changelogBoardX changelog board X
 * @param changelogBoardY changelog board Y
 * @param changelogBoardZ changelog board Z
 * @param changelogBoardYaw changelog board yaw
 * @param changelogBoardPitch changelog board pitch
 */
public record PluginSettings(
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
        boolean craudeEnabled,
        int craudeCost,
        int craudeCooldownSeconds,
        NpcConfig contractsNpc,
        NpcConfig guildsNpc,
        NpcConfig professionsNpc,
        NpcConfig petsNpc,
        java.util.List<PetExampleConfig> petExamples,
        boolean changelogBoardEnabled,
        String changelogBoardWorld,
        double changelogBoardX,
        double changelogBoardY,
        double changelogBoardZ,
        float changelogBoardYaw,
        float changelogBoardPitch) {

    /** Placeholder shipped in {@code config.yml}; never a real key. */
    private static final String PLACEHOLDER_KEY = "troque-me";

    /** Empty fallback used before the config plugin reads the real file. */
    public static PluginSettings loadDefaults() {
        return new PluginSettings("", "", 5, "nds", "&cO menu está indisponível agora.",
                "&cVocê não tem permissão para isso.", false,
                "&eA loja está fechada agora. Os NDSCoins estão guardados.", true,
                "&6☀ &e&lNDSCoins", 0, 1.0, 0, 16, 5, false, 2, 12,
                new NpcConfig("contracts", "contracts_npc_v1", "contracts", false, "world", 0, 64, 0, 0f, 0f, "&e&lContratos"),
                new NpcConfig("guilds", "guilds_npc_v1", "guilds", false, "world", 0, 64, 0, 0f, 0f, "&e&lGuildas"),
                new NpcConfig("professions", "professions_npc_v1", "professions", false, "world", 0, 64, 0, 0f, 0f, "&b&lProfissões"),
                new NpcConfig("pets", "pets_npc_v1", "pets", false, "world", 0, 64, 0, 0f, 0f, "&a&lPets"),
                java.util.List.of(), false, "world", -13.0, 67.0, 319.0, 0f, 0f);
    }

    public static PluginSettings load(JavaPlugin plugin) {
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
                config.getBoolean("craude.enabled", false),
                Math.max(1, config.getInt("craude.cost", 2)),
                Math.max(0, config.getInt("craude.cooldown-seconds", 12)),
                // Every NPC is off by default: a server that upgrades the jar
                // without editing config.yml must not spawn an NPC at an
                // arbitrary coordinate. The live config enables each one at a
                // chosen spot.
                NpcConfig.load(config, "contracts.npc", "contracts",
                        "contracts_npc_v1", "contracts", "&e&lContratos"),
                NpcConfig.load(config, "guilds.npc", "guilds",
                        "guilds_npc_v1", "guilds", "&e&lGuildas"),
                NpcConfig.load(config, "professions.npc", "professions",
                        "professions_npc_v1", "professions", "&b&lProfissões"),
                NpcConfig.load(config, "pets.npc", "pets",
                        "pets_npc_v1", "pets", "&a&lPets"),
                PetExampleConfig.load(config, "pets.examples"),
                // The notice board starts disabled: starting the jar without editing
                // config does not create an entity at an arbitrary point in the world.
                // The real config enables it and fixes the chosen position.
                config.getBoolean("changelog.board.enabled", false),
                trim(config.getString("changelog.board.world", "world")),
                config.getDouble("changelog.board.x", -13.0),
                config.getDouble("changelog.board.y", 67.0),
                config.getDouble("changelog.board.z", 319.0),
                (float) config.getDouble("changelog.board.yaw", 0.0),
                (float) config.getDouble("changelog.board.pitch", 0.0));
    }

    /**
     * {@code false} when the operator forgot to configure the API.
     *
     * <p>Checked once at boot so a missing key produces one clear log line
     * instead of one failed request per click.
     */
    public boolean hasApi() {
        return !apiUrl.isBlank() && !apiKey.isBlank() && !PLACEHOLDER_KEY.equals(apiKey);
    }

    /**
     * Returns a copy with explicit central-domain overrides applied. Rows
     * absent from the map keep the values loaded from {@code config.yml}, so a
     * server that never edited {@code /ndsa} keeps its existing configuration.
     */
    public PluginSettings withDomainOverrides(java.util.Map<String, String> overrides) {
        java.util.Map<String, String> o = overrides == null ? java.util.Map.of() : overrides;
        return new PluginSettings(
                apiUrl,
                apiKey,
                timeoutSeconds,
                rootScreen,
                errorMessage,
                permissionMessage,
                boolOverride(o, "shop.enabled", shopEnabled),
                shopClosedMessage,
                sidebarEnabled,
                sidebarTitle,
                statsSweepMinutes,
                clamp(doubleOverride(o, "balance.iron_golem_spawn_chance",
                        ironGolemSpawnChance, 0.0, 1.0)),
                intOverride(o, "balance.iron_golem_limit", ironGolemLimit, 0, 1000),
                intOverride(o, "balance.iron_golem_radius", ironGolemRadius, 1, 128),
                intOverride(o, "anti_kick.minutes", antiKickMinutes, 0, 1440),
                boolOverride(o, "craude.enabled", craudeEnabled),
                intOverride(o, "craude.cost", craudeCost, 0, 1_000_000),
                intOverride(o, "craude.cooldown_seconds", craudeCooldownSeconds, 0, 3600),
                contractsNpc,
                guildsNpc,
                professionsNpc,
                petsNpc,
                petExamples,
                changelogBoardEnabled,
                changelogBoardWorld,
                changelogBoardX,
                changelogBoardY,
                changelogBoardZ,
                changelogBoardYaw,
                changelogBoardPitch);
    }

    private static boolean boolOverride(java.util.Map<String, String> o, String key,
            boolean fallback) {
        String raw = o.get(key);
        if (raw == null) {
            return fallback;
        }
        return switch (raw.trim().toLowerCase(java.util.Locale.ROOT)) {
            case "true" -> true;
            case "false" -> false;
            default -> fallback;
        };
    }

    private static int intOverride(java.util.Map<String, String> o, String key,
            int fallback, int min, int max) {
        String raw = o.get(key);
        if (raw != null) {
            try {
                return Math.max(min, Math.min(max, Integer.parseInt(raw.trim())));
            } catch (NumberFormatException ignored) {
                // Hand-edited invalid row: keep the local config value.
            }
        }
        return Math.max(min, Math.min(max, fallback));
    }

    private static double doubleOverride(java.util.Map<String, String> o, String key,
            double fallback, double min, double max) {
        String raw = o.get(key);
        if (raw != null) {
            try {
                double value = Double.parseDouble(raw.trim());
                if (Double.isFinite(value)) {
                    return Math.max(min, Math.min(max, value));
                }
            } catch (NumberFormatException ignored) {
                // Hand-edited invalid row: keep the local config value.
            }
        }
        return Math.max(min, Math.min(max, fallback));
    }

    /** Every screen-opening villager, configured or not. */
    public java.util.List<NpcConfig> npcs() {
        return java.util.List.of(contractsNpc, guildsNpc, professionsNpc, petsNpc);
    }

    /** The URL without a trailing slash, so paths concatenate predictably. */
    public String normalizedApiUrl() {
        return apiUrl.endsWith("/") ? apiUrl.substring(0, apiUrl.length() - 1) : apiUrl;
    }

    private static String trim(String value) {
        return value == null ? "" : value.trim();
    }

    /** Keeps a fraction inside [0, 1]; a config typo cannot double spawning. */
    private static double clamp(double value) {
        return Math.max(0.0, Math.min(1.0, value));
    }

}
