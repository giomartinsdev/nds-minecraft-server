package dev.giomartins.minecraft.chestsimprovements;

import com.google.gson.JsonArray;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer;
import org.bukkit.Bukkit;
import org.bukkit.Material;
import org.bukkit.World;
import org.bukkit.block.Block;
import org.bukkit.block.Container;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.inventory.InventoryClickEvent;
import org.bukkit.event.inventory.InventoryCloseEvent;
import org.bukkit.event.inventory.InventoryDragEvent;
import org.bukkit.event.inventory.PrepareAnvilEvent;
import org.bukkit.event.player.PlayerQuitEvent;
import org.bukkit.inventory.AnvilInventory;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryHolder;
import org.bukkit.inventory.InventoryView;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.inventory.meta.SkullMeta;
import org.bukkit.inventory.view.AnvilView;

/** All screens: lock management, player selector, hopper faces, anvil prompts and expanded chests. */
public final class GuiManager implements Listener {

    public enum Kind { MENU, TRUSTED, HOPPER, CHEST }

    public static final class GuiHolder implements InventoryHolder {
        public final Kind kind;
        public final BlockKey key;
        public final int page;
        public final String tier;
        public List<String> draft;
        public List<PlayerEntry> candidates = new ArrayList<>();
        public List<PlayerEntry> trusted = new ArrayList<>();
        public Inventory inventory;

        GuiHolder(Kind kind, BlockKey key, int page, String tier) {
            this.kind = kind;
            this.key = key;
            this.page = page;
            this.tier = tier;
        }

        @Override
        public Inventory getInventory() {
            return inventory;
        }
    }

    public record PlayerEntry(UUID uuid, String name) {}

    private enum PromptKind { SET_PASSWORD, ENTER_PASSWORD }

    private static final class AnvilSession {
        final PromptKind kind;
        final BlockKey key;
        final AnvilInventory inventory;
        final String placeholder = "Digite a senha";

        AnvilSession(PromptKind kind, BlockKey key, AnvilInventory inventory) {
            this.kind = kind;
            this.key = key;
            this.inventory = inventory;
        }
    }

    private final ChestSimPlugin plugin;
    private final LockService lock;
    private final StateStore store;
    private final ItemCatalog items;
    private final ApiClient api;
    private final Map<UUID, AnvilSession> anvils = new ConcurrentHashMap<>();

    public GuiManager(ChestSimPlugin plugin, LockService lock, StateStore store, ItemCatalog items, ApiClient api) {
        this.plugin = plugin;
        this.lock = lock;
        this.store = store;
        this.items = items;
        this.api = api;
    }

    private void msg(Player player, String text) {
        player.sendMessage(ItemCatalog.text(text));
    }

    /* ------------------------------------------------------------- menu */

    public void openMenu(Player player, BlockKey key) {
        ContainerInfo info = store.container(key);
        if (info == null) {
            msg(player, "&cEsse bloco ainda não está registrado.");
            return;
        }
        GuiHolder holder = new GuiHolder(Kind.MENU, key, 0, info.tier);
        Inventory inv = Bukkit.createInventory(holder, 27, ItemCatalog.text("&8Baú — Gerenciar"));
        holder.inventory = inv;
        fill(inv, Material.GRAY_STAINED_GLASS_PANE);

        inv.setItem(4, icon(Material.HOPPER, "&eFaces do funil",
                List.of("&7Ligue ou desligue cada lado.", "&7Clique para configurar.")));
        inv.setItem(10, icon(Material.PAPER, "&fInformações",
                List.of("&7Dono: &f" + info.ownerName,
                        "&7Senha: " + (info.passwordSet ? "&aDefinida" : "&cNão definida"),
                        "&7Autorizados: &f" + info.trusted.size(),
                        "&7Tier: &f" + info.tier)));
        inv.setItem(12, icon(Material.PLAYER_HEAD, "&aAdicionar jogador",
                List.of("&7Escolha um jogador para autorizar.")));
        inv.setItem(14, icon(Material.NAME_TAG, "&eDefinir senha",
                List.of("&7Define ou altera a senha de acesso.")));
        inv.setItem(16, icon(Material.BARRIER, "&cRemover senha",
                List.of("&7Remove a senha atual.")));
        inv.setItem(22, icon(Material.ARROW, "&7Fechar", List.of("&7Fecha o menu.")));
        player.openInventory(inv);
    }

    public void openTrusted(Player player, BlockKey key) {
        ContainerInfo info = store.container(key);
        if (info == null) {
            return;
        }
        GuiHolder holder = new GuiHolder(Kind.TRUSTED, key, 0, info.tier);
        Map<UUID, String> roster = new LinkedHashMap<>();
        for (Map.Entry<UUID, String> e : store.knownPlayers()) {
            roster.put(e.getKey(), e.getValue());
        }
        for (Player online : Bukkit.getOnlinePlayers()) {
            roster.put(online.getUniqueId(), online.getName());
        }
        List<PlayerEntry> all = new ArrayList<>();
        for (Map.Entry<UUID, String> e : roster.entrySet()) {
            all.add(new PlayerEntry(e.getKey(), e.getValue()));
        }
        all.sort(Comparator.comparing(PlayerEntry::name, String.CASE_INSENSITIVE_ORDER));
        for (PlayerEntry e : all) {
            if (e.uuid().equals(info.ownerUuid)) {
                continue;
            }
            if (info.isTrusted(e.uuid())) {
                holder.trusted.add(e);
            } else {
                holder.candidates.add(e);
            }
        }
        Inventory inv = Bukkit.createInventory(holder, 54, ItemCatalog.text("&8Autorizar jogadores"));
        holder.inventory = inv;
        fill(inv, Material.GRAY_STAINED_GLASS_PANE);
        for (int i = 0; i < Math.min(45, holder.candidates.size()); i++) {
            PlayerEntry e = holder.candidates.get(i);
            inv.setItem(i, head(e.name(), "&a" + e.name(), List.of("&7Clique para autorizar.")));
        }
        for (int i = 0; i < Math.min(9, holder.trusted.size()); i++) {
            PlayerEntry e = holder.trusted.get(i);
            inv.setItem(45 + i, head(e.name(), "&c" + e.name(), List.of("&7Clique para remover.")));
        }
        player.openInventory(inv);
    }

    /**
     * Visual cross layout around the chest:
     * <pre>
     *        [UP] [DOWN]
     *   [WEST] [CHEST] [EAST]
     *       [NORTH] [SOUTH]
     * </pre>
     * Each face slot is green when enabled and red when blocked.
     */
    private static final Map<Integer, String> HOPPER_FACE_SLOTS = new LinkedHashMap<>();

    static {
        HOPPER_FACE_SLOTS.put(3, "UP");
        HOPPER_FACE_SLOTS.put(5, "DOWN");
        HOPPER_FACE_SLOTS.put(11, "WEST");
        HOPPER_FACE_SLOTS.put(15, "EAST");
        HOPPER_FACE_SLOTS.put(21, "NORTH");
        HOPPER_FACE_SLOTS.put(23, "SOUTH");
    }

    private static final Map<String, String> FACE_LABELS = Map.of(
            "UP", "▲ Cima (UP)",
            "DOWN", "▼ Baixo (DOWN)",
            "WEST", "◀ Oeste (WEST)",
            "EAST", "▶ Leste (EAST)",
            "NORTH", "▲ Norte (NORTH)",
            "SOUTH", "▼ Sul (SOUTH)");

    public void openHopperFaces(Player player, BlockKey key) {
        ContainerInfo info = store.container(key);
        if (info == null) {
            return;
        }
        GuiHolder holder = new GuiHolder(Kind.HOPPER, key, 0, info.tier);
        Inventory inv = Bukkit.createInventory(holder, 27, ItemCatalog.text("&8Faces do funil"));
        holder.inventory = inv;
        fill(inv, Material.GRAY_STAINED_GLASS_PANE);
        int enabledCount = 0;
        for (Map.Entry<Integer, String> e : HOPPER_FACE_SLOTS.entrySet()) {
            String face = e.getValue();
            boolean enabled = info.faceEnabled(face);
            if (enabled) {
                enabledCount++;
            }
            inv.setItem(e.getKey(), icon(enabled ? Material.LIME_DYE : Material.RED_DYE,
                    (enabled ? "&a" : "&c") + FACE_LABELS.get(face),
                    List.of("&7Funil por este lado: " + (enabled ? "&apermitido" : "&cbloqueado"),
                            "&7Estado: " + (enabled ? "&aATIVADA" : "&cBLOQUEADA"),
                            "&eClique para alternar.")));
        }
        inv.setItem(13, icon(Material.CHEST, "&e" + info.blockType,
                List.of("&7Dono: &f" + info.ownerName,
                        "&7Faces liberadas: &f" + enabledCount + "/6",
                        "&7Clique em uma face ao redor.")));
        inv.setItem(26, icon(Material.ARROW, "&7Voltar", List.of("&7Volta ao menu.")));
        player.openInventory(inv);
    }

    /* ------------------------------------------------------ expanded chest */

    public void openExpandedChestForPlayer(Player player, BlockKey key) {
        ContainerInfo info = store.container(key);
        if (info == null) {
            msg(player, "&cBaú não encontrado.");
            return;
        }
        if (info.expanded() && info.items == null) {
            lock.fetchChestItems(key, player.getUniqueId()).whenComplete((res, err) -> {
                if (err != null) {
                    apiError(player, "abrir baú", err);
                    return;
                }
                plugin.sync(() -> {
                    JsonObject container = res.has("container") ? res.getAsJsonObject("container") : null;
                    if (container != null) {
                        ContainerInfo applied = store.applyContainer(container);
                        if (applied != null && res.has("items") && res.get("items").isJsonArray()) {
                            applied.items = copyItems(res.getAsJsonArray("items"), applied.capacity);
                        }
                    }
                    ContainerInfo fresh = store.container(key);
                    if (fresh != null) {
                        openExpandedChest(player, fresh, 0, new ArrayList<>(fresh.items));
                    }
                });
            });
            return;
        }
        List<String> draft = info.items == null ? new ArrayList<>() : new ArrayList<>(info.items);
        openExpandedChest(player, info, 0, draft);
    }

    private static List<String> copyItems(JsonArray arr, int capacity) {
        List<String> list = new ArrayList<>(capacity);
        for (JsonElement el : arr) {
            list.add(el == null || el.isJsonNull() ? null : el.getAsString());
        }
        while (list.size() < capacity) {
            list.add(null);
        }
        if (list.size() > capacity) {
            list = new ArrayList<>(list.subList(0, capacity));
        }
        return list;
    }

    private void openExpandedChest(Player player, ContainerInfo info, int page, List<String> draft) {
        int capacity = info.capacity;
        while (draft.size() < capacity) {
            draft.add(null);
        }
        int pages = Math.max(1, (capacity + 44) / 45);
        int safePage = Math.max(0, Math.min(pages - 1, page));
        GuiHolder holder = new GuiHolder(Kind.CHEST, info.key, safePage, info.tier);
        holder.draft = draft;
        String tierName = info.tier;
        for (StateStore.Tier t : store.tiers()) {
            if (t.id().equals(info.tier)) {
                tierName = t.name();
            }
        }
        Inventory inv = Bukkit.createInventory(holder, 54,
                ItemCatalog.text("&8" + tierName + " &7(" + (safePage + 1) + "/" + pages + ")"));
        holder.inventory = inv;
        fill(inv, Material.GRAY_STAINED_GLASS_PANE);
        int start = safePage * 45;
        for (int i = 0; i < 45; i++) {
            int idx = start + i;
            if (idx < draft.size()) {
                ItemStack stack = ItemCodec.decodeStack(draft.get(idx));
                if (stack != null) {
                    inv.setItem(i, stack);
                }
            }
        }
        if (safePage > 0) {
            inv.setItem(45, icon(Material.ARROW, "&7Página anterior", List.of("&7Volta uma página.")));
        }
        inv.setItem(49, icon(Material.BARRIER, "&7Fechar", List.of("&7Salva e fecha.")));
        if (safePage < pages - 1) {
            inv.setItem(53, icon(Material.ARROW, "&7Próxima página", List.of("&7Avança uma página.")));
        }
        player.openInventory(inv);
    }

    private void capturePage(GuiHolder holder, Inventory top) {
        int start = holder.page * 45;
        for (int i = 0; i < 45; i++) {
            int idx = start + i;
            if (idx >= holder.draft.size()) {
                continue;
            }
            ItemStack stack = top.getItem(i);
            holder.draft.set(idx, ItemCodec.encodeStack(stack));
        }
    }

    private void saveDraft(Player player, GuiHolder holder, Inventory top) {
        capturePage(holder, top);
        List<String> snapshot = new ArrayList<>(holder.draft);
        lock.saveChestItems(holder.key, player.getUniqueId(), snapshot).whenComplete((info, err) -> {
            if (err != null) {
                apiError(player, "salvar baú", err);
                return;
            }
            plugin.sync(() -> {
                ContainerInfo cur = store.container(holder.key);
                if (cur != null) {
                    cur.items = new ArrayList<>(snapshot);
                }
            });
        });
    }

    /* ------------------------------------------------------------- vanilla */

    public void openVanillaContainer(Player player, BlockKey key) {
        World world = Bukkit.getWorld(key.world());
        if (world == null) {
            return;
        }
        Block block = world.getBlockAt(key.x(), key.y(), key.z());
        if (block.getState() instanceof Container container) {
            player.openInventory(container.getInventory());
        }
    }

    /* -------------------------------------------------------------- anvil */

    public void askSetPassword(Player player, BlockKey key) {
        openAnvil(player, key, PromptKind.SET_PASSWORD);
    }

    public void askEnterPassword(Player player, BlockKey key) {
        openAnvil(player, key, PromptKind.ENTER_PASSWORD);
    }

    private void openAnvil(Player player, BlockKey key, PromptKind kind) {
        InventoryView view = player.openAnvil(player.getLocation(), true);
        if (view == null || !(view.getTopInventory() instanceof AnvilInventory anvil)) {
            msg(player, "&cNão consegui abrir o campo de senha.");
            return;
        }
        String label = kind == PromptKind.SET_PASSWORD ? "Nova senha" : "Digite a senha";
        view.setTitle(label);
        AnvilSession session = new AnvilSession(kind, key, anvil);
        anvils.put(player.getUniqueId(), session);
        prefill(anvil, session.placeholder);
    }

    private void prefill(AnvilInventory anvil, String placeholder) {
        ItemStack input = new ItemStack(Material.NAME_TAG);
        ItemMeta meta = input.getItemMeta();
        meta.displayName(Component.text(placeholder));
        input.setItemMeta(meta);
        anvil.setItem(0, input);
    }

    private static String answer(AnvilView view, String placeholder) {
        String text = view.getRenameText();
        if (text == null) {
            ItemStack input = view.getTopInventory().getItem(0);
            if (input == null || input.getType().isAir()) {
                return "";
            }
            Component name = input.getItemMeta().displayName();
            text = name == null ? "" : PlainTextComponentSerializer.plainText().serialize(name);
        }
        text = text.trim();
        return text.equals(placeholder) ? "" : text;
    }

    @EventHandler(priority = EventPriority.HIGHEST)
    public void onPrepareAnvil(PrepareAnvilEvent event) {
        if (!(event.getView().getPlayer() instanceof Player player)) {
            return;
        }
        AnvilSession session = anvils.get(player.getUniqueId());
        if (session == null || event.getInventory() != session.inventory) {
            return;
        }
        String text = answer(event.getView(), session.placeholder);
        if (text.isEmpty()) {
            event.setResult(new ItemStack(Material.AIR));
        } else {
            ItemStack result = new ItemStack(Material.NAME_TAG);
            ItemMeta meta = result.getItemMeta();
            meta.displayName(Component.text(text));
            result.setItemMeta(meta);
            event.setResult(result);
        }
        event.getView().setRepairCost(0);
    }

    private void clearAnvil(AnvilSession session) {
        session.inventory.setItem(0, new ItemStack(Material.AIR));
        session.inventory.setItem(1, new ItemStack(Material.AIR));
        session.inventory.setItem(2, new ItemStack(Material.AIR));
    }

    /* ------------------------------------------------------------ events */

    @EventHandler(priority = EventPriority.HIGHEST)
    public void onClick(InventoryClickEvent event) {
        if (!(event.getWhoClicked() instanceof Player player)) {
            return;
        }
        // Anvil prompt first.
        AnvilSession session = anvils.get(player.getUniqueId());
        if (session != null && event.getView().getTopInventory() instanceof AnvilInventory
                && event.getView().getTopInventory() == session.inventory
                && event.getView() instanceof AnvilView view) {
            event.setCancelled(true);
            if (event.getClickedInventory() == null
                    || event.getClickedInventory() != session.inventory
                    || event.getRawSlot() != 2) {
                return;
            }
            String text = answer(view, session.placeholder);
            if (text.isEmpty()) {
                msg(player, "&cDigite a senha antes de confirmar.");
                return;
            }
            clearAnvil(session);
            anvils.remove(player.getUniqueId(), session);
            player.closeInventory();
            submitPrompt(player, session, text);
            return;
        }

        Inventory top = event.getView().getTopInventory();
        if (!(top.getHolder() instanceof GuiHolder holder)) {
            return;
        }
        if (holder.kind == Kind.CHEST) {
            int raw = event.getRawSlot();
            if (raw >= 45 && raw < 54) {
                event.setCancelled(true);
                onChestNav(player, holder, top, raw);
                return;
            }
            // Storage slots (0..44) and the player's own inventory are free.
            // Shift-clicking from below is allowed; the nav row is filled so
            // the vanilla loop skips it.
            return;
        }
        event.setCancelled(true);
        int slot = event.getRawSlot();
        if (slot < 0 || slot >= top.getSize()) {
            return;
        }
        switch (holder.kind) {
            case MENU -> onMenuClick(player, holder, slot);
            case TRUSTED -> onTrustedClick(player, holder, slot);
            case HOPPER -> onHopperClick(player, holder, slot);
            default -> {
            }
        }
    }

    private void onChestNav(Player player, GuiHolder holder, Inventory top, int slot) {
        if (slot == 49) {
            player.closeInventory();
            return;
        }
        if (slot != 45 && slot != 53) {
            return;
        }
        capturePage(holder, top);
        ContainerInfo info = store.container(holder.key);
        if (info == null) {
            player.closeInventory();
            return;
        }
        int target = holder.page + (slot == 53 ? 1 : -1);
        openExpandedChest(player, info, target, holder.draft);
    }

    private void onMenuClick(Player player, GuiHolder holder, int slot) {
        ContainerInfo info = store.container(holder.key);
        if (info == null) {
            player.closeInventory();
            return;
        }
        if (!info.isOwner(player.getUniqueId())) {
            msg(player, "&cSó o dono pode gerenciar este baú.");
            player.closeInventory();
            return;
        }
        switch (slot) {
            case 4 -> openHopperFaces(player, holder.key);
            case 12 -> openTrusted(player, holder.key);
            case 14 -> askSetPassword(player, holder.key);
            case 16 -> lock.removePassword(holder.key, player.getUniqueId()).whenComplete((res, err) -> {
                if (err != null) {
                    apiError(player, "remover senha", err);
                    return;
                }
                plugin.sync(() -> {
                    msg(player, "&aSenha removida.");
                    openMenu(player, holder.key);
                });
            });
            case 22 -> player.closeInventory();
            default -> {
            }
        }
    }

    private void onTrustedClick(Player player, GuiHolder holder, int slot) {
        ContainerInfo info = store.container(holder.key);
        if (info == null || !info.isOwner(player.getUniqueId())) {
            player.closeInventory();
            return;
        }
        if (slot >= 0 && slot < 45 && slot < holder.candidates.size()) {
            PlayerEntry target = holder.candidates.get(slot);
            lock.addTrusted(holder.key, player.getUniqueId(), target.uuid(), target.name())
                    .whenComplete((res, err) -> {
                        if (err != null) {
                            apiError(player, "autorizar jogador", err);
                            return;
                        }
                        plugin.sync(() -> {
                            msg(player, "&a" + target.name() + " autorizado.");
                            openTrusted(player, holder.key);
                        });
                    });
        } else if (slot >= 45 && slot < 54 && (slot - 45) < holder.trusted.size()) {
            PlayerEntry target = holder.trusted.get(slot - 45);
            lock.removeTrusted(holder.key, player.getUniqueId(), target.uuid())
                    .whenComplete((res, err) -> {
                        if (err != null) {
                            apiError(player, "remover autorizado", err);
                            return;
                        }
                        plugin.sync(() -> {
                            msg(player, "&c" + target.name() + " removido.");
                            openTrusted(player, holder.key);
                        });
                    });
        }
    }

    private void onHopperClick(Player player, GuiHolder holder, int slot) {
        if (slot == 26) {
            openMenu(player, holder.key);
            return;
        }
        String face = HOPPER_FACE_SLOTS.get(slot);
        if (face == null) {
            return;
        }
        lock.toggleHopperFace(holder.key, player.getUniqueId(), face).whenComplete((res, err) -> {
            if (err != null) {
                apiError(player, "face do funil", err);
                return;
            }
            plugin.sync(() -> openHopperFaces(player, holder.key));
        });
    }

    @EventHandler(priority = EventPriority.HIGHEST)
    public void onDrag(InventoryDragEvent event) {
        if (!(event.getWhoClicked() instanceof Player player)) {
            return;
        }
        if (anvils.containsKey(player.getUniqueId())) {
            event.setCancelled(true);
            return;
        }
        if (event.getView().getTopInventory().getHolder() instanceof GuiHolder holder
                && holder.kind != Kind.CHEST) {
            event.setCancelled(true);
        }
    }

    @EventHandler(priority = EventPriority.HIGHEST)
    public void onClose(InventoryCloseEvent event) {
        if (!(event.getPlayer() instanceof Player player)) {
            return;
        }
        AnvilSession session = anvils.get(player.getUniqueId());
        if (session != null && event.getInventory() == session.inventory) {
            clearAnvil(session);
            anvils.remove(player.getUniqueId(), session);
            return;
        }
        if (event.getInventory().getHolder() instanceof GuiHolder holder && holder.kind == Kind.CHEST) {
            saveDraft(player, holder, event.getInventory());
        }
    }

    @EventHandler
    public void onQuit(PlayerQuitEvent event) {
        anvils.remove(event.getPlayer().getUniqueId());
        lock.clearSessions(event.getPlayer().getUniqueId());
    }

    private void submitPrompt(Player player, AnvilSession session, String text) {
        if (session.kind == PromptKind.SET_PASSWORD) {
            if (text.length() < 3 || text.length() > 32) {
                msg(player, "&cA senha precisa ter de 3 a 32 caracteres.");
                return;
            }
            lock.setPassword(session.key, player.getUniqueId(), text).whenComplete((info, err) -> {
                if (err != null) {
                    apiError(player, "definir senha", err);
                    return;
                }
                plugin.sync(() -> {
                    msg(player, "&aSenha definida.");
                    openMenu(player, session.key);
                });
            });
            return;
        }
        lock.verifyPassword(session.key, text).whenComplete((res, err) -> {
            if (err != null) {
                if (err instanceof ApiClient.ApiException apiErr && apiErr.isUnauthorized()) {
                    plugin.sync(() -> msg(player, "&cSenha incorreta."));
                } else if (err instanceof ApiClient.ApiException apiErr && apiErr.status() == 403) {
                    plugin.sync(() -> msg(player, "&cSenha incorreta."));
                } else {
                    apiError(player, "verificar senha", err);
                }
                return;
            }
            boolean allowed = res.has("allowed") && res.get("allowed").getAsBoolean();
            plugin.sync(() -> {
                if (!allowed) {
                    msg(player, "&cSenha incorreta.");
                    return;
                }
                lock.grantSession(player.getUniqueId(), session.key);
                ContainerInfo info = store.container(session.key);
                if (info != null && info.expanded()) {
                    openExpandedChestForPlayer(player, session.key);
                } else {
                    openVanillaContainer(player, session.key);
                }
            });
        });
    }

    private void apiError(Player player, String context, Throwable err) {
        api.logFailure(context, err);
        plugin.sync(() -> msg(player, "&cNão consegui falar com a API agora. Tente de novo."));
    }

    /* ------------------------------------------------------------- helpers */

    private static void fill(Inventory inv, Material material) {
        ItemStack pane = new ItemStack(material);
        ItemMeta meta = pane.getItemMeta();
        meta.displayName(Component.text(" "));
        pane.setItemMeta(meta);
        for (int i = 0; i < inv.getSize(); i++) {
            if (inv.getItem(i) == null) {
                inv.setItem(i, pane);
            }
        }
    }

    private static ItemStack icon(Material material, String name, List<String> lore) {
        ItemStack stack = new ItemStack(material);
        ItemMeta meta = stack.getItemMeta();
        meta.displayName(ItemCatalog.text(name));
        List<Component> lines = new ArrayList<>();
        for (String line : lore) {
            lines.add(ItemCatalog.text(line));
        }
        meta.lore(lines);
        stack.setItemMeta(meta);
        return stack;
    }

    private static ItemStack head(String name, String display, List<String> lore) {
        ItemStack stack = icon(Material.PLAYER_HEAD, display, lore);
        if (stack.getItemMeta() instanceof SkullMeta skull) {
            skull.setOwningPlayer(Bukkit.getOfflinePlayer(name));
            stack.setItemMeta(skull);
        }
        return stack;
    }
}
