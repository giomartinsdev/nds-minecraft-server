package dev.giomartins.minecraft.nascerdosol;

/**
 * Self-check for the neutral, single-line {@code /craude}. No framework, no
 * server.
 *
 * <pre>
 *   mvn -q -o test-compile
 *   mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
 *   java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
 *       dev.giomartins.minecraft.nascerdosol.CraudeBroadcastCheck
 * </pre>
 *
 * <p>What is at risk: the API returns one neutral answer backed by the server
 * sources, and the plugin broadcasts it to every online player. A regression
 * here could reintroduce a persona/dialogue, drop the answer when the model
 * forgets a label, or push a wall of text into chat.
 */
public final class CraudeBroadcastCheck {

    private static final String PREFIX = "&b&lCraude &8» &f";

    public static void main(String[] args) {
        // 1. The normal path: one neutral line with the fixed prefix.
        String answer = Craude.publicAnswer("Fotossíntese repara o item sob luz do sol.");
        eq(PREFIX + "Fotossíntese repara o item sob luz do sol.", answer, "neutral line");

        // 2. A label from an older/misbehaving model is removed, not broadcast.
        eq(PREFIX + "Resposta.", Craude.publicAnswer("Craude: Resposta."), "craude label");
        eq(PREFIX + "Resposta.", Craude.publicAnswer("assistente: Resposta."), "assistant label");

        // 3. No persona or second voice may appear in the public line.
        String publicLine = Craude.publicAnswer("Resposta verificada.");
        if (publicLine.toLowerCase().contains("el gato")) {
            fail("the public line must not carry a persona");
        }
        if (publicLine.contains("Craude:") || publicLine.contains("Assistente:")) {
            fail("the public line must not carry a dialogue label");
        }

        // 4. Chat is a single line: model line breaks collapse to spaces.
        String multiline = Craude.publicAnswer("Linha um\nLinha dois\r\nLinha três");
        if (multiline.contains("\n") || multiline.contains("\r")) {
            fail("the public line must be a single line");
        }
        eq(PREFIX + "Linha um Linha dois Linha três", multiline, "collapsed lines");

        // 5. An empty answer renders no line at all.
        if (!Craude.publicAnswer("   ").isBlank()) {
            fail("a blank answer must render no public line");
        }
        if (!Craude.publicAnswer(null).isBlank()) {
            fail("a null answer must render no public line");
        }

        // 6. The cap: exactly at the cap fits whole, past it truncates and is
        //    bounded. A wall of text must not push the chat off the screen.
        if (Craude.publicAnswer("y".repeat(300)).contains("…")) {
            fail("an answer exactly at the cap must fit without ellipsis");
        }
        String capped = Craude.publicAnswer("x".repeat(1000));
        if (!capped.endsWith("…")) {
            fail("an over-cap answer must end with the ellipsis marker");
        }
        if (capped.length() > PREFIX.length() + 301) {
            fail("a long answer must be capped, not passed through");
        }

        System.out.println("CraudeBroadcastCheck ok");
    }

    private static void eq(String expected, String actual, String what) {
        if (!expected.equals(actual)) {
            fail(what + ": expected <" + expected + ">, got <" + actual + ">");
        }
    }

    private static void fail(String message) {
        throw new AssertionError("CraudeBroadcastCheck: " + message);
    }
}
