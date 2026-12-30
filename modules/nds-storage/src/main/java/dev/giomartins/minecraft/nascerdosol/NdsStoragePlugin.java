package dev.giomartins.minecraft.nascerdosol;

import org.bukkit.plugin.java.JavaPlugin;

/** Native storage chest, selling shelf and backpack, exposed through {@link StoragePort}. */
public final class NdsStoragePlugin extends JavaPlugin {

    private ChestService chest;
    private Backpack backpack;

    @Override
    public void onEnable() {
        ApiClient api = NdsRuntime.api();
        IconCache icons = new IconCache(this, api);
        icons.start();
        // The journal path predates the split: keep reading plugins/NascerDoSol.
        chest = new ChestService(this, api,
                NdsRuntime.legacyDataFolder().resolve("pending_storage"), icons);
        getServer().getPluginManager().registerEvents(chest, this);
        NdsServices.register(StoragePort.class, chest);
        backpack = new Backpack(this, chest);
        backpack.register();
        getLogger().info("NDSStorage ready");
    }

    @Override
    public void onDisable() {
        if (chest != null) {
            chest.flushAll();
            NdsServices.unregister(StoragePort.class, chest);
        }
        getServer().getScheduler().cancelTasks(this);
    }
}
