package dev.giomartins.minecraft.nascerdosol;

import java.util.UUID;

/**
 * Self-check for the "one open at a time" guard on a native container. No
 * framework, no server.
 *
 * <pre>
 *   mvn -q -o test-compile
 *   mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
 *   java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
 *       dev.giomartins.minecraft.nascerdosol.ChestOpenGuardCheck
 * </pre>
 *
 * <p>What is at risk: every {@link ChestService#open} fetches the container from
 * the API and builds a {@link ChestService.Holder} carrying THAT version. Two
 * opens racing (a Bedrock double-tap on the menu button, the menu and the
 * backpack at once) build TWO holders at the same version. The first one to
 * close saves and advances the version; the second one then saves with the old
 * version and is refused with 409 — the journal is written, the chest locks and
 * the player needs an admin. That is exactly what happened to Noub_047 on
 * 2026-12-09: v130 -> v131 at 16:26:55, then a v130 save at 16:27:05 refused.
 *
 * <p>So the check pins both halves of the guard: the one that makes a second
 * open a no-op while the first is in flight, and the one that refuses a second
 * open while the first WINDOW is still open — the same race with the implicit
 * close-save of the first inventory in between (Babel_t, 2026-12-11). Both are
 * scoped per CONTAINER: a stuck chest must never block the selling bench, nor
 * another player's chest.
 */
public final class ChestOpenGuardCheck {

    public static void main(String[] args) {
        UUID noub = UUID.fromString("00000000-0000-0000-0009-01f290d81a27");
        UUID bia = UUID.fromString("22222222-2222-2222-2222-222222222222");

        // The container that is STILL OPEN blocks its own reopen. This is the
        // case Babel_t hit on 2026-12-11: the chest via the menu and the same
        // chest via the backpack, both holders at v150, the second save refused.
        if (!ChestService.blocksSecondOpen(ChestService.Kind.STORAGE, ChestService.Kind.STORAGE)) {
            fail("an open chest must block a second chest");
        }
        if (!ChestService.blocksSecondOpen(ChestService.Kind.SHELF, ChestService.Kind.SHELF)) {
            fail("an open bench must block a second bench");
        }
        if (ChestService.blocksSecondOpen(ChestService.Kind.STORAGE, ChestService.Kind.SHELF)) {
            fail("an open chest must not block the selling bench");
        }
        if (ChestService.blocksSecondOpen(null, ChestService.Kind.STORAGE)) {
            fail("nothing open must allow the chest");
        }

        ChestService.Opens opens = new ChestService.Opens();

        // The first open wins; the second, while the fetch is in flight, is a
        // no-op — that is what stops the twin holders.
        if (!opens.begin(noub, ChestService.Kind.STORAGE)) {
            fail("the first open must be accepted");
        }
        if (opens.begin(noub, ChestService.Kind.STORAGE)) {
            fail("a second open of the same container must be refused while in flight");
        }

        // Once the fetch finishes (success or failure) the guard is released and
        // the player can open again.
        opens.end(noub, ChestService.Kind.STORAGE);
        if (!opens.begin(noub, ChestService.Kind.STORAGE)) {
            fail("after the fetch finishes the container must be openable again");
        }

        // Scope: the chest and the bench are different containers of the same
        // player; one in flight must never block the other.
        if (!opens.begin(noub, ChestService.Kind.SHELF)) {
            fail("a stuck chest fetch must not block the selling bench");
        }
        opens.end(noub, ChestService.Kind.STORAGE);
        opens.end(noub, ChestService.Kind.SHELF);

        // Scope: another player is never affected.
        if (!opens.begin(noub, ChestService.Kind.STORAGE)) {
            fail("fresh container must be openable");
        }
        if (!opens.begin(bia, ChestService.Kind.STORAGE)) {
            fail("one player's open must not block another player's");
        }
        opens.end(noub, ChestService.Kind.STORAGE);
        opens.end(bia, ChestService.Kind.STORAGE);

        // Idempotent release: ending twice (a failure path plus a completion)
        // must never leave the guard stuck in a half state.
        opens.end(noub, ChestService.Kind.STORAGE);
        opens.end(noub, ChestService.Kind.STORAGE);
        if (!opens.begin(noub, ChestService.Kind.STORAGE)) {
            fail("a double release must not block the next open");
        }
        System.out.println("ChestOpenGuardCheck ok");
    }

    private static void fail(String message) {
        throw new AssertionError(message);
    }
}
