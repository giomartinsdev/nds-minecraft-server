package dev.giomartins.minecraft.professions;

import org.bukkit.Material;

/**
 * One unlocked node of a profession's trail.
 *
 * <p>An ability is DERIVED, never stored: it unlocks when the profession level
 * reaches {@link #level()}, and it stays unlocked — there is nothing to claim
 * and nothing to forget. That is why {@link PlayerData} has no ability column:
 * a stored flag would be a second truth that disagrees the first time a level is
 * granted by the admin command.
 *
 * <p>{@code effect} is the key the {@link AbilityEngine} switches on. Keeping it
 * as a string and not a lambda means the catalog stays readable as a table and
 * the wire format (sent to the menu API) carries nothing executable.
 *
 * <p>Every constant here has one handler in {@link AbilityEngine}. A node either
 * has a mechanic or it has no entry in the catalog.
 */
public record Ability(
        String id,
        int level,
        String name,
        String description,
        Material icon,
        Effect effect) {

    /** The mechanic this ability drives. One engine, one handler per constant. */
    public enum Effect {
        /** +15% break speed on logs, holding an axe. */
        WOOD_SPEED,
        /** 50% chance to fell the whole tree with an axe while sneaking. */
        TREE_FELL,
        /** +15% break speed on ores, holding a pickaxe. */
        ORE_SPEED,
        /** 50% chance to break the whole vein with a pickaxe while sneaking. */
        VEIN_MINE,
        /** 15% extra produce from a mature crop. */
        CROP_EXTRA,
        /** 50% chance to replant a crop after breaking it. */
        AUTO_REPLANT,
        /** 25% shorter fishing wait. */
        FISH_SPEED,
        /** 5% chance of a treasure on a catch. */
        FISH_RARE,
        /** 15% extra meat from an animal kill. */
        ANIMAL_EXTRA,
        /** 25% chance to double the drops of an animal kill. */
        ANIMAL_DOUBLE,
        /** 30% extra flower when a flower is broken. */
        FLOWER_EXTRA,
        /** Double the pickup reach (a magnet pull). */
        PICKUP_RANGE,
        /** 25% extra wool when shearing. */
        SHEAR_EXTRA,
        /** 40% chance to double the wool when shearing. */
        SHEAR_DOUBLE,
        /** +25% melee damage against hostile creatures. */
        MELEE_HOSTILE_DAMAGE,
        /** 25% chance of extra drops from a melee hostile kill. */
        MELEE_HOSTILE_LOOT,
        /** +25% bow/crossbow damage against hostile creatures. */
        RANGED_HOSTILE_DAMAGE,
        /** 25% chance of extra drops from a ranged hostile kill. */
        RANGED_HOSTILE_LOOT,
        /** 25% chance not to consume the materials of an armor craft. */
        ARMOR_SAVE,
        /** Guaranteed armor craft with +20% durability and defense. */
        ARMOR_BONUS,
        /** 25% chance not to consume the materials of a weapon craft. */
        WEAPON_SAVE,
        /** Guaranteed weapon craft with +20% durability and damage. */
        WEAPON_BONUS,
        /** 25% chance not to consume the materials of a tool craft. */
        TOOL_SAVE,
        /** Guaranteed tool craft with +20% durability and Efficiency I. */
        TOOL_BONUS,
        /** 25% chance of one extra food unit from a craft or a furnace. */
        FOOD_EXTRA,
        /** 25% chance of food with more hunger and saturation. */
        FOOD_BETTER,
        /** 25% chance not to consume the brewing ingredient. */
        BREW_SAVE,
        /** 40% chance of a potion one level stronger and 25% longer. */
        BREW_STRONGER,
        /** 25% chance to refund part of the lapis and XP of an enchant. */
        ENCHANT_SAVE,
        /** 25% chance of one extra enchantment level. */
        ENCHANT_PLUS,
        /** Cozinheiro 25: diamond furnace smelts 4x faster. */
        COOK_DIAMOND_FURNACE,
        /** Agricultor 25: diamond greenhouse doubles crop growth nearby. */
        GREENHOUSE,
        /** Pescador 25: tide trap accumulates fish and treasure over time. */
        TIDE_TRAP,
        /** Minerador 25: ores up to 3 blocks glow through walls for the wearer. */
        ORE_GLOW,
        /** Encantador 25: extraction altar moves one enchant to a book, one level lower. */
        EXTRACTION_ALTAR,
        /** Açougueiro 25: noble cut knife cooks drops straight into inventory. */
        NOBLE_CUT,
        /** Pastor 25: diamond stable gathers animal products in cycles. */
        DIAMOND_STABLE,
        /** Alquimista 25: mixing cauldron merges two potions. */
        MIX_CAULDRON,
        /** Armeiro 25: plating table adds diamond plating to armor once. */
        PLATING_TABLE,
        /** Ferramenteiro 25: tool bench adds diamond tip to tools once. */
        TOOL_BENCH,
        /** Ferreiro 25: forge table tempers weapons once. */
        FORGE_TABLE,
        /** Flecheiro 25: watch tower shoots hostile mobs (or players if enabled). */
        WATCH_TOWER,
        /** Lenhador 25: diamond nursery plants and bonemeals saplings nearby. */
        DIAMOND_NURSERY,
        /** Florista 25: can eat normal flowers for food without effects. */
        EAT_FLOWERS,
        /** Caçador 25: hunt altar pulls hostile drops within 12 blocks. */
        HUNT_ALTAR
    }
}
