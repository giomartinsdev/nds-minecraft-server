package dev.giomartins.minecraft.nascerdosol;

import java.util.List;

/**
 * Self-check for the live notices. No framework, no server.
 *
 * <pre>
 *   mvn -q -o test-compile
 *   mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
 *   java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
 *       dev.giomartins.minecraft.nascerdosol.NotificationCheck
 * </pre>
 *
 * <p>What is at risk: the action bar is ONE line. A long detail that is not cut
 * wraps or disappears; an empty event draws a blank bar that looks like a glitch;
 * and cutting by {@code char} would split an accent in half. The formatting is
 * pure, so it is checked here without a running API.
 */
public final class NotificationCheck {

    public static void main(String[] args) {
        // 1. The title and the detail share the line, with the server marker.
        String line = NotificationFeed.line(
                new Dto.NotificationEvent("sale:1", "sale", "Venda",
                        "Bia comprou 2x por 100 NDSC", "DIAMOND"));
        contains(line, "Venda", "title is shown");
        contains(line, "Bia comprou", "detail is shown");
        contains(line, "✦", "marker is shown");

        // 2. A missing detail does not leave a dangling separator.
        String titleOnly = NotificationFeed.line(
                new Dto.NotificationEvent("notice:1", "notice", "Aviso do servidor", null, "BELL"));
        contains(titleOnly, "Aviso do servidor", "title-only event");
        noContains(titleOnly, "null", "no literal null");

        // 3. An empty event draws nothing instead of a blank bar.
        eq(null, NotificationFeed.line(null), "null event");
        eq(null, NotificationFeed.line(
                new Dto.NotificationEvent("x", "sale", "  ", "", "DIAMOND")), "empty event");

        // 4. Codes are cut in the middle of a code point, never a UTF-16 unit.
        String cut = NotificationFeed.truncate("Ação muito comprida", 5);
        eq("Ação…", cut, "truncated by code points");
        eq("curto", NotificationFeed.truncate("curto", 5), "limit is inclusive");
        eq(null, NotificationFeed.truncate(null, 5), "null text");

        // 5. Guild chat is a conversation line, not a notice: without the
        //    "✦" marker and without truncation.
        String chat = NotificationFeed.chatLine(
                new Dto.NotificationEvent("guild_chat:7", "guild_chat",
                        "[LOB] Alex", "oi time", "WRITABLE_BOOK"));
        eq("&b[LOB] Alex&7: &foi time", chat, "guild chat line");
        noContains(chat, "✦", "chat has no notice marker");
        String longChat = NotificationFeed.chatLine(
                new Dto.NotificationEvent("guild_chat:8", "guild_chat",
                        "[LOB] Bia", "uma frase bem comprida que passa do limite da action bar",
                        "WRITABLE_BOOK"));
        contains(longChat, "passa do limite da action bar", "chat is not truncated");
        eq(null, NotificationFeed.chatLine(null), "null chat event");

        // 6. The mission portrait that travels in the poll: exactly the numbers a
        //    mission measures. Without a portrait, `null` — and not a zeroed portrait,
        //    which would look like a whole life without progress.
        Dto.Stats stats = new Dto.Stats(120, 7, 3, 9, 1, 4500, "ZOMBIE", 7,
                "STONE", 3, List.of(), List.of(), List.of(), 2, 4);
        Dto.NotificationMission mission = NotificationFeed.missionOf(stats);
        eq(120, mission.playSeconds(), "mission play seconds");
        eq(7, mission.mobsKilled(), "mission mobs");
        eq(3, mission.blocksMined(), "mission blocks");
        eq(4500, mission.distanceCm(), "mission distance");
        eq(2, mission.playersKilled(), "mission player kills");
        eq(4, mission.fishCaught(), "mission fish");
        eq(null, NotificationFeed.missionOf(null), "no portrait -> no mission");

        // 7. Each notice occupies the Action Bar for 2.5s (50 ticks) before the next
        //    in the queue; the same notice is never resent after fading.
        eq(50L, NotificationFeed.NOTICE_TICKS, "notice duration is 2.5 seconds");

        System.out.println("NotificationCheck: OK");
    }

    private static void eq(Object want, Object got, String what) {
        if (want == null ? got != null : !want.equals(got)) {
            fail(what + ": expected \"" + want + "\", got \"" + got + "\"");
        }
    }

    private static void contains(String text, String needle, String what) {
        if (text == null || !text.contains(needle)) {
            fail(what + ": \"" + text + "\" does not contain \"" + needle + "\"");
        }
    }

    private static void noContains(String text, String needle, String what) {
        if (text != null && text.contains(needle)) {
            fail(what + ": \"" + text + "\" contains \"" + needle + "\"");
        }
    }

    private static void fail(String message) {
        throw new AssertionError(message);
    }
}
