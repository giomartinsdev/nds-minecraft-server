package dev.giomartins.minecraft.nascerdosol;

import java.util.List;

/**
 * Self-check for the journal-replay conflict rule. No framework, no server.
 *
 * <pre>
 *   mvn -q -o test-compile
 *   mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
 *   java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
 *       dev.giomartins.minecraft.nascerdosol.ChestReplayCheck
 * </pre>
 *
 * <p>What is at risk: a save can reach the API and still leave a journal behind
 * (the answer was lost). Every later open replays that journal, the API refuses
 * it with 409 because its version is already newer, and the chest stays locked
 * forever — one player needed an admin to get back in. On 409 the plugin now
 * compares the stored rows with the pending ones: equal means the save landed,
 * so the journal is safe to discard.
 *
 * <p>So the check pins the comparison itself: the same rows in any order are
 * the same chest, and any real difference (quantity, payload, an extra or a
 * missing row) must still be treated as a conflict.
 */
public final class ChestReplayCheck {

    public static void main(String[] args) {
        Dto.NativeSlot sword = slot(0, "NETHERITE_SWORD", "Sword", "AAA", 1);
        Dto.NativeSlot dirt = slot(7, "DIRT", "Dirt", "BBB", 64);

        // Same rows, different order: the API may return them any way it likes.
        same(List.of(sword, dirt), List.of(dirt, sword), "same rows in a different order");

        // The decoration row is never saved; its presence must not matter.
        same(List.of(sword), List.of(sword, slot(ChestService.CONTENT, "GRAY_STAINED_GLASS_PANE", "", "PAN", 1)),
                "a decoration slot is not content");

        // An empty chest and a null answer are the same empty chest.
        same(List.of(), List.of(), "two empty chests");
        same(null, List.of(), "a null snapshot is empty");
        differ(List.of(sword), null, "a null stored snapshot");

        // Any real difference is still a conflict and must stay locked.
        differ(List.of(sword), List.of(slot(0, "NETHERITE_SWORD", "Sword", "AAA", 2)), "quantity");
        differ(List.of(sword), List.of(slot(0, "NETHERITE_SWORD", "Sword", "CCC", 1)), "payload");
        differ(List.of(sword), List.of(), "a missing row");
        differ(List.of(sword), List.of(sword, dirt), "an extra row");
        differ(List.of(sword), List.of(slot(1, "NETHERITE_SWORD", "Sword", "AAA", 1)), "a different slot");

        System.out.println("ChestReplayCheck ok");
    }

    private static Dto.NativeSlot slot(int slot, String material, String name, String data, int qty) {
        return new Dto.NativeSlot(slot, material, name, data, qty);
    }

    private static void same(List<Dto.NativeSlot> a, List<Dto.NativeSlot> b, String what) {
        if (!ChestService.sameContent(a, b)) {
            fail(what + ": expected the snapshots to match");
        }
    }

    private static void differ(List<Dto.NativeSlot> a, List<Dto.NativeSlot> b, String what) {
        if (ChestService.sameContent(a, b)) {
            fail(what + ": expected a conflict");
        }
    }

    private static void fail(String message) {
        throw new AssertionError(message);
    }
}
