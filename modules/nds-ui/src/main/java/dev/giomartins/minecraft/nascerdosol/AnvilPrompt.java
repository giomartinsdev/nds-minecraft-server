package dev.giomartins.minecraft.nascerdosol;

import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer;
import org.bukkit.Material;
import org.bukkit.entity.Player;
import org.bukkit.inventory.AnvilInventory;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryView;
import org.bukkit.inventory.view.AnvilView;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.ItemMeta;

/**
 * The text prompt as an ANVIL: the player writes in the field and takes the
 * result item to confirm.
 *
 * <p>The chest menu has no text field, and a chat line hijacks the server chat
 * for a sentence that belongs to the menu. The anvil is the native Minecraft
 * answer: slot 0 is the note the player edits, slot 2 is the "OK" button, and
 * closing the window is cancel with no message to undo.
 */
final class AnvilPrompt {

    /** Where the note the player edits lives. */
    static final int INPUT_SLOT = 0;

    /** The anvil's output slot: taking it is the confirmation. */
    static final int RESULT_SLOT = 2;

    /**
     * The field starts with this sentence instead of "Name Tag" when the prompt
     * has no expected value. It is stripped before the answer is sent, so an
     * untouched anvil counts as empty and the API's own validation answers with
     * its format sentence.
     */
    static final String PLACEHOLDER = "Digite aqui";

    private final String screen;
    private final String promptId;
    private final boolean admin;
    private final AnvilInventory inventory;
    /** Name shown by an untouched field; also stripped from the answer. */
    private final String placeholder;

    private AnvilPrompt(String screen, String promptId, boolean admin,
                        AnvilInventory inventory, String placeholder) {
        this.screen = screen;
        this.promptId = promptId;
        this.admin = admin;
        this.inventory = inventory;
        this.placeholder = placeholder;
    }

    /**
     * Opens a REAL anvil menu.
     *
     * <p>{@code Bukkit.createInventory(holder, ANVIL)} gives a
     * {@code CraftInventoryCustom}: the client paints an anvil, but the server
     * never receives the typed text (the rename packet is only handled by an
     * {@code AnvilMenu}) and {@code PrepareAnvilEvent} never fires, so the
     * result slot stays empty and "take the item to confirm" could never work.
     * Opening the real menu at the player's feet ({@code force = true}, no block
     * needed) is what makes the field and the output slot real.
     *
     * @return {@code null} when the menu could not be opened; the caller falls
     *     back to the chat line instead of leaving the player in a dead screen.
     */
    static AnvilPrompt open(Player player, String screen, String promptId, boolean admin,
                            String title, String value) {
        InventoryView view = player.openAnvil(player.getLocation(), true);
        if (view == null || !(view.getTopInventory() instanceof AnvilInventory anvil)) {
            return null;
        }
        String label = title == null || title.isBlank() ? PLACEHOLDER : title.trim();
        // Vanilla paints every anvil as "Repair & Name". The prompt is not a
        // repair: the title carries what the player must type ("Preço em NDSC",
        // "Nome do item"), so the window itself says what it is asking for.
        view.setTitle(label);
        AnvilPrompt prompt = new AnvilPrompt(screen, promptId, admin, anvil, label);
        prompt.prefill(value);
        return prompt;
    }

    /**
     * Puts the note in the input slot, pre-filled with the answer the API
     * expects when there is exactly one (the word that confirms a loss, the cap
     * in force). The client copies the item's name into the anvil field and
     * sends it back, so confirming is taking the item instead of typing over a
     * placeholder — which is exactly how a typo turned a confirmation into a
     * cancel. With free text the field starts with the prompt label, so the
     * player reads what to type instead of the generic "Digite aqui".
     */
    private void prefill(String value) {
        ItemStack input = new ItemStack(Material.NAME_TAG);
        ItemMeta meta = input.getItemMeta();
        meta.displayName(Component.text(value == null || value.isBlank()
                ? placeholder
                : value));
        input.setItemMeta(meta);
        // The client answers a slot-0 change by filling the rename field and
        // sending the name back; the server's createResult then asks this class
        // for the output item (PrepareAnvilEvent).
        inventory.setItem(INPUT_SLOT, input);
    }

    /** Empties the anvil so closing it cannot drop the note into the world. */
    void clear() {
        inventory.setItem(INPUT_SLOT, new ItemStack(Material.AIR));
        inventory.setItem(1, new ItemStack(Material.AIR));
        inventory.setItem(RESULT_SLOT, new ItemStack(Material.AIR));
    }

    boolean owns(Inventory other) {
        return other == inventory;
    }

    String screen() {
        return screen;
    }

    String promptId() {
        return promptId;
    }

    boolean admin() {
        return admin;
    }

    /**
     * The typed text, with the placeholder treated as "nothing typed".
     *
     * <p>The text lives in the menu ({@code AnvilView#getRenameText}), not in the
     * inventory: reading it from the view is what the server actually received
     * from the client, while {@code AnvilInventory#getRenameText} is a cached
     * legacy copy that can stay null when the inventory has no tracked viewers.
     */
    String answer(AnvilView view) {
        String text = view.getRenameText();
        if (text == null) {
            // The client has not sent a rename packet yet (the opening tick).
            // What the field shows is the note's own name, so that is the answer.
            ItemStack input = view.getTopInventory().getItem(INPUT_SLOT);
            if (input == null || input.getType() == Material.AIR) {
                return "";
            }
            Component name = input.getItemMeta().displayName();
            text = name == null
                    ? ""
                    : PlainTextComponentSerializer.plainText().serialize(name);
        }
        text = text.trim();
        return text.equals(placeholder) ? "" : text;
    }

    /**
     * The item the anvil shows in the result slot. Without it the field can be
     * typed but slot 2 stays empty, and there would be no "take to confirm".
     */
    ItemStack result(AnvilView view) {
        String text = answer(view);
        if (text.isEmpty()) {
            // AIR, not null: the caller puts this straight into the result slot.
            return new ItemStack(Material.AIR);
        }
        ItemStack result = new ItemStack(Material.NAME_TAG);
        ItemMeta meta = result.getItemMeta();
        meta.displayName(Component.text(text));
        result.setItemMeta(meta);
        return result;
    }
}
