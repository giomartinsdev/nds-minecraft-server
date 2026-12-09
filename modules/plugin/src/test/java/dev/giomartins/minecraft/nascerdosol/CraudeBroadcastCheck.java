package dev.giomartins.minecraft.nascerdosol;

/**
 * Self-check for the public answer line of {@code /craude}. No framework, no
 * server.
 *
 * <pre>
 *   mvn -q -o test-compile
 *   mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
 *   java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
 *       dev.giomartins.minecraft.nascerdosol.CraudeBroadcastCheck
 * </pre>
 *
 * <p>What is at risk: {@code /craude} used to reply ONLY to the player who
 * asked. The answer is now broadcast to every online player, and it goes through
 * the server audience (Adventure), not the {@code say} command — the panel
 * console rejects {@code §}, so a command-built line would be dropped.
 *
 * <p>The delivery itself is a one-line Bukkit call and is exercised on the live
 * server; this check pins the part that is pure and easy to break: the line
 * everyone reads. It must carry the same prefix, collapse the model's line
 * breaks (Minecraft chat has no multi-line answer), and cap the length so a wall
 * of text cannot push the rest of the chat off the screen.
 */
public final class CraudeBroadcastCheck {

    private static final String PREFIX = "&d&lCraude &8» &f";

    public static void main(String[] args) {
        // The prefix is the visible identity of the line, for asker and crowd.
        String line = Craude.answerLine("El Gato: oi\nCraude: ola");
        if (!line.startsWith(PREFIX)) {
            fail("the public line must keep the 'Craude »' prefix");
        }

        // The model may answer in two lines; chat is a single line, so the
        // line breaks become spaces instead of being cut (which would swallow
        // the second voice entirely).
        if (line.contains("\n") || line.contains("\r")) {
            fail("the answer must be a single line");
        }
        if (!line.contains("El Gato: oi Craude: ola")) {
            fail("line breaks must collapse to a space, keeping both voices");
        }

        // A short answer is shown whole — no ellipsis, nothing trimmed.
        if (line.contains("…")) {
            fail("a short answer must not be truncated");
        }

        // The cap boundary: exactly the cap still fits whole.
        String atCap = "y".repeat(300);
        if (Craude.answerLine(atCap).contains("…")) {
            fail("an answer exactly at the cap must fit without ellipsis");
        }

        // Past the cap it truncates and marks it. The result must stay bounded:
        // prefix + cap + the ellipsis, never the whole wall.
        String big = "x".repeat(1000);
        String capped = Craude.answerLine(big);
        if (!capped.endsWith("…")) {
            fail("an over-cap answer must end with the ellipsis marker");
        }
        if (capped.length() > PREFIX.length() + 301) {
            fail("a long answer must be capped, not passed through");
        }

        System.out.println("CraudeBroadcastCheck ok");
    }

    private static void fail(String message) {
        throw new AssertionError("CraudeBroadcastCheck: " + message);
    }
}
