package dev.giomartins.minecraft.nascerdosol;

import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.UUID;
import java.util.concurrent.CompletionException;
import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer;
import org.bukkit.Bukkit;
import org.bukkit.block.banner.Pattern;
import org.bukkit.block.banner.PatternType;
import org.bukkit.entity.Player;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.PlayerInventory;
import org.bukkit.inventory.meta.BannerMeta;
import org.bukkit.plugin.Plugin;

/**
 * The menu lifecycle: request a render, draw it, send clicks and apply results.
 *
 * <p>Separated from {@link NdsUiPlugin} so the plugin class stays a thin
 * lifecycle shell (config, commands, wiring) and every menu rule lives in one
 * place with one definition of "safe": no throwable from the API, from the
 * database or from a malformed payload may reach the server.
 *
 * <p>Threading: every method here runs on the main thread. HTTP callbacks
 * complete on the HttpClient thread, so each one is re-scheduled with
 * {@code runTask} before touching an inventory — asynchronous inventory access
 * takes the server down.
 */
public final class MenuSession implements SessionBridge {

    private final Plugin plugin;
    private final ApiClient api;
    private final VoiceSource voice;
    private final PromptListener prompts;
    private final StatsPort stats;
    /**
     * The professions portrait, read from the NDSProfessions jar when it is
     * installed. Null-safe: without that jar the professions screens say the
     * catalog is unavailable instead of failing.
     */
    private final ProfessionsBridge professions;
    /**
     * The hearts collection, served by the NDSHearts jar when it exists.
     * Null-safe for the same reason as the professions bridge: without the jar, the button
     * says "unavailable" instead of breaking the menu.
     */
    private final HeartsBridge hearts;
    /** The pets bridge: FreeMinecraftModels portrait and `pets ...` verbs. */
    private final PetsPort pets;
    private final Pending pending = new Pending();
    /** Native chest: null keeps the old menu behaviour (nothing native opens). */
    private StoragePort chest;
    /** Temporary deposit chest (orders/shop): in-memory, no persistence. */
    private DepositPort tempChest;

    private volatile PluginSettings settings;

    MenuSession(Plugin plugin, ApiClient api, VoiceSource voice, PluginSettings settings,
            StatsPort stats) {
        this.plugin = plugin;
        this.api = api;
        this.voice = voice;
        this.settings = settings;
        this.stats = stats == null ? new StatsPort.None() : stats;
        this.professions = new ProfessionsBridge(plugin);
        this.hearts = new HeartsBridge(plugin);
        PetsPort resolvedPets = NdsServices.get(PetsPort.class);
        this.pets = resolvedPets == null ? PetsPort.none() : resolvedPets;
        this.prompts = new PromptListener(this);
    }

    /**
     * The shared stats cache. The live feed reads the same portrait the menu
     * does: one scan per player per TTL, and the mission progress on the action
     * bar can never disagree with the mission screen.
     */
    public StatsPort stats() {
        return stats;
    }

    /**
     * Reports a join and lets the API credit the one-time welcome bonus.
     *
     * <p>The API is the gate, not the plugin: two replicas can see the same
     * join and only one credits. The message is sent only when THIS call paid,
     * so a replayed join does not tell the player they received 100 again.
     */
    void join(Player player) {
        api.joined(dtoOf(player)).whenComplete((answer, error) -> {
            if (error != null) {
                plugin.getLogger().warning("Bônus de boas-vindas não confirmado para "
                        + player.getName() + ": " + error.getMessage());
                return;
            }
            if (answer == null || !answer.granted()) {
                return;
            }
            Bukkit.getScheduler().runTask(plugin, () -> {
                if (!player.isOnline()) {
                    return;
                }
                ActionBar.send(plugin, player, Renderer.text("&6&l+&e" + answer.amount()
                        + " NDSCoins&6 de boas-vindas! &7Seu saldo: &f"
                        + answer.balance() + " NDSC&7."));
            });
        });
    }

    /** The plugin, for scheduling and logging. */
    Plugin plugin() {
        return plugin;
    }

    PromptListener prompts() {
        return prompts;
    }

    /** The professions bridge, for the staff door in the plugin class. */
    ProfessionsBridge professions() {
        return professions;
    }

    /** The hearts bridge: collection screen and the /ndsa give verb. */
    HeartsBridge hearts() {
        return hearts;
    }

    /** The pets bridge: FMM portrait and `pets ...` verbs. */
    public PetsPort pets() {
        return pets;
    }

    /** Wires the native chest. Called once on enable, before any menu opens. */
    public void chest(StoragePort chest) {
        this.chest = chest;
    }

    /** Wires the temporary deposit chest. Called once on enable. */
    public void tempChest(DepositPort tempChest) {
        this.tempChest = tempChest;
    }

    /** Applies reloaded settings to new requests. In-flight requests use the old ones. */
    public void settings(PluginSettings settings) {
        this.settings = settings;
    }

    PluginSettings settings() {
        return settings;
    }

    /* ---------------------------------------------------------- opening */

    /**
     * Requests and opens a menu for the player.
     *
     * <p>The virtual chest is a REAL chest, so it is not drawn from the render —
     * but it is still ASKED of the API first. The API is the only side that knows
     * whether the module is on (the admin panel's switchboard), and opening the
     * chest without asking was why "desligar o baú" changed nothing: the click
     * went straight to a native container and the toggle was never read.
     *
     * <p>The one case that skips the API is an API FAILURE. A native chest does
     * not need the API to BE opened, only to know whether its module is off; an
     * outage must not lock a player out of the chest, so it falls back to the old
     * rule and opens.
     */
    @Override
    public void open(Player player, String screen) {
        // Hearts screens are drawn from the PORTRAIT that the jar
        // sends, and the catalog (30 hearts with lore) does not fit in a GET. Opening,
        // then, is a "re-render" click: the body carries the whole portrait,
        // like any click that opens a screen.
        if (isHeartsScreen(screen)) {
            refreshHearts(player, screen);
            return;
        }
        if (isPetsScreen(screen)) {
            refreshPets(player, screen);
            return;
        }
        // The professions portrait (catalog + ranking) does not fit in the GET URL:
        // the ingress/Cloudflare cuts it with 414. The NPC door opens the hub through the
        // same click path used after choosing a profession, with the
        // portrait in the body.
        if ("professions".equals(screen)) {
            refresh(player, screen, "profession.refresh");
            return;
        }
        if (shopBlocked(screen)) {
            ActionBar.send(plugin, player, Renderer.text(settings.shopClosedMessage()));
            return;
        }
        long token = pending.begin(player.getUniqueId());
        api.screen(screen, dtoOf(player), isAdmin(player), statsIfNeeded(player, screen),
                        voiceIfNeeded(player, screen), professionsIfNeeded(player, screen),
                        null, petsIfNeeded(player, screen))
                .whenComplete((render, error) -> Bukkit.getScheduler().runTask(plugin, () -> {
                    if (!player.isOnline() || !pending.isLatest(player.getUniqueId(), token)) {
                        return;
                    }
                    if (error != null) {
                        if (chest != null && isNativeChest(screen)) {
                            chest.open(player, nativeKind(screen));
                            return;
                        }
                        fail(player, error);
                        return;
                    }
                    draw(player, render);
                }));
    }

    /**
     * Requests and opens a v2 menu: a native Bedrock form or a Paper dialog,
     * never the 54-slot chest.
     *
     * <p>The data is the same {@code GET /v1/screens/{id}} the chest uses. The
     * {@code token} is the navigation guard, exactly like {@link #open}: a late
     * answer from a menu the player already left must not pop a form.
     */
    void openPortal(Player player, String screen) {
        if (Portal.isAdminPortal(screen) && !isAdmin(player)) {
            ActionBar.send(plugin, player, Renderer.text(settings.permissionMessage()));
            return;
        }
        long token = pending.begin(player.getUniqueId());
        api.screen(screen, dtoOf(player), isAdmin(player), null, null,
                        professionsIfNeeded(player, screen), null,
                        petsIfNeeded(player, screen))
                .whenComplete((render, error) -> Bukkit.getScheduler().runTask(plugin, () -> {
                    if (!player.isOnline() || !pending.isLatest(player.getUniqueId(), token)) {
                        return;
                    }
                    if (error != null) {
                        fail(player, error);
                        return;
                    }
                    openPortalRender(player, render);
                }));
    }

    /**
     * Draws a portal render on the player's surface.
     *
     * <p>Remembering the screen puts a chat prompt answer (from inside the v2)
     * back on the right screen, like {@link #draw} does for the chest.
     */
    private void openPortalRender(Player player, Dto.Render render) {
        if (render == null || render.screen() == null) {
            ActionBar.send(plugin, player, Renderer.text(settings.errorMessage()));
            return;
        }
        // Java has the resource pack: the portal itself is the skinned chest,
        // the same "navigation rectangle" as every other screen — cards in a
        // grid, not a modal with text buttons. Bedrock keeps the native form.
        if (!PortalSurfaces.isBedrock(player)) {
            drawChest(player, render);
            return;
        }
        pending.rememberScreen(player.getUniqueId(), render.screen());
        PortalSurface surface = PortalSurfaces.forBedrock(plugin);
        if (surface == null) {
            drawChest(player, render);
            return;
        }
        surface.open(player, render, key -> Bukkit.getScheduler().runTask(plugin,
                () -> clickPortal(player, render, key)));
    }

    /**
     * Sends a portal button click through the SAME pipeline as a chest click.
     *
     * <p>The payload is the full one on purpose: a v2 button can open any screen
     * (profile, ranks, professions, voice), and the API renders the next screen
     * inside this click. Sending stats/voice/professions here costs one read on
     * a click that happens once, and saves the "opened a screen with no data"
     * class of bug.
     */
    private void clickPortal(Player player, Dto.Render render, String key) {
        if (key == null || key.isBlank()) {
            return;
        }
        Dto.Item item = Portal.itemByKey(render, key);
        Dto.ClickRequest body = new Dto.ClickRequest(
                render.screen(),
                item == null ? 0 : item.slot(),
                key,
                isAdmin(player),
                null,
                null,
                dtoOf(player),
                stats.get(player),
                voice.snapshot(player),
                professions.clickPayload(player, render.screen(), true),
                hearts.payload(player, render.screen()),
                petsClickPayload(player, render.screen()),
                heldItem(player),
                materialsClickPayload(render.screen()),
                null);
        handleClick(player, body);
    }

    /**
     * Opens the admin "Corações" tab (choose player, give/take).
     *
     * <p>It is an NDSHearts screen, opened by the {@code /ndsa} button. The
     * permission is the panel's: whoever got here already passed it.
     */
    void openAdminHearts(Player player) {
        open(player, "hearts_admin");
    }

    /** The screens that the hearts jar draws through the API. */
    static boolean isHeartsScreen(String screen) {
        if (screen == null) {
            return false;
        }
        String base = screen.contains(":")
                ? screen.substring(0, screen.indexOf(':'))
                : screen;
        return base.equals(HeartsBridge.SCREEN)
                || base.equals("hearts_admin")
                || base.equals("hearts_transfer")
                || base.equals("hearts_catalog");
    }

    /**
     * Opens a hearts screen with a NEW portrait.
     *
     * <p>A normal click carries the portrait from the instant of the click. After
     * applying a change (give, take, donate), that portrait is the one from BEFORE — the reopened
     * screen would show the old world. This "click" changes nothing: the key
     * {@code hearts.refresh} is resolved by the API as "opens the same screen", and the body
     * carries the portrait the jar just built.
     */
    void refreshHearts(Player player, String screen) {
        if (!hearts.available()) {
            ActionBar.send(plugin, player, Renderer.text(
                    "&cA coleção de corações não está disponível neste servidor."));
            return;
        }
        refresh(player, screen, "hearts.refresh");
    }

    /** Screens drawn with the pets portrait (the API resolves `pets.refresh`). */
    static boolean isPetsScreen(String screen) {
        if (screen == null) {
            return false;
        }
        String base = screen.contains(":")
                ? screen.substring(0, screen.indexOf(':'))
                : screen;
        return base.equals("pets")
                || base.equals("pets_shop")
                || base.equals("pets_manage")
                || base.equals("admin_pets");
    }

    /**
     * Reopens a pets screen with a NEW portrait. Even when FMM is
     * missing, refresh renders the screen with "unavailable" instead of leaving
     * the player without an answer.
     */
    void refreshPets(Player player, String screen) {
        if (player == null || !player.isOnline() || screen == null) {
            return;
        }
        refresh(player, screen, "pets.refresh");
    }

    /**
     * Reopens a screen with a NEW portrait after applying a command.
     *
     * <p>The command changes the jar's truth, not the API's: the render that came with the
     * response was made BEFORE it. Drawing that render would show the old world
     * — the old profession, the old level. The key {@code <feature>.refresh}
     * is resolved by the API as "opens the screen", and the body carries the portrait from this instant.
     */
    private void refresh(Player player, String screen, String key) {
        long token = pending.begin(player.getUniqueId());
        Dto.ClickRequest body = new Dto.ClickRequest(
                screen, null, key, isAdmin(player), null, null,
                dtoOf(player), stats.get(player), voiceIfNeeded(player, screen),
                professions.clickPayload(player, screen),
                hearts.payload(player, screen),
                petsClickPayload(player, screen),
                heldItem(player),
                materialsClickPayload(screen),
                null);
        api.click(body).whenComplete((result, error) -> Bukkit.getScheduler().runTask(plugin, () -> {
            if (!player.isOnline() || !pending.isLatest(player.getUniqueId(), token)) {
                return;
            }
            if (error != null) {
                fail(player, error);
                return;
            }
            apply(player, result, body.held(), token);
        }));
    }

    /**
     * Draws a render on the player's screen, on the main thread. Separate from
     * {@link #open} because a click result can also carry a whole menu.
     */
    private void draw(Player player, Dto.Render render) {
        if (render == null || render.screen() == null) {
            ActionBar.send(plugin, player, Renderer.text(settings.errorMessage()));
            return;
        }
        // A v2 screen is a form on Bedrock and a skinned chest on Java.
        // Checking HERE covers every path that can open one: the command, a
        // button inside the v2 and a click on any other menu that answers with
        // `open: nds...`.
        //
        // Next tick, not this one: when the result closes an inventory/dialog,
        // the client has only queued the close; opening the next surface in the
        // same tick races those packets.
        if (Portal.isPortal(render.screen()) && PortalSurfaces.isBedrock(player)) {
            Bukkit.getScheduler().runTask(plugin, () -> openPortalRender(player, render));
            return;
        }
        // A click can send the player to the chest: open the native one, not the
        // render. Doing it here (instead of at every call site) covers both the
        // main menu button and any future shortcut.
        //
        // A module that is OFF wins over the native container: the API says so
        // with the notice item, and it must be DRAWN instead of the chest —
        // otherwise the switchboard would be decorative.
        if (!moduleOff(render) && chest != null && isNativeChest(render.screen())) {
            chest.open(player, nativeKind(render.screen()));
            return;
        }
        drawChest(player, render);
    }

    /**
     * Draws a render as a chest, skinned for Java clients that have the pack.
     *
     * <p>Bedrock players open the same screen through Geyser's container
     * translation, which does not convert the Java font glyph: the title stays
     * plain there (the Bedrock native surface is the form).
     */
    private void drawChest(Player player, Dto.Render render) {
        // Remember the screen: a chat prompt answer comes back to it.
        pending.rememberScreen(player.getUniqueId(), render.screen());
        try {
            player.openInventory(Renderer.build(
                    render, MenuHolder.from(render), !PortalSurfaces.isBedrock(player),
                    Portal.isHome(render.screen()), Portal.isAdminSkin(render.screen())));
        } catch (RuntimeException e) {
            plugin.getLogger().warning("failed to draw screen " + render.screen() + ": " + e);
            ActionBar.send(plugin, player, Renderer.text(settings.errorMessage()));
        }
    }

    /**
     * Whether this render is the kernel's "module is off" notice.
     *
     * <p>The key is the contract: {@code menu.module_off.<module>}, the same item
     * every non-native screen gets. The plugin looks at the KEY and not at the
     * material or the name, because those are curation an admin can change.
     */
    static boolean moduleOff(Dto.Render render) {
        if (render == null || render.items() == null) {
            return false;
        }
        for (Dto.Item item : render.items()) {
            if (item != null && item.key() != null
                    && item.key().startsWith("menu.module_off.")) {
                return true;
            }
        }
        return false;
    }

    /* ----------------------------------------------------------- clicks */

    /** Called by the listener on the main thread; sends the click and applies the result. */
    void handleClick(Player player, Dto.ClickRequest body) {
        // A player who already had the shop open when it closed keeps clicking
        // items the API would honour (a purchase is a purchase). The screen
        // closure is decided here, before the request leaves the server.
        if (shopBlocked(body.screen())) {
            player.closeInventory();
            ActionBar.send(plugin, player, Renderer.text(settings.shopClosedMessage()));
            return;
        }
        long token = pending.begin(player.getUniqueId());
        api.click(body).whenComplete((result, error) -> Bukkit.getScheduler().runTask(plugin, () -> {
            if (error != null) {
                if (player.isOnline() && pending.isLatest(player.getUniqueId(), token)) {
                    fail(player, error);
                }
                return;
            }
            // `body.held()` is the payload this click sent — the stack a
            // `take_held` answer must remove.
            apply(player, result, body.held(), token);
        }));
    }

    /**
     * Voice commands that change Simple Voice Chat / DVC state and therefore
     * need a fresh snapshot afterwards. The raw `/dvc group list` and
     * `/dvc group info` helpers only print in chat; reopening the screen would
     * get in the way of reading the answer.
     */
    private static boolean changesVoiceState(String command) {
        if (command == null) {
            return false;
        }
        String line = command.startsWith("/") ? command.substring(1) : command;
        return line.equals("dvc start")
                || line.equals("dvc stop")
                || line.equals("dvc group leave")
                || line.startsWith("dvc group join")
                || line.startsWith("voicechat join ")
                || line.equals("voicechat leave");
    }

    /**
     * Sends a prompt answer. The listener already removed the pending request,
     * so one answer cannot become two requests.
     *
     * <p>The held item is read HERE, on the main thread, because this is the
     * instant the API takes it as the item being offered. Reading it when the
     * question was asked would freeze a stack the player may have swapped while
     * typing — and the chat event itself runs off-thread, where an inventory read
     * takes the server down.
     */
    void submitPrompt(Player player, String screen, String promptId, boolean admin, String text) {
        if (shopBlocked(screen)) {
            ActionBar.send(plugin, player, Renderer.text(settings.shopClosedMessage()));
            return;
        }
        long token = pending.begin(player.getUniqueId());
        // Read once and reuse: the same payload that goes to the API is what a
        // `take_held` answer must remove. Re-reading later (after the HTTP round
        // trip) could describe a different stack.
        Dto.ItemPayload held = heldItem(player);
        api.click(new Dto.ClickRequest(screen, null, null, admin, promptId, text,
                        dtoOf(player), null, voiceIfNeeded(player, screen),
                        professionsClickPayload(player, screen),
                        heartsClickPayload(player, screen),
                        petsClickPayload(player, screen), held,
                        materialsClickPayload(screen), null))
                .whenComplete((result, error) -> Bukkit.getScheduler().runTask(plugin, () -> {
                    if (!player.isOnline()) {
                        return;
                    }
                    if (error != null) {
                        if (pending.isLatest(player.getUniqueId(), token)) {
                            fail(player, error);
                        }
                        return;
                    }
                    apply(player, result, held, token);
                }));
    }

    /**
     * Applies a {@link Dto.Result}: message, item, announcement, close, open menu or ask for text.
     *
     * <p>With the payload the request carried — the item a {@code take_held}
     * answer refers to.
     *
     * <p>Removing "the item in the hand" after the round trip would be wrong: the
     * player may have swapped stacks while the request was in flight. The bytes
     * the API confirmed are the bytes that leave the hand.
     *
     * <p>{@code token} names the request this answers, so a superseded answer
     * can still finish its transaction without redrawing the screen.
     */
    @Override
    public void apply(Player player, Dto.Result result, Dto.ItemPayload requestHeld, long token) {
        if (result == null) {
            return;
        }
        if (!player.isOnline()) {
            // The player left between the request and the answer. The API already
            // COMMITTED, so dropping the result is the one thing that must not
            // happen: a sold item would leave custody with nobody to deliver it,
            // and a listing would exist while the stack never left the inventory.
            // There is no inventory to put anything in and no chat to write to,
            // so the only correct answer is to undo the transaction.
            abandon(player.getUniqueId().toString(), result);
            return;
        }
        // A superseded answer is not a stale world: the API already COMMITTED
        // what it answers. Skipping it would drop a sold item out of custody
        // (the sale exists, the money left, nobody delivers), which is the one
        // failure the whole rollback design exists to prevent. So when there is
        // no newer request, everything runs as usual; when there IS one, the
        // transaction still happens and only the NAVIGATION is skipped — the
        // newest answer owns the screen, and drawing an older render on top of
        // it would show a world that has already changed.
        boolean superseded = !pending.isLatest(player.getUniqueId(), token);

        // DELIVERY FIRST, and everything public only after it.
        //
        // The API already took the item out of the listing (purchase) or out of
        // custody (removal), so the plugin is the last step and the only one that
        // can fail. Two rules follow from that:
        //
        //   1. If the item cannot be put in the inventory, compensate BEFORE
        //      showing anything public — and before the API's own success
        //      message. "Compra concluída" followed by "a compra foi desfeita"
        //      would be two contradictory sentences in the same second.
        //   2. The announcement is broadcast only after the player really has the
        //      item.
        boolean delivered = deliverIfAny(player, result);

        if (!delivered) {
            // `compensate` already told the player what happened and why. The
            // success message and the broadcast are suppressed: the transaction
            // is being undone.
            //
            // The menu is closed for the same reason: the render the API sent
            // with this result describes the world AFTER the transaction, and
            // that transaction is being rolled back. Leaving it open would let
            // the player click an item that no longer is where the slot says.
            // A superseded answer does not close anything: that menu is newer
            // than the failure it describes.
            if (!superseded) {
                player.closeInventory();
            }
            return;
        }

        // A heart sale has no item to deliver: the POSSESSION moves inside the
        // hearts jar. It is the one transfer that can still fail after the API
        // charged the buyer, so it runs BEFORE the success message and turns a
        // refusal into a refund of the `sale_id`.
        boolean heartSold = false;
        if (isHeartSale(result)) {
            if (!applyHeartSale(player, result)) {
                if (!superseded) {
                    player.closeInventory();
                }
                return;
            }
            heartSold = true;
        }

        // A pet purchase charged the wallet and the FMM grant is the last step.
        // Like the heart sale it runs even when superseded: money already moved
        // and the pet must be delivered (or refunded) regardless of navigation.
        boolean petPurchase = false;
        if (isPetPurchase(result)) {
            applyPetPurchase(player, result);
            petPurchase = true;
        }

        if (result.message() != null && !result.message().isEmpty()) {
            ActionBar.send(plugin, player, Renderer.text(result.message()));
        }
        // The API names the moment that deserves an ear mark (an icon applied
        // sounds different from a reset); this plugin owns the speakers.
        if (result.sound() != null && !result.sound().isBlank()) {
            player.playSound(player.getLocation(), result.sound(), 1f, 1f);
        }
        if (result.announce() != null && !result.announce().isBlank()) {
            ActionBar.broadcast(plugin, result.announce());
        }

        // The OTHER direction of the same idea: a created listing takes the item
        // OUT of the inventory. It runs after the success message so the chat
        // reads in the order things happened — "Anúncio criado" and then, only if
        // reality differed, "só N unidades estavam na mochila".
        //
        // It also runs when superseded: custody is already committed, and
        // leaving the stack in the hand is a dupe.
        if (result.takeHeld()) {
            takeHeld(player, result, requestHeld);
        }

        if (superseded) {
            return;
        }

        // Order matters: close before open. `openInventory` on an inventory that
        // is already open is a no-op in Paper.
        if (result.close()) {
            player.closeInventory();
        }
        // The command runs BEFORE the next menu opens: "start voice" closes the
        // menu and the player stays on the voice screen to see "stop". Running it
        // after would draw the state BEFORE the command.
        if (result.command() != null && !result.command().isBlank() && !heartSold && !petPurchase) {
            dispatch(player, result.command());
            // Voice commands change memory in Simple Voice Chat / the DVC. The
            // screen that came with this answer was built BEFORE the command,
            // so it still says "Iniciar" after starting or "Juntar-se" after
            // joining. Reopen it a moment later with a fresh snapshot; the
            // delay lets `/dvc start` register the bot before we read it.
            if (result.open() == null && changesVoiceState(result.command())) {
                String voiceScreen = pending.lastScreen(player.getUniqueId());
                if (voiceScreen != null && voiceScreen.startsWith("voice")) {
                    Bukkit.getScheduler().runTaskLater(plugin, () -> {
                        if (player.isOnline()
                                && voiceScreen.equals(pending.lastScreen(player.getUniqueId()))) {
                            refresh(player, voiceScreen, "voice.refresh");
                        }
                    }, 20L);
                }
            }
        }
        if (heartSold) {
            // The listing is gone and the player owns the heart (or the money
            // came back). Redrawing the CURRENT screen with a fresh portrait is
            // what makes the change visible without a second click.
            String screen = pending.lastScreen(player.getUniqueId());
            if (screen != null) {
                Bukkit.getScheduler().runTask(plugin, () -> refreshHearts(player, screen));
            }
        }
        if (result.chest() != null) {
            if (tempChest != null) {
                tempChest.open(player, result.chest());
            }
            return;
        }
        if (result.open() != null) {
            draw(player, result.open());
            return;
        }
        if (result.guide() != null && !result.guide().isBlank()) {
            // The pages live here, not in the API: a written book is an item
            // and only the plugin can build one. The API names WHICH guide.
            //
            // One tick AFTER the close above, not in the same tick. The API
            // sends `close` with the guide for this reason, but `closeInventory`
            // only queues the client-side close; opening the book in the same
            // tick races that packet. On Java the book then renders behind the
            // container, and on Bedrock/Geyser the container screen wins and the
            // book never shows. A single tick is enough for the close to land
            // and is invisible to the player.
            Bukkit.getScheduler().runTask(plugin,
                    () -> player.openBook(Guides.book(result.guide())));
            return;
        }
        if (result.prompt() != null && result.prompt().id() != null) {
            // The menu was already closed above; the next chat line is the answer.
            // The target screen is the last one drawn — `closeInventory` does not
            // erase what is in `pending`.
            if (result.prompt().text() != null && !result.prompt().text().isBlank()) {
                ActionBar.send(plugin, player, Renderer.text(result.prompt().text()));
            }
            String screen = pending.lastScreen(player.getUniqueId());
            prompts.ask(player, screen == null ? settings.rootScreen() : screen,
                    result.prompt().id(), isAdmin(player),
                    result.prompt().title(), result.prompt().value());
        }
    }

    /**
     * Removes from the inventory the stack the API confirmed as a listing.
     *
     * <p>{@code requestHeld} is what was SENT, not what is in the hand now: the
     * player may have swapped items during the round trip. That is why it scans
     * the WHOLE storage, not only the main hand — someone who answered the price
     * prompt and then dragged the stack to another slot still has the item, and
     * leaving it there would give them the item AND the listing.
     *
     * <p>If fewer units than agreed are still in the inventory, what exists is
     * removed and the REAL amount is reported back through {@code listing_id}:
     * the shop must match custody, and a listing promising units nobody handed
     * over would let the seller keep them AND the sale. The log line stays for
     * the operator, because a discrepancy is worth noticing even when the
     * compensation worked.
     */
    private void takeHeld(Player player, Dto.Result result, Dto.ItemPayload requestHeld) {
        String orderFulfillmentId = result.orderFulfillmentId();
        String caller = player.getUniqueId().toString();
        if (requestHeld == null || requestHeld.amount() <= 0) {
            // The API took custody of a payload we no longer have a record of.
            // Nothing to remove; the log is the only honest signal.
            plugin.getLogger().warning("custody taken but no held payload to take from "
                    + player.getName());
            if (orderFulfillmentId != null && !orderFulfillmentId.isBlank()) {
                trimOrderFulfillment(caller, orderFulfillmentId, 0);
            }
            return;
        }
        ItemStack expected = ItemCodec.decode(requestHeld.data());
        if (expected == null) {
            plugin.getLogger().warning("listing of " + requestHeld.material() + " x"
                    + requestHeld.amount() + " created for " + player.getName()
                    + " but its payload cannot be read");
            if (orderFulfillmentId != null && !orderFulfillmentId.isBlank()) {
                trimOrderFulfillment(caller, orderFulfillmentId, 0);
            }
            return;
        }

        int want = result.takeHeldAmount() > 0 ? result.takeHeldAmount() : requestHeld.amount();
        int removed = removeFromStorage(player.getInventory(), expected, want);
        if (removed == want) {
            return;
        }
        if (removed == 0) {
            plugin.getLogger().warning("custody of " + requestHeld.material() + " x"
                    + requestHeld.amount() + " taken from " + player.getName()
                    + " but the item is no longer in the inventory");
            ActionBar.send(plugin, player, Renderer.text(
                    "&eO item foi guardado, mas não estava mais na sua mochila."));
        } else {
            plugin.getLogger().warning("custody of " + requestHeld.material() + " x"
                    + requestHeld.amount() + " taken from " + player.getName()
                    + " but only " + removed + " units were in the inventory");
            ActionBar.send(plugin, player, Renderer.text(
                    "&eO item foi guardado, mas só &f" + removed
                    + "&e unidades estavam na sua mochila."));
        }
        // Custody must match reality: tell the API how many units really left.
        // Without this the row would promise units nobody handed over, and the
        // player would keep them AND the entry.
        //
        // The three ids are the three kinds of custody, and the answer carries
        // exactly one of them: a listing (the shop sells it), a chest slot or a
        // bench row. Each has its own trimming route because each lives in its
        // own table.
        if (orderFulfillmentId != null && !orderFulfillmentId.isBlank()) {
            trimOrderFulfillment(caller, orderFulfillmentId, removed);
            return;
        }
        String listingId = result.listingId();
        String storageId = result.storageId();
        String shelfId = result.shelfId();
        if (listingId != null && !listingId.isBlank()) {
            cancel(caller, listingId, removed);
            return;
        }
        if (storageId != null && !storageId.isBlank()) {
            trimStorage(caller, storageId, removed);
            return;
        }
        if (shelfId != null && !shelfId.isBlank()) {
            trimShelf(caller, shelfId, removed);
            return;
        }
        plugin.getLogger().severe("custody of " + requestHeld.material() + " x"
                + requestHeld.amount() + " taken but the answer carried no id to correct it;"
                + " the " + removed + " units that left are not recorded anywhere");
    }

    /**
     * Reports the real amount the listing got, when it differs from what was
     * promised.
     *
     * <p>{@code listingId} comes from {@code Result.ListingID} — the same answer
     * that asked for the stack to be removed. Failing to report is not silently
     * swallowed: the log line carries both ids an operator needs to fix it by
     * hand, because at this point the shop is selling an item the seller still
     * has.
     *
     * <p>{@code callerUUID} is the player the listing belongs to. The API checks
     * it, so this call can never trim or cancel somebody else's listing.
     */
    private void cancel(String callerUUID, String listingId, int taken) {
        if (listingId == null || listingId.isBlank()) {
            plugin.getLogger().severe("item not removed but the answer carried no listing id;"
                    + " the shop may be selling an item the player still has");
            return;
        }
        api.cancel(listingId, taken, callerUUID).whenComplete((ignored, error) -> {
            if (error != null) {
                plugin.getLogger().severe("cancel of listing " + listingId
                        + " failed: " + unwrap(error).getMessage());
            }
        });
    }

    /** The chest trim: reports the units that really left the inventory. */
    private void trimStorage(String callerUUID, String storageId, int taken) {
        api.trimStorage(storageId, taken, callerUUID).whenComplete((ignored, error) -> {
            if (error != null) {
                plugin.getLogger().severe("trim of chest row " + storageId
                        + " failed: " + unwrap(error).getMessage());
            }
        });
    }

    /** The bench trim: same report for a selling-bench deposit. */
    private void trimShelf(String callerUUID, String shelfId, int taken) {
        api.trimShelf(shelfId, taken, callerUUID).whenComplete((ignored, error) -> {
            if (error != null) {
                plugin.getLogger().severe("trim of bench row " + shelfId
                        + " failed: " + unwrap(error).getMessage());
            }
        });
    }

    /** The order fulfillment trim: reports how many units really left. */
    private void trimOrderFulfillment(String callerUUID, String fulfillmentId, int taken) {
        api.trimOrderFulfillment(fulfillmentId, taken, callerUUID).whenComplete((ignored, error) -> {
            if (error != null) {
                plugin.getLogger().severe("trim of order fulfillment " + fulfillmentId
                        + " failed: " + unwrap(error).getMessage());
            }
        });
    }

    /**
     * Puts a claimed order back into the pending list after the inventory had
     * no room. A failure is loud: the claim is marked redeemed in the API and
     * the player does not have the item.
     */
    private void restoreOrderClaim(String callerUUID, String claimId) {
        api.restoreOrderClaim(claimId, callerUUID).whenComplete((answer, error) -> {
            if (error != null) {
                plugin.getLogger().severe("restore of order claim " + claimId
                        + " failed: " + unwrap(error).getMessage());
                return;
            }
            if (answer != null && !answer.ok()) {
                plugin.getLogger().warning("order claim " + claimId
                        + " could not be restored: " + answer.message());
            }
        });
    }

    /**
     * Takes up to {@code amount} units of {@code unit} out of the 36 storage slots.
     *
     * <p>Returns how many were actually removed. Armor and off-hand are not
     * touched: a listed item always came from the storage area, and a helmet that
     * happens to be the same material is not for sale.
     */
    private static int removeFromStorage(PlayerInventory inventory, ItemStack unit, int amount) {
        int remaining = amount;
        ItemStack[] contents = inventory.getStorageContents();
        // Hand first, then the rest: the common case leaves one empty slot and
        // touches nothing else.
        int hand = inventory.getHeldItemSlot();
        if (hand >= 0 && hand < contents.length) {
            remaining -= takeUnits(inventory, hand, contents[hand], unit, remaining);
        }
        for (int slot = 0; slot < contents.length && remaining > 0; slot++) {
            if (slot == hand) {
                continue;
            }
            remaining -= takeUnits(inventory, slot, contents[slot], unit, remaining);
        }
        return amount - remaining;
    }

    /** Removes up to {@code want} units from one slot; returns how many left. */
    private static int takeUnits(PlayerInventory inventory, int slot, ItemStack stack,
                                 ItemStack unit, int want) {
        if (stack == null || stack.getType().isAir() || !stack.isSimilar(unit)) {
            return 0;
        }
        int take = Math.min(want, stack.getAmount());
        int left = stack.getAmount() - take;
        if (left <= 0) {
            inventory.setItem(slot, null);
        } else {
            stack.setAmount(left);
            inventory.setItem(slot, stack);
        }
        return take;
    }

    /**
     * Hands the item carried by the result to the player, compensating when it
     * does not fit.
     *
     * <p>Returns {@code true} when there was nothing to deliver OR the delivery
     * succeeded — that is the condition for the public announcement. Returns
     * {@code false} only when something was supposed to arrive and did not, so no
     * broadcast goes out for a transaction that is being undone.
     *
     * <p>The compensation is chosen by which key the result carries, never by
     * inspecting the screen: {@code sale_id} means a purchase (money moved, so
     * the refund is a sale reversal) and {@code listing_id} means a removal (no
     * money, so the listing simply goes back).
     */
    private boolean deliverIfAny(Player player, Dto.Result result) {
        Dto.DeliveredItem payload = result.item();
        if (payload == null) {
            return true;
        }
        ItemStack unit = unitOf(payload);
        int amount = payload.amount() <= 0 ? 1 : payload.amount();

        Delivery.Outcome outcome = unit == null
                ? Delivery.Outcome.UNREADABLE
                : Delivery.deliver(player, unit, amount);
        if (outcome == Delivery.Outcome.DELIVERED) {
            return true;
        }

        // Nothing was added (Delivery guarantees it), so undoing the transaction
        // cannot duplicate anything. The player is exactly as before.
        compensate(player, result);
        return false;
    }

    /**
     * The single unit to deliver: bytes for a player item, a built stack for a
     * city item.
     *
     * <p>Two shapes, one caller. A city item carries no {@code data} on purpose —
     * the API never serializes an ItemStack — so falling back to
     * {@code ItemCodec.decode} would answer {@code null} and refuse every
     * purchase from a player's shop.
     */
    private static ItemStack unitOf(Dto.DeliveredItem payload) {
        if (payload.data() != null && !payload.data().isBlank()) {
            return ItemCodec.decode(payload.data());
        }
        return ItemBuilder.build(payload);
    }

    /**
     * The result is a heart purchase: the API charged the buyer and named the
     * exact line the hearts jar applies ({@code hearts vender <kind> <seller>}).
     *
     * <p>It is recognised by the command + {@code sale_id}, never by the screen:
     * the same purchase can be answered from a listing, a group or a stale menu.
     */
    private static boolean isHeartSale(Dto.Result result) {
        String command = result.command();
        return command != null
                && command.startsWith("hearts vender ")
                && result.saleId() != null
                && !result.saleId().isBlank();
    }

    /**
     * Moves the possession inside the hearts jar, refunding if it refuses.
     *
     * <p>The jar answers {@code false} when the heart is no longer the seller's
     * or already spent its trades. The money must go back in that case — and the
     * refund is idempotent, so a lost response can be retried.
     *
     * @return {@code true} only when the possession really moved
     */
    private boolean applyHeartSale(Player player, Dto.Result result) {
        String[] parts = result.command().trim().split("\\s+");
        boolean sold = parts.length >= 4 && hearts.sell(player, parts[2], parts[3]);
        if (sold) {
            return true;
        }
        // The jar already told the player why ("não está mais com o vendedor",
        // "já trocou de dono o limite"). Only the money side is this method's.
        ActionBar.send(plugin, player, Renderer.text(
                "&cA compra do coração foi desfeita e o dinheiro voltou."));
        refund(result.saleId());
        return false;
    }

    /**
     * Undoes the transaction whose item could not be delivered.
     *
     * <p>Two sentences and two routes, because the two flows differ: a purchase
     * moved money (the refund gives it back and returns the payload to the
     * seller's shelf), a removal moved nothing (restoring the listing is enough).
     * The city shop's third flow left with the shop.
     * Both are idempotent, so a lost response can be retried safely.
     *
     * <p>The player is told the truth in both cases: "esvazie a mochila e tente
     * de novo". A silent rollback would look like the click did nothing.
     */
    private void compensate(Player player, Dto.Result result) {
        String claimId = result.orderClaimId();
        String saleId = result.saleId();
        String listingId = result.listingId();
        String storageId = result.storageId();
        String shelfId = result.shelfId();

        if (claimId != null && !claimId.isBlank()) {
            ActionBar.send(plugin, player, Renderer.text(
                    "&cSua mochila não tem espaço: o pedido continua disponível em "
                    + "&fLoja › Ordens&c. Esvazie a mochila e resgate de novo."));
            restoreOrderClaim(player.getUniqueId().toString(), claimId);
            return;
        }
        if (saleId != null && !saleId.isBlank()) {
            ActionBar.send(plugin, player, Renderer.text(
                    "&cSua mochila não tem espaço: a compra foi desfeita e o "
                    + "dinheiro voltou. Esvazie a mochila e compre de novo."));
            refund(saleId);
            return;
        }
        if (listingId != null && !listingId.isBlank()) {
            ActionBar.send(plugin, player, Renderer.text(
                    "&cSua mochila não tem espaço: o anúncio foi mantido na loja. "
                    + "Esvazie a mochila e clique de novo."));
            restore(player.getUniqueId().toString(), listingId);
            return;
        }
        if (storageId != null && !storageId.isBlank()) {
            // The sentence is sent AFTER the answer: the chest may be full, in
            // which case the item did not go back and saying it did would be a
            // lie about where the player's item is.
            restoreStorage(player, storageId);
            return;
        }
        if (shelfId != null && !shelfId.isBlank()) {
            restoreShelf(player, shelfId);
            return;
        }
        // No compensation key: the API handed an item without a transaction to
        // undo. That is a contract violation, not a player error.
        ActionBar.send(plugin, player, Renderer.text(
                "&cNão foi possível entregar o item e não há como desfazer. "
                + "Avise um administrador."));
        plugin.getLogger().severe("item delivered with no transaction id: "
                + payloadSummary(result));
    }

    /**
     * Rolls back a committed answer the player is no longer around to receive.
     *
     * <p>It runs when the answer arrives after a disconnect. Every branch has to
     * undo exactly what the API committed, without an inventory to consult:
     *
     * <ul>
     *   <li>a purchase ({@code item} + {@code sale_id}) is refunded — the item was
     *       never delivered because there was nobody to deliver it to;</li>
     *   <li>a removal ({@code item} + {@code listing_id}) is restored — the item
     *       is still in the saved player data, so putting the listing back is
     *       enough;</li>
     *   <li>a created listing ({@code take_held}) is cancelled with zero units:
     *       the stack never left the inventory, and the saved data still has
     *       it, so the listing must disappear rather than promise an item that
     *       stayed with the seller.</li>
     * </ul>
     *
     * <p>Pure navigation (a menu with no transaction) needs no rollback. The
     * log line is deliberate: a rollback after a disconnect is rare and an
     * operator should be able to see it happened.
     */
    private void abandon(String callerUUID, Dto.Result result) {
        if (result.petPurchaseId() != null && !result.petPurchaseId().isBlank()) {
            String purchaseId = result.petPurchaseId();
            plugin.getLogger().info("player left mid-pet purchase: refunding " + purchaseId);
            api.petPurchaseRefund(purchaseId).whenComplete((ignored, error) -> {
                if (error != null) {
                    plugin.getLogger().severe("refund of pet purchase " + purchaseId
                            + " failed: " + unwrap(error).getMessage());
                }
            });
            return;
        }
        String orderClaimId = result.orderClaimId();
        if (orderClaimId != null && !orderClaimId.isBlank()) {
            plugin.getLogger().info("player left mid-order claim: restoring claim "
                    + orderClaimId);
            restoreOrderClaim(callerUUID, orderClaimId);
            return;
        }
        String saleId = result.saleId();
        if (saleId != null && !saleId.isBlank()) {
            plugin.getLogger().info("player left mid-transaction: refunding sale " + saleId);
            refund(saleId);
            return;
        }
        // An order fulfillment that committed while the provider disconnected:
        // the provider paid, requester custody exists, but the stack is still
        // in the saved inventory. Reversing with taken=0 keeps no dupe or loss.
        String orderFulfillmentId = result.orderFulfillmentId();
        if (orderFulfillmentId != null && !orderFulfillmentId.isBlank()) {
            plugin.getLogger().info("player left mid-order: reversing fulfillment "
                    + orderFulfillmentId);
            trimOrderFulfillment(callerUUID, orderFulfillmentId, 0);
            return;
        }
        // A chest or bench withdrawal is the same case without money and
        // without a listing: the row left custody, the item was saved in the
        // player data, so putting the row back is all that is needed.
        String storageId = result.storageId();
        if (storageId != null && !storageId.isBlank() && result.item() != null) {
            plugin.getLogger().info(
                    "player left mid-transaction: restoring chest row " + storageId);
            restoreStorage(callerUUID, storageId, false);
            return;
        }
        String shelfId = result.shelfId();
        if (shelfId != null && !shelfId.isBlank() && result.item() != null) {
            plugin.getLogger().info(
                    "player left mid-transaction: restoring bench row " + shelfId);
            restoreShelf(callerUUID, shelfId, false);
            return;
        }
        String listingId = result.listingId();
        if (listingId == null || listingId.isBlank()) {
            return;
        }
        if (result.item() != null) {
            plugin.getLogger().info(
                    "player left mid-transaction: restoring listing " + listingId);
            restore(callerUUID, listingId);
            return;
        }
        if (result.takeHeld()) {
            plugin.getLogger().info(
                    "player left mid-listing: cancelling listing " + listingId);
            // Zero units left the inventory, so the listing is removed and the
            // saved player data keeps the item. Nothing is duplicated.
            cancel(callerUUID, listingId, 0);
            return;
        }
        plugin.getLogger().info("player left mid-transaction: listing " + listingId
                + " needed no rollback");
    }

    /** The idempotent refund, logged loudly on failure. */
    private void refund(String saleId) {
        api.refund(saleId).whenComplete((ignored, error) -> {
            if (error != null) {
                // The rollback itself failed: log it loudly with the id, which
                // is the only thing an operator needs to retry by hand.
                plugin.getLogger().severe("refund of sale " + saleId
                        + " failed: " + unwrap(error).getMessage());
            }
        });
    }

    /**
     * The chest restore, with the player told the truth about the outcome.
     *
     * <p>Two answers are possible and they mean different things to the player:
     * the row came back (the chest had a free slot) or it did not (the chest is
     * full). The second one is not a lost item — the row stays in the database,
     * marked as removed — but the player has to know, otherwise they would keep
     * clicking a slot that looks empty and get nothing.
     */
    private void restoreStorage(Player player, String storageId) {
        restoreStorage(player.getUniqueId().toString(), storageId, true, player);
    }

    /**
     * The chest restore itself.
     *
     * <p>{@code tell} is false for the disconnect path: the player is gone, so
     * there is nobody to message and the log is the whole record. Keeping one
     * implementation is what makes the offline path exercise the same rules.
     */
    private void restoreStorage(String callerUUID, String storageId, boolean tell) {
        restoreStorage(callerUUID, storageId, tell, null);
    }

    private void restoreStorage(String callerUUID, String storageId, boolean tell, Player player) {
        api.restoreStorage(storageId, callerUUID)
                .whenComplete((answer, error) -> {
                    if (error != null) {
                        plugin.getLogger().severe("restore of chest row " + storageId
                                + " failed: " + unwrap(error).getMessage());
                        return;
                    }
                    if (answer.ok()) {
                        if (tell && player != null) {
                            ActionBar.send(plugin, player, Renderer.text(
                                    "&cSua mochila não tem espaço: o item voltou para o baú. "
                                    + "Esvazie a mochila e tente de novo."));
                        }
                        return;
                    }
                    plugin.getLogger().warning("chest row " + storageId
                            + " could not return: " + answer.message());
                    if (tell && player != null) {
                        ActionBar.send(plugin, player, Renderer.text(
                                "&cSua mochila não tem espaço e o baú está cheio: o item "
                                + "ficou guardado no servidor. Avise um administrador."));
                    }
                });
    }

    /** The bench restore, with the same honesty about the outcome. */
    private void restoreShelf(Player player, String shelfId) {
        restoreShelf(player.getUniqueId().toString(), shelfId, true, player);
    }

    private void restoreShelf(String callerUUID, String shelfId, boolean tell) {
        restoreShelf(callerUUID, shelfId, tell, null);
    }

    private void restoreShelf(String callerUUID, String shelfId, boolean tell, Player player) {
        api.restoreShelf(shelfId, callerUUID)
                .whenComplete((answer, error) -> {
                    if (error != null) {
                        plugin.getLogger().severe("restore of bench row " + shelfId
                                + " failed: " + unwrap(error).getMessage());
                        return;
                    }
                    if (answer.ok()) {
                        if (tell && player != null) {
                            ActionBar.send(plugin, player, Renderer.text(
                                    "&cSua mochila não tem espaço: o item voltou para a "
                                    + "prateleira. Esvazie a mochila e tente de novo."));
                        }
                        return;
                    }
                    plugin.getLogger().warning("bench row " + shelfId
                            + " could not return: " + answer.message());
                    if (tell && player != null) {
                        ActionBar.send(plugin, player, Renderer.text("&c" + answer.message()));
                    }
                });
    }

    /** The idempotent restore, logged loudly on failure. */
    private void restore(String callerUUID, String listingId) {
        api.restore(listingId, callerUUID).whenComplete((ignored, error) -> {
            if (error != null) {
                plugin.getLogger().severe("restore of listing " + listingId
                        + " failed: " + unwrap(error).getMessage());
            }
        });
    }

    private static String payloadSummary(Dto.Result result) {
        Dto.DeliveredItem item = result.item();
        if (item == null) {
            return "no item";
        }
        return item.material() + " x" + item.amount();
    }
    /**
     * Runs a command, on the main thread.
     *
     * <p>It goes through {@code Bukkit.dispatchCommand}, so ALL server
     * permissions and plugins see the command as typed by the player: the voice
     * chat validates a voice group's password and the DVC knows whether a bot is
     * free. The API only says WHICH line.
     *
     * <p>No slash, on purpose: the command in the database is "dvc start", and a
     * slash would become "//dvc start" (Bukkit treats the whole line as a
     * command).
     *
     * <p>A line starting with {@code !} runs as the CONSOLE. It exists for shop
     * rows that deliver an operator-only command such as
     * {@code ei give <player> <id>}: running it as the player would answer "no
     * permission" after the coins were already taken. The prefix is the whole
     * protocol — one character instead of a second field on the wire.
     */
    private void dispatch(Player player, String command) {
        String line = command.startsWith("/") ? command.substring(1) : command;
        // Hearts verbs come back from the API as a LINE, and the jar that owns
        // ownership is the one that applies it. After applying, the current screen is reopened with
        // a new portrait.
        if (applyHearts(player, line)) {
            return;
        }
        if (applyPets(player, line)) {
            return;
        }
        // `prof` is not a command anymore (it showed up as `ndsprofessions:prof`
        // in tab-complete). The API still names the verb, so the line is parsed
        // here and applied by the professions jar directly.
        if (applyProfessionAdmin(player, line)) {
            return;
        }
        if (applyProfession(player, line)) {
            return;
        }
        boolean asConsole = line.startsWith("!");
        if (asConsole) {
            line = line.substring(1);
        }
        try {
            // `dispatchCommand` returns false when the command does not exist
            // (the DVC is absent, for example). An honest message beats a silent
            // click that looks broken.
            boolean ran = asConsole
                    ? Bukkit.dispatchCommand(Bukkit.getConsoleSender(), line)
                    : Bukkit.dispatchCommand(player, line);
            if (!ran) {
                ActionBar.send(plugin, player, Renderer.text(
                        "&cO comando &f/" + line + "&c não existe neste servidor."));
            }
        } catch (RuntimeException e) {
            plugin.getLogger().warning("failed to run /" + line + ": " + e);
            ActionBar.send(plugin, player, Renderer.text(settings.errorMessage()));
        }
    }

    /**
     * Applies a {@code hearts ...} line through the hearts jar.
     *
     * <p>Returns true when the line WAS a hearts command — even when the jar is
     * missing, because then the player already got the warning and the line must
     * not fall through to {@code dispatchCommand}.
     */
    private boolean applyHearts(Player player, String line) {
        if (!line.equals("hearts") && !line.startsWith("hearts ")) {
            return false;
        }
        String args = line.length() > "hearts".length()
                ? line.substring("hearts".length()).trim()
                : "";
        List<String> messages = hearts.apply(player, args);
        if (messages.isEmpty()) {
            ActionBar.send(plugin, player, Renderer.text(
                    "&cA coleção de corações não está disponível neste servidor."));
        }
        for (String message : messages) {
            ActionBar.send(plugin, player, Renderer.text(message));
        }
        // Donating changes OWNERSHIP: the "to whom?" list lost its object. The other
        // screens (collection, admin grid) are redrawn with the new portrait.
        String screen = pending.lastScreen(player.getUniqueId());
        if (screen == null) {
            return true;
        }
        // Letting go returns the heart: the donation screen no longer has an object and
        // would show "this heart is not with you". Go back to the collection.
        String target = screen.startsWith("hearts_transfer") || args.startsWith("abrirmao")
                ? HeartsBridge.SCREEN
                : screen.startsWith("hearts_price") ? HeartsBridge.SCREEN : screen;
        Bukkit.getScheduler().runTask(plugin, () -> refreshHearts(player, target));
        return true;
    }

    /**
     * Applies a {@code pets ...} line decided by the API.
     *
     * <p>Purchases go through here as {@code pets entregar <purchaseID>
     * <species>}: FMM is who actually delivers, and therefore the response of this
     * bridge decides between confirming the delivery or refunding the purchase on the API.
     * The other verbs (equip, unequip, rename, admin give/release) are
     * applied directly in FMM and the current screen is reopened with a new portrait.
     */
    private boolean applyPets(Player player, String line) {
        if (!line.equals("pets") && !line.startsWith("pets ")) {
            return false;
        }
        String args = line.length() > "pets".length()
                ? line.substring("pets".length()).trim()
                : "";
        String[] parts = args.isEmpty() ? new String[0] : args.split("\\s+", 3);
        if (parts.length >= 2 && parts[0].equalsIgnoreCase("entregar")) {
            String purchaseId = parts[1];
            String species = parts.length >= 3 ? parts[2].trim() : "";
            completePetPurchase(player, purchaseId, species);
            return true;
        }
        List<String> messages = pets.apply(player, args);
        if (messages.isEmpty()) {
            ActionBar.send(plugin, player, Renderer.text(
                    "&cOs pets não estão disponíveis neste servidor."));
        }
        for (String message : messages) {
            ActionBar.send(plugin, player, Renderer.text(message));
        }
        schedulePetsRefresh(player);
        return true;
    }

    /** Recognizes the answer to a pet purchase that needs delivery/refund. */
    private static boolean isPetPurchase(Dto.Result result) {
        if (result.petPurchaseId() != null && !result.petPurchaseId().isBlank()) {
            return true;
        }
        String command = result.command();
        return command != null && command.startsWith("pets entregar ");
    }

    /** Applies the delivery of a pet purchase (or refunds if FMM refuses). */
    private void applyPetPurchase(Player player, Dto.Result result) {
        String command = result.command() == null ? "" : result.command().trim();
        String[] parts = command.isEmpty() ? new String[0] : command.split("\\s+");
        String purchaseId = result.petPurchaseId();
        if ((purchaseId == null || purchaseId.isBlank()) && parts.length >= 3) {
            purchaseId = parts[2];
        }
        String species = parts.length >= 4 ? parts[3] : "";
        if (purchaseId == null || purchaseId.isBlank()) {
            return;
        }
        completePetPurchase(player, purchaseId, species);
    }

    private void completePetPurchase(Player player, String purchaseId, String species) {
        String petId = pets.givePet(player, species);
        if (petId != null) {
            ActionBar.send(plugin, player, Renderer.text(
                    "&aPet entregue! Ative-o no menu de Pets."));
            confirmPetPurchase(player, purchaseId);
        } else {
            ActionBar.send(plugin, player, Renderer.text(
                    "&cNão foi possível entregar o pet; o valor voltou para a sua carteira."));
            refundPetPurchase(player, purchaseId);
        }
    }

    /** Confirms delivery on the API and redraws the pets screen with the new portrait. */
    private void confirmPetPurchase(Player player, String purchaseId) {
        api.petPurchaseDeliver(purchaseId).whenComplete((answer, error) -> {
            if (error != null) {
                plugin.getLogger().severe("confirm of pet purchase " + purchaseId
                        + " failed: " + unwrap(error).getMessage());
            } else if (answer != null && !answer.ok()) {
                plugin.getLogger().warning("pet purchase " + purchaseId
                        + " could not be confirmed: " + answer.message());
            }
            Bukkit.getScheduler().runTask(plugin, () -> {
                if (player.isOnline()) {
                    schedulePetsRefresh(player);
                }
            });
        });
    }

    /** Refunds the purchase when FMM refused delivery. Idempotent. */
    private void refundPetPurchase(Player player, String purchaseId) {
        api.petPurchaseRefund(purchaseId).whenComplete((answer, error) -> {
            if (error != null) {
                plugin.getLogger().severe("refund of pet purchase " + purchaseId
                        + " failed: " + unwrap(error).getMessage());
            } else if (answer != null && !answer.ok()) {
                plugin.getLogger().warning("pet purchase " + purchaseId
                        + " could not be refunded: " + answer.message());
            }
            Bukkit.getScheduler().runTask(plugin, () -> {
                if (player.isOnline()) {
                    schedulePetsRefresh(player);
                }
            });
        });
    }

    private void schedulePetsRefresh(Player player) {
        String screen = pending.lastScreen(player.getUniqueId());
        if (screen == null) {
            return;
        }
        Bukkit.getScheduler().runTask(plugin, () -> refreshPets(player, screen));
    }

    /**
     * Applies a {@code prof admin <verb> <args...>} line: the staff verbs that
     * the admin panel turns into chat prompts (darxp, tirarxp, cap).
     *
     * <p>The permission check lives in the professions jar, which answers
     * "admins only" to anyone without it — this method only routes. That
     * matters because the line comes from the API, and a stale screen must not
     * outlive the permission.
     */
    private boolean applyProfessionAdmin(Player player, String line) {
        String[] parts = line.trim().split("\\s+");
        if (parts.length < 3
                || !parts[0].replaceFirst("^/", "").equalsIgnoreCase("prof")
                || !parts[1].equalsIgnoreCase("admin")) {
            return false;
        }
        String verb = parts[2];
        String[] rest = java.util.Arrays.copyOfRange(parts, 3, parts.length);
        List<String> lines = professions.admin(player, verb, rest);
        if (lines.isEmpty()) {
            ActionBar.send(plugin, player, "&cAs profissões estão indisponíveis agora.");
            return true;
        }
        for (String text : lines) {
            ActionBar.send(plugin, player, Renderer.text(text));
        }
        return true;
    }

    /**
     * Applies a {@code prof <verb> <id>} line through the professions jar.
     *
     * <p>Returns true when the line WAS a profession command — even when the jar
     * is missing, so the player gets a clear message instead of "command does not
     * exist". The old {@code /prof trocar X confirmar} carries the trailing
     * {@code confirmar}: the menu already asked in chat, so the extra word is
     * dropped and the change applies.
     */
    private boolean applyProfession(Player player, String line) {
        ProfLine parsed = ProfLine.parse(line);
        if (parsed == null) {
            return false;
        }
        List<String> lines = professions.apply(player, parsed.verb(), parsed.ref());
        if (lines.isEmpty()) {
            ActionBar.send(plugin, player, Renderer.text(
                    "&cAs profissões estão indisponíveis agora."));
            return true;
        }
        for (String text : lines) {
            ActionBar.send(plugin, player, Renderer.text(text));
        }
        // The choice changed the record in the jar, and the render that came with the command is the
        // one from before: reopening the hub with a new portrait is what shows the choice
        // saved. Without that the player is left without a menu and in the dark about the result.
        Bukkit.getScheduler().runTask(plugin,
                () -> refresh(player, "professions", "profession.refresh"));
        return true;
    }

    /* ------------------------------------------------------------- errors */

    /** Starts a request token for an extra click path (temporary chest confirm). */
    @Override
    public long beginRequest(Player player) {
        return pending.begin(player.getUniqueId());
    }

    /** Transport/protocol error: config message + log, never a stack trace in chat. */
    @Override
    public void fail(Player player, Throwable error) {
        Throwable cause = unwrap(error);
        plugin.getLogger().warning("failed talking to the API: " + cause.getMessage());
        if (player.isOnline()) {
            ActionBar.send(plugin, player, Renderer.text(isForbidden(cause)
                    ? settings.permissionMessage()
                    : settings.errorMessage()));
        }
    }

    /**
     * A 403 is not "the API is down": it is the API saying the clicker is not an
     * admin. The main menu shows "Configurações de admin" to everyone (that is
     * the request), so a regular player reaches that 403 with a normal click —
     * answering "the menu is unavailable" would lie about the reason and send
     * them to retry forever.
     */
    private static boolean isForbidden(Throwable cause) {
        return cause instanceof ApiException api && api.isForbidden();
    }

    /** {@code CompletionException} wraps the real cause; the 403 lives there. */
    private static Throwable unwrap(Throwable error) {
        Throwable cause = error;
        while (cause instanceof CompletionException && cause.getCause() != null) {
            cause = cause.getCause();
        }
        return cause;
    }

    /* -------------------------------------------------------------- state */

    public void forget(UUID player) {
        pending.forget(player);
        prompts.forget(player);
        stats.forget(player);
    }

    /* ------------------------------------------------------------- support */

    /**
     * Stats are only read when the requested screen is a profile screen.
     *
     * <p>Scanning ~800 materials and ~160 mob types is not free, and the main
     * menu draws no statistics. Reading always would turn every menu opening into
     * work only one screen uses.
     *
     * <p>The prefix comparison is deliberate: `profile` is the screen, and the
     * three detail screens (`profile_mobs`, `profile_blocks`, `profile_items`)
     * share the prefix. They use the numbers too — their header repeats the total
     * and the ranking IS the screen.
     */
    Dto.Stats statsIfNeeded(Player player, String screen) {
        if (screen == null) {
            return null;
        }
        String base = screen.contains(":") ? screen.substring(0, screen.indexOf(':')) : screen;
        // `rank_*` too: the scoreboard's cache is refreshed by the freshest
        // snapshot, and the request already carries it — one field, no extra
        // plugin traffic.
        if (!base.equals("profile") && !base.startsWith("profile_")
                && !base.startsWith("rank_") && !base.equals("ndscoin")
                && !base.equals("contracts")) {
            return null;
        }
        return stats.get(player);
    }

    /**
     * The voice snapshot, only on voice screens.
     *
     * <p>Same logic as {@link #statsIfNeeded}: session, groups and members cost a
     * walk over online players, and the main menu draws none of it. Sending
     * always would pay that on every menu click.
     *
     * <p>The prefix is per screen: `voice`, `voice_groups` and
     * `voice_group:<uuid>` all start with "voice".
     */
    @Override
    public Dto.Voice voiceIfNeeded(Player player, String screen) {
        if (screen == null) {
            return null;
        }
        String base = screen.contains(":") ? screen.substring(0, screen.indexOf(':')) : screen;
        // `nds` too: the home has the Voice Mobile door, and clicking it sends
        // the open through THIS click body. Without the snapshot the voice
        // screen would open saying "unavailable" for a player who has voice.
        if (!base.equals("nds") && !base.startsWith("voice")) {
            return null;
        }
        return voice.snapshot(player);
    }

    /**
     * The professions portrait, only on professions screens.
     *
     * <p>Same rule as {@link #statsIfNeeded}: the catalog is twelve rows and the
     * ranking is a disk read, and the home menu draws neither. {@code null} is
     * "send nothing", which the API reads as "no catalog".
     */
    java.util.Map<String, Object> professionsIfNeeded(Player player, String screen) {
        return professions.payload(player, screen);
    }

    /**
     * The portrait of a CLICK: the GET payload plus the ranking.
     *
     * <p>Why the ranking only here: a GET carries it in the URL and the ingress
     * buffers ~8 KB, while a click has a 64 KB body. The ranking screen opens
     * from a click, so this is also the only moment it is ever read.
     */
    @Override
    public java.util.Map<String, Object> professionsClickPayload(Player player, String screen) {
        return professions.clickPayload(player, screen);
    }

    /**
     * The hearts portrait of a click, or null on a screen that draws none.
     *
     * <p>It travels in the click BODY and never in the GET: the catalog is
     * larger than the ingress buffers for a menu URL.
     */
    @Override
    public java.util.Map<String, Object> heartsClickPayload(Player player, String screen) {
        return hearts.payload(player, screen);
    }

    /** The pets portrait for the GET, only on screens that can draw pets. */
    java.util.Map<String, Object> petsIfNeeded(Player player, String screen) {
        return pets.payload(player, screen, false);
    }

    /** The pets portrait of the click (carries the admin roster in the body). */
    @Override
    public java.util.Map<String, Object> petsClickPayload(Player player, String screen) {
        return pets.payload(player, screen, true);
    }

    /**
     * The item catalog on Orders clicks. Null on every other screen: the list is
     * a few thousand Material entries, and only the Orders name search reads it.
     */
    @Override
    public java.util.List<Dto.Material> materialsClickPayload(String screen) {
        if (screen == null || !screen.startsWith("shop_order")) {
            return null;
        }
        return ItemCatalog.items();
    }

    /**
     * True for the virtual chest screens. They are not drawn as menus: the
     * plugin opens a real 36-slot chest and saves it on close.
     */
    static boolean isNativeChest(String screen) {
        return nativeKind(screen) != null;
    }

    /**
     * The native container behind a screen id, or {@code null}. The base of the
     * id decides: {@code storage} opens the chest, {@code shop_shelf} opens the
     * selling bench — both as REAL containers the client moves items in.
     */
    static ContainerKind nativeKind(String screen) {
        if (screen == null) {
            return null;
        }
        String base = screen.contains(":") ? screen.substring(0, screen.indexOf(':')) : screen;
        if (base.equals("storage") || base.equals("chest")) {
            return ContainerKind.STORAGE;
        }
        if (base.equals("shop_shelf")) {
            return ContainerKind.SHELF;
        }
        return null;
    }

    /** The only business rule that lives in the plugin: who is an admin. */
    public static boolean isAdmin(Player player) {
        return player.hasPermission(ApiClient.ADMIN_PERMISSION);
    }

    /**
     * Whether the shop is closed in this build.
     *
     * <p>The seed also turns the item into an "em breve" message, so this is the
     * second lock: a screen opened by an old menu render (a player who had the
     * chest open before the API deployed) or a `/nds` pointed at a shop
     * sub-screen still gets the honest sentence instead of a purchase. It covers
     * every shop id, including one shelf (`shop:<uuid>`) and the Forbes.
     */
    public boolean shopBlocked(String screen) {
        if (screen == null || settings.shopEnabled()) {
            return false;
        }
        // `shop` is the market, `shop:<uuid>` one shelf, `shop_shelf` the selling
        // bench, `shop_price`/`shop_buy` the keypads and `forbes` the ranking.
        // The underscore forms share the prefix with the colon forms, so one
        // `startsWith("shop")` covers every one of them.
        return screen.startsWith("shop") || screen.equals("forbes");
    }

    /**
     * The item in the player's hand, serialized for the API.
     *
     * <p>Read on the main thread (the only place it is safe) and returned as a
     * {@link Dto.ItemPayload} or {@code null} for an empty hand. An empty hand is
     * not an error: the API decides whether the click needs the item, and refuses
     * the price answer with a sentence the player understands.
     */
    @Override
    public Dto.ItemPayload heldItem(Player player) {
        ItemStack hand = player.getInventory().getItemInMainHand();
        String data = ItemCodec.encode(hand);
        if (data == null) {
            return null;
        }
        // The amount the player OFFERS is the stack size; the payload itself is
        // one unit, because the API stores bytes and quantity separately.
        return new Dto.ItemPayload(
                ItemCodec.materialOf(hand),
                ItemCodec.nameOf(hand),
                data,
                bannerPatternsOf(hand),
                hand.getAmount());
    }

    /**
     * The banner layers of the held item, in the same vanilla identifiers the
     * API's menu items use ({@code rhombus}, {@code stripe_top}...), so a
     * held banner and a rendered banner speak one dialect. Non-banners return
     * {@code null} and the API keeps the plain default.
     */
    private static List<Dto.BannerPattern> bannerPatternsOf(ItemStack hand) {
        if (!(hand.getItemMeta() instanceof BannerMeta banner)) {
            return null;
        }
        List<Pattern> layers = banner.getPatterns();
        if (layers == null || layers.isEmpty()) {
            return null;
        }
        List<Dto.BannerPattern> out = new ArrayList<>(layers.size());
        for (Pattern layer : layers) {
            PatternType type = layer.getPattern();
            String id;
            try {
                // Modern Paper: the type is keyed; `getKey().getKey()` is the
                // short vanilla identifier the menu items use (`rhombus`...).
                id = type.getKey().getKey();
            } catch (IllegalStateException | IllegalArgumentException e) {
                id = type.getIdentifier();
            }
            out.add(new Dto.BannerPattern(id, layer.getColor().name().toLowerCase(Locale.ROOT)));
        }
        return out;
    }

    /** The player as the API knows it. */
    public static Dto.Player dtoOf(Player player) {
        return new Dto.Player(player.getUniqueId().toString(), player.getName());
    }

    /** Fresh stats read for the diagnostic command. */
    public Dto.Stats readStats(org.bukkit.OfflinePlayer player) {
        return stats.read(player);
    }

    @Override
    public Dto.Stats freshStats(Player player) {
        return stats.fresh(player);
    }

    /**
     * Diagnostic: asks the API for the root screen and builds the inventory in
     * memory, logging what came out of each slot.
     *
     * <p>Most of this plugin's errors sit between "the API answered JSON" and
     * "the client drew the item": a material that does not exist in this version,
     * a head with an invalid UUID, a chest size outside the list. That path used
     * to be exercised only by a player clicking — and a player is not available at
     * 3 a.m. The operator sees in the console exactly what the player would see.
     *
     * <p>The console sender has no player permission, so the test asks as ADMIN:
     * that is the path that breaks most (derived screens, per-row items) and the
     * one the operator needs to see.
     */
    void selftest(java.util.function.Consumer<String> reply) {
        String root = settings.rootScreen();
        reply.accept("Pedindo " + root + " para " + api + " …");
        api.screen(root, new Dto.Player("00000000-0000-0000-0000-000000000000", "Teste"), true,
                        null, null, null, null, null)
                .whenComplete((render, error) -> Bukkit.getScheduler().runTask(plugin, () -> {
                    if (error != null) {
                        reply.accept(settings.errorMessage());
                        plugin.getLogger().warning("selftest failed: " + unwrap(error).getMessage());
                        return;
                    }
                    report(render);
                    reply.accept("Diagnóstico no log do servidor.");
                }));
    }

    private void report(Dto.Render render) {
        if (render == null || render.screen() == null) {
            plugin.getLogger().warning("selftest: the API answered empty.");
            return;
        }
        // Built for real: the same path as a click, without opening it for anyone.
        // An invalid material shows up as a BARRIER here before it becomes a bug
        // for a player.
        MenuHolder holder = MenuHolder.from(render);
        var inventory = Renderer.build(
                render, holder, true, Portal.isHome(render.screen()),
                Portal.isAdminSkin(render.screen()));

        int empty = 0;
        for (int slot = 0; slot < inventory.getSize(); slot++) {
            var stack = inventory.getItem(slot);
            if (stack == null) {
                empty++;
                continue;
            }
            var meta = stack.getItemMeta();
            String name = meta == null || meta.displayName() == null
                    ? "-"
                    : PlainTextComponentSerializer.plainText().serialize(meta.displayName());
            String head = meta instanceof org.bukkit.inventory.meta.SkullMeta skull
                    && skull.getPlayerProfile() != null
                    && skull.getPlayerProfile().getName() != null
                            ? " head=" + skull.getPlayerProfile().getName()
                            : "";
            // The payload path is invisible in the type: an enchanted book and a
            // plain one are both ENCHANTED_BOOK. Counting the enchantments (and
            // the potion effect, if any) is what proves the slot drew the bytes
            // the seller deposited instead of its material.
            String extra = "";
            if (meta != null && !meta.getEnchants().isEmpty()) {
                extra += " enchants=" + meta.getEnchants();
            }
            if (meta instanceof org.bukkit.inventory.meta.PotionMeta potion
                    && potion.getBasePotionType() != null) {
                extra += " potion=" + potion.getBasePotionType();
            }
            // Goes to the LOG, not only to chat: RCON closes the connection as
            // soon as the command returns, so an async reply never reaches the
            // sender. The log is the only place where it survives.
            plugin.getLogger().info(String.format("slot %2d %-26s %-20s%s%s",
                    slot, stack.getType().name(), "\"" + name + "\"", head, extra));
        }
        List<Dto.Item> items = render.items() == null ? List.of() : render.items();
        plugin.getLogger().info(String.format("OK: %s (%d slots, %d itens, %d vazios)",
                render.screen(), render.size(), items.size(), empty));
    }
}
