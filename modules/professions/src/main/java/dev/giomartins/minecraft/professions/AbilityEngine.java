package dev.giomartins.minecraft.professions;

import java.util.ArrayList;
import java.util.Collections;
import java.util.EnumSet;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ThreadLocalRandom;
import org.bukkit.Bukkit;
import org.bukkit.GameMode;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Sound;
import org.bukkit.World;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeInstance;
import org.bukkit.attribute.AttributeModifier;
import org.bukkit.block.Block;
import org.bukkit.block.BlockFace;
import org.bukkit.block.data.Ageable;
import org.bukkit.block.data.BlockData;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.entity.AbstractArrow;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Item;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Monster;
import org.bukkit.entity.Player;
import org.bukkit.entity.Sheep;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.block.BlockBreakEvent;
import org.bukkit.event.enchantment.EnchantItemEvent;
import org.bukkit.event.entity.EntityDamageByEntityEvent;
import org.bukkit.event.entity.EntityDeathEvent;
import org.bukkit.event.inventory.BrewEvent;
import org.bukkit.event.inventory.CraftItemEvent;
import org.bukkit.event.inventory.FurnaceExtractEvent;
import org.bukkit.event.player.PlayerFishEvent;
import org.bukkit.event.player.PlayerItemHeldEvent;
import org.bukkit.event.player.PlayerJoinEvent;
import org.bukkit.event.player.PlayerQuitEvent;
import org.bukkit.event.player.PlayerShearEntityEvent;
import org.bukkit.inventory.BrewerInventory;
import org.bukkit.inventory.EquipmentSlotGroup;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.Damageable;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.inventory.meta.PotionMeta;
import org.bukkit.inventory.meta.components.FoodComponent;
import org.bukkit.potion.PotionEffect;

/**
 * The abilities: what a level actually DOES in the world.
 *
 * <p>## Why one class
 *
 * <p>Every ability has the same shape — "the player did a thing, ask which
 * ability unlocks and bend the outcome" — and splitting 30 of those into 30
 * listeners would duplicate the level lookup 30 times. The lookup is the only
 * thing that must be right; the bend is one or two lines each.
 *
 * <p>## Why the effects are gated on the LEVEL and not on a stored flag
 *
 * <p>{@link Catalog.Profession#unlocked(int)} derives it. A stored flag would
 * be a second truth, and the admin's {@code definir} sets the level without
 * touching flags — the first {@code definir} would hand a level 25 player no
 * abilities at all.
 *
 * <p>## Why the tree and the vein carry a guard set
 *
 * <p>Breaking the whole tree fires {@link BlockBreakEvent} for every log, and
 * each of those would start its own tree chop: one swing becomes the forest.
 * The guard is a set of locations this engine itself broke, cleared when the
 * outermost event returns.
 */
final class AbilityEngine implements Listener {

    /* The probabilities are the catalog's descriptions, not round numbers. */
    private static final double WOOD_SPEED = 0.15;
    private static final double ORE_SPEED = 0.15;
    private static final double TREE_FELL_CHANCE = 0.50;
    private static final double VEIN_MINE_CHANCE = 0.50;
    private static final double CROP_EXTRA_CHANCE = 0.15;
    private static final double AUTO_REPLANT_CHANCE = 0.50;
    private static final double FISH_RARE_CHANCE = 0.25;
    private static final double ANIMAL_EXTRA_CHANCE = 0.15;
    private static final double ANIMAL_DOUBLE_CHANCE = 0.25;
    private static final double FLOWER_EXTRA_CHANCE = 0.15;
    private static final double SHEAR_EXTRA_CHANCE = 0.15;
    private static final double SHEAR_DOUBLE_CHANCE = 0.25;
    private static final double MELEE_DAMAGE_BONUS = 0.25;
    private static final double RANGED_DAMAGE_BONUS = 0.25;
    private static final double LOOT_CHANCE = 0.25;
    private static final double SAVE_CHANCE = 0.25;
    /**
     * The gear bonus is GUARANTEED, not a roll.
     *
     * <p>The level-25 node promises "+20% de durabilidade e dano". At 30% it was
     * invisible: four out of five swords came out plain, and a player who spent
     * twelve diamonds had no way to tell whether the ability was even active.
     * A card that names a bonus should deliver it on every craft — the material
     * saving (25%) stays a roll because that one is a gift, not the promise.
     */
    private static final double BONUS_CHANCE = 1.0;
    private static final double FOOD_EXTRA_CHANCE = 0.25;
    private static final double FOOD_BETTER_CHANCE = 0.25;
    private static final double BREW_SAVE_CHANCE = 0.25;
    private static final double BREW_STRONGER_CHANCE = 0.40;
    private static final double ENCHANT_SAVE_CHANCE = 0.25;
    private static final double ENCHANT_PLUS_CHANCE = 0.25;
    private static final double BONUS_DURABILITY = 0.20;
    private static final double BONUS_STAT = 0.20;

    /** How many blocks a tree chop or a vein mine may take. */
    private static final int TREE_CAP = 200;
    private static final int VEIN_CAP = 64;

    /** The pickup magnet's radius; ~50% above the vanilla pickup box. */
    private static final double PICKUP_RADIUS = 2.5;

    /** Blocks this engine broke itself, per thread, for the current burst. */
    private static final ThreadLocal<Set<Location>> GUARD =
            ThreadLocal.withInitial(HashSet::new);

    /** The unlocked effects per player, recomputed only when level or trade changes. */
    private record Cached(String profession, int level, Set<Ability.Effect> effects) {
    }

    private static final Set<Ability.Effect> NO_EFFECTS = Collections.emptySet();

    /** Tree/vein attempts are capped; a forest spam-click must not eat the tick. */
    private static final long BURST_COOLDOWN_MS = 750;

    private final NdsProfessionsPlugin plugin;
    private final Professions professions;
    /** Main-thread only. Cleared on quit. */
    private final Map<UUID, Cached> effectCache = new HashMap<>();
    private final Map<UUID, Long> burstAt = new HashMap<>();

    AbilityEngine(NdsProfessionsPlugin plugin, Professions professions) {
        this.plugin = plugin;
        this.professions = professions;
        // The Florista's magnet is a radius, not an event: vanilla has no
        // "pickup range" attribute, so a light pull on nearby items is the only
        // honest way to make the number felt.
        Bukkit.getScheduler().runTaskTimer(plugin, this::pullItems, 40L, 10L);
    }

    /* ------------------------------------------------------------ plumbing */

    /**
     * The effects unlocked for this player right now.
     *
     * <p>The old version rebuilt an {@link EnumSet} on EVERY event, including
     * the twice-per-second magnet sweep over every online player. A block break
     * asks four or five times. The cache is keyed by the observed (trade, level)
     * pair, so the admin's {@code definir} invalidates it without a callback;
     * entries die on quit.
     */
    private Set<Ability.Effect> effects(Player player) {
        UUID id = player.getUniqueId();
        Catalog.Profession profession = professions.mainOf(id);
        int level = professions.mainLevel(id);
        String professionId = profession == null ? null : profession.id();
        Cached cached = effectCache.get(id);
        if (cached != null && cached.level == level
                && Objects.equals(cached.profession, professionId)) {
            return cached.effects;
        }
        if (profession == null) {
            effectCache.put(id, new Cached(null, level, NO_EFFECTS));
            return NO_EFFECTS;
        }
        Set<Ability.Effect> out = EnumSet.noneOf(Ability.Effect.class);
        for (Ability ability : profession.unlocked(level)) {
            out.add(ability.effect());
        }
        Set<Ability.Effect> frozen = out.isEmpty()
                ? NO_EFFECTS : Collections.unmodifiableSet(out);
        effectCache.put(id, new Cached(professionId, level, frozen));
        return frozen;
    }

    private boolean has(Player player, Ability.Effect effect) {
        return effects(player).contains(effect);
    }

    private static boolean chance(double probability) {
        return ThreadLocalRandom.current().nextDouble() < probability;
    }

    private static boolean pickaxe(Material type) {
        return type.name().endsWith("_PICKAXE");
    }

    private static boolean axe(Material type) {
        return type.name().endsWith("_AXE");
    }

    private static boolean hoe(Material type) {
        return type.name().endsWith("_HOE");
    }

    /* ---------------------------------------------------- speed attributes */

    /**
     * The Lenhador's and Minerador's "+15% mais rápido" are ATTRIBUTES: the break
     * speed is computed by the client and the server from the held item, and a
     * modifier on the player is the only place a plugin can change it. The
     * modifier is swapped when the held item changes, so an axe only speeds the
     * lumberjack up while the axe is in hand.
     */
    @EventHandler(priority = EventPriority.MONITOR)
    public void onJoin(PlayerJoinEvent event) {
        applyToolSpeed(event.getPlayer());
    }

    /** Drops the per-player caches; the next login starts clean. */
    @EventHandler(priority = EventPriority.MONITOR)
    public void onQuit(PlayerQuitEvent event) {
        UUID id = event.getPlayer().getUniqueId();
        effectCache.remove(id);
        burstAt.remove(id);
    }

    @EventHandler(priority = EventPriority.MONITOR)
    public void onHeld(PlayerItemHeldEvent event) {
        // The new item is on the hotbar; the inventory is already updated when
        // this event fires.
        applyToolSpeed(event.getPlayer());
    }

    /** Re-derives every attribute-based effect for an online player. */
    void refresh(Player player) {
        applyToolSpeed(player);
    }

    private void applyToolSpeed(Player player) {
        AttributeInstance speed = player.getAttribute(Attribute.BLOCK_BREAK_SPEED);
        if (speed == null) {
            return;
        }
        NamespacedKey wood = new NamespacedKey(plugin, "prof_wood_speed");
        NamespacedKey ore = new NamespacedKey(plugin, "prof_ore_speed");
        for (AttributeModifier modifier : List.copyOf(speed.getModifiers())) {
            if (wood.equals(modifier.getKey()) || ore.equals(modifier.getKey())) {
                speed.removeModifier(modifier);
            }
        }

        Set<Ability.Effect> effects = effects(player);
        Material held = player.getInventory().getItemInMainHand().getType();
        if (effects.contains(Ability.Effect.WOOD_SPEED) && axe(held)) {
            speed.addModifier(new AttributeModifier(wood, WOOD_SPEED,
                    AttributeModifier.Operation.ADD_SCALAR,
                    EquipmentSlotGroup.MAINHAND));
        }
        if (effects.contains(Ability.Effect.ORE_SPEED) && pickaxe(held)) {
            speed.addModifier(new AttributeModifier(ore, ORE_SPEED,
                    AttributeModifier.Operation.ADD_SCALAR,
                    EquipmentSlotGroup.MAINHAND));
        }
    }

    /* ------------------------------------------------------ blocks: harvest */

    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onBlockBreak(BlockBreakEvent event) {
        Set<Location> guard = GUARD.get();
        if (!guard.isEmpty()) {
            // A block this engine broke in the same burst: never start another
            // tree chop or vein mine from it.
            return;
        }
        guard.add(event.getBlock().getLocation());
        try {
            harvest(event);
        } finally {
            guard.clear();
        }
    }

    private void harvest(BlockBreakEvent event) {
        Player player = event.getPlayer();
        Block block = event.getBlock();
        Location at = block.getLocation();
        Material type = block.getType();
        Set<Ability.Effect> effects = effects(player);
        if (effects.isEmpty()) {
            return;
        }
        ItemStack tool = player.getInventory().getItemInMainHand();
        Material held = tool.getType();

        // --- Agricultor
        if (Activities.isCrop(type) && Activities.isMature(block)) {
            if (effects.contains(Ability.Effect.CROP_EXTRA)
                    && chance(CROP_EXTRA_CHANCE)) {
                Material produce = Activities.produceOf(type);
                drop(player, at, produce, 1);
            }
            if (effects.contains(Ability.Effect.AUTO_REPLANT)
                    && chance(AUTO_REPLANT_CHANCE)) {
                replant(block, type);
            }
        }

        // --- Florista
        if (Activities.isFlower(type)
                && effects.contains(Ability.Effect.FLOWER_EXTRA)
                && chance(FLOWER_EXTRA_CHANCE)) {
            drop(player, at, type, 1);
        }

        // --- Lenhador
        if (Activities.isLog(type) && axe(held) && player.isSneaking()
                && effects.contains(Ability.Effect.TREE_FELL)
                && burstReady(player)
                && chance(TREE_FELL_CHANCE)) {
            fellTree(player, block, tool);
            return;
        }

        // --- Minerador
        if (pickaxe(held) && player.isSneaking()
                && effects.contains(Ability.Effect.VEIN_MINE)
                && Activities.miningActivity(type) != null
                && type.name().endsWith("_ORE")
                && burstReady(player)
                && chance(VEIN_MINE_CHANCE)) {
            veinMine(player, block, tool);
        }
    }

    /**
     * One area burst per {@link #BURST_COOLDOWN_MS}.
     *
     * <p>Without this a level 25 lumberjack spam-clicking a forest starts a
     * 200-block chop per swing; at two thousand players that is the difference
     * between a feature and a tick spike. The cooldown is per PLAYER, so two
     * players in the same forest never cancel each other.
     */
    private boolean burstReady(Player player) {
        long now = System.currentTimeMillis();
        Long last = burstAt.get(player.getUniqueId());
        if (last != null && now - last < BURST_COOLDOWN_MS) {
            return false;
        }
        burstAt.put(player.getUniqueId(), now);
        return true;
    }

    /** The crop goes back at age 0, one tick after it was broken. */
    private void replant(Block block, Material type) {
        BlockData data = block.getBlockData().clone();
        if (!(data instanceof Ageable age)) {
            return;
        }
        age.setAge(0);
        Bukkit.getScheduler().runTask(plugin, () -> {
            if (!block.getType().isAir()) {
                return;
            }
            block.setBlockData(data, false);
        });
    }

    /**
     * Fells a tree: connected logs of the SAME species.
     *
     * <p>{@code breakNaturally} and not an event: this is the same harvest the
     * player started, split over the trunk. The guard set keeps the resulting
     * {@link BlockBreakEvent} from starting another chop.
     */
    private void fellTree(Player player, Block base, ItemStack tool) {
        String family = Activities.woodFamily(base.getType());
        List<Block> trunk = new ArrayList<>();
        Set<Location> seen = new HashSet<>();
        trunk.add(base);
        seen.add(base.getLocation());
        for (int i = 0; i < trunk.size() && trunk.size() < TREE_CAP; i++) {
            Block current = trunk.get(i);
            for (BlockFace face : new BlockFace[]{BlockFace.UP, BlockFace.DOWN,
                    BlockFace.NORTH, BlockFace.SOUTH, BlockFace.EAST, BlockFace.WEST}) {
                Block next = current.getRelative(face);
                // `trunk.contains(next)` was O(n) per neighbour: a 200-log tree
                // did ~20 000 comparisons per swing. The hash set makes it O(1).
                if (!seen.add(next.getLocation()) || !Activities.isLog(next.getType())
                        || !family.equals(Activities.woodFamily(next.getType()))) {
                    continue;
                }
                trunk.add(next);
                if (trunk.size() >= TREE_CAP) {
                    break;
                }
            }
        }
        for (Block block : trunk) {
            if (block.equals(base)) {
                continue;
            }
            GUARD.get().add(block.getLocation());
            block.breakNaturally(tool);
        }
        player.playSound(base.getLocation(), Sound.BLOCK_WOOD_BREAK, 1f, 0.8f);
    }

    /**
     * Breaks the connected ore family around the block the player hit.
     *
     * <p>The family ignores the deepslate prefix, so an iron vein in the
     * deepslate layer is the same vein as its stone twin. Stone between the ore
     * is not part of the family and is left alone: a vein mine is not a 3×3.
     */
    private void veinMine(Player player, Block base, ItemStack tool) {
        String family = Activities.oreFamily(base.getType());
        List<Block> vein = new ArrayList<>();
        Set<Location> seen = new HashSet<>();
        vein.add(base);
        seen.add(base.getLocation());
        for (int i = 0; i < vein.size() && vein.size() < VEIN_CAP; i++) {
            Block current = vein.get(i);
            for (BlockFace face : new BlockFace[]{BlockFace.UP, BlockFace.DOWN,
                    BlockFace.NORTH, BlockFace.SOUTH, BlockFace.EAST, BlockFace.WEST}) {
                Block next = current.getRelative(face);
                if (!seen.add(next.getLocation())) {
                    continue;
                }
                Material type = next.getType();
                if (!type.name().endsWith("_ORE")
                        || !family.equals(Activities.oreFamily(type))
                        || AREA_DENY.contains(type)) {
                    continue;
                }
                vein.add(next);
                if (vein.size() >= VEIN_CAP) {
                    break;
                }
            }
        }
        for (Block block : vein) {
            if (block.equals(base)) {
                continue;
            }
            GUARD.get().add(block.getLocation());
            block.breakNaturally(tool);
        }
        player.playSound(base.getLocation(), Sound.BLOCK_STONE_BREAK, 1f, 0.7f);
    }

    /** Things an area ability must never multiply. */
    private static final Set<Material> AREA_DENY = EnumSet.of(
            Material.OBSIDIAN,
            Material.CRYING_OBSIDIAN,
            Material.ANCIENT_DEBRIS,
            Material.SPAWNER,
            Material.BUDDING_AMETHYST,
            Material.REINFORCED_DEEPSLATE,
            Material.END_PORTAL_FRAME,
            Material.BEDROCK);

    /* ------------------------------------------------------------- combat */

    @EventHandler(priority = EventPriority.HIGH, ignoreCancelled = true)
    public void onDamageBy(EntityDamageByEntityEvent event) {
        if (!(event.getEntity() instanceof Monster)) {
            return;
        }
        if (event.getDamager() instanceof Player attacker) {
            if (has(attacker, Ability.Effect.MELEE_HOSTILE_DAMAGE)) {
                event.setDamage(event.getDamage() * (1.0 + MELEE_DAMAGE_BONUS));
            }
            return;
        }
        if (event.getDamager() instanceof AbstractArrow shot
                && shot.getShooter() instanceof Player shooter
                && has(shooter, Ability.Effect.RANGED_HOSTILE_DAMAGE)) {
            event.setDamage(event.getDamage() * (1.0 + RANGED_DAMAGE_BONUS));
        }
    }

    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onMobDeath(EntityDeathEvent event) {
        LivingEntity victim = event.getEntity();
        Player killer = victim.getKiller();
        if (killer == null) {
            return;
        }
        Set<Ability.Effect> effects = effects(killer);

        if (victim instanceof Monster) {
            boolean ranged = rangedKill(victim);
            Ability.Effect loot = ranged
                    ? Ability.Effect.RANGED_HOSTILE_LOOT
                    : Ability.Effect.MELEE_HOSTILE_LOOT;
            if (effects.contains(loot) && chance(LOOT_CHANCE)) {
                addExtraDrops(event, 1);
            }
            return;
        }

        // Açougueiro: the animal's resources, not the hostile's.
        if (effects.contains(Ability.Effect.ANIMAL_DOUBLE)
                && chance(ANIMAL_DOUBLE_CHANCE)) {
            event.getDrops().forEach(stack -> stack.setAmount(stack.getAmount() * 2));
        } else if (effects.contains(Ability.Effect.ANIMAL_EXTRA)
                && chance(ANIMAL_EXTRA_CHANCE)) {
            addExtraDrops(event, 1);
        }
    }

    private static boolean rangedKill(LivingEntity victim) {
        org.bukkit.event.entity.EntityDamageEvent last = victim.getLastDamageCause();
        return last instanceof EntityDamageByEntityEvent byEntity
                && byEntity.getDamager() instanceof AbstractArrow;
    }

    /** Adds {@code amount} of every existing drop, without touching the list. */
    private static void addExtraDrops(EntityDeathEvent event, int amount) {
        List<ItemStack> extra = new ArrayList<>();
        for (ItemStack stack : event.getDrops()) {
            if (stack == null || stack.getType().isAir()) {
                continue;
            }
            extra.add(new ItemStack(stack.getType(), amount));
        }
        event.getDrops().addAll(extra);
    }

    /* ------------------------------------------------------------- fishing */

    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onFish(PlayerFishEvent event) {
        Player player = event.getPlayer();
        Set<Ability.Effect> effects = effects(player);

        // The wait is shortened when the hook is cast, not when the fish bites.
        if (event.getState() == PlayerFishEvent.State.FISHING
                && effects.contains(Ability.Effect.FISH_SPEED)
                && event.getHook() != null) {
            org.bukkit.entity.FishHook hook = event.getHook();
            hook.setWaitTime(Math.max(20, (int) (hook.getMinWaitTime() * 0.75)),
                    Math.max(20, (int) (hook.getMaxWaitTime() * 0.75)));
            return;
        }

        if (event.getState() != PlayerFishEvent.State.CAUGHT_FISH) {
            return;
        }
        if (effects.contains(Ability.Effect.FISH_RARE) && chance(FISH_RARE_CHANCE)) {
            drop(player, player.getLocation(), treasure(), 1);
        }
    }

    private static Material treasure() {
        List<Material> pool = List.of(Material.HEART_OF_THE_SEA, Material.NAUTILUS_SHELL,
                Material.NAME_TAG, Material.SADDLE, Material.DIAMOND,
                Material.ENCHANTED_BOOK);
        return pool.get(ThreadLocalRandom.current().nextInt(pool.size()));
    }

    /* ------------------------------------------------------------ shearing */

    @EventHandler(priority = EventPriority.HIGH, ignoreCancelled = true)
    public void onShear(PlayerShearEntityEvent event) {
        if (!(event.getEntity() instanceof Sheep sheep)) {
            return;
        }
        Player player = event.getPlayer();
        Set<Ability.Effect> effects = effects(player);
        if (!effects.contains(Ability.Effect.SHEAR_EXTRA)
                && !effects.contains(Ability.Effect.SHEAR_DOUBLE)) {
            return;
        }
        Material wool = woolOf(sheep);
        List<ItemStack> drops = new ArrayList<>(event.getDrops());
        if (drops.isEmpty()) {
            drops.add(new ItemStack(wool, 1));
        }
        List<ItemStack> out = new ArrayList<>();
        for (ItemStack drop : drops) {
            out.add(drop.clone());
        }
        if (effects.contains(Ability.Effect.SHEAR_DOUBLE)
                && chance(SHEAR_DOUBLE_CHANCE)) {
            for (ItemStack drop : drops) {
                out.add(drop.clone());
            }
        }
        if (effects.contains(Ability.Effect.SHEAR_EXTRA)
                && chance(SHEAR_EXTRA_CHANCE)) {
            // The extra wool is the SHEEP's colour, not always white: a black
            // sheep that dropped white wool was a visible bug.
            out.add(new ItemStack(wool, 1));
        }
        event.setDrops(out);
    }

    private static Material woolOf(Sheep sheep) {
        try {
            return Material.valueOf(sheep.getColor().name() + "_WOOL");
        } catch (IllegalArgumentException e) {
            return Material.WHITE_WOOL;
        }
    }

    /* ------------------------------------------------------------- alchemy */

    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onBrew(BrewEvent event) {
        Player brewer = nearby(event.getBlock().getLocation(), 4);
        if (brewer == null) {
            return;
        }
        Set<Ability.Effect> effects = effects(brewer);
        boolean save = effects.contains(Ability.Effect.BREW_SAVE);
        boolean stronger = effects.contains(Ability.Effect.BREW_STRONGER);
        if (!save && !stronger) {
            return;
        }
        BrewerInventory contents = event.getContents();
        ItemStack ingredient = contents.getIngredient();
        ItemStack ingredientCopy = ingredient == null || ingredient.getType().isAir()
                ? null : ingredient.clone();

        // The brew is applied by the server AFTER the event, so everything this
        // ability adds waits one tick — otherwise the results overwrite it.
        Bukkit.getScheduler().runTask(plugin, () -> {
            if (save && ingredientCopy != null && chance(BREW_SAVE_CHANCE)) {
                ItemStack now = contents.getIngredient();
                if (now == null || now.getType().isAir()) {
                    ItemStack one = ingredientCopy.clone();
                    one.setAmount(1);
                    contents.setIngredient(one);
                } else if (now.isSimilar(ingredientCopy)
                        && now.getAmount() < now.getMaxStackSize()) {
                    now.setAmount(now.getAmount() + 1);
                }
            }
            if (stronger && chance(BREW_STRONGER_CHANCE)) {
                strengthen(contents);
            }
        });
    }

    /** +1 amplifier and +25% duration on every potion in the stand. */
    private static void strengthen(BrewerInventory contents) {
        for (int slot = 0; slot < 3; slot++) {
            ItemStack stack = contents.getItem(slot);
            if (stack == null || !(stack.getItemMeta() instanceof PotionMeta meta)) {
                continue;
            }
            for (PotionEffect effect : meta.getCustomEffects()) {
                int amplifier = Math.min(10, effect.getAmplifier() + 1);
                int duration = (int) Math.round(effect.getDuration() * 1.25);
                meta.addCustomEffect(new PotionEffect(effect.getType(), duration,
                        amplifier, effect.isAmbient(), effect.hasParticles(),
                        effect.hasIcon()), true);
            }
            stack.setItemMeta(meta);
        }
    }

    /* --------------------------------------------------------------- food */

    /**
     * The furnace's extra portion. The XP listener pays for the extraction; this
     * pays the ability, and only when the item is food — a smelted ore is the
     * miner's business, not the cook's.
     */
    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onFurnaceExtract(FurnaceExtractEvent event) {
        if (!Activities.isFood(event.getItemType())) {
            return;
        }
        Player player = event.getPlayer();
        if (has(player, Ability.Effect.FOOD_EXTRA) && chance(FOOD_EXTRA_CHANCE)) {
            give(player, new ItemStack(event.getItemType(), 1));
        }
    }

    /* -------------------------------------------------------------- crafting */

    /**
     * The three gear crafts share a shape: 25% chance to refund the materials
     * and 30% chance to improve the result. The category is the RESULT, not the
     * recipe book, so a modded recipe that produces a pickaxe still pays the
     * Ferramenteiro.
     */
    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onCraft(CraftItemEvent event) {
        if (!(event.getWhoClicked() instanceof Player player)) {
            return;
        }
        ItemStack result = event.getRecipe().getResult();
        if (result == null || result.getType().isAir()) {
            return;
        }
        Material type = result.getType();
        Set<Ability.Effect> effects = effects(player);
        if (effects.isEmpty()) {
            return;
        }

        Ability.Effect save = null;
        Ability.Effect bonus = null;
        if (Activities.isArmor(type)) {
            save = Ability.Effect.ARMOR_SAVE;
            bonus = Ability.Effect.ARMOR_BONUS;
        } else if (Activities.isWeapon(type)) {
            save = Ability.Effect.WEAPON_SAVE;
            bonus = Ability.Effect.WEAPON_BONUS;
        } else if (Activities.isTool(type)) {
            save = Ability.Effect.TOOL_SAVE;
            bonus = Ability.Effect.TOOL_BONUS;
        }

        if (save != null && effects.contains(save) && chance(SAVE_CHANCE)) {
            refundMatrix(player, event);
        }
        if (bonus != null && effects.contains(bonus) && chance(BONUS_CHANCE)) {
            improveCraft(event, type, bonus);
        }

        if (Activities.isFood(type)) {
            if (effects.contains(Ability.Effect.FOOD_BETTER)
                    && chance(FOOD_BETTER_CHANCE)) {
                betterFood(event);
            }
            if (effects.contains(Ability.Effect.FOOD_EXTRA)
                    && chance(FOOD_EXTRA_CHANCE)) {
                drop(player, player.getLocation(), type, 1);
            }
        }
    }

    /**
     * Gives one unit of each ingredient back one tick later.
     *
     * <p>The delay is intentional: touching the matrix inside the event makes
     * vanilla lose the stack it was about to decrement. One unit per craft is
     * the honest refund; a shift-click of ten crafts refunds one unit per
     * event, not ten, which is the conservative direction.
     */
    private void refundMatrix(Player player, CraftItemEvent event) {
        if (player.getGameMode() == GameMode.CREATIVE) {
            return;
        }
        Set<Material> ingredients = EnumSet.noneOf(Material.class);
        for (ItemStack stack : event.getInventory().getMatrix()) {
            if (stack != null && !stack.getType().isAir()) {
                ingredients.add(stack.getType());
            }
        }
        if (ingredients.isEmpty()) {
            return;
        }
        Bukkit.getScheduler().runTask(plugin, () -> {
            for (Material material : ingredients) {
                give(player, new ItemStack(material, 1));
            }
        });
    }

    /**
     * The bonus craft: +20% durability on every gear piece, plus the category's
     * stat (+20% armour, +20% damage, or Efficiency I on a tool).
     */
    private void improveCraft(CraftItemEvent event, Material type, Ability.Effect bonus) {
        ItemStack current = event.getCurrentItem();
        ItemStack stack = current == null || current.getType().isAir()
                ? event.getRecipe().getResult().clone() : current.clone();
        ItemMeta meta = stack.getItemMeta();
        if (meta == null) {
            return;
        }
        if (meta instanceof Damageable damageable && damageable.hasMaxDamage()) {
            damageable.setMaxDamage((int) Math.round(
                    damageable.getMaxDamage() * (1.0 + BONUS_DURABILITY)));
        }
        if (bonus == Ability.Effect.ARMOR_BONUS) {
            boostAttribute(meta, Attribute.ARMOR, EquipmentSlotGroup.ARMOR);
        } else if (bonus == Ability.Effect.WEAPON_BONUS) {
            boostAttribute(meta, Attribute.ATTACK_DAMAGE, EquipmentSlotGroup.MAINHAND);
        } else if (bonus == Ability.Effect.TOOL_BONUS) {
            int level = Math.min(Enchantment.EFFICIENCY.getMaxLevel(),
                    meta.getEnchantLevel(Enchantment.EFFICIENCY) + 1);
            meta.addEnchant(Enchantment.EFFICIENCY, level, true);
        }
        stack.setItemMeta(meta);
        event.setCurrentItem(stack);
    }

    /**
     * Adds 20% of the item's own base value as a flat modifier. The base is the
     * sum of the modifiers the item already carries, which is where modern
     * Minecraft stores a chestplate's armour points.
     */
    private void boostAttribute(ItemMeta meta, Attribute attribute,
            EquipmentSlotGroup fallbackSlot) {
        double base = 0;
        EquipmentSlotGroup slot = fallbackSlot;
        for (AttributeModifier modifier : meta.getAttributeModifiers(attribute)) {
            base += modifier.getAmount();
            if (modifier.getSlotGroup() != null) {
                slot = modifier.getSlotGroup();
            }
        }
        if (base <= 0) {
            return;
        }
        NamespacedKey key = new NamespacedKey(plugin, "prof_bonus_"
                + attribute.getKey().getKey() + "_" + System.nanoTime());
        meta.addAttributeModifier(attribute, new AttributeModifier(key,
                base * BONUS_STAT, AttributeModifier.Operation.ADD_NUMBER, slot));
    }

    /** More hunger and saturation, without changing what the food is. */
    private void betterFood(CraftItemEvent event) {
        ItemStack current = event.getCurrentItem();
        if (current == null || current.getType().isAir()) {
            return;
        }
        ItemStack stack = current.clone();
        ItemMeta meta = stack.getItemMeta();
        if (meta == null || !meta.hasFood()) {
            return;
        }
        FoodComponent food = meta.getFood();
        food.setNutrition(Math.max(1, (int) Math.round(food.getNutrition() * 1.5)));
        food.setSaturation(Math.max(0f, food.getSaturation() * 1.5f));
        meta.setFood(food);
        stack.setItemMeta(meta);
        event.setCurrentItem(stack);
    }

    /* ---------------------------------------------------------- enchanting */

    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onEnchant(EnchantItemEvent event) {
        Player player = event.getEnchanter();
        Set<Ability.Effect> effects = effects(player);
        if (effects.isEmpty()) {
            return;
        }
        if (effects.contains(Ability.Effect.ENCHANT_SAVE)
                && chance(ENCHANT_SAVE_CHANCE)) {
            int refund = Math.max(1, event.getExpLevelCost() / 2);
            Bukkit.getScheduler().runTask(plugin,
                    () -> player.giveExpLevels(refund));
            give(player, new ItemStack(Material.LAPIS_LAZULI, 1));
        }
        if (effects.contains(Ability.Effect.ENCHANT_PLUS)
                && chance(ENCHANT_PLUS_CHANCE)) {
            try {
                event.getEnchantsToAdd().replaceAll((enchantment, level) ->
                        Math.min(enchantment.getMaxLevel(), level + 1));
            } catch (UnsupportedOperationException ignored) {
                // A server that hands an immutable map: the level stays as it
                // was. Better than throwing inside the enchant event.
            }
        }
    }

    /* ------------------------------------------------------------- magnet */

    /**
     * The Florista's 50% pickup range. Vanilla has no attribute for the pickup
     * box, so nearby item entities are gently pulled toward the player. The pull
     * is a velocity, not a teleport: the item still has to reach the player, and
     * the normal pickup rules still decide who may take it.
     */
    private void pullItems() {
        for (Player player : Bukkit.getOnlinePlayers()) {
            if (!has(player, Ability.Effect.PICKUP_RANGE)) {
                continue;
            }
            for (Entity entity : player.getNearbyEntities(
                    PICKUP_RADIUS, PICKUP_RADIUS, PICKUP_RADIUS)) {
                if (!(entity instanceof Item item)) {
                    continue;
                }
                // An item a player dropped/owns is not the florista's to pull.
                UUID owner = item.getOwner();
                if (owner != null && !owner.equals(player.getUniqueId())) {
                    continue;
                }
                Location target = player.getLocation();
                Location from = item.getLocation();
                if (from.distanceSquared(target) < 0.5) {
                    continue;
                }
                org.bukkit.util.Vector pull = target.toVector()
                        .subtract(from.toVector());
                if (pull.lengthSquared() == 0) {
                    continue;
                }
                item.setVelocity(pull.normalize().multiply(0.35));
            }
        }
    }

    /* ------------------------------------------------------------ helpers */

    private static Player nearby(Location at, double radius) {
        World world = at.getWorld();
        if (world == null) {
            return null;
        }
        Player best = null;
        double bestDistance = radius * radius;
        for (Player candidate : world.getPlayers()) {
            double distance = candidate.getLocation().distanceSquared(at);
            if (distance <= bestDistance) {
                best = candidate;
                bestDistance = distance;
            }
        }
        return best;
    }

    private static void drop(Player player, Location at, Material material, int amount) {
        if (material == null || material.isAir()) {
            return;
        }
        player.getWorld().dropItemNaturally(at, new ItemStack(material, amount));
    }

    /** Puts an item in the player's inventory, or on the floor when it is full. */
    private static void give(Player player, ItemStack stack) {
        if (stack == null || stack.getType().isAir()) {
            return;
        }
        Map<Integer, ItemStack> leftover = player.getInventory().addItem(stack);
        for (ItemStack rest : leftover.values()) {
            player.getWorld().dropItemNaturally(player.getLocation(), rest);
        }
    }

    /** One line per unlocked node, for the admin's report. */
    List<String> trailReport(Player player) {
        Catalog.Profession profession = professions.mainOf(player.getUniqueId());
        if (profession == null) {
            return List.of("§7Sem profissão.");
        }
        int level = professions.mainLevel(player.getUniqueId());
        List<String> out = new ArrayList<>();
        out.add("§f" + profession.name() + " §8nível §f" + level);
        for (Ability ability : profession.trail()) {
            String mark = ability.level() <= level ? "§a✔" : "§8✖";
            out.add(mark + " §7" + ability.level() + " §f" + ability.name()
                    + " §8— §7" + ability.description());
        }
        return out;
    }
}
