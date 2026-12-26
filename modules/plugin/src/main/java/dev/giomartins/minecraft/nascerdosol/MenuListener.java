package dev.giomartins.minecraft.nascerdosol;

import java.util.Map;
import java.util.UUID;
import org.bukkit.Bukkit;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.inventory.InventoryClickEvent;
import org.bukkit.event.inventory.InventoryDragEvent;
import org.bukkit.event.player.PlayerJoinEvent;
import org.bukkit.event.player.PlayerQuitEvent;
import org.bukkit.inventory.Inventory;

/**
 * The only inventory listener. Translates "clicked slot X" into "which menu of
 * this player is open and which item is in that slot" and sends the click to
 * the API.
 *
 * <p>The binding is the {@link MenuHolder} on the inventory, never the title:
 * titles come from the database and can repeat between screens, so comparing
 * text identifies nothing.
 */
final class MenuListener implements Listener {

    private final MenuSession session;

    MenuListener(MenuSession session) {
        this.session = session;
    }

    /**
     * Priority {@code HIGHEST}: another plugin that cancels the click (a
     * protected region, for instance) has the final say.
     *
     * <p>Opening the next menu is deferred by one tick. Opening an inventory
     * inside the click handler makes the client receive "closed, opened" in the
     * same instant — the menu flickers and the next click can land on the wrong
     * inventory.
     */
    @EventHandler(priority = EventPriority.HIGHEST, ignoreCancelled = true)
    public void onClick(InventoryClickEvent event) {
        if (!(event.getWhoClicked() instanceof Player player)) {
            return;
        }
        Inventory top = event.getView().getTopInventory();
        MenuHolder holder = MenuHolder.of(top);
        if (holder == null) {
            return;
        }

        // It is a menu, not a chest: nothing moves — not with shift, not with a
        // hotbar number.
        event.setCancelled(true);

        // A click on the lower half (the player's inventory) is not a menu click.
        if (event.getClickedInventory() == null || !event.getClickedInventory().equals(top)) {
            return;
        }

        int slot = event.getSlot();
        String key = holder.keyAt(slot);

        // `admin` is resolved HERE, from the Paper permission: it is the only
        // business rule the plugin owns, and it cannot come from the client.
        //
        // Stats and the voice snapshot go along because this click may OPEN
        // another screen (the profile, a voice group) and the API renders that
        // new menu inside the click itself. Both live on the main thread, which
        // is where the listener runs.
        //
        // The held item rides EVERY click: the chest deposit and the bench
        // deposit both take the stack out of the hand, and deciding here which
        // click "needs" it would be a second copy of the menu's rules. The API
        // ignores it where it does not apply, and it is read on the main thread
        // — the only place an inventory read is safe.
        Dto.ClickRequest body = new Dto.ClickRequest(
                holder.screen(), slot, key,
                MenuSession.isAdmin(player), null, null,
                MenuSession.dtoOf(player),
                Stats.of(player, session.playtime()),
                session.voiceIfNeeded(player, holder.screen()),
                session.professionsClickPayload(player, holder.screen()),
                session.heartsClickPayload(player, holder.screen()),
                session.petsClickPayload(player, holder.screen()),
                session.heldItem(player),
                session.materialsClickPayload(holder.screen()),
                null);

        Bukkit.getScheduler().runTask(session.plugin(), () -> session.handleClick(player, body));
    }

    /**
     * Dragging over the menu is cancelled too. Cancelling the click does not
     * stop the drag: without this, dragging a block spreads it across slots.
     */
    @EventHandler(priority = EventPriority.HIGHEST, ignoreCancelled = true)
    public void onDrag(InventoryDragEvent event) {
        if (MenuHolder.of(event.getView().getTopInventory()) != null) {
            event.setCancelled(true);
        }
    }

    /**
     * First join: tell the API so it can credit the one-time welcome bonus.
     *
     * <p>The plugin does not check "first time" itself — the server can restart
     * and lose its local flag, and two replicas can see the same join. The API
     * owns the rule and answers whether THIS call paid.
     */
    @EventHandler
    public void onJoin(PlayerJoinEvent event) {
        session.join(event.getPlayer());
    }

    /**
     * Leaving mid-click: the HTTP callback may arrive after the disconnect.
     * Forgetting the player here avoids opening an inventory for someone who is
     * no longer online — and drops the per-player state with it.
     */
    @EventHandler
    public void onQuit(PlayerQuitEvent event) {
        session.forget(event.getPlayer().getUniqueId());
    }

    /** Slot to key of a rendered menu, for the holder and for diagnostics. */
    static Map<Integer, String> keys(Dto.Render render) {
        return MenuHolder.keys(render);
    }
}
