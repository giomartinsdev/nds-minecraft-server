package dev.giomartins.minecraft.nascerdosol;

import org.bukkit.plugin.java.JavaPlugin;

/**
 * World-side management: voice tab, screen NPCs, changelog board, anti-kick
 * and village iron-golem control.
 */
public final class NdsWorldManagementPlugin extends JavaPlugin {

    private VoiceSource voice = VoiceSource.none();
    private ScreenNpcs screenNpcs;
    private ChangelogBoard changelogBoard;
    private AntiKick antiKick;

    @Override
    public void onEnable() {
        PluginSettings settings = NdsRuntime.settings();
        ApiClient api = NdsRuntime.api();
        voice = createVoiceSource();
        NdsServices.register(VoiceSource.class, voice);
        screenNpcs = new ScreenNpcs(this, settings);
        screenNpcs.start();
        if (settings.hasApi() && api != null) {
            changelogBoard = new ChangelogBoard(this, api, settings);
            changelogBoard.start();
        }
        antiKick = new AntiKick(this, settings.antiKickMinutes());
        antiKick.start();
        getServer().getPluginManager().registerEvents(new GolemSpawnControl(this), this);
        NdsRuntime.onReload(this::applySettings);
        getLogger().info("NDSWorldManagement ready");
    }

    private void applySettings(PluginSettings updated) {
        if (screenNpcs != null) {
            screenNpcs.settings(updated);
            screenNpcs.ensure();
        }
        if (changelogBoard != null) {
            changelogBoard.settings(updated);
        }
        if (antiKick != null) {
            antiKick.updateMinutes(updated.antiKickMinutes());
        }
    }

    private VoiceSource createVoiceSource() {
        if (!classPresent("de.maxhenkel.voicechat.api.VoicechatPlugin")) {
            getLogger().info("Simple Voice Chat not installed: the voice tab is unavailable.");
            return VoiceSource.none();
        }
        try {
            VoiceGroups groups = new VoiceGroups(this);
            groups.register();
            return groups;
        } catch (Throwable t) {
            getLogger().warning("Voice tab disabled: " + t);
            return VoiceSource.none();
        }
    }

    private static boolean classPresent(String name) {
        try {
            Class.forName(name);
            return true;
        } catch (Throwable absent) {
            return false;
        }
    }

    @Override
    public void onDisable() {
        if (antiKick != null) {
            antiKick.stop();
        }
        if (changelogBoard != null) {
            changelogBoard.stop();
        }
        NdsServices.unregister(VoiceSource.class, voice);
        getServer().getScheduler().cancelTasks(this);
    }
}
