package dev.giomartins.minecraft.chestsimprovements;

import dev.giomartins.minecraft.nascerdosol.ChestLockPort;
import dev.giomartins.minecraft.nascerdosol.NdsServices;

import java.util.concurrent.atomic.AtomicBoolean;

import org.bukkit.plugin.java.JavaPlugin;
import org.bukkit.scheduler.BukkitTask;

/** NDSChestsImprovements: locks of chests and containers, API-first. */
public final class ChestSimPlugin extends JavaPlugin {

    private ApiClient api;
    private StateStore store;
    private LockService lockService;
    private GuiManager guiManager;
    private BukkitTask syncTask;
    private final AtomicBoolean syncing = new AtomicBoolean(false);
    private ChestSimCommand adminCommand;

    @Override
    public void onEnable() {
        saveDefaultConfig();
        store = new StateStore();
        api = new ApiClient(this,
                getConfig().getString("api-url", ""),
                getConfig().getString("api-key", ""),
                getConfig().getInt("timeout-seconds", 5));
        lockService = new LockService(this, api, store);
        guiManager = new GuiManager(this, lockService, store, api);

        getServer().getPluginManager().registerEvents(guiManager, this);
        getServer().getPluginManager().registerEvents(
                new ProtectionListener(this, lockService, store, guiManager), this);

        adminCommand = new ChestSimCommand(this);
        NdsServices.register(ChestLockPort.class, adminCommand);
        startTasks();
        syncState();
        getLogger().info("NDSChestsImprovements ready (api=" + api.baseUrl() + ")");
    }

    private void startTasks() {
        stopTasks();
        int syncSeconds = Math.max(3, getConfig().getInt("sync-seconds", 10));
        syncTask = getServer().getScheduler().runTaskTimerAsynchronously(
                this, this::syncState, syncSeconds * 20L, syncSeconds * 20L);
    }

    private void stopTasks() {
        if (syncTask != null) {
            syncTask.cancel();
            syncTask = null;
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
            sync(() -> store.replaceFromState(state));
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
        if (adminCommand != null) {
            NdsServices.unregister(ChestLockPort.class, adminCommand);
            adminCommand = null;
        }
        stopTasks();
        getLogger().info("NDSChestsImprovements desligado.");
    }

    public ApiClient api() {
        return api;
    }

    public StateStore store() {
        return store;
    }

    public LockService lock() {
        return lockService;
    }

    public GuiManager gui() {
        return guiManager;
    }
}
