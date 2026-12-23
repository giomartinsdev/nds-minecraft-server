package dev.giomartins.minecraft.nascerdosol;

import io.papermc.paper.event.player.AsyncChatEvent;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer;
import org.bukkit.Bukkit;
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
import org.bukkit.inventory.view.AnvilView;

/**
 * Turns the API's {@code Result.prompt} into a text field the player already
 * knows: an ANVIL on Java, and the chat line on Bedrock (where the native form
 * is the surface and an anvil container is not).
 *
 * <p>Java players write in the anvil field and TAKE the result item to confirm;
 * closing the window cancels. The chat path stays for Bedrock and for old
 * clients, and both feed the same {@link MenuSession#submitPrompt} call.
 *
 * <p>Every pending request is per-player and has a deadline, so someone who
 * closes the anvil, leaves or is disconnected never gets stuck waiting — and the
 * map cannot grow with abandoned requests.
 */
final class PromptListener implements Listener {

    /** How long the player has to answer. After that the request is forgotten. */
    private static final long TTL_MILLIS = 60_000L;

    private record Request(String screen, String promptId, boolean admin, long createdAt) {}

    private final MenuSession session;
    private final Map<UUID, Request> pending = new ConcurrentHashMap<>();
    private final Map<UUID, AnvilPrompt> anvils = new ConcurrentHashMap<>();

    PromptListener(MenuSession session) {
        this.session = session;
    }

    /**
     * Asks for text. Java gets the anvil; Bedrock keeps the chat line because
     * its native surface is a form, not a container.
     */
    void ask(Player player, String screen, String promptId, boolean admin,
             String title, String value) {
        prune();
        if (PortalSurfaces.isBedrock(player)) {
            // The chat line already carries the question and the expected word;
            // a form cannot be pre-filled from here.
            pending.put(player.getUniqueId(),
                    new Request(screen, promptId, admin, System.currentTimeMillis()));
            return;
        }
        AnvilPrompt prompt = AnvilPrompt.open(player, screen, promptId, admin, title, value);
        if (prompt == null) {
            // No real anvil menu (unexpected): keep the chat line working
            // instead of leaving the player in a screen that cannot answer.
            pending.put(player.getUniqueId(),
                    new Request(screen, promptId, admin, System.currentTimeMillis()));
            ActionBar.send(player, "&8Escreva a resposta no chat, nesta linha.");
            return;
        }
        anvils.put(player.getUniqueId(), prompt);
        ActionBar.send(session.plugin(), player, Renderer.text(value == null || value.isBlank()
                ? "&8Escreva no campo e pegue o item para confirmar."
                : "&8O campo já vem com o valor esperado: pegue o item para confirmar."));
        Bukkit.getScheduler().runTaskLater(session.plugin(),
                () -> expire(player.getUniqueId(), prompt), TTL_MILLIS / 50L);
    }

    /** Schedules the chat answer for a Bedrock player (kept for the old path). */
    void expect(Player player, String screen, String promptId, boolean admin) {
        prune();
        pending.put(player.getUniqueId(),
                new Request(screen, promptId, admin, System.currentTimeMillis()));
    }

    /** Forgets the request (menu closed, disconnect, answer sent). */
    void forget(UUID player) {
        pending.remove(player);
        AnvilPrompt prompt = anvils.remove(player);
        if (prompt == null) {
            return;
        }
        Player online = Bukkit.getPlayer(player);
        if (online != null && prompt.owns(online.getOpenInventory().getTopInventory())) {
            prompt.clear();
            online.closeInventory();
        }
    }

    boolean isWaiting(UUID player) {
        return pending.containsKey(player) || anvils.containsKey(player);
    }

    /* ------------------------------------------------------------ the anvil */

    @EventHandler(priority = EventPriority.HIGHEST)
    public void onPrepareAnvil(PrepareAnvilEvent event) {
        AnvilPrompt prompt = event.getView().getPlayer() instanceof Player player
                ? anvils.get(player.getUniqueId())
                : null;
        if (prompt == null || !prompt.owns(event.getInventory())) {
            return;
        }
        event.setResult(prompt.result(event.getView()));
        // The prompt is not a repair: a level cost would be deducted from a
        // player who only typed a name, and "too expensive" could hide the
        // result. Free is the only correct price for writing a word.
        event.getView().setRepairCost(0);
    }

    @EventHandler(priority = EventPriority.HIGHEST)
    public void onClick(InventoryClickEvent event) {
        if (!(event.getWhoClicked() instanceof Player player)) {
            return;
        }
        AnvilPrompt prompt = anvils.get(player.getUniqueId());
        if (prompt == null) {
            return;
        }
        if (!(event.getView().getTopInventory() instanceof AnvilInventory anvil)
                || !prompt.owns(anvil)
                || !(event.getView() instanceof AnvilView anvilView)) {
            return;
        }
        // Nothing moves in a prompt: no taking the note, no shift-click into the
        // player's inventory. Only the result slot is a button.
        event.setCancelled(true);
        if (event.getClickedInventory() == null || !prompt.owns(event.getClickedInventory())) {
            return;
        }
        if (event.getRawSlot() != AnvilPrompt.RESULT_SLOT) {
            return;
        }
        String text = prompt.answer(anvilView);
        if (text.isEmpty()) {
            ActionBar.send(player, "&cDigite o valor antes de confirmar.");
            return;
        }
        // Empty the slots and remove BEFORE closing: the close event must not
        // mistake the programmatic close for a cancel, and an item left in the
        // anvil would be dropped into the world by the vanilla menu.
        prompt.clear();
        anvils.remove(player.getUniqueId(), prompt);
        player.closeInventory();
        session.submitPrompt(player, prompt.screen(), prompt.promptId(), prompt.admin(), text);
    }

    @EventHandler(priority = EventPriority.HIGHEST)
    public void onDrag(InventoryDragEvent event) {
        if (!(event.getWhoClicked() instanceof Player player)) {
            return;
        }
        AnvilPrompt prompt = anvils.get(player.getUniqueId());
        if (prompt != null && prompt.owns(event.getView().getTopInventory())) {
            event.setCancelled(true);
        }
    }

    @EventHandler
    public void onClose(InventoryCloseEvent event) {
        if (!(event.getPlayer() instanceof Player player)) {
            return;
        }
        AnvilPrompt prompt = anvils.get(player.getUniqueId());
        if (prompt == null || !prompt.owns(event.getInventory())) {
            return;
        }
        // The player closed the anvil by hand: drop nothing, cancel silently.
        prompt.clear();
        anvils.remove(player.getUniqueId(), prompt);
    }

    /* ------------------------------------------------------------- the chat */

    @EventHandler(priority = EventPriority.LOWEST)
    public void onChat(AsyncChatEvent event) {
        UUID id = event.getPlayer().getUniqueId();
        Request request = pending.remove(id);
        if (request == null) {
            return;
        }
        if (System.currentTimeMillis() - request.createdAt() > TTL_MILLIS) {
            // Stale request: the player took more than a minute. Do not hijack
            // chat after all that.
            return;
        }

        String text = PlainTextComponentSerializer.plainText()
                .serialize(event.message())
                .trim();

        // The line does NOT become public chat: answering a prompt is talking
        // to the menu, not to the server.
        event.setCancelled(true);

        Player player = event.getPlayer();
        // The event runs OFF the main thread. The voice snapshot (and the
        // inventory) need it, so delivery is scheduled.
        Bukkit.getScheduler().runTask(session.plugin(),
                () -> session.submitPrompt(player, request.screen(), request.promptId(),
                        request.admin(), text));
    }

    @EventHandler
    public void onQuit(PlayerQuitEvent event) {
        forget(event.getPlayer().getUniqueId());
    }

    /** Drops requests whose deadline passed. Cheap, and only runs on a new request. */
    private void prune() {
        long now = System.currentTimeMillis();
        pending.entrySet().removeIf(entry -> now - entry.getValue().createdAt() > TTL_MILLIS);
        anvils.entrySet().removeIf(entry -> {
            AnvilPrompt prompt = entry.getValue();
            Player player = Bukkit.getPlayer(entry.getKey());
            if (player == null) {
                return true;
            }
            Inventory open = player.getOpenInventory().getTopInventory();
            return !prompt.owns(open);
        });
    }

    /** Closes an anvil nobody answered and says why, instead of leaving it open. */
    private void expire(UUID id, AnvilPrompt prompt) {
        if (!anvils.remove(id, prompt)) {
            return;
        }
        Player player = Bukkit.getPlayer(id);
        if (player == null) {
            return;
        }
        if (prompt.owns(player.getOpenInventory().getTopInventory())) {
            prompt.clear();
            player.closeInventory();
            ActionBar.send(player, "&7Tempo esgotado. Nada foi alterado.");
        }
    }
}
