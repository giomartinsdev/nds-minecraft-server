package dev.giomartins.minecraft.nascerdosol;

import java.util.List;
import java.util.Map;

/**
 * Self-check for the aggregated shelf row overflow. No framework, no server.
 *
 * <pre>
 *   mvn -q -o test-compile
 *   mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
 *   java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
 *       dev.giomartins.minecraft.nascerdosol.ChestOverflowCheck
 * </pre>
 *
 * <p>What is at risk: a shelf row can be an aggregate of up to 192 units, but a
 * vanilla slot shows at most one max stack. On 2026-12-22 a player deposited
 * two stacks of cooked cod (128 units); opening and closing the shelf chest
 * clamped the displayed stack to 64 and saved 64 back, destroying 64 units.
 * These checks pin the split/merge contract that keeps both halves alive.
 */
public final class ChestOverflowCheck {

    public static void main(String[] args) {
        // 128 units of a 64-stack item: visible 64 + hidden 64.
        eq(64, ChestService.visibleAmount(128, 64), "128 visible");
        eq(64, ChestService.hiddenAmount(128, 64), "128 hidden");
        eq(64, ChestService.visibleAmount(64, 64), "64 visible");
        eq(0, ChestService.hiddenAmount(64, 64), "64 hidden");
        eq(64, ChestService.visibleAmount(192, 64), "192 visible");
        eq(128, ChestService.hiddenAmount(192, 64), "192 hidden");

        // Items with a smaller max stack split at their own ceiling.
        eq(16, ChestService.visibleAmount(32, 16), "pearls visible");
        eq(16, ChestService.hiddenAmount(32, 16), "pearls hidden");
        eq(1, ChestService.visibleAmount(1, 1), "tool visible");
        eq(0, ChestService.hiddenAmount(1, 1), "tool hidden");

        Dto.NativeSlot cod = slot(0, "COOKED_COD", "Cooked Cod", "CODE", 64);
        Dto.NativeSlot codHidden = slot(0, "COOKED_COD", "Cooked Cod", "CODE", 64);
        Dto.NativeSlot dirt = slot(0, "DIRT", "Dirt", "DIRT", 1);

        // Opening and closing without moving anything is a no-op: the snapshot
        // rebuilds the original 128, never the clamped 64.
        List<Dto.NativeSlot> roundTrip = ChestService.combineSlots(
                List.of(cod), Map.of(0, codHidden));
        eq(1, roundTrip.size(), "roundtrip row count");
        eq(128, roundTrip.get(0).qty(), "roundtrip keeps 128");

        // Taking the visible stack leaves the hidden half on the bench.
        List<Dto.NativeSlot> tookVisible = ChestService.combineSlots(
                List.of(), Map.of(0, codHidden));
        eq(1, tookVisible.size(), "took visible row count");
        eq(64, tookVisible.get(0).qty(), "took visible leaves 64");
        eq(0, tookVisible.get(0).slot(), "leftover stays at slot 0");

        // Taking half of the visible stack leaves hidden + half = 96.
        Dto.NativeSlot half = slot(0, "COOKED_COD", "Cooked Cod", "CODE", 32);
        List<Dto.NativeSlot> tookHalf = ChestService.combineSlots(
                List.of(half), Map.of(0, codHidden));
        eq(96, tookHalf.get(0).qty(), "took half leaves 96");

        // Swapping in a different item cannot erase the hidden half: it moves
        // to a free slot and both rows survive.
        List<Dto.NativeSlot> collision = ChestService.combineSlots(
                List.of(dirt), Map.of(0, codHidden));
        eq(2, collision.size(), "collision keeps both rows");
        int codQty = collision.stream().filter(s -> s.material().equals("COOKED_COD"))
                .mapToInt(Dto.NativeSlot::qty).sum();
        int dirtQty = collision.stream().filter(s -> s.material().equals("DIRT"))
                .mapToInt(Dto.NativeSlot::qty).sum();
        eq(64, codQty, "collision keeps hidden cod");
        eq(1, dirtQty, "collision keeps dirt");

        System.out.println("ChestOverflowCheck ok");
    }

    private static Dto.NativeSlot slot(int slot, String material, String name, String data, int qty) {
        return new Dto.NativeSlot(slot, material, name, data, qty);
    }

    private static void eq(Object want, Object got, String what) {
        if (want == null ? got != null : !want.equals(got)) {
            fail(what + ": expected <" + want + ">, got <" + got + ">");
        }
    }

    private static void fail(String message) {
        throw new AssertionError("ChestOverflowCheck: " + message);
    }
}
