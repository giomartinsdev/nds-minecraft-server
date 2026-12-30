package dev.giomartins.minecraft.nascerdosol;

import org.bukkit.plugin.java.JavaPlugin;

/** Action-bar notices, announcements and live notification feed. */
public final class NdsNotifyPlugin extends JavaPlugin {

    private NotificationFeed notifications;

    @Override
    public void onEnable() {
        ApiClient api = NdsRuntime.api();
        PluginSettings settings = NdsRuntime.settings();
        if (api != null) {
            new AnnouncementFeed(this, api).start();
        }
        notifications = new NotificationFeed(this, api,
                NdsServices.get(StatsPort.class));
        if (settings.hasApi() && api != null) {
            notifications.start();
        }
        NdsServices.register(NotificationPort.class, notifications);
        getLogger().info("NDSNotify ready");
    }

    @Override
    public void onDisable() {
        if (notifications != null) {
            NdsServices.unregister(NotificationPort.class, notifications);
        }
        getServer().getScheduler().cancelTasks(this);
    }
}
