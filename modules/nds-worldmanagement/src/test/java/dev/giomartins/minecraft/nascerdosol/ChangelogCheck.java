package dev.giomartins.minecraft.nascerdosol;

import com.google.gson.Gson;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.TextComponent;
import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer;

/**
 * Self-check for the changelog board text. No server.
 *
 * <pre>
 *   mvn -q -o test-compile
 *   mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
 *   java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
 *       dev.giomartins.minecraft.nascerdosol.ChangelogCheck
 * </pre>
 *
 * <p>Pins what a silent mistake would break: the server logo glyph must keep
 * the GUI font and white colour (otherwise it draws as a missing glyph), the
 * date must come out in Brazilian time, and the body must keep all its lines.
 */
public final class ChangelogCheck {

    public static void main(String[] args) {
        Gson gson = new Gson();
        Dto.ChangelogSnapshot snapshot = gson.fromJson("""
                {"latest":{"id":7,"title":"Manutenção","body":"Linha um\\nLinha dois",
                 "author_uuid":"u-1","author_name":"PedroDkk","created_at":"2026-12-27T15:30:00Z"}}
                """, Dto.ChangelogSnapshot.class);
        check(snapshot != null && snapshot.latest() != null, "snapshot decodes latest");
        Dto.ChangelogEntry entry = snapshot.latest();
        same("Manutenção", entry.title(), "title");
        same("PedroDkk", entry.authorName(), "author");
        same("27/12/2026 às 12:30", ChangelogBoard.formatDate(entry.createdAt()), "date in BRT");

        Component board = ChangelogBoard.render(entry, true);
        String plain = PlainTextComponentSerializer.plainText().serialize(board);
        check(plain.contains("AVISOS/CHANGELOG"), "header present: " + plain);
        check(plain.contains("Manutenção"), "title present");
        check(plain.contains("27/12/2026 às 12:30"), "date present");
        check(plain.contains("Linha um\nLinha dois"), "body keeps both lines");
        check(plain.contains("por PedroDkk"), "author present");

        TextComponent logo = findLogo(board);
        check(logo != null, "logo glyph child present");
        check(Key.key("nascerdosol", "gui").equals(logo.font()), "logo keeps gui font");
        check(logo.color() != null && logo.color().value() == 0xFFFFFF,
                "logo is white, got " + logo.color());

        String empty = PlainTextComponentSerializer.plainText()
                .serialize(ChangelogBoard.render(null, true));
        check(empty.contains("Nenhum aviso no momento."), "empty state message");
        String loading = PlainTextComponentSerializer.plainText()
                .serialize(ChangelogBoard.render(null, false));
        check(loading.contains("Carregando avisos..."), "loading state message");

        System.out.println("ok: mural do changelog (logo, data BRT, linhas, vazio)");
    }

    private static TextComponent findLogo(Component component) {
        if (component instanceof TextComponent text
                && ChangelogBoardRenderGlyph.matches(text)) {
            return text;
        }
        for (Component child : component.children()) {
            TextComponent found = findLogo(child);
            if (found != null) {
                return found;
            }
        }
        return null;
    }

    /** Small helper so the check does not depend on private constants. */
    private static final class ChangelogBoardRenderGlyph {
        static boolean matches(TextComponent text) {
            return "\uE011".equals(text.content());
        }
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
