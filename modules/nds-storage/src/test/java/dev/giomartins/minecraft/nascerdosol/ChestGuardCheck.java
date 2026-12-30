package dev.giomartins.minecraft.nascerdosol;

/**
 * Self-check for the chest's click/drag boundary. No framework, no server.
 *
 * <pre>
 *   mvn -q -o test-compile
 *   mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
 *   java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
 *       dev.giomartins.minecraft.nascerdosol.ChestGuardCheck
 * </pre>
 *
 * <p>What is at risk: the virtual chest is 54 slots, and only the first 36 are
 * saved ({@code slotsOf}). Everything below is decoration drawn on every open —
 * a glass separator row (36..44) and the buttons row (45..53). The click and
 * drag guards used to name {@code CONTROL_ROW} (45) instead of the start of the
 * decoration, so a click on the separator handed the player the pane, and the
 * hole left behind accepted an item that was never saved: the chest closed and
 * the item was gone.
 *
 * <p>So the check pins the boundary itself: exactly where saving stops is
 * exactly where the guard must start.
 */
public final class ChestGuardCheck {

    public static void main(String[] args) {
        // The content belongs to the player: clicks there are the chest working.
        for (int slot = 0; slot < ChestService.CONTENT; slot++) {
            if (ChestService.isFurniture(slot)) {
                fail("slot " + slot + " is content but the guard treats it as decoration");
            }
        }

        // Everything from the first decoration slot to the last slot of the
        // inventory is plugin territory — separator row included. This is the
        // exact case the players found: 36..44 answered "not mine".
        for (int slot = ChestService.CONTENT; slot < ChestService.SIZE; slot++) {
            if (!ChestService.isFurniture(slot)) {
                fail("slot " + slot + " is decoration but the guard lets the click through");
            }
        }

        // The boundary is the saving boundary. If one moves without the other,
        // an item can live in a slot that is never persisted.
        if (ChestService.isFurniture(ChestService.CONTENT - 1)) {
            fail("the last saved slot must not be guarded as decoration");
        }
        if (!ChestService.isFurniture(ChestService.CONTENT)) {
            fail("the first decoration slot must be guarded");
        }

        // The two buttons are decoration, whatever else moves.
        for (int button : new int[] {ChestService.BACK_SLOT, ChestService.CLOSE_SLOT}) {
            if (!ChestService.isFurniture(button)) {
                fail("button slot " + button + " is not guarded");
            }
        }

        // The player's own inventory uses raw slots from SIZE up: a shift-click
        // there is legitimate and must reach the handler unguarded.
        for (int slot = ChestService.SIZE; slot < ChestService.SIZE + 36; slot++) {
            if (ChestService.isFurniture(slot)) {
                fail("raw slot " + slot + " belongs to the player's inventory, not the chest");
            }
        }

        // A drag can report no slot at all (empty gesture) — never decoration.
        if (ChestService.isFurniture(-1)) {
            fail("a negative raw slot is not decoration");
        }

        System.out.println("ChestGuardCheck ok");
    }

    private static void fail(String message) {
        throw new AssertionError(message);
    }
}
