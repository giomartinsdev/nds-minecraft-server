package dev.giomartins.minecraft.nascerdosol;

import java.util.List;

/**
 * Self-check for {@link Portal}'s layout contract. No framework, no server.
 *
 * <pre>
 *   mvn -q test-compile
 *   mvn -q dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
 *   java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
 *       dev.giomartins.minecraft.nascerdosol.PortalCheck
 * </pre>
 *
 * <p>What is at risk: a filler (glass) or the header turning into a button, or a
 * button landing out of order. On Bedrock that means a form with a " " button
 * or a menu whose order changes with the seed's internal slot numbers; on Java
 * it means a dialog with the same defect. Both are silent — the form opens —
 * so the rule earns a check.
 */
public final class PortalCheck {

    public static void main(String[] args) {
        // Doors: only the three ids, including the plain ones, are portals.
        check(Portal.isPortal("nds"), "nds is a portal");
        reject(Portal.isPortal("nds_canary"), "the retired canary id is not a portal");
        check(Portal.isHome("nds"), "nds uses the card skin");
        reject(Portal.isHome("nds_shop"), "nds_shop is not the home");
        Dto.Render home = new Dto.Render("nds", "&6Menu", 54, List.of(
                item(4, "main.ranks", "GOLD_BLOCK"),
                item(1, "main.profile", "PLAYER_HEAD")));
        reject(Portal.header(home) != null, "home has no header item");
        check(Portal.buttons(home).size() == 2, "home slot 4 is a button");
        check(Portal.buttons(home).get(0).key().equals("main.profile"),
                "home first button is slot 1");
        check(Portal.buttons(home).get(1).key().equals("main.ranks"),
                "home second button is slot 4");
        check(Portal.isPortal("ndsa"), "ndsa is a portal");
        check(Portal.isPortal("nds_shop"), "nds_shop is a portal");
        check(Portal.isPortal("nds_shop:abc"), "a suffixed portal is a portal");
        reject(Portal.isPortal("ndsx"), "ndsx is not a portal");
        reject(Portal.isPortal("main"), "main is not a portal");
        reject(Portal.isPortal(null), "null is not a portal");
        check(Portal.isAdminPortal("ndsa"), "ndsa is the admin door");
        reject(Portal.isAdminPortal("nds"), "nds is not the admin door");
        // The visual skin reaches every admin screen, but the access gate
        // remains the `/ndsa` prefix only.
        check(Portal.isAdminSkin("ndsa"), "ndsa uses the admin skin");
        check(Portal.isAdminSkin("ndsa:page"), "a suffixed ndsa screen uses the admin skin");
        check(Portal.isAdminSkin("admin"), "the legacy admin hub uses the admin skin");
        check(Portal.isAdminSkin("admin_modules"), "admin modules uses the admin skin");
        check(Portal.isAdminSkin("admin_guild:abc"), "a suffixed admin screen uses the admin skin");
        check(Portal.isAdminSkin("hearts_admin:bia"), "hearts admin uses the admin skin");
        check(Portal.isAdminSkin("notice_pick"), "notice picker uses the admin skin");
        reject(Portal.isAdminSkin("nds"), "nds is not an admin skin");
        reject(Portal.isAdminSkin("nds_shop"), "nds_shop keeps the generic skin");
        reject(Portal.isAdminSkin("notice"), "a player screen is not an admin skin");
        reject(Portal.isAdminSkin(null), "null is not an admin skin");
        reject(Portal.isAdminPortal("admin_modules"), "admin_modules is not the admin portal door");

        Dto.Render render = new Dto.Render("nds_shop", "&6Menu", 54, List.of(
                item(53, "nds.close", "BLACK_BANNER"),
                item(Portal.HEADER_SLOT, "nds.info", "PAPER"),
                item(20, "main.hearts", "HEART_OF_THE_SEA"),
                item(0, "nds.glass.0", "GRAY_STAINED_GLASS_PANE"),
                item(10, "nds.ranks", "GOLD_BLOCK"),
                item(12, "nds.profile", "PLAYER_HEAD")));

        // The header is data, never a button (on the non-home portals).
        check(Portal.header(render).key().equals("nds.info"), "header is slot 4");

        // The header's NAME is the subtitle neither surface has a field for, so
        // it opens the body; the lore follows, one line per entry.
        check(Portal.content(render).equals("Botão\nlinha"),
                "content is the header name plus its lore, got " + Portal.content(render));

        // Buttons come in slot order and skip the header and the filler.
        List<Dto.Item> buttons = Portal.buttons(render);
        check(buttons.size() == 4, "four buttons, got " + buttons.size());
        check(buttons.get(0).key().equals("nds.ranks"), "first button is slot 10");
        check(buttons.get(1).key().equals("nds.profile"), "second is slot 12");
        check(buttons.get(2).key().equals("main.hearts"), "third is slot 20");
        check(buttons.get(3).key().equals("nds.close"), "last is slot 53");

        // Key lookup is what a click uses; the slot can move without moving the button.
        check(Portal.itemByKey(render, "nds.profile").slot() == 12, "lookup by key");
        reject(Portal.itemByKey(render, "nope") != null, "unknown key has no item");

        // Icons: known materials have a Bedrock path; unknown ones have NONE,
        // because a wrong path renders a missing-texture square. Both of these
        // were the purple cube in game: the Bedrock file names are not the
        // Bukkit ones.
        check("textures/blocks/gold_block".equals(Portal.texture("GOLD_BLOCK", null)),
                "gold block icon");
        check("textures/ui/icon_steve".equals(Portal.texture("PLAYER_HEAD", null)),
                "player head icon");
        check("textures/items/heartofthesea_closed".equals(Portal.texture("HEART_OF_THE_SEA", null)),
                "heart of the sea uses the Bedrock file name");
        check("textures/blocks/bell_side".equals(Portal.texture("BELL", null)),
                "bell is a block texture in Bedrock");
        reject(Portal.texture("SOMETHING_NEW", null) != null, "unknown material has no icon");

        // The model wins over the material: it is the artist's art, shipped by
        // the Bedrock UI pack. This is what removes the vanilla fallback (the
        // iron pickaxe on the professions button) on the phone.
        check("textures/items/coracao_zumbi".equals(Portal.textureOfModel("icons/coracao_zumbi")),
                "model becomes a flat texture path");
        check("textures/items/coracao_zumbi"
                        .equals(Portal.texture("IRON_PICKAXE", "icons/coracao_zumbi")),
                "model wins over the material");
        check("textures/items/profissoes".equals(Portal.texture("IRON_PICKAXE", "icons/profissoes")),
                "professions button gets its own art");
        // A model outside our namespace is not guessed: the material still
        // applies, and with no material there is no icon at all.
        reject(Portal.textureOfModel("minecraft:something") != null, "foreign model is not ours");
        check("textures/items/paper".equals(Portal.texture("PAPER", "minecraft:something")),
                "foreign model keeps the material");
        reject(Portal.texture(null, null) != null, "no material and no model has no icon");
        reject(Portal.textureOfModel(null) != null, "null model has no texture");
        reject(Portal.textureOfModel("icons/") != null, "empty file name has no texture");
        reject(Portal.textureOfModel("") != null, "blank model has no texture");

        // An empty/absent render is not a crash.
        check(Portal.buttons(null).isEmpty(), "null render has no buttons");
        check(Portal.header(null) == null, "null render has no header");

        System.out.println("portal: todos os casos passaram");
    }

    private static Dto.Item item(int slot, String key, String material) {
        return new Dto.Item(slot, key, material, "&fBotão", List.of("&7linha"), 1,
                false, null, null, null, null);
    }

    private static void check(boolean ok, String what) {
        if (!ok) {
            throw new AssertionError(what);
        }
    }

    private static void reject(boolean ok, String what) {
        check(!ok, what);
    }
}
