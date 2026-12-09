package dev.giomartins.minecraft.nascerdosol;

/**
 * Self-check for the two-audience split of {@code /craude}. No framework, no
 * server.
 *
 * <pre>
 *   mvn -q -o test-compile
 *   mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
 *   java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
 *       dev.giomartins.minecraft.nascerdosol.CraudeBroadcastCheck
 * </pre>
 *
 * <p>What is at risk: the model answers in two voices ({@code El Gato: ...} /
 * {@code Craude: ...}). The <b>El Gato</b> voice is the show and is broadcast
 * to every online player; the <b>Craude</b> voice is the paid answer and must
 * stay private to the asker. Getting this backwards either floods global chat
 * with the whole dialogue or gives away the answer the player paid 5 NDSCoins
 * for — and a broken split that leaks the Craude text into the public line is
 * the exact failure this check pins down.
 *
 * <p>The delivery itself is a one-line Bukkit call exercised on the live
 * server; here we pin the pure parts: parsing the two voices and rendering the
 * two lines.
 */
public final class CraudeBroadcastCheck {

    private static final String GATO_PREFIX = "&d&lEl Gato &8» &f";
    private static final String CRAUDE_PREFIX = "&d&lCraude &8» &f";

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

        // 4. Only El Gato: the crowd sees the joke, the asker gets nothing.
        Craude.Voices onlyGato = Craude.splitVoices("El Gato: AAA");
        eq("AAA", onlyGato.elGato(), "only el gato");
        eq("", onlyGato.craude(), "only el gato -> empty craude");

        // 5. Only Craude: nothing public, the asker gets the whole answer.
        Craude.Voices onlyCraude = Craude.splitVoices("Craude: BBB");
        eq("", onlyCraude.elGato(), "only craude -> empty el gato");
        eq("BBB", onlyCraude.craude(), "only craude");

        // 6. No label at all: fall back to the useful voice, never broadcast a
        //    stray wall of raw text to the crowd.
        Craude.Voices raw = Craude.splitVoices("texto solto");
        eq("", raw.elGato(), "raw -> empty el gato");
        eq("texto solto", raw.craude(), "raw -> craude gets the text");

        // 7. The public line carries the El Gato identity and the gato text,
        //    and NEVER the Craude answer.
        String publicLine = Craude.publicElGatoLine(both.elGato());
        if (!publicLine.startsWith(GATO_PREFIX)) {
            fail("the public line must use the 'El Gato »' prefix");
        }
        if (!publicLine.contains("AAA")) {
            fail("the public line must carry the El Gato text");
        }
        if (publicLine.contains("BBB") || publicLine.contains("Craude")) {
            fail("the public line must not leak the Craude answer");
        }

        // 8. The private line carries the Craude identity and answer, in full.
        String privateLine = Craude.privateCraudeLine(both.craude());
        if (!privateLine.startsWith(CRAUDE_PREFIX)) {
            fail("the private line must use the 'Craude »' prefix");
        }
        if (!privateLine.contains("BBB")) {
            fail("the private line must carry the Craude text");
        }

        // 9. Chat is a single line: model line breaks collapse to spaces.
        if (publicLine.contains("\n") || publicLine.contains("\r")) {
            fail("the public line must be a single line");
        }
        String multiline = Craude.publicElGatoLine("AAA\nBBB");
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
