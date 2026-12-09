package dev.giomartins.minecraft.nascerdosol;

import java.util.UUID;

/**
 * Self-check for the chest lock lifecycle. No framework, no server.
 *
 * <pre>
 *   mvn -q -o test-compile
 *   mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
 *   java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
 *       dev.giomartins.minecraft.nascerdosol.ChestLockCheck
 * </pre>
 *
 * <p>What is at risk: a lock exists to keep a player out of a chest whose last
 * changes were NOT saved. Its only proof is the journal file on disk — a save
 * that lands deletes the journal. When a save fails the chest is locked and the
 * snapshot journalled; if the very next save (the quit save, for example)
 * succeeds, the journal goes away but the in-memory lock used to stay. The
 * player then reads "fale com um admin" on every open, forever, with nothing
 * left on disk for the admin to find: exactly what happened to Noub_047 on
 * 2026-12-09 (Bedrock double-close → 409 → quit save applied the snapshot).
 *
 * <p>So the check pins the three rules the lock now follows:
 *
 * <ol>
 *   <li>A held lock with a journal still blocks the open.</li>
 *   <li>A held lock WITHOUT a journal protects nothing; asking blocks() drops
 *       it and lets the open through — the admin-free recovery.</li>
 *   <li>A save that succeeds releases the lock explicitly, whether the journal
 *       was deleted by that same save or had already been deleted before.</li>
 * </ol>
 *
 * <p>It also pins the dangerous exception: when the save failed AND the disk
 * refused to journal it, there is nothing to replay, so the lock is UNBACKED and
 * must keep blocking (never auto-dropped) or the player would reopen onto stale
 * API data and lose the changes silently.
 *
 * <p>It also pins the scope: one stuck container must never lock the other
 * container of the same player, nor any container of another player.
 */
public final class ChestLockCheck {

    /** The player from the incident; the UUID is the one the journal carried. */
    private static final UUID PLAYER = UUID.fromString("00000000-0000-0000-0009-01f290d81a27");
    private static final UUID OTHER = UUID.fromString("fd082805-6263-33e8-8682-aa82a0f6d0ce");

    public static void main(String[] args) {
        ChestService.Locks locks = new ChestService.Locks();
        ChestService.Kind storage = ChestService.Kind.STORAGE;
        ChestService.Kind shelf = ChestService.Kind.SHELF;

        // 1. The lock is real while the journal is real — and asking twice does
        //    not consume it (the open is retried by the player as often as they
        //    like).
        locks.hold(PLAYER, storage);
        if (!locks.blocks(PLAYER, storage, true)) {
            fail("a lock with its journal on disk must block the open");
        }
        if (!locks.blocks(PLAYER, storage, true)) {
            fail("the second open attempt must still be blocked");
        }

        // 2. The orphan lock: journal gone, lock still held. It must not block,
        //    and it must be dropped so the next open does not even ask.
        if (locks.blocks(PLAYER, storage, false)) {
            fail("a lock without a journal protects nothing and must not block");
        }
        if (locks.held(PLAYER, storage)) {
            fail("the orphan lock must be released by the check itself");
        }

        // 2b. The UNBACKED lock: the save failed AND the disk refused to journal
        //     it. There is nothing to replay, so opening on the API's stale state
        //     would silently lose the changes. It must block even with no journal,
        //     and survive repeated open attempts, until released.
        locks.holdHard(PLAYER, storage);
        if (!locks.blocks(PLAYER, storage, false)) {
            fail("an unbacked lock must keep blocking even with no journal on disk");
        }
        if (!locks.blocks(PLAYER, storage, false)) {
            fail("an unbacked lock must not be dropped by a failed open attempt");
        }
        locks.release(PLAYER, storage);
        if (locks.blocks(PLAYER, storage, false)) {
            fail("a released unbacked lock must not block");
        }

        // 2c. A journal that lands later upgrades an unbacked lock to a droppable
        //     one (the disk recovered on the next save), then drops with it.
        locks.holdHard(PLAYER, storage);
        locks.hold(PLAYER, storage);
        if (locks.blocks(PLAYER, storage, false)) {
            fail("a journal-backed lock whose journal is gone must be droppable");
        }
        if (locks.held(PLAYER, storage)) {
            fail("upgrading to a journal-backed lock must clear the unbacked marker");
        }

        // 3. The save-success path releases the lock directly: the inventory the
        //    player closed IS what the API now holds.
        locks.hold(PLAYER, storage);
        locks.release(PLAYER, storage);
        if (locks.blocks(PLAYER, storage, true)) {
            fail("a successful save must release the lock even if a journal remains");
        }

        // Scope: the shelf of the same player is a different lock.
        locks.hold(PLAYER, storage);
        if (locks.blocks(PLAYER, shelf, true)) {
            fail("a stuck chest must not lock the shelf");
        }
        locks.hold(PLAYER, shelf);
        locks.release(PLAYER, shelf);
        if (!locks.blocks(PLAYER, storage, true)) {
            fail("releasing the shelf must not release the chest");
        }

        // Scope: another player is never affected.
        if (locks.blocks(OTHER, storage, true)) {
            fail("one player's lock must not block another player");
        }

        // A released lock stays released; nothing resurrects it but a new hold.
        locks.release(PLAYER, storage);
        if (locks.blocks(PLAYER, storage, true)) {
            fail("a released lock must not block");
        }

        System.out.println("ChestLockCheck ok");
    }

    private static void fail(String message) {
        throw new AssertionError(message);
    }
}
