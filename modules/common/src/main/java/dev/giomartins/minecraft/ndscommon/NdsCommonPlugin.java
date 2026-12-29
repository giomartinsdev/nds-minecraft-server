package dev.giomartins.minecraft.ndscommon;

import java.time.Instant;
import java.time.ZoneId;
import java.time.format.DateTimeFormatter;
import java.util.HashMap;
import java.util.Map;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.function.Consumer;
import org.bukkit.command.PluginCommand;
import org.bukkit.plugin.java.JavaPlugin;
import org.bukkit.scheduler.BukkitTask;

/**
 * NDSCommon — taming, saddles and mounts.
 *
 * <p>## What it is NOT
 *
 * <p>It is not a second menu. The admin hub remains the API's {@code /ndsa}:
 * this plugin only registers ONE row in it (see the Go module
 * {@code ndscommon}) and reads the values from the {@code /v1/ndscommon/config} endpoint.
 * The panel writes to Postgres; the plugin applies it on the next second, without deploy and
 * without restart.
 *
 * <p>## The order of sources
 *
 * <p>1. code defaults; 2. local {@code config.yml} (fallback when the API
 * is not configured or is down); 3. Postgres {@code server_settings}, which
 * always wins. {@code /ndscommon recarregar} reruns the three steps immediately.
 */
public final class NdsCommonPlugin extends JavaPlugin {

    private Items items;
    private SettingsClient settingsClient;
    private Mounts mounts;
    private Settings localSettings;
    private volatile Settings settings;
    private BukkitTask syncTask;
    private final AtomicBoolean syncing = new AtomicBoolean();

    private volatile long lastSyncEpochMs;
    private volatile String lastSyncError = "";

    @Override
    public void onEnable() {
        saveDefaultConfig();
        items = new Items(this);
        items.registerRecipes();

        localSettings = readLocalSettings();
        settings = localSettings;
        settingsClient = new SettingsClient(this,
                getConfig().getString("api-url", ""),
                getConfig().getString("api-key", ""),
                getConfig().getInt("timeout-seconds", 5));

        mounts = new Mounts(this, settings);
        getServer().getPluginManager().registerEvents(new MountListener(mounts), this);

        PluginCommand give = getCommand("ndsgive");
        if (give != null) {
            NdsCommonCommand executor = new NdsCommonCommand(this);
            give.setExecutor(executor);
            give.setTabCompleter(executor);
        }
        PluginCommand admin = getCommand("ndscommon");
        if (admin != null) {
            NdsCommonCommand executor = new NdsCommonCommand(this);
            admin.setExecutor(executor);
            admin.setTabCompleter(executor);
        }

        mounts.startTask();
        startSyncTask();
        if (!settingsClient.configured()) {
            getLogger().info("NDSCommon: API não configurada; usando o config.yml local.");
        }
        getLogger().info("NDSCommon ready (" + MountType.values().length
                + " montarias, " + items.ids().size() + " itens).");
    }

    @Override
    public void onDisable() {
        if (syncTask != null) {
            syncTask.cancel();
            syncTask = null;
        }
        if (mounts != null) {
            mounts.shutdown();
        }
        if (items != null) {
            items.unregisterRecipes();
        }
    }

    public Items items() {
        return items;
    }

    public Settings settings() {
        return settings;
    }

    public SettingsClient settingsClient() {
        return settingsClient;
    }

    public Mounts mounts() {
        return mounts;
    }

    public String lastSyncLabel() {
        long at = lastSyncEpochMs;
        if (at <= 0) {
            return "nunca";
        }
        return DateTimeFormatter.ofPattern("dd/MM HH:mm:ss")
                .withZone(ZoneId.systemDefault())
                .format(Instant.ofEpochMilli(at))
                + (lastSyncError.isBlank() ? "" : " (falhou)");
    }

    /**
     * Re-reads the local config and fetches Postgres. The return comes on the main thread,
     * ready to send a message to the player/console.
     */
    public void refreshSettings(Consumer<String> answer) {
        reloadConfig();
        localSettings = readLocalSettings();
        settings = localSettings.merged(remoteOverrides);
        if (mounts != null) {
            mounts.setSettings(settings);
        }
        if (!settingsClient.configured()) {
            answer.accept("&eAPI não configurada; usando o config.yml local.");
            return;
        }
        if (!syncing.compareAndSet(false, true)) {
            answer.accept("&7Uma leitura já está em andamento.");
            return;
        }
        getServer().getScheduler().runTaskAsynchronously(this, () -> {
            try {
                Map<String, String> overrides = settingsClient.fetch();
                Map<String, String> snapshot = new HashMap<>(overrides);
                getServer().getScheduler().runTask(this, () -> {
                    applyRemote(snapshot);
                    answer.accept("&aConfig atualizada: &f" + snapshot.size()
                            + "&a chaves do Postgres.");
                });
            } catch (Exception e) {
                settingsClient.markFailure(e);
                lastSyncError = String.valueOf(e.getMessage());
                getServer().getScheduler().runTask(this,
                        () -> answer.accept("&cNão consegui ler a API: &f" + e.getMessage()));
            } finally {
                syncing.set(false);
            }
        });
    }

    private Map<String, String> remoteOverrides = Map.of();

    private void startSyncTask() {
        int seconds = Math.max(3, getConfig().getInt("sync-seconds", 10));
        if (!settingsClient.configured()) {
            return;
        }
        syncTask = getServer().getScheduler().runTaskTimerAsynchronously(this, () -> {
            if (!isEnabled() || !syncing.compareAndSet(false, true)) {
                return;
            }
            try {
                Map<String, String> overrides = settingsClient.fetch();
                getServer().getScheduler().runTask(this, () -> applyRemote(overrides));
            } catch (Exception e) {
                settingsClient.markFailure(e);
                lastSyncError = String.valueOf(e.getMessage());
            } finally {
                syncing.set(false);
            }
        }, seconds * 20L, Math.max(20L, seconds * 20L));
    }

    private void applyRemote(Map<String, String> overrides) {
        if (!isEnabled()) {
            return;
        }
        remoteOverrides = Map.copyOf(overrides);
        Settings next = localSettings.merged(remoteOverrides);
        boolean changed = !next.raw("taming.cooldown-ms").equals(settings.raw("taming.cooldown-ms"))
                || !next.raw("saddle.diamond.speed").equals(settings.raw("saddle.diamond.speed"))
                || !next.raw("saddle.gold.speed").equals(settings.raw("saddle.gold.speed"));
        settings = next;
        if (mounts != null) {
            mounts.setSettings(next);
        }
        lastSyncEpochMs = System.currentTimeMillis();
        lastSyncError = "";
        if (changed) {
            getLogger().info("NDSCommon: config do Postgres aplicada ("
                    + remoteOverrides.size() + " overrides).");
        }
    }

    /**
     * Reads {@code config.yml} as a flat map. If the file does not have the game
     * keys, the {@link Settings} defaults keep applying.
     */
    private Settings readLocalSettings() {
        Map<String, String> flat = new HashMap<>();
        for (String key : getConfig().getKeys(true)) {
            if (getConfig().isConfigurationSection(key)) {
                continue;
            }
            Object value = getConfig().get(key);
            if (value != null) {
                flat.put(key, String.valueOf(value));
            }
        }
        return Settings.fromOverrides(flat);
    }
}
