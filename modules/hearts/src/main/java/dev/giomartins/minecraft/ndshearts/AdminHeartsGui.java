package dev.giomartins.minecraft.ndshearts;

import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;
import java.util.UUID;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.NamedTextColor;
import com.destroystokyo.paper.profile.PlayerProfile;
import org.bukkit.Bukkit;
import org.bukkit.DyeColor;
import org.bukkit.Material;
import org.bukkit.Sound;
import org.bukkit.block.banner.Pattern;
import org.bukkit.block.banner.PatternType;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.inventory.InventoryClickEvent;
import org.bukkit.event.inventory.InventoryDragEvent;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryHolder;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.BannerMeta;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.inventory.meta.SkullMeta;

/**
 * The admin "Corações" tab — give and take hearts from a player.
 *
 * <p>## Two screens, one inventory
 *
 * The first is the LIST: one online player per head. The second is the GRID: the
 * catalog's hearts for the chosen player. Navigation between them is the
 * "Voltar" in the corner; the first goes back to {@code /ndsa}.
 *
 * <p>## Why it lives here and not in NascerDoSol
 *
 * The catalog (names, icons, effects) and ownership belong to NDSHearts. Duplicating the
 * catalog on the other side would require a second list to age on its own. NDS
 * only opens this screen through the reflection bridge — it does not know what a
 * heart is.
 *
 * <p>Click
 *
 * Left GIVES (takes from whoever had it, if it was someone else's), right TAKES — only if the
 * chosen player is the owner. The "Tirar todos" button exists because clearing 27
 * hearts one by one is the kind of task nobody finishes.
 */
final class AdminHeartsGui implements Listener {

    private static final int SIZE = 54;
    private static final int HEADER = 4;
    private static final int FIRST = 9;
    private static final int LAST = 44;
    private static final int BACK = 45;
    private static final int CLEAR = 49;
    private static final int CLOSE = 53;

    /** The state of an opening: who is viewing and whose hearts these are. */
    static final class Holder implements InventoryHolder {
        private final Player viewer;
        /** {@code null} = player list; otherwise, the grid target. */
        private UUID target;
        /** The players in the list, in slot order (slot = FIRST + index). */
        private List<UUID> roster = List.of();
        private Inventory inventory;

        Holder(Player viewer) {
            this.viewer = viewer;
        }

        @Override
        public Inventory getInventory() {
            return inventory;
        }
    }

    private final NdsHeartsPlugin plugin;

    AdminHeartsGui(NdsHeartsPlugin plugin) {
        this.plugin = plugin;
    }

    // ------------------------------------------------------------------ abertura

    /** Opens the tab: the player list first. */
    void open(Player viewer) {
        open(viewer, null);
    }

    private void open(Player viewer, UUID target) {
        Holder holder = new Holder(viewer);
        holder.target = target;
        holder.inventory = Bukkit.createInventory(holder, SIZE, title(target));
        draw(holder);
        viewer.openInventory(holder.inventory);
    }

    private Component title(UUID target) {
        if (target == null) {
            return Catalog.MM.deserialize("<dark_gray>☀ <red><bold>Corações <dark_gray>› <gray>admin");
        }
        return Catalog.MM.deserialize("<dark_gray>☀ <red><bold>Corações <dark_gray>› <gray>"
                + nameOf(target));
    }

    /** Redraws in the SAME inventory — without closing/opening on every click. */
    private void draw(Holder holder) {
        Inventory inv = holder.inventory;
        inv.clear();
        if (holder.target == null) {
            drawPlayers(holder, inv);
        } else {
            drawHearts(holder, inv);
        }
        controls(holder, inv);
    }

    // ------------------------------------------------------------------ lista

    private void drawPlayers(Holder holder, Inventory inv) {
        List<Player> online = new ArrayList<>(Bukkit.getOnlinePlayers());
        online.sort(Comparator.comparing(Player::getName, String.CASE_INSENSITIVE_ORDER));

        List<UUID> roster = new ArrayList<>(online.size());
        int slot = FIRST;
        for (Player p : online) {
            if (slot > LAST) {
                break;
            }
            roster.add(p.getUniqueId());
            inv.setItem(slot++, entry(p));
        }
        holder.roster = roster;

        inv.setItem(HEADER, info("&c&lCorações", List.of(
                Component.text("Escolha um jogador online.", NamedTextColor.GRAY),
                Component.text("Depois dê ou tire corações um a um.", NamedTextColor.GRAY),
                Component.empty(),
                Component.text("Esquerdo dá, direito tira.", NamedTextColor.YELLOW))));
    }

    private ItemStack entry(Player p) {
        int owned = plugin.store.ownedBy(p.getUniqueId()).size();
        int bonus = plugin.bonusHp(p.getUniqueId());
        ItemStack item = head(p.getUniqueId(), p.getName());
        ItemMeta meta = item.getItemMeta();
        meta.displayName(Catalog.MM.deserialize("<!italic><white>" + p.getName()));
        meta.lore(List.of(
                Component.text(owned + " corações (+" + bonus + " HP)", NamedTextColor.RED),
                Component.empty(),
                Component.text("Clique para abrir a coleção.", NamedTextColor.YELLOW)));
        item.setItemMeta(meta);
        return item;
    }

    // ------------------------------------------------------------------ grade

    private void drawHearts(Holder holder, Inventory inv) {
        Player target = Bukkit.getPlayer(holder.target);
        if (target == null) {
            // The target left with the screen open: go back to the list instead of
            // drawing a grid that can no longer act on anyone.
            holder.target = null;
            holder.viewer.sendMessage(Catalog.MM.deserialize(
                    "<red>O jogador saiu do servidor."));
            drawPlayers(holder, inv);
            return;
        }

        List<Heart> catalogue = new ArrayList<>(plugin.catalog.all());
        int slot = FIRST;
        for (Heart h : catalogue) {
            if (slot > LAST) {
                break;
            }
            inv.setItem(slot++, heart(target, h));
        }

        int owned = plugin.store.ownedBy(target.getUniqueId()).size();
        int bonus = plugin.bonusHp(target.getUniqueId());
        ItemStack header = head(target.getUniqueId(), target.getName());
        ItemMeta meta = header.getItemMeta();
        meta.displayName(Catalog.MM.deserialize("<!italic><red><bold>" + target.getName()));
        meta.lore(List.of(
                Component.text(owned + " corações (+" + bonus + " HP)", NamedTextColor.RED),
                Component.empty(),
                Component.text("Esquerdo dá, direito tira.", NamedTextColor.YELLOW),
                Component.text("O coração é único: dar toma de quem tem.", NamedTextColor.DARK_GRAY)));
        header.setItemMeta(meta);
        inv.setItem(HEADER, header);
    }

    private ItemStack heart(Player target, Heart h) {
        UUID owner = plugin.store.ownerOf(h.kind());
        boolean mine = target.getUniqueId().equals(owner);

        ItemStack item = new ItemStack(h.icon());
        ItemMeta meta = item.getItemMeta();
        meta.displayName(Catalog.MM.deserialize("<!italic>" + h.name()));

        List<Component> lore = new ArrayList<>();
        boolean active = mine && plugin.activeKinds(target.getUniqueId()).contains(h.kind());
        lore.add(Component.text(mine && !active
                ? "Selado — + " + (h.hearts() * 2) + " HP quando ativo"
                : "+ " + (h.hearts() * 2) + " HP", NamedTextColor.RED));
        for (String line : h.lore()) {
            lore.add(Catalog.MM.deserialize("<!italic>" + line));
        }
        lore.add(Component.empty());
        lore.addAll(HeartText.passives(h));
        lore.addAll(HeartText.cast(h));
        lore.addAll(HeartText.actives(h));
        lore.add(Component.empty());
        if (mine) {
            lore.add(Component.text("De " + target.getName() + ".", NamedTextColor.GREEN));
            lore.add(Component.text("Clique direito para tirar.", NamedTextColor.YELLOW));
        } else {
            lore.add(Component.text(target.getName() + " não tem este.", NamedTextColor.DARK_GRAY));
            if (owner != null) {
                lore.add(Component.text("Está com " + nameOf(owner) + ".", NamedTextColor.RED));
                lore.add(Component.text("Dar toma de " + nameOf(owner) + ".", NamedTextColor.DARK_GRAY));
            }
            lore.add(Component.text("Clique esquerdo para dar.", NamedTextColor.YELLOW));
        }
        meta.lore(lore);
        item.setItemMeta(meta);
        return item;
    }

    // ------------------------------------------------------------------ controles

    private void controls(Holder holder, Inventory inv) {
        ItemStack glass = new ItemStack(Material.GRAY_STAINED_GLASS_PANE);
        ItemMeta glassMeta = glass.getItemMeta();
        glassMeta.displayName(Component.text(" "));
        glass.setItemMeta(glassMeta);
        for (int slot = BACK + 1; slot < CLOSE; slot++) {
            inv.setItem(slot, glass);
        }

        // In the list, "Voltar" is /ndsa; in the grid, it goes back to the list.
        inv.setItem(BACK, banner(holder.target == null ? "&cVoltar" : "&cJogadores", List.of(
                new Pattern(DyeColor.WHITE, PatternType.RHOMBUS),
                new Pattern(DyeColor.BLACK, PatternType.HALF_VERTICAL_RIGHT),
                new Pattern(DyeColor.BLACK, PatternType.BORDER))));
        inv.setItem(CLOSE, banner("&cFechar", List.of(
                new Pattern(DyeColor.RED, PatternType.CROSS),
                new Pattern(DyeColor.BLACK, PatternType.BORDER))));

        if (holder.target != null) {
            int owned = plugin.store.ownedBy(holder.target).size();
            ItemStack clear = new ItemStack(Material.BARRIER);
            ItemMeta meta = clear.getItemMeta();
            meta.displayName(Catalog.MM.deserialize("<!italic><dark_red><bold>Tirar todos"));
            meta.lore(List.of(
                    Component.text("Remove os " + owned + " corações de " + nameOf(holder.target) + ".",
                            NamedTextColor.GRAY),
                    Component.empty(),
                    Component.text("Clique para limpar.", NamedTextColor.YELLOW)));
            clear.setItemMeta(meta);
            inv.setItem(CLEAR, clear);
        }
    }

    private ItemStack info(String name, List<Component> lore) {
        ItemStack item = new ItemStack(Material.HEART_OF_THE_SEA);
        ItemMeta meta = item.getItemMeta();
        meta.displayName(Catalog.MM.deserialize("<!italic>" + name));
        meta.lore(lore);
        item.setItemMeta(meta);
        return item;
    }

    private static ItemStack head(UUID id, String name) {
        ItemStack item = new ItemStack(Material.PLAYER_HEAD);
        SkullMeta meta = (SkullMeta) item.getItemMeta();
        PlayerProfile profile = Bukkit.createProfile(id, name);
        meta.setPlayerProfile(profile);
        item.setItemMeta(meta);
        return item;
    }

    private static ItemStack banner(String name, List<Pattern> patterns) {
        ItemStack item = new ItemStack(Material.BLACK_BANNER);
        BannerMeta meta = (BannerMeta) item.getItemMeta();
        meta.displayName(Catalog.MM.deserialize("<!italic>" + name));
        for (Pattern pattern : patterns) {
            meta.addPattern(pattern);
        }
        item.setItemMeta(meta);
        return item;
    }

    // ------------------------------------------------------------------ events

    @EventHandler
    public void onClick(InventoryClickEvent e) {
        if (!(e.getInventory().getHolder() instanceof Holder holder)) {
            return;
        }
        e.setCancelled(true);
        if (!(e.getWhoClicked() instanceof Player viewer) || !viewer.equals(holder.viewer)) {
            return;
        }
        int slot = e.getRawSlot();
        if (slot == CLOSE) {
            viewer.closeInventory();
            return;
        }
        if (slot == BACK) {
            if (holder.target == null) {
                viewer.closeInventory();
                // The tab is a /ndsa screen: "Voltar" returns to the panel.
                Bukkit.getScheduler().runTask(plugin, () -> viewer.performCommand("ndsa"));
            } else {
                holder.target = null;
                draw(holder);
            }
            return;
        }
        if (holder.target == null) {
            playersClick(holder, viewer, slot);
            return;
        }
        heartsClick(holder, viewer, slot, e.isRightClick(), e.isLeftClick());
    }

    private void playersClick(Holder holder, Player viewer, int slot) {
        if (slot < FIRST || slot > LAST) {
            viewer.playSound(viewer.getLocation(), Sound.UI_BUTTON_CLICK, 0.4f, 0.8f);
            return;
        }
        int index = slot - FIRST;
        if (index >= holder.roster.size()) {
            return;
        }
        holder.target = holder.roster.get(index);
        viewer.playSound(viewer.getLocation(), Sound.UI_BUTTON_CLICK, 0.7f, 1.4f);
        draw(holder);
    }

    private void heartsClick(Holder holder, Player viewer, int slot, boolean right, boolean left) {
        Player target = Bukkit.getPlayer(holder.target);
        if (target == null) {
            holder.target = null;
            draw(holder);
            return;
        }
        if (slot == CLEAR) {
            int removed = plugin.revokeAllHearts(target);
            viewer.sendMessage(Catalog.MM.deserialize("<gray>Removidos <white>" + removed
                    + "<gray> corações de <white>" + target.getName() + "<gray>."));
            if (removed > 0) {
                viewer.playSound(viewer.getLocation(), Sound.ENTITY_ITEM_BREAK, 0.8f, 0.7f);
            }
            draw(holder);
            return;
        }
        if (slot < FIRST || slot > LAST) {
            return;
        }
        List<Heart> catalogue = new ArrayList<>(plugin.catalog.all());
        int index = slot - FIRST;
        if (index >= catalogue.size()) {
            return;
        }
        Heart h = catalogue.get(index);

        if (right && !left) {
            if (plugin.revokeHeart(target, h)) {
                viewer.sendMessage(Catalog.MM.deserialize("<gray>Tirado <white>" + h.name()
                        + "<gray> de <white>" + target.getName() + "<gray>."));
                viewer.playSound(viewer.getLocation(), Sound.BLOCK_NOTE_BLOCK_BASS, 0.8f, 0.7f);
            } else {
                viewer.sendMessage(Catalog.MM.deserialize("<dark_gray>" + target.getName()
                        + " não tem este coração."));
            }
            draw(holder);
            return;
        }
        if (left) {
            if (target.getUniqueId().equals(plugin.store.ownerOf(h.kind()))) {
                viewer.sendMessage(Catalog.MM.deserialize("<dark_gray>" + target.getName()
                        + " já tem este coração."));
                return;
            }
            plugin.assignHeart(target, h);
            viewer.sendMessage(Catalog.MM.deserialize("<gray>Dado <white>" + h.name()
                    + "<gray> a <white>" + target.getName() + "<gray>."));
            viewer.playSound(viewer.getLocation(), Sound.ENTITY_PLAYER_LEVELUP, 0.6f, 1.6f);
            draw(holder);
        }
    }

    @EventHandler
    public void onDrag(InventoryDragEvent e) {
        if (e.getInventory().getHolder() instanceof Holder) {
            e.setCancelled(true);
        }
    }

    // ------------------------------------------------------------------ utilidades

    private static String nameOf(UUID id) {
        Player online = Bukkit.getPlayer(id);
        if (online != null) {
            return online.getName();
        }
        String name = Bukkit.getOfflinePlayer(id).getName();
        return name == null ? id.toString().substring(0, 8) : name;
    }
}
