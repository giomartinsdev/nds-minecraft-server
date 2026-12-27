package dev.giomartins.minecraft.chestsimprovements;

import static org.junit.jupiter.api.Assertions.assertEquals;

import org.junit.jupiter.api.Test;

final class ItemCatalogTest {
    @Test
    void pipeModesCycle() {
        assertEquals("INSERT", LockService.nextPipeMode("EXTRACT"));
        assertEquals("DISABLED", LockService.nextPipeMode("INSERT"));
        assertEquals("EXTRACT", LockService.nextPipeMode("DISABLED"));
    }

    @Test
    void tierCapacities() {
        assertEquals(45, StateStore.defaultCapacity("copper"));
        assertEquals(54, StateStore.defaultCapacity("iron"));
        assertEquals(72, StateStore.defaultCapacity("gold"));
        assertEquals(90, StateStore.defaultCapacity("diamond"));
        assertEquals(108, StateStore.defaultCapacity("netherite"));
        assertEquals(27, StateStore.defaultCapacity("desconhecido"));
    }
}
