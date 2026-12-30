package dev.giomartins.minecraft.nascerdosol;

import java.util.Map;
import java.util.concurrent.atomic.AtomicBoolean;
import org.bukkit.plugin.java.JavaPlugin;

/**
 * Infrastructure plugin: owns {@code config.yml}, the single HTTP client and
 * the central domain overrides. Every gameplay module reads
 * {@link NdsRuntime#settings()} / {@link NdsRuntime#api()} instead of carrying
 * its own credentials.
 */
public final class NdsConfigPlugin extends JavaPlugin {

    /** Last explicit overrides returned by the API; empty means local config only. */
    private volatile Map<String, String> domainOverrides = Map.of();
    private final AtomicBoolean domainSyncing = new AtomicBoolean();

    @Override
    public void onEnable() {
        seedLegacyConfig();
        saveDefaultConfig();
        PluginSettings settings = PluginSettings.load(this);
        if (!settings.hasApi()) {
            getLogger().warning("api-url/api-key not configured: every menu request will fail. "
                    + "Set them in config.yml (they must match the minecraft-api deployment).");
        }
        ApiClient api = new ApiClient(settings);
        NdsRuntime.init(this, settings, api);
        NdsRuntime.setReloadAction(this::reloadConfigAndNotify);
        startDomainSync();
        getLogger().info("NDSConfig ready; root menu = " + settings.rootScreen() + "; api = " + api);
    }

    @Override
    public void onDisable() {
        getServer().getScheduler().cancelTasks(this);
    }

    /**
     * Copies the pre-split {@code plugins/NascerDoSol/config.yml} into this
     * plugin's folder when no new config exists yet. The legacy file is left in
     * place untouched: existing servers keep their settings and the old folder
     * remains as a rollback reference.
     */
    private void seedLegacyConfig() {
        java.nio.file.Path current = getDataFolder().toPath().resolve("config.yml");
        if (java.nio.file.Files.exists(current)) {
            return;
        }
        java.nio.file.Path legacy = getDataFolder().toPath().getParent()
                .resolve("NascerDoSol").resolve("config.yml");
        if (!java.nio.file.Files.exists(legacy)) {
            return;
        }
        try {
            java.nio.file.Files.createDirectories(current.getParent());
            java.nio.file.Files.copy(legacy, current,
                    java.nio.file.StandardCopyOption.COPY_ATTRIBUTES);
            getLogger().info("Configuração legada importada de " + legacy);
        } catch (java.io.IOException e) {
            getLogger().warning("Não consegui importar a config legada " + legacy + ": " + e);
        }
    }

    /** Re-reads {@code config.yml} and pushes the new snapshot to every module. */
    private void reloadConfigAndNotify() {
        reloadConfig();
        PluginSettings updated = PluginSettings.load(this).withDomainOverrides(domainOverrides);
        NdsRuntime.setSettings(updated);
        NdsRuntime.notifyReload(updated);
    }

    private void startDomainSync() {
        PluginSettings settings = NdsRuntime.settings();
        ApiClient api = NdsRuntime.api();
        if (api == null || !settings.hasApi()) {
            return;
        }
        refreshDomainConfig();
        long ticks = Math.max(3, getConfig().getInt("domain-sync-seconds", 30)) * 20L;
        getServer().getScheduler().runTaskTimerAsynchronously(
                this, this::refreshDomainConfig, ticks, ticks);
    }

    private void refreshDomainConfig() {
        ApiClient api = NdsRuntime.api();
        PluginSettings settings = NdsRuntime.settings();
        if (!isEnabled() || api == null || settings == null || !settings.hasApi()) {
            return;
        }
        if (!domainSyncing.compareAndSet(false, true)) {
            return;
        }
        api.domainOverrides().whenComplete((overrides, error) -> {
            if (error != null) {
                domainSyncing.set(false);
                if (isEnabled()) {
                    getLogger().warning("não consegui ler a config de domínio da API: "
                            + error.getMessage());
                }
                return;
            }
            Map<String, String> snapshot = overrides == null ? Map.of() : Map.copyOf(overrides);
            if (!isEnabled()) {
                domainSyncing.set(false);
                return;
            }
            try {
                getServer().getScheduler().runTask(this, () -> {
                    try {
                        applyDomainOverrides(snapshot);
                    } finally {
                        domainSyncing.set(false);
                    }
                });
            } catch (RuntimeException e) {
                domainSyncing.set(false);
            }
        });
    }

    private void applyDomainOverrides(Map<String, String> overrides) {
        if (overrides.equals(domainOverrides)) {
            return;
        }
        domainOverrides = overrides;
        PluginSettings updated = PluginSettings.load(this).withDomainOverrides(overrides);
        NdsRuntime.setSettings(updated);
        NdsRuntime.notifyReload(updated);
        getLogger().info("Configurações de domínio atualizadas pela API ("
                + overrides.size() + " ajustes explícitos).");
    }
}
