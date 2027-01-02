package dev.giomartins.minecraft.nascerdosol;

import net.kyori.adventure.key.Key;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.TextComponent;
import net.kyori.adventure.text.format.NamedTextColor;
import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer;

/**
 * Self-check for the chest title that carries the GUI-pack skin. No server.
 *
 * <pre>
 *   mvn -q dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
 *   javac -d /tmp/gui -cp "target/classes:$(cat /tmp/cp.txt)" \
 *       src/test/java/dev/giomartins/minecraft/nascerdosol/GuiCheck.java
 *   java -cp "/tmp/gui:target/classes:$(cat /tmp/cp.txt)" \
 *       dev.giomartins.minecraft.nascerdosol.GuiCheck
 * </pre>
 *
 * <p>What is at risk: the background is a glyph whose advance the following
 * text inherits. If the page name ended up inside the custom font it would draw
 * as a missing glyph — a blank title, not an error — and if the glyph lost its
 * white colour the whole picture would be tinted by the chest title's grey.
 * Both are silent, so they earn a check.
 */
public final class GuiCheck {

    public static void main(String[] args) {
        // Without the skin the title is exactly what the database says.
        Component plain = Renderer.title("&6Menu", false);
        same("Menu", PlainTextComponentSerializer.plainText().serialize(plain), "plain title");
        check(plain.children().isEmpty(), "plain title has no glyph children");

        // With the skin: the glyph, then the page name, as siblings.
        Component skin = Renderer.title("&6Menu", true);
        check(skin.children().size() == 2, "skin has glyph + name, got " + skin.children().size());

        Component glyph = skin.children().get(0);
        check(glyph instanceof TextComponent text && text.content().equals(Renderer.GUI_GLYPH),
                "first child is the glyph, got " + glyph);
        same("nascerdosol:gui", String.valueOf(glyph.font()), "glyph font");
        check(Key.key("nascerdosol", "gui").equals(glyph.font()), "font key");
        check(NamedTextColor.WHITE.equals(glyph.color()),
                "glyph must be white, got " + glyph.color());

        // The name must NOT inherit the custom font: it has to draw normally.
        Component name = skin.children().get(1);
        check(name.font() == null, "name keeps the default font, got " + name.font());

        same(Renderer.GUI_GLYPH + "Menu",
                PlainTextComponentSerializer.plainText().serialize(skin), "skin title text");

        // A home (/nds) has its own glyph, with the title already drawn in the art:
        // the page name does not go on top.
        Component home = Renderer.title("&6Menu", true, true);
        check(home instanceof TextComponent homeText
                        && homeText.content().equals(Renderer.HOME_GLYPH),
                "home title is only the home glyph, got " + home);
        same("nascerdosol:gui", String.valueOf(home.font()), "home glyph font");

        // Admin screens share the slate/gold home art but have dynamic
        // breadcrumbs, so the page name IS drawn over the header strip.
        Component admin = Renderer.title("&6&lMódulos &8› &fCentral", true, false, true);
        check(admin.children().size() == 2, "admin skin has glyph + name, got " + admin.children().size());
        Component adminGlyph = admin.children().get(0);
        check(adminGlyph instanceof TextComponent adminText
                        && adminText.content().equals(Renderer.ADMIN_GLYPH),
                "admin first child is the admin glyph, got " + adminGlyph);
        same("nascerdosol:gui", String.valueOf(adminGlyph.font()), "admin glyph font");
        check(NamedTextColor.WHITE.equals(adminGlyph.color()),
                "admin glyph must be white, got " + adminGlyph.color());
        Component adminName = admin.children().get(1);
        check(adminName.font() == null, "admin name keeps the default font, got " + adminName.font());
        same(Renderer.ADMIN_GLYPH + "Módulos › Central",
                PlainTextComponentSerializer.plainText().serialize(admin), "admin title text");
    }

    private static void same(String expected, String actual, String what) {
        check(expected.equals(actual), what + ": expected <" + expected + ">, got <" + actual + ">");
    }

    private static void check(boolean condition, String what) {
        if (!condition) {
            throw new AssertionError(what);
        }
        System.out.println("ok  " + what);
    }
}
