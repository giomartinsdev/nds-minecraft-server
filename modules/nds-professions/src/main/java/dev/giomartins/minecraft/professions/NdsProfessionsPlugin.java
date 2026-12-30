package dev.giomartins.minecraft.professions;

import java.nio.file.Path;
import java.sql.SQLException;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.logging.Level;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;
import org.bukkit.Bukkit;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Player;
import org.bukkit.plugin.ServicePriority;
import org.bukkit.plugin.java.JavaPlugin;
import org.bukkit.scheduler.BukkitTask;

/**
 * NDSProfessions — the profession system of Nascer do Sol.
 *
 * <p>This jar OWNS the world side: it listens to the game, adds XP, levels up,
 * unlocks abilities and stores the result. It draws nothing. The menu is the
 * {@code NDSUI} plugin, which asks the menu API for the screen and carries
 * this plugin's portrait in the request — the same route the profile statistics
 * take.
 *
 * <p>Why the split: a menu is data (slot, name, lore) that the server owner edits
 * without a restart; a profession is a RULE that has to be compiled. Putting both
 * in one jar would tie an ability to the chest UI.
 *
 * <h2>The layers</h2>
 *
 * <ul>
 *   <li>{@link Professions} — XP, level, cache, persistence. The only place that
 *       decides what a material is worth.</li>
 *   <li>{@link XpTable} — the owner's table: what each activity pays, per
 *       profession, with the admin's override applied.</li>
 *   <li>{@link AbilityEngine} — what a level DOES in the world: the vein mine,
 *       the tree-chop, the quicker fishing, the extra wool.</li>
 *   <li>{@link ProfessionService} — the wire surface, registered in Bukkit's
 *       {@code ServicesManager} so {@code NDSUI} finds it with no
 *       dependency between the jars beyond an optional one.</li>
 * </ul>
 *
 * <p>The service returns plain {@code Map}/{@code List} — the wire format, not a
 * shared class — so a version skew between the two jars drops a field instead of
 * throwing {@code NoSuchMethodError}.
 */
public final class NdsProfessionsPlugin extends JavaPlugin {

    /**
     * Highest level any profession can reach.
     *
     * <p>The owner's table ends at 30, where one million accumulated XP buys the
     * last level. The trail's last node is 25, before the top of the curve. Raising the
     * ceiling here is not enough on its own: {@link PlayerData#XP_TO_NEXT} has
     * one entry per level and must grow with it.
     */
    public static final int MAX_LEVEL = 30;

    private ProfessionBackend store;
    private Professions professions;
    private ProfActions actions;
    private AbilityEngine engine;
    private ThirdAbilityEngine third;
    /** The actionbar line shown every {@link #progressStep()} percent of a level. */
    private static final String DEFAULT_PROGRESS =
            "§b✦ §f%profession% §8• §7Nível §f%level% §8• "
            + "§f%xp%§8/§f%required% §8• §7faltam §f%missing% §8(§e%percent%%§8)";

    private volatile int saveSeconds;
    private String levelUpTemplate;
    private volatile boolean progressEnabled;
    private volatile int progressStep;
    private volatile String progressTemplate;
    private BukkitTask flushTask;

    /** Explicit overrides from the central domain endpoint; empty = local only. */
    private volatile Map<String, String> domainOverrides = Map.of();
    private DomainConfigClient domainClient;
    private final AtomicBoolean domainSyncing = new AtomicBoolean();

    @Override
    public void onEnable() {
        saveDefaultConfig();
        this.levelUpTemplate = getConfig().getString("messages.level-up",
                "§6§lPARABÉNS! §eSua profissão %profession% chegou ao nível %level%!");
        this.domainClient = buildDomainClient();
        loadProgressSettings();

        this.store = openStore();
        if (store == null) {
            // A server without professions still has a working menu, a market and
            // a chest. Refusing to enable would remove all of that because of one
            // feature, which is the wrong trade.
            getServer().getPluginManager().disablePlugin(this);
            return;
        }

        this.professions = new Professions(this, store);
        // A hot reload swaps the plugin instance while players are already
        // online; their join events will not fire again. Warm the cache from
        // disk so the menu and the ability checks do not see them as having
        // no profession until a relog.
        for (Player online : Bukkit.getOnlinePlayers()) {
            professions.preload(online.getUniqueId(), online.getName());
        }
        this.actions = new ProfActions(this, professions);
        // The interface, not the class: the menu plugin resolves by type and never
        // sees a concrete class of this jar.
        getServer().getServicesManager().register(ProfessionService.class, professions,
                this, ServicePriority.Normal);

        // XP and the abilities share one listener list but not one class: the
        // first decides how fast you climb, the second what the rung gives you.
        this.engine = new AbilityEngine(this, professions);
        this.third = new ThirdAbilityEngine(this, professions,
                new ThirdAbilityItems(this), store);
        PlacedBlocks placed = new PlacedBlocks();
        BrewOwners brews = new BrewOwners();
        getServer().getPluginManager().registerEvents(
                new XpListener(this, professions, placed, brews), this);
        getServer().getPluginManager().registerEvents(engine, this);
        getServer().getPluginManager().registerEvents(third, this);
        getServer().getPluginManager().registerEvents(placed, this);
        getServer().getPluginManager().registerEvents(brews, this);
        // Both caches hold one timestamp per block; the sweep is O(n) once a
        // minute and keeps memory flat on a long uptime.
        Bukkit.getScheduler().runTaskTimer(this, () -> {
            placed.sweep();
            brews.sweep();
        }, 20L * 60, 20L * 60);

        // The "you have no trade" nudge. A player who never chose earns XP from
        // nothing, and nothing in the world says so — the progress bar simply
        // never moves. One message a minute after the join catches them before
        // they decide professions are broken.
        Bukkit.getScheduler().runTaskTimer(this, professions::nudgeUnchosen,
                20L * 90, 20L * 60);

        // The flush is not a "save interval" with a loss window on logout: quit,
        // disable and `/ndsa profissao recarregar` all write immediately. This
        // timer only bounds what a hard crash can cost.
        startFlushTimer();
        startDomainSync();

        getLogger().info("NDSProfessions ready: " + Catalog.mains().size()
                + " professions, " + Catalog.TRAIL_LEVELS.length + " trail nodes each, max level "
                + MAX_LEVEL + "; service exposed as ProfessionService");
    }

    @Override
    public void onDisable() {
        // Bukkit does not cancel a plugin's scheduled tasks on disable. This jar
        // keeps its persistence on its own executor (shutdown below), but any
        // Bukkit task must not survive a `/plugman reload` running old code.
        // Cancel first so nothing scheduled can touch the store while it closes.
        getServer().getScheduler().cancelTasks(this);
        if (third != null) {
            third.shutdown();
        }
        // Flush BEFORE the store closes: the rows still live in memory, and the
        // last flush could be up to `save-seconds` old.
        if (professions != null) {
            professions.flush();
            professions.shutdown();
            getServer().getServicesManager().unregister(ProfessionService.class, professions);
        }
        if (store != null) {
            store.close();
        }
        // Listeners are removed by the plugin manager on disable; explicit here
        // documents the reload contract and costs nothing.
        org.bukkit.event.HandlerList.unregisterAll(this);
    }

    /* ----------------------------------------------------- read surface */

    /**
     * The read surface, named for the reflection bridge in {@code NDSUI}.
     *
     * <p>Why reflection and not a shared interface type: two plugin jars live in
     * two classloaders, so the SAME {@code ProfessionService} class would be two
     * different {@code Class} objects and the typed lookup would fail. These four
     * methods return {@code Map}/{@code List} — the wire format — so the bridge
     * sees data, never a type that can drift.
     */
    public Map<String, Object> professionSnapshot(UUID uuid) {
        return professions.snapshot(uuid);
    }

    public List<Map<String, Object>> professionCatalog() {
        return professions.catalog();
    }

    public List<Map<String, Object>> professionRanking() {
        return professions.ranking();
    }

    /** The server-wide level ceiling in force (0 = off), for the admin panel. */
    public int professionCapLevel() {
        return professions.capLevel();
    }

    /**
     * The WRITE surface, for the menu and for {@code /ndsa profissao}.
     *
     * <p>It takes the player because a menu click always has one and the two
     * operations it exposes ({@code escolher}, {@code trocar}) are per-player by
     * nature. The admin operations that need no player arrive in
     * {@link #professionAdmin}, which takes the staff member only because the
     * "ver" verb defaults to the caller.
     *
     * <p>Reflection, not a type: same reason as the read methods — two jars, two
     * classloaders, one wire format of {@code Map}/{@code List}/{@code String}.
     * The return is the lines to show; this jar does not send chat.
     */
    public List<String> professionApply(Player player, String action, String ref) {
        return actions.player(player, action, ref);
    }

    /** The staff verbs: ver, trilha, ranking, definir, resetar, importar, recarregar. */
    public List<String> professionAdmin(CommandSender staff, String verb, String... args) {
        // The public method is reachable by ANY plugin through reflection, not
        // only by `/ndsa`. The menu already gates the door, but a check here is
        // what makes the permission the real boundary.
        if (!staff.hasPermission("ndsprofessions.admin")) {
            return List.of("§cEsse comando é só para admins.");
        }
        return actions.admin(staff, verb, args);
    }

    /**
     * Re-reads the progress HUD settings from {@code config.yml}. Called by
     * {@code /ndsa profissao recarregar}; the toast is a per-grant read, so the
     * values are cached instead of hitting the config on every block.
     */
    void loadProgressSettings() {
        boolean localEnabled = getConfig().getBoolean("progress.enabled", true);
        int step = getConfig().getInt("progress.step", 10);
        int localStep = Math.max(1, Math.min(100, step));
        int localSave = Math.max(30, getConfig().getInt("save-seconds", 300));

        this.progressEnabled = boolOverride(
                "professions.progress_enabled", localEnabled);
        this.progressStep = intOverride(
                "professions.progress_step", localStep, 1, 100);
        this.saveSeconds = intOverride(
                "professions.save_seconds", localSave, 30, 3600);
        String template = getConfig().getString("progress.message", DEFAULT_PROGRESS);
        this.progressTemplate = template == null || template.isBlank()
                ? DEFAULT_PROGRESS : template;
    }

    private boolean boolOverride(String key, boolean local) {
        String raw = domainOverrides.get(key);
        if (raw == null) {
            return local;
        }
        return switch (raw.trim().toLowerCase(java.util.Locale.ROOT)) {
            case "true" -> true;
            case "false" -> false;
            default -> local;
        };
    }

    private int intOverride(String key, int local, int min, int max) {
        String raw = domainOverrides.get(key);
        if (raw != null) {
            try {
                return Math.max(min, Math.min(max, Integer.parseInt(raw.trim())));
            } catch (NumberFormatException ignored) {
                // Hand-edited invalid row: keep local config as fallback.
            }
        }
        return Math.max(min, Math.min(max, local));
    }

    // ------------------------------------------------------------ persistence

    /**
     * Opens the durable backend: the public API when credentials are configured,
     * otherwise the local SQLite file (offline fallback).
     *
     * <p>On the first boot after the migration the local {@code professions.db}
     * is read once and POSTed to the API import route, which writes a marker and
     * uses ON CONFLICT DO NOTHING. Later boots see the marker, skip the local
     * file entirely and load the API snapshot; the local file stays untouched on
     * disk.
     *
     * <p>When the API is configured but unreachable the plugin does NOT fall
     * back to {@code professions.db}: that file is frozen at the migration and
     * playing on it would silently diverge from Postgres. The feature disables
     * itself with a loud log instead; the rest of the server keeps working.
     */
    private ProfessionBackend openStore() {
        Path dataFolder = getDataFolder().toPath();
        String url = apiUrl();
        String key = apiKey();
        HttpBackend http = (url.isBlank() || key.isBlank())
                ? null
                : new HttpBackend(getLogger(), url, key);
        if (http == null || !http.configured()) {
            try {
                ProfessionStore local = new ProfessionStore(dataFolder);
                local.open();
                getLogger().info("NDSProfessions: API não configurada; usando professions.db local.");
                return local;
            } catch (SQLException e) {
                getLogger().log(Level.SEVERE, "cannot open professions.db; professions disabled", e);
                return null;
            }
        }

        Map<String, String> settings = http.loadSettings();
        if (settings == null) {
            getLogger().severe("API de profissões indisponível na inicialização;"
                    + " professions.db não é usado como fallback com API configurada;"
                    + " profissões desativadas.");
            return null;
        }

        if (!settings.containsKey(HttpBackend.LEGACY_MARKER)) {
            java.nio.file.Path legacyFile = dataFolder.resolve("professions.db");
            if (java.nio.file.Files.isRegularFile(legacyFile)) {
                ProfessionStore legacy = new ProfessionStore(dataFolder);
                try {
                    legacy.open();
                    List<ProfessionStore.Row> rows = legacy.allRows();
                    Map<String, String> legacySettings = new HashMap<>(legacy.settingsWithPrefix(""));
                    List<ProfessionStore.BlockRow> legacyBlocks = legacy.loadAbilityBlocks();
                    HttpBackend.ImportOutcome outcome =
                            http.importLegacy(rows, legacySettings, legacyBlocks);
                    if (outcome == null) {
                        getLogger().severe("não consegui importar professions.db para a API;"
                                + " profissões desativadas para não divergir da API.");
                        return null;
                    }
                    if (outcome.imported()) {
                        getLogger().info("NDSProfessions: importados " + outcome.players()
                                + " jogador(es), " + outcome.settings() + " configuração(ões) e "
                                + outcome.blocks() + " bloco(s) de professions.db para a API.");
                    } else {
                        getLogger().info("NDSProfessions: professions.db já foi importado"
                                + " anteriormente; usando o estado da API.");
                    }
                } catch (SQLException e) {
                    getLogger().log(Level.SEVERE, "falha ao ler professions.db para a importação;"
                            + " profissões desativadas para não divergir da API", e);
                    return null;
                } finally {
                    legacy.close();
                }
                settings = http.loadSettings();
                if (settings == null) {
                    getLogger().severe("API de profissões indisponível após a importação;"
                            + " profissões desativadas.");
                    return null;
                }
            } else {
                getLogger().info("NDSProfessions: professions.db local ausente;"
                        + " usando somente o estado da API.");
            }
        }

        Map<String, String> settingsSnapshot = settings;
        List<ProfessionStore.Row> players = http.loadPlayers();
        List<ProfessionStore.BlockRow> blocks = http.loadBlocks();
        if (players == null || blocks == null) {
            getLogger().severe("API de profissões indisponível ao carregar o estado;"
                    + " profissões desativadas.");
            return null;
        }
        ApiProfessionStore remote = new ApiProfessionStore(
                getLogger(), http, players, settingsSnapshot, blocks);
        getLogger().info("NDSProfessions persistindo pela API " + url
                + " (" + players.size() + " jogador(es), " + settingsSnapshot.size()
                + " configuração(ões), " + blocks.size() + " bloco(s)).");
        return remote;
    }

    private void startFlushTimer() {
        if (flushTask != null) {
            flushTask.cancel();
            flushTask = null;
        }
        if (professions == null) {
            return;
        }
        long ticks = Math.max(1, saveSeconds) * 20L;
        flushTask = Bukkit.getScheduler().runTaskTimerAsynchronously(
                this, professions::flush, ticks, ticks);
    }

    // ------------------------------------------------------------ domain sync

    private DomainConfigClient buildDomainClient() {
        String url = apiUrl();
        String key = apiKey();
        int timeout = Math.max(1, getConfig().getInt("timeout-seconds", 5));
        return new DomainConfigClient(url, key, timeout);
    }

    private String apiUrl() {
        return firstNonBlank(
                env("NDS_PROFESSIONS_API_URL"),
                env("NDS_DOMAIN_API_URL"),
                getConfig().getString("api-url", ""));
    }

    private String apiKey() {
        return firstNonBlank(
                env("NDS_PROFESSIONS_API_KEY"),
                env("NDS_DOMAIN_API_KEY"),
                getConfig().getString("api-key", ""));
    }

    private static String env(String name) {
        String value = System.getenv(name);
        return value == null ? "" : value.trim();
    }

    private static String firstNonBlank(String... values) {
        for (String value : values) {
            if (value != null && !value.isBlank()) {
                return value.trim();
            }
        }
        return "";
    }

    private void startDomainSync() {
        if (domainClient == null || !domainClient.configured()) {
            getLogger().info("Domínio central não configurado; usando config.yml/SQLite locais.");
            return;
        }
        Bukkit.getScheduler().runTaskAsynchronously(this, this::refreshDomainConfig);
        long ticks = Math.max(3, getConfig().getInt("sync-seconds", 30)) * 20L;
        Bukkit.getScheduler().runTaskTimerAsynchronously(
                this, this::refreshDomainConfig, ticks, ticks);
    }

    void refreshDomainConfigNow() {
        if (domainClient != null && domainClient.configured() && isEnabled()) {
            Bukkit.getScheduler().runTaskAsynchronously(this, this::refreshDomainConfig);
        }
    }

    private void refreshDomainConfig() {
        if (!isEnabled() || domainClient == null || !domainClient.configured()) {
            return;
        }
        if (!domainSyncing.compareAndSet(false, true)) {
            return;
        }
        try {
            Map<String, String> overrides = domainClient.fetchOverrides();
            Map<String, String> snapshot = Map.copyOf(overrides);
            if (!isEnabled()) {
                domainSyncing.set(false);
                return;
            }
            Bukkit.getScheduler().runTask(this, () -> {
                try {
                    applyDomainOverrides(snapshot);
                } finally {
                    domainSyncing.set(false);
                }
            });
        } catch (Exception e) {
            domainSyncing.set(false);
            if (isEnabled()) {
                getLogger().warning("não consegui ler a config de domínio da API: "
                        + e.getMessage());
            }
        }
    }

    private void applyDomainOverrides(Map<String, String> overrides) {
        if (overrides.equals(domainOverrides)) {
            return;
        }
        domainOverrides = overrides;
        if (professions != null) {
            professions.applyDomainOverrides(overrides);
        }
        loadProgressSettings();
        startFlushTimer();
        getLogger().info("Configurações de domínio atualizadas pela API ("
                + overrides.size() + " ajustes explícitos).");
    }

    /** 0 disables the line; otherwise the percentage between two messages. */
    int progressStep() {
        return progressEnabled ? progressStep : 0;
    }

    /**
     * Sends the progress line above the hotbar.
     *
     * <p>Called on the main thread, inside the XP path, only when the bucket
     * changed. Building one legacy component per ten percent is cheaper than any
     * scheduler task and keeps the line in the same tick as the block that
     * earned it — the same feel as an ability cooldown.
     */
    void deliverProgress(Player player, Catalog.Profession profession,
            int level, int xp, int required) {
        if (profession == null || player == null || required <= 0) {
            return;
        }
        int missing = Math.max(0, required - xp);
        int percent = (int) Math.min(100, (long) xp * 100 / required);
        String text = progressTemplate
                .replace("%profession%", profession.name())
                .replace("%level%", String.valueOf(level))
                .replace("%xp%", thousands(xp))
                .replace("%required%", thousands(required))
                .replace("%missing%", thousands(missing))
                .replace("%percent%", String.valueOf(percent));
        player.sendActionBar(LegacyComponentSerializer.legacySection().deserialize(text));
    }

    /** 1200 → "1.200", matching the menu's numbers. */
    private static String thousands(int value) {
        String digits = String.valueOf(Math.abs(value));
        StringBuilder out = new StringBuilder(digits.length() + digits.length() / 3);
        if (value < 0) {
            out.append('-');
        }
        for (int i = 0; i < digits.length(); i++) {
            if (i > 0 && (digits.length() - i) % 3 == 0) {
                out.append('.');
            }
            out.append(digits.charAt(i));
        }
        return out.toString();
    }

    /** The base XP of one activity, resolved by {@link Professions}. */
    int xpFor(String professionId, String activityKey) {
        return professions.xp(professionId, activityKey);
    }

    /**
     * Re-derives the attribute-based abilities of an online player.
     *
     * <p>Called by the admin verbs after a level change. Without it, the +3
     * reach would only appear on the next login — the exact moment an admin
     * testing {@code definir} would conclude the ability is broken.
     */
    void refreshAbilities(Player player) {
        if (engine != null && player != null) {
            engine.refresh(player);
        }
    }

    /**
     * The level-up line, plus the node that just unlocked.
     *
     * <p>Two lines and not one: "PARABÉNS nível 15" says a number, and the whole
     * point of the trail is that the number IS a mechanic. When the level is not a
     * trail node, only the congratulations goes out.
     */
    void deliverLevelUp(Player player, Catalog.Profession profession, int level) {
        String text = levelUpTemplate
                .replace("%profession%", profession.name())
                .replace("%level%", String.valueOf(level));
        player.sendMessage(LegacyComponentSerializer.legacySection().deserialize(text));
        for (Ability ability : profession.unlocked(level)) {
            if (ability.level() != level) {
                continue;
            }
            player.sendMessage(LegacyComponentSerializer.legacySection().deserialize(
                    "§e§lNOVA HABILIDADE §8› §f" + ability.name()));
            player.sendMessage(LegacyComponentSerializer.legacySection().deserialize(
                    "§7" + ability.description()));
        }
        player.playSound(player.getLocation(),
                org.bukkit.Sound.UI_TOAST_CHALLENGE_COMPLETE, 1f, 1f);
    }

    /** The level-up line, already formatted, as an Adventure component. */
    Component levelUpMessage(String professionName, int level) {
        String text = levelUpTemplate
                .replace("%profession%", professionName)
                .replace("%level%", String.valueOf(level));
        return LegacyComponentSerializer.legacySection().deserialize(text);
    }

    /** Where the old plugin kept its database, for {@code /ndsa profissao importar}. */
    Path legacyDatabase() {
        return getServer().getPluginsFolder().toPath()
                .resolve("AdventureProfessions")
                .resolve("adventureprofessions.db");
    }

    ProfessionBackend store() {
        return store;
    }
}
