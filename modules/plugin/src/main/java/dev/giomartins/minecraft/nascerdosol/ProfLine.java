package dev.giomartins.minecraft.nascerdosol;

import java.util.Locale;

/**
 * A {@code prof <verb> <id>} line from the API, parsed.
 *
 * <p>Profession mentions travel as TEXT, not as a Bukkit command: the professions
 * jar registers no command at all (a registered command appears as
 * {@code ndsprofessions:prof} in tab-complete, which is what this code exists
 * to kill). The plugin recognizes the line and hands the verb to the jar.
 *
 * <p>This class deliberately does not know Bukkit: it is the part that can be tested
 * without a server.
 */
record ProfLine(String verb, String ref) {

    /** The verbs a player's menu click can send. Everything else is not ours. */
    private static boolean isPlayerVerb(String verb) {
        return verb.equals("escolher") || verb.equals("trocar");
    }

    /**
     * Parses the line, or returns {@code null} when it is not a profession line.
     *
     * <p>The destructive change carries a trailing {@code confirmar}
     * ({@code prof trocar X confirmar}): the menu already asked in chat, so the
     * word is read by the jar and ignored here. That is why only the first two
     * arguments after the verb are parsed.
     */
    static ProfLine parse(String line) {
        if (line == null || line.isBlank()) {
            return null;
        }
        String[] parts = line.trim().split("\\s+");
        if (parts.length < 2 || !parts[0].replaceFirst("^/", "").equalsIgnoreCase("prof")) {
            return null;
        }
        String verb = parts[1].toLowerCase(Locale.ROOT);
        if (!isPlayerVerb(verb)) {
            return null;
        }
        return new ProfLine(verb, parts.length > 2 ? parts[2] : "");
    }
}
