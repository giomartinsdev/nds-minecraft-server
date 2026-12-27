package dev.giomartins.minecraft.chestsimprovements;

import java.util.concurrent.atomic.AtomicBoolean;

import org.bukkit.plugin.java.JavaPlugin;
import org.bukkit.scheduler.BukkitTask;

/** NDSChestsImprovements: locks, upgraded chests and pipes, API-first. */
public final class ChestSimPlugin extends JavaPlugin {

    private ApiClient api;
    private StateStore store;
    private ItemCatalog itemCatalog;
    private LockService lockService;
    private GuiManager guiManager;
    private PipeEngine pipeEngine;
    private VisualRenderer visualRenderer;
    private BukkitTask syncTask;
    private BukkitTask pipeTask;
    private BukkitTask visualTask;
    private final AtomicBoolean syncing = new AtomicBoolean(false);
    private volatile boolean pipeEnabled = true;

    @Override
    public void onEnable() {
        saveDefaultConfig();
        store = new StateStore();
        itemCatalog = new ItemCatalog(this);
        api = new ApiClient(this,
                getConfig().getString("api-url", ""),
                getConfig().getString("api-key", ""),
                getConfig().getInt("timeout-seconds", 5));
        lockService = new LockService(this, api, store, itemCatalog);
        guiManager = new GuiManager(this, lockService, store, itemCatalog, api);
        pipeEngine = new PipeEngine(this, api, store, lockService);
        visualRenderer = new VisualRenderer(this, store);

        itemCatalog.registerRecipes();
        getServer().getPluginManager().registerEvents(visualRenderer, this);
        getServer().getPluginManager().registerEvents(guiManager, this);
        getServer().getPluginManager().registerEvents(
                new ProtectionListener(this, lockService, store, itemCatalog, guiManager), this);

        ChestSimCommand command = new ChestSimCommand(this);
        if (getCommand("ndschestsim") != null) {
            getCommand("ndschestsim").setExecutor(command);
            getCommand("ndschestsim").setTabCompleter(command);
        }
        startTasks();
        syncState();
        getLogger().info("NDSChestsImprovements ready (api=" + api.baseUrl() + ")");
    }

    private void startTasks() {
        stopTasks();
        int syncSeconds = Math.max(3, getConfig().getInt("sync-seconds", 10));
        syncTask = getServer().getScheduler().runTaskTimerAsynchronously(
                this, this::syncState, syncSeconds * 20L, syncSeconds * 20L);
        pipeEnabled = getConfig().getBoolean("pipes-enabled", true);
        int pipeTicks = Math.max(5, getConfig().getInt("pipe-interval-ticks", 20));
        if (pipeEnabled) {
            pipeTask = getServer().getScheduler().runTaskTimer(this, pipeEngine::tick, pipeTicks, pipeTicks);
        }
        visualTask = getServer().getScheduler().runTaskTimer(this, visualRenderer::reconcile, 20L, 20L);
    }

    private void stopTasks() {
        if (syncTask != null) {
            syncTask.cancel();
            syncTask = null;
        }
        if (pipeTask != null) {
            pipeTask.cancel();
            pipeTask = null;
        }
        if (visualTask != null) {
            visualTask.cancel();
            visualTask = null;
        }
    }

    public void reloadPlugin() {
        reloadConfig();
        startTasks();
        syncState();
    }

    public void syncState() {
        if (!api.configured()) {
            return;
        }
        if (!syncing.compareAndSet(false, true)) {
            return;
        }
        api.get("/v1/chestsim/state").whenComplete((state, err) -> {
            syncing.set(false);
            if (err != null) {
                store.markFailure();
                api.logFailure("sync state", err);
                return;
            }
            sync(() -> {
                store.replaceFromState(state);
                visualRenderer.requestReconcile();
            });
        });
    }

    public void sync(Runnable runnable) {
        if (!isEnabled()) {
            return;
        }
        if (getServer().isPrimaryThread()) {
            runnable.run();
        } else {
            getServer().getScheduler().runTask(this, runnable);
        }
    }

    @Override
    public void onDisable() {
        stopTasks();
        getLogger().info("NDSChestsImprovements desligado.");
    }

    public ApiClient api() {
        return api;
    }

    public StateStore store() {
        return store;
    }

    public ItemCatalog items() {
        return itemCatalog;
    }

    public LockService lock() {
        return lockService;
    }

    public GuiManager gui() {
        return guiManager;
    }

    public VisualRenderer visuals() {
        return visualRenderer;
    }
}
