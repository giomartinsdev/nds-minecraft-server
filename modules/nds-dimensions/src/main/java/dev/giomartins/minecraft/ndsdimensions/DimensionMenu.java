package dev.giomartins.minecraft.ndsdimensions;

import java.util.ArrayList;
import java.util.List;
import org.bukkit.Bukkit;
import org.bukkit.Material;
import org.bukkit.Sound;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.inventory.InventoryClickEvent;
import org.bukkit.event.inventory.InventoryDragEvent;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryHolder;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.ItemMeta;

/**
 * The two-option chest GUI opened by the Guardião.
 *
 * <p>A plain chest is intentional: Java clients see the server chest pattern
 * and Geyser translates the same inventory and click events for Bedrock
 * players. Only slots 11 and 15 are real buttons; every other click is
 * cancelled so no item can be moved.
 */
final class DimensionMenu implements Listener {

    private static final int SIZE = 27;
    private static final int SLOT_NETHER = 11;
    private static final int SLOT_END = 15;

    private final NdsDimensionsPlugin plugin;

    DimensionMenu(NdsDimensionsPlugin plugin) {
        this.plugin = plugin;
    }

    void open(Player player) {
        DimensionSettings settings = plugin.settings();
        Holder holder = new Holder();
        Inventory inventory = Bukkit.createInventory(holder, SIZE, Text.component(settings.guiTitle()));
        holder.attach(inventory);

        ItemStack filler = filler();
        for (int slot = 0; slot < SIZE; slot++) {
            inventory.setItem(slot, filler);
        }
        inventory.setItem(SLOT_NETHER, option(settings, player, DimensionSettings.NETHER,
                Material.NETHER_BRICKS, "button_nether"));
        inventory.setItem(SLOT_END, option(settings, player, DimensionSettings.END,
                Material.ENDER_EYE, "button_end"));
        player.openInventory(inventory);
        player.playSound(player.getLocation(), Sound.UI_BUTTON_CLICK, 0.6f, 1.2f);
    }

    private ItemStack filler() {
        ItemStack stack = new ItemStack(Material.GRAY_STAINED_GLASS_PANE);
        ItemMeta meta = stack.getItemMeta();
        if (meta != null) {
            meta.displayName(Text.itemText(" "));
            stack.setItemMeta(meta);
        }
        return stack;
    }

    private ItemStack option(DimensionSettings settings, Player player, String dimension,
                             Material material, String nameKey) {
        ItemStack stack = new ItemStack(material);
        ItemMeta meta = stack.getItemMeta();
        if (meta == null) {
            return stack;
        }
        meta.displayName(Text.itemText(settings.message(nameKey)));
        List<String> lore = new ArrayList<>();
        lore.add(settings.formatMessage("gui_price_line",
                "%price%", Long.toString(settings.price(dimension))));
        lore.add(settings.formatMessage("gui_duration_line",
                "%duration%", DimensionSettings.formatDuration(settings.durationSeconds(dimension))));
        lore.add(settings.formatMessage("gui_death_warning",
                "%dimension%", settings.dimensionName(dimension)));

        long now = System.currentTimeMillis();
        ActiveSession active = plugin.sessions().active(player.getUniqueId());
        if (active != null && active.dimension().equals(dimension)
                && active.expiresAtMillis() > now) {
            lore.add(settings.formatMessage("gui_status_active",
                    "%time%", DimensionSettings.formatTime(active.remainingSeconds(now))));
        } else {
            lore.add(settings.message("gui_status_none"));
        }
        meta.lore(Text.itemLore(lore));
        stack.setItemMeta(meta);
        return stack;
    }

    @EventHandler(priority = EventPriority.HIGHEST, ignoreCancelled = true)
    public void onClick(InventoryClickEvent event) {
        if (!(event.getWhoClicked() instanceof Player player)) {
            return;
        }
        Inventory top = event.getView().getTopInventory();
        if (!(top.getHolder() instanceof Holder)) {
            return;
        }
        event.setCancelled(true);
        if (event.getClickedInventory() == null || !event.getClickedInventory().equals(top)) {
            return;
        }
        int slot = event.getSlot();
        String dimension = slot == SLOT_NETHER ? DimensionSettings.NETHER
                : slot == SLOT_END ? DimensionSettings.END : null;
        if (dimension == null) {
            return;
        }
        player.closeInventory();
        Bukkit.getScheduler().runTask(plugin,
                () -> plugin.sessions().requestPurchase(player, dimension));
    }

    @EventHandler(priority = EventPriority.HIGHEST, ignoreCancelled = true)
    public void onDrag(InventoryDragEvent event) {
        if (event.getView().getTopInventory().getHolder() instanceof Holder) {
            event.setCancelled(true);
        }
    }

    private static final class Holder implements InventoryHolder {
        private Inventory inventory;

        void attach(Inventory inventory) {
            this.inventory = inventory;
        }

        @Override
        public Inventory getInventory() {
            return inventory;
        }
    }
}
