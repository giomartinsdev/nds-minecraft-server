package dev.giomartins.minecraft.nascerdosol;

import java.util.ArrayList;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import net.kyori.adventure.text.format.TextDecoration;
import org.bukkit.Bukkit;
import org.bukkit.Material;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.PlayerDeathEvent;
import org.bukkit.event.inventory.ClickType;
import org.bukkit.event.inventory.InventoryCloseEvent;
import org.bukkit.event.inventory.InventoryClickEvent;
import org.bukkit.event.inventory.InventoryDragEvent;
import org.bukkit.event.player.PlayerQuitEvent;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryHolder;
import org.bukkit.inventory.ItemStack;
import org.bukkit.plugin.Plugin;

/**
 * Temporary deposit chest for shop/order flows.
 *
 * <p>Unlike {@link ChestService} (the persistent STORAGE/SHELF containers),
 * this is a pure in-memory 54-slot inventory: the API sends a {@link Dto.Chest}
 * descriptor in a {@link Dto.Result}, the player deposits real items in slots
 * 0..35, and Confirm serializes those stacks into {@link Dto.ChestItem}s and
 * sends them in a click. Nothing is persisted here and no journal is used.
 *
 * <p>Item safety contract:
 * <ul>
 *   <li>Confirm refused ({@code ok:false}) or network error: chest stays open
 *       with the items intact; only the message is shown on the action bar.</li>
 *   <li>Confirm accepted ({@code ok:true}): chest closes WITHOUT returning the
 *       items (they are now API custody) and the rest of the Result is applied
 *       by the normal {@link MenuSession} flow.</li>
 *   <li>Cancel, ESC or any close without a successful confirm: every item in
 *       the content slots goes back to the player's inventory, with overflow
 *       dropped at their feet — never deleted.</li>
 * </ul>
 */
public final class TempChestService implements Listener, DepositPort {

    /** Content slots (same grid as the API). */
    static final int CONTENT = 36;
    /** Client-visible size: 36 content + 9 control row + 9 bottom controls. */
    static final int SIZE = 54;
    /** Cancel button: first slot of the bottom row (45). */
    static final int CANCEL_SLOT = 45;
    /** Confirm button: last slot (53). */
    static final int CONFIRM_SLOT = SIZE - 1;

    private final Plugin plugin;
    private final ApiClient api;
    /** Per-player open temporary chest state; main thread only. */
    private final Map<UUID, State> states = new HashMap<>();

    public TempChestService(Plugin plugin, ApiClient api) {
        this.plugin = plugin;
        this.api = api;
    }

    private static SessionBridge session() {
        return NdsServices.get(SessionBridge.class);
    }

    /* --------------------------------------------------------------- state */

    private static final class State {
        final UUID playerId;
        final String title;
        final Dto.Chest chest;
        final int contentLimit;
        final Inventory inventory;
        boolean confirming;
        boolean finished;
        /** Content items detached when the inventory closed while confirm was in flight. */
        ItemStack[] detached;

        State(UUID playerId, Dto.Chest chest, int contentLimit, Inventory inventory) {
            this.playerId = playerId;
            this.chest = chest;
            this.title = chest.title();
            this.contentLimit = contentLimit;
            this.inventory = inventory;
        }
    }

    private static final class Holder implements InventoryHolder {
        final UUID playerId;
        Inventory inventory;

        Holder(UUID playerId) {
            this.playerId = playerId;
        }

        void attach(Inventory inventory) {
            this.inventory = inventory;
        }

        @Override
        public Inventory getInventory() {
            return inventory;
        }
    }

    /** Content slots: API-provided size (1..36), default/absent = 36. */
    static int contentLimit(int slots) {
        if (slots <= 0 || slots > CONTENT) {
            return CONTENT;
        }
        return slots;
    }

    /** True when a raw slot is plugin furniture (not content and not player inventory). */
    static boolean isFurniture(int rawSlot, int contentLimit) {
        int limit = contentLimit(contentLimit);
        return rawSlot >= limit && rawSlot < SIZE;
    }

    private State stateOf(Inventory inventory) {
        if (inventory == null || !(inventory.getHolder() instanceof Holder holder)) {
            return null;
        }
        State state = states.get(holder.playerId);
        if (state == null || state.inventory != inventory) {
            return null;
        }
        return state;
    }

    /* ---------------------------------------------------------------- open */

    /** Opens a temporary chest for the player. Runs on the main thread. */
    @Override
    public void open(Player player, Dto.Chest chest) {
        if (player == null || chest == null) {
            return;
        }
        UUID id = player.getUniqueId();
        State previous = states.get(id);
        if (previous != null) {
            // Never stack two temp chests for one player: return the old
            // content first so nothing is lost before replacing it.
            List<ItemStack> old = takeContent(previous);
            finish(previous);
            if (player.getOpenInventory().getTopInventory().equals(previous.inventory)) {
                player.closeInventory();
            }
            returnItems(player, old);
        }
        int limit = contentLimit(chest.slots());
        Holder holder = new Holder(id);
        Inventory inventory = Bukkit.createInventory(holder, SIZE,
                Renderer.text(chest.title() == null ? "" : chest.title()));
        holder.attach(inventory);
        State state = new State(id, chest, limit, inventory);
        states.put(id, state);
        drawFurniture(inventory, limit, chest);
        player.openInventory(inventory);
    }

    private void drawFurniture(Inventory inventory, int limit, Dto.Chest chest) {
        ItemStack glass = glass();
        for (int slot = limit; slot < SIZE; slot++) {
            if (slot == CANCEL_SLOT || slot == CONFIRM_SLOT) {
                continue;
            }
            inventory.setItem(slot, glass);
        }
        inventory.setItem(CANCEL_SLOT, button(CANCEL_SLOT, chest.cancelKey(),
                "RED_STAINED_GLASS_PANE", "&cCancelar", "&7Fecha e devolve os itens."));
        inventory.setItem(CONFIRM_SLOT, button(CONFIRM_SLOT, chest.confirmKey(),
                "LIME_STAINED_GLASS_PANE", "&aConfirmar", "&7Envia os itens do baú."));
    }

    private static ItemStack glass() {
        ItemStack glass = new ItemStack(Material.GRAY_STAINED_GLASS_PANE);
        var meta = glass.getItemMeta();
        if (meta != null) {
            meta.displayName(Renderer.text(" ")
                    .decoration(TextDecoration.ITALIC, false));
            glass.setItemMeta(meta);
        }
        return glass;
    }

    private static ItemStack button(int slot, String key, String material, String name, String lore) {
        return Renderer.stack(new Dto.Item(
                slot,
                key,
                material,
                name,
                List.of(lore),
                1,
                false,
                null,
                null,
                null,
                null));
    }

    /* -------------------------------------------------------------- clicks */

    @EventHandler(priority = EventPriority.NORMAL, ignoreCancelled = true)
    public void onClick(InventoryClickEvent event) {
        if (!(event.getWhoClicked() instanceof Player player)) {
            return;
        }
        State state = stateOf(event.getView().getTopInventory());
        if (state == null) {
            return;
        }
        if (state.confirming) {
            event.setCancelled(true);
            return;
        }
        int raw = event.getRawSlot();

        if (raw >= 0 && raw < SIZE) {
            if (raw == CANCEL_SLOT) {
                event.setCancelled(true);
                cancel(player, state);
                return;
            }
            if (raw == CONFIRM_SLOT) {
                event.setCancelled(true);
                confirm(player, state);
                return;
            }
            if (raw >= state.contentLimit) {
                event.setCancelled(true);
                return;
            }
            // Content slot: normal gameplay moves are allowed. Ctrl-drop on the
            // chest side is redirected to deposit / ignored so items are not
            // thrown away by accident.
            if (event.getClick() == ClickType.CONTROL_DROP) {
                event.setCancelled(true);
                if (event.getClickedInventory() != null
                        && event.getClickedInventory().equals(event.getView().getBottomInventory())) {
                    placeInContent(event, state.contentLimit);
                }
                return;
            }
            if (event.getClick() == ClickType.DOUBLE_CLICK
                    && involvesFurniture(state, event.getCursor(), event.getCurrentItem())) {
                event.setCancelled(true);
            }
            return;
        }

        // Player inventory (raw >= SIZE). Shift-click and ctrl-drop are placed
        // by hand into content slots only, never onto the glass/buttons.
        if (raw >= SIZE) {
            if (event.getClick() == ClickType.CONTROL_DROP) {
                event.setCancelled(true);
                placeInContent(event, state.contentLimit);
                return;
            }
            if (event.getClick().isShiftClick()) {
                event.setCancelled(true);
                placeInContent(event, state.contentLimit);
                return;
            }
            if (event.getClick() == ClickType.DOUBLE_CLICK
                    && involvesFurniture(state, event.getCursor(), event.getCurrentItem())) {
                event.setCancelled(true);
            }
        }
    }

    private static boolean involvesFurniture(State state, ItemStack cursor, ItemStack clicked) {
        for (int slot = state.contentLimit; slot < SIZE; slot++) {
            ItemStack item = state.inventory.getItem(slot);
            if (item == null) {
                continue;
            }
            if ((cursor != null && cursor.isSimilar(item))
                    || (clicked != null && clicked.isSimilar(item))) {
                return true;
            }
        }
        return false;
    }

    /** Quick-move from the player's inventory into content slots only. */
    private static void placeInContent(InventoryClickEvent event, int contentLimit) {
        ItemStack stack = event.getCurrentItem();
        if (stack == null || stack.getType().isAir()) {
            return;
        }
        Inventory top = event.getView().getTopInventory();
        int remaining = stack.getAmount();
        int maxStack = Math.min(stack.getMaxStackSize(), top.getMaxStackSize());

        for (int slot = 0; slot < contentLimit && remaining > 0; slot++) {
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
        for (int slot = 0; slot < contentLimit && remaining > 0; slot++) {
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
        if (remaining <= 0) {
            event.setCurrentItem(null);
        } else {
            ItemStack rest = stack.clone();
            rest.setAmount(remaining);
            event.setCurrentItem(rest);
        }
    }

    @EventHandler(priority = EventPriority.NORMAL, ignoreCancelled = true)
    public void onDrag(InventoryDragEvent event) {
        State state = stateOf(event.getView().getTopInventory());
        if (state == null) {
            return;
        }
        if (state.confirming) {
            event.setCancelled(true);
            return;
        }
        for (int raw : event.getRawSlots()) {
            if (raw >= 0 && raw < SIZE && raw >= state.contentLimit) {
                event.setCancelled(true);
                return;
            }
        }
    }

    /* ------------------------------------------------------- confirm/cancel */

    private void confirm(Player player, State state) {
        if (state.confirming || state.finished) {
            return;
        }
        List<Dto.ChestItem> items = serializeContent(state.inventory, state.contentLimit);
        state.confirming = true;
        SessionBridge session = session();
        long token = session.beginRequest(player);
        Dto.ClickRequest body = new Dto.ClickRequest(
                state.chest.screen(),
                CONFIRM_SLOT,
                state.chest.confirmKey(),
                Players.isAdmin(player),
                null,
                null,
                Players.dtoOf(player),
                session.freshStats(player),
                session.voiceIfNeeded(player, state.chest.screen()),
                session.professionsClickPayload(player, state.chest.screen()),
                session.heartsClickPayload(player, state.chest.screen()),
                session.petsClickPayload(player, state.chest.screen()),
                session.heldItem(player),
                session.materialsClickPayload(state.chest.screen()),
                items);
        api.click(body).whenComplete((result, error) ->
                Bukkit.getScheduler().runTask(plugin, () -> {
                    if (state.finished) {
                        return;
                    }
                    if (error != null) {
                        failedConfirm(player, state, error);
                        return;
                    }
                    if (result == null) {
                        failedConfirm(player, state, new ApiException("empty confirm answer"));
                        return;
                    }
                    if (!result.ok()) {
                        state.confirming = false;
                        if (!player.isOnline()) {
                            returnAndFinish(player, state);
                            return;
                        }
                        restoreIfClosed(player, state);
                        if (result.message() != null && !result.message().isEmpty()) {
                            ActionBar.send(plugin, player, Renderer.text(result.message()));
                        }
                        return;
                    }
                    // Accepted: the items belong to the API now. Close without
                    // returning them, then apply the rest of the Result normally.
                    finish(state);
                    state.detached = null;
                    clearContent(state);
                    if (player.isOnline()
                            && player.getOpenInventory().getTopInventory().equals(state.inventory)) {
                        player.closeInventory();
                    }
                    session.apply(player, result, body.held(), token);
                }));
    }

    private void failedConfirm(Player player, State state, Throwable error) {
        state.confirming = false;
        if (!player.isOnline()) {
            returnAndFinish(player, state);
            return;
        }
        restoreIfClosed(player, state);
        session().fail(player, error);
    }

    /**
     * If the inventory was closed while the confirm request was in flight, the
     * items were detached and kept in memory. On a refusal/error they go back
     * into the content slots and the chest is reopened so nothing is lost.
     */
    private void restoreIfClosed(Player player, State state) {
        if (state.detached == null) {
            return;
        }
        ItemStack[] detached = state.detached;
        state.detached = null;
        for (int slot = 0; slot < state.contentLimit && slot < detached.length; slot++) {
            ItemStack item = detached[slot];
            state.inventory.setItem(slot, item == null ? null : item.clone());
        }
        if (player.isOnline()) {
            player.openInventory(state.inventory);
        }
    }

    private void cancel(Player player, State state) {
        // Clear first then close next tick to avoid client glitch from closing
        // inside the click event. State is removed before close so the close
        // handler does not return the items a second time.
        List<ItemStack> items = takeContent(state);
        finish(state);
        Bukkit.getScheduler().runTask(plugin, () -> {
            if (player.isOnline()
                    && player.getOpenInventory().getTopInventory().equals(state.inventory)) {
                player.closeInventory();
            }
            returnItems(player, items);
        });
    }

    @EventHandler(priority = EventPriority.MONITOR)
    public void onClose(InventoryCloseEvent event) {
        if (!(event.getPlayer() instanceof Player player)) {
            return;
        }
        State state = stateOf(event.getInventory());
        if (state == null || state.finished) {
            return;
        }
        if (state.confirming) {
            if (state.detached == null) {
                state.detached = snapshotContent(state);
                clearContent(state);
            }
            return;
        }
        // ESC / external close without confirming: return every item.
        List<ItemStack> items = takeContent(state);
        finish(state);
        returnItems(player, items);
    }

    @EventHandler
    public void onQuit(PlayerQuitEvent event) {
        Player player = event.getPlayer();
        State state = states.get(player.getUniqueId());
        if (state == null) {
            return;
        }
        if (state.confirming) {
            if (state.detached == null) {
                state.detached = snapshotContent(state);
                clearContent(state);
            }
            return;
        }
        List<ItemStack> items = takeContent(state);
        finish(state);
        returnItems(player, items);
    }

    @EventHandler
    public void onDeath(PlayerDeathEvent event) {
        State state = states.get(event.getEntity().getUniqueId());
        if (state != null) {
            event.getEntity().closeInventory();
        }
    }

    /** Called on plugin disable: return everything still open, never delete. */
    @Override
    public void flushAll() {
        for (State state : new ArrayList<>(states.values())) {
            Player player = Bukkit.getPlayer(state.playerId);
            List<ItemStack> items;
            if (state.detached != null) {
                items = flatten(state.detached);
                state.detached = null;
            } else {
                items = takeContent(state);
            }
            finish(state);
            if (player != null) {
                if (player.getOpenInventory().getTopInventory().equals(state.inventory)) {
                    player.closeInventory();
                }
                returnItems(player, items);
            } else {
                plugin.getLogger().severe("temporary chest items lost: player "
                        + state.playerId + " offline during shutdown");
            }
        }
    }

    /* ---------------------------------------------------------- item logic */

    /**
     * Serializes the content slots into the wire shape: one queue per stack,
     * {@code data} = ItemCodec.encode (always ONE unit), {@code amount} = the
     * slot's stack size.
     */
    static List<Dto.ChestItem> serializeContent(Inventory inventory, int contentLimit) {
        List<Dto.ChestItem> out = new ArrayList<>();
        int limit = contentLimit(contentLimit);
        for (int slot = 0; slot < limit; slot++) {
            ItemStack stack = inventory.getItem(slot);
            if (stack == null || stack.getType().isAir()) {
                continue;
            }
            String data = ItemCodec.encode(stack);
            if (data == null) {
                continue;
            }
            out.add(new Dto.ChestItem(
                    slot,
                    ItemCodec.materialOf(stack),
                    ItemCodec.nameOf(stack),
                    data,
                    stack.getAmount()));
        }
        return out;
    }

    private static ItemStack[] snapshotContent(State state) {
        ItemStack[] copy = new ItemStack[state.contentLimit];
        for (int slot = 0; slot < state.contentLimit; slot++) {
            ItemStack item = state.inventory.getItem(slot);
            copy[slot] = item == null || item.getType().isAir() ? null : item.clone();
        }
        return copy;
    }

    private static void clearContent(State state) {
        for (int slot = 0; slot < state.contentLimit; slot++) {
            state.inventory.setItem(slot, null);
        }
    }

    private static List<ItemStack> takeContent(State state) {
        List<ItemStack> out = new ArrayList<>();
        for (int slot = 0; slot < state.contentLimit; slot++) {
            ItemStack item = state.inventory.getItem(slot);
            if (item == null || item.getType().isAir()) {
                continue;
            }
            out.add(item.clone());
            state.inventory.setItem(slot, null);
        }
        return out;
    }

    private static List<ItemStack> flatten(ItemStack[] detached) {
        List<ItemStack> out = new ArrayList<>();
        for (ItemStack item : detached) {
            if (item != null && !item.getType().isAir()) {
                out.add(item.clone());
            }
        }
        return out;
    }

    /** Returns items to the player; overflow is dropped at their feet, never deleted. */
    private void returnItems(Player player, List<ItemStack> items) {
        if (player == null || items == null || items.isEmpty()) {
            return;
        }
        List<ItemStack> valid = new ArrayList<>();
        for (ItemStack item : items) {
            if (item != null && !item.getType().isAir()) {
                valid.add(item.clone());
            }
        }
        if (valid.isEmpty()) {
            return;
        }
        Map<Integer, ItemStack> leftover = player.getInventory()
                .addItem(valid.toArray(new ItemStack[0]));
        if (leftover == null || leftover.isEmpty()) {
            return;
        }
        for (ItemStack rest : leftover.values()) {
            if (rest == null || rest.getType().isAir()) {
                continue;
            }
            if (player.getWorld() != null) {
                player.getWorld().dropItemNaturally(player.getLocation(), rest);
            } else {
                plugin.getLogger().severe("temporary chest could not return "
                        + rest.getType() + " x" + rest.getAmount() + " to " + player.getName());
            }
        }
    }

    private void returnAndFinish(Player player, State state) {
        List<ItemStack> items;
        if (state.detached != null) {
            items = flatten(state.detached);
            state.detached = null;
        } else {
            items = takeContent(state);
        }
        finish(state);
        returnItems(player, items);
    }

    private void finish(State state) {
        state.finished = true;
        states.remove(state.playerId, state);
    }
}
