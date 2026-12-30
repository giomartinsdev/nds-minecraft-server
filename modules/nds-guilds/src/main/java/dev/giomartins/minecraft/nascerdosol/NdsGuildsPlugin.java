package dev.giomartins.minecraft.nascerdosol;

import java.util.List;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.entity.Player;
import org.bukkit.plugin.java.JavaPlugin;

/** Guild tag cache, PlaceholderAPI expansion and guild chat capability. */
public final class NdsGuildsPlugin extends JavaPlugin {

    private GuildTagCache cache;
    private GuildTagExpansion expansion;
    private GuildPort port;

    @Override
    public void onEnable() {
        ApiClient api = NdsRuntime.api();
        PluginSettings settings = NdsRuntime.settings();
        cache = new GuildTagCache(this, api);
        if (settings.hasApi() && api != null) {
            cache.start();
            if (Bukkit.getPluginManager().getPlugin("PlaceholderAPI") != null) {
                try {
                    expansion = new GuildTagExpansion(cache, getPluginMeta().getVersion());
                    expansion.register();
                } catch (RuntimeException e) {
                    expansion = null;
                    getLogger().warning("PlaceholderAPI presente mas a expansão de guildas "
                            + "não carregou: " + e);
                }
            }
        }
        port = new GuildPort() {
            @Override
            public List<String> completions(String prefix) {
                return cache.completions(prefix);
            }

            @Override
            public void say(Player player, String tag, String text) {
                api.guildSay(Players.dtoOf(player), tag, text, Players.isAdmin(player))
                        .whenComplete((result, error) -> Bukkit.getScheduler()
                                .runTask(NdsGuildsPlugin.this, () -> {
                                    if (error != null) {
                                        getLogger().warning("guild say failed: " + error);
                                        if (player.isOnline()) {
                                            ActionBar.send(NdsGuildsPlugin.this, player,
                                                    "&cNão consegui falar com a API. Tente de novo.");
                                        }
                                        return;
                                    }
                                    if (player.isOnline() && result != null
                                            && result.message() != null
                                            && !result.message().isEmpty()) {
                                        ActionBar.send(NdsGuildsPlugin.this, player,
                                                result.message());
                                    }
                                }));
            }
        };
        NdsServices.register(GuildPort.class, port);
        getLogger().info("NDSGuilds ready");
    }

    @Override
    public void onDisable() {
        if (port != null) {
            NdsServices.unregister(GuildPort.class, port);
        }
        if (expansion != null) {
            try {
                expansion.unregister();
            } catch (Throwable e) {
                getLogger().warning("não consegui desregistrar a expansão de guildas: " + e);
            }
            expansion = null;
        }
        getServer().getScheduler().cancelTasks(this);
    }
}
