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

        // The chest shows 128 as TWO visible stacks of 64, never one 64.
        eq(List.of(64, 64), ChestService.displayStacks(128, 64), "128 display stacks");
        eq(List.of(64, 64, 64), ChestService.displayStacks(192, 64), "192 display stacks");
        eq(List.of(64), ChestService.displayStacks(64, 64), "64 display stacks");
        eq(List.of(16, 16), ChestService.displayStacks(32, 16), "pearls display stacks");
        eq(List.of(1), ChestService.displayStacks(1, 1), "tool display stacks");

        // Round-trip of a split row: two visible stacks of 64 save as ONE
        // 128-unit row at the original slot (not two 64 listings).
        ChestService.DisplayGroup split = new ChestService.DisplayGroup(
                0, "COOKED_COD", "Cooked Cod", "CODE", List.of(0, 1));
        List<Dto.NativeSlot> splitVisible = List.of(
                slot(0, "COOKED_COD", "Cooked Cod", "CODE", 64),
                slot(1, "COOKED_COD", "Cooked Cod", "CODE", 64));
        List<Dto.NativeSlot> splitRound = ChestService.combineDisplay(
                splitVisible, Map.of(), List.of(split));
        eq(1, splitRound.size(), "split roundtrip row count");
        eq(0, splitRound.get(0).slot(), "split roundtrip slot");
        eq(128, splitRound.get(0).qty(), "split roundtrip keeps 128");

        // Taking one visible pack out leaves the other 64 on the shelf.
        List<Dto.NativeSlot> tookPack = ChestService.combineDisplay(
                List.of(slot(0, "COOKED_COD", "Cooked Cod", "CODE", 64)),
                Map.of(), List.of(split));
        eq(1, tookPack.size(), "took pack row count");
        eq(64, tookPack.get(0).qty(), "took pack leaves 64");
        eq(0, tookPack.get(0).slot(), "took pack keeps slot 0");

        // Dropping dirt into the overflow display slot keeps both rows.
        List<Dto.NativeSlot> mixed = ChestService.combineDisplay(
                List.of(slot(0, "COOKED_COD", "Cooked Cod", "CODE", 64),
                        slot(1, "DIRT", "Dirt", "DIRT", 1)),
                Map.of(), List.of(split));
        eq(2, mixed.size(), "mixed keeps both rows");
        eq(64, mixed.stream().filter(s -> s.material().equals("COOKED_COD"))
                .mapToInt(Dto.NativeSlot::qty).sum(), "mixed keeps cod");
        eq(1, mixed.stream().filter(s -> s.material().equals("DIRT"))
                .mapToInt(Dto.NativeSlot::qty).sum(), "mixed keeps dirt");

        // Replacing the original slot moves the grouped row instead of losing it.
        List<Dto.NativeSlot> moved = ChestService.combineDisplay(
                List.of(slot(0, "DIRT", "Dirt", "DIRT", 1),
                        slot(1, "COOKED_COD", "Cooked Cod", "CODE", 64)),
                Map.of(), List.of(split));
        eq(2, moved.size(), "moved keeps both rows");
        eq(64, moved.stream().filter(s -> s.material().equals("COOKED_COD"))
                .mapToInt(Dto.NativeSlot::qty).sum(), "moved keeps cod");
        eq(1, moved.stream().filter(s -> s.material().equals("DIRT"))
                .mapToInt(Dto.NativeSlot::qty).sum(), "moved keeps dirt");

        // No free slot for the third 64 of a 192 row: two visible stacks plus
        // 64 hidden behind slot 0 still round-trip to 192.
        ChestService.DisplayGroup partial = new ChestService.DisplayGroup(
                0, "COOKED_COD", "Cooked Cod", "CODE", List.of(0, 1));
        List<Dto.NativeSlot> partialRound = ChestService.combineDisplay(
                splitVisible, Map.of(0, codHidden), List.of(partial));
        eq(1, partialRound.size(), "partial roundtrip row count");
        eq(192, partialRound.get(0).qty(), "partial roundtrip keeps 192");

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
