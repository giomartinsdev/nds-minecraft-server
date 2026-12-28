package dev.giomartins.minecraft.ndsdimensions;

import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import java.util.function.Consumer;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.Sound;
import org.bukkit.entity.Player;
import org.bukkit.plugin.java.JavaPlugin;

/**
 * NDSDimensions — execution shell for the paid Nether/The End passes.
 *
 * <p>All business rules, prices, durations, messages, spawns and session rows
 * live in the Go API/Postgres. This plugin owns only what needs Paper: the
 * immortal NPC, the chest GUI, portal interception, safe teleports, the
 * once-per-second countdown, the sidebar and admin commands.
 */
public final class NdsDimensionsPlugin extends JavaPlugin {

    private volatile DimensionSettings settings;
    private volatile ApiClient api;
    private NpcStore npcStore;
    private PendingReturns pendingReturns;
    private final Set<UUID> pendingRespawns = ConcurrentHashMap.newKeySet();

    private DimensionNpc npc;
    private DimensionMenu menu;
    private SpawnService spawns;
    private SessionSidebar sidebar;
    private SessionManager sessions;

    @Override
    public void onEnable() {
        saveDefaultConfig();
        this.npcStore = new NpcStore(this);
        this.pendingReturns = new PendingReturns(this);
        DimensionSettings local = DimensionSettings.load(this);
        local = local.withNpc(npcStore.load(local.npc()));
        this.settings = local;
        this.api = new ApiClient(local, getLogger());

        this.spawns = new SpawnService(this);
        this.sidebar = new SessionSidebar();
        this.sessions = new SessionManager(this, sidebar);
        this.menu = new DimensionMenu(this);
        this.npc = new DimensionNpc(this);

        if (!settings.hasApi()) {
            getLogger().warning("api-url/api-key not configured: using local config.yml only "
                    + "for display; purchases and session persistence need the API.");
        }

        this.npc.start();
        Bukkit.getPluginManager().registerEvents(menu, this);
        Bukkit.getPluginManager().registerEvents(new PortalGuard(this), this);
        Bukkit.getPluginManager().registerEvents(new PlayerLifecycleListener(this), this);
        this.sessions.start();

        if (getCommand("ndsdim") != null) {
            AdminCommand executor = new AdminCommand(this);
            getCommand("ndsdim").setExecutor(executor);
            getCommand("ndsdim").setTabCompleter(executor);
        }

        syncConfigThen(sessions::restoreOnline);
        getLogger().info("NDSDimensions ready");
    }

    @Override
    public void onDisable() {
        if (sessions != null) {
            sessions.handleDisable(Bukkit.isStopping());
        } else if (sidebar != null) {
            sidebar.clearOnline();
        }
        pendingRespawns.clear();
    }

    DimensionSettings settings() {
        return settings;
    }

    ApiClient api() {
        return api;
    }

    DimensionMenu menu() {
        return menu;
    }

    SpawnService spawns() {
        return spawns;
    }

    SessionManager sessions() {
        return sessions;
    }

    PendingReturns pendingReturns() {
        return pendingReturns;
    }

    Set<UUID> pendingRespawns() {
        return pendingRespawns;
    }

    void feedback(Player player, String legacy, Sound sound) {
        if (player == null || !player.isOnline() || legacy == null || legacy.isEmpty()) {
            return;
        }
        player.sendActionBar(Text.component(legacy));
        if (sound != null) {
            player.playSound(player.getLocation(), sound, 0.7f, 1f);
        }
    }

    void broadcastMessage(String legacy) {
        if (legacy == null || legacy.isEmpty()) {
            return;
        }
        if (Bukkit.isPrimaryThread()) {
            Bukkit.broadcast(Text.component(legacy));
        } else {
            Bukkit.getScheduler().runTask(this, () -> Bukkit.broadcast(Text.component(legacy)));
        }
    }

    void moveNpc(DimensionSettings.Npc npcConfig) {
        settings = settings.withNpc(npcConfig);
        npcStore.save(npcConfig);
        npc.ensure();
    }

    /** Applies one spawn point, persisting through the API when configured. */
    void setSpawn(String dimension, DimensionSettings.Spawn spawn, Consumer<String> reply) {
        if (!settings.hasApi()) {
            getConfig().set("spawns." + dimension + ".world", spawn.world());
            getConfig().set("spawns." + dimension + ".x", spawn.x());
            getConfig().set("spawns." + dimension + ".y", spawn.y());
            getConfig().set("spawns." + dimension + ".z", spawn.z());
            getConfig().set("spawns." + dimension + ".yaw", spawn.yaw());
            getConfig().set("spawns." + dimension + ".pitch", spawn.pitch());
            saveConfig();
            settings = settings.withSpawn(dimension, spawn);
            reply.accept("&aSpawn do " + dimension + " salvo no config.yml.");
            return;
        }
        ApiClient client = api;
        Bukkit.getScheduler().runTaskAsynchronously(this, () -> {
            try {
                client.setSpawn(dimension, spawn).join();
            } catch (Exception e) {
                getLogger().warning("dimensions: setspawn failed for " + dimension + ": "
                        + ApiClient.rootMessage(e));
                Bukkit.getScheduler().runTask(this,
                        () -> reply.accept("&cNão consegui salvar o spawn na API agora."));
                return;
            }
            Bukkit.getScheduler().runTask(this, () -> {
                settings = settings.withSpawn(dimension, spawn);
                reply.accept("&aSpawn do " + dimension + " salvo.");
            });
        });
    }

    /** Reloads config.yml and, when configured, re-fetches the resolved API config. */
    void reloadDimensionsConfig(Consumer<String> reply) {
        reloadConfig();
        DimensionSettings local = DimensionSettings.load(this);
        local = local.withNpc(npcStore.load(local.npc()));
        if (!local.hasApi()) {
            settings = local;
            api = new ApiClient(local, getLogger());
            npc.ensure();
            reply.accept("&aConfiguração recarregada.");
            return;
        }
        DimensionSettings base = local;
        ApiClient candidate = new ApiClient(base, getLogger());
        Bukkit.getScheduler().runTaskAsynchronously(this, () -> {
            DimensionSettings resolved;
            try {
                resolved = base.withApi(candidate.fetchConfig().join());
            } catch (Exception e) {
                getLogger().warning("dimensions: reload API config failed: "
                        + ApiClient.rootMessage(e));
                Bukkit.getScheduler().runTask(this,
                        () -> reply.accept("&cNão consegui recarregar da API agora."));
                return;
            }
            Bukkit.getScheduler().runTask(this, () -> {
                settings = resolved;
                api = candidate;
                npc.ensure();
                reply.accept("&aConfiguração recarregada.");
            });
        });
    }

    /** Runs one async config fetch and then continues on the main thread. */
    private void syncConfigThen(Runnable after) {
        if (!settings.hasApi()) {
            after.run();
            return;
        }
        ApiClient client = api;
        DimensionSettings base = settings;
        Bukkit.getScheduler().runTaskAsynchronously(this, () -> {
            DimensionSettings resolved = null;
            try {
                resolved = base.withApi(client.fetchConfig().join());
            } catch (Exception e) {
                getLogger().warning("dimensions: initial API config fetch failed: "
                        + ApiClient.rootMessage(e));
            }
            DimensionSettings finalResolved = resolved;
            Bukkit.getScheduler().runTask(this, () -> {
                if (finalResolved != null) {
                    settings = finalResolved;
                    npc.ensure();
                }
                after.run();
            });
        });
    }

    void handleJoin(Player player) {
        pendingRespawns.remove(player.getUniqueId());
        Bukkit.getScheduler().runTaskLater(this, () -> claimReturn(player), 5L);
    }

    private void claimReturn(Player player) {
        if (!player.isOnline()) {
            return;
        }
        UUID uuid = player.getUniqueId();
        if (pendingReturns.remove(uuid)) {
            if (spawns.teleportMain(player)) {
                broadcastMessage(settings.formatMessage("travel_return",
                        "%player%", player.getName()));
            }
            clearApiReturnMarker(uuid);
            return;
        }
        if (!settings.hasApi()) {
            return;
        }
        Bukkit.getScheduler().runTaskAsynchronously(this, () -> {
            boolean claimed = false;
            try {
                claimed = api.claimReturn(uuid).join();
            } catch (Exception e) {
                getLogger().warning("dimensions: return claim failed for " + player.getName()
                        + ": " + ApiClient.rootMessage(e));
            }
            boolean finalClaimed = claimed;
            Bukkit.getScheduler().runTask(this, () -> {
                if (!player.isOnline()) {
                    return;
                }
                if (finalClaimed) {
                    if (spawns.teleportMain(player)) {
                        broadcastMessage(settings.formatMessage("travel_return",
                                "%player%", player.getName()));
                    }
                } else {
                    sessions.restoreForPlayer(player);
                }
            });
        });
    }

    private void clearApiReturnMarker(UUID uuid) {
        if (!settings.hasApi()) {
            return;
        }
        Bukkit.getScheduler().runTaskAsynchronously(this, () -> {
            try {
                api.claimReturn(uuid).join();
            } catch (Exception e) {
                getLogger().warning("dimensions: clearing return marker failed for " + uuid
                        + ": " + ApiClient.rootMessage(e));
            }
        });
    }

    void handleQuit(Player player) {
        pendingRespawns.remove(player.getUniqueId());
        sessions.handleQuit(player);
    }
}
