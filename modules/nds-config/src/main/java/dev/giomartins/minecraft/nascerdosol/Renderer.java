package dev.giomartins.minecraft.nascerdosol;

import com.destroystokyo.paper.profile.PlayerProfile;
import java.util.ArrayList;
import java.util.List;
import java.util.UUID;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.NamedTextColor;
import net.kyori.adventure.text.format.TextDecoration;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;
import org.bukkit.Bukkit;
import org.bukkit.DyeColor;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.block.banner.Pattern;
import org.bukkit.block.banner.PatternType;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.inventory.meta.BannerMeta;
import org.bukkit.inventory.meta.SkullMeta;

/**
 * Turns a {@link Dto.Render} into a real {@link Inventory}.
 *
 * <p>This is the only class that knows how to draw. The plugin decides no
 * colour, name, order or amount: all of it comes from the render. A typo in the
 * database degrades ONE item (into a barrier), never the whole menu — the
 * player can still click "Fechar".
 */
public final class Renderer {

    /**
     * {@code &} codes from the database become Components. Legacy and not
     * MiniMessage on purpose: the database is edited by people who never opened
     * the Adventure docs, and {@code &6} is what they already know.
     */
    private static final LegacyComponentSerializer LEGACY =
            LegacyComponentSerializer.legacyAmpersand();

    /**
     * Size used when the API sends none. Every screen of this server is 54 (the
     * 6-row chest); 27 here is only the last resort before {@link #clampSize}
     * checks the value against what Bukkit accepts.
     */
    private static final int DEFAULT_SIZE = 54;

    /**
     * The size the skin was drawn for: 6 rows, the whole 176x222 window. Any
     * other size would put the glyph over the wrong area, so the skin is only
     * applied here.
     */
    private static final int SKINNED_SIZE = 54;

    /**
     * The font the GUI pack defines ({@code assets/nascerdosol/font/gui.json}).
     * The three characters are the picture itself and the two negative spaces
     * that align it: -8px to cancel the title's left inset and -165px to bring
     * the page name back into the header after the glyph's 177px advance.
     *
     * <p>If the player has not downloaded the pack yet (or is on Bedrock, where
     * the Java font does not convert), these render as missing glyphs — which is
     * why the skin is a per-player choice, never a global one.
     */
    private static final Key GUI_FONT = Key.key("nascerdosol", "gui");
    public static final String GUI_GLYPH = "\uE001\uE000\uE002";

    /**
     * The home (/nds) glyph: the slate-blue panel with the 3x3 grid of cards.
     * It has the same 176x222 size and the same negative spaces as the generic
     * glyph; only the art changes, so other screens keep the website skin
     * instead of inheriting the home cards.
     */
    public static final String HOME_GLYPH = "\uE001\uE003\uE002";

    /**
     * The admin (/ndsa and admin_* screens) glyph: the same slate-blue panel and
     * gold frame as the home, without a baked title. The admin screens have
     * dynamic breadcrumbs, so the page name is drawn over the header strip.
     */
    public static final String ADMIN_GLYPH = "\uE001\uE004\uE002";

    private Renderer() {}

    /** Builds the inventory. {@code holder} receives the inventory itself (cycle). */
    public static Inventory build(Dto.Render render, MenuHolder holder) {
        return build(render, holder, false, false, false);
    }

    /**
     * Builds the inventory, optionally with the GUI-pack skin on the title.
     *
     * @param skin true for a Java client that has the server pack: the title
     *             starts with the background glyph and the page name is drawn
     *             inside its header
     */
    public static Inventory build(Dto.Render render, MenuHolder holder, boolean skin) {
        return build(render, holder, skin, false, false);
    }

    /**
     * Builds the inventory with the home card skin when {@code home} is true.
     *
     * @param home true only for the `/nds` home root: the glyph has the 3x3
     *             cards and the title baked into the header, so the page name
     *             is not drawn on top of it
     */
    public static Inventory build(Dto.Render render, MenuHolder holder, boolean skin, boolean home) {
        return build(render, holder, skin, home, false);
    }

    /**
     * Builds the inventory with the admin slate/gold skin when {@code admin} is
     * true. The admin art has no baked title, so the page breadcrumb is drawn
     * over its header strip.
     *
     * @param admin true for `/ndsa` and the legacy admin sub-screens
     */
    public static Inventory build(
            Dto.Render render, MenuHolder holder, boolean skin, boolean home, boolean admin) {
        int size = clampSize(render.size());
        boolean skinned = skin && size == SKINNED_SIZE;
        Inventory inventory = Bukkit.createInventory(holder, size, title(render.title(), skinned, home, admin));
        holder.attach(inventory);

        if (render.items() == null) {
            return inventory;
        }
        for (Dto.Item item : render.items()) {
            if (item.slot() < 0 || item.slot() >= size) {
                // Slot outside the size: the database has data from a bigger
                // screen on a smaller one (manual edit). Skipping beats blowing up.
                continue;
            }
            try {
                inventory.setItem(item.slot(), stack(item));
            } catch (RuntimeException e) {
                // This class's contract: bad data degrades ONE slot, never the
                // menu. A material with no item form (CARROTS, FIRE) used to
                // close the whole screen.
                inventory.setItem(item.slot(), fallback(item));
            }
        }
        return inventory;
    }

    /** Barrier keeping the original name: the admin sees which item is wrong. */
    private static ItemStack fallback(Dto.Item item) {
        ItemStack stack = new ItemStack(Material.BARRIER);
        ItemMeta meta = stack.getItemMeta();
        if (meta != null) {
            String name = item.name() == null || item.name().isEmpty()
                    ? item.material()
                    : item.name();
            meta.displayName(text(name).decoration(TextDecoration.ITALIC, false));
            meta.lore(List.of(text("&cMaterial inválido: &f" + item.material())
                    .decoration(TextDecoration.ITALIC, false)));
            stack.setItemMeta(meta);
        }
        return stack;
    }

    /** One item. An invalid material becomes a BARRIER showing the original name. */
    public static ItemStack stack(Dto.Item item) {
        // `toItem` is what keeps the whole screen from failing: a block with no
        // item form (planted carrot, fire, kelp) throws in `new ItemStack` and
        // the exception would bubble to `build`. See {@link Materials}.
        Material material = Materials.toItem(material(item.material()));
        int amount = Math.max(1, Math.min(64, item.amount() <= 0 ? 1 : item.amount()));

        // A PLAYER item comes with its own bytes: rebuild the real stack, so the
        // client draws the enchantment, the potion effect and the durability
        // that a material cannot describe. When the payload is unreadable (a
        // newer server's format, a corrupted row) the plain material still
        // draws — one slot degraded, never the menu.
        ItemStack real = ItemCodec.decode(item.itemData());
        ItemStack stack = real == null ? new ItemStack(material, amount) : real;
        if (real != null) {
            // The stack size belongs to the SLOT (the listing quantity), not to
            // the serialized unit, which is always 1.
            stack.setAmount(Math.max(1, Math.min(amount, stack.getMaxStackSize())));
        }
        ItemMeta meta = stack.getItemMeta();
        if (meta == null) {
            return stack;
        }

        if (item.name() != null && !item.name().isEmpty()) {
            meta.displayName(text(item.name()).decoration(TextDecoration.ITALIC, false));
        }
        if (item.lore() != null && !item.lore().isEmpty()) {
            List<Component> lore = new ArrayList<>(item.lore().size());
            for (String line : item.lore()) {
                lore.add(text(line).decoration(TextDecoration.ITALIC, false));
            }
            meta.lore(lore);
        }
        if (real == null) {
            // The system icon from the server pack. The material stays as the
            // fallback for a client without the pack (the model would render as
            // the missing cube only when the client HAS the pack but not the
            // file, which the pack parity check prevents).
            if (item.model() != null && !item.model().isBlank()) {
                NamespacedKey model = NamespacedKey.fromString("nascerdosol:" + item.model());
                if (model != null) {
                    meta.setItemModel(model);
                }
            }
            if (item.glow()) {
                // Paper's `setEnchantmentGlintOverride` does not add a real
                // enchantment: the item does not gain "+1 Sharpness" in the
                // tooltip.
                meta.setEnchantmentGlintOverride(Boolean.TRUE);
            }
            // The payload carries its own layers; overlaying the API's would
            // erase what the player actually deposited.
            applyBannerPatterns(stack, meta, item.bannerPatterns());
        }
        if (item.head() != null && meta instanceof SkullMeta skull) {
            applyHead(skull, item.head());
        }
        stack.setItemMeta(meta);
        return stack;
    }

    /**
     * Applies the API's vanilla layer identifiers when this is a banner.
     * Missing or malformed layers leave the plain banner intact so older API
     * data and manually edited rows never take the whole menu down.
     */
    private static void applyBannerPatterns(
            ItemStack stack, ItemMeta meta, List<Dto.BannerPattern> definitions) {
        if (!(meta instanceof BannerMeta banner) || definitions == null || definitions.isEmpty()) {
            return;
        }
        List<Pattern> patterns = new ArrayList<>(definitions.size());
        try {
            for (Dto.BannerPattern definition : definitions) {
                if (definition == null || definition.pattern() == null || definition.color() == null) {
                    return;
                }
                PatternType type = patternType(definition.pattern());
                DyeColor color = DyeColor.valueOf(definition.color().toUpperCase(java.util.Locale.ROOT));
                if (type == null) {
                    return;
                }
                patterns.add(new Pattern(color, type));
            }
            banner.setPatterns(patterns);
            stack.setItemMeta(banner);
        } catch (IllegalArgumentException ignored) {
            // Keep the material/name/lore and fall back to a plain banner.
        }
    }

    /**
     * Resolves both the API's short vanilla ids and fully-qualified namespaced
     * ids against Paper's registry. The old identifier lookup is retained only
     * as a compatibility fallback for older server jars.
     */
    private static PatternType patternType(String raw) {
        String identifier = raw.trim().toLowerCase(java.util.Locale.ROOT);
        String namespaced = identifier.contains(":") ? identifier : "minecraft:" + identifier;
        try {
            return PatternType.valueOf(namespaced);
        } catch (IllegalArgumentException | IllegalStateException ignored) {
            return PatternType.getByIdentifier(identifier);
        }
    }

    /**
     * Player head by UUID and name. In offline mode the UUID is derived from the
     * name, so {@code createProfile} is enough and never touches the auth
     * server (which does not exist here).
     */
    private static void applyHead(SkullMeta skull, Dto.Head head) {
        try {
            UUID id = head.uuid() == null || head.uuid().isBlank()
                    ? null
                    : UUID.fromString(head.uuid());
            PlayerProfile profile = id == null
                    ? Bukkit.createProfile(head.name())
                    : Bukkit.createProfile(id, head.name());
            skull.setPlayerProfile(profile);
        } catch (IllegalArgumentException e) {
            // Malformed UUID in the database: keep Steve's head instead of
            // taking the menu down.
        }
    }

    /**
     * Material from the database, or BARRIER. The name is Bukkit's
     * {@code Material}, but {@code minecraft:emerald} (the vanilla form) works
     * too — whoever edits the database does not need to know the difference.
     */
    public static Material material(String raw) {
        if (raw == null || raw.isBlank()) {
            return Material.BARRIER;
        }
        String name = raw.trim();
        int colon = name.indexOf(':');
        if (colon >= 0) {
            name = name.substring(colon + 1);
        }
        Material material = Material.matchMaterial(name);
        return material == null ? Material.BARRIER : material;
    }

    /**
     * A valid chest size. The API already constrains it in the database CHECK;
     * clamping here is the second barrier — the server must not blindly trust
     * what arrives over the network.
     */
    public static int clampSize(int size) {
        if (size == 9 || size == 18 || size == 27 || size == 36 || size == 45 || size == 54) {
            return size;
        }
        return DEFAULT_SIZE;
    }

    /** Database text as a Component. An empty line becomes an empty component, not null. */
    public static Component text(String legacy) {
        if (legacy == null) {
            return Component.empty();
        }
        return LEGACY.deserialize(legacy);
    }

    /**
     * The container title: optionally the skin glyph followed by the page name.
     *
     * <p>The glyph is WHITE on purpose. A chest title is drawn in dark grey by
     * default and the glyph is a texture modulated by the text colour; any other
     * colour would tint the whole panel. The page name keeps its own colours
     * from the database because the two are siblings, not nested.
     */
    public static Component title(String legacy, boolean skin) {
        return title(legacy, skin, false, false);
    }

    public static Component title(String legacy, boolean skin, boolean home) {
        return title(legacy, skin, home, false);
    }

    public static Component title(String legacy, boolean skin, boolean home, boolean admin) {
        if (!skin) {
            return text(legacy);
        }
        String glyph = home ? HOME_GLYPH : admin ? ADMIN_GLYPH : GUI_GLYPH;
        Component art = Component.text(glyph).font(GUI_FONT).color(NamedTextColor.WHITE);
        if (home) {
            // The home art already has the title "NASCER DO SOL" inside the header:
            // the page name cannot be drawn on top.
            return art;
        }
        // The admin art has no baked title: the breadcrumb is drawn over its
        // header strip, exactly like the generic skin.
        return Component.empty().append(art).append(text(legacy));
    }
}
