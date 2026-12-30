package dev.giomartins.minecraft.nascerdosol;

import org.bukkit.plugin.java.JavaPlugin;

/** Wallets, sidebar and the temporary deposit chest used by shop/order flows. */
public final class NdsEconomyPlugin extends JavaPlugin {

    private TempChestService tempChest;

    @Override
    public void onEnable() {
        ApiClient api = NdsRuntime.api();
        PluginSettings settings = NdsRuntime.settings();
        WalletFeed wallets = new WalletFeed(this, api);
        NotificationPort notifications = NdsServices.get(NotificationPort.class);
        if (notifications == null) {
            notifications = NotificationPort.none();
        }
        PetsPort pets = NdsServices.get(PetsPort.class);
        if (pets == null) {
            pets = PetsPort.none();
        }
        if (settings.sidebarEnabled()) {
            wallets.start();
            new Sidebar(this, wallets, notifications, pets, settings.sidebarTitle()).start();
        }
        tempChest = new TempChestService(this, api);
        getServer().getPluginManager().registerEvents(tempChest, this);
        NdsServices.register(DepositPort.class, tempChest);
        getLogger().info("NDSEconomy ready");
    }

    @Override
    public void onDisable() {
        if (tempChest != null) {
            tempChest.flushAll();
            NdsServices.unregister(DepositPort.class, tempChest);
        }
        getServer().getScheduler().cancelTasks(this);
    }
}
