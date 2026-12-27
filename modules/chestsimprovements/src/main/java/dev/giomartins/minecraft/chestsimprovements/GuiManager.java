package dev.giomartins.minecraft.chestsimprovements;

import com.google.gson.JsonArray;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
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
        public int page;
        public final String tier;
        public List<String> draft;
        public List<PlayerEntry> candidates = new ArrayList<>();
        public List<PlayerEntry> trusted = new ArrayList<>();
        public String query = "";
        public boolean bypass;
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

    private enum PromptKind { SET_PASSWORD, ENTER_PASSWORD, SEARCH_PLAYER }

    private static final class AnvilSession {
        final PromptKind kind;
        final BlockKey key;
        final AnvilInventory inventory;
        final String placeholder;

        AnvilSession(PromptKind kind, BlockKey key, AnvilInventory inventory, String placeholder) {
            this.kind = kind;
            this.key = key;
            this.inventory = inventory;
            this.placeholder = placeholder;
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

    public static boolean canAdmin(Player player) {
        return player.isOp() || player.hasPermission("ndschestsim.admin");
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
        inv.setItem(26, icon(Material.TRIPWIRE_HOOK, "&cDestrancar baú",
                List.of("&7Remove o trancamento deste bloco.",
                        "&7Qualquer jogador poderá abrir.",
                        "&cSem volta.")));
        player.openInventory(inv);
    }

    private static final int TRUSTED_PER_PAGE = 36;
    private static final int TRUSTED_SLOT_PREV = 36;
    private static final int TRUSTED_SLOT_SEARCH = 38;
    private static final int TRUSTED_SLOT_INFO = 40;
    private static final int TRUSTED_SLOT_CLEAR = 42;
    private static final int TRUSTED_SLOT_NEXT = 44;

    public void openTrusted(Player player, BlockKey key) {
        openTrusted(player, key, "", 0);
    }

    public void openTrusted(Player player, BlockKey key, String query, int page) {
        ContainerInfo info = store.container(key);
        if (info == null) {
            return;
        }
        String needle = query == null ? "" : query.trim().toLowerCase(Locale.ROOT);
        GuiHolder holder = new GuiHolder(Kind.TRUSTED, key, page, info.tier);
        holder.query = needle;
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
                continue;
            }
            if (!needle.isEmpty()
                    && !e.name().toLowerCase(Locale.ROOT).contains(needle)
                    && !e.uuid().toString().toLowerCase(Locale.ROOT).contains(needle)) {
                continue;
            }
            holder.candidates.add(e);
        }
        int pages = Math.max(1, (holder.candidates.size() + TRUSTED_PER_PAGE - 1) / TRUSTED_PER_PAGE);
        int safePage = Math.max(0, Math.min(pages - 1, page));
        holder.page = safePage;
        Inventory inv = Bukkit.createInventory(holder, 54, ItemCatalog.text("&8Autorizar jogadores"));
        holder.inventory = inv;
        fill(inv, Material.GRAY_STAINED_GLASS_PANE);
        int start = safePage * TRUSTED_PER_PAGE;
        for (int i = 0; i < TRUSTED_PER_PAGE; i++) {
            int idx = start + i;
            if (idx >= holder.candidates.size()) {
                break;
            }
            PlayerEntry e = holder.candidates.get(idx);
            inv.setItem(i, head(e.name(), "&a" + e.name(), List.of("&7Clique para autorizar.")));
        }
        if (holder.candidates.isEmpty()) {
            inv.setItem(22, icon(Material.PAPER, "&7Nenhum jogador encontrado",
                    List.of(needle.isEmpty()
                            ? "&7Não há jogadores disponíveis."
                            : "&7Nenhum jogador com \"" + needle + "\".",
                            "&eUse Buscar para outro nome.")));
        }
        if (safePage > 0) {
            inv.setItem(TRUSTED_SLOT_PREV, icon(Material.ARROW, "&7Página anterior",
                    List.of("&7Página &f" + safePage + " &7de &f" + pages + ".")));
        }
        if (safePage < pages - 1) {
            inv.setItem(TRUSTED_SLOT_NEXT, icon(Material.ARROW, "&7Próxima página",
                    List.of("&7Página &f" + (safePage + 2) + " &7de &f" + pages + ".")));
        }
        inv.setItem(TRUSTED_SLOT_SEARCH, icon(Material.COMPASS, "&eBuscar jogador",
                List.of("&7Busca pelo nome ou UUID.",
                        needle.isEmpty() ? "&7Busca atual: &fTodos" : "&7Busca atual: &f" + needle,
                        "&eClique para digitar o nome.")));
        if (!needle.isEmpty()) {
            inv.setItem(TRUSTED_SLOT_CLEAR, icon(Material.BARRIER, "&cLimpar busca",
                    List.of("&7Mostra todos os jogadores de novo.")));
        }
        inv.setItem(TRUSTED_SLOT_INFO, icon(Material.PLAYER_HEAD, "&fAutorizar jogadores",
                List.of("&7Dono: &f" + info.ownerName,
                        "&7Página: &f" + (safePage + 1) + "/" + pages,
                        "&7Encontrados: &f" + holder.candidates.size(),
                        "&7Autorizados abaixo: &f" + holder.trusted.size())));
        for (int i = 0; i < Math.min(9, holder.trusted.size()); i++) {
            PlayerEntry e = holder.trusted.get(i);
            inv.setItem(45 + i, head(e.name(), "&c" + e.name(), List.of("&7Clique para remover.")));
        }
        player.openInventory(inv);
    }

    /**
     * Clear cross layout around the chest: the four main sides are individual
     * toggle buttons and the bottom row has one-click "destravar" shortcuts for
     * baixo/esquerda/direita/cima/frente/trás plus liberar/bloquear tudo.
     */
    private static final Map<Integer, String> HOPPER_FACE_SLOTS = new LinkedHashMap<>();

    static {
        HOPPER_FACE_SLOTS.put(13, "UP");
        HOPPER_FACE_SLOTS.put(21, "WEST");
        HOPPER_FACE_SLOTS.put(23, "EAST");
        HOPPER_FACE_SLOTS.put(31, "DOWN");
        HOPPER_FACE_SLOTS.put(39, "NORTH");
        HOPPER_FACE_SLOTS.put(41, "SOUTH");
    }

    private static final Map<Integer, String> HOPPER_QUICK_SLOTS = new LinkedHashMap<>();

    static {
        HOPPER_QUICK_SLOTS.put(45, "DOWN");
        HOPPER_QUICK_SLOTS.put(46, "WEST");
        HOPPER_QUICK_SLOTS.put(47, "EAST");
        HOPPER_QUICK_SLOTS.put(48, "UP");
        HOPPER_QUICK_SLOTS.put(49, "NORTH");
        HOPPER_QUICK_SLOTS.put(50, "SOUTH");
    }

    private static final Map<String, String> FACE_LABELS = Map.of(
            "UP", "▲ Cima (UP)",
            "DOWN", "▼ Baixo (DOWN)",
            "WEST", "◀ Esquerda (WEST)",
            "EAST", "▶ Direita (EAST)",
            "NORTH", "▲ Frente (NORTH)",
            "SOUTH", "▼ Trás (SOUTH)");

    private static final List<String> ALL_FACES = List.of("UP", "DOWN", "WEST", "EAST", "NORTH", "SOUTH");

    public void openHopperFaces(Player player, BlockKey key) {
        ContainerInfo info = store.container(key);
        if (info == null) {
            return;
        }
        GuiHolder holder = new GuiHolder(Kind.HOPPER, key, 0, info.tier);
        Inventory inv = Bukkit.createInventory(holder, 54, ItemCatalog.text("&8Faces do funil"));
        holder.inventory = inv;
        fill(inv, Material.GRAY_STAINED_GLASS_PANE);
        int enabledCount = 0;
        for (String face : ALL_FACES) {
            if (info.faceEnabled(face)) {
                enabledCount++;
            }
        }
        inv.setItem(4, icon(Material.HOPPER, "&eFaces do funil",
                List.of("&7Dono: &f" + info.ownerName,
                        "&7Faces liberadas: &f" + enabledCount + "/6",
                        "&7Clique numa face ou use os atalhos abaixo.")));
        for (Map.Entry<Integer, String> e : HOPPER_FACE_SLOTS.entrySet()) {
            String face = e.getValue();
            boolean enabled = info.faceEnabled(face);
            inv.setItem(e.getKey(), icon(enabled ? Material.LIME_STAINED_GLASS_PANE : Material.RED_STAINED_GLASS_PANE,
                    (enabled ? "&a" : "&c") + FACE_LABELS.get(face),
                    List.of("&7Funil por este lado: " + (enabled ? "&apermitido" : "&cbloqueado"),
                            "&7Estado: " + (enabled ? "&aLIBERADO" : "&cBLOQUEADO"),
                            "&eClique para alternar.")));
        }
        inv.setItem(22, icon(Material.CHEST, "&e" + info.blockType,
                List.of("&7Dono: &f" + info.ownerName,
                        "&7Faces liberadas: &f" + enabledCount + "/6",
                        "&7Verde = liberado, vermelho = bloqueado.")));
        for (Map.Entry<Integer, String> e : HOPPER_QUICK_SLOTS.entrySet()) {
            String face = e.getValue();
            boolean enabled = info.faceEnabled(face);
            inv.setItem(e.getKey(), icon(Material.LIME_DYE,
                    "&aDestrancar " + shortFaceName(face),
                    List.of("&7Libera o funil por " + shortFaceName(face) + ".",
                            "&7Estado atual: " + (enabled ? "&aliberado" : "&cbloqueado"),
                            "&eClique para destravar.")));
        }
        inv.setItem(51, icon(Material.LIME_DYE, "&aDestrancar tudo",
                List.of("&7Libera todas as 6 faces do funil.",
                        "&eClique para destravar tudo.")));
        inv.setItem(52, icon(Material.RED_DYE, "&cBloquear tudo",
                List.of("&7Bloqueia todas as 6 faces do funil.",
                        "&eClique para bloquear tudo.")));
        inv.setItem(53, icon(Material.ARROW, "&7Voltar", List.of("&7Volta ao menu.")));
        player.openInventory(inv);
    }

    private static String shortFaceName(String face) {
        return switch (face) {
            case "UP" -> "cima (UP)";
            case "DOWN" -> "baixo (DOWN)";
            case "WEST" -> "esquerda (WEST)";
            case "EAST" -> "direita (EAST)";
            case "NORTH" -> "frente (NORTH)";
            case "SOUTH" -> "trás (SOUTH)";
            default -> face;
        };
    }

    /* ------------------------------------------------------ expanded chest */

    public void openExpandedChestForPlayer(Player player, BlockKey key) {
        ContainerInfo info = store.container(key);
        if (info == null) {
            msg(player, "&cBaú não encontrado.");
            return;
        }
        boolean bypass = canAdmin(player);
        if (info.expanded() && info.items == null) {
            lock.fetchChestItems(key, player.getUniqueId(), bypass).whenComplete((res, err) -> {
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
                        openExpandedChest(player, fresh, 0, stripFiller(fresh.items), bypass);
                    }
                });
            });
            return;
        }
        openExpandedChest(player, info, 0, stripFiller(info.items), bypass);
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

    private void openExpandedChest(Player player, ContainerInfo info, int page, List<String> draft, boolean bypass) {
        int capacity = info.capacity;
        while (draft.size() < capacity) {
            draft.add(null);
        }
        int pages = Math.max(1, (capacity + 44) / 45);
        int safePage = Math.max(0, Math.min(pages - 1, page));
        GuiHolder holder = new GuiHolder(Kind.CHEST, info.key, safePage, info.tier);
        holder.draft = draft;
        holder.bypass = bypass;
        String tierName = info.tier;
        for (StateStore.Tier t : store.tiers()) {
            if (t.id().equals(info.tier)) {
                tierName = t.name();
            }
        }
        Inventory inv = Bukkit.createInventory(holder, 54,
                ItemCatalog.text("&8" + tierName + " &7(" + (safePage + 1) + "/" + pages + ")"));
        holder.inventory = inv;
        // Only the navigation row gets glass panes. Storage slots must stay
        // empty so closing the screen never captures decoration panes as
        // real chest items (and later drops them when the chest breaks).
        ItemStack navPane = fillerPane(Material.GRAY_STAINED_GLASS_PANE);
        for (int i = 45; i < 54; i++) {
            inv.setItem(i, navPane);
        }
        int start = safePage * 45;
        for (int i = 0; i < 45; i++) {
            int idx = start + i;
            if (idx < draft.size()) {
                ItemStack stack = ItemCodec.decodeStack(draft.get(idx));
                if (stack != null && !isFillerPane(stack)) {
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
            holder.draft.set(idx, isFillerPane(stack) ? null : ItemCodec.encodeStack(stack));
        }
    }

    private void saveDraft(Player player, GuiHolder holder, Inventory top) {
        capturePage(holder, top);
        List<String> snapshot = new ArrayList<>(holder.draft);
        lock.saveChestItems(holder.key, player.getUniqueId(), snapshot, holder.bypass).whenComplete((info, err) -> {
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

    public void askSearchPlayer(Player player, BlockKey key) {
        openAnvil(player, key, PromptKind.SEARCH_PLAYER);
    }

    private void openAnvil(Player player, BlockKey key, PromptKind kind) {
        InventoryView view = player.openAnvil(player.getLocation(), true);
        if (view == null || !(view.getTopInventory() instanceof AnvilInventory anvil)) {
            msg(player, "&cNão consegui abrir o campo de texto.");
            return;
        }
        String label = switch (kind) {
            case SET_PASSWORD -> "Nova senha";
            case ENTER_PASSWORD -> "Digite a senha";
            case SEARCH_PLAYER -> "Buscar jogador";
        };
        String placeholder = kind == PromptKind.SEARCH_PLAYER ? "Nome do jogador" : "Digite a senha";
        view.setTitle(label);
        AnvilSession session = new AnvilSession(kind, key, anvil, placeholder);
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
                msg(player, session.kind == PromptKind.SEARCH_PLAYER
                        ? "&cDigite o nome antes de confirmar."
                        : "&cDigite a senha antes de confirmar.");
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
        openExpandedChest(player, info, target, holder.draft, holder.bypass);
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
            case 26 -> {
                if (info.expanded() && info.items != null) {
                    boolean hasItems = false;
                    for (String encoded : info.items) {
                        if (encoded != null) {
                            hasItems = true;
                            break;
                        }
                    }
                    if (hasItems) {
                        msg(player, "&cEsvazie o baú melhorado antes de destrancar.");
                        return;
                    }
                }
                lock.deleteContainer(holder.key, player.getUniqueId()).whenComplete((res, err) -> {
                    if (err != null) {
                        apiError(player, "destrancar baú", err);
                        return;
                    }
                    plugin.sync(() -> {
                        msg(player, "&aBaú destrancado. Agora qualquer jogador pode abrir.");
                        player.closeInventory();
                    });
                });
            }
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
        if (slot == TRUSTED_SLOT_PREV) {
            if (holder.page > 0) {
                openTrusted(player, holder.key, holder.query, holder.page - 1);
            }
            return;
        }
        if (slot == TRUSTED_SLOT_NEXT) {
            openTrusted(player, holder.key, holder.query, holder.page + 1);
            return;
        }
        if (slot == TRUSTED_SLOT_SEARCH) {
            askSearchPlayer(player, holder.key);
            return;
        }
        if (slot == TRUSTED_SLOT_CLEAR) {
            openTrusted(player, holder.key, "", 0);
            return;
        }
        if (slot == TRUSTED_SLOT_INFO) {
            return;
        }
        if (slot >= 0 && slot < TRUSTED_PER_PAGE) {
            int idx = holder.page * TRUSTED_PER_PAGE + slot;
            if (idx >= holder.candidates.size()) {
                return;
            }
            PlayerEntry target = holder.candidates.get(idx);
            lock.addTrusted(holder.key, player.getUniqueId(), target.uuid(), target.name())
                    .whenComplete((res, err) -> {
                        if (err != null) {
                            apiError(player, "autorizar jogador", err);
                            return;
                        }
                        plugin.sync(() -> {
                            msg(player, "&a" + target.name() + " autorizado.");
                            openTrusted(player, holder.key, holder.query, holder.page);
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
                            openTrusted(player, holder.key, holder.query, holder.page);
                        });
                    });
        }
    }

    private void onHopperClick(Player player, GuiHolder holder, int slot) {
        if (slot == 53) {
            openMenu(player, holder.key);
            return;
        }
        if (slot == 51) {
            applyHopperFaces(player, holder.key, ALL_FACES, true);
            return;
        }
        if (slot == 52) {
            applyHopperFaces(player, holder.key, ALL_FACES, false);
            return;
        }
        String quick = HOPPER_QUICK_SLOTS.get(slot);
        if (quick != null) {
            applyHopperFaces(player, holder.key, List.of(quick), true);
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

    private void applyHopperFaces(Player player, BlockKey key, List<String> faces, boolean enabled) {
        lock.setHopperFaces(key, player.getUniqueId(), faces, enabled).whenComplete((res, err) -> {
            if (err != null) {
                apiError(player, "face do funil", err);
                return;
            }
            plugin.sync(() -> openHopperFaces(player, key));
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
        if (session.kind == PromptKind.SEARCH_PLAYER) {
            String query = text.trim();
            plugin.sync(() -> openTrusted(player, session.key, query, 0));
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

    private static List<String> stripFiller(List<String> items) {
        List<String> out = new ArrayList<>();
        if (items != null) {
            for (String encoded : items) {
                if (encoded == null) {
                    out.add(null);
                    continue;
                }
                ItemStack stack = ItemCodec.decodeStack(encoded);
                out.add(isFillerPane(stack) ? null : encoded);
            }
        }
        return out;
    }

    private static boolean isFillerPane(ItemStack stack) {
        if (stack == null || stack.getType() != Material.GRAY_STAINED_GLASS_PANE || !stack.hasItemMeta()) {
            return false;
        }
        Component name = stack.getItemMeta().displayName();
        if (name == null) {
            return false;
        }
        String plain = PlainTextComponentSerializer.plainText().serialize(name);
        return plain.trim().isEmpty();
    }

    private static ItemStack fillerPane(Material material) {
        ItemStack pane = new ItemStack(material);
        ItemMeta meta = pane.getItemMeta();
        meta.displayName(Component.text(" "));
        pane.setItemMeta(meta);
        return pane;
    }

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
