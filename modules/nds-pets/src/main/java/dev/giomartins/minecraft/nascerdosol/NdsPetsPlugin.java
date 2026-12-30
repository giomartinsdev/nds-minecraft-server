package dev.giomartins.minecraft.nascerdosol;

import org.bukkit.plugin.java.JavaPlugin;

/** FreeMinecraftModels pet bridge module, exposed through {@link PetsPort}. */
public final class NdsPetsPlugin extends JavaPlugin {

    private PetsBridge bridge;

    @Override
    public void onEnable() {
        bridge = new PetsBridge(this);
        NdsServices.register(PetsPort.class, bridge);
        getLogger().info("NDSPets ready (FMM available=" + bridge.available() + ")");
    }

    @Override
    public void onDisable() {
        if (bridge != null) {
            NdsServices.unregister(PetsPort.class, bridge);
        }
        getServer().getScheduler().cancelTasks(this);
    }
}
