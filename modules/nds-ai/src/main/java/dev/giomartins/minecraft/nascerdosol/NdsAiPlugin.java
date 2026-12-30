package dev.giomartins.minecraft.nascerdosol;

import org.bukkit.plugin.java.JavaPlugin;

/** Server-aware assistant reached through {@code /nds ai}, exposed as {@link AiPort}. */
public final class NdsAiPlugin extends JavaPlugin {

    private Craude craude;

    @Override
    public void onEnable() {
        craude = new Craude(this, NdsRuntime.api());
        NdsServices.register(AiPort.class, craude);
        getLogger().info("NDSAI ready (enabled=" + craude.enabled() + ")");
    }

    @Override
    public void onDisable() {
        if (craude != null) {
            NdsServices.unregister(AiPort.class, craude);
        }
        getServer().getScheduler().cancelTasks(this);
    }
}
