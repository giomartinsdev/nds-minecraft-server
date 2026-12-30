package dev.giomartins.minecraft.nascerdosol;

/**
 * Self-check for the neutral, single-line {@code /nds ai}. No framework, no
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
 * sources, and the plugin broadcasts it to every online player together with
 * the player's question. A regression here could reintroduce a persona/dialogue,
 * hide the question (confusing broadcast), drop the answer when the model
 * forgets a label, or push a wall of text into chat.
 */
public final class CraudeBroadcastCheck {

    private static final String PREFIX = "&b&lAssistente &8» &f";
    private static final String ASK = "O que é fotossíntese?";
    private static final String ASK_HTML = "&e&l@Gio &7perguntou: &f" + ASK + " &8— &f";

    public static void main(String[] args) {
        // 1. The normal path: prefix, player + question, then the answer.
        String answer = Craude.publicAnswer("Gio", ASK, "Fotossíntese repara o item sob luz do sol.");
        eq(PREFIX + ASK_HTML + "Fotossíntese repara o item sob luz do sol.", answer, "question and answer");

        // 2. A label from an older/misbehaving model is removed, not broadcast.
        eq(PREFIX + ASK_HTML + "Resposta.", Craude.publicAnswer("Gio", ASK, "Craude: Resposta."), "craude label");
        eq(PREFIX + ASK_HTML + "Resposta.", Craude.publicAnswer("Gio", ASK, "assistente: Resposta."), "assistant label");

        // 3. No persona or second voice may appear in the public line.
        String publicLine = Craude.publicAnswer("Gio", ASK, "Resposta verificada.");
        if (publicLine.toLowerCase().contains("el gato")) {
            fail("the public line must not carry a persona");
        }
        if (publicLine.contains("Craude:") || publicLine.contains("Assistente:")) {
            fail("the public line must not carry a dialogue label");
        }

        // 4. Chat is a single line: line breaks collapse to spaces everywhere.
        String multiline = Craude.publicAnswer("Gio", "Linha um\nLinha dois", "Linha três\r\nLinha quatro");
        if (multiline.contains("\n") || multiline.contains("\r")) {
            fail("the public line must be a single line");
        }
        eq(PREFIX + "&e&l@Gio &7perguntou: &fLinha um Linha dois &8— &fLinha três Linha quatro", multiline, "collapsed lines");

        // 5. An empty answer renders no line at all.
        if (!Craude.publicAnswer("Gio", ASK, "   ").isBlank()) {
            fail("a blank answer must render no public line");
        }
        if (!Craude.publicAnswer("Gio", ASK, null).isBlank()) {
            fail("a null answer must render no public line");
        }

        // 6. The cap: exactly at the cap fits whole, past it truncates and is
        //    bounded. A wall of text must not push the chat off the screen.
        if (Craude.publicAnswer("Gio", ASK, "y".repeat(300)).contains("…")) {
            fail("an answer exactly at the cap must fit without ellipsis");
        }
        String capped = Craude.publicAnswer("Gio", ASK, "x".repeat(1000));
        if (!capped.endsWith("…")) {
            fail("an over-cap answer must end with the ellipsis marker");
        }
        if (capped.length() > PREFIX.length() + ASK_HTML.length() + 301) {
            fail("a long answer must be capped, not passed through");
        }
        String longAsk = Craude.publicAnswer("Gio", "q".repeat(1000), "ok");
        if (longAsk.length() > PREFIX.length() + "&e&l@Gio &7perguntou: &f".length() + 181 + " &8— &fok".length()) {
            fail("a long question must be capped in the public line");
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
