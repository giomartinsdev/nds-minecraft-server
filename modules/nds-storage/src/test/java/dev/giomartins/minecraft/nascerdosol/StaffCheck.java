package dev.giomartins.minecraft.nascerdosol;

/**
 * Self-check for the staff door's container names. No framework, no server.
 *
 * <pre>
 *   javac -d /tmp/staff -cp "$(cat /tmp/cp.txt)" \
 *       ChestService.java Dto.java ApiClient.java IconCache.java \
 *       Renderer.java ItemCodec.java MenuSession.java StaffCheck.java
 *   java -cp "/tmp/staff:$(cat /tmp/cp.txt)" dev.giomartins.minecraft.nascerdosol.StaffCheck
 * </pre>
 *
 * <p>What is at risk: {@code /ndsa destravar} picks the journal file from the
 * word the admin types. If {@code kindOf("prateleira")} answered STORAGE, the
 * command would delete the WRONG journal — the player's chest — and leave the
 * shelf stuck. That is a data-loss mistake, so it earns a check.
 */
public final class StaffCheck {

    public static void main(String[] args) {
        // No word means the chest: the common case, and the one an admin types
        // least ("destravar Fulano" without a container).
        same("", ContainerKind.STORAGE);
        same("bau", ContainerKind.STORAGE);
        same("baú", ContainerKind.STORAGE);
        same("storage", ContainerKind.STORAGE);

        same("prateleira", ContainerKind.SHELF);
        same("shelf", ContainerKind.SHELF);

        // Case and stray spaces come from chat, not from a parser.
        same("  PRATELEIRA ", ContainerKind.SHELF);

        // Anything else is refused instead of silently defaulting to the chest.
        for (String wrong : new String[] {"bau2", "prateleiras", "shelfs", "loja"}) {
            if (ContainerKind.kindOf(wrong) != null) {
                fail("kindOf(\"" + wrong + "\") should be null, got "
                        + ContainerKind.kindOf(wrong));
            }
        }

        // The two journals must never share a file, or destravar one kills both.
        if (ContainerKind.STORAGE.journalSuffix.equals(ContainerKind.SHELF.journalSuffix)) {
            fail("storage and shelf share a journal suffix: destravar would delete both");
        }

        System.out.println("StaffCheck ok");
    }

    private static void same(String word, ContainerKind expected) {
        ContainerKind got = ContainerKind.kindOf(word);
        if (got != expected) {
            fail("kindOf(\"" + word + "\") = " + got + ", expected " + expected);
        }
    }

    private static void fail(String message) {
        throw new AssertionError(message);
    }
}
