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
 * NDSCommon — doma, selas e montarias.
 *
 * <p>## O que ele NÃO é
 *
 * <p>Não é um segundo menu. A central do admin continua sendo o {@code /ndsa}
 * da API: este plugin só registra UMA linha nela (ver o módulo Go
 * {@code ndscommon}) e lê os valores no endpoint {@code /v1/ndscommon/config}.
 * O painel grava no Postgres; o plugin aplica no próximo segundo, sem deploy e
 * sem restart.
 *
 * <p>## A ordem das fontes
 *
 * <p>1. defaults do código; 2. {@code config.yml} local (fallback quando a API
 * não está configurada ou caiu); 3. {@code server_settings} do Postgres, que
 * vence sempre. O {@code /ndscommon recarregar} refaz os três passos na hora.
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
     * Relê o config local e busca o Postgres. O retorno vem na thread principal,
     * pronto para mandar mensagem ao jogador/console.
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
     * Lê o {@code config.yml} como um mapa plano. Se o arquivo não tiver as
     * chaves de jogo, os defaults de {@link Settings} continuam valendo.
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
