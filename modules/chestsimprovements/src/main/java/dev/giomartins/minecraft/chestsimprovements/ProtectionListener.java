package dev.giomartins.minecraft.chestsimprovements;

import org.bukkit.Location;
import org.bukkit.block.Block;
import org.bukkit.block.DoubleChest;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.block.BlockBreakEvent;
import org.bukkit.event.block.BlockExplodeEvent;
import org.bukkit.event.block.BlockPlaceEvent;
import org.bukkit.event.entity.EntityExplodeEvent;
import org.bukkit.event.inventory.InventoryMoveItemEvent;
import org.bukkit.event.player.PlayerInteractEvent;
import org.bukkit.inventory.BlockInventoryHolder;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryHolder;
import org.bukkit.inventory.ItemStack;

/** Physical protection, lock registration, GUI routing and hopper faces. */
public final class ProtectionListener implements Listener {

    private final ChestSimPlugin plugin;
    private final LockService lock;
    private final StateStore store;
    private final GuiManager gui;

    public ProtectionListener(ChestSimPlugin plugin, LockService lock, StateStore store, GuiManager gui) {
        this.plugin = plugin;
        this.lock = lock;
        this.store = store;
        this.gui = gui;
    }

    private void msg(Player player, String text) {
        player.sendMessage(ItemCatalog.text(text));
    }

    /* --------------------------------------------------------------- place */

    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onPlace(BlockPlaceEvent event) {
        Player player = event.getPlayer();
        Block block = event.getBlockPlaced();
        if (!LockService.isLockable(block.getType())) {
            return;
        }
        if (LockService.isChestBlock(block.getType())) {
            // The placed block can still report SINGLE during BlockPlaceEvent:
            // the server only updates the pair after the event. Reconcile on the
            // next tick, when the real LEFT/RIGHT state is available.
            org.bukkit.Bukkit.getScheduler().runTask(plugin, () -> reconcileChestPlace(block, player));
            return;
        }
        lock.ensure(block, player);
    }

    private void reconcileChestPlace(Block block, Player player) {
        if (!LockService.isChestBlock(block.getType())) {
            return;
        }
        BlockKey canonical = lock.keyOf(block);
        BlockKey other = lock.otherHalfKey(block);
        boolean doubleChest = other != null;
        if (doubleChest && !other.equals(canonical)
                && store.container(canonical) == null
                && store.container(other) != null) {
            // A new half joined an already locked chest: move the lock to
            // the canonical (right) half instead of creating a new lock
            // (or overwriting the existing owner with the placer).
            store.moveContainer(other, canonical);
            lock.moveContainer(other, canonical).whenComplete((moved, err) -> {
                if (err != null) {
                    plugin.getLogger().warning("move lock " + other + " -> " + canonical + ": " + err.getMessage());
                }
            });
            return;
        }
        if (store.container(canonical) == null) {
            if (doubleChest) {
                lock.ensureAsync(block, player).whenComplete((created, err) -> {
                    if (err != null) {
                        plugin.getLogger().warning("ensure double chest " + canonical + ": " + err.getMessage());
                    }
                });
            } else {
                lock.ensure(block, player);
            }
        }
    }

    /* --------------------------------------------------------------- break */

    @EventHandler(priority = EventPriority.HIGHEST, ignoreCancelled = true)
    public void onBreak(BlockBreakEvent event) {
        Player player = event.getPlayer();
        Block block = event.getBlock();
        if (!LockService.isLockable(block.getType())) {
            return;
        }
        BlockKey key = lock.keyOf(block);
        ContainerInfo info = store.container(key);
        if (info == null) {
            return;
        }
        if (!info.canUse(player.getUniqueId())) {
            event.setCancelled(true);
            msg(player, "&cEsse bloco está trancado por " + info.ownerName + ".");
            return;
        }
        BlockKey partner = lock.otherHalfKey(block);
        if (partner != null) {
            // Breaking one half of a double chest: the remaining half stays
            // locked. If the canonical (right) half was broken, the lock must
            // move to the remaining single half.
            if (!partner.equals(key)) {
                store.moveContainer(key, partner);
                lock.moveContainer(key, partner).whenComplete((moved, err) -> {
                    if (err != null) {
                        plugin.getLogger().warning("move broken double " + key + " -> " + partner + ": " + err.getMessage());
                    }
                });
            }
            return;
        }
        lock.deleteContainer(key, player.getUniqueId()).whenComplete((res, err) -> {
            if (err != null) {
                plugin.getLogger().warning("delete lock " + key + ": " + err.getMessage());
            }
        });
    }

    /* ------------------------------------------------------------- interact */

    @EventHandler(priority = EventPriority.HIGHEST)
    public void onInteract(PlayerInteractEvent event) {
        if (event.getAction() != org.bukkit.event.block.Action.RIGHT_CLICK_BLOCK) {
            return;
        }
        Block block = event.getClickedBlock();
        if (block == null) {
            return;
        }
        Player player = event.getPlayer();
        if (!LockService.isLockable(block.getType())) {
            return;
        }
        ItemStack hand = event.getItem();
        boolean emptyHand = hand == null || hand.getType().isAir();
        BlockKey key = lock.keyOf(block);

        // Sneaking with an item in hand is a placement gesture (e.g. placing
        // another chest next to a locked one). Never open a menu/GUI here:
        // let vanilla place the block and fire BlockPlaceEvent.
        if (player.isSneaking() && !emptyHand) {
            return;
        }

        // Shift + right click with an empty hand: management menu.
        if (player.isSneaking()) {
            event.setCancelled(true);
            ContainerInfo info = store.container(key);
            if (info == null) {
                lock.ensure(block, player);
                msg(player, "&aBaú trancado. Agora só você e autorizados podem abrir.");
                gui.openMenu(player, key);
                return;
            }
            if (!info.isOwner(player.getUniqueId())) {
                if (info.canUse(player.getUniqueId())) {
                    msg(player, "&cSó o dono pode abrir o menu.");
                } else {
                    msg(player, "&cEsse bloco está trancado por " + info.ownerName + ".");
                }
                return;
            }
            gui.openMenu(player, key);
            return;
        }

        // Normal interaction: authorize, password prompt, open. Existing
        // unlocked containers (legacy ChestLockLite never auto-locked on
        // place) stay unlocked; only placed blocks and the explicit
        // Shift+clique action create a new lock. This prevents the first
        // player to open an old/community chest from stealing ownership.
        ContainerInfo info = store.container(key);
        if (info == null) {
            return;
        }
        LockService.Access access = lock.access(info, player.getUniqueId());
        if (GuiManager.canAdmin(player)
                && (access == LockService.Access.DENIED || access == LockService.Access.NEEDS_PASSWORD)) {
            msg(player, "&eAviso: este bloco está trancado por &f" + info.ownerName + "&e. Você abriu como OP.");
            return;
        }
        switch (access) {
            case ALLOWED_OWNER, ALLOWED_TRUSTED, UNLOCKED_SESSION -> {
                // Normal right-click lets vanilla open the real container even
                // while holding an item. Only the management menu (Shift+click)
                // requires an empty hand.
            }
            case NEEDS_PASSWORD -> {
                event.setCancelled(true);
                gui.askEnterPassword(player, key);
            }
            case DENIED -> {
                event.setCancelled(true);
                msg(player, "&cEsse bloco está trancado por " + info.ownerName + ".");
            }
        }
    }

    /* ------------------------------------------------------------- hoppers */

    @EventHandler(priority = EventPriority.HIGHEST, ignoreCancelled = true)
    public void onInventoryMove(InventoryMoveItemEvent event) {
        Block source = blockOf(event.getSource());
        Block dest = blockOf(event.getDestination());
        if (source != null && LockService.isLockable(source.getType())) {
            ContainerInfo info = store.container(lock.keyOf(source));
            if (info != null) {
                if (dest == null || !info.faceEnabled(faceFrom(source, dest))) {
                    event.setCancelled(true);
                    return;
                }
            }
        }
        if (dest != null && LockService.isLockable(dest.getType())) {
            ContainerInfo info = store.container(lock.keyOf(dest));
            if (info != null) {
                if (source == null || !info.faceEnabled(faceFrom(dest, source))) {
                    event.setCancelled(true);
                }
            }
        }
    }

    static Block blockOf(Inventory inventory) {
        if (inventory == null) {
            return null;
        }
        InventoryHolder holder = inventory.getHolder();
        if (holder instanceof BlockInventoryHolder bib) {
            return bib.getBlock();
        }
        if (holder instanceof DoubleChest dc && dc.getLocation() != null) {
            return dc.getLocation().getBlock();
        }
        if (holder instanceof Entity entity) {
            // Minecarts with a hopper/chest are inventories owned by an entity,
            // not a block. Use the block occupied by the entity so the hopper
            // face check sees carts above/below/beside locked containers (e.g.
            // a hopper minecart on the rail above a locked hopper uses UP).
            Location location = entity.getLocation();
            if (location != null && location.getWorld() != null) {
                return location.getBlock();
            }
        }
        return null;
    }

    static String faceFrom(Block from, Block to) {
        int dx = to.getX() - from.getX();
        int dy = to.getY() - from.getY();
        int dz = to.getZ() - from.getZ();
        if (dy > 0) {
            return "UP";
        }
        if (dy < 0) {
            return "DOWN";
        }
        if (dz < 0) {
            return "NORTH";
        }
        if (dz > 0) {
            return "SOUTH";
        }
        if (dx > 0) {
            return "EAST";
        }
        return "WEST";
    }

    /* ------------------------------------------------------------ explosions */

    @EventHandler(priority = EventPriority.HIGHEST)
    public void onEntityExplode(EntityExplodeEvent event) {
        event.blockList().removeIf(this::protectedFromExplosion);
    }

    @EventHandler(priority = EventPriority.HIGHEST)
    public void onBlockExplode(BlockExplodeEvent event) {
        event.blockList().removeIf(this::protectedFromExplosion);
    }

    private boolean protectedFromExplosion(Block block) {
        if (LockService.isLockable(block.getType())) {
            return store.container(lock.keyOf(block)) != null;
        }
        return false;
    }
}
