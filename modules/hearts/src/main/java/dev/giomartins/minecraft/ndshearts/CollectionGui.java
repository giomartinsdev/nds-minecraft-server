package dev.giomartins.minecraft.ndshearts;

import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;
import java.util.Locale;
import java.util.UUID;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.NamedTextColor;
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
 * The collection — what the player has, what each heart DOES, and donation.
 *
 * <p>## Pattern of the other menus
 *
 * 54 slots (6 rows), header in 4, content in the middle rows, control
 * bar in 45..53 with glass, "Voltar" in 45 and "Fechar" in 53 — the same
 * design as the virtual chest and the shelf.
 *
 * <p>Describe, not just list
 *
 * Each icon shows the passive and the active triggers in Portuguese, generated from the
 * same {@link Heart} that the engine uses ({@link HeartText}). The player knows what they
 * gained before gaining it — including on hearts they do not own yet.
 *
 * <p>Donate
 *
 * Left click on a heart of YOURS opens the list of online players; choosing one
 * transfers ownership (the heart remains unique: it changes owner). No item, no
 * command: it is the same screen, one step further.
 */
final class CollectionGui implements Listener {

    private static final int SIZE = 54;
    private static final int HEADER = 4;
    private static final int FIRST = 9;
    private static final int LAST = 44;
    private static final int BACK = 45;
    /** "Como usar": the cast trigger, once, instead of on 30 lore lines. */
    private static final int HOW_TO = 49;
    private static final int CLOSE = 53;

    /** The collection marker. */
    static final class Holder implements InventoryHolder {
        private Inventory inventory;

        void set(Inventory inventory) {
            this.inventory = inventory;
        }

        @Override
        public Inventory getInventory() {
            return inventory;
        }
    }

    /** The "para quem?" screen marker. */
    static final class TransferHolder implements InventoryHolder {
        private final Heart heart;
        private final List<UUID> roster = new ArrayList<>();
        private Inventory inventory;

        TransferHolder(Heart heart) {
            this.heart = heart;
        }

        @Override
        public Inventory getInventory() {
            return inventory;
        }
    }

    private final NdsHeartsPlugin plugin;

    CollectionGui(NdsHeartsPlugin plugin) {
        this.plugin = plugin;
    }

    void open(Player p) {
        Holder holder = new Holder();
        Inventory inv = Bukkit.createInventory(holder, SIZE,
                Catalog.MM.deserialize("<dark_gray>☀ <light_purple><bold>Corações"));
        holder.set(inv);
        fill(inv, p, new ArrayList<>(plugin.catalog.all()));
        p.openInventory(inv);
    }

    private void fill(Inventory inv, Player p, List<Heart> catalogue) {
        inv.setItem(HEADER, header(p));
        int slot = FIRST;
        for (Heart h : catalogue) {
            if (slot > LAST) {
                break;
            }
            inv.setItem(slot++, icon(p, h));
        }
        controlRow(inv, "&cVoltar", "&cFechar");
        inv.setItem(HOW_TO, howTo());
    }

    /**
     * The "Como usar" card: the cast trigger said ONCE.
     *
     * <p>Before, the line "F (PC) / 3 agachadas (celular)" repeated in the lore of
     * every heart. It is the same number for all 30 — repeating it only wasted space.
     * Here is the only place that explains the button, and it also explains the order
     * (first ready cast, not a choice).
     */
    private static ItemStack howTo() {
        ItemStack item = new ItemStack(Material.ENCHANTED_BOOK);
        ItemMeta meta = item.getItemMeta();
        meta.displayName(Catalog.MM.deserialize("<!italic><light_purple>Como usar"));
        meta.lore(List.of(
                Catalog.MM.deserialize("<!italic><dark_aqua>PC: <aqua>tecla F <dark_gray>(trocar de mão)"),
                Catalog.MM.deserialize("<!italic><dark_aqua>Celular: <aqua>3 agachadas <dark_gray>seguidas"),
                Component.empty(),
                Catalog.MM.deserialize(
                        "<!italic><gray>Dispara o primeiro coração <aqua>pronto<gray>."),
                Catalog.MM.deserialize(
                        "<!italic><gray>O nome aparece na barra de ação."),
                Component.empty(),
                Catalog.MM.deserialize(
                        "<!italic><dark_gray>O celular não tem a tecla F: o Bedrock"),
                Catalog.MM.deserialize(
                        "<!italic><dark_gray>estável não tem botão de trocar de mão.")));
        item.setItemMeta(meta);
        return item;
    }

    /**
     * The control bar: glass between the corners, "Voltar" in 45 and "Fechar" in
     * 53. Same design as the virtual chest; nothing here becomes an item (the click is cancelled).
     */
    private void controlRow(Inventory inv, String back, String close) {
        ItemStack glass = new ItemStack(Material.GRAY_STAINED_GLASS_PANE);
        ItemMeta meta = glass.getItemMeta();
        meta.displayName(Component.text(" "));
        glass.setItemMeta(meta);
        for (int slot = BACK + 1; slot < CLOSE; slot++) {
            inv.setItem(slot, glass);
        }
        inv.setItem(BACK, banner(back, List.of(
                new Pattern(DyeColor.WHITE, PatternType.RHOMBUS),
                new Pattern(DyeColor.BLACK, PatternType.HALF_VERTICAL_RIGHT),
                new Pattern(DyeColor.BLACK, PatternType.BORDER))));
        inv.setItem(CLOSE, banner(close, List.of(
                new Pattern(DyeColor.RED, PatternType.CROSS),
                new Pattern(DyeColor.BLACK, PatternType.BORDER))));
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

    private ItemStack header(Player p) {
        int owned = plugin.ownedCount(p.getUniqueId());
        List<String> active = plugin.activeKinds(p.getUniqueId());
        int sealed = owned - active.size();
        int bonus = 0;
        for (String kind : active) {
            Heart h = plugin.catalog.get(kind);
            if (h != null) {
                bonus += h.hearts() * 2;
            }
        }
        List<Component> lore = new ArrayList<>();
        lore.add(Component.text(owned + " corações no seu peito", NamedTextColor.GRAY));
        lore.add(Component.text("+ " + bonus + " HP de vida máxima", NamedTextColor.RED));
        int cap = plugin.rules == null ? 0 : plugin.rules.maxHearts;
        if (cap > 0) {
            lore.add(Component.text("Ativos: " + active.size() + " de " + cap + " no máximo",
                    NamedTextColor.GRAY));
        }
        if (sealed > 0) {
            lore.add(Component.text("Selados: " + sealed
                    + " (não contam vida nem efeitos)", NamedTextColor.GOLD));
            lore.add(Component.text("Reduza a coleção até "
                    + sealDay(plugin.sealUntil(p.getUniqueId())) + ".", NamedTextColor.GOLD));
            lore.add(Component.empty());
            lore.add(Component.text("Clique num selado para ativá-lo;", NamedTextColor.YELLOW));
            lore.add(Component.text("o prazo do selo NÃO reinicia.", NamedTextColor.YELLOW));
        }
        lore.add(Component.empty());
        lore.add(Component.text("Clique num coração ativo para dá-lo", NamedTextColor.YELLOW));
        lore.add(Component.text("a outro jogador.", NamedTextColor.YELLOW));
        lore.add(Component.empty());
        lore.add(Component.text("Matar jogador não rouba coração.", NamedTextColor.DARK_GRAY));
        lore.add(Component.text("Venda a posse na loja pelo menu do servidor.", NamedTextColor.DARK_GRAY));

        ItemStack item = new ItemStack(Material.HEART_OF_THE_SEA);
        ItemMeta meta = item.getItemMeta();
        meta.displayName(Catalog.MM.deserialize("<!italic><light_purple><bold>Sua coleção"));
        meta.lore(lore);
        item.setItemMeta(meta);
        return item;
    }

    private ItemStack icon(Player p, Heart h) {
        UUID owner = plugin.store.ownerOf(h.kind());
        boolean mine = p.getUniqueId().equals(owner);
        boolean shiny = plugin.isShiny(h.kind());
        String shine = shiny ? "<gold>✦</gold> " : "";

        if (!mine) {
            ItemStack locked = new ItemStack(Material.GRAY_STAINED_GLASS_PANE);
            ItemMeta meta = locked.getItemMeta();
            meta.displayName(Catalog.MM.deserialize("<!italic><dark_gray>" + shine + h.name()));
            List<Component> lore = new ArrayList<>();
            lore.add(Component.text("Você não tem este coração.", NamedTextColor.DARK_GRAY));
            lore.add(Component.text("+ " + (h.hearts() * 2) + " HP quando tiver",
                    NamedTextColor.RED));
            if (shiny) {
                lore.add(Component.text("✦ Variante shiny já encontrada.",
                        NamedTextColor.GOLD));
            }
            for (String line : h.lore()) {
                lore.add(Catalog.MM.deserialize("<!italic>" + line));
            }
            lore.add(Component.empty());
            lore.addAll(HeartText.passives(h));
            lore.addAll(HeartText.cast(h));
            lore.addAll(HeartText.actives(h));
            lore.add(Component.empty());
            if (owner == null) {
                lore.addAll(acquireLines(p, h));
            } else {
                lore.add(Component.text("Em posse de " + ownerName(owner), NamedTextColor.RED));
                lore.add(Component.text("Só se toma matando o dono.", NamedTextColor.DARK_GRAY));
            }
            meta.lore(lore);
            locked.setItemMeta(meta);
            return locked;
        }

        boolean active = plugin.activeKinds(p.getUniqueId()).contains(h.kind());
        ItemStack item = new ItemStack(h.icon());
        ItemMeta meta = item.getItemMeta();
        List<Component> lore = new ArrayList<>();
        if (active) {
            meta.displayName(Catalog.MM.deserialize("<!italic>" + shine + h.name()));
            lore.add(Component.text("Ativo — + " + (h.hearts() * 2) + " HP",
                    NamedTextColor.GREEN));
        } else {
            meta.displayName(Catalog.MM.deserialize("<!italic><gold>" + shine + h.name()));
            lore.add(Component.text("Selado — não conta +HP", NamedTextColor.GOLD));
            lore.add(Component.text("nem passivas nem habilidades.", NamedTextColor.GOLD));
            lore.add(Component.text("Prazo: até "
                    + sealDay(plugin.sealUntil(p.getUniqueId())) + ".", NamedTextColor.GOLD));
        }
        if (shiny) {
            lore.add(Component.text("✦ Shiny — variante rara e permanente.",
                    NamedTextColor.GOLD));
        }
        for (String line : h.lore()) {
            lore.add(Catalog.MM.deserialize("<!italic>" + line));
        }
        lore.add(Component.empty());
        lore.addAll(HeartText.passives(h));
        lore.addAll(HeartText.cast(h));
        lore.addAll(HeartText.actives(h));
        lore.add(Component.empty());
        if (active) {
            lore.add(Component.text("Clique esquerdo: dar a outro jogador.",
                    NamedTextColor.YELLOW));
        } else {
            lore.add(Component.text("Clique: ativar no lugar do ativo", NamedTextColor.YELLOW));
            lore.add(Component.text("de menor bônus (o prazo não reinicia).",
                    NamedTextColor.YELLOW));
        }
        meta.lore(lore);
        item.setItemMeta(meta);
        return item;
    }

    /** Day (no time) of the seal expiry — never a timer. */
    private static String sealDay(long until) {
        if (until <= 0) {
            return "—";
        }
        return java.time.Instant.ofEpochMilli(until)
                .atZone(java.time.ZoneId.systemDefault())
                .format(java.time.format.DateTimeFormatter.ofPattern("dd/MM"));
    }

    private List<Component> acquireLines(Player p, Heart h) {
        List<Component> lines = new ArrayList<>();
        Heart.Acquire a = h.acquire();
        if (Heart.Acquire.USE_ITEM.equals(a.type())) {
            lines.add(Component.text("Use: " + pretty(a.item() == null ? "?" : a.item().name()),
                    NamedTextColor.YELLOW));
        } else if (Heart.Acquire.CRAFT.equals(a.type())) {
            // The grid does NOT enter here: it is in the crafting table recipe book
            // (o `discover` do Recipes a entrega pronta). Desenhar "HHH/G G..."
            // across 30 lore lines it was noise, and the book already shows it with an icon.
            lines.add(Component.text("Craftável — veja o livro da bancada.",
                    NamedTextColor.AQUA));
            UUID owner = plugin.store.ownerOf(h.kind());
            if (owner != null) {
                lines.add(Component.text(owner.equals(p.getUniqueId())
                        ? "Você já tem."
                        : "Já pertence a outro jogador.", NamedTextColor.RED));
            }
        } else if (a.encounter()) {
            String mob = pretty(a.entity());
            lines.add(Component.text("Encontre ao matar " + mob, NamedTextColor.YELLOW));
            lines.add(Component.text("Chance: 1 em "
                    + NdsHeartsPlugin.oneIn(a.chance()) + " por abate",
                    NamedTextColor.GRAY));
            if (a.anySource()) {
                lines.add(Component.text("Conta qualquer fonte (spawner/ovo).",
                        NamedTextColor.DARK_GRAY));
            }
            double price = plugin.priceOf(h.kind());
            if (price > 1.0) {
                lines.add(Component.text("Reconquista: chance ÷ "
                        + String.format(Locale.ROOT, "%.2f", price),
                        NamedTextColor.RED));
            }
        } else {
            int progress = plugin.store.progress(p.getUniqueId(), h.kind());
            String mob = pretty(a.entity());
            lines.add(Component.text("Mate " + a.count() + "x " + mob,
                    NamedTextColor.YELLOW));
            if (progress > 0) {
                lines.add(Component.text("Progresso: " + progress + "/" + a.count(),
                        NamedTextColor.GRAY));
            }
        }
        return lines;
    }

    // ------------------------------------------------------------------ donation

    /** "Para quem?" — the list of online players, without the donor themselves. */
    private void openTransfer(Player from, Heart h) {
        TransferHolder holder = new TransferHolder(h);
        Inventory inv = Bukkit.createInventory(holder, SIZE,
                Catalog.MM.deserialize("<dark_gray>☀ <light_purple><bold>Dar <gray>› <white>"
                        + h.name()));
        holder.inventory = inv;

        List<Player> online = new ArrayList<>(Bukkit.getOnlinePlayers());
        online.sort(Comparator.comparing(Player::getName, String.CASE_INSENSITIVE_ORDER));
        int slot = FIRST;
        for (Player target : online) {
            if (target.getUniqueId().equals(from.getUniqueId())) {
                continue;
            }
            if (slot > LAST) {
                break;
            }
            holder.roster.add(target.getUniqueId());
            inv.setItem(slot++, entry(from, target, h));
        }

        ItemStack header = new ItemStack(h.icon());
        ItemMeta meta = header.getItemMeta();
        meta.displayName(Catalog.MM.deserialize("<!italic>" + h.name()));
        meta.lore(List.of(
                Component.text("Escolha quem recebe este coração.", NamedTextColor.GRAY),
                Component.text("Ele deixa de ser seu na hora.", NamedTextColor.GRAY),
                Component.empty(),
                Component.text("Voltar cancela.", NamedTextColor.DARK_GRAY)));
        header.setItemMeta(meta);
        inv.setItem(HEADER, header);

        controlRow(inv, "&cVoltar", "&cFechar");
        from.openInventory(inv);
    }

    private ItemStack entry(Player from, Player target, Heart h) {
        ItemStack item = new ItemStack(Material.PLAYER_HEAD);
        SkullMeta meta = (SkullMeta) item.getItemMeta();
        meta.setPlayerProfile(Bukkit.createProfile(target.getUniqueId(), target.getName()));
        meta.displayName(Catalog.MM.deserialize("<!italic><white>" + target.getName()));
        meta.lore(List.of(
                Catalog.MM.deserialize("<gray>Dar <reset>" + h.name()),
                Component.empty(),
                Component.text("Clique para entregar.", NamedTextColor.YELLOW)));
        item.setItemMeta(meta);
        return item;
    }

    // ------------------------------------------------------------------ events

    @EventHandler
    public void onClick(InventoryClickEvent e) {
        InventoryHolder holder = e.getInventory().getHolder();
        if (holder instanceof TransferHolder transfer) {
            e.setCancelled(true);
            if (e.getWhoClicked() instanceof Player from) {
                transferClick(from, transfer, e.getRawSlot());
            }
            return;
        }
        if (!(holder instanceof Holder)) {
            return;
        }
        e.setCancelled(true);
        if (!(e.getWhoClicked() instanceof Player p)) {
            return;
        }
        int slot = e.getRawSlot();
        if (slot == CLOSE) {
            p.closeInventory();
            return;
        }
        if (slot == BACK) {
            p.closeInventory();
            // "Voltar" is the NascerDoSol menu: the collection is one of its screens.
            Bukkit.getScheduler().runTask(plugin, () -> p.performCommand("nds"));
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
        if (!p.getUniqueId().equals(plugin.store.ownerOf(h.kind()))) {
            // Not yours: the click only removes the "dead click".
            p.playSound(p.getLocation(), Sound.UI_BUTTON_CLICK, 0.6f, 1.2f);
            return;
        }
        p.playSound(p.getLocation(), Sound.UI_BUTTON_CLICK, 0.7f, 1.4f);
        if (!plugin.activeKinds(p.getUniqueId()).contains(h.kind())) {
            // Sealed: the click swaps with the active one with the lowest bonus. The seal deadline
            // belongs to the player and does not reset — so the swap does not become a
            // "postpone forever" button.
            List<String> messages = plugin.heartsApply(p, "ativar " + h.kind());
            for (String line : messages) {
                p.sendMessage(Catalog.MM.deserialize(line));
            }
            Bukkit.getScheduler().runTask(plugin, () -> open(p));
            return;
        }
        // One tick: opening an inventory inside the click makes the client see
        // "closed, opened" at the same instant and the next click land in the wrong
        // place (the same reason as NascerDoSol's MenuListener).
        Bukkit.getScheduler().runTask(plugin, () -> openTransfer(p, h));
    }

    private void transferClick(Player from, TransferHolder transfer, int slot) {
        if (slot == CLOSE) {
            from.closeInventory();
            return;
        }
        if (slot == BACK) {
            Bukkit.getScheduler().runTask(plugin, () -> open(from));
            return;
        }
        if (slot < FIRST || slot > LAST) {
            return;
        }
        int index = slot - FIRST;
        if (index >= transfer.roster.size()) {
            return;
        }
        Player target = Bukkit.getPlayer(transfer.roster.get(index));
        if (target == null) {
            from.sendMessage(Catalog.MM.deserialize("<red>O jogador saiu do servidor."));
            Bukkit.getScheduler().runTask(plugin, () -> openTransfer(from, transfer.heart));
            return;
        }
        if (!plugin.transfer(from, target, transfer.heart)) {
            from.sendMessage(Catalog.MM.deserialize(
                    "<red>Você não tem mais este coração."));
            Bukkit.getScheduler().runTask(plugin, () -> open(from));
            return;
        }
        from.playSound(from.getLocation(), Sound.ENTITY_PLAYER_LEVELUP, 0.7f, 1.2f);
        Bukkit.getScheduler().runTask(plugin, () -> open(from));
    }

    @EventHandler
    public void onDrag(InventoryDragEvent e) {
        if (e.getInventory().getHolder() instanceof Holder
                || e.getInventory().getHolder() instanceof TransferHolder) {
            e.setCancelled(true);
        }
    }

    // ------------------------------------------------------------------ utilidades

    private static String pretty(String raw) {
        if (raw == null) {
            return "?";
        }
        String s = raw.toLowerCase(java.util.Locale.ROOT).replace('_', ' ');
        return s.isEmpty() ? "?" : Character.toUpperCase(s.charAt(0)) + s.substring(1);
    }

    private static String ownerName(UUID id) {
        String name = Bukkit.getOfflinePlayer(id).getName();
        return name == null ? id.toString().substring(0, 8) : name;
    }
}
