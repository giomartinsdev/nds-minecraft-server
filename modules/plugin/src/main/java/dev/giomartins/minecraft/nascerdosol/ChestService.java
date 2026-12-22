package dev.giomartins.minecraft.nascerdosol;

import com.google.gson.Gson;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.StandardCopyOption;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import org.bukkit.Bukkit;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.PlayerDeathEvent;
import org.bukkit.event.inventory.InventoryCloseEvent;
import org.bukkit.event.inventory.InventoryClickEvent;
import org.bukkit.event.inventory.InventoryDragEvent;
import org.bukkit.event.player.PlayerQuitEvent;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryHolder;
import org.bukkit.inventory.ItemStack;
import org.bukkit.plugin.Plugin;

/**
 * The virtual chest as a REAL chest: the player moves items with the native
 * clicks, shift-clicks and drags, and the plugin saves the whole inventory when
 * it closes.
 *
 * <p>## Why a native chest and not a menu
 *
 * <p>A menu cancels every click, so depositing meant "hold the stack, click a
 * hopper, close, reopen". The native chest lets the client move items itself, at
 * zero round trips — and the plugin is the last step, exactly like the rest of
 * custody.
 *
 * <p>## The one property that matters: an item never disappears and never
 * duplicates
 *
 * <p>Three layers, and each one covers a different failure:
 *
 * <ol>
 *   <li><b>A single transaction on save.</b> The API replaces all slots in one
 *       transaction: a failure leaves the previous chest untouched. There is no
 *       "save slot by slot" that could stop halfway.</li>
 *   <li><b>Optimistic locking by version.</b> A save carries the version it
 *       read. If another session already saved, the API answers 409 and the
 *       overwrite never happens — a replayed or duplicated client cannot clone
 *       an item by clobbering a newer chest.</li>
 *   <li><b>A disk journal.</b> If the save cannot reach the API (network, 500,
 *       server stopping), the whole snapshot is written to disk and replayed on
 *       the next open. Until that replay succeeds the chest stays locked, so the
 *       player can never open a session whose base state was never saved. The
 *       lock lives exactly as long as the journal: a save that lands deletes
 *       the journal and releases the lock, so a snapshot that was applied can
 *       never keep the chest shut.</li>
 * </ol>
 *
 * <p>## The order that avoids loss
 *
 * <p>The snapshot is read on the MAIN thread at close (the only place an
 * inventory read is safe) and only then serialized. The API is the source of
 * truth; the disk journal exists solely for the seconds when it cannot answer.
 *
 * <p>## The control row
 *
 * <p>The chest is 54 slots: 36 of content (0..35), an empty glass row as a
 * separator (36..44) and a control row at the bottom (45 "Voltar", 53
 * "Fechar", glass between them) — the same corners every menu uses.
 *
 * <p>## Why 54 and not 45
 *
 * <p>DeathChest, a plugin already on the server, decides whether an inventory is
 * ITS gui with {@code DeathChestGui.isOurGui(inv) = inv.getSize() == 45}. That is
 * a size check with no holder check, so it claimed OUR 45-slot chest: it found no
 * death-chest data for the player and cancelled every click and drag at
 * {@code EventPriority.HIGH} — after us. Deposits survived (the shift-click path
 * places the stack by hand), withdrawals never did, which is exactly what the
 * player reported. Its own gui is 27/45/54 too, but only 45 is claimed by that
 * check, so 54 is the size that keeps the two apart.
 *
 * <p>Everything below the content — the glass separator row AND the control row —
 * is plugin territory: every click and drag that touches it is cancelled,
 * shift-clicks from the player inventory are placed BY HAND into the first free
 * content slot (the vanilla destination would be the whole top inventory, glass
 * included), and {@link #slotsOf} stops at 36 so the glass can never become a
 * saved item. "Voltar" closes, saves and only then opens the menu — an unsaved
 * chest must not be left behind.
 *
 * <p>## Why the separator is guarded like the buttons
 *
 * <p>It is drawn as glass panes, but to the client they are ordinary slots. A
 * click, a shift-click or a number key there handed the player a pane, and — once
 * the pane was gone — left a hole below {@link #CONTENT} where anything put by
 * mistake was never saved: the chest closed and the item was gone. The guard
 * covers the whole decoration, not just the two buttons.
 */
final class ChestService implements Listener {

    /** Content slots: the same grid as the API, 36 slots, 4 rows. */
    static final int CONTENT = 36;
    /** What the player sees: the content PLUS the glass gap and the control row. */
    static final int SIZE = 54;
    /** The buttons row: "Voltar" and "Fechar" plus filler between them. */
    static final int CONTROL_ROW = 45;
    /** "Voltar": the first slot of the control row, the same corner every menu uses. */
    static final int BACK_SLOT = CONTROL_ROW;
    /** "Fechar": the last slot, the same corner every menu uses. */
    static final int CLOSE_SLOT = SIZE - 1;

    /**
     * The two native containers. Both are the same mechanism — fetch on open,
     * save the whole inventory on close, optimistic version, disk journal —
     * over different API paths and different titles.
     */
    enum Kind {
        /** The virtual chest: {@code /v1/storage}. */
        STORAGE("/v1/storage", "/v1/storage/sync", "&d&lBaú virtual", "", "baú", "refresh_chest"),
        /** The selling bench: {@code /v1/shelf}. */
        SHELF("/v1/shelf", "/v1/shelf/sync", "&6&lPrateleira de venda", "-shelf", "prateleira", "refresh_shelf");

        final String getPath;
        final String syncPath;
        final String title;
        /** Journal file suffix. Storage keeps the original name (old journals). */
        final String journalSuffix;
        /** The word the messages use. */
        final String label;
        /**
         * The player command that un-sticks this container. Every "something is
         * pending" message names it, so the player never has to find an admin.
         */
        final String refreshCommand;

        Kind(String getPath, String syncPath, String title, String journalSuffix, String label,
             String refreshCommand) {
            this.getPath = getPath;
            this.syncPath = syncPath;
            this.title = title;
            this.journalSuffix = journalSuffix;
            this.label = label;
            this.refreshCommand = refreshCommand;
        }
    }

    private static final Gson GSON = new Gson();

    private final Plugin plugin;
    private final ApiClient api;
    /** The runtime icon overrides, cached; null keeps the plain default. */
    private final IconCache icons;
    private final Path journalDir;
    /** Players whose save is in flight: a second open would race the first. */
    private final Set<UUID> saving = new HashSet<>();
    /**
     * Containers whose OPEN is in flight — one per player and kind.
     *
     * <p>Why this exists: every {@link #open} fetches the container and builds a
     * {@link Holder} carrying THAT version. Two opens racing (a Bedrock
     * double-tap on the menu button, the menu and the backpack at once) build
     * two holders at the SAME version. The first to close saves and advances
     * the version; the second saves with the old one and is refused with 409 —
     * then the journal is written and the chest locks until an admin clears it.
     * Noub_047 hit exactly this on 2026-12-09 (v130 -> v131, then a v130 save
     * refused ten seconds later), which is what "meu baú bugou de novo" is.
     *
     * <p>The guard is per CONTAINER, not per player: a slow chest fetch must
     * never block the selling bench, and it must never block another player.
     */
    private final Opens opening = new Opens();
    /**
     * Locked CONTAINERS — one per player and kind — and the rule that decides
     * whether a lock still means anything (see {@link Locks}).
     *
     * <p>Why not just the player: a pending chest journal does not make the
     * selling bench unsavable. Keying by player alone blocked both containers of a
     * player over a conflict in one of them, which turned one stuck journal into
     * two.
     */
    private final Locks locks = new Locks();
    /** Server going down: saves go straight to the journal, never to the network. */
    private boolean stopping;
    /**
     * Opens a MENU screen after a "Voltar" click, once the chest is saved. The
     * wiring runs at enable ({@code session::open}) because the session does not
     * exist when this service is built — and neither object can own the other.
     */
    private java.util.function.BiConsumer<Player, String> backOpener;

    ChestService(Plugin plugin, ApiClient api, Path journalDir, IconCache icons) {
        this.plugin = plugin;
        this.api = api;
        this.icons = icons;
        this.journalDir = journalDir;
    }

    /** Wires the menu opener the "Voltar" button uses. Runs once at enable. */
    void backOpener(java.util.function.BiConsumer<Player, String> opener) {
        this.backOpener = opener;
    }

    /* --------------------------------------------------------------- open */

    /**
     * Opens the native container for a player. Runs on the main thread; the
     * fetch is async and the inventory is built when the answer arrives.
     */
    void open(Player player, Kind kind) {
        UUID id = player.getUniqueId();
        if (saving.contains(id)) {
            ActionBar.send(plugin, player, Renderer.text("&eSeu " + kind.label + " está salvando agora. Tente de novo em instantes."));
            return;
        }
        // A container that is ALREADY open is one holder at one version. Opening
        // the same container again would fetch the same version and, through the
        // implicit close of the first inventory, race two saves: the losing one
        // is a 409 by construction. The player closes first; that close save
        // advances the version, and the next open fetches what it produced.
        //
        // This is the other half of the in-flight guard below: `opening` stops
        // the double-tap while the fetch runs, this stops the second window
        // while the first one is being used.
        Holder alreadyOpen = openHolderOf(player);
        if (blocksSecondOpen(alreadyOpen == null ? null : alreadyOpen.kind, kind)) {
            ActionBar.send(plugin, player, Renderer.text("&eO seu " + kind.label + " já está aberto. "
                    + "Feche-o antes de abrir de novo."));
            return;
        }
        // The lock and its journal are two halves of one fact. A lock whose
        // journal is gone protects nothing — the save that lands deletes the
        // journal — so asking `blocks` also drops it. Without that, a save that
        // landed after a failed one (the quit save) left the chest shut until a
        // restart or an admin, with no file for the admin to find.
        //
        // Checked BEFORE taking the open guard: a refused open has no fetch to
        // release it, and taking the guard first would leave the container
        // marked in flight forever.
        boolean wasLocked = locks.held(id, kind);
        if (locks.blocks(id, kind, journalExists(id, kind))) {
            ActionBar.send(plugin, player, Renderer.text("&cSeu " + kind.label + " tem uma alteração que ainda não foi salva. "
                    + "Use &f/nds " + kind.refreshCommand + "&c."));
            return;
        }
        if (wasLocked) {
            plugin.getLogger().info(kind.label + " lock of " + player.getName()
                    + " had no journal left; released before opening");
        }
        // A second open while the FIRST is still fetching would build a second
        // holder at the same version — the losing save of the race is a 409 by
        // construction. The guard is released when the fetch finishes, on both
        // the success and the failure path.
        if (!opening.begin(id, kind)) {
            return;
        }
        replayPending(player, kind, () -> fetch(player, kind));
    }

    private void fetch(Player player, Kind kind) {
        api.nativeContainer(kind, MenuSession.dtoOf(player))
                .whenComplete((chest, error) -> Bukkit.getScheduler().runTask(plugin, () -> {
                    // The open is no longer in flight: the player may try again
                    // (on failure) or close and reopen (on success).
                    opening.end(player.getUniqueId(), kind);
                    if (!player.isOnline()) {
                        return;
                    }
                    if (error != null) {
                        ActionBar.send(plugin, player, Renderer.text("&cO " + kind.label + " está indisponível agora. Tente de novo."));
                        plugin.getLogger().warning(kind.label + " open failed for " + player.getName()
                                + ": " + unwrap(error).getMessage());
                        return;
                    }
                    Inventory inventory = build(chest, player, kind);
                    player.openInventory(inventory);
                    // The look must never delay the open, but it must not stay
                    // stale either: the fresh overrides land right after, and
                    // if the "Voltar" they describe differs, the open chest is
                    // redrawn on the spot.
                    icons.refreshThen(() -> redrawBackIfOpen(player, inventory));
                }));
    }

    /**
     * Redraws the "Voltar" of an OPEN chest when the overrides change under
     * it. The player may have closed it (or moved on) while the fetch ran, so
     * the redraw is guarded: only the inventory actually on top gets touched.
     */
    private void redrawBackIfOpen(Player player, Inventory inventory) {
        if (!player.isOnline() || !player.getOpenInventory().getTopInventory().equals(inventory)) {
            return;
        }
        ItemStack fresh = backIcon();
        if (!fresh.equals(inventory.getItem(BACK_SLOT))) {
            inventory.setItem(BACK_SLOT, fresh);
        }
    }

    private Inventory build(Dto.NativeChest chest, Player player, Kind kind) {
        List<Dto.NativeSlot> slots = chest.slots() == null ? List.of() : chest.slots();
        Holder holder = new Holder(player.getUniqueId(), player.getName(), kind, chest.version(), "");
        Inventory inventory = Bukkit.createInventory(holder, SIZE, Renderer.text(kind.title));
        holder.attach(inventory);

        // Reserve the position of every row the API already uses BEFORE placing
        // overflow stacks, so a split row never collides with another row.
        Set<Integer> occupied = new HashSet<>();
        for (Dto.NativeSlot slot : slots) {
            if (slot.slot() >= 0 && slot.slot() < CONTENT) {
                occupied.add(slot.slot());
            }
        }
        List<Dto.NativeSlot> ordered = new ArrayList<>(slots);
        ordered.sort(java.util.Comparator.comparingInt(Dto.NativeSlot::slot));
        for (Dto.NativeSlot slot : ordered) {
            if (slot.slot() < 0 || slot.slot() >= CONTENT) {
                continue;
            }
            ItemStack unit = ItemCodec.decode(slot.data());
            if (unit == null) {
                // A row this server version cannot read: keep the slot EMPTY rather
                // than drawing a barrier the player would then save as an item.
                plugin.getLogger().warning(kind.label + " slot " + slot.slot() + " of " + player.getName()
                        + " has an unreadable payload; left empty");
                continue;
            }
            int maxStack = Math.max(1, unit.getMaxStackSize());
            List<Integer> chunks = displayStacks(slot.qty(), maxStack);
            unit.setAmount(chunks.get(0));
            inventory.setItem(slot.slot(), unit);
            if (chunks.size() <= 1) {
                continue;
            }
            // A grouped shelf row can hold up to 192 units while a vanilla slot
            // shows at most 64. Split the overflow into REAL visible stacks in
            // free content slots (128 shows as 64 + 64) so the player sees the
            // whole lot, not a misleading "64"; the holder remembers which
            // display slots belong to the row so saving recombines them into
            // the single API row. Only when the chest has no free slot does the
            // rest hide behind the original slot (still never truncated).
            List<Integer> displaySlots = new ArrayList<>();
            displaySlots.add(slot.slot());
            int rest = 0;
            for (int i = 1; i < chunks.size(); i++) {
                int chunk = chunks.get(i);
                int free = firstFreeContent(occupied);
                if (free < 0) {
                    rest += chunk;
                    continue;
                }
                ItemStack extra = unit.clone();
                extra.setAmount(chunk);
                inventory.setItem(free, extra);
                occupied.add(free);
                displaySlots.add(free);
            }
            if (rest > 0) {
                // No free slot for the rest: keep it behind the original slot
                // (the click/drag guards below protect this hidden part).
                holder.hide(slot.slot(), new Dto.NativeSlot(
                        slot.slot(), slot.material(), slot.name(), slot.data(), rest));
            }
            holder.group(new DisplayGroup(slot.slot(), slot.material(), slot.name(), slot.data(), displaySlots));
        }
        drawControlRow(inventory);
        holder.openedSnapshot = canonical(slotsOf(inventory, holder));
        return inventory;
    }

    /**
     * The visible stacks one row becomes, each at most the item's max stack.
     * 128 cod (max 64) becomes [64, 64], so the shelf chest shows two packs
     * instead of one misleading "64". Never loses a unit.
     */
    static List<Integer> displayStacks(int qty, int maxStack) {
        List<Integer> stacks = new ArrayList<>();
        if (qty <= 0) {
            stacks.add(1);
            return stacks;
        }
        int max = Math.max(1, maxStack);
        int left = qty;
        while (left > 0) {
            int chunk = Math.min(left, max);
            stacks.add(chunk);
            left -= chunk;
        }
        return stacks;
    }

    /** First content slot not used by any API row or overflow stack, or -1. */
    private static int firstFreeContent(Set<Integer> occupied) {
        for (int i = 0; i < CONTENT; i++) {
            if (!occupied.contains(i)) {
                return i;
            }
        }
        return -1;
    }

    private static final List<Dto.BannerPattern> BACK_PATTERNS = List.of(
            new Dto.BannerPattern("rhombus", "white"),
            new Dto.BannerPattern("half_vertical_right", "black"),
            new Dto.BannerPattern("border", "black"));

    private static final List<Dto.BannerPattern> CLOSE_PATTERNS = List.of(
            new Dto.BannerPattern("cross", "red"),
            new Dto.BannerPattern("border", "black"));

    /**
     * The control row is not data: it is drawn on EVERY open over slots the save
     * never reads ({@code slotsOf} stops at {@link #CONTENT}), so the glass and
     * the banner can never become items.
     */
    private void drawControlRow(Inventory inventory) {
        ItemStack glass = new ItemStack(org.bukkit.Material.GRAY_STAINED_GLASS_PANE);
        var meta = glass.getItemMeta();
        meta.displayName(Renderer.text(" ").decoration(net.kyori.adventure.text.format.TextDecoration.ITALIC, false));
        glass.setItemMeta(meta);
        // Everything below the content is decoration: the empty row that keeps the
        // control row out of reach of a drag, then the buttons themselves.
        for (int slot = CONTENT; slot < CLOSE_SLOT; slot++) {
            inventory.setItem(slot, glass);
        }
        inventory.setItem(CLOSE_SLOT, closeIcon());
        inventory.setItem(BACK_SLOT, backIcon());
    }

    /**
     * "Fechar" of the native chest: the same promise the menus make — save and
     * close, no navigation. Without it the chest was the only screen with a
     * single button, and closing meant "Voltar" plus backing out of the menu.
     */
    private ItemStack closeIcon() {
        Dto.IconOverride override = icons.get("close");
        String material = override == null ? null : override.material();
        List<Dto.BannerPattern> patterns = override == null ? CLOSE_PATTERNS : override.bannerPatterns();
        if (material == null || material.isBlank() || material.equalsIgnoreCase("AIR")) {
            material = "BLACK_BANNER";
            patterns = CLOSE_PATTERNS;
        }
        return Renderer.stack(new Dto.Item(
                CLOSE_SLOT,
                "chest.close",
                material,
                "&cFechar",
                List.of("&7Salva e fecha."),
                1,
                false,
                patterns,
                null,
                null,
                null));
    }

    /**
     * "Voltar" of the native chest follows the runtime editor: the {@code back}
     * override replaces material and banner layers exactly like the menu kernel
     * does for every screen. No override, an unreadable material or a malformed
     * payload = the default black banner, never a broken row.
     */
    private ItemStack backIcon() {
        Dto.IconOverride override = icons.get("back");
        String material = override == null ? null : override.material();
        List<Dto.BannerPattern> patterns =
                override == null ? BACK_PATTERNS : override.bannerPatterns();
        // Blank or AIR would render an EMPTY slot — the Voltar leaves the
        // screen while its click keeps working. The API already refuses those;
        // this is the last barrier, and it costs one comparison.
        if (material == null || material.isBlank() || material.equalsIgnoreCase("AIR")) {
            material = "BLACK_BANNER";
            patterns = BACK_PATTERNS;
        }
        return Renderer.stack(new Dto.Item(
                BACK_SLOT,
                "chest.back",
                material,
                "&cVoltar",
                List.of("&7Salva e volta ao menu."),
                1,
                false,
                patterns,
                null,
                null,
                null));
    }

    /* -------------------------------------------------------------- close */

    @EventHandler(priority = EventPriority.MONITOR)
    public void onClose(InventoryCloseEvent event) {
        if (!(event.getPlayer() instanceof Player player)) {
            return;
        }
        Holder holder = holderOf(event.getInventory());
        if (holder == null) {
            return;
        }
        save(player, holder, event.getInventory(), null);
    }

    /* -------------------------------------------------------------- clicks */

    /**
     * Is this raw slot plugin furniture — decoration drawn by {@link
     * #drawControlRow}?
     *
     * <p>ONE definition on purpose: the click guard and the drag guard used to
     * name {@link #CONTROL_ROW} separately, so the separator row slipped between
     * them. Raw slots above {@link #SIZE} belong to the player's inventory and
     * are none of this method's business.
     */
    static boolean isFurniture(int rawSlot) {
        return rawSlot >= CONTENT && rawSlot < SIZE;
    }

    /**
     * The decoration is plugin territory. Content clicks pass untouched — the
     * whole point of a native chest is that the client moves items itself — but
     * anything that would move an item ONTO or OFF the glass or the buttons is
     * cancelled and handled by hand.
     */
    @EventHandler(priority = EventPriority.NORMAL, ignoreCancelled = true)
    public void onClick(InventoryClickEvent event) {
        if (!(event.getWhoClicked() instanceof Player player)) {
            return;
        }
        Holder holder = holderOf(event.getView().getTopInventory());
        if (holder == null) {
            return;
        }
        int raw = event.getRawSlot();
        if (isFurniture(raw)) {
            // Glass, Voltar or Fechar: nothing the player picks up, ever.
            event.setCancelled(true);
            if (raw == BACK_SLOT) {
                back(player, holder);
            } else if (raw == CLOSE_SLOT) {
                close(player);
            }
            return;
        }
        // A hidden part of an aggregated shelf row lives behind this slot.
        // Removing the visible stack is how a withdrawal happens, but putting
        // a DIFFERENT item in its place would make the hidden units collide
        // with it when the snapshot is rebuilt. The guard keeps the slot
        // empty-or-same only; taking the visible stack is untouched.
        if (raw >= 0 && raw < CONTENT && holder.hiddenAt(raw) != null) {
            Dto.NativeSlot hidden = holder.hiddenAt(raw);
            ItemStack cursor = event.getCursor();
            if (cursor != null && !cursor.getType().isAir() && !matchesHidden(cursor, hidden)) {
                event.setCancelled(true);
                return;
            }
            if (event.getClick() == org.bukkit.event.inventory.ClickType.NUMBER_KEY) {
                int button = event.getHotbarButton();
                ItemStack hotbar = button >= 0 ? event.getView().getBottomInventory().getItem(button) : null;
                if (hotbar != null && !hotbar.getType().isAir() && !matchesHidden(hotbar, hidden)) {
                    event.setCancelled(true);
                    return;
                }
            }
            if (event.getClick() == org.bukkit.event.inventory.ClickType.SWAP_OFFHAND) {
                ItemStack offhand = player.getInventory().getItemInOffHand();
                if (offhand != null && !offhand.getType().isAir() && !matchesHidden(offhand, hidden)) {
                    event.setCancelled(true);
                    return;
                }
            }
        }
        // A shift-click from the player inventory lets the CLIENT choose the
        // destination: it fills the whole top inventory, control row included.
        // Cancelled and placed by hand instead — content slots only.
        //
        // Ctrl+click arrives as CONTROL_DROP (it is the "drop the whole stack"
        // gesture). Inside a virtual chest that is never what the player wants:
        // from the player inventory it would drop the stack into the world
        // instead of the chest, and from the chest it would throw away coins
        // worth of items. So it is redirected to the same merge-first deposit,
        // and a CONTROL_DROP on a content slot is a no-op.
        if (event.getClick() == org.bukkit.event.inventory.ClickType.CONTROL_DROP) {
            event.setCancelled(true);
            if (event.getClickedInventory() != null
                    && event.getClickedInventory().equals(event.getView().getBottomInventory())) {
                placeInChest(event, holder);
            }
            return;
        }
        if (event.getClick().isShiftClick() && event.getClickedInventory() != null
                && event.getClickedInventory().equals(event.getView().getBottomInventory())) {
            event.setCancelled(true);
            placeInChest(event, holder);
            return;
        }
        // The double-click gather pulls every stack MATCHING THE CURSOR (or the
        // clicked one when the hand is empty) out of BOTH inventories. Cancelling
        // it unconditionally killed a legitimate gather — the click "blinked"
        // and nothing ever left the chest. Only the control row's glass is
        // actually dangerous, and a gather can only reach glass when the cursor
        // or the clicked slot IS glass, so that is the whole guard.
        if (event.getClick() == org.bukkit.event.inventory.ClickType.DOUBLE_CLICK) {
            ItemStack cursor = event.getCursor();
            ItemStack clicked = event.getCurrentItem();
            boolean glass = (cursor != null && cursor.getType() == org.bukkit.Material.GRAY_STAINED_GLASS_PANE)
                    || (clicked != null && clicked.getType() == org.bukkit.Material.GRAY_STAINED_GLASS_PANE);
            if (glass) {
                event.setCancelled(true);
            }
        }
    }

    /**
     * Moves the shift-clicked (or ctrl-clicked) stack into the chest, MERGING
     * into an existing similar stack before using a free slot.
     *
     * <p>## Why merging first
     *
     * <p>The first version only looked for a free CONTENT slot. With a chest
     * that already held a half stack of the same item, the quick-move parked the
     * new stack in the next empty slot instead of completing the one that was
     * there — the player saw two partial stacks and read it as "não stacka".
     * Vanilla merges on a quick-move, so the hand-rolled version has to as well.
     *
     * <p>The remainder (when the matching stacks fill up, or the chest is full)
     * stays in the source slot: the click is cancelled, so vanilla must not see
     * a half-move and snap it back.
     */
    private static void placeInChest(InventoryClickEvent event, Holder holder) {
        ItemStack stack = event.getCurrentItem();
        if (stack == null || stack.getType().isAir()) {
            return;
        }
        Inventory top = event.getView().getTopInventory();
        int remaining = stack.getAmount();
        int maxStack = Math.min(stack.getMaxStackSize(), top.getMaxStackSize());

        // 0) A slot whose visible stack was taken may still hold hidden units.
        //    It is not "free" for a different item, but the same item can go
        //    back on top of the hidden part.
        for (int slot = 0; slot < CONTENT && remaining > 0; slot++) {
            Dto.NativeSlot hidden = holder == null ? null : holder.hiddenAt(slot);
            if (hidden == null || !matchesHidden(stack, hidden)) {
                continue;
            }
            ItemStack there = top.getItem(slot);
            if (there != null && !there.getType().isAir()) {
                continue;
            }
            int moved = Math.min(maxStack, remaining);
            ItemStack placed = stack.clone();
            placed.setAmount(moved);
            top.setItem(slot, placed);
            remaining -= moved;
        }

        // 1) Complete the matching stacks already in the chest.
        for (int slot = 0; slot < CONTENT && remaining > 0; slot++) {
            ItemStack there = top.getItem(slot);
            if (there == null || there.getType().isAir() || !there.isSimilar(stack)) {
                continue;
            }
            int space = maxStack - there.getAmount();
            if (space <= 0) {
                continue;
            }
            int moved = Math.min(space, remaining);
            ItemStack merged = there.clone();
            merged.setAmount(there.getAmount() + moved);
            top.setItem(slot, merged);
            remaining -= moved;
        }

        // 2) What did not fit goes into the first free slots, in stack-sized
        //    chunks (a 64 + 64 drop in a chest with two free slots must land as
        //    two full stacks, not one impossible 128-item stack). Slots with
        //    hidden units are never taken for a different item.
        for (int slot = 0; slot < CONTENT && remaining > 0; slot++) {
            ItemStack there = top.getItem(slot);
            if (there != null && !there.getType().isAir()) {
                continue;
            }
            if (holder != null && holder.hiddenAt(slot) != null) {
                continue;
            }
            int moved = Math.min(maxStack, remaining);
            ItemStack placed = stack.clone();
            placed.setAmount(moved);
            top.setItem(slot, placed);
            remaining -= moved;
        }

        // 3) Leave the remainder in hand: null clears the source slot, a partial
        //    stack keeps the units that had nowhere to go.
        if (remaining <= 0) {
            event.setCurrentItem(null);
        } else {
            ItemStack rest = stack.clone();
            rest.setAmount(remaining);
            event.setCurrentItem(rest);
        }
    }

    /**
     * The decoration is plugin territory for drags too — and a sweep from the
     * player's inventory into the content can reach it, since the decorative rows
     * sit BELOW the content. Cancelling the whole gesture used to kill the drag
     * entirely (the stack snapped back; ctrl-click survived because a click is
     * not a sweep). So a drag that touches the decoration is cancelled and
     * REPLAYED by hand with those slots stripped out — exactly the pattern the
     * {@link InventoryDragEvent} javadoc prescribes ("this event should be
     * cancelled and the changes applied"). The player gets the move he asked for
     * and the row keeps its buttons.
     */
    @EventHandler(priority = EventPriority.NORMAL, ignoreCancelled = true)
    public void onDrag(InventoryDragEvent event) {
        Holder holder = holderOf(event.getView().getTopInventory());
        if (holder == null) {
            return;
        }
        // A drag must not replace the visible part of a hidden row with a
        // different item (see the click guard for the full reasoning).
        for (Map.Entry<Integer, ItemStack> e : event.getNewItems().entrySet()) {
            int raw = e.getKey();
            if (raw < 0 || raw >= CONTENT) {
                continue;
            }
            Dto.NativeSlot hidden = holder.hiddenAt(raw);
            if (hidden == null) {
                continue;
            }
            ItemStack item = e.getValue();
            if (item != null && !item.getType().isAir() && !matchesHidden(item, hidden)) {
                event.setCancelled(true);
                return;
            }
        }
        boolean touchesFurniture = false;
        for (int raw : event.getRawSlots()) {
            if (isFurniture(raw)) {
                touchesFurniture = true;
                break;
            }
        }
        if (!touchesFurniture) {
            // Content-only or player-inventory-only drag: vanilla applies it
            // and the close saves it.
            return;
        }
        event.setCancelled(true);
        Inventory top = event.getView().getTopInventory();
        Inventory bottom = event.getView().getBottomInventory();
        int given = 0;
        for (Map.Entry<Integer, ItemStack> e : event.getNewItems().entrySet()) {
            int raw = e.getKey();
            ItemStack item = e.getValue();
            // CONTENT..SIZE: the decoration is never filled by a drag.
            if (isFurniture(raw)) {
                continue;
            }
            // getNewItems() carries the slot's TOTAL after the drag, not what the
            // drag added there. Summing the total made `given` grow past the
            // cursor (a 10-unit slot counts 10 for a single unit moved), the
            // remainder went negative and the cursor was emptied — the player
            // silently lost the stack he was still holding.
            ItemStack before = raw < SIZE ? top.getItem(raw) : bottom.getItem(raw - SIZE);
            int beforeAmount = before == null || before.getType().isAir() ? 0 : before.getAmount();
            int afterAmount = item == null || item.getType().isAir() ? 0 : item.getAmount();
            given += Math.max(0, afterAmount - beforeAmount);
            if (raw < SIZE) {
                top.setItem(raw, item);
            } else {
                bottom.setItem(raw - SIZE, item);
            }
        }
        // The replayed drag gave `given` units away; the cursor keeps the rest.
        // setCursor is the event's own hook — it lands with the slot updates.
        // A drag always starts with a stack in the hand (vanilla never drags
        // from an empty cursor), so the remainder can be clamped, never nulled:
        // nulling it on a rounding slip dropped what the player was holding.
        ItemStack cursor = event.getOldCursor().clone();
        int left = Math.max(0, cursor.getAmount() - given);
        if (left > 0) {
            cursor.setAmount(left);
            event.setCursor(cursor);
        } else {
            event.setCursor(null);
        }
    }

    /* --------------------------------------------------------------- back */

    /**
     * "Voltar": close, save, THEN open the menu the chest came from. The order
     * is the whole point — the plugin must not leave a chest whose moves are
     * still in flight, and the menu must not open before the save answered,
     * or the "salvando" guard would refuse the next chest open.
     */
    private void back(Player player, Holder holder) {
        UUID id = player.getUniqueId();
        String screen = holder.kind == Kind.STORAGE ? Portal.PLAYER : "shop:" + player.getUniqueId();
        List<Dto.NativeSlot> slots = slotsOf(holder.getInventory(), holder);
        boolean changed = !canonical(slots).equals(holder.openedSnapshot);

        if (changed) {
            // The save starts NOW, before the close event can start a second
            // one: the {@code saving} guard makes the close-time save a no-op,
            // and the menu opens on the callback, after the API answered.
            save(player, holder, holder.getInventory(), () -> backOpener.accept(player, screen));
        }
        // Closing INSIDE a click event can glitch the client; one tick later it
        // never does. The save completion task is enqueued AFTER this one, so
        // the close always happens before the menu opens.
        Bukkit.getScheduler().runTask(plugin, () -> {
            if (!player.isOnline()) {
                return;
            }
            player.closeInventory();
            if (!changed) {
                // Nothing to save: no request in flight, the menu can open at
                // once.
                backOpener.accept(player, screen);
            }
            // A failed save does NOT open the menu: the message explains why,
            // and the chest stays locked (see {@code save}).
        });
    }

    /**
     * "Fechar": close and save, no navigation. The save is the close event's own
     * job, so all this does is dismiss the chest — but it must NOT open the menu
     * the way "Voltar" does, or the button would lie about what it does.
     */
    private void close(Player player) {
        Bukkit.getScheduler().runTask(plugin, () -> {
            if (player.isOnline()) {
                player.closeInventory();
            }
        });
    }

    @EventHandler
    public void onQuit(PlayerQuitEvent event) {
        Player player = event.getPlayer();
        Holder holder = openHolderOf(player);
        if (holder != null) {
            // The close handler may not run on a quit: save explicitly from the
            // last known inventory state.
            save(player, holder, holder.getInventory(), null);
        }
    }

    @EventHandler
    public void onDeath(PlayerDeathEvent event) {
        Holder holder = openHolderOf(event.getEntity());
        if (holder != null) {
            event.getEntity().closeInventory();
        }
    }

    /** On shutdown there is no time to reach the API: write the journal and go. */
    void flushAll() {
        stopping = true;
        for (Player player : Bukkit.getOnlinePlayers()) {
            Holder holder = openHolderOf(player);
            if (holder != null) {
                List<Dto.NativeSlot> slots = slotsOf(holder.getInventory(), holder);
                if (!canonical(slots).equals(holder.openedSnapshot)) {
                    writeJournal(holder, slots);
                }
                // The close event that follows must not try the network.
                player.closeInventory();
            }
        }
    }

    private void save(Player player, Holder holder, Inventory inventory, Runnable after) {
        UUID id = player.getUniqueId();
        if (inventory == null) {
            return;
        }
        // A save is already in flight (started by "Voltar"): the close event
        // that follows carries the SAME snapshot — a second request would only
        // race the first for the version.
        if (saving.contains(id)) {
            return;
        }
        List<Dto.NativeSlot> slots = slotsOf(inventory, holder);
        String current = canonical(slots);
        if (current.equals(holder.openedSnapshot)) {
            return; // nothing moved: no request, no journal
        }
        if (stopping) {
            writeJournal(holder, slots);
            return;
        }
        saving.add(id);
        api.syncNativeContainer(holder.kind, new Dto.NativeSync(
                        MenuSession.dtoOf(player), holder.version, slots))
                .whenComplete((result, error) -> Bukkit.getScheduler().runTask(plugin, () -> {
                    saving.remove(id);
                    if (error == null) {
                        holder.version = result.version();
                        holder.openedSnapshot = current;
                        clearJournal(id, holder.kind);
                        // The API now holds this exact inventory, so any lock
                        // from an earlier failed save is obsolete — the quit save
                        // after a failed close is the case that used to leave the
                        // chest locked with no journal behind it.
                        locks.release(id, holder.kind);
                        if (after != null) {
                            after.run();
                        }
                        return;
                    }
                    // The save did not happen: keep the bytes on disk so the next
                    // open replays them. The chest stays locked until it works.
                    boolean journalled = writeJournal(holder, slots);
                    if (journalled) {
                        // The snapshot is safe on disk: the lock is droppable as
                        // soon as that journal is gone (see Locks.blocks).
                        locks.hold(id, holder.kind);
                    } else {
                        // The disk failed too, so there is nothing to replay. The
                        // only thing keeping the player from reopening onto stale
                        // API data is this in-memory lock; it must survive until
                        // an admin looks (Locks.holdHard never auto-drops).
                        locks.holdHard(id, holder.kind);
                    }
                    plugin.getLogger().severe(holder.kind.label + " save failed for " + player.getName()
                            + ": " + unwrap(error).getMessage() + " — snapshot journalled");
                    if (player.isOnline()) {
                        ActionBar.send(plugin, player, Renderer.text(
                                "&cNão foi possível salvar seu " + holder.kind.label + " agora. Nada foi perdido: "
                                        + "as alterações ficarão guardadas até o servidor conseguir salvar."));
                    }
                }));
    }

    /* ------------------------------------------------------------ journal */

    /** Whether this container's journal is on disk — the only proof a lock protects anything. */
    private boolean journalExists(UUID id, Kind kind) {
        return Files.exists(journalDir.resolve(id + kind.journalSuffix + ".json"));
    }

    /**
     * `/nds refresh_chest` (and `refresh_shelf`): the player's own way out of a
     * stuck container, without an admin.
     *
     * <p>## Why this is safe to be self-service
     *
     * <p>A second open of the same container is refused ({@link #open}), so a
     * journal can no longer be a competing window. It is either the newest state
     * (the save failed on the network) or an already-applied save whose answer
     * was lost. The command therefore REPLAYS first — that is what preserves the
     * player's moves. Only when the API proves the snapshot is from an older
     * session (409 with different content, the residue of a conflict from before
     * the guard) does it fall back to discarding it, and it says so out loud.
     *
     * <p>A transient network failure never discards: the journal and the lock
     * stay, and the player can try again.
     *
     * <p>Returns the sentence to show right away; the asynchronous paths send
     * their own when they finish.
     */
    String refresh(Player player, Kind kind) {
        UUID id = player.getUniqueId();
        if (saving.contains(id)) {
            return "&eSeu " + kind.label + " está salvando agora. Tente de novo em instantes.";
        }
        Holder open = openHolderOf(player);
        if (blocksSecondOpen(open == null ? null : open.kind, kind)) {
            return "&eFeche o seu " + kind.label + " primeiro e use &f/nds "
                    + kind.refreshCommand + "&e de novo.";
        }
        if (!opening.begin(id, kind)) {
            return "&eO seu " + kind.label + " está abrindo agora. Aguarde um instante.";
        }
        // No journal means there is nothing to replay: the last save IS the
        // state. An in-memory lock can outlive its file (the save failed and the
        // disk refused the journal), and this is the player's way to drop it.
        if (!journalExists(id, kind)) {
            boolean wasLocked = locks.held(id, kind);
            locks.release(id, kind);
            if (wasLocked) {
                plugin.getLogger().warning(kind.label + " lock of " + player.getName()
                        + " released by /nds " + kind.refreshCommand + " with no journal; only the last save remains");
            }
            fetch(player, kind);
            return "&eRecarregando o seu " + kind.label + " do último save...";
        }
        replayPending(player, kind, () -> fetch(player, kind), true);
        return "&eConferindo a alteração pendente do seu " + kind.label + " com o servidor...";
    }

    /** Replays a pending journal before opening. {@code next} runs only on success. */
    private void replayPending(Player player, Kind kind, Runnable next) {
        replayPending(player, kind, next, false);
    }

    /**
     * @param recover when true, a snapshot that can NEVER be applied (unreadable,
     *                or a 409 whose stored content is different) is discarded
     *                instead of locking the container for an admin — the
     *                `/nds refresh_*` path. A transient error still keeps it.
     */
    private void replayPending(Player player, Kind kind, Runnable next, boolean recover) {
        UUID id = player.getUniqueId();
        Path file = journalDir.resolve(id + kind.journalSuffix + ".json");
        if (!Files.exists(file)) {
            next.run();
            return;
        }
        Dto.NativeSync pending;
        try {
            pending = GSON.fromJson(Files.readString(file), Dto.NativeSync.class);
        } catch (IOException | RuntimeException e) {
            plugin.getLogger().severe("unreadable " + kind.label + " journal for " + player.getName() + ": " + e);
            if (recover) {
                // Nothing to recover: the bytes cannot be applied. Say it and
                // reload the last save instead of pointing at an admin.
                clearJournal(id, kind);
                locks.release(id, kind);
                if (player.isOnline()) {
                    ActionBar.send(plugin, player, Renderer.text("&eA alteração pendente do seu " + kind.label
                            + " não pôde ser lida. Recarreguei o último save."));
                }
                next.run();
                return;
            }
            locks.hold(id, kind);
            opening.end(id, kind);
            ActionBar.send(plugin, player, Renderer.text("&cSeu " + kind.label + " tem uma alteração que não pôde ser lida. "
                    + "Use &f/nds " + kind.refreshCommand + "&c."));
            return;
        }
        api.syncNativeContainer(kind, pending).whenComplete((result, error) -> Bukkit.getScheduler().runTask(plugin, () -> {
            if (error == null) {
                clearJournal(id, kind);
                locks.release(id, kind);
                next.run();
                return;
            }
            int status = error instanceof java.util.concurrent.CompletionException ce
                    && ce.getCause() instanceof ApiException ae ? ae.status() : 0;
            if (status == 409) {
                adoptIfAlreadyApplied(player, kind, id, pending, next, recover);
                return;
            }
            // Not a version conflict: we cannot tell what the API holds, so keep
            // the journal, lock the chest, and let the player retry.
            locks.hold(id, kind);
            opening.end(id, kind);
            plugin.getLogger().severe(kind.label + " journal replay refused for " + player.getName()
                    + " (status " + status + "); stays locked");
            if (player.isOnline()) {
                ActionBar.send(plugin, player, Renderer.text("&cSeu " + kind.label + " tem uma alteração pendente que não pôde "
                        + "ser salva. Use &f/nds " + kind.refreshCommand + "&c para tentar de novo."));
            }
        }));
    }

    /**
     * A 409 on replay means a newer version already exists, so our snapshot was
     * NOT applied. Usually the newer version IS ours: the save landed but the
     * answer was lost, and the journal can then never replay — the chest would
     * stay locked forever. Comparing the rows tells the two cases apart: when
     * the stored content is exactly our pending content, there is nothing to
     * protect, so the journal is discarded and the lock released with no admin
     * and no restart. When it differs, the snapshot really is stale: `recover`
     * (the `/nds refresh_*` path) trades it for the last save, the normal open
     * still locks for an admin.
     */
    private void adoptIfAlreadyApplied(Player player, Kind kind, UUID id, Dto.NativeSync pending,
                                       Runnable next, boolean recover) {
        api.nativeContainer(kind, MenuSession.dtoOf(player)).whenComplete((chest, error) ->
                Bukkit.getScheduler().runTask(plugin, () -> {
                    if (error == null && chest != null && sameContent(pending.slots(), chest.slots())) {
                        clearJournal(id, kind);
                        locks.release(id, kind);
                        plugin.getLogger().info(kind.label + " journal of " + player.getName()
                                + " was already applied (v" + pending.version() + " -> v" + chest.version()
                                + "); snapshot discarded and lock released");
                        if (player.isOnline()) {
                            ActionBar.send(plugin, player, Renderer.text("&aSeu " + kind.label
                                    + " foi liberado: a última alteração já estava salva."));
                        }
                        next.run();
                        return;
                    }
                    if (error != null || chest == null) {
                        // Cannot tell what the API holds: never discard on a guess.
                        locks.hold(id, kind);
                        opening.end(id, kind);
                        plugin.getLogger().warning(kind.label + " journal of " + player.getName()
                                + " could not be verified ("
                                + (error == null ? "empty answer" : unwrap(error).getMessage())
                                + "); stays locked");
                        if (player.isOnline()) {
                            ActionBar.send(plugin, player, Renderer.text("&cNão consegui conferir o seu " + kind.label
                                    + " agora. Use &f/nds " + kind.refreshCommand + "&c de novo."));
                        }
                        return;
                    }
                    if (recover) {
                        clearJournal(id, kind);
                        locks.release(id, kind);
                        plugin.getLogger().warning(kind.label + " stale journal of " + player.getName()
                                + " discarded by /nds " + kind.refreshCommand
                                + " (status 409, stored content differs)");
                        if (player.isOnline()) {
                            ActionBar.send(plugin, player, Renderer.text("&eA alteração pendente do seu " + kind.label
                                    + " era de uma sessão antiga e não podia ser aplicada. "
                                    + "Recarreguei o último save."));
                        }
                        next.run();
                        return;
                    }
                    locks.hold(id, kind);
                    opening.end(id, kind);
                    plugin.getLogger().severe(kind.label + " journal replay refused for " + player.getName()
                            + " (status 409, stored content differs); stays locked");
                    if (player.isOnline()) {
                        ActionBar.send(plugin, player, Renderer.text("&cSeu " + kind.label
                                + " tem uma alteração pendente que não pôde ser salva. Use &f/nds "
                                + kind.refreshCommand + "&c."));
                    }
                }));
    }

    /**
     * True when two snapshots describe the same saved rows. Only the content
     * slots matter: the control row is never persisted, and the order the API
     * returns is irrelevant.
     */
    static boolean sameContent(List<Dto.NativeSlot> a, List<Dto.NativeSlot> b) {
        return canonical(contentOf(a)).equals(canonical(contentOf(b)));
    }

    private static List<Dto.NativeSlot> contentOf(List<Dto.NativeSlot> slots) {
        List<Dto.NativeSlot> out = new ArrayList<>();
        if (slots == null) {
            return out;
        }
        for (Dto.NativeSlot slot : slots) {
            if (slot.slot() >= 0 && slot.slot() < CONTENT) {
                out.add(slot);
            }
        }
        return out;
    }

    private boolean writeJournal(Holder holder, List<Dto.NativeSlot> slots) {
        try {
            Files.createDirectories(journalDir);
            Path target = journalDir.resolve(holder.playerUUID + holder.kind.journalSuffix + ".json");
            Path temp = journalDir.resolve(holder.playerUUID + holder.kind.journalSuffix + ".json.tmp");
            String json = GSON.toJson(new Dto.NativeSync(
                    new Dto.Player(holder.playerUUID.toString(), holder.playerName),
                    holder.version, slots));
            Files.writeString(temp, json, StandardCharsets.UTF_8);
            Files.move(temp, target, StandardCopyOption.REPLACE_EXISTING,
                    StandardCopyOption.ATOMIC_MOVE);
            return true;
        } catch (IOException e) {
            // Last resort: the save already failed and now the disk did too. The
            // caller keeps the container locked in memory (holdHard) so the player
            // cannot reopen onto a stale API state and lose the changes silently.
            plugin.getLogger().severe("could not journal " + holder.kind.label + " of " + holder.playerName + ": " + e);
            return false;
        }
    }

    private void clearJournal(UUID id, Kind kind) {
        try {
            Files.deleteIfExists(journalDir.resolve(id + kind.journalSuffix + ".json"));
        } catch (IOException e) {
            plugin.getLogger().warning("could not delete " + kind.label + " journal of " + id + ": " + e);
        }
    }

    /* --------------------------------------------------- pending, for staff */

    /**
     * Lists the journalled snapshots still waiting for a replay.
     *
     * <p>## Why this exists
     *
     * <p>When a replay is refused (a 409 conflict), the player reads "fale com um
     * admin" and the admin had no way to see WHICH player, which container, which
     * version or how old the snapshot is. Without this the sentence was a dead
     * end: the only exit was editing the PVC by hand.
     *
     * <p>The name travels inside the journal, so a player who is offline is still
     * identifiable.
     */
    List<String> pending() {
        List<String> out = new ArrayList<>();
        if (!Files.isDirectory(journalDir)) {
            return out;
        }
        try (var files = Files.list(journalDir)) {
            List<Path> journals = files
                    .filter(path -> path.getFileName().toString().endsWith(".json"))
                    .sorted()
                    .toList();
            if (journals.isEmpty()) {
                return out;
            }
            for (Path file : journals) {
                out.add(describe(file));
            }
        } catch (IOException e) {
            out.add("Não consegui listar " + journalDir + ": " + e.getMessage());
        }
        return out;
    }

    /** describe renders one journal file as a line plus the snapshot's shape. */
    private String describe(Path file) {
        String name = file.getFileName().toString();
        String when;
        try {
            when = java.time.format.DateTimeFormatter.ofPattern("dd/MM HH:mm")
                    .withZone(java.time.ZoneId.systemDefault())
                    .format(Files.getLastModifiedTime(file).toInstant());
        } catch (IOException e) {
            when = "?";
        }
        Dto.NativeSync pending;
        try {
            pending = GSON.fromJson(Files.readString(file), Dto.NativeSync.class);
        } catch (IOException | RuntimeException e) {
            // An unreadable journal is the worst case: the snapshot is lost and
            // the container stays locked. Say so instead of hiding it. Only the
            // first line of the parser's complaint travels: the full stack is in
            // the server log, and chat is one line per message.
            String why = String.valueOf(e.getMessage());
            int cut = why.indexOf('\n');
            if (cut > 0) {
                why = why.substring(0, cut);
            }
            if (why.length() > 60) {
                why = why.substring(0, 60) + "…";
            }
            return name + " — " + when + " — ILEGÍVEL (" + why + "); destravar descarta o snapshot";
        }
        if (pending == null || pending.player() == null) {
            return name + " — " + when + " — vazio";
        }
        int units = 0;
        List<Dto.NativeSlot> slots = pending.slots() == null ? List.of() : pending.slots();
        for (Dto.NativeSlot slot : slots) {
            units += slot.qty();
        }
        return String.format("%s — %s — %s (%s) — v%d — %d itens em %d slots",
                name, when, pending.player().name(), pending.player().uuid(),
                pending.version(), units, slots.size());
    }

    /**
     * Discards a player's pending snapshot and unlocks the container.
     *
     * <p>## This loses the player's last moves
     *
     * <p>The snapshot IS the unsaved chest. Dropping it tells the API "forget
     * what happened after the last successful save" — the items the player moved
     * in that session go back to where they were. It is the right call only when
     * the snapshot can never be applied (a conflict the API will keep refusing),
     * and the caller must say so to whoever clicks.
     *
     * <p>Returns the sentence to show; the lock is released even when there was no
     * journal, because a lock can outlive its file.
     *
     * <p>{@code playerUUID} accepts a name too: an admin with a console and a
     * player complaint has the name, not the UUID. Names are resolved against the
     * journals on disk, not against Bukkit — the server runs offline-mode, where
     * the offline UUID is derived from the current name and a rename breaks the
     * match. The journal carries the UUID that actually played.
     */
    String unlock(String playerUUID, Kind kind) {
        UUID id;
        try {
            id = UUID.fromString(playerUUID);
        } catch (IllegalArgumentException e) {
            java.util.Set<UUID> matches = uuidsNamed(playerUUID);
            if (matches.isEmpty()) {
                return "&cNenhum snapshot pendente de \"" + playerUUID
                        + "\". Veja /ndsa pendentes.";
            }
            if (matches.size() > 1) {
                return "&cMais de um jogador com o nome \"" + playerUUID
                        + "\" tem snapshot pendente. Use o UUID: " + matches;
            }
            id = matches.iterator().next();
        }
        Path file = journalDir.resolve(id + kind.journalSuffix + ".json");
        boolean existed = Files.exists(file);
        clearJournal(id, kind);
        locks.release(id, kind);
        plugin.getLogger().warning("staff unlocked " + kind.label + " of " + id
                + (existed ? " and DISCARDED the pending snapshot" : "; there was no journal"));
        if (!existed) {
            return "&eNão havia snapshot pendente para " + id + " (" + kind.label
                    + "). O bloqueio foi liberado.";
        }
        return "&cSnapshot de " + kind.label + " de " + id
                + " descartado e bloqueio liberado. As alterações não salvas daquela sessão foram perdidas.";
    }

    /** uuidsNamed finds pending journals whose stored player name matches. */
    private java.util.Set<UUID> uuidsNamed(String name) {
        java.util.Set<UUID> out = new java.util.LinkedHashSet<>();
        if (!Files.isDirectory(journalDir)) {
            return out;
        }
        try (var files = Files.list(journalDir)) {
            for (Path file : files.filter(p -> p.getFileName().toString().endsWith(".json")).toList()) {
                try {
                    Dto.NativeSync sync = GSON.fromJson(Files.readString(file), Dto.NativeSync.class);
                    if (sync != null && sync.player() != null
                            && name.equalsIgnoreCase(sync.player().name())) {
                        out.add(UUID.fromString(sync.player().uuid()));
                    }
                } catch (IOException | RuntimeException ignored) {
                    // Unreadable journals are reported by pending(); no name here.
                }
            }
        } catch (IOException e) {
            plugin.getLogger().warning("could not list " + journalDir + ": " + e);
        }
        return out;
    }

    /** kindOf reads the container suffix, or null when the name is not one. */
    static Kind kindOf(String raw) {
        String value = raw == null ? "" : raw.trim().toLowerCase(java.util.Locale.ROOT);
        return switch (value) {
            case "", "bau", "baú", "storage" -> Kind.STORAGE;
            case "prateleira", "shelf" -> Kind.SHELF;
            default -> null;
        };
    }

    /* ------------------------------------------------------------- helpers */

    /**
     * How many units of a row fit in one visible slot.
     *
     * <p>A shelf row can be an aggregate of up to 192 units (or 16 for an
     * ender pearl, 1 for a tool), but Minecraft renders at most one max stack
     * per slot. This is the visible portion; {@link #hiddenAmount} is carried
     * by the holder across the open/close cycle so it is never lost.
     */
    static int visibleAmount(int qty, int maxStack) {
        if (qty <= 0) {
            return 1;
        }
        return Math.min(qty, Math.max(1, maxStack));
    }

    /** The part of a row that does not fit in the visible stack. */
    static int hiddenAmount(int qty, int maxStack) {
        if (qty <= 0) {
            return 0;
        }
        return Math.max(0, qty - Math.max(1, maxStack));
    }

    /** Whether two slots describe the same item (payload + material). */
    static boolean sameItem(Dto.NativeSlot a, Dto.NativeSlot b) {
        if (a == null || b == null) {
            return false;
        }
        String ma = a.material() == null ? "" : a.material();
        String mb = b.material() == null ? "" : b.material();
        return ma.equalsIgnoreCase(mb) && java.util.Objects.equals(a.data(), b.data());
    }

    private static boolean matchesHidden(ItemStack stack, Dto.NativeSlot hidden) {
        if (stack == null || stack.getType().isAir() || hidden == null) {
            return false;
        }
        String material = hidden.material();
        if (material != null && !material.equalsIgnoreCase(stack.getType().name())) {
            return false;
        }
        String data = ItemCodec.encode(stack);
        return data != null && data.equals(hidden.data());
    }

    /**
     * Rebuilds the API-facing slots from what is visible in the chest plus the
     * hidden parts remembered when the chest was built.
     *
     * <p>The visible stack is what the player can move; the hidden part stays
     * behind even when the visible stack is taken, so a 128-unit row gives 64
     * now and leaves 64 on the bench instead of destroying the second half.
     * Taking half of the visible stack leaves hidden + the remainder (96).
     */
    static List<Dto.NativeSlot> combineSlots(List<Dto.NativeSlot> visible,
                                             Map<Integer, Dto.NativeSlot> hidden) {
        Map<Integer, Dto.NativeSlot> bySlot = new java.util.TreeMap<>();
        if (visible != null) {
            for (Dto.NativeSlot s : visible) {
                if (s != null) {
                    bySlot.put(s.slot(), s);
                }
            }
        }
        if (hidden != null && !hidden.isEmpty()) {
            List<Map.Entry<Integer, Dto.NativeSlot>> entries = new ArrayList<>(hidden.entrySet());
            entries.sort(Map.Entry.comparingByKey());
            for (Map.Entry<Integer, Dto.NativeSlot> entry : entries) {
                int slot = entry.getKey();
                Dto.NativeSlot extra = entry.getValue();
                if (extra == null || extra.qty() <= 0) {
                    continue;
                }
                Dto.NativeSlot current = bySlot.get(slot);
                if (current == null) {
                    bySlot.put(slot, new Dto.NativeSlot(slot, extra.material(),
                            extra.name(), extra.data(), extra.qty()));
                    continue;
                }
                if (sameItem(current, extra)) {
                    bySlot.put(slot, new Dto.NativeSlot(slot, current.material(),
                            current.name(), current.data(), current.qty() + extra.qty()));
                    continue;
                }
                // A different item took the visible slot. Keep both: move the
                // hidden row to the first free slot (or merge it with another
                // slot of the same item). The click guard makes this unreachable
                // from the chest UI, but a loss is never an acceptable fallback.
                int free = -1;
                for (int i = 0; i < CONTENT; i++) {
                    if (!bySlot.containsKey(i)) {
                        free = i;
                        break;
                    }
                }
                if (free >= 0) {
                    bySlot.put(free, new Dto.NativeSlot(free, extra.material(),
                            extra.name(), extra.data(), extra.qty()));
                    continue;
                }
                Integer same = null;
                for (Map.Entry<Integer, Dto.NativeSlot> existing : bySlot.entrySet()) {
                    if (sameItem(existing.getValue(), extra)) {
                        same = existing.getKey();
                        break;
                    }
                }
                if (same != null) {
                    Dto.NativeSlot there = bySlot.get(same);
                    bySlot.put(same, new Dto.NativeSlot(same, there.material(),
                            there.name(), there.data(), there.qty() + extra.qty()));
                    continue;
                }
                throw new IllegalStateException(
                        "hidden shelf units at slot " + slot + " have no free slot");
            }
        }
        return new ArrayList<>(bySlot.values());
    }

    /**
     * Combines what is visible in a chest with the groups created when a row
     * was split across several display slots (128 shown as 64 + 64) and with
     * any hidden fallback units.
     *
     * <p>Every display stack matching its group is summed back into ONE row at
     * the group's original slot, so closing the chest untouched is a no-op and
     * the shelf keeps one 128-unit listing instead of two 64-unit rows. Taking
     * one of the visible stacks withdraws exactly that stack: the group keeps
     * the rest. A different item dropped into a display slot becomes its own
     * row; the grouped row moves to a free slot instead of colliding.
     */
    static List<Dto.NativeSlot> combineDisplay(List<Dto.NativeSlot> visible,
                                               Map<Integer, Dto.NativeSlot> hidden,
                                               List<DisplayGroup> groups) {
        if (groups == null || groups.isEmpty()) {
            return combineSlots(visible, hidden);
        }
        Map<Integer, Dto.NativeSlot> remaining = new java.util.TreeMap<>();
        if (visible != null) {
            for (Dto.NativeSlot s : visible) {
                if (s != null) {
                    remaining.put(s.slot(), s);
                }
            }
        }
        Map<Integer, Dto.NativeSlot> out = new java.util.TreeMap<>();
        java.util.Set<Integer> consumedHidden = new HashSet<>();
        for (DisplayGroup group : groups) {
            if (group == null) {
                continue;
            }
            int total = 0;
            for (int ds : group.displaySlots) {
                Dto.NativeSlot shown = remaining.get(ds);
                if (shown != null && sameIdentity(group.material, group.data, shown)) {
                    total += shown.qty();
                    remaining.remove(ds);
                }
                Dto.NativeSlot extra = hidden == null ? null : hidden.get(ds);
                if (extra != null && extra.qty() > 0
                        && (extra.data() == null || extra.data().equals(group.data))) {
                    total += extra.qty();
                    consumedHidden.add(ds);
                }
            }
            if (total <= 0) {
                continue;
            }
            int chosen = chooseSlot(group, remaining, out);
            out.put(chosen, new Dto.NativeSlot(
                    chosen, group.material, group.name, group.data, total));
        }
        // Any hidden unit not tied to a group (defensive) still survives.
        if (hidden != null) {
            for (Map.Entry<Integer, Dto.NativeSlot> e : hidden.entrySet()) {
                if (consumedHidden.contains(e.getKey())) {
                    continue;
                }
                Dto.NativeSlot extra = e.getValue();
                if (extra == null || extra.qty() <= 0) {
                    continue;
                }
                Dto.NativeSlot current = out.get(e.getKey());
                if (current == null && !remaining.containsKey(e.getKey())) {
                    out.put(e.getKey(), new Dto.NativeSlot(
                            e.getKey(), extra.material(), extra.name(), extra.data(), extra.qty()));
                } else if (current != null && sameItem(current, extra)) {
                    out.put(e.getKey(), new Dto.NativeSlot(
                            e.getKey(), current.material(), current.name(), current.data(),
                            current.qty() + extra.qty()));
                } else {
                    int free = firstFreeSlot(out, remaining);
                    if (free >= 0) {
                        out.put(free, new Dto.NativeSlot(
                                free, extra.material(), extra.name(), extra.data(), extra.qty()));
                    }
                }
            }
        }
        for (Map.Entry<Integer, Dto.NativeSlot> e : remaining.entrySet()) {
            Dto.NativeSlot item = e.getValue();
            int target = e.getKey();
            if (out.containsKey(target) && !sameItem(out.get(target), item)) {
                target = firstFreeSlot(out, remaining);
                if (target < 0) {
                    target = e.getKey();
                }
            }
            Dto.NativeSlot current = out.get(target);
            if (current != null && sameItem(current, item)) {
                out.put(target, new Dto.NativeSlot(
                        target, current.material(), current.name(), current.data(),
                        current.qty() + item.qty()));
            } else {
                out.put(target, new Dto.NativeSlot(
                        target, item.material(), item.name(), item.data(), item.qty()));
            }
        }
        return new ArrayList<>(out.values());
    }

    private static int chooseSlot(DisplayGroup group, Map<Integer, Dto.NativeSlot> remaining,
                                  Map<Integer, Dto.NativeSlot> out) {
        if (!remaining.containsKey(group.slot) && !out.containsKey(group.slot)) {
            return group.slot;
        }
        for (int ds : group.displaySlots) {
            if (!remaining.containsKey(ds) && !out.containsKey(ds)) {
                return ds;
            }
        }
        int free = firstFreeSlot(out, remaining);
        if (free >= 0) {
            return free;
        }
        throw new IllegalStateException(
                "grouped shelf units at slot " + group.slot + " have no free slot");
    }

    private static int firstFreeSlot(Map<Integer, Dto.NativeSlot> out,
                                     Map<Integer, Dto.NativeSlot> remaining) {
        for (int i = 0; i < CONTENT; i++) {
            if (!out.containsKey(i) && !remaining.containsKey(i)) {
                return i;
            }
        }
        return -1;
    }

    private static boolean sameIdentity(String material, String data, Dto.NativeSlot s) {
        if (s == null) {
            return false;
        }
        boolean materialMatches = material == null || material.equalsIgnoreCase(s.material());
        return materialMatches && java.util.Objects.equals(data, s.data());
    }

    /** A shelf row split across several visible display slots. */
    static final class DisplayGroup {
        final int slot;
        final String material;
        final String name;
        final String data;
        final List<Integer> displaySlots;

        DisplayGroup(int slot, String material, String name, String data, List<Integer> displaySlots) {
            this.slot = slot;
            this.material = material;
            this.name = name;
            this.data = data;
            this.displaySlots = List.copyOf(displaySlots);
        }
    }

    private static List<Dto.NativeSlot> slotsOf(Inventory inventory, Holder holder) {
        List<Dto.NativeSlot> visible = new ArrayList<>();
        if (inventory != null) {
            for (int slot = 0; slot < inventory.getSize() && slot < CONTENT; slot++) {
                ItemStack stack = inventory.getItem(slot);
                if (stack == null || stack.getType().isAir()) {
                    continue;
                }
                String data = ItemCodec.encode(stack);
                if (data == null) {
                    continue;
                }
                visible.add(new Dto.NativeSlot(slot, ItemCodec.materialOf(stack),
                        ItemCodec.nameOf(stack), data, stack.getAmount()));
            }
        }
        Map<Integer, Dto.NativeSlot> hidden = holder == null ? Map.of() : holder.hiddenItems();
        List<DisplayGroup> groups = holder == null ? List.of() : holder.groupItems();
        return combineDisplay(visible, hidden, groups);
    }

    private static String canonical(List<Dto.NativeSlot> slots) {
        List<Dto.NativeSlot> sorted = new ArrayList<>(slots);
        sorted.sort((a, b) -> Integer.compare(a.slot(), b.slot()));
        StringBuilder sb = new StringBuilder();
        for (Dto.NativeSlot s : sorted) {
            sb.append(s.slot()).append(':').append(s.data()).append(':').append(s.qty()).append(';');
        }
        return sb.toString();
    }

    /** Recognizes one of our chest inventories; {@code null} for anything else. */
    private static Holder holderOf(Inventory inventory) {
        return inventory != null && inventory.getHolder() instanceof Holder holder ? holder : null;
    }

    private static Holder openHolderOf(Player player) {
        return holderOf(player.getOpenInventory().getTopInventory());
    }

    private static Throwable unwrap(Throwable error) {
        Throwable current = error;
        while (current instanceof java.util.concurrent.CompletionException && current.getCause() != null) {
            current = current.getCause();
        }
        return current;
    }

    /** Recognizes one of the native chest inventories; {@code null} for anything else. */
    static Holder holder(Inventory inventory) {
        return holderOf(inventory);
    }

    /**
     * The rule behind "one window per container": a container that is already
     * open cannot be opened again.
     *
     * <p>Pure on purpose — it is the part of the guard that can be checked
     * without a server ({@code ChestOpenGuardCheck}). The caller reads the open
     * holder and asks; the chest and the bench are different containers, so one
     * being open never blocks the other.
     */
    static boolean blocksSecondOpen(Kind open, Kind asked) {
        return open != null && open == asked;
    }

    /**
     * The in-flight OPEN guards, one per container of one player.
     *
     * <p>A second {@link #open} of the same container while the first is still
     * fetching would build a second {@link Holder} at the SAME version. The
     * first save advances the version; the second is refused with 409 and the
     * chest locks behind a journal. Refusing the duplicate here removes the
     * race at the source: only one holder per version can exist.
     *
     * <p>Scoped per player AND kind on purpose: a slow chest fetch must not
     * block the selling bench, and never another player.
     */
    static final class Opens {

        private final Set<String> inFlight = new HashSet<>();

        /** Marks the open as in flight. False means one is already running. */
        boolean begin(UUID id, Kind kind) {
            return inFlight.add(key(id, kind));
        }

        /** Clears the guard. Idempotent: the failure paths and the completion agree. */
        void end(UUID id, Kind kind) {
            inFlight.remove(key(id, kind));
        }

        private static String key(UUID id, Kind kind) {
            return id + "|" + kind.name();
        }
    }

    /**
     * The in-memory locks, one per container of one player.
     *
     * <p>A lock exists to keep a player out of a container whose last changes
     * were not saved. There are two reasons a lock can be held, and they must
     * not be treated alike:
     *
     * <ul>
     *   <li><b>Journal-backed</b> ({@link #hold}): the snapshot is safely on
     *       disk. The moment that journal is gone, the lock protects nothing
     *       (a save that landed deletes the journal), so {@link #blocks} drops
     *       it and lets the open through — the admin-free recovery.</li>
     *   <li><b>Unbacked</b> ({@link #holdHard}): the save failed AND the disk
     *       refused to journal it, so there is nothing to replay. Opening would
     *       show the player the API's stale state and silently lose their
     *       changes. This lock is never auto-dropped; only {@link #release}
     *       (a later successful save) or a staff unlock clears it.</li>
     * </ul>
     */
    static final class Locks {

        /** Journal-backed locks: droppable as soon as the journal is gone. */
        private final Set<String> keys = new HashSet<>();
        /** Unbacked locks (no journal on disk): never auto-dropped. */
        private final Set<String> hard = new HashSet<>();

        /** Locks a container whose snapshot was successfully journalled. */
        void hold(UUID id, Kind kind) {
            String k = key(id, kind);
            hard.remove(k);
            keys.add(k);
        }

        /** Locks a container whose snapshot could NOT be journalled: admin-only. */
        void holdHard(UUID id, Kind kind) {
            String k = key(id, kind);
            keys.remove(k);
            hard.add(k);
        }

        void release(UUID id, Kind kind) {
            String k = key(id, kind);
            keys.remove(k);
            hard.remove(k);
        }

        boolean held(UUID id, Kind kind) {
            String k = key(id, kind);
            return keys.contains(k) || hard.contains(k);
        }

        /**
         * Whether the open must be refused. An unbacked lock always blocks; a
         * journal-backed lock is dropped the moment its journal is gone, so a
         * save that landed after a failed one heals itself on the next open
         * instead of waiting for a restart or an admin.
         */
        boolean blocks(UUID id, Kind kind, boolean journalExists) {
            String k = key(id, kind);
            if (hard.contains(k)) {
                return true;
            }
            if (!keys.contains(k)) {
                return false;
            }
            if (!journalExists) {
                keys.remove(k);
                return false;
            }
            return true;
        }

        private static String key(UUID id, Kind kind) {
            return id + "|" + kind.name();
        }
    }

    /** The inventory holder of one open container. */
    static final class Holder implements InventoryHolder {

        private final UUID playerUUID;
        private final String playerName;
        private final Kind kind;
        private int version;
        private String openedSnapshot;
        private Inventory inventory;
        /**
         * Units of an aggregated shelf row that do not fit in the visible
         * stack (the part above the item's max stack size). Keyed by content
         * slot; carried across open/close so saving never truncates the row.
         */
        private final Map<Integer, Dto.NativeSlot> hidden = new java.util.LinkedHashMap<>();
        /** Rows split across several visible display slots, keyed by logical slot. */
        private final Map<Integer, DisplayGroup> groups = new java.util.LinkedHashMap<>();

        Holder(UUID playerUUID, String playerName, Kind kind, int version, String openedSnapshot) {
            this.playerUUID = playerUUID;
            this.playerName = playerName;
            this.kind = kind;
            this.version = version;
            this.openedSnapshot = openedSnapshot;
        }

        void attach(Inventory inventory) {
            this.inventory = inventory;
        }

        void hide(int slot, Dto.NativeSlot leftover) {
            if (leftover != null && leftover.qty() > 0) {
                hidden.put(slot, leftover);
            }
        }

        Dto.NativeSlot hiddenAt(int slot) {
            return hidden.get(slot);
        }

        Map<Integer, Dto.NativeSlot> hiddenItems() {
            return java.util.Collections.unmodifiableMap(hidden);
        }

        void group(DisplayGroup group) {
            if (group != null) {
                groups.put(group.slot, group);
            }
        }

        List<DisplayGroup> groupItems() {
            return List.copyOf(groups.values());
        }

        @Override
        public Inventory getInventory() {
            return inventory;
        }
    }
}
