package dev.giomartins.minecraft.chestsimprovements;

import java.util.ArrayList;
import java.util.List;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.World;
import org.bukkit.block.Block;
import org.bukkit.block.DoubleChest;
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
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryHolder;
import org.bukkit.inventory.ItemStack;

/** Physical protection, lock registration, GUI routing and hopper faces. */
public final class ProtectionListener implements Listener {

    private final ChestSimPlugin plugin;
    private final LockService lock;
    private final StateStore store;
    private final ItemCatalog items;
    private final GuiManager gui;

    public ProtectionListener(ChestSimPlugin plugin, LockService lock, StateStore store, ItemCatalog items, GuiManager gui) {
        this.plugin = plugin;
        this.lock = lock;
        this.store = store;
        this.items = items;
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
        ItemStack hand = event.getItemInHand();
        String tier = items.tierOfChest(hand);
        if (!LockService.isLockable(block.getType())) {
            return;
        }
        String finalTier = tier == null ? "vanilla" : tier;
        if (LockService.isChestBlock(block.getType())) {
            // The placed block can still report SINGLE during BlockPlaceEvent:
            // the server only updates the pair after the event. Reconcile on the
            // next tick, when the real LEFT/RIGHT state is available.
            org.bukkit.Bukkit.getScheduler().runTask(plugin, () -> reconcileChestPlace(block, player, finalTier));
            return;
        }
        lock.ensure(block, player, finalTier);
    }

    private void reconcileChestPlace(Block block, Player player, String tier) {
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
                    return;
                }
                lock.setDouble(canonical, true).whenComplete((updated, err2) -> {
                    if (err2 != null) {
                        plugin.getLogger().warning("double chest " + canonical + ": " + err2.getMessage());
                    }
                    plugin.sync(() -> plugin.visuals().requestReconcile());
                });
            });
            plugin.visuals().requestReconcile();
            return;
        }
        ContainerInfo existing = store.container(canonical);
        if (existing == null) {
            if (doubleChest) {
                lock.ensureAsync(block, player, tier).whenComplete((created, err) -> {
                    if (err != null) {
                        plugin.getLogger().warning("ensure double chest " + canonical + ": " + err.getMessage());
                        return;
                    }
                    lock.setDouble(canonical, true).whenComplete((updated, err2) -> {
                        if (err2 != null) {
                            plugin.getLogger().warning("double chest " + canonical + ": " + err2.getMessage());
                        }
                        plugin.sync(() -> plugin.visuals().requestReconcile());
                    });
                });
            } else {
                lock.ensure(block, player, tier);
            }
            plugin.visuals().requestReconcile();
            return;
        }
        if (doubleChest && !existing.doubleChest) {
            lock.setDouble(canonical, true).whenComplete((updated, err) -> {
                if (err != null) {
                    plugin.getLogger().warning("double chest " + canonical + ": " + err.getMessage());
                }
                plugin.sync(() -> plugin.visuals().requestReconcile());
            });
        } else if (!doubleChest && existing.doubleChest) {
            lock.setDouble(canonical, false).whenComplete((updated, err) -> {
                if (err != null) {
                    plugin.getLogger().warning("single chest " + canonical + ": " + err.getMessage());
                }
                plugin.sync(() -> plugin.visuals().requestReconcile());
            });
        }
        plugin.visuals().requestReconcile();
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
        if (info.expanded()) {
            event.setCancelled(true);
            breakExpandedChest(player, block, key, info);
            return;
        }
        lock.deleteContainer(key, player.getUniqueId()).whenComplete((res, err) -> {
            if (err != null) {
                plugin.getLogger().warning("delete lock " + key + ": " + err.getMessage());
            }
            plugin.sync(() -> plugin.visuals().requestReconcile());
        });
        plugin.visuals().requestReconcile();
    }

    private void breakExpandedChest(Player player, Block block, BlockKey key, ContainerInfo info) {
        World world = block.getWorld();
        Location dropAt = block.getLocation().add(0.5, 0.5, 0.5);
        String chestItem = items.chestItemForTier(info.tier);
        if (chestItem != null) {
            world.dropItemNaturally(dropAt, items.create(chestItem));
        }
        List<String> stored = info.items == null ? new ArrayList<>() : new ArrayList<>(info.items);
        BlockKey partner = lock.otherHalfKey(block);
        if (partner != null) {
            // Double chest: the broken half returns one chest item and the
            // remaining half stays as a single upgraded chest with the base
            // capacity. Slots beyond the single capacity are dropped here.
            int baseCapacity = store.capacityFor(info.tier);
            for (int i = baseCapacity; i < stored.size(); i++) {
                ItemStack stack = ItemCodec.decodeStack(stored.get(i));
                if (stack != null) {
                    world.dropItemNaturally(dropAt, stack);
                }
            }
            block.setType(Material.AIR, true);
            BlockKey remaining = partner;
            if (!key.equals(remaining)) {
                store.moveContainer(key, remaining);
                lock.moveContainer(key, remaining).whenComplete((moved, err) -> {
                    if (err != null) {
                        plugin.getLogger().warning("move broken double " + key + " -> " + remaining + ": " + err.getMessage());
                        plugin.sync(() -> plugin.visuals().requestReconcile());
                        return;
                    }
                    lock.setDouble(remaining, false).whenComplete((updated, err2) -> {
                        if (err2 != null) {
                            plugin.getLogger().warning("shrink double " + remaining + ": " + err2.getMessage());
                        }
                        plugin.sync(() -> plugin.visuals().requestReconcile());
                    });
                });
            } else {
                lock.setDouble(remaining, false).whenComplete((updated, err) -> {
                    if (err != null) {
                        plugin.getLogger().warning("shrink double " + remaining + ": " + err.getMessage());
                    }
                    plugin.sync(() -> plugin.visuals().requestReconcile());
                });
            }
            plugin.visuals().requestReconcile();
            return;
        }
        for (String encoded : stored) {
            ItemStack stack = ItemCodec.decodeStack(encoded);
            if (stack != null) {
                world.dropItemNaturally(dropAt, stack);
            }
        }
        info.items = null;
        block.setType(Material.AIR, true);
        lock.deleteContainer(key, player.getUniqueId()).whenComplete((res, err) -> {
            if (err != null) {
                plugin.getLogger().warning("delete expanded chest " + key + ": " + err.getMessage());
            }
            plugin.sync(() -> plugin.visuals().requestReconcile());
        });
        plugin.visuals().requestReconcile();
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
        String chestTier = items.tierOfChest(hand);
        BlockKey key = lock.keyOf(block);

        // Sneaking with an item in hand is a placement gesture (e.g. placing
        // another chest next to a locked one). Never open a menu/GUI here:
        // let vanilla place the block and fire BlockPlaceEvent.
        if (player.isSneaking() && !emptyHand) {
            return;
        }

        // Upgrade with a chest-tier item (right-click, not sneaking).
        if (chestTier != null && !player.isSneaking()) {
            event.setCancelled(true);
            ContainerInfo info = store.container(key);
            if (info == null) {
                msg(player, "&eEste bloco ainda não está trancado. Use Shift+clique para trancar primeiro.");
                return;
            }
            final ContainerInfo targetInfo = info;
            if (!targetInfo.isOwner(player.getUniqueId())) {
                msg(player, "&cSó o dono pode melhorar este baú.");
                return;
            }
            String targetTier = chestTier;
            if (targetInfo.tier.equals(targetTier)) {
                msg(player, "&eEste baú já é desse tier.");
                return;
            }
            if (tierIndex(targetTier) < tierIndex(targetInfo.tier)) {
                msg(player, "&cVocê não pode rebaixar um baú.");
                return;
            }
            final String finalTier = targetTier;
            lock.setTier(key, player.getUniqueId(), finalTier).whenComplete((updated, err) -> {
                if (err != null) {
                    plugin.getLogger().warning("chest tier: " + err.getMessage());
                    plugin.sync(() -> msg(player, "&cNão consegui melhorar o baú."));
                    return;
                }
                plugin.sync(() -> {
                    consumeOne(player, event.getHand(), finalTier);
                    plugin.visuals().requestReconcile();
                    msg(player, "&aBaú melhorado para &f" + finalTier + "&a!");
                });
            });
            return;
        }

        // Shift + right click with an empty hand: management menu.
        if (player.isSneaking()) {
            event.setCancelled(true);
            ContainerInfo info = store.container(key);
            if (info == null) {
                info = lock.ensure(block, player, "vanilla");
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
            if (info.expanded()) {
                event.setCancelled(true);
                if (!emptyHand) {
                    msg(player, "&7Esvazie a mão para abrir a interface do baú.");
                    return;
                }
                gui.openExpandedChestForPlayer(player, key);
            }
            return;
        }
        switch (access) {
            case ALLOWED_OWNER, ALLOWED_TRUSTED, UNLOCKED_SESSION -> {
                if (!emptyHand) {
                    event.setCancelled(true);
                    msg(player, "&7Esvazie a mão para abrir a interface do baú.");
                    return;
                }
                if (info.expanded()) {
                    event.setCancelled(true);
                    gui.openExpandedChestForPlayer(player, key);
                }
                // vanilla: let the event open the real container
            }
            case NEEDS_PASSWORD -> {
                event.setCancelled(true);
                if (!emptyHand) {
                    msg(player, "&7Esvazie a mão para abrir a interface do baú.");
                    return;
                }
                gui.askEnterPassword(player, key);
            }
            case DENIED -> {
                event.setCancelled(true);
                msg(player, "&cEsse bloco está trancado por " + info.ownerName + ".");
            }
        }
    }

    private static int tierIndex(String tier) {
        return switch (tier == null ? "vanilla" : tier) {
            case "copper" -> 1;
            case "iron" -> 2;
            case "gold" -> 3;
            case "diamond" -> 4;
            case "netherite" -> 5;
            default -> 0;
        };
    }

    private static void consumeOne(Player player, EquipmentSlot hand, String tier) {
        // Tier item is not essential to the consume call; remove the held chest
        // item that matches the requested tier when possible.
        ItemStack held = hand == EquipmentSlot.OFF_HAND
                ? player.getInventory().getItemInOffHand()
                : player.getInventory().getItemInMainHand();
        if (held == null || held.getType().isAir()) {
            return;
        }
        held.setAmount(held.getAmount() - 1);
        if (held.getAmount() <= 0) {
            held = null;
        }
        if (hand == EquipmentSlot.OFF_HAND) {
            player.getInventory().setItemInOffHand(held);
        } else {
            player.getInventory().setItemInMainHand(held);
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

    private static Block blockOf(Inventory inventory) {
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
        return null;
    }

    private static String faceFrom(Block from, Block to) {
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
