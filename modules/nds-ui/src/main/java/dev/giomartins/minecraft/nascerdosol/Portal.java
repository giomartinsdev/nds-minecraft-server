package dev.giomartins.minecraft.nascerdosol;

import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer;

/**
 * The v2 menu: a screen drawn as a NATIVE form on Bedrock and as a native
 * dialog on Java, instead of the 54-slot chest of {@code /nds}.
 *
 * <h2>Why the same data, two surfaces</h2>
 *
 * The button list still comes from {@code GET /v1/screens/{id}} — the same
 * {@code screens}/{@code screen_items} tables, the same keys and the same
 * click endpoint. Nothing about the v2 lives only in the jar: editing the row
 * in Postgres changes the next form/dialog, exactly like editing the chest
 * menu. Only the SURFACE changes.
 *
 * <h2>The one layout rule</h2>
 *
 * Slot {@value #HEADER_SLOT} is the header, not a button: its name is the
 * form's subtitle and its lore is the text under it. Every other real item is a
 * button, in slot order. Glass and panes are decoration and never become a
 * button — a chest needs fillers, a form does not.
 */
final class Portal {

    /** The player door. Also the API screen id. */
    static final String PLAYER = "nds";

    /** The staff door. Also the API screen id. */
    static final String ADMIN = "ndsa";

    /** The submenu behind "Loja". */
    static final String SHOP = "nds_shop";

    /** Slot that carries the text of the form instead of a button. */
    static final int HEADER_SLOT = 4;

    /**
     * Bedrock texture paths, keyed by Bukkit material.
     *
     * <p>Bedrock names are not derivable from Bukkit names (a chest is a BLOCK
     * texture, red dye is {@code dye_powder_red}), so the icons the seed uses
     * are listed here. An unknown material simply has no icon: a wrong path
     * would show a missing-texture square, which is worse than a plain button.
     */
    private static final Map<String, String> TEXTURES = textures();

    /**
     * The head of the API's model ids ({@code icons/coracao_zumbi}).
     *
     * <p>The Bedrock UI pack ships every icon flat, at
     * {@code textures/items/<file>}: the client resolves the texture by path,
     * so only this head is swapped.
     */
    private static final String MODEL_ICONS = "icons/";

    private Portal() {}

    static boolean isPortal(String screen) {
        if (screen == null) {
            return false;
        }
        String base = screen.contains(":")
                ? screen.substring(0, screen.indexOf(':'))
                : screen;
        return base.equals(PLAYER)
                || base.equals(ADMIN) || base.equals(SHOP);
    }

    /**
     * Whether this screen is the player home that uses the 3x3 card skin.
     *
     * <p>The official `/nds` root has the card art with the title baked in and
     * no header slot; other portals keep the generic site skin.
     */
    static boolean isHome(String screen) {
        if (screen == null) {
            return false;
        }
        String base = screen.contains(":")
                ? screen.substring(0, screen.indexOf(':'))
                : screen;
        return base.equals(PLAYER);
    }

    static boolean isAdminPortal(String screen) {
        return screen != null && screen.startsWith(ADMIN);
    }

    /**
     * Whether the screen uses the slate/gold admin skin. This is a VISUAL
     * predicate only: {@link #isAdminPortal} remains the access gate for the
     * `/ndsa` door, and the API enforces admin access per screen.
     */
    static boolean isAdminSkin(String screen) {
        if (screen == null) {
            return false;
        }
        String base = screen.contains(":")
                ? screen.substring(0, screen.indexOf(':'))
                : screen;
        return base.equals(ADMIN)
                || base.equals("admin")
                || base.equals("hearts_admin")
                || base.equals("notice_pick")
                || base.startsWith("admin_");
    }

    /** The header item, or null when the seed did not give the screen one. */
    static Dto.Item header(Dto.Render render) {
        if (render == null || render.items() == null || isHome(render.screen())) {
            // The home has no header: slot 4 is the Placar card.
            return null;
        }
        for (Dto.Item item : render.items()) {
            if (item != null && item.slot() == HEADER_SLOT) {
                return item;
            }
        }
        return null;
    }

    /** Buttons in slot order: header, fillers and decorations removed. */
    static List<Dto.Item> buttons(Dto.Render render) {
        List<Dto.Item> out = new ArrayList<>();
        if (render == null || render.items() == null) {
            return out;
        }
        for (Dto.Item item : render.items()) {
            if (item == null || item.key() == null || item.key().isBlank()) {
                continue;
            }
            if ((item.slot() == HEADER_SLOT && !isHome(render.screen()))
                    || isDecoration(item)) {
                continue;
            }
            out.add(item);
        }
        out.sort(Comparator.comparingInt(Dto.Item::slot));
        return out;
    }

    static Dto.Item itemByKey(Dto.Render render, String key) {
        if (render == null || render.items() == null || key == null) {
            return null;
        }
        for (Dto.Item item : render.items()) {
            if (item != null && key.equals(item.key())) {
                return item;
            }
        }
        return null;
    }

    /**
     * The text under the title: the header's name, then its lore, one line per
     * entry.
     *
     * <p>Neither surface has a real subtitle field — a Bedrock form has title
     * and content, a Paper dialog has title and body. The header's name is the
     * subtitle the seed wrote, so it opens the body; the lore follows it.
     */
    static String content(Dto.Render render) {
        Dto.Item header = header(render);
        if (header == null) {
            return "";
        }
        StringBuilder out = new StringBuilder();
        appendLine(out, header.name());
        if (header.lore() != null) {
            for (String line : header.lore()) {
                appendLine(out, line);
            }
        }
        return out.toString();
    }

    /** Legacy {@code &} text as the player reads it, no formatting codes. */
    static String plain(String legacy) {
        if (legacy == null || legacy.isEmpty()) {
            return "";
        }
        return PlainTextComponentSerializer.plainText().serialize(Renderer.text(legacy));
    }

    /** Appends one plain line, skipping blanks: a form has no empty paragraph. */
    private static void appendLine(StringBuilder out, String legacy) {
        String line = plain(legacy);
        if (line.isBlank()) {
            return;
        }
        if (out.length() > 0) {
            out.append('\n');
        }
        out.append(line);
    }

    /**
     * The Bedrock texture of an item, or {@code null} for "no icon".
     *
     * <p>Two sources, in this order:
     *
     * <ol>
     *   <li>the item's {@code model} — {@code icons/coracao_zumbi} becomes
     *       {@code textures/items/coracao_zumbi}, which the Bedrock UI pack
     *       ({@code bedrock-ui-pack/}) ships. This is what gives the custom art
     *       on the phone; the Java client gets it through {@code item_model}.
     *   <li>the material — the vanilla texture, for a button the admin never
     *       gave a model to.
     * </ol>
     *
     * <p>The material map used to be the only source, and two of its paths do
     * not exist in Bedrock ({@code heart_of_the_sea} is
     * {@code heartofthesea_closed}; there is no {@code textures/items/bell}).
     * The missing texture is the purple-and-black cube, so those two were
     * corrected as well — they now matter only for an item without a model,
     * or for a player who has not downloaded the pack yet.
     *
     * <p>Package-private so the self-check can pin the seed's icons without
     * loading a client.
     */
    static String texture(String material, String model) {
        String fromModel = textureOfModel(model);
        if (fromModel != null) {
            return fromModel;
        }
        if (material == null) {
            return null;
        }
        return TEXTURES.get(material);
    }

    /**
     * {@code icons/coracao_zumbi} to {@code textures/items/coracao_zumbi}, or
     * {@code null} when there is no model to name a texture after.
     *
     * <p>The model is already namespaced by the API as {@code icons/<file>},
     * and the pack ships every file at the flat {@code textures/items/<file>};
     * only the head is replaced. A model that does not start with
     * {@code icons/} is left alone: it is not ours to guess.
     */
    static String textureOfModel(String model) {
        if (model == null || model.isBlank()) {
            return null;
        }
        String head = MODEL_ICONS;
        if (!model.startsWith(head) || model.length() == head.length()) {
            return null;
        }
        return "textures/items/" + model.substring(head.length());
    }

    private static boolean isDecoration(Dto.Item item) {
        String material = item.material() == null ? "" : item.material();
        return material.equals("GLASS_PANE")
                || material.endsWith("_STAINED_GLASS_PANE")
                || material.equals("AIR")
                || material.equals("BARRIER");
    }

    private static Map<String, String> textures() {
        Map<String, String> map = new LinkedHashMap<>();
        map.put("GOLD_BLOCK", "textures/blocks/gold_block");
        map.put("PLAYER_HEAD", "textures/ui/icon_steve");
        map.put("EMERALD", "textures/items/emerald");
        map.put("CHEST", "textures/blocks/chest_front");
        map.put("ENDER_CHEST", "textures/blocks/ender_chest_front");
        // `heart_of_the_sea` does not exist on Bedrock; the file is
        // `heartofthesea_closed` (confirmed in vanilla item_texture.json).
        map.put("HEART_OF_THE_SEA", "textures/items/heartofthesea_closed");
        map.put("COMMAND_BLOCK", "textures/blocks/command_block");
        map.put("PAPER", "textures/items/paper");
        map.put("NAME_TAG", "textures/items/name_tag");
        map.put("BOOK", "textures/items/book_normal");
        map.put("DIAMOND", "textures/items/diamond");
        map.put("GOLD_INGOT", "textures/items/gold_ingot");
        map.put("IRON_PICKAXE", "textures/items/iron_pickaxe");
        // There is no `textures/items/bell` on Bedrock: the bell is a block.
        map.put("BELL", "textures/blocks/bell_side");
        map.put("BLACK_BANNER", "textures/items/banner_pattern");
        return Map.copyOf(map);
    }
}
