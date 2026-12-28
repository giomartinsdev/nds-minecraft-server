package dev.giomartins.minecraft.ndsdimensions;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;

import org.junit.jupiter.api.Test;

/** Pure contract checks that need no Paper server. */
class DimensionCoreTest {

    @Test
    void remainingSecondsRoundsUpToFullSeconds() {
        ActiveSession session = new ActiveSession("id", "Player", "nether", 9999, 1800,
                1_000_000L);
        assertEquals(1800, session.remainingSeconds(1_000_000L - 1_800_000L));
        assertEquals(1, session.remainingSeconds(999_999L));
        assertEquals(1, session.remainingSeconds(999_000L));
        assertEquals(0, session.remainingSeconds(1_000_000L));
        assertEquals(0, session.remainingSeconds(1_500_000L));
    }

    @Test
    void formatTimeAlwaysHasTwoDigits() {
        assertEquals("30:00", DimensionSettings.formatTime(1800));
        assertEquals("05:09", DimensionSettings.formatTime(309));
        assertEquals("00:10", DimensionSettings.formatTime(10));
        assertEquals("00:00", DimensionSettings.formatTime(0));
        assertEquals("00:00", DimensionSettings.formatTime(-5));
    }

    @Test
    void formatDurationIsPortugueseSingularPlural() {
        assertEquals("30 minutos", DimensionSettings.formatDuration(1800));
        assertEquals("1 minuto", DimensionSettings.formatDuration(60));
        assertEquals("1 minuto 30 segundos", DimensionSettings.formatDuration(90));
        assertEquals("1 segundo", DimensionSettings.formatDuration(1));
        assertEquals("0 segundos", DimensionSettings.formatDuration(0));
    }

    @Test
    void placeholdersReplaceAllOccurrences() {
        String out = DimensionSettings.replace("&6%player% foi ao %dimension% (%player%)",
                "%player%", "Ana", "%dimension%", "Nether");
        assertEquals("&6Ana foi ao Nether (Ana)", out);
    }

    @Test
    void portalsHaveNoPermissionBypass() throws Exception {
        try (java.io.InputStream in = getClass().getResourceAsStream("/plugin.yml")) {
            assertTrue(in != null, "plugin.yml precisa estar no classpath");
            String pluginYml = new String(in.readAllBytes(), java.nio.charset.StandardCharsets.UTF_8);
            assertFalse(pluginYml.contains("ndsdimensions.bypass"),
                    "portal não pode ter bypass: só ingresso ativo libera");
        }
    }

    @Test
    void apiOverlayWinsOnlyForConfiguredSpawnsAndValidRanges() {
        java.util.Map<String, Long> prices = new java.util.LinkedHashMap<>();
        prices.put("nether", 9999L);
        prices.put("end", 9999L);
        java.util.Map<String, Integer> durations = new java.util.LinkedHashMap<>();
        durations.put("nether", 1800);
        durations.put("end", 1800);
        java.util.Map<String, String> messages = new java.util.LinkedHashMap<>();
        messages.put("no_access", "local");
        java.util.Map<String, DimensionSettings.Spawn> spawns = new java.util.LinkedHashMap<>();
        spawns.put("main", new DimensionSettings.Spawn("world", 0, 64, 0, 0, 0));
        spawns.put("nether", new DimensionSettings.Spawn("world_nether", 1, 2, 3, 0, 0));
        spawns.put("end", new DimensionSettings.Spawn("", 0, 64, 0, 0, 0));
        DimensionSettings base = new DimensionSettings(
                "https://api.example", "key", 5, prices, durations, "&8Local", messages,
                spawns, new DimensionSettings.Npc("world", -2.5, 64, 343, 180, 0, "NPC"));

        DimensionSettings.ApiConfigPayload payload = new DimensionSettings.ApiConfigPayload();
        payload.prices = java.util.Map.of("nether", 2500L, "end", -1L);
        payload.durations = java.util.Map.of("nether", 900, "end", 0);
        payload.guiTitle = "&8Remoto";
        payload.messages = java.util.Map.of("no_access", "remoto");
        DimensionSettings.ApiSpawnPayload remoteEnd = new DimensionSettings.ApiSpawnPayload();
        remoteEnd.world = "the_end";
        remoteEnd.x = 10;
        remoteEnd.y = 80;
        remoteEnd.z = -4;
        DimensionSettings.ApiSpawnPayload blankMain = new DimensionSettings.ApiSpawnPayload();
        blankMain.world = "";
        payload.spawns = java.util.Map.of("end", remoteEnd, "main", blankMain);

        DimensionSettings resolved = base.withApi(payload);
        assertEquals(2500L, resolved.price("nether"));
        assertEquals(9999L, resolved.price("end"));
        assertEquals(900, resolved.durationSeconds("nether"));
        assertEquals(1800, resolved.durationSeconds("end"));
        assertEquals("&8Remoto", resolved.guiTitle());
        assertEquals("remoto", resolved.message("no_access"));
        assertEquals("world", resolved.spawn("main").world());
        assertEquals("world_nether", resolved.spawn("nether").world());
        assertEquals("the_end", resolved.spawn("end").world());
        assertEquals(80.0, resolved.spawn("end").y());
        assertFalse(resolved.spawn("end").configured() && resolved.spawn("end").world().isBlank());
        assertTrue(resolved.spawn("nether").configured());
    }

    @Test
    void safeEntrySearchFindsNetherFloorFarFromConfiguredCenter() {
        // Production Nether around 0,0: solid netherrack up to Y 93, open cave
        // from 94 to 119. The configured spawn center was Y 64.
        java.util.function.IntPredicate safe = y -> y >= 94 && y <= 119;
        assertEquals(94, SpawnService.findSafeY(64, 2, 125, safe));
    }

    @Test
    void safeEntrySearchPrefersClosestYAndFallsBackEitherWay() {
        assertEquals(70, SpawnService.findSafeY(70, 2, 253, y -> y == 70));
        assertEquals(60, SpawnService.findSafeY(64, 2, 253, y -> y == 60));
        assertEquals(80, SpawnService.findSafeY(64, 2, 253, y -> y == 80));
        assertEquals(-1, SpawnService.findSafeY(64, 2, 253, y -> false));
    }

    @Test
    void netherEntryCeilingStaysBelowBedrockRoof() {
        assertEquals(125, SpawnService.maxSafeY(org.bukkit.World.Environment.NETHER, 0, 256));
        assertEquals(253, SpawnService.maxSafeY(org.bukkit.World.Environment.THE_END, 0, 256));
    }

    @Test
    void randomNetherPointsCoverTheWholeConfiguredArea() {
        java.util.Random random = new java.util.Random(7L);
        double maxDistance = 0;
        double totalDistance = 0;
        int samples = 200;
        for (int i = 0; i < samples; i++) {
            double[] point = SpawnService.randomPointInCircle(
                    random, 10.0, -20.0, SpawnService.RANDOM_NETHER_RADIUS);
            double dx = point[0] - 10.0;
            double dz = point[1] + 20.0;
            double distance = Math.hypot(dx, dz);
            assertTrue(distance <= SpawnService.RANDOM_NETHER_RADIUS + 1e-6);
            maxDistance = Math.max(maxDistance, distance);
            totalDistance += distance;
        }
        assertTrue(maxDistance > 4000.0, "sorteio deve alcançar a borda da área");
        assertTrue(totalDistance / samples > 2500.0, "sorteio não pode concentrar no centro");
    }

    @Test
    void entryAndDeathWarningsStateThatItemsAndXpAreLost() {
        String entry = DimensionSettings.DEFAULT_MESSAGES.get("enter_warning");
        assertTrue(entry.contains("itens") && entry.contains("XP"));
        assertTrue(entry.contains("baú de morte"));
        assertTrue(DimensionSettings.DEFAULT_MESSAGES.get("gui_death_warning").contains("itens"));
        assertTrue(DimensionSettings.DEFAULT_MESSAGES.get("death").contains("perdidos"));
    }

    @Test
    void dimensionEnvironmentsAreNetherAndEndOnly() {
        assertTrue(SessionManager.isDimensionEnvironment(org.bukkit.World.Environment.NETHER));
        assertTrue(SessionManager.isDimensionEnvironment(org.bukkit.World.Environment.THE_END));
        assertFalse(SessionManager.isDimensionEnvironment(org.bukkit.World.Environment.NORMAL));
    }
}
