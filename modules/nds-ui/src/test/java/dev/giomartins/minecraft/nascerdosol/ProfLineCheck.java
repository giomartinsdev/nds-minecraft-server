package dev.giomartins.minecraft.nascerdosol;

/**
 * Self-check for {@link ProfLine}. No framework, no server: {@code javac} this
 * file with {@code ProfLine.java} and run it.
 *
 * <pre>
 *   javac -d /tmp/profline ProfLine.java ProfLineCheck.java
 *   java -cp /tmp/profline dev.giomartins.minecraft.nascerdosol.ProfLineCheck
 * </pre>
 */
public final class ProfLineCheck {

    public static void main(String[] args) {
        // What the API actually sends on a click.
        expect("prof escolher mineracao", "escolher", "mineracao");
        // The old destructive line carried the confirmation word.
        expect("prof trocar lenhador confirmar", "trocar", "lenhador");
        // A leading slash is stripped by the caller, but tolerate it anyway.
        expect("/prof escolher combate", "escolher", "combate");
        expect("PROF ESCOLHER PESCA", "escolher", "PESCA");

        // Not a profession line: the dispatcher must fall through to Bukkit.
        reject("dvc start");
        reject("prof");
        reject("prof definir jogador lenhador"); // staff verbs are not menu verbs
        reject("profissao ver");
        // The subprofession left the server; a menu opened before the jar
        // updated must not send the jar a verb it no longer has.
        reject("prof sub pesca");
        reject(null);
        reject("  ");

        // A verb with no id is still a profession line: the jar answers with the
        // list of options instead of failing.
        ProfLine bare = ProfLine.parse("prof escolher");
        check(bare != null && bare.ref().isEmpty(), "bare verb keeps an empty ref");

        System.out.println("ProfLine: todos os casos passaram");
    }

    private static void expect(String line, String verb, String ref) {
        ProfLine parsed = ProfLine.parse(line);
        check(parsed != null, "should parse: " + line);
        check(verb.equals(parsed.verb()), "verb of '" + line + "' = " + parsed.verb());
        check(ref.equals(parsed.ref()), "ref of '" + line + "' = " + parsed.ref());
    }

    private static void reject(String line) {
        check(ProfLine.parse(line) == null, "should not parse: " + line);
    }

    private static void check(boolean ok, String what) {
        if (!ok) {
            throw new AssertionError(what);
        }
    }
}
