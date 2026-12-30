package dev.giomartins.minecraft.professions;

import java.util.List;
import java.util.Set;
import org.bukkit.Material;
import org.bukkit.Tag;
import org.bukkit.World;
import org.bukkit.block.Block;
import org.bukkit.block.data.Ageable;
import org.bukkit.entity.EntityType;
import org.bukkit.inventory.ItemStack;

/**
 * Turns what happened in the world into an {@link XpTable} key.
 *
 * <p>## Why this is a separate class
 *
 * <p>The listener knows the EVENT (a block broke, a fish was caught); the table
 * knows the RATE. The mapping between them is a vocabulary of materials and
 * entity types, and it is the one place that must agree with the table's keys.
 * Keeping it out of {@link XpListener} leaves the listener readable as "what
 * happened → ask this key".
 *
 * <p>## Why a block maps to ONE key
 *
 * <p>A block is exactly one of: log, crop, flower, ore, rock. Only the player's
 * own profession has that key in its table, so the same event cannot pay two
 * trades. Combat is the exception and has {@link #dimensionActivity}, because
 * both hunters share the dimension keys.
 */
final class Activities {

    private Activities() {
    }

    /**
     * The activity one broken block belongs to, or {@code null} when it is not a
     * profession's work (dirt, glass, a player-placed decoration).
     */
    static String blockActivity(Material type) {
        if (isLog(type)) {
            return "tronco";
        }
        if (isFlower(type)) {
            return "flor";
        }
        if (isCrop(type)) {
            return "colheita";
        }
        return miningActivity(type);
    }

    /** The Minerador's five ore bands. */
    static String miningActivity(Material type) {
        return switch (type) {
            case COAL_ORE, DEEPSLATE_COAL_ORE, COPPER_ORE, DEEPSLATE_COPPER_ORE ->
                    "carvao_cobre";
            case IRON_ORE, DEEPSLATE_IRON_ORE, GOLD_ORE, DEEPSLATE_GOLD_ORE,
                    NETHER_GOLD_ORE, REDSTONE_ORE, DEEPSLATE_REDSTONE_ORE,
                    LAPIS_ORE, DEEPSLATE_LAPIS_ORE, NETHER_QUARTZ_ORE -> "ferro_ouro";
            case DIAMOND_ORE, DEEPSLATE_DIAMOND_ORE, EMERALD_ORE,
                    DEEPSLATE_EMERALD_ORE -> "diamante_esmeralda";
            case ANCIENT_DEBRIS -> "detritos";
            case STONE, DEEPSLATE, COBBLESTONE, COBBLED_DEEPSLATE, ANDESITE,
                    DIORITE, GRANITE, TUFF, CALCITE, DRIPSTONE_BLOCK, BASALT,
                    BLACKSTONE, NETHERRACK, END_STONE, SMOOTH_BASALT,
                    POLISHED_BASALT, GRAVEL -> "pedra";
            default -> null;
        };
    }

    /** A whole tree: logs, wood and their stripped variants. */
    static boolean isLog(Material type) {
        return Tag.LOGS.isTagged(type) || type.name().endsWith("_LOG")
                || type.name().endsWith("_WOOD") || type.name().endsWith("_STEM")
                || type.name().endsWith("_HYPHAE");
    }

    /** The species of a log, so a tree chop does not eat the neighbouring oak. */
    static String woodFamily(Material type) {
        String name = type.name().replace("STRIPPED_", "");
        for (String wood : List.of("OAK", "SPRUCE", "BIRCH", "JUNGLE", "ACACIA",
                "DARK_OAK", "CHERRY", "MANGROVE", "PALE_OAK", "CRIMSON", "WARPED",
                "BAMBOO", "POPLAR")) {
            if (name.startsWith(wood)) {
                return wood;
            }
        }
        return name;
    }

    /** The ore family of a block, ignoring the deepslate prefix. */
    static String oreFamily(Material type) {
        String name = type.name().replace("DEEPSLATE_", "").replace("_ORE", "");
        return name;
    }

    static boolean isFlower(Material type) {
        return Tag.FLOWERS.isTagged(type) || type == Material.PITCHER_PLANT
                || type == Material.TORCHFLOWER || type == Material.SPORE_BLOSSOM
                || type == Material.CACTUS_FLOWER;
    }

    /** Crops whose block is harvested for the Agricultor. */
    static boolean isCrop(Material type) {
        return switch (type) {
            case WHEAT, CARROTS, POTATOES, BEETROOTS, NETHER_WART, COCOA,
                    MELON, PUMPKIN, SUGAR_CANE, SWEET_BERRY_BUSH -> true;
            default -> false;
        };
    }

    /**
     * Mushrooms and the blocks of a giant one: the Florista's third band.
     *
     * <p>A small mushroom is a plant a player can place and break, so the
     * listener's placed-block guard is what keeps this from being a farm; a
     * giant mushroom block is world generation.
     */
    static boolean isMushroom(Material type) {
        return type == Material.BROWN_MUSHROOM || type == Material.RED_MUSHROOM
                || type == Material.BROWN_MUSHROOM_BLOCK
                || type == Material.RED_MUSHROOM_BLOCK
                || type == Material.MUSHROOM_STEM;
    }

    /** The two blocks that give honey: a bottle or shears, when full. */
    static boolean isHoneySource(Material type) {
        return type == Material.BEEHIVE || type == Material.BEE_NEST;
    }

    /** True when the crop is ready: an ageable at max, or a melon/pumpkin. */
    static boolean isMature(Block block) {
        Material type = block.getType();
        if (type == Material.MELON || type == Material.PUMPKIN) {
            return true;
        }
        return block.getBlockData() instanceof Ageable age
                && age.getAge() >= age.getMaximumAge();
    }

    /** What the crop gives back, for the Agricultor's extra drop. */
    static Material produceOf(Material crop) {
        return switch (crop) {
            case WHEAT -> Material.WHEAT;
            case CARROTS -> Material.CARROT;
            case POTATOES -> Material.POTATO;
            case BEETROOTS -> Material.BEETROOT;
            case NETHER_WART -> Material.NETHER_WART;
            case COCOA -> Material.COCOA_BEANS;
            case MELON -> Material.MELON_SLICE;
            case PUMPKIN -> Material.PUMPKIN;
            case SUGAR_CANE -> Material.SUGAR_CANE;
            case SWEET_BERRY_BUSH -> Material.SWEET_BERRIES;
            default -> null;
        };
    }

    /** The Açougueiro's two animal bands. */
    static String animalActivity(EntityType type) {
        return switch (type) {
            case CHICKEN, PIG -> "galinha_porco";
            case SHEEP, COW, MOOSHROOM -> "ovelha_vaca";
            default -> null;
        };
    }

    /** The combat band by the victim's dimension. */
    static String dimensionActivity(World.Environment environment) {
        return switch (environment) {
            case NETHER -> "nether";
            case THE_END -> "end";
            default -> "overworld";
        };
    }

    /** A fish, a treasure or junk — the Pescador's three rates. */
    static String fishActivity(ItemStack caught) {
        if (caught == null || caught.getType().isAir()) {
            return "peixe";
        }
        Material type = caught.getType();
        return switch (type) {
            case COD, SALMON, TROPICAL_FISH, PUFFERFISH -> "peixe";
            case LEATHER, LEATHER_BOOTS, ROTTEN_FLESH, STICK, STRING, BOWL,
                    FISHING_ROD, BONE, INK_SAC, TRIPWIRE_HOOK, LILY_PAD, BAMBOO,
                    KELP, SEAGRASS -> "lixo";
            default -> "tesouro";
        };
    }

    /** The Alquimista's ingredient bands. */
    static String brewActivity(ItemStack ingredient) {
        if (ingredient == null || ingredient.getType().isAir()) {
            return null;
        }
        return brewActivityOf(ingredient.getType());
    }

    /**
     * Every Alquimista row one finished brew pays, in table order.
     *
     * <p>## Why the potion pays on its own
     *
     * <p>The trade had only two rows, both of them the INGREDIENT, and one of
     * them (nether wart) only exists past a Nether trip — a server that never
     * opened the Nether had no way to level the Alquimista at all. The brew
     * itself is the work: three bottles, fuel and twenty seconds at the stand.
     * So the base row ({@code pocao}) pays for the batch, and the ingredient
     * band pays on top of it.
     *
     * <p>A vanilla brewing stand only starts with a valid ingredient, so a
     * completed event always deserves the base row. An unknown item (a stick
     * fed by a hopper, a modded ingredient) pays nothing: the bands are frozen
     * keys, not guesses.
     */
    static List<String> brewActivities(ItemStack ingredient) {
        if (ingredient == null || ingredient.getType().isAir()) {
            return List.of();
        }
        return brewActivities(ingredient.getType());
    }

    /** The overload a test can call without the item registry. */
    static List<String> brewActivities(Material type) {
        String band = brewActivityOf(type);
        return band == null ? List.of() : List.of("pocao", band);
    }

    /**
     * The Alquimista's band for a brewing ingredient, by TYPE.
     *
     * <p>## The swapped bands this fixes
     *
     * <p>The rows used to read the wrong way round: sugar cane — renewable by the
     * stack, the cheapest thing a farm produces — paid 50, while Nether wart, the
     * gate to every potion and the only ingredient that costs a Nether trip, paid
     * 5. The values moved to {@link XpTable} in the same direction: wart is the
     * expensive band, cane the cheap one.
     *
     * <p>Kept as a separate overload because a test can name a {@link Material}
     * without building an {@link ItemStack}.
     */
    static String brewActivityOf(Material type) {
        if (type == null) {
            return null;
        }
        return switch (type) {
            case NETHER_WART -> "fungo";
            case SUGAR -> "cana";
            // Everything else the stand accepts is an ingredient of its own:
            // glowstone, redstone, gunpowder, dragon's breath, fermented eye,
            // rabbit's foot, glistering melon, spider eye, pufferfish, magma
            // cream, blaze powder, golden carrot, turtle helmet, membrane.
            case GLOWSTONE_DUST, REDSTONE, GUNPOWDER, DRAGON_BREATH,
                    FERMENTED_SPIDER_EYE, RABBIT_FOOT, GLISTERING_MELON_SLICE,
                    SPIDER_EYE, PUFFERFISH, MAGMA_CREAM, BLAZE_POWDER,
                    GOLDEN_CARROT, TURTLE_HELMET, PHANTOM_MEMBRANE -> "ingrediente";
            default -> null;
        };
    }

    /* ------------------------------------------------------------ crafting */

    static boolean isArmor(Material type) {
        String name = type.name();
        return name.endsWith("_HELMET") || name.endsWith("_CHESTPLATE")
                || name.endsWith("_LEGGINGS") || name.endsWith("_BOOTS")
                || type == Material.WOLF_ARMOR;
    }

    /**
     * A weapon pays the Ferreiro.
     *
     * <p>## Why the axe is here and not in {@link #isTool}
     *
     * <p>The catalog card for "Arma Reforçada" shows a sword and the profession is
     * "fabricação de armas para combate" — an axe is a weapon, and classifying it
     * as a tool sent every axe to the Ferramenteiro. The trade-off is deliberate:
     * the Ferramenteiro keeps pickaxe, shovel, hoe, shears and rod, which is still
     * the whole mining/collecting kit.
     */
    static boolean isWeapon(Material type) {
        String name = type.name();
        return name.endsWith("_SWORD") || name.endsWith("_SPEAR")
                || name.endsWith("_AXE")
                || type == Material.BOW || type == Material.CROSSBOW
                || type == Material.TRIDENT || type == Material.MACE;
    }

    static boolean isTool(Material type) {
        String name = type.name();
        return name.endsWith("_PICKAXE") || name.endsWith("_SHOVEL")
                || name.endsWith("_HOE")
                || type == Material.SHEARS || type == Material.FISHING_ROD
                || type == Material.FLINT_AND_STEEL || type == Material.BRUSH;
    }

    /**
     * A craft that belongs to the Ferreiro but is NOT a weapon of the hunt.
     *
     * <p>## The hole this fills
     *
     * <p>The shield costs six planks and an ingot, the arrow costs a flint, a
     * feather and a stick. None of the three was classified, so crafting them
     * paid NOTHING in any trade — while the BOW they feed paid the Ferreiro.
     * The trade's own description is "fabricação de armas para combate", and a
     * shield is battle gear; a quiver of arrows is the ammo of a weapon the
     * trade already pays for.
     *
     * <p>## Why this is separate from {@link #isWeapon}
     *
     * <p>{@code isWeapon} answers a different question: it decides the XP of a
     * melee KILL and gates the {@code WEAPON_SAVE}/{@code WEAPON_BONUS} craft
     * abilities. The save ability refunds the whole crafting matrix. An arrow
     * costs three ingredients, so filing it as a weapon would make it an
     * infinite refund — and a shield is not something you kill with, so the
     * hunt row would never fire for it either.
     *
     * <p>So the two questions get two predicates: "pays the Ferreiro when
     * CRAFTED" (here) and "is a weapon that hunts" ({@link #isWeapon}).
     */
    static boolean craftsForFerreiro(Material type) {
        return isWeapon(type)
                || type == Material.SHIELD
                || type == Material.ARROW
                || type == Material.TIPPED_ARROW
                || type == Material.SPECTRAL_ARROW;
    }

    /** The axe is the ONE material that is a weapon and a tool at the same time. */
    static boolean isAxe(Material type) {
        return type != null && type.name().endsWith("_AXE");
    }

    /**
     * One trade a gesture pays, with the {@link XpTable} key of the row.
     *
     * <p>Most items pay exactly one trade. The axe is the deliberate exception:
     * the owner asked for it to feed BOTH the Ferreiro (it is a weapon) and the
     * Ferramenteiro (it is a tool), so the listener iterates this list instead of
     * picking a single profession.
     */
    record Award(String profession, String activityKey) {
    }

    /**
     * Every trade a CRAFT of {@code type} pays, in a stable order.
     *
     * <p>The classifier is the single place that decides this: the listener only
     * grants what the list says. An item that pays nobody returns an empty list.
     */
    static List<Award> craftAwards(Material type) {
        if (type == null) {
            return List.of();
        }
        List<Award> out = new java.util.ArrayList<>(2);
        if (isArmor(type)) {
            String tier = armorTier(type);
            if (tier != null) {
                out.add(new Award("armeiro", tier));
            }
        }
        if (craftsForFerreiro(type)) {
            String tier = craftTier(type);
            if (tier != null) {
                out.add(new Award("ferreiro", tier));
            }
        }
        // `isTool` excludes the axe on purpose (see isWeapon); the OR is what
        // gives the axe its second row without making a sword a tool.
        if (isTool(type) || isAxe(type)) {
            String tier = gearTier(type);
            if (tier != null) {
                out.add(new Award("ferramenteiro", tier));
            }
        }
        if (isFood(type)) {
            out.add(new Award("cozinheiro", "craft"));
        }
        return List.copyOf(out);
    }

    /**
     * The tier a Ferreiro craft pays.
     *
     * <p>The shield and the arrows have no material prefix ({@code SHIELD},
     * {@code ARROW}), so {@link #gearTier} cannot name their band. They pay the
     * {@code ferro} band, the same as the crossbow — the closest craft already
     * in that row.
     */
    static String craftTier(Material type) {
        if (isWeapon(type)) {
            return gearTier(type);
        }
        return craftsForFerreiro(type) ? "ferro" : null;
    }

    /** The armour band: leather/iron/gold/diamond/netherite. */
    static String armorTier(Material type) {
        if (!isArmor(type)) {
            // A NETHERITE_INGOT name starts with NETHERITE_ too: without this
            // guard the ingot would be "netherite armour" to any future caller.
            return null;
        }
        String name = type.name();
        if (name.startsWith("LEATHER_") || type == Material.WOLF_ARMOR
                || type == Material.TURTLE_HELMET) {
            // TURTLE_HELMET has no material prefix at all, so the bands below
            // could never name it and the Armeiro paid nothing for the one
            // armour piece outside the prefixes. Turtle scutes are not ore:
            // the leather band is the honest shelf.
            return "couro";
        }
        if (name.startsWith("IRON_") || name.startsWith("CHAINMAIL_")
                || name.startsWith("COPPER_")) {
            return "ferro";
        }
        if (name.startsWith("GOLDEN_")) {
            return "ouro";
        }
        if (name.startsWith("DIAMOND_")) {
            return "diamante";
        }
        if (name.startsWith("NETHERITE_")) {
            return "netherite";
        }
        return null;
    }

    /** The weapon/tool band: wood/stone count as "madeira", copper as "ferro". */
    static String gearTier(Material type) {
        if (!isWeapon(type) && !isTool(type)) {
            // NETHERITE_INGOT is not a weapon: the prefix alone would file it
            // under the netherite band and let a recipe that pays "gear" claim
            // an ingot did.
            return null;
        }
        String name = type.name();
        if (name.startsWith("WOODEN_") || name.startsWith("STONE_")
                || type == Material.BOW || type == Material.FISHING_ROD
                || type == Material.SHEARS) {
            return "madeira";
        }
        if (name.startsWith("IRON_") || name.startsWith("COPPER_")
                || type == Material.CROSSBOW || type == Material.TRIDENT
                || type == Material.FLINT_AND_STEEL || type == Material.BRUSH) {
            return "ferro";
        }
        if (name.startsWith("GOLDEN_") || type == Material.MACE) {
            return "ouro";
        }
        if (name.startsWith("DIAMOND_")) {
            return "diamante";
        }
        if (name.startsWith("NETHERITE_")) {
            return "netherite";
        }
        return null;
    }

    /**
     * How many crafts ONE {@code CraftItemEvent} actually performed.
     *
     * <p>## The hole this fills
     *
     * <p>A shift-click on the crafting result fires the event ONCE for the whole
     * batch: the grid holds a stack of ingots and the server loops the recipe
     * until the ingredients run out. The listener paid the recipe's result — one
     * item — so a batch of 40 copper shovels paid 20 XP instead of 800. The same
     * shape was already documented in {@code AbilityEngine}: "a shift-click of
     * ten crafts refunds one unit per event, not ten".
     *
     * <p>Every craft consumes one unit of each OCCUPIED grid slot (vanilla
     * crafting never consumes two from a slot), so the batch is the smallest
     * stack among those slots. The result's OWN max stack is NOT a cap: a shovel
     * stacks to 1 yet a shift-click crafts many, each into its own slot — that is
     * exactly the case this fixes.
     *
     * @param slotCounts amount in each of the grid's slots (0 = empty)
     */
    static int batchSize(int[] slotCounts) {
        int crafts = Integer.MAX_VALUE;
        for (int count : slotCounts) {
            if (count > 0) {
                crafts = Math.min(crafts, count);
            }
        }
        return crafts == Integer.MAX_VALUE ? 1 : Math.max(1, crafts);
    }

    /* ----------------------------------------------------------- smithing */

    /**
     * The trade a NETHRITE smithing upgrade pays, or {@code null} for anything
     * that is not gear.
     *
     * <p>## The hole this fills
     *
     * <p>A netherite sword is not a craft: the vanilla recipe is a
     * {@code smithing_transform} and its result is taken from a SMITHING TABLE,
     * which fires {@code SmithItemEvent} and never {@code CraftItemEvent}. The
     * plugin listened only to craft, so every netherite upgrade — the most
     * expensive gesture in a survival world — paid ZERO XP in every trade.
     *
     * <p>The category is the RESULT, exactly like the craft listener: a netherite
     * axe is a weapon, a netherite pickaxe is a tool, a netherite chestplate is
     * armour. The tier is always {@code netherite}, which is already a row of all
     * three tables.
     */
    static String smithProfession(Material result) {
        List<Award> awards = smithAwards(result);
        return awards.isEmpty() ? null : awards.get(0).profession();
    }

    /**
     * Every trade a SMITHING upgrade of {@code result} pays.
     *
     * <p>Same rule as {@link #craftAwards}: the axe is a weapon and a tool, so
     * diamond -> netherite on an axe pays the Ferreiro and the Ferramenteiro.
     */
    static List<Award> smithAwards(Material result) {
        if (result == null) {
            return List.of();
        }
        List<Award> out = new java.util.ArrayList<>(2);
        if (isArmor(result)) {
            String tier = armorTier(result);
            if (tier != null) {
                out.add(new Award("armeiro", tier));
            }
        }
        if (isWeapon(result)) {
            String tier = gearTier(result);
            if (tier != null) {
                out.add(new Award("ferreiro", tier));
            }
        }
        if (isTool(result) || isAxe(result)) {
            String tier = gearTier(result);
            if (tier != null) {
                out.add(new Award("ferramenteiro", tier));
            }
        }
        return List.copyOf(out);
    }

    /**
     * The tier a smithing result pays. Netherite is the base result of a
     * {@code smithing_transform} worth XP, and its band is {@code netherite};
     * the other tiers appear only if a datapack makes smithing produce them, and
     * reusing the gear bands keeps the two paths paying the same money.
     */
    static String smithTier(Material result) {
        List<Award> awards = smithAwards(result);
        return awards.isEmpty() ? null : awards.get(0).activityKey();
    }

    /**
     * The material rank of a gear piece, for the "did the upgrade actually raise
     * the tier" check in the smithing listener.
     *
     * <p>Wood/stone/leather are 1, copper/iron 2, gold 3, diamond 4, netherite 5.
     * Anything that is not gear is 0, which is below every real tier — so an item
     * whose tier cannot be named never counts as an improvement.
     */
    static int tierRank(Material type) {
        if (type == null) {
            return 0;
        }
        String tier = isArmor(type) ? armorTier(type) : gearTier(type);
        if (tier == null) {
            return 0;
        }
        return switch (tier) {
            case "madeira", "couro" -> 1;
            case "ferro" -> 2;
            case "ouro" -> 3;
            case "diamante" -> 4;
            case "netherite" -> 5;
            default -> 0;
        };
    }

    /** True for an item the Cozinheiro's craft band pays for. */
    static boolean isFood(Material type) {
        if (type == null || type == Material.MILK_BUCKET) {
            return false;
        }
        try {
            return type.isEdible();
        } catch (RuntimeException | LinkageError noRegistry) {
            // Plain JUnit runs without Paper's item registry: `isEdible()`
            // resolves the item type and throws. The set is only the TEST
            // fallback — on a live server `isEdible()` is the answer.
            return FOOD_WITHOUT_REGISTRY.contains(type);
        }
    }

    /** The fallback used when `Material#isEdible()` has no registry (tests). */
    private static final Set<Material> FOOD_WITHOUT_REGISTRY = Set.of(
            Material.APPLE, Material.BAKED_POTATO, Material.BEEF, Material.BEETROOT,
            Material.BEETROOT_SOUP, Material.BREAD, Material.CAKE, Material.CARROT,
            Material.CHICKEN, Material.CHORUS_FRUIT, Material.COOKED_BEEF,
            Material.COOKED_CHICKEN, Material.COOKED_COD, Material.COOKED_MUTTON,
            Material.COOKED_PORKCHOP, Material.COOKED_RABBIT, Material.COOKED_SALMON,
            Material.COOKIE, Material.DRIED_KELP, Material.GOLDEN_APPLE,
            Material.GOLDEN_CARROT, Material.HONEY_BOTTLE, Material.MELON_SLICE,
            Material.MUSHROOM_STEW, Material.MUTTON, Material.POISONOUS_POTATO,
            Material.PORKCHOP, Material.POTATO, Material.PUFFERFISH,
            Material.PUMPKIN_PIE, Material.RABBIT, Material.RABBIT_STEW,
            Material.ROTTEN_FLESH, Material.SALMON, Material.SPIDER_EYE,
            Material.SUSPICIOUS_STEW, Material.SWEET_BERRIES, Material.GLOW_BERRIES,
            Material.TROPICAL_FISH, Material.ENCHANTED_GOLDEN_APPLE);

    /** The flower families the Florista can duplicate. */
    static final Set<Material> FLOWER_DROPS = Set.of(
            Material.DANDELION, Material.POPPY, Material.BLUE_ORCHID,
            Material.ALLIUM, Material.AZURE_BLUET, Material.RED_TULIP,
            Material.ORANGE_TULIP, Material.WHITE_TULIP, Material.PINK_TULIP,
            Material.OXEYE_DAISY, Material.CORNFLOWER, Material.LILY_OF_THE_VALLEY,
            Material.WITHER_ROSE, Material.SUNFLOWER, Material.LILAC,
            Material.ROSE_BUSH, Material.PEONY, Material.TORCHFLOWER,
            Material.PITCHER_PLANT);
}
