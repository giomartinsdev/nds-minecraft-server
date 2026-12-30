package dev.giomartins.minecraft.nascerdosol;

import org.bukkit.plugin.java.JavaPlugin;

/** Statistics and play-time module. Registers {@link StatsPort} for the UI and feeds. */
public final class NdsStatsPlugin extends JavaPlugin {

    private PlaytimeClock playtime;
    private StatsCache cache;

    @Override
    public void onEnable() {
        ApiClient api = NdsRuntime.api();
        PluginSettings settings = NdsRuntime.settings();
        playtime = new PlaytimeClock(this,
                NdsRuntime.legacyDataFolder().resolve("playtime.json"));
        getServer().getPluginManager().registerEvents(playtime, this);
        playtime.seedOnline();
        cache = new StatsCache(playtime);
        NdsServices.register(StatsPort.class, cache);
        if (settings.statsSweepMinutes() > 0 && api != null) {
            new StatsSweep(this, api, settings.statsSweepMinutes() * 60L * 20L,
                    NdsRuntime.serverRoot(), playtime).start();
        }
        getLogger().info("NDSStats ready");
    }

    @Override
    public void onDisable() {
        if (playtime != null) {
            playtime.persist();
        }
        if (cache != null) {
            NdsServices.unregister(StatsPort.class, cache);
        }
        getServer().getScheduler().cancelTasks(this);
    }
}
