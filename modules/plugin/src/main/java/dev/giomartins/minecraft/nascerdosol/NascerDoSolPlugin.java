package dev.giomartins.minecraft.nascerdosol;

import java.util.List;
import java.util.Map;
import java.util.concurrent.atomic.AtomicBoolean;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.OfflinePlayer;
import org.bukkit.command.Command;
import org.bukkit.command.CommandExecutor;
import org.bukkit.command.CommandSender;
import org.bukkit.command.PluginCommand;
import org.bukkit.entity.Player;
import org.bukkit.inventory.ItemStack;
import org.bukkit.plugin.java.JavaPlugin;
import org.jetbrains.annotations.NotNull;

/**
 * NascerDoSol — the Minecraft side of the pair.
 *
 * <p>The plugin is deliberately dumb: it asks the API for the menu, draws the
 * slots and returns the click. No poll rule lives here. In practice that means
 * changing the menu (text, item, slot, order, a new screen) is an UPDATE in
 * Postgres — not a jar rebuild or a server restart.
 *
 * <p>The only rule that lives here is PERMISSION: Paper knows who is an admin
 * ({@code nascerdosol.admin}). The plugin sends that as a boolean; the API
 * trusts it, because the key is shared with the plugin.
 *
 * <p>This class is the lifecycle shell: config, commands and wiring. The menu
 * flow lives in {@link MenuSession}, drawing in {@link Renderer}, the wire
 * contract in {@link ApiClient}/{@link Dto}, and voice isolation in
 * {@link VoiceSource}.
 *
 * <p>Threading: HTTP is asynchronous, and every result is pushed back to the main
 * thread before touching an inventory. Bukkit is not thread-safe: opening an
 * inventory off the main thread takes the server down with "Asynchronous
 * inventory access".
 */
public final class NascerDoSolPlugin extends JavaPlugin implements CommandExecutor {

    private static final String ADMIN_PERMISSION = ApiClient.ADMIN_PERMISSION;

    private volatile PluginSettings settings;
    private ApiClient api;
    /** Explicit central-domain overrides; empty means local config only. */
    private volatile Map<String, String> domainOverrides = Map.of();
    private final AtomicBoolean domainSyncing = new AtomicBoolean();
    private MenuSession session;
    private ChestService chest;
    /** Temporary deposit chest for shop/order flows (in memory, no journal). */
    private TempChestService tempChest;
    /** A nudge for players who stopped moving, so a keepalive hiccup does not kick them. */
    private AntiKick antiKick;
    /** Villagers that open menu screens in the world (contracts, guilds, professions). */
    private ScreenNpcs screenNpcs;
    /** The world notice board (TextDisplay with the latest changelog). */
    private ChangelogBoard changelogBoard;
    /** The AI bridge ({@code /craude}). */
    private Craude craude;
    /**
     * Wall-clock play time, shared by the profile and the sweep. The statistic
     * counts TICKS, so a lagging server credits fewer hours than the player was
     * actually online; this clock keeps the truth and seeds from the statistic
     * once per player.
     */
    private PlaytimeClock playtime;
    /**
     * The coin balance of everybody online, refreshed once a second. It is only
     * polling: whoever draws the sidebar reads {@link WalletFeed#balanceOf}.
     */
    private WalletFeed wallets;
    /**
     * The live notices pushed to the action bar. It runs independently of the
     * sidebar: a player who hid the scoreboard still deserves the news, and the
     * feed is the only thing that reads the per-player cursor.
     */
    private NotificationFeed notifications;
    /**
     * Voice: {@link VoiceGroups} when Simple Voice Chat is present,
     * {@link VoiceSource#none()} otherwise. The field is the INTERFACE type on
     * purpose — a concrete field would resolve voice chat classes when this class
     * loads, and a server without that plugin would lose the whole plugin too.
     */
    private VoiceSource voice = VoiceSource.none();

    /**
     * The {@code %ndsguilds_tag%} expansion registered in THIS load.
     *
     * <p>PlaceholderAPI keeps it with {@code persist=true}, so it does NOT leave
     * on its own at disable. Keeping the instance is what allows unregistering it on
     * {@code /plugman reload}: without that the old expansion (dead classloader)
     * would answer for the rest of the server's life and the new one would not enter.
     */
    private GuildTagExpansion guildTags;

    /**
     * The tag map cache. Kept because {@code /guild} autocomplete reads the
     * SAME response as TAB: a tag update appears in both at once, without a second
     * route.
     */
    private GuildTagCache guildTagCache;

    @Override
    public void onEnable() {
        saveDefaultConfig();
        this.settings = PluginSettings.load(this);

        if (!settings.hasApi()) {
            getLogger().warning("api-url/api-key not configured: every menu request will fail. "
                    + "Set them in config.yml (they must match the minecraft-api deployment).");
        }
        this.api = new ApiClient(settings);
        this.voice = createVoiceSource();
        // The play-time clock is created BEFORE the session: the profile sends
        // stats on every menu request, and the sweep reads the same accumulator.
        // `seedOnline` covers the players who logged in before this plugin was
        // enabled (they will never fire a join event for the current session).
        this.playtime = new PlaytimeClock(this,
                getDataFolder().toPath().resolve("playtime.json"));
        getServer().getPluginManager().registerEvents(playtime, this);
        playtime.seedOnline();
        this.session = new MenuSession(this, api, voice, settings, playtime);

        // The icon editor applies at runtime; the native chest needs the
        // overrides OUTSIDE a menu render, so the cache fetches and refreshes
        // on its own.
        IconCache icons = new IconCache(this, api);
        icons.start();

        // A poll ends by the clock, not by a click: the result has to reach the
        // whole server on its own. This is the only path that broadcasts without
        // somebody holding a menu open.
        new AnnouncementFeed(this, api).start();

        // The TAB tag: the only guild datum outside the {@code /nds} screens. The
        // cache fetches the whole map every minute; the placeholder answers from
        // memory. Without a configured API there is nothing to query and the expansion is not
        // even registered — the menu stays the same.
        if (settings.hasApi()) {
            GuildTagCache tagCache = new GuildTagCache(this, api);
            this.guildTagCache = tagCache;
            tagCache.start();
            if (Bukkit.getPluginManager().getPlugin("PlaceholderAPI") != null) {
                try {
                    guildTags = new GuildTagExpansion(tagCache, getPluginMeta().getVersion());
                    guildTags.register();
                } catch (RuntimeException e) {
                    guildTags = null;
                    getLogger().warning("PlaceholderAPI presente mas a expansão de guildas "
                            + "não carregou: " + e);
                }
            }
        }

        // Live notifications: the only path that brings a novelty to the screen
        // of someone playing without opening {@code /nds}. The feed runs ALWAYS (with API
        // configured), even with the sidebar off: the action bar is the UI.
        if (settings.hasApi()) {
            this.notifications = new NotificationFeed(this, api, session.stats());
            notifications.start();
        }

        // The sidebar's source: the wallet aggregate of everybody online, one
        // request a second, cached by the API. Disabled means NO request at all —
        // polling a feed nobody draws would be a request a second for nothing.
        if (settings.sidebarEnabled()) {
            this.wallets = new WalletFeed(this, api);
            wallets.start();
            new Sidebar(this, wallets, notifications, session.pets(), settings.sidebarTitle()).start();
        }

        // The stats of EVERYBODY, read from the world files and sent in one
        // batch. Asynchronous and file-based on purpose: reading an offline
        // player through Paper re-reads their JSON per material (seconds of main
        // thread). This class never touches the tick. Disabled = no file is read
        // and no request is made.
        if (settings.statsSweepMinutes() > 0) {
            new StatsSweep(this, api, settings.statsSweepMinutes() * 60L * 20L,
                    serverRoot(), playtime).start();
        }

        // The virtual chest is a REAL chest: pending saves are journalled under
        // the plugin folder and replayed on the next open or restart.
        this.chest = new ChestService(this, api, getDataFolder().toPath().resolve("pending_storage"), icons);
        this.session.chest(chest);
        // "Voltar" inside the chest/shelf goes back to the menu: the chest does not
        // own the session, so the opener is wired in as a callback.
        this.chest.backOpener(session::open);

        // Temporary deposit chest (shop orders): pure memory, returns items on
        // cancel/close and hands them to the API only on a successful confirm.
        this.tempChest = new TempChestService(this, api, session);
        this.session.tempChest(tempChest);

        // The backpack: its own craft (8 leather + 1 chest) and right-click opens the
        // virtual chest. The recipe is registered here to survive a world reset;
        // the item is tagged by PDC, never by name.
        new Backpack(this, chest).register();

        // The door villagers (contracts, guilds, professions, pets): each one only
        // appears when the real config enables it and says where. The NPC is the entry point for those
        // screens; next to the pets one there may be examples from the FMM catalog.
        this.screenNpcs = new ScreenNpcs(this, session, settings);
        screenNpcs.start();

        // The notice board: periodically reads GET /v1/changelog and draws the
        // latest entry on a fixed TextDisplay. Disabled in config = no
        // request and no entity.
        if (settings.hasApi()) {
            this.changelogBoard = new ChangelogBoard(this, api, settings);
            changelogBoard.start();
        }

        // Anti-kick: a minimal rotation nudge for whoever stopped sending
        // movement. It only touches whoever has been still for over a minute, and
        // at most once per `anti-kick.minutes`. 0 disables.
        this.antiKick = new AntiKick(this, settings.antiKickMinutes());
        antiKick.start();

        // /craude: calls the API assistant, which reads the server's real sources.
        // Charges before generating and refunds the coin if the call fails.
        this.craude = new Craude(this, api);
        startDomainSync();

        if (getCommand("nds") != null) {
            getCommand("nds").setExecutor(this);
        }
        // The admin module has its own door: /ndsa opens the panel straight
        // away, so the player menu carries nothing that belongs to staff.
        if (getCommand("ndsa") != null) {
            getCommand("ndsa").setExecutor(this);
        }
        if (getCommand("craude") != null) {
            PluginCommand craudeCommand = getCommand("craude");
            craudeCommand.setExecutor(this);
            // The question is free text: without this Bukkit suggests the list of
            // online players as the first argument.
            craudeCommand.setTabCompleter((sender, command, alias, args) -> List.of());
        }
        // Guild chat by tag: the player types, the line goes out.
        //
        // `/guild` is a generic name: if another plugin already registered it, the
        // returned command is not OURS, and replacing its executor would
        // hijack the other's feature. It only takes over when the owner is this plugin.
        PluginCommand guildCommand = getCommand("guild");
        if (guildCommand != null && guildCommand.getPlugin() == this) {
            guildCommand.setExecutor(this);
            // TAB completes with guild TAG, never with player name: the
            // first argument is the chat address, and Bukkit suggests the
            // online list by default when nobody answers. An extra argument
            // (the message) has no suggestion.
            guildCommand.setTabCompleter((sender, command, alias, args) -> {
                if (args.length != 1 || guildTagCache == null) {
                    return List.of();
                }
                return guildTagCache.completions(args[0]);
            });
        }
        Bukkit.getPluginManager().registerEvents(new MenuListener(session), this);
        Bukkit.getPluginManager().registerEvents(session.prompts(), this);
        Bukkit.getPluginManager().registerEvents(chest, this);
        Bukkit.getPluginManager().registerEvents(tempChest, this);
        // Iron golems: Paper has no spawn-rate knob (Purpur does, Paper does
        // not). The listener is the smallest portable equivalent: it only
        // reacts to VILLAGE_DEFENSE, so a golem built with a pumpkin is never
        // touched. Chance and cap come from `balance.*` in config.yml.
        Bukkit.getPluginManager().registerEvents(new GolemSpawnControl(this), this);
        getLogger().info("NascerDoSol ready; root menu = " + settings.rootScreen() + "; api = " + api);
    }

    /** The live coin snapshot, for the sidebar renderer. Null when disabled. */
    WalletFeed wallets() {
        return wallets;
    }

    /** Current settings, for modules that react to gameplay events. */
    PluginSettings settings() {
        return settings;
    }

    /**
     * The server ROOT, resolved on the MAIN thread at enable.
     *
     * <p>The sweep runs async, so {@code getWorldContainer()} — a Bukkit call —
     * is captured here once. It is the root and not {@code getWorlds().get(0)}:
     * on this server the first world is a DIMENSION
     * ({@code world/dimensions/minecraft}), and {@code usercache.json} lives in the
     * root, beside {@code world}. Guessing the layout from the first world made the
     * sweep find zero names on the first real run.
     */
    private java.nio.file.Path serverRoot() {
        return getServer().getWorldContainer().toPath();
    }

    @Override
    public void onDisable() {
        // The clock first: a shutdown is exactly when the current sessions stop
        // being counted by a ticking server, and the file must carry them.
        if (playtime != null) {
            playtime.persist();
        }
        // First the chest: an open one has unsaved moves, and after the API
        // connection dies the only safe place is the disk journal.
        if (chest != null) {
            chest.flushAll();
        }
        // Temporary chests are not persisted: return their items to the players.
        if (tempChest != null) {
            tempChest.flushAll();
        }
        // The refresh tasks die with the plugin.
        if (antiKick != null) {
            antiKick.stop();
        }
        if (changelogBoard != null) {
            changelogBoard.stop();
        }
        // Drop per-player state and close what this plugin opened. Bukkit keeps
        // inventory holders alive until garbage collection; clearing them here
        // avoids stale references during a reload.
        for (Player player : Bukkit.getOnlinePlayers()) {
            MenuHolder holder = MenuHolder.of(player.getOpenInventory().getTopInventory());
            if (holder != null) {
                player.closeInventory();
            }
            if (session != null) {
                session.forget(player.getUniqueId());
            }
        }

        // Feeds, sweep and sidebar are scheduled tasks. Paper does NOT cancel them on
        // disable — on `/plugman reload` they would keep running in the
        // old classloader, hitting the API and drawing on the sidebar with the dead
        // object. Canceling by owner covers all of them at once.
        getServer().getScheduler().cancelTasks(this);

        // `persist=true` keeps the PAPI expansion registered; on reload it
        // must leave so the new one can enter with the same identifier.
        if (guildTags != null) {
            try {
                guildTags.unregister();
            } catch (Throwable e) {
                // LinkageError too: if PlaceholderAPI went down mid-
                // session, unregistering must not break disable.
                getLogger().warning("não consegui desregistrar a expansão de guildas: " + e);
            }
            guildTags = null;
        }

        // Bukkit removes listeners and plugin services on disable, but making the
        // intention explicit here is what documents the reload contract.
        getServer().getServicesManager().unregisterAll(this);
        org.bukkit.event.HandlerList.unregisterAll(this);
    }

    /**
     * Creates the voice reader, or an empty one when the plugin is not installed.
     *
     * <p>{@code Class.forName} plus {@code catch (Throwable)} is the boundary:
     * from here on either a working {@link VoiceGroups} exists, or the field stays
     * {@link VoiceSource#none()} and the voice menu says so. No path takes the
     * plugin down.
     */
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

    /** Re-reads config.yml and applies what can be applied without a restart. */
    private void reloadSettings() {
        reloadConfig();
        this.settings = PluginSettings.load(this).withDomainOverrides(domainOverrides);
        applySettings();
        refreshDomainConfig();
    }

    private void applySettings() {
        if (session != null) {
            session.settings(settings);
        }
        if (screenNpcs != null) {
            screenNpcs.settings(settings);
            screenNpcs.ensure();
        }
        if (changelogBoard != null) {
            changelogBoard.settings(settings);
        }
        if (antiKick != null) {
            antiKick.updateMinutes(settings.antiKickMinutes());
        }
    }

    // ------------------------------------------------------------ domain sync

    private void startDomainSync() {
        if (api == null || !settings.hasApi()) {
            return;
        }
        refreshDomainConfig();
        long ticks = Math.max(3, getConfig().getInt("domain-sync-seconds", 30)) * 20L;
        getServer().getScheduler().runTaskTimerAsynchronously(
                this, this::refreshDomainConfig, ticks, ticks);
    }

    private void refreshDomainConfig() {
        if (!isEnabled() || api == null || settings == null || !settings.hasApi()) {
            return;
        }
        if (!domainSyncing.compareAndSet(false, true)) {
            return;
        }
        api.domainOverrides().whenComplete((overrides, error) -> {
            if (error != null) {
                domainSyncing.set(false);
                if (isEnabled()) {
                    getLogger().warning("não consegui ler a config de domínio da API: "
                            + error.getMessage());
                }
                return;
            }
            Map<String, String> snapshot = overrides == null ? Map.of() : Map.copyOf(overrides);
            if (!isEnabled()) {
                domainSyncing.set(false);
                return;
            }
            try {
                getServer().getScheduler().runTask(this, () -> {
                    try {
                        applyDomainOverrides(snapshot);
                    } finally {
                        domainSyncing.set(false);
                    }
                });
            } catch (RuntimeException e) {
                domainSyncing.set(false);
            }
        });
    }

    private void applyDomainOverrides(Map<String, String> overrides) {
        if (overrides.equals(domainOverrides)) {
            return;
        }
        domainOverrides = overrides;
        this.settings = PluginSettings.load(this).withDomainOverrides(overrides);
        applySettings();
        getLogger().info("Configurações de domínio atualizadas pela API ("
                + overrides.size() + " ajustes explícitos).");
    }

    /* ------------------------------------------------------------ commands */

    @Override
    public boolean onCommand(@NotNull CommandSender sender, @NotNull Command command,
                             @NotNull String label, @NotNull String[] args) {
        try {
            return run(sender, command.getName(), args);
        } catch (RuntimeException e) {
            // A command failure must never propagate into the server's command
            // dispatcher: the player (or the console) gets a message, the server
            // keeps running.
            getLogger().warning(command.getName() + " command failed: " + e);
            reply(sender, Component.text("Ocorreu um erro. Veja o log do servidor."));
            return true;
        }
    }

    /**
     * Sends a command reply: players see notices on the Action Bar (the UI
     * surface), console/RCON keeps the chat line so the reply survives.
     */
    private void reply(CommandSender sender, Component component) {
        if (sender instanceof Player player) {
            ActionBar.send(this, player, component);
        } else {
            sender.sendMessage(component);
        }
    }

    private boolean run(CommandSender sender, String commandName, String[] args) {
        // The admin door: the panel opens directly, no subcommand needed. The
        // permission check happens twice on purpose — plugin.yml hides the
        // command, and this keeps the refusal in our own voice (and covers a
        // config where the yaml gate was loosened).
        if (commandName.equals("ndsa")) {
            if (!requireAdmin(sender)) {
                return true;
            }
            return runAdmin(sender, args);
        }

        // The v2 door became the only one: native form (Bedrock) or dialog
        // (Java), reading the SAME API screen. `/ndsa` is the staff panel.

        // /craude: the API assistant. Cost and cooldown are read from config
        // on every call, so a /ndsa reload already applies them.
        if (commandName.equals("craude")) {
            if (!(sender instanceof Player player)) {
                reply(sender, Component.text("O /craude responde no chat: use dentro do jogo."));
                return true;
            }
            craude.run(player, args);
            return true;
        }

        // /guild <tag> <message>: guild chat straight from chat. The menu has the
        // same action (chest → Chat), but typing in chat is the natural path for
        // someone who is talking — and it does not hijack anyone's `!`.
        //
        // The tag is the address: the player may be in more than one guild, and the
        // API validates the association before storing. The echo comes back in the response (the
        // author sees their own line); other members receive it through the feed.
        if (commandName.equals("guild")) {
            if (!(sender instanceof Player player)) {
                reply(sender, Component.text(
                        "O chat da guilda é para jogadores: use dentro do jogo."));
                return true;
            }
            if (args.length < 2) {
                reply(sender, Component.text("Uso: /guild <tag> <mensagem>"));
                return true;
            }
            String tag = args[0];
            String text = String.join(" ", java.util.Arrays.copyOfRange(args, 1, args.length));
            api.guildSay(new Dto.Player(player.getUniqueId().toString(), player.getName()),
                            tag, text, MenuSession.isAdmin(player))
                    .whenComplete((result, error) -> Bukkit.getScheduler().runTask(this, () -> {
                        if (error != null) {
                            getLogger().warning("guild say failed: " + error);
                            if (player.isOnline()) {
                                ActionBar.send(this, player,
                                        "&cNão consegui falar com a API. Tente de novo.");
                            }
                            return;
                        }
                        // The refusal (not a member, unknown tag, empty
                        // message) comes as ok:false with the ready-made sentence.
                        if (player.isOnline()
                                && result != null
                                && result.message() != null
                                && !result.message().isEmpty()) {
                            ActionBar.send(this, player, result.message());
                        }
                    }));
            return true;
        }

        // /nds is the player door. It takes ONE argument: the two container
        // refreshes. Everything else used to fall through to "open my menu" and
        // look like it did something; a command that ignores what it was given
        // is worse than one that says no.
        if (args.length > 0) {
            String sub = args[0].toLowerCase(java.util.Locale.ROOT);
            ChestService.Kind kind = switch (sub) {
                case "refresh_chest", "refreshchest" -> ChestService.Kind.STORAGE;
                case "refresh_shelf", "refreshshelf" -> ChestService.Kind.SHELF;
                default -> null;
            };
            if (kind == null) {
                reply(sender, Component.text("Uso: /nds ou /nds refresh_chest"));
                return true;
            }
            if (!(sender instanceof Player player)) {
                reply(sender, Component.text(
                        "Só um jogador recarrega o " + kind.label + "."));
                return true;
            }
            // The way out of a stuck container without an admin: replay the
            // pending save, or say honestly that it was from an older session.
            ActionBar.send(this, player, chest.refresh(player, kind));
            return true;
        }
        if (!(sender instanceof Player player)) {
            // The command opens an inventory; the console has none.
            reply(sender, Component.text(
                    "Só um jogador abre o menu. Do console: /ndsa teste"));
            return true;
        }
        // `/nds` IS the v2 now: the old chest home is only the back target of
        // sub-screens. The portal (native on Bedrock, skinned chest on Java) is
        // the same screen the `/nds` command opens.
        session.openPortal(player, settings.rootScreen());
        return true;
    }

    /**
     * The staff door: the panel by default, plus the diagnostics that used to
     * hang off the player command. They live here because they are for
     * operators — a player never ran them, and `/nds teste` was a footgun.
     */
    private boolean runAdmin(CommandSender sender, String[] args) {
        String sub = args.length > 0 ? args[0].toLowerCase(java.util.Locale.ROOT) : "";

        if (sub.equals("recarregar")) {
            reloadSettings();
            reply(sender, Component.text("Config recarregada. Menu raiz: "
                    + settings.rootScreen()));
            return true;
        }

        if (sub.equals("stats")) {
            statsCommand(sender, args);
            return true;
        }

        if (sub.equals("teste")) {
            session.selftest(line -> reply(sender, Component.text(line)));
            return true;
        }

        // The other half of "fale com um admin": the sentence the player reads
        // when a journal replay fails is only actionable if the admin can see
        // which container is stuck and drop it.
        if (sub.equals("pendentes")) {
            pendingCommand(sender, args);
            return true;
        }

        if (sub.equals("destravar")) {
            unlockCommand(sender, args);
            return true;
        }

        // The hearts collection: the MECHANIC is NDSHearts', but the screens are the
        // API's (the jar sends the portrait on click). "Give heart" stays here,
        // because it is an admin action and NDSHearts has no command at all.
        if (sub.equals("coracoes") || sub.equals("hearts")) {
            heartsCommand(sender, args);
            return true;
        }

        if (sub.equals("pets")) {
            petsCommand(sender, args);
            return true;
        }

        if (sub.equals("codec")) {
            // Runs on the main thread through the command dispatcher, which is
            // what the codec needs: the registry Paper resolves materials
            // against only exists on a live server.
            codecCheck(line -> reply(sender, Component.text(line)));
            return true;
        }

        // The professions used to have their own `/prof` command. That command
        // no longer exists (it showed up as `ndsprofessions:prof` in
        // tab-complete); the staff verbs live here now, one door for staff.
        if (sub.equals("profissao")) {
            String verb = args.length > 1 ? args[1] : "";
            String[] rest = args.length > 2
                    ? java.util.Arrays.copyOfRange(args, 2, args.length)
                    : new String[0];
            for (String text : session.professions().admin(sender, verb, rest)) {
                reply(sender, Renderer.text(text));
            }
            return true;
        }

        if (!(sender instanceof Player player)) {
            reply(sender, Component.text(
                    "Só um jogador abre o painel. Do console: /ndsa teste"));
            return true;
        }
        // The staff hub uses the SAME surface as /nds: native form
        // on Bedrock, chest with the skin on Java. The admin screens are
        // its buttons, not a second menu in parallel.
        session.openPortal(player, Portal.ADMIN);
        return true;
    }

    /**
     * {@code /ndsa pets listar <player>} and {@code /ndsa pets soltar <player> <petID>}:
     * the pets panel opens in game, but the console/admin also needs to see and
     * release an online player's pet without clicking.
     */
    private void petsCommand(CommandSender sender, String[] args) {
        if (args.length < 3) {
            reply(sender, Component.text(
                    "Uso: /ndsa pets listar <jogador> | /ndsa pets soltar <jogador> <petID>"));
            return;
        }
        Player target = Bukkit.getPlayerExact(args[2]);
        if (target == null) {
            reply(sender, Component.text("Esse jogador precisa estar online."));
            return;
        }
        String verb = args[1].toLowerCase(java.util.Locale.ROOT);
        if (verb.equals("listar") || verb.equals("lista")) {
            for (String line : session.pets().ownedSummary(target)) {
                reply(sender, Renderer.text(line));
            }
            return;
        }
        if (verb.equals("soltar")) {
            if (args.length < 4) {
                reply(sender, Component.text("Qual pet? Use o id de /ndsa pets listar."));
                return;
            }
            for (String line : session.pets().adminRelease(target, args[3])) {
                reply(sender, Renderer.text(line));
            }
            return;
        }
        reply(sender, Component.text(
                "Uso: /ndsa pets listar <jogador> | /ndsa pets soltar <jogador> <petID>"));
    }

    /**
     * {@code /ndsa coracoes ...} — the admin side of hearts.
     *
     * <p>## Why here and not in NDSHearts
     *
     * <p>NDSHearts has NO command at all: it is the mechanism (use, collect,
     * equip, die). The player door is the {@code /nds} menu button; the admin door
     * is this verb, which lives in the same jar as {@code /ndsa} — staff already
     * have the command memorized, and there is no second path with another
     * permission to keep up to date.
     *
     * <pre>
     *   /ndsa coracoes                          — opens the admin grid (v2)
     *   /ndsa coracoes dar &lt;player&gt; &lt;kind&gt;       — gives the heart
     *   /ndsa coracoes tirar &lt;player&gt; &lt;kind&gt;     — removes one heart
     *   /ndsa coracoes tirar &lt;player&gt; tudo       — removes all
     *   /ndsa coracoes abrir &lt;player&gt;            — opens that player's grid
     *   /ndsa coracoes recarregar                — re-reads config.yml without restart
     * </pre>
     */
    private void heartsCommand(CommandSender sender, String[] args) {
        HeartsBridge hearts = session.hearts();
        if (!hearts.available()) {
            reply(sender, Component.text(
                    "O plugin NDSHearts não está instalado — não há corações neste servidor."));
            return;
        }
        String verb = args.length > 1 ? args[1].toLowerCase(java.util.Locale.ROOT) : "";
        // Catalog reload: the NDSHearts jar has no command of its own, and the
        // number/text of a heart is the thing that changes most. Without this, adjusting
        // the YAML would require taking down the server.
        if (verb.equals("recarregar") || verb.equals("reload")) {
            if (hearts.reload()) {
                reply(sender, Component.text(
                        "NDSHearts recarregado: catálogo, vida, passivos, receitas e preços."));
            } else {
                reply(sender, Component.text(
                        "O NDSHearts não respondeu ao reload. Veja o log do servidor."));
            }
            return;
        }
        // No verb: the tab, which is how to give/take without memorizing kind.
        if (verb.isEmpty()) {
            if (!(sender instanceof Player player)) {
                reply(sender, Component.text(
                        "Uso: /ndsa coracoes dar|tirar <jogador> <kind|tudo> | abrir <jogador> | recarregar"));
                return;
            }
            session.openAdminHearts(player);
            return;
        }
        if (verb.equals("dar") && args.length >= 4) {
            Player target = Bukkit.getPlayerExact(args[2]);
            if (target == null) {
                reply(sender, Component.text("Jogador online não encontrado: " + args[2]));
                return;
            }
            if (hearts.give(target, args[3])) {
                reply(sender, Component.text("Coração " + args[3] + " entregue a "
                        + target.getName() + "."));
            } else {
                reply(sender, Component.text("Coração desconhecido: " + args[3]
                        + ". Os kinds estão no config.yml do NDSHearts."));
            }
            return;
        }
        if ((verb.equals("tirar") || verb.equals("remover")) && args.length >= 4) {
            Player target = Bukkit.getPlayerExact(args[2]);
            if (target == null) {
                reply(sender, Component.text("Jogador online não encontrado: " + args[2]));
                return;
            }
            String kind = args[3].toLowerCase(java.util.Locale.ROOT);
            if (kind.equals("tudo") || kind.equals("todos") || kind.equals("all")) {
                int removed = hearts.takeAll(target);
                reply(sender, Component.text("Removidos " + Math.max(0, removed)
                        + " corações de " + target.getName() + "."));
                return;
            }
            if (hearts.take(target, kind)) {
                reply(sender, Component.text("Coração " + kind + " removido de "
                        + target.getName() + "."));
            } else {
                reply(sender, Component.text("O jogador não tem " + kind + " (ou o kind "
                        + "não existe)."));
            }
            return;
        }
        if (verb.equals("abrir") && args.length >= 3) {
            Player target = Bukkit.getPlayerExact(args[2]);
            if (target == null) {
                reply(sender, Component.text("Jogador online não encontrado: " + args[2]));
                return;
            }
            if (!(sender instanceof Player staff)) {
                reply(sender, Component.text(
                        "Só um jogador abre uma tela. Use dar|tirar do console."));
                return;
            }
            session.refreshHearts(staff, "hearts_admin:" + target.getName());
            return;
        }
        reply(sender, Component.text(
                "Uso: /ndsa coracoes [dar|tirar <jogador> <kind|tudo>] | abrir <jogador> | recarregar"));
    }

    private boolean requireAdmin(CommandSender sender) {
        if (sender.hasPermission(ADMIN_PERMISSION)) {
            return true;
        }
        reply(sender, Component.text("Sem permissão."));
        return false;
    }

    /**
     * Lists the pending snapshots (journals waiting for a replay).
     *
     * <p>The player reads "fale com um admin" when a save fails; this is what the
     * admin reads back. The filter is a substring of the name or the UUID, because
     * the admin may have either.
     */
    private void pendingCommand(CommandSender sender, String[] args) {
        String filter = args.length > 1 ? args[1].toLowerCase(java.util.Locale.ROOT) : "";
        List<String> lines = chest.pending();
        List<String> shown = lines.stream()
                .filter(line -> filter.isEmpty() || line.toLowerCase(java.util.Locale.ROOT).contains(filter))
                .toList();
        if (shown.isEmpty()) {
            reply(sender, Component.text(lines.isEmpty()
                    ? "Nenhum snapshot pendente: nenhum container está travado."
                    : "Nenhum snapshot pendente para \"" + args[1] + "\". " + lines.size()
                            + " no total; veja /ndsa pendentes."));
            return;
        }
        reply(sender, Component.text("Snapshots pendentes (" + shown.size() + "):"));
        for (String line : shown) {
            reply(sender, Component.text(" - " + line));
        }
        reply(sender, Component.text(
                "Para descartar um: /ndsa destravar <jogador> [bau|prateleira] confirmar"));
    }

    /**
     * Drops a pending snapshot and unlocks the container — with a second step.
     *
     * <p>## Why the confirmation is not a click
     *
     * <p>Discarding the journal loses the player's unsaved moves: the chest goes
     * back to its last successful save. A typo in a UUID would do that silently, so
     * the first run only SHOWS what is at risk and the same command with
     * {@code confirmar} does it.
     */
    private void unlockCommand(CommandSender sender, String[] args) {
        if (args.length < 2) {
            reply(sender, Component.text("Uso: /ndsa destravar <jogador|uuid> [bau|prateleira] confirmar"));
            return;
        }
        String target = args[1];
        boolean confirmed = false;
        ChestService.Kind kind = null;
        for (int i = 2; i < args.length; i++) {
            if (args[i].equalsIgnoreCase("confirmar")) {
                confirmed = true;
                continue;
            }
            ChestService.Kind parsed = ChestService.kindOf(args[i]);
            if (parsed == null) {
                reply(sender, Component.text("Container desconhecido: " + args[i]
                        + ". Use bau ou prateleira."));
                return;
            }
            kind = parsed;
        }
        if (kind == null) {
            kind = ChestService.Kind.STORAGE;
        }

        if (!confirmed) {
            String needle = target.toLowerCase(java.util.Locale.ROOT);
            List<String> affected = chest.pending().stream()
                    .filter(line -> line.toLowerCase(java.util.Locale.ROOT).contains(needle))
                    .toList();
            if (affected.isEmpty()) {
                // Nothing to lose: the lock may still be held in memory (its file
                // already gone), and releasing it is harmless.
                reply(sender, Component.text("Nenhum snapshot pendente para \"" + target
                        + "\". Confirme mesmo assim para liberar o bloqueio (container: "
                        + kind.label + "). Confirme com: /ndsa destravar " + target + " "
                        + kindLabel(kind) + " confirmar"));
                return;
            }
            reply(sender, Component.text("Vai DESCARTAR o " + kind.label + " pendente de \""
                    + target + "\" — as alterações não salvas daquela sessão serão perdidas:"));
            for (String line : affected) {
                reply(sender, Component.text(" - " + line));
            }
            reply(sender, Component.text("Confirme com: /ndsa destravar " + target + " "
                    + kindLabel(kind) + " confirmar"));
            return;
        }

        reply(sender, Renderer.text(chest.unlock(target, kind)));
    }

    /** kindLabel is the word an admin types for a container. */
    private static String kindLabel(ChestService.Kind kind) {
        return kind == ChestService.Kind.SHELF ? "prateleira" : "bau";
    }

    /**
     * Diagnostic: the item codec round-trip, with NBT that a material+amount
     * contract would lose.
     *
     * <p>This is the one part of the shop that cannot be tested headless: Paper's
     * {@code ItemStack.serializeAsBytes} needs a live registry, so a plain JUnit
     * run fails before it reaches our code. Running it here answers the question
     * that matters — does the payload the API stores come back as the SAME item,
     * enchantment and name included?
     */
    void codecCheck(java.util.function.Consumer<String> reply) {
        ItemStack original = new ItemStack(org.bukkit.Material.DIAMOND_SWORD, 1);
        var meta = original.getItemMeta();
        if (meta != null) {
            meta.displayName(Renderer.text("&6Espada do Alex"));
            meta.addEnchant(org.bukkit.enchantments.Enchantment.SHARPNESS, 5, true);
            original.setItemMeta(meta);
        }
        String data = ItemCodec.encode(original);
        if (data == null) {
            reply.accept("codec: encode devolveu null");
            return;
        }
        ItemStack decoded = ItemCodec.decode(data);
        if (decoded == null) {
            reply.accept("codec: decode devolveu null (payload " + data.length() + " bytes)");
            return;
        }
        int sharpness = decoded.getEnchantmentLevel(
                org.bukkit.enchantments.Enchantment.SHARPNESS);
        boolean sameType = decoded.getType() == original.getType();
        boolean sameName = ItemCodec.nameOf(decoded).equals(ItemCodec.nameOf(original));
        boolean sameAmount = decoded.getAmount() == 1;
        getLogger().info(String.format(
                "codec: payload=%dB type=%s(%s) name=%s(%s) sharpness=%d amount1=%s",
                data.length(), decoded.getType(), sameType, ItemCodec.nameOf(decoded),
                sameName, sharpness, sameAmount));
        reply.accept(sameType && sameName && sharpness == 5 && sameAmount
                ? "codec OK: tipo, nome, encantamento e 1 unidade sobreviveram."
                : "codec FALHOU: veja o log do servidor.");
    }

    /**
     * Diagnostic: dumps the player's statistics to the server log.
     *
     * <p>Accepts a name to validate an offline player. WARNING: for an OFFLINE
     * player every {@code getStatistic} re-reads the file from disk (~3.5 ms), so
     * the full scan costs seconds and blocks the main thread. In production the
     * profile belongs to an ONLINE player, where the read is in memory (cheap).
     * This command exists for diagnosis, not for running with players online.
     */
    private void statsCommand(CommandSender sender, String[] args) {
        OfflinePlayer target;
        if (args.length > 1) {
            target = Bukkit.getOfflinePlayer(args[1]);
            if (!target.hasPlayedBefore() && !target.isOnline()) {
                reply(sender, Component.text("Jogador desconhecido: " + args[1]));
                return;
            }
            if (!target.isOnline()) {
                getLogger().warning("/ndsa stats " + args[1]
                        + ": offline player, the read will block the main thread for some seconds.");
            }
        } else if (sender instanceof Player player) {
            target = player;
        } else {
            reply(sender, Component.text(
                    "Do console, informe o nome: /ndsa stats <jogador>"));
            return;
        }

        long started = System.nanoTime();
        Dto.Stats stats = session.readStats(target);
        long millis = (System.nanoTime() - started) / 1_000_000;
        getLogger().info(String.format(
                "stats %s (%dms, online=%s): time=%ds mobs=%d mined=%d used=%d deaths=%d pvp=%d dist=%dcm top_mob=%s(%d) top_block=%s(%d)",
                target.getName(), millis, target.isOnline(), stats.playSeconds(),
                stats.mobsKilled(), stats.blocksMined(), stats.itemsUsed(), stats.deaths(),
                stats.playersKilled(), stats.distanceCm(),
                stats.topMob(), stats.topMobCount(), stats.topBlock(), stats.topBlockCount()));
        // The ranking lists are contract too: without them in the log, an empty
        // menu in production does not say whether the problem is an old jar or a
        // ranking that arrived empty from Paper.
        getLogger().info(String.format(
                "stats %s rankings: mobs=%d %s | blocks=%d %s | items=%d %s",
                target.getName(), size(stats.mobs()), summarize(stats.mobs()),
                size(stats.blocks()), summarize(stats.blocks()),
                size(stats.items()), summarize(stats.items())));
        reply(sender, Component.text("Estatísticas de " + target.getName()
                + " no log do servidor (" + millis + "ms)."));
    }

    private static int size(List<Dto.StatLine> lines) {
        return lines == null ? 0 : lines.size();
    }

    /**
     * The first three rows of a ranking, for the log.
     *
     * <p>Cutting at three is deliberate: the log is for checking ORDER and
     * format, not for dumping 50 names. An empty list becomes "(vazio)", which is
     * information — not a missing line.
     *
     * <p>The icon comes along ({@code name=count:ICON}): if it never reached the
     * API, the list would show a barrier everywhere and the log alone would not
     * say why.
     */
    private static String summarize(List<Dto.StatLine> lines) {
        if (lines == null || lines.isEmpty()) {
            return "(vazio)";
        }
        StringBuilder out = new StringBuilder();
        for (int i = 0; i < Math.min(3, lines.size()); i++) {
            if (i > 0) {
                out.append(", ");
            }
            Dto.StatLine line = lines.get(i);
            out.append(line.name()).append('=').append(line.count())
                    .append(':').append(line.icon() == null ? "-" : line.icon());
        }
        return out.toString();
    }
}
