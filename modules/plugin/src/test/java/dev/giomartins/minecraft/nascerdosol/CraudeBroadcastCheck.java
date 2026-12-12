package dev.giomartins.minecraft.nascerdosol;

/**
 * Self-check for the single-voice {@code /craude}. No framework, no server.
 *
 * <pre>
 *   mvn -q -o test-compile
 *   mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
 *   java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
 *       dev.giomartins.minecraft.nascerdosol.CraudeBroadcastCheck
 * </pre>
 *
 * <p>What is at risk: the model is asked for a single {@code El Gato: ...}
 * line — the player asking while complaining to Craude — and that line is
 * broadcast to every online player. There is no second, private answer. A
 * regression here either goes back to broadcasting a whole two-voice dialogue
 * or drops the answer on the floor when the model forgets the label. This
 * check pins down both.
 */
public final class CraudeBroadcastCheck {

    private static final String GATO_PREFIX = "&d&lEl Gato &8» &f";

    public static void main(String[] args) {
        // 1. Both labels, in order: each voice keeps only its own text.
        Craude.Voices both = Craude.splitVoices("El Gato: AAA\nCraude: BBB");
        eq("AAA", both.elGato(), "el gato text");
        eq("BBB", both.craude(), "craude text");

        // 2. Reversed order is still split correctly (the model is not a parser).
        Craude.Voices reversed = Craude.splitVoices("Craude: BBB\nEl Gato: AAA");
        eq("AAA", reversed.elGato(), "reversed el gato text");
        eq("BBB", reversed.craude(), "reversed craude text");

        // 3. Labels are matched case-insensitively.
        Craude.Voices shouty = Craude.splitVoices("EL GATO: AAA\nCRAUDE: BBB");
        eq("AAA", shouty.elGato(), "uppercase el gato text");
        eq("BBB", shouty.craude(), "uppercase craude text");

        // 4. The expected answer: one El Gato line, broadcast as-is.
        String onlyGato = Craude.publicAnswer("El Gato: AAA");
        if (!onlyGato.equals(GATO_PREFIX + "AAA")) {
            fail("a single El Gato line must be broadcast with the El Gato prefix");
        }

        // 5. The crowd must NEVER read the second voice when both arrive.
        String publicLine = Craude.publicAnswer("El Gato: AAA\nCraude: BBB");
        if (!publicLine.equals(GATO_PREFIX + "AAA")) {
            fail("the public line must carry only the El Gato text, got <" + publicLine + ">");
        }
        if (publicLine.contains("BBB") || publicLine.contains("Craude")) {
            fail("the public line must not leak the Craude answer");
        }

        // 6. The model answered with the wrong label: the answer still goes
        //    public under the El Gato identity, never silence.
        String wrongLabel = Craude.publicAnswer("Craude: BBB");
        if (!wrongLabel.equals(GATO_PREFIX + "BBB")) {
            fail("a Craude-only answer must still be broadcast, got <" + wrongLabel + ">");
        }

        // 7. No label at all: the whole text is the answer, never dropped.
        String raw = Craude.publicAnswer("texto solto");
        if (!raw.equals(GATO_PREFIX + "texto solto")) {
            fail("an unlabeled answer must be broadcast, got <" + raw + ">");
        }

        // 8. An empty answer renders no line at all.
        if (!Craude.publicAnswer("   ").isBlank()) {
            fail("a blank answer must render no public line");
        }

        // 9. Chat is a single line: model line breaks collapse to spaces.
        if (publicLine.contains("\n") || publicLine.contains("\r")) {
            fail("the public line must be a single line");
        }
        String multiline = Craude.publicAnswer("El Gato: AAA\nBBB");
        if (multiline.contains("\n")) {
            fail("line breaks in the public text must collapse to spaces");
        }

        // 10. The cap: exactly at the cap fits whole, past it truncates and is
        //     bounded. A wall of text must not push the chat off the screen.
        if (Craude.publicElGatoLine("y".repeat(300)).contains("…")) {
            fail("an answer exactly at the cap must fit without ellipsis");
        }
        String capped = Craude.publicElGatoLine("x".repeat(1000));
        if (!capped.endsWith("…")) {
            fail("an over-cap answer must end with the ellipsis marker");
        }
        if (capped.length() > GATO_PREFIX.length() + 301) {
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
