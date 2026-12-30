package dev.giomartins.minecraft.nascerdosol;

import de.maxhenkel.voicechat.api.BukkitVoicechatService;
import de.maxhenkel.voicechat.api.Group;
import de.maxhenkel.voicechat.api.VoicechatApi;
import de.maxhenkel.voicechat.api.VoicechatConnection;
import de.maxhenkel.voicechat.api.VoicechatPlugin;
import de.maxhenkel.voicechat.api.VoicechatServerApi;
import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.bukkit.Bukkit;
import org.bukkit.entity.Player;
import org.bukkit.plugin.Plugin;
import org.bukkit.plugin.java.JavaPlugin;

/**
 * Reads from Simple Voice Chat what the Voice Mobile tab shows.
 *
 * <p>This is the only class that touches the voice plugin API, and it is only
 * instantiated when that plugin is present — see {@link VoiceSource}.
 *
 * <p>## Where each value comes from
 *
 * <p>{@code available} is the API answering. {@code dvc} is the
 * {@code voicechat-discord} plugin being installed (the DVC, the Discord
 * bridge). {@code session} is the DVC having a bot serving this player: the DVC
 * keeps the bot list in {@code Core.bots}, and each bot knows the player it
 * serves. That is read by REFLECTION on purpose — the DVC is not a build
 * dependency, and a direct import would stop this plugin from loading if the DVC
 * disappeared from the server.
 *
 * <p>{@code groups} and {@code members} come from the official Simple Voice Chat
 * API: {@code getGroups()} and, for each online player, their connection.
 * Scanning connections is the ONLY source of truth about who is in each group —
 * there is no {@code getPlayers(group)} in the API, and {@code /dvc group list}
 * only prints text, with no structured data.
 *
 * <p>## What NEVER leaves here
 *
 * <p>The password. {@link Group} only exposes {@link Group#hasPassword()}; the
 * password text is private to the voice chat. The menu asks the player and sends
 * the command — the voice plugin itself compares the password. The DVC does that
 * with reflection on a private field and breaks on every update; not worth
 * repeating.
 *
 * <p>## Threading
 *
 * <p>Everything here assumes the main thread: it walks online players and Bukkit
 * is not thread-safe. The callers are the enable sequence and the menu request,
 * both on the main thread.
 */
public final class VoiceGroups implements VoiceSource, VoicechatPlugin {

    /** The voice plugin, used to register this one as its plugin. */
    static final String VOICECHAT = "voicechat";
    /** The Discord bridge. Optional: without it the menu warns. */
    static final String DVC = "voicechat-discord";

    /** DVC class and field holding the bot list. */
    private static final String DVC_CORE = "dev.amsam0.voicechatdiscord.Core";
    private static final String DVC_BOTS_FIELD = "bots";
    /**
     * DVC class and field mapping group UUID to the friendly integer id its
     * {@code /dvc group join} command accepts. Public static in the DVC; read by
     * reflection for the same reason as the bot list.
     */
    private static final String DVC_GROUP_MANAGER = "dev.amsam0.voicechatdiscord.GroupManager";
    private static final String DVC_FRIENDLY_IDS_FIELD = "groupFriendlyIds";

    /**
     * Bot accessors, cached once they are found. They are NOT marked "resolved"
     * when absent: the bot list is empty until the first session starts, and
     * giving up after an empty list would report "no session" forever. The class
     * lookup itself is cached by the JVM, so retrying is cheap.
     */
    private static volatile Method dvcPlayerOf;
    private static volatile Method dvcUuidOf;

    private final JavaPlugin plugin;

    /** Filled in by the voice chat API's {@code initialize}. */
    private volatile VoicechatServerApi api;

    public VoiceGroups(JavaPlugin plugin) {
        this.plugin = plugin;
    }

    /**
     * Registers this plugin with the voice chat API.
     *
     * <p>It has to happen in NDSWorldManagement's {@code onEnable}, BEFORE the voice
     * plugin reads its registry in its own {@code onEnable}: whoever registers
     * later is never initialised. Since the DVC's {@code plugin.yml} declares
     * {@code depend: [voicechat]} and ours declares nothing, Bukkit's
     * {@code load: STARTUP} order is not guaranteed — so registration happens
     * early and a failure is logged, never fatal.
     */
    @Override
    public void register() {
        try {
            Plugin voicechat = Bukkit.getPluginManager().getPlugin(VOICECHAT);
            if (voicechat == null) {
                plugin.getLogger().info("Simple Voice Chat absent: the voice tab will say so.");
                return;
            }
            BukkitVoicechatService service = Bukkit.getServicesManager()
                    .load(BukkitVoicechatService.class);
            if (service == null) {
                plugin.getLogger().warning(
                        "Simple Voice Chat present, but its API service is not registered.");
                return;
            }
            service.registerPlugin(this);
            plugin.getLogger().info("Registered with the Simple Voice Chat API.");
            // On a cold start voicechat has not enabled yet and will call
            // initialize() when it scans the registry. After /plugman reload
            // it is already running and will never call initialize() for us.
            if (voicechat.isEnabled()) {
                serverApi();
            }
        } catch (Throwable t) {
            // Throwable, not Exception: a voice chat jar from another version may
            // be missing a class and raise NoClassDefFoundError. The voting menu
            // must not die because of the voice tab.
            plugin.getLogger().warning("Failed to register with Simple Voice Chat: " + t);
        }
    }

    /** The API calls this when the voice plugin comes up. */
    @Override
    public void initialize(VoicechatApi api) {
        if (api instanceof VoicechatServerApi server) {
            this.api = server;
        }
    }

    /**
     * The server API of a voicechat that is already running.
     *
     * <p>Simple Voice Chat calls {@link #initialize(VoicechatApi)} only while
     * its own {@code onEnable} scans the registry. A {@code /plugman reload
     * NDSWorldManagement} registers us after that scan, so the callback never fires
     * and every snapshot would report {@code available=false} ("Voice
     * indisponível" even on a healthy server). The server API is a singleton in
     * the implementation; reading it by reflection is the same compatibility
     * boundary used for the DVC below — voicechat is optional and never a build
     * dependency.
     */
    private static VoicechatServerApi recoverServerApi() {
        try {
            Class<?> impl = Class.forName(
                    "de.maxhenkel.voicechat.plugins.impl.VoicechatServerApiImpl");
            Object instance = impl.getMethod("instance").invoke(null);
            if (instance instanceof VoicechatServerApi server) {
                return server;
            }
        } catch (Throwable ignored) {
            // Different voicechat version or API not ready: on a cold start
            // initialize() still arrives normally.
        }
        return null;
    }

    /** Returns the initialized API, recovering it after a plugin reload if needed. */
    private VoicechatServerApi serverApi() {
        VoicechatServerApi current = api;
        if (current != null) {
            return current;
        }
        Plugin voicechat = Bukkit.getPluginManager().getPlugin(VOICECHAT);
        if (voicechat == null || !voicechat.isEnabled()) {
            return null;
        }
        VoicechatServerApi recovered = recoverServerApi();
        if (recovered != null) {
            api = recovered;
            plugin.getLogger().info(
                    "Simple Voice Chat was already running; recovered its API after reload.");
        }
        return recovered;
    }

    @Override
    public String getPluginId() {
        return "nascerdosol";
    }

    @Override
    public Dto.Voice snapshot(Player player) {
        VoicechatServerApi server = serverApi();
        boolean dvc = dvcInstalled();
        if (server == null) {
            return new Dto.Voice(false, dvc, false, false, false, null, List.of());
        }
        VoicechatConnection connection = server.getConnectionOf(player.getUniqueId());
        return new Dto.Voice(
                true,
                dvc,
                dvcSession(player.getUniqueId()),
                // The player's OWN client: the mod is in it and it handshook with
                // the voice server. `connection == null` is "this player has not
                // spoken to the voice server at all", which is not the same as
                // "the mod is absent" — but from the menu's point of view both
                // mean there is no audio yet, and offering the bridge is the
                // honest move.
                connection != null && connection.isInstalled(),
                connection != null && connection.isConnected(),
                groupOf(server, player),
                groups(server));
    }

    /**
     * The server's groups with their members.
     *
     * <p>Members are collected by walking ONLINE players once and asking each
     * connection which group it is in — the only path the API offers, and one
     * pass instead of one pass per group. An offline player has no connection and
     * does not appear: a group is a voice channel right now, and whoever left is
     * not talking.
     */
    private List<Dto.VoiceGroup> groups(VoicechatServerApi server) {
        Map<UUID, List<Dto.VoiceMember>> membersByGroup = new HashMap<>();
        for (Player online : Bukkit.getOnlinePlayers()) {
            VoicechatConnection connection = server.getConnectionOf(online.getUniqueId());
            if (connection == null || connection.getGroup() == null) {
                continue;
            }
            UUID groupId = connection.getGroup().getId();
            if (groupId == null) {
                continue;
            }
            membersByGroup
                    .computeIfAbsent(groupId, key -> new ArrayList<>(4))
                    .add(new Dto.VoiceMember(online.getName(), online.getUniqueId().toString()));
        }

        List<Dto.VoiceGroup> out = new ArrayList<>();
        Map<UUID, Integer> dvcIds = dvcInstalled() ? dvcFriendlyIds() : Map.of();
        for (Group group : server.getGroups()) {
            if (group == null || group.isHidden()) {
                // A hidden group is one the player must not see: the API marks it
                // that way on purpose, and listing it would defeat the creator's
                // choice.
                continue;
            }
            List<Dto.VoiceMember> members = membersByGroup.get(group.getId());
            out.add(new Dto.VoiceGroup(
                    group.getId().toString(),
                    group.getName(),
                    typeName(group.getType()),
                    group.hasPassword(),
                    dvcIds.getOrDefault(group.getId(), 0),
                    members == null ? List.of() : members));
        }
        return out;
    }

    /**
     * Group UUID to DVC friendly id, as the DVC keeps it in
     * {@code GroupManager.groupFriendlyIds}. Empty when the DVC is absent or
     * changed shape: the join then reports that the group has no DVC id instead
     * of dispatching a command that cannot work.
     */
    private static Map<UUID, Integer> dvcFriendlyIds() {
        try {
            Object raw = Class.forName(DVC_GROUP_MANAGER)
                    .getField(DVC_FRIENDLY_IDS_FIELD)
                    .get(null);
            if (!(raw instanceof Map<?, ?> entries)) {
                return Map.of();
            }
            Map<UUID, Integer> out = new HashMap<>();
            for (Map.Entry<?, ?> entry : entries.entrySet()) {
                if (entry.getKey() instanceof UUID id && entry.getValue() instanceof Number n) {
                    out.put(id, n.intValue());
                }
            }
            return out;
        } catch (Throwable absentOrChanged) {
            return Map.of();
        }
    }

    /**
     * The type name as the API exposes it.
     *
     * <p>{@code Group.Type} is NOT an enum: it is an interface with three
     * anonymous instances ({@code NORMAL}, {@code OPEN}, {@code ISOLATED}), so
     * there is no {@code name()}. Identity comparison is the only way, and a new
     * type in a future version falls back to {@code toString} instead of becoming
     * empty.
     */
    static String typeName(Group.Type type) {
        if (type == null) {
            return "";
        }
        if (type == Group.Type.NORMAL) {
            return "NORMAL";
        }
        if (type == Group.Type.OPEN) {
            return "OPEN";
        }
        if (type == Group.Type.ISOLATED) {
            return "ISOLATED";
        }
        return type.toString();
    }

    /** The player's current group, or {@code null} if none. */
    private static String groupOf(VoicechatServerApi server, Player player) {
        VoicechatConnection connection = server.getConnectionOf(player.getUniqueId());
        if (connection == null || connection.getGroup() == null) {
            return null;
        }
        UUID id = connection.getGroup().getId();
        return id == null ? null : id.toString();
    }

    /**
     * Is the DVC installed? The plugin only, not the session.
     *
     * <p>Without it a vanilla player has no audio at all and {@code /dvc} does not
     * exist — the menu needs to know so it never promises "start voice".
     */
    static boolean dvcInstalled() {
        return Bukkit.getPluginManager().getPlugin(DVC) != null;
    }

    /**
     * Does the DVC have a bot serving this player RIGHT NOW?
     *
     * <p>The DVC keeps the list in {@code Core.bots} (public) and each bot has
     * {@code player()} returning the player it serves. Reflection and not import
     * because the DVC is not a build dependency: an import would stop this plugin
     * from loading on a server without it.
     *
     * <p>The reflective methods are resolved once and cached; the lookup only
     * fails again if the DVC is reloaded with a different class loader.
     *
     * <p>Any failure becomes {@code false}. An honest "I do not know" draws
     * "Iniciar"; the DVC answers "You have already started a voice chat!" if the
     * player clicks again — its message, not a lie from here.
     */
    static boolean dvcSession(UUID player) {
        try {
            Object bots = botsOrNull();
            if (!(bots instanceof Iterable<?> list)) {
                return false;
            }
            for (Object bot : list) {
                if (bot == null) {
                    continue;
                }
                if (servesPlayer(bot, player)) {
                    return true;
                }
            }
        } catch (Throwable t) {
            // DVC absent, different version, or changed API: no news means "no
            // session". Logging here would fill the console on every menu open —
            // the DVC's own message on click already says what to do.
        }
        return false;
    }

    /** The DVC bot list, or {@code null} when the DVC is absent or changed shape. */
    private static Object botsOrNull() {
        try {
            return Class.forName(DVC_CORE).getField(DVC_BOTS_FIELD).get(null);
        } catch (Throwable absent) {
            return null;
        }
    }

    /**
     * {@code true} when that DVC bot serves this player.
     *
     * <p>The accessors are read from the bot the first time and cached: the DVC
     * is not a build dependency, so they cannot be referenced statically.
     */
    private static boolean servesPlayer(Object bot, UUID player) {
        try {
            Method playerOf = dvcPlayerOf;
            if (playerOf == null) {
                playerOf = bot.getClass().getMethod("player");
                dvcPlayerOf = playerOf;
            }
            Object served = playerOf.invoke(bot);
            if (served == null) {
                return false;
            }
            Method uuidOf = dvcUuidOf;
            if (uuidOf == null) {
                uuidOf = served.getClass().getMethod("getUuid");
                dvcUuidOf = uuidOf;
            }
            return player.equals(uuidOf.invoke(served));
        } catch (Throwable incompatible) {
            // One bot type this plugin does not understand: skip it, keep
            // checking the rest.
            return false;
        }
    }
}
