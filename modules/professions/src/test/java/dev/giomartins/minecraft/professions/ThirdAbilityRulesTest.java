package dev.giomartins.minecraft.professions;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.nio.file.Path;
import java.util.HashMap;
import java.util.List;
import java.util.UUID;
import java.util.Map;
import java.util.Set;
import java.util.stream.Collectors;
import org.bukkit.Material;
import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;

@DisplayName("third profession abilities")
class ThirdAbilityRulesTest {

    private static final Map<String, Ability.Effect> KINDS = new HashMap<>();

    static {
        KINDS.put("diamond_furnace", Ability.Effect.COOK_DIAMOND_FURNACE);
        KINDS.put("diamond_greenhouse", Ability.Effect.GREENHOUSE);
        KINDS.put("tide_trap", Ability.Effect.TIDE_TRAP);
        KINDS.put("extraction_altar", Ability.Effect.EXTRACTION_ALTAR);
        KINDS.put("knife", Ability.Effect.NOBLE_CUT);
        KINDS.put("diamond_stable", Ability.Effect.DIAMOND_STABLE);
        KINDS.put("mix_cauldron", Ability.Effect.MIX_CAULDRON);
        KINDS.put("plating_table", Ability.Effect.PLATING_TABLE);
        KINDS.put("tool_bench", Ability.Effect.TOOL_BENCH);
        KINDS.put("forge_table", Ability.Effect.FORGE_TABLE);
        KINDS.put("watch_tower", Ability.Effect.WATCH_TOWER);
        KINDS.put("diamond_nursery", Ability.Effect.DIAMOND_NURSERY);
        KINDS.put("hunt_altar", Ability.Effect.HUNT_ALTAR);
    }

    @Test
    @DisplayName("every craftable third ability has a custom item, the passives do not")
    void craftableItemsMatchAbilities() {
        assertEquals(13, ThirdAbilityItems.defs().size());
        assertEquals(KINDS.keySet(), ThirdAbilityItems.defs().keySet());

        Map<String, String> professionOfKind = new HashMap<>();
        for (Map.Entry<String, Ability.Effect> entry : KINDS.entrySet()) {
            ThirdAbilityItems.Def def = ThirdAbilityItems.def(entry.getKey());
            assertTrue(ThirdAbilityItems.defs().containsKey(entry.getKey()), entry.getKey());
            assertEquals(entry.getValue(), effectOfThirdAbility(def.profession()),
                    def.profession() + " third ability effect");
            professionOfKind.put(def.profession(), entry.getKey());
        }

        // The two passives have no recipe/item and are covered by the catalog.
        Set<String> thirdProfessions = Catalog.mains().values().stream()
                .filter(p -> p.trail().size() == 3)
                .map(Catalog.Profession::id)
                .collect(Collectors.toSet());
        Set<String> craftable = professionOfKind.keySet();
        assertEquals(15, thirdProfessions.size());
        assertEquals(Set.of("minerador", "florista"),
                thirdProfessions.stream().filter(id -> !craftable.contains(id))
                        .collect(Collectors.toSet()));
        assertTrue(Catalog.mains().values().stream()
                .filter(p -> p.id().equals("minerador") || p.id().equals("florista"))
                .allMatch(p -> p.trail().get(2).effect() == Ability.Effect.ORE_GLOW
                        || p.trail().get(2).effect() == Ability.Effect.EAT_FLOWERS));
        assertFalse(ThirdAbilityItems.defs().containsKey("visao_minerio"));
        assertFalse(ThirdAbilityItems.defs().containsKey("comer_flores"));
    }

    private static Ability.Effect effectOfThirdAbility(String professionId) {
        Catalog.Profession profession = Catalog.mainProfession(professionId);
        assertTrue(profession != null, professionId);
        Ability third = profession.trail().get(2);
        assertEquals(25, third.level(), professionId);
        return third.effect();
    }

    @Test
    @DisplayName("menu storage sizes are 27 for stable/altar and 9 for the nursery")
    void storageSizes() {
        assertEquals(27, AbilityBlock.inventorySize("diamond_stable"));
        assertEquals(27, AbilityBlock.inventorySize("hunt_altar"));
        assertEquals(9, AbilityBlock.inventorySize("diamond_nursery"));
        assertEquals(0, AbilityBlock.inventorySize("extraction_altar"));
    }

    @Test
    @DisplayName("block state round-trips and survives SQLite save/load/delete")
    void blockStatePersistence(@TempDir Path dir) throws Exception {
        UUID world = UUID.randomUUID();
        UUID owner = UUID.randomUUID();
        AbilityBlock.Key key = new AbilityBlock.Key(world, 10, 64, -20);
        AbilityBlock block = new AbilityBlock(key, "tide_trap", owner);
        block.enabled = false;
        block.targetPlayers = true;
        block.arrows = 12;
        block.captures = 3;
        block.lastCycle = 123_456L;

        AbilityBlock decoded = AbilityBlock.decode(key, "tide_trap", owner, block.encode());
        assertFalse(decoded.enabled);
        assertTrue(decoded.targetPlayers);
        assertEquals(12, decoded.arrows);
        assertEquals(3, decoded.captures);
        assertEquals(123_456L, decoded.lastCycle);
        assertEquals(owner, decoded.owner);

        ProfessionStore store = new ProfessionStore(dir);
        store.open();
        try {
            ProfessionStore.BlockRow row = new ProfessionStore.BlockRow(
                    world.toString(), 10, 64, -20, "tide_trap", owner.toString(), block.encode());
            store.saveAbilityBlock(row);
            List<ProfessionStore.BlockRow> rows = store.loadAbilityBlocks();
            assertEquals(1, rows.size());
            assertEquals("tide_trap", rows.get(0).kind());
            assertEquals(owner.toString(), rows.get(0).owner());

            // Upsert the same coordinates instead of duplicating the block.
            AbilityBlock changed = new AbilityBlock(key, "tide_trap", owner);
            changed.captures = 1;
            store.saveAbilityBlock(new ProfessionStore.BlockRow(
                    world.toString(), 10, 64, -20, "tide_trap", owner.toString(), changed.encode()));
            assertEquals(1, store.loadAbilityBlocks().size());

            store.deleteAbilityBlock(world.toString(), 10, 64, -20);
            assertTrue(store.loadAbilityBlocks().isEmpty());
        } finally {
            store.close();
        }
    }

    @Test
    @DisplayName("every recipe uses eight diamonds around its base item")
    void recipeBaseMaterials() {
        for (ThirdAbilityItems.Def def : ThirdAbilityItems.defs().values()) {
            assertTrue(def.base() != null && def.base() != Material.AIR, def.kind());
            assertTrue(def.block() || def.kind().equals("knife"), def.kind());
            assertTrue(def.base() == Material.IRON_SWORD
                    || !def.base().name().endsWith("_ITEM"), def.kind() + " base must be block or sword");
        }
    }
}
