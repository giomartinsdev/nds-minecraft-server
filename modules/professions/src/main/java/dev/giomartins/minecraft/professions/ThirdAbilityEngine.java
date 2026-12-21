package dev.giomartins.minecraft.professions;

import java.util.ArrayList;
import java.util.EnumSet;
import java.util.HashMap;
import java.util.HashSet;
import java.util.Iterator;
import java.util.Locale;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ThreadLocalRandom;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.NamedTextColor;
import org.bukkit.Bukkit;
import org.bukkit.GameMode;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Sound;
import org.bukkit.Tag;
import org.bukkit.World;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeInstance;
import org.bukkit.attribute.AttributeModifier;
import org.bukkit.block.Block;
import org.bukkit.block.BlockFace;
import org.bukkit.block.BlockState;
import org.bukkit.block.Furnace;
import org.bukkit.block.data.Ageable;
import org.bukkit.block.data.type.Beehive;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.entity.AbstractArrow;
import org.bukkit.entity.Animals;
import org.bukkit.entity.Arrow;
import org.bukkit.entity.BlockDisplay;
import org.bukkit.entity.Chicken;
import org.bukkit.entity.Cow;
import org.bukkit.entity.Enemy;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Item;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Monster;
import org.bukkit.entity.Player;
import org.bukkit.entity.Sheep;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.block.Action;
import org.bukkit.event.block.BlockBreakEvent;
import org.bukkit.event.block.BlockExplodeEvent;
import org.bukkit.event.block.BlockGrowEvent;
import org.bukkit.event.block.BlockPistonExtendEvent;
import org.bukkit.event.block.BlockPistonRetractEvent;
import org.bukkit.event.block.BlockPlaceEvent;
import org.bukkit.event.entity.EntityDamageByEntityEvent;
import org.bukkit.event.entity.EntityDeathEvent;
import org.bukkit.event.entity.EntityExplodeEvent;
import org.bukkit.event.inventory.CraftItemEvent;
import org.bukkit.event.inventory.FurnaceStartSmeltEvent;
import org.bukkit.event.inventory.InventoryClickEvent;
import org.bukkit.event.inventory.InventoryDragEvent;
import org.bukkit.event.inventory.InventoryCloseEvent;
import org.bukkit.event.inventory.PrepareItemCraftEvent;
import org.bukkit.event.player.PlayerInteractEvent;
import org.bukkit.event.player.PlayerItemHeldEvent;
import org.bukkit.event.player.PlayerJoinEvent;
import org.bukkit.event.player.PlayerQuitEvent;
import org.bukkit.inventory.EquipmentSlotGroup;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.Damageable;
import org.bukkit.inventory.meta.EnchantmentStorageMeta;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.inventory.meta.PotionMeta;
import org.bukkit.inventory.RecipeChoice;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;
import org.bukkit.potion.PotionType;

/**
 * The fifteen level-25 third abilities.
 *
 * <p>Two are passive (Minerador's ore glow, Florista's flower eating), one is a
 * custom item (Açougueiro's knife) and twelve are placed blocks with menus,
 * recipes and persistent state in {@code ability_blocks}. Everything is gated by
 * the owner's profession and level at the moment of crafting, placing, using
 * and breaking; the level-25 node is the only key.
 */
final class ThirdAbilityEngine implements Listener {

    private static final long TRAP_INTERVAL_MS = 5L * 60_000;
    private static final int TRAP_MAX = 3;
    private static final int STABLE_RADIUS = 8;
    private static final int NURSERY_RADIUS = 8;
    private static final int TOWER_RADIUS = 12;
    private static final int HUNT_RADIUS = 12;
    private static final int ORE_RADIUS = 3;
    private static final int EXTRACTION_XP_COST = 10;
    private static final Material FILLER = Material.GRAY_STAINED_GLASS_PANE;

    private final NdsProfessionsPlugin plugin;
    private final Professions professions;
    private final ThirdAbilityItems items;
    private final ProfessionStore store;
    private final Map<AbilityBlock.Key, AbilityBlock> blocks = new LinkedHashMap<>();
    private final Map<UUID, NobleCutPending> noblePending = new HashMap<>();
    private final Map<UUID, List<BlockDisplay>> oreGlow = new HashMap<>();
    private final NamespacedKey platingModKey;
    private final NamespacedKey toolTipModKey;
    private final NamespacedKey temperingModKey;
    private final NamespacedKey menuOptionKey;

    ThirdAbilityEngine(NdsProfessionsPlugin plugin, Professions professions,
            ThirdAbilityItems items, ProfessionStore store) {
        this.plugin = plugin;
        this.professions = professions;
        this.items = items;
        this.store = store;
        this.platingModKey = new NamespacedKey(plugin, "prof_plating_bonus");
        this.toolTipModKey = new NamespacedKey(plugin, "prof_tool_tip_speed");
        this.temperingModKey = new NamespacedKey(plugin, "prof_tempering_damage");
        this.menuOptionKey = new NamespacedKey(plugin, "menu_option");
        loadBlocks();
        items.registerRecipes();
        Bukkit.getScheduler().runTaskTimer(plugin, this::tick, 20L, 20L);
    }

    private void loadBlocks() {
        for (ProfessionStore.BlockRow row : store.loadAbilityBlocks()) {
            try {
                UUID worldId = UUID.fromString(row.world());
                World world = Bukkit.getWorld(worldId);
                if (world == null) {
                    continue;
                }
                AbilityBlock.Key key = new AbilityBlock.Key(worldId, row.x(), row.y(), row.z());
                AbilityBlock block = AbilityBlock.decode(key, row.kind(),
                        UUID.fromString(row.owner()), row.data());
                blocks.put(key, block);
            } catch (RuntimeException e) {
                plugin.getLogger().warning("ability block ignored: " + row + " (" + e + ")");
            }
        }
    }

    private void save(AbilityBlock block) {
        store.saveAbilityBlock(new ProfessionStore.BlockRow(
                block.key.world().toString(), block.key.x(), block.key.y(), block.key.z(),
                block.kind, block.owner.toString(), block.encode()));
    }

    private static AbilityBlock.Key keyAt(Location location) {
        return new AbilityBlock.Key(location.getWorld().getUID(),
                location.getBlockX(), location.getBlockY(), location.getBlockZ());
    }

    private static Location locationOf(AbilityBlock block) {
        World world = Bukkit.getWorld(block.key.world());
        if (world == null) {
            return null;
        }
        return new Location(world, block.key.x(), block.key.y(), block.key.z());
    }

    private static boolean loaded(Location location) {
        return location != null && location.getWorld() != null
                && location.getWorld().isChunkLoaded(location.getBlockX() >> 4,
                        location.getBlockZ() >> 4);
    }

    private AbilityBlock blockAt(Location location) {
        if (location == null || location.getWorld() == null) {
            return null;
        }
        return blocks.get(keyAt(location));
    }

    /* ------------------------------------------------------------ identity */

    private boolean isThirdAbilityUnlocked(Player player, String kind) {
        String professionId = items.professionOfKind(kind);
        if (professionId == null) {
            return false;
        }
        Catalog.Profession profession = professions.mainOf(player.getUniqueId());
        return profession != null && profession.id().equals(professionId)
                && professions.mainLevel(player.getUniqueId()) >= Catalog.TRAIL_LEVELS[2];
    }

    private boolean hasEffect(Player player, Ability.Effect effect) {
        Catalog.Profession profession = professions.mainOf(player.getUniqueId());
        if (profession == null) {
            return false;
        }
        int level = professions.mainLevel(player.getUniqueId());
        for (Ability ability : profession.unlocked(level)) {
            if (ability.effect() == effect) {
                return true;
            }
        }
        return false;
    }

    private void deny(Player player, String kind) {
        ThirdAbilityItems.Def def = ThirdAbilityItems.def(kind);
        String name = def == null ? kind : def.name();
        player.sendActionBar(Component.text("Só " + (def == null ? "a profissão certa"
                : Catalog.mainProfession(def.profession()).name()) + " nível 25 usa " + name + ".",
                NamedTextColor.RED));
    }

    /* ------------------------------------------------------------ lifecycle */

    /** Called on plugin disable: closes menus, removes displays and recipes. */
    void shutdown() {
        for (Player player : Bukkit.getOnlinePlayers()) {
            if (player.getOpenInventory().getTopInventory().getHolder() instanceof AbilityMenu) {
                player.closeInventory();
            }
        }
        for (AbilityBlock block : blocks.values()) {
            save(block);
        }
        for (List<BlockDisplay> displays : oreGlow.values()) {
            for (BlockDisplay display : displays) {
                display.remove();
            }
        }
        oreGlow.clear();
        noblePending.clear();
        for (Player player : Bukkit.getOnlinePlayers()) {
            clearGearBuffs(player);
        }
        items.removeRecipes();
    }

    /* ---------------------------------------------------------------- craft */

    @EventHandler(priority = EventPriority.HIGHEST, ignoreCancelled = true)
    public void onPrepareCraft(PrepareItemCraftEvent event) {
        if (!(event.getView().getPlayer() instanceof Player player)) {
            return;
        }
        String kind = thirdRecipeKind(event.getRecipe());
        if (kind == null) {
            return;
        }
        if (!isThirdAbilityUnlocked(player, kind)) {
            event.getInventory().setResult(new ItemStack(Material.AIR));
        }
    }

    @EventHandler(priority = EventPriority.HIGHEST, ignoreCancelled = true)
    public void onCraft(CraftItemEvent event) {
        if (!(event.getWhoClicked() instanceof Player player)) {
            return;
        }
        String kind = thirdRecipeKind(event.getRecipe());
        if (kind != null && !isThirdAbilityUnlocked(player, kind)) {
            event.setCancelled(true);
            deny(player, kind);
        }
    }

    private String thirdRecipeKind(org.bukkit.inventory.Recipe recipe) {
        if (recipe == null) {
            return null;
        }
        if (!(recipe instanceof org.bukkit.Keyed keyed)) {
            return null;
        }
        NamespacedKey key = keyed.getKey();
        if (key == null || !key.getNamespace().equals(plugin.getName().toLowerCase(Locale.ROOT))
                || !key.getKey().startsWith("third_")) {
            return null;
        }
        return key.getKey().substring("third_".length());
    }

    /* ---------------------------------------------------------------- place */

    @EventHandler(priority = EventPriority.HIGHEST, ignoreCancelled = true)
    public void onPlace(BlockPlaceEvent event) {
        String kind = items.kindOf(event.getItemInHand());
        if (kind == null) {
            return;
        }
        ThirdAbilityItems.Def def = ThirdAbilityItems.def(kind);
        if (def == null || !def.block()) {
            return;
        }
        Player player = event.getPlayer();
        if (!isThirdAbilityUnlocked(player, kind)) {
            event.setCancelled(true);
            deny(player, kind);
            return;
        }
        if ("tide_trap".equals(kind)
                && event.getBlockReplacedState().getType() != Material.WATER
                && !waterNearby(event.getBlockPlaced())) {
            event.setCancelled(true);
            player.sendMessage("§cA Armadilha de Maré precisa ser colocada na água.");
            return;
        }
        AbilityBlock block = new AbilityBlock(keyAt(event.getBlockPlaced().getLocation()),
                kind, player.getUniqueId());
        block.lastCycle = System.currentTimeMillis();
        blocks.put(block.key, block);
        save(block);
    }

    private static boolean waterNearby(Block block) {
        if (block.getType() == Material.WATER) {
            return true;
        }
        for (BlockFace face : new BlockFace[]{BlockFace.UP, BlockFace.DOWN, BlockFace.NORTH,
                BlockFace.SOUTH, BlockFace.EAST, BlockFace.WEST}) {
            Material type = block.getRelative(face).getType();
            if (type == Material.WATER || type == Material.KELP || type == Material.SEAGRASS) {
                return true;
            }
        }
        return false;
    }

    /* ---------------------------------------------------------------- break */

    @EventHandler(priority = EventPriority.HIGHEST, ignoreCancelled = true)
    public void onBreak(BlockBreakEvent event) {
        AbilityBlock block = blockAt(event.getBlock().getLocation());
        if (block == null) {
            return;
        }
        Player player = event.getPlayer();
        if (!isThirdAbilityUnlocked(player, block.kind)) {
            event.setCancelled(true);
            deny(player, block.kind);
            return;
        }
        event.setDropItems(false);
        event.setExpToDrop(0);
        closeViewers(block);
        Location at = event.getBlock().getLocation();
        ItemStack[] contents = block.inventory == null ? null : block.inventory.clone();
        BlockState state = event.getBlock().getState(false);
        ItemStack[] furnaceItems = null;
        if (state instanceof Furnace furnace) {
            furnaceItems = furnace.getInventory().getContents().clone();
            furnace.getInventory().clear();
        }
        blocks.remove(block.key);
        store.deleteAbilityBlock(block.key.world().toString(),
                block.key.x(), block.key.y(), block.key.z());
        dropAt(at, items.create(block.kind));
        if (contents != null) {
            for (ItemStack item : contents) {
                dropAt(at, item);
            }
        }
        if (furnaceItems != null) {
            for (ItemStack item : furnaceItems) {
                dropAt(at, item);
            }
        }
    }

    private void closeViewers(AbilityBlock block) {
        for (Player online : Bukkit.getOnlinePlayers()) {
            Inventory top = online.getOpenInventory().getTopInventory();
            if (top.getHolder() instanceof AbilityMenu menu
                    && menu.block.key.equals(block.key)) {
                online.closeInventory();
            }
        }
    }

    private static void dropAt(Location at, ItemStack stack) {
        if (stack == null || stack.getType().isAir() || at.getWorld() == null) {
            return;
        }
        at.getWorld().dropItemNaturally(at.clone().add(0.5, 0.5, 0.5), stack);
    }

    @EventHandler(priority = EventPriority.HIGHEST, ignoreCancelled = true)
    public void onPistonExtend(BlockPistonExtendEvent event) {
        if (movesAbilityBlock(event.getBlocks())) {
            event.setCancelled(true);
        }
    }

    @EventHandler(priority = EventPriority.HIGHEST, ignoreCancelled = true)
    public void onPistonRetract(BlockPistonRetractEvent event) {
        if (movesAbilityBlock(event.getBlocks())) {
            event.setCancelled(true);
        }
    }

    private boolean movesAbilityBlock(List<Block> moved) {
        for (Block block : moved) {
            if (blockAt(block.getLocation()) != null) {
                return true;
            }
        }
        return false;
    }

    @EventHandler(priority = EventPriority.HIGHEST, ignoreCancelled = true)
    public void onExplode(BlockExplodeEvent event) {
        event.blockList().removeIf(block -> cleanupExploded(block));
    }

    @EventHandler(priority = EventPriority.HIGHEST, ignoreCancelled = true)
    public void onEntityExplode(EntityExplodeEvent event) {
        event.blockList().removeIf(block -> cleanupExploded(block));
    }

    private boolean cleanupExploded(Block block) {
        AbilityBlock data = blockAt(block.getLocation());
        if (data == null) {
            return false;
        }
        Location at = block.getLocation();
        closeViewers(data);
        BlockState state = block.getState(false);
        ItemStack[] contents = data.inventory == null ? null : data.inventory.clone();
        ItemStack[] furnaceItems = null;
        if (state instanceof Furnace furnace) {
            furnaceItems = furnace.getInventory().getContents().clone();
            furnace.getInventory().clear();
        }
        blocks.remove(data.key);
        store.deleteAbilityBlock(data.key.world().toString(),
                data.key.x(), data.key.y(), data.key.z());
        block.setType(Material.AIR, false);
        dropAt(at, items.create(data.kind));
        if (contents != null) {
            for (ItemStack item : contents) {
                dropAt(at, item);
            }
        }
        if (furnaceItems != null) {
            for (ItemStack item : furnaceItems) {
                dropAt(at, item);
            }
        }
        // True removes the block from the explosion list: it was replaced with
        // air above and the custom item/contents already replaced the drop.
        return true;
    }

    /* ------------------------------------------------------------- interact */

    @EventHandler(priority = EventPriority.HIGHEST, ignoreCancelled = true)
    public void onInteract(PlayerInteractEvent event) {
        Player player = event.getPlayer();
        if (event.getAction() == Action.RIGHT_CLICK_BLOCK && event.getClickedBlock() != null) {
            AbilityBlock block = blockAt(event.getClickedBlock().getLocation());
            if (block != null) {
                if (event.getHand() != org.bukkit.inventory.EquipmentSlot.HAND) {
                    // Cancel the offhand pass without opening the menu a second time.
                    event.setCancelled(true);
                    return;
                }
                if (!isThirdAbilityUnlocked(player, block.kind)) {
                    event.setCancelled(true);
                    deny(player, block.kind);
                    return;
                }
                if ("diamond_furnace".equals(block.kind)) {
                    // Let vanilla open the furnace; only a Cozinheiro 25 got here.
                    return;
                }
                event.setCancelled(true);
                useBlock(player, block, event.getClickedBlock());
                return;
            }
        }
        // Florista: eat a normal flower. Air always works; a solid block only
        // while sneaking so building with flowers is not hijacked.
        if ((event.getAction() == Action.RIGHT_CLICK_AIR
                || (event.getAction() == Action.RIGHT_CLICK_BLOCK && player.isSneaking()))
                && event.getHand() == org.bukkit.inventory.EquipmentSlot.HAND
                && hasEffect(player, Ability.Effect.EAT_FLOWERS)) {
            ItemStack hand = event.getItem();
            if (hand != null && Activities.isFlower(hand.getType())
                    && eatFlower(player)) {
                event.setCancelled(true);
            }
        }
    }

    private boolean eatFlower(Player player) {
        if (player.getFoodLevel() >= 20) {
            player.sendActionBar(Component.text("Você não está com fome.", NamedTextColor.GRAY));
            return false;
        }
        ItemStack hand = player.getInventory().getItemInMainHand();
        if (hand == null || hand.getType().isAir() || !Activities.isFlower(hand.getType())) {
            return false;
        }
        int food = Math.min(20, player.getFoodLevel() + 4);
        player.setFoodLevel(food);
        player.setSaturation(Math.min((float) food, player.getSaturation() + 4f));
        if (player.getGameMode() != GameMode.CREATIVE) {
            hand.setAmount(hand.getAmount() - 1);
            if (hand.getAmount() <= 0) {
                player.getInventory().setItemInMainHand(null);
            } else {
                player.getInventory().setItemInMainHand(hand);
            }
        }
        player.playSound(player.getLocation(), Sound.ENTITY_GENERIC_EAT, 1f, 1f);
        return true;
    }

    private void useBlock(Player player, AbilityBlock block, Block clicked) {
        switch (block.kind) {
            case "tide_trap" -> collectTrap(player, block);
            case "diamond_stable", "diamond_nursery", "hunt_altar" -> openStorage(player, block);
            case "extraction_altar" -> openProcessing(player, block, AbilityMenu.Type.EXTRACTION,
                    "Altar de Extração", 27);
            case "mix_cauldron" -> openProcessing(player, block, AbilityMenu.Type.MIX,
                    "Caldeirão de Mistura", 27);
            case "plating_table" -> openProcessing(player, block, AbilityMenu.Type.PLATING,
                    "Mesa de Blindagem", 27);
            case "tool_bench" -> openProcessing(player, block, AbilityMenu.Type.TOOL_BENCH,
                    "Bancada de Ferramentas", 27);
            case "forge_table" -> openProcessing(player, block, AbilityMenu.Type.FORGE,
                    "Mesa de Forja", 27);
            case "watch_tower" -> openTower(player, block);
            case "diamond_greenhouse" -> openGreenhouse(player, block);
            default -> {
            }
        }
    }

    /* ---------------------------------------------------------- furnace 4x */

    @EventHandler(priority = EventPriority.HIGH)
    public void onFurnaceStart(FurnaceStartSmeltEvent event) {
        AbilityBlock block = blockAt(event.getBlock().getLocation());
        if (block == null || !"diamond_furnace".equals(block.kind)) {
            return;
        }
        Player owner = Bukkit.getPlayer(block.owner);
        if (owner != null && !isThirdAbilityUnlocked(owner, block.kind)) {
            return;
        }
        event.setTotalCookTime(Math.max(1, event.getTotalCookTime() / 4));
    }

    /* -------------------------------------------------- greenhouse 2x crops */

    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onGrow(BlockGrowEvent event) {
        Block block = event.getBlock();
        if (!isGreenhouseCrop(block.getType())) {
            return;
        }
        if (!nearGreenhouse(block.getLocation())) {
            return;
        }
        Bukkit.getScheduler().runTask(plugin, () -> {
            Block current = block.getWorld().getBlockAt(block.getLocation());
            if (current.getBlockData() instanceof Ageable age && age.getAge() < age.getMaximumAge()) {
                age.setAge(age.getAge() + 1);
                current.setBlockData(age, false);
            }
        });
    }

    private static boolean isGreenhouseCrop(Material type) {
        return Activities.isCrop(type) || type == Material.MELON_STEM
                || type == Material.PUMPKIN_STEM;
    }

    private boolean nearGreenhouse(Location at) {
        World world = at.getWorld();
        if (world == null) {
            return false;
        }
        for (AbilityBlock block : blocks.values()) {
            if (!"diamond_greenhouse".equals(block.kind) || !block.enabled
                    || !block.key.world().equals(world.getUID())) {
                continue;
            }
            if (!loaded(locationOf(block))) {
                continue;
            }
            double dx = block.key.x() + 0.5 - at.getX();
            double dy = block.key.y() + 0.5 - at.getY();
            double dz = block.key.z() + 0.5 - at.getZ();
            if (dx * dx + dy * dy + dz * dz <= 64.0) {
                return true;
            }
        }
        return false;
    }

    /* ---------------------------------------------------------- tide trap */

    private void collectTrap(Player player, AbilityBlock block) {
        if (block.captures <= 0) {
            player.sendActionBar(Component.text("A armadilha ainda não tem capturas.",
                    NamedTextColor.GRAY));
            return;
        }
        int count = block.captures;
        block.captures = 0;
        block.lastCycle = System.currentTimeMillis();
        save(block);
        for (int i = 0; i < count; i++) {
            give(player, randomFish());
            if (ThreadLocalRandom.current().nextDouble() < 0.10) {
                give(player, randomSeaTreasure());
            }
        }
        player.playSound(player.getLocation(), Sound.ITEM_BUCKET_FILL_FISH, 1f, 1f);
        player.sendMessage("§aVocê recolheu §f" + count + " §acaptura(s) da Armadilha de Maré.");
    }

    private static ItemStack randomFish() {
        Material[] fish = {Material.COD, Material.SALMON, Material.TROPICAL_FISH,
                Material.PUFFERFISH};
        return new ItemStack(fish[ThreadLocalRandom.current().nextInt(fish.length)], 1);
    }

    private static ItemStack randomSeaTreasure() {
        Material[] loot = {Material.NAUTILUS_SHELL, Material.NAME_TAG, Material.SADDLE,
                Material.LILY_PAD};
        return new ItemStack(loot[ThreadLocalRandom.current().nextInt(loot.length)], 1);
    }

    /* --------------------------------------------------- knife (Açougueiro) */

    /**
     * Drops spawned by another listener between LOWEST and MONITOR. Plugins
     * such as UltimateStacker clear {@code EntityDeathEvent#getDrops()} at LOW
     * and create the item entities themselves; snapshotting the nearby items
     * first lets the noble cut pick up exactly what this death spawned.
     */
    private record NobleCutPending(UUID killerId, Location where, Set<UUID> before,
            long expiresAt) {
    }

    private boolean nobleCutApplies(LivingEntity victim, Player killer) {
        if (killer == null || !(victim instanceof Animals)
                || !(victim.getLastDamageCause() instanceof EntityDamageByEntityEvent damage)
                || !damage.getDamager().getUniqueId().equals(killer.getUniqueId())) {
            return false;
        }
        ItemStack hand = killer.getInventory().getItemInMainHand();
        return "knife".equals(items.kindOf(hand))
                && hasEffect(killer, Ability.Effect.NOBLE_CUT)
                && isThirdAbilityUnlocked(killer, "knife");
    }

    @EventHandler(priority = EventPriority.LOWEST, ignoreCancelled = true)
    public void onDeathBeforeDrops(EntityDeathEvent event) {
        LivingEntity victim = event.getEntity();
        Player killer = victim.getKiller();
        if (!nobleCutApplies(victim, killer)) {
            return;
        }
        Location where = victim.getLocation().clone();
        World world = where.getWorld();
        if (world == null) {
            return;
        }
        Set<UUID> before = new HashSet<>();
        for (Entity nearby : world.getNearbyEntities(where, 4.0, 4.0, 4.0)) {
            if (nearby instanceof Item item) {
                before.add(item.getUniqueId());
            }
        }
        long now = System.currentTimeMillis();
        noblePending.entrySet().removeIf(entry -> entry.getValue().expiresAt() < now);
        noblePending.put(victim.getUniqueId(), new NobleCutPending(
                killer.getUniqueId(), where, before, now + 2000L));
    }

    @EventHandler(priority = EventPriority.MONITOR)
    public void onDeath(EntityDeathEvent event) {
        LivingEntity victim = event.getEntity();
        Player killer = victim.getKiller();
        NobleCutPending pending = noblePending.remove(victim.getUniqueId());

        if (event.isCancelled()) {
            return;
        }

        if (nobleCutApplies(victim, killer)) {
            if (!event.getDrops().isEmpty()) {
                nobleCut(event, killer);
            } else {
                nobleCutSpawned(victim, killer, pending);
            }
        }

        if (victim instanceof Enemy && !event.getDrops().isEmpty()) {
            pullToHuntAltars(event);
        }
    }

    private void nobleCut(EntityDeathEvent event, Player killer) {
        List<ItemStack> drops = new ArrayList<>(event.getDrops());
        event.getDrops().clear();
        deliverNobleCut(drops, killer);
    }

    /**
     * When another death listener replaces the event drops with item entities
     * of its own, take the entities that appeared after the LOWEST snapshot.
     */
    private void nobleCutSpawned(LivingEntity victim, Player killer, NobleCutPending pending) {
        Location where = pending == null ? victim.getLocation() : pending.where();
        World world = where.getWorld();
        if (world == null) {
            return;
        }
        Set<UUID> before = pending == null ? Set.of() : pending.before();
        List<ItemStack> drops = new ArrayList<>();
        for (Entity nearby : world.getNearbyEntities(where, 4.0, 4.0, 4.0)) {
            if (!(nearby instanceof Item item) || before.contains(item.getUniqueId())) {
                continue;
            }
            ItemStack stack = item.getItemStack().clone();
            if (stack.getType().isAir()) {
                continue;
            }
            item.remove();
            drops.add(stack);
        }
        deliverNobleCut(drops, killer);
    }

    private void deliverNobleCut(List<ItemStack> drops, Player killer) {
        List<ItemStack> cooked = new ArrayList<>();
        ItemStack nobleMeat = null;
        for (ItemStack drop : drops) {
            if (drop == null || drop.getType().isAir()) {
                continue;
            }
            Material converted = cookedVariant(drop.getType());
            ItemStack stack = drop.clone();
            if (converted != null) {
                stack.setType(converted);
                if (nobleMeat == null) {
                    nobleMeat = stack.clone();
                }
            }
            cooked.add(stack);
        }
        if (nobleMeat != null && ThreadLocalRandom.current().nextDouble() < 0.25) {
            ItemStack extra = nobleMeat.clone();
            extra.setAmount(1);
            cooked.add(extra);
        }
        for (ItemStack stack : cooked) {
            Map<Integer, ItemStack> leftover = killer.getInventory().addItem(stack);
            for (ItemStack rest : leftover.values()) {
                killer.getWorld().dropItemNaturally(killer.getLocation(), rest);
            }
        }
        killer.playSound(killer.getLocation(), Sound.ENTITY_PLAYER_LEVELUP, 0.6f, 1.6f);
    }

    private static Material cookedVariant(Material raw) {
        return switch (raw) {
            case BEEF -> Material.COOKED_BEEF;
            case PORKCHOP -> Material.COOKED_PORKCHOP;
            case CHICKEN -> Material.COOKED_CHICKEN;
            case MUTTON -> Material.COOKED_MUTTON;
            case RABBIT -> Material.COOKED_RABBIT;
            case COD -> Material.COOKED_COD;
            case SALMON -> Material.COOKED_SALMON;
            default -> null;
        };
    }

    @EventHandler(priority = EventPriority.HIGH, ignoreCancelled = true)
    public void onKnifeAttack(EntityDamageByEntityEvent event) {
        if (!(event.getDamager() instanceof Player player)) {
            return;
        }
        String kind = items.kindOf(player.getInventory().getItemInMainHand());
        if (!"knife".equals(kind) || isThirdAbilityUnlocked(player, kind)) {
            return;
        }
        event.setCancelled(true);
        deny(player, kind);
    }

    private void pullToHuntAltars(EntityDeathEvent event) {
        Location where = event.getEntity().getLocation();
        World world = where.getWorld();
        if (world == null) {
            return;
        }
        List<ItemStack> remaining = new ArrayList<>(event.getDrops());
        boolean changed = false;
        for (AbilityBlock block : blocks.values()) {
            if (remaining.isEmpty()) {
                break;
            }
            if (!"hunt_altar".equals(block.kind) || !block.key.world().equals(world.getUID())) {
                continue;
            }
            Location altar = locationOf(block);
            if (!loaded(altar) || altar.distanceSquared(where) > HUNT_RADIUS * HUNT_RADIUS) {
                continue;
            }
            List<ItemStack> still = new ArrayList<>();
            boolean putAny = false;
            for (ItemStack stack : remaining) {
                ItemStack rest = block.addItem(stack);
                if (rest == null) {
                    putAny = true;
                    changed = true;
                } else {
                    if (rest.getAmount() < stack.getAmount()) {
                        putAny = true;
                        changed = true;
                    }
                    still.add(rest);
                }
            }
            remaining = still;
            if (putAny) {
                save(block);
                refreshViewers(block);
            }
        }
        if (changed) {
            event.getDrops().clear();
            event.getDrops().addAll(remaining);
        }
    }

    /* ------------------------------------------------------- menus openers */

    private void openStorage(Player player, AbilityBlock block) {
        int size = block.inventory == null ? 27 : block.inventory.length;
        String title = switch (block.kind) {
            case "diamond_stable" -> "Estábulo de Diamante";
            case "diamond_nursery" -> "Viveiro de Diamante";
            case "hunt_altar" -> "Altar de Caça";
            default -> "Armazenamento";
        };
        AbilityMenu menu = new AbilityMenu(AbilityMenu.Type.STORAGE, block, title, size);
        if (block.inventory != null) {
            for (int i = 0; i < size && i < block.inventory.length; i++) {
                if (block.inventory[i] != null) {
                    menu.inventory.setItem(i, block.inventory[i].clone());
                }
            }
        }
        player.openInventory(menu.inventory);
    }

    private void openProcessing(Player player, AbilityBlock block, AbilityMenu.Type type,
            String title, int size) {
        AbilityMenu menu = new AbilityMenu(type, block, title, size);
        fill(menu.inventory);
        switch (type) {
            case EXTRACTION -> {
                menu.inventory.setItem(4, named(Material.ENCHANTED_BOOK,
                        "Altar de Extração",
                        List.of("Coloque o item encantado no slot 2 e um livro vazio no slot 3.",
                                "Clique em um encantamento abaixo para extraí-lo (1 nível abaixo).",
                                "Custo: " + EXTRACTION_XP_COST + " níveis de XP. Nível I não sai."),
                        "extraction_altar"));
                for (int slot = 19; slot <= 25; slot++) {
                    menu.inventory.setItem(slot, named(Material.GRAY_STAINED_GLASS_PANE, " ", List.of()));
                }
            }
            case MIX -> {
                menu.inventory.setItem(13, named(Material.CAULDRON, "Misturar poções",
                        List.of("Coloque uma poção no slot 2 e outra no slot 4.",
                                "Clique aqui para combinar os dois efeitos."),
                        "mix_cauldron"));
            }
            case PLATING -> menu.inventory.setItem(13, named(Material.SMITHING_TABLE,
                    "Aplicar Blindagem de Diamante",
                    List.of("Coloque a armadura no slot 2 e 1 diamante no slot 4.",
                            "+1 armadura e +10% durabilidade. Uma vez por peça."),
                    "plating_table"));
            case TOOL_BENCH -> menu.inventory.setItem(13, named(Material.GRINDSTONE,
                    "Aplicar Ponta de Diamante",
                    List.of("Coloque a ferramenta no slot 2 e 1 diamante no slot 4.",
                            "+10% velocidade de quebra e +25% durabilidade. Uma vez por ferramenta."),
                    "tool_bench"));
            case FORGE -> menu.inventory.setItem(13, named(Material.ANVIL,
                    "Aplicar Têmpera",
                    List.of("Coloque a arma no slot 2 e 1 diamante no slot 4.",
                            "Restaura a durabilidade e dá +1 dano corpo a corpo. Uma vez por arma."),
                    "forge_table"));
            default -> {
            }
        }
        switch (type) {
            case EXTRACTION -> {
                menu.inventory.setItem(11, null);
                menu.inventory.setItem(13, null);
            }
            case MIX, PLATING, TOOL_BENCH, FORGE -> {
                menu.inventory.setItem(11, null);
                menu.inventory.setItem(15, null);
            }
            default -> {
            }
        }
        player.openInventory(menu.inventory);
        if (type == AbilityMenu.Type.EXTRACTION) {
            Bukkit.getScheduler().runTask(plugin, () -> refreshExtraction(menu));
        }
    }

    private void openTower(Player player, AbilityBlock block) {
        AbilityMenu menu = new AbilityMenu(AbilityMenu.Type.TOWER, block, "Torre de Vigia", 27);
        fill(menu.inventory);
        refreshTowerMenu(menu, block);
        player.openInventory(menu.inventory);
    }

    private void openGreenhouse(Player player, AbilityBlock block) {
        AbilityMenu menu = new AbilityMenu(AbilityMenu.Type.GREENHOUSE, block,
                "Estufa de Diamante", 27);
        fill(menu.inventory);
        refreshGreenhouseMenu(menu, block);
        player.openInventory(menu.inventory);
    }

    private static void fill(Inventory inventory) {
        ItemStack pane = named(FILLER, " ", List.of());
        for (int i = 0; i < inventory.getSize(); i++) {
            inventory.setItem(i, pane);
        }
    }

    private static ItemStack named(Material material, String name, List<String> lore) {
        return named(material, name, lore, null);
    }

    private static ItemStack named(Material material, String name, List<String> lore,
            String modelKind) {
        ItemStack stack = new ItemStack(material, 1);
        ItemMeta meta = stack.getItemMeta();
        if (meta == null) {
            return stack;
        }
        meta.displayName(Component.text(name, NamedTextColor.GOLD)
                .decoration(net.kyori.adventure.text.format.TextDecoration.ITALIC, false));
        if (!lore.isEmpty()) {
            List<Component> lines = new ArrayList<>();
            for (String line : lore) {
                lines.add(Component.text(line, NamedTextColor.GRAY)
                        .decoration(net.kyori.adventure.text.format.TextDecoration.ITALIC, false));
            }
            meta.lore(lines);
        }
        if (modelKind != null) {
            NamespacedKey model = NamespacedKey.fromString("nascerdosol:icons/hab_" + modelKind);
            if (model != null) {
                meta.setItemModel(model);
            }
        }
        stack.setItemMeta(meta);
        return stack;
    }

    private void refreshExtraction(AbilityMenu menu) {
        if (!(menu.inventory.getHolder() instanceof AbilityMenu)) {
            return;
        }
        ItemStack pane = named(FILLER, " ", List.of());
        for (int slot = 19; slot <= 25; slot++) {
            menu.inventory.setItem(slot, pane);
        }
        ItemStack input = menu.inventory.getItem(11);
        if (input == null || input.getType().isAir() || !input.hasItemMeta()) {
            return;
        }
        ItemMeta meta = input.getItemMeta();
        if (meta == null) {
            return;
        }
        int slot = 19;
        for (Map.Entry<Enchantment, Integer> entry : sortedEnchants(meta)) {
            if (slot > 25 || entry.getValue() < 2) {
                continue;
            }
            ItemStack icon = new ItemStack(Material.ENCHANTED_BOOK);
            ItemMeta iconMeta = icon.getItemMeta();
            if (iconMeta instanceof EnchantmentStorageMeta storage) {
                storage.addStoredEnchant(entry.getKey(), entry.getValue() - 1, true);
                iconMeta.displayName(Component.text("Extrair " + prettyEnchant(entry.getKey())
                        + " (nível " + entry.getValue() + " → " + (entry.getValue() - 1) + ")",
                        NamedTextColor.YELLOW)
                        .decoration(net.kyori.adventure.text.format.TextDecoration.ITALIC, false));
                iconMeta.lore(List.of(
                        Component.text("Clique para transferir. Custo: "
                                + EXTRACTION_XP_COST + " níveis.", NamedTextColor.GRAY)
                                .decoration(net.kyori.adventure.text.format.TextDecoration.ITALIC, false)));
                iconMeta.getPersistentDataContainer().set(menuOptionKey,
                        org.bukkit.persistence.PersistentDataType.STRING, "extract");
                icon.setItemMeta(iconMeta);
                menu.inventory.setItem(slot, icon);
            }
            slot++;
        }
    }

    private static List<Map.Entry<Enchantment, Integer>> sortedEnchants(ItemMeta meta) {
        Map<Enchantment, Integer> enchants = meta instanceof EnchantmentStorageMeta storage
                ? storage.getStoredEnchants() : meta.getEnchants();
        List<Map.Entry<Enchantment, Integer>> list = new ArrayList<>(enchants.entrySet());
        list.sort((a, b) -> a.getKey().getKey().getKey().compareTo(b.getKey().getKey().getKey()));
        return list;
    }

    private static String prettyEnchant(Enchantment enchantment) {
        String raw = enchantment.getKey().getKey().replace('_', ' ');
        StringBuilder out = new StringBuilder();
        for (String word : raw.split(" ")) {
            if (!word.isEmpty()) {
                if (out.length() > 0) {
                    out.append(' ');
                }
                out.append(Character.toUpperCase(word.charAt(0))).append(word.substring(1));
            }
        }
        return out.toString();
    }

    private void refreshTowerMenu(AbilityMenu menu, AbilityBlock block) {
        ItemStack arrow = named(Material.ARROW, "Flechas: " + block.arrows + "/64",
                List.of("Clique com flechas na mão para guardar.",
                        "Clique com a mão vazia para retirar."));
        arrow.setAmount(Math.max(1, Math.min(64, block.arrows)));
        menu.inventory.setItem(11, arrow);
        menu.inventory.setItem(13, named(block.enabled ? Material.LIME_DYE : Material.RED_DYE,
                "Ligada: " + (block.enabled ? "Sim" : "Não"),
                List.of("Clique para ligar/desligar.")));
        menu.inventory.setItem(15, named(block.targetPlayers ? Material.TARGET : Material.COMPASS,
                "Atirar em jogadores: " + (block.targetPlayers ? "Sim" : "Não"),
                List.of("Clique para ativar/desativar.",
                        "Desligado por padrão. Nunca atira no dono.")));
        menu.inventory.setItem(22, named(Material.PAPER, "Torre de Vigia",
                List.of("Alcance: 12 blocos. Consome 1 flecha por tiro.",
                        "Atira em hostis; jogadores só se ativado."),
                "watch_tower"));
    }

    private void refreshGreenhouseMenu(AbilityMenu menu, AbilityBlock block) {
        menu.inventory.setItem(13, named(block.enabled ? Material.LIME_DYE : Material.RED_DYE,
                "Estufa: " + (block.enabled ? "Ligada" : "Desligada"),
                List.of("Clique para ligar/desligar.",
                        "Plantações num raio de 8 crescem 2x mais rápido.")));
        menu.inventory.setItem(22, named(Material.PAPER, "Estufa de Diamante",
                List.of("Afeta plantações num raio de 8 blocos."),
                "diamond_greenhouse"));
    }

    /* ------------------------------------------------------- menu clicks */

    @EventHandler(priority = EventPriority.HIGH)
    public void onClick(InventoryClickEvent event) {
        Inventory top = event.getView().getTopInventory();
        if (!(top.getHolder() instanceof AbilityMenu menu)) {
            return;
        }
        if (!(event.getWhoClicked() instanceof Player player)) {
            return;
        }
        AbilityBlock block = blocks.get(menu.block.key);
        if (block == null) {
            event.setCancelled(true);
            player.closeInventory();
            return;
        }
        if (!isThirdAbilityUnlocked(player, block.kind)) {
            event.setCancelled(true);
            deny(player, block.kind);
            player.closeInventory();
            return;
        }
        boolean topClick = event.getClickedInventory() == top;
        if (menu.type == AbilityMenu.Type.STORAGE) {
            Bukkit.getScheduler().runTask(plugin, () -> syncStorage(menu));
            return;
        }
        if (!topClick) {
            if (event.isShiftClick()) {
                event.setCancelled(true);
            }
            return;
        }
        event.setCancelled(true);
        int slot = event.getRawSlot();
        switch (menu.type) {
            case EXTRACTION -> {
                if (slot == 11 || slot == 13) {
                    if (event.isShiftClick()) {
                        return;
                    }
                    event.setCancelled(false);
                    Bukkit.getScheduler().runTask(plugin, () -> refreshExtraction(menu));
                    return;
                }
                if (slot >= 19 && slot <= 25) {
                    tryExtract(menu, player, slot);
                    Bukkit.getScheduler().runTask(plugin, () -> refreshExtraction(menu));
                }
            }
            case MIX -> {
                if (slot == 11 || slot == 15) {
                    if (event.isShiftClick()) {
                        return;
                    }
                    event.setCancelled(false);
                    return;
                }
                if (slot == 13) {
                    tryMix(menu, player);
                }
            }
            case PLATING, TOOL_BENCH, FORGE -> {
                if (slot == 11 || slot == 15) {
                    if (event.isShiftClick()) {
                        return;
                    }
                    event.setCancelled(false);
                    return;
                }
                if (slot == 13) {
                    tryApplyGear(menu, player);
                }
            }
            case TOWER -> {
                if (slot == 11) {
                    towerArrows(menu, player, block);
                } else if (slot == 13) {
                    block.enabled = !block.enabled;
                    save(block);
                    refreshTowerMenu(menu, block);
                    player.playSound(player.getLocation(), Sound.UI_BUTTON_CLICK, 1f, 1f);
                } else if (slot == 15) {
                    block.targetPlayers = !block.targetPlayers;
                    save(block);
                    refreshTowerMenu(menu, block);
                    player.playSound(player.getLocation(), Sound.UI_BUTTON_CLICK, 1f, 1f);
                }
            }
            case GREENHOUSE -> {
                if (slot == 13) {
                    block.enabled = !block.enabled;
                    save(block);
                    refreshGreenhouseMenu(menu, block);
                    player.playSound(player.getLocation(), Sound.UI_BUTTON_CLICK, 1f, 1f);
                }
            }
            default -> {
            }
        }
    }

    @EventHandler(priority = EventPriority.HIGH)
    public void onDrag(InventoryDragEvent event) {
        if (!(event.getView().getTopInventory().getHolder() instanceof AbilityMenu menu)) {
            return;
        }
        if (!(event.getWhoClicked() instanceof Player)) {
            event.setCancelled(true);
            return;
        }
        if (menu.type == AbilityMenu.Type.STORAGE) {
            Bukkit.getScheduler().runTask(plugin, () -> syncStorage(menu));
            return;
        }
        event.setCancelled(true);
    }

    @EventHandler
    public void onClose(InventoryCloseEvent event) {
        if (!(event.getInventory().getHolder() instanceof AbilityMenu menu)) {
            return;
        }
        if (menu.type == AbilityMenu.Type.STORAGE) {
            syncStorage(menu);
            return;
        }
        if (menu.type == AbilityMenu.Type.TOWER || menu.type == AbilityMenu.Type.GREENHOUSE) {
            return;
        }
        if (!(event.getPlayer() instanceof Player player)) {
            return;
        }
        int[] returnSlots = menu.type == AbilityMenu.Type.EXTRACTION
                ? new int[]{11, 13} : new int[]{11, 15};
        for (int slot : returnSlots) {
            ItemStack stack = menu.inventory.getItem(slot);
            if (stack != null && !stack.getType().isAir()) {
                menu.inventory.setItem(slot, null);
                give(player, stack);
            }
        }
    }

    private void syncStorage(AbilityMenu menu) {
        AbilityBlock block = blocks.get(menu.block.key);
        if (block == null || block.inventory == null) {
            return;
        }
        for (int i = 0; i < block.inventory.length && i < menu.inventory.getSize(); i++) {
            ItemStack item = menu.inventory.getItem(i);
            block.inventory[i] = item == null || item.getType().isAir() ? null : item.clone();
        }
        save(block);
    }

    private void towerArrows(AbilityMenu menu, Player player, AbilityBlock block) {
        ItemStack cursor = player.getItemOnCursor();
        if (cursor != null && cursor.getType() == Material.ARROW) {
            int space = 64 - block.arrows;
            if (space <= 0) {
                player.sendActionBar(Component.text("A torre já está com 64 flechas.",
                        NamedTextColor.RED));
                return;
            }
            int move = Math.min(space, cursor.getAmount());
            block.arrows += move;
            cursor.setAmount(cursor.getAmount() - move);
            player.setItemOnCursor(cursor.getAmount() <= 0 ? null : cursor);
            save(block);
            refreshTowerMenu(menu, block);
            return;
        }
        if (block.arrows > 0 && (cursor == null || cursor.getType().isAir())) {
            int amount = block.arrows;
            block.arrows = 0;
            save(block);
            if (amount <= 64) {
                player.setItemOnCursor(new ItemStack(Material.ARROW, amount));
            } else {
                give(player, new ItemStack(Material.ARROW, amount));
            }
            refreshTowerMenu(menu, block);
        }
    }

    private void tryExtract(AbilityMenu menu, Player player, int slot) {
        ItemStack input = menu.inventory.getItem(11);
        ItemStack book = menu.inventory.getItem(13);
        if (input == null || input.getType().isAir() || !input.hasItemMeta()) {
            return;
        }
        if (book == null || book.getType() != Material.BOOK || book.getAmount() < 1) {
            player.sendActionBar(Component.text("Coloque um livro vazio no slot 3.",
                    NamedTextColor.RED));
            return;
        }
        if (player.getLevel() < EXTRACTION_XP_COST) {
            player.sendActionBar(Component.text("Você precisa de " + EXTRACTION_XP_COST
                    + " níveis de XP.", NamedTextColor.RED));
            return;
        }
        List<Map.Entry<Enchantment, Integer>> eligible = new ArrayList<>();
        for (Map.Entry<Enchantment, Integer> entry : sortedEnchants(input.getItemMeta())) {
            if (entry.getValue() >= 2) {
                eligible.add(entry);
            }
        }
        int index = slot - 19;
        if (index < 0 || index >= eligible.size()) {
            return;
        }
        Map.Entry<Enchantment, Integer> chosen = eligible.get(index);
        Enchantment enchantment = chosen.getKey();
        int newLevel = chosen.getValue() - 1;

        // An enchanted book can be stacked. Take ONE item out of the stack so
        // the enchant loss only touches the book the player paid to process.
        ItemStack processed = input.clone();
        processed.setAmount(1);
        ItemMeta inputMeta = processed.getItemMeta();
        if (inputMeta == null) {
            return;
        }
        if (inputMeta instanceof EnchantmentStorageMeta storage) {
            storage.removeStoredEnchant(enchantment);
        } else {
            inputMeta.removeEnchant(enchantment);
        }
        processed.setItemMeta(inputMeta);
        if (input.getAmount() <= 1) {
            menu.inventory.setItem(11, processed);
        } else {
            ItemStack remaining = input.clone();
            remaining.setAmount(input.getAmount() - 1);
            menu.inventory.setItem(11, remaining);
            give(player, processed);
        }

        ItemStack oneBook = book.clone();
        oneBook.setAmount(book.getAmount() - 1);
        menu.inventory.setItem(13, oneBook.getAmount() <= 0 ? null : oneBook);

        player.giveExpLevels(-EXTRACTION_XP_COST);
        ItemStack result = new ItemStack(Material.ENCHANTED_BOOK);
        ItemMeta resultMeta = result.getItemMeta();
        if (resultMeta instanceof EnchantmentStorageMeta storage) {
            storage.addStoredEnchant(enchantment, newLevel, true);
            resultMeta.displayName(Component.text(prettyEnchant(enchantment)
                    + " " + roman(newLevel), NamedTextColor.YELLOW));
            result.setItemMeta(resultMeta);
        }
        give(player, result);
        player.playSound(player.getLocation(), Sound.BLOCK_ENCHANTMENT_TABLE_USE, 1f, 1.2f);
        player.sendActionBar(Component.text("Encantamento extraído: nível "
                + newLevel + ".", NamedTextColor.GREEN));
    }

    private static String roman(int level) {
        return switch (level) {
            case 1 -> "I";
            case 2 -> "II";
            case 3 -> "III";
            case 4 -> "IV";
            case 5 -> "V";
            default -> String.valueOf(level);
        };
    }

    private void tryMix(AbilityMenu menu, Player player) {
        ItemStack first = menu.inventory.getItem(11);
        ItemStack second = menu.inventory.getItem(15);
        PotionMeta firstMeta = potionMeta(first);
        PotionMeta secondMeta = potionMeta(second);
        if (firstMeta == null || secondMeta == null) {
            player.sendActionBar(Component.text("Coloque duas poções nos slots 2 e 4.",
                    NamedTextColor.RED));
            return;
        }
        Map<PotionEffectType, PotionEffect> merged = new LinkedHashMap<>();
        mergeEffects(merged, firstMeta.getAllEffects());
        mergeEffects(merged, secondMeta.getAllEffects());
        if (merged.isEmpty()) {
            player.sendActionBar(Component.text("As poções não têm efeitos para misturar.",
                    NamedTextColor.RED));
            return;
        }
        consumeOne(menu.inventory, 11, first);
        consumeOne(menu.inventory, 15, second);
        Material resultMaterial = first.getType().isAir() ? Material.POTION : first.getType();
        if (resultMaterial == Material.POTION || resultMaterial == Material.SPLASH_POTION
                || resultMaterial == Material.LINGERING_POTION) {
            // keep the container shape of the first potion
        } else {
            resultMaterial = Material.POTION;
        }
        ItemStack result = new ItemStack(resultMaterial);
        ItemMeta meta = result.getItemMeta();
        if (meta instanceof PotionMeta potion) {
            potion.setBasePotionType(PotionType.WATER);
            potion.clearCustomEffects();
            for (PotionEffect effect : merged.values()) {
                potion.addCustomEffect(effect, true);
            }
            meta.displayName(Component.text("Poção Combinada", NamedTextColor.LIGHT_PURPLE));
            result.setItemMeta(meta);
        }
        give(player, result);
        player.playSound(player.getLocation(), Sound.BLOCK_BREWING_STAND_BREW, 1f, 1f);
        player.sendActionBar(Component.text("Poções misturadas com sucesso.", NamedTextColor.GREEN));
    }

    private static PotionMeta potionMeta(ItemStack stack) {
        if (stack == null || stack.getType().isAir() || !stack.hasItemMeta()) {
            return null;
        }
        if (stack.getType() != Material.POTION && stack.getType() != Material.SPLASH_POTION
                && stack.getType() != Material.LINGERING_POTION) {
            return null;
        }
        return stack.getItemMeta() instanceof PotionMeta meta ? meta : null;
    }

    private static void mergeEffects(Map<PotionEffectType, PotionEffect> out,
            List<PotionEffect> effects) {
        for (PotionEffect effect : effects) {
            PotionEffect current = out.get(effect.getType());
            if (current == null || effect.getAmplifier() > current.getAmplifier()) {
                out.put(effect.getType(), effect);
            } else if (effect.getAmplifier() == current.getAmplifier()
                    && effect.getDuration() > current.getDuration()) {
                out.put(effect.getType(), effect);
            }
        }
    }

    private static void consumeOne(Inventory inventory, int slot, ItemStack original) {
        ItemStack stack = inventory.getItem(slot);
        if (stack == null) {
            return;
        }
        stack.setAmount(stack.getAmount() - 1);
        inventory.setItem(slot, stack.getAmount() <= 0 ? null : stack);
    }

    private void tryApplyGear(AbilityMenu menu, Player player) {
        ItemStack gear = menu.inventory.getItem(11);
        ItemStack diamond = menu.inventory.getItem(15);
        if (gear == null || gear.getType().isAir()) {
            player.sendActionBar(Component.text("Coloque o equipamento no slot 2.",
                    NamedTextColor.RED));
            return;
        }
        if (diamond == null || diamond.getType() != Material.DIAMOND || diamond.getAmount() < 1) {
            player.sendActionBar(Component.text("Coloque 1 diamante no slot 4.",
                    NamedTextColor.RED));
            return;
        }
        boolean ok = switch (menu.type) {
            case PLATING -> tryPlate(player, gear);
            case TOOL_BENCH -> tryToolTip(player, gear);
            case FORGE -> tryTemper(player, gear);
            default -> false;
        };
        if (!ok) {
            return;
        }
        menu.inventory.setItem(11, gear);
        ItemStack rest = diamond.clone();
        rest.setAmount(diamond.getAmount() - 1);
        menu.inventory.setItem(15, rest.getAmount() <= 0 ? null : rest);
        player.playSound(player.getLocation(), Sound.BLOCK_ANVIL_USE, 0.7f, 1.3f);
        player.sendActionBar(Component.text("Aplicado com sucesso.", NamedTextColor.GREEN));
    }

    private boolean tryPlate(Player player, ItemStack gear) {
        if (!Activities.isArmor(gear.getType()) || gear.getType() == Material.WOLF_ARMOR) {
            player.sendActionBar(Component.text("O slot 2 precisa de uma armadura.",
                    NamedTextColor.RED));
            return false;
        }
        if (items.has(gear, items.platingKey)) {
            player.sendActionBar(Component.text("Essa peça já tem Blindagem de Diamante.",
                    NamedTextColor.RED));
            return false;
        }
        if (!hasEffect(player, Ability.Effect.PLATING_TABLE)) {
            return false;
        }
        ItemMeta meta = gear.getItemMeta();
        if (meta instanceof Damageable damageable) {
            int base = damageable.hasMaxDamage()
                    ? damageable.getMaxDamage() : gear.getType().getMaxDurability();
            if (base > 0) {
                damageable.setMaxDamage((int) Math.round(base * 1.10));
            }
        }
        gear.setItemMeta(meta);
        items.mark(gear, items.platingKey,
                "Blindagem de Diamante (+1 armadura, +10% durabilidade)",
                "Bônus ativo só para Armeiro nível 25.");
        return true;
    }

    private boolean tryToolTip(Player player, ItemStack gear) {
        if (!Activities.isTool(gear.getType()) && !Activities.isAxe(gear.getType())) {
            player.sendActionBar(Component.text("O slot 2 precisa de uma ferramenta.",
                    NamedTextColor.RED));
            return false;
        }
        if (items.has(gear, items.toolTipKey)) {
            player.sendActionBar(Component.text("Essa ferramenta já tem Ponta de Diamante.",
                    NamedTextColor.RED));
            return false;
        }
        if (!hasEffect(player, Ability.Effect.TOOL_BENCH)) {
            return false;
        }
        ItemMeta meta = gear.getItemMeta();
        if (meta instanceof Damageable damageable) {
            int base = damageable.hasMaxDamage()
                    ? damageable.getMaxDamage() : gear.getType().getMaxDurability();
            if (base > 0) {
                damageable.setMaxDamage((int) Math.round(base * 1.25));
            }
        }
        gear.setItemMeta(meta);
        items.mark(gear, items.toolTipKey,
                "Ponta de Diamante (+10% velocidade, +25% durabilidade)",
                "Bônus ativo só para Ferramenteiro nível 25.");
        return true;
    }

    private boolean tryTemper(Player player, ItemStack gear) {
        if (!Activities.isWeapon(gear.getType())) {
            player.sendActionBar(Component.text("O slot 2 precisa de uma arma.",
                    NamedTextColor.RED));
            return false;
        }
        if (items.has(gear, items.temperedKey)) {
            player.sendActionBar(Component.text("Essa arma já tem Têmpera.",
                    NamedTextColor.RED));
            return false;
        }
        if (!hasEffect(player, Ability.Effect.FORGE_TABLE)) {
            return false;
        }
        ItemMeta meta = gear.getItemMeta();
        if (meta instanceof Damageable damageable) {
            damageable.setDamage(0);
        }
        gear.setItemMeta(meta);
        items.mark(gear, items.temperedKey, "Têmpera (+1 dano corpo a corpo)",
                "Bônus ativo só para Ferreiro nível 25.");
        return true;
    }

    /* --------------------------------------------------------- periodic */

    private void tick() {
        long now = System.currentTimeMillis();
        Iterator<Map.Entry<AbilityBlock.Key, AbilityBlock>> it = blocks.entrySet().iterator();
        while (it.hasNext()) {
            AbilityBlock block = it.next().getValue();
            Location location = locationOf(block);
            if (!loaded(location)) {
                continue;
            }
            if (!actualBlock(block, location)) {
                it.remove();
                store.deleteAbilityBlock(block.key.world().toString(),
                        block.key.x(), block.key.y(), block.key.z());
                continue;
            }
            switch (block.kind) {
                case "tide_trap" -> tickTrap(block, now);
                case "watch_tower" -> fireTower(block, location);
                case "diamond_stable" -> {
                    if (now - block.lastCycle >= 60_000L) {
                        block.lastCycle = now;
                        runStable(block, location);
                    }
                }
                case "diamond_nursery" -> {
                    if (now - block.lastCycle >= 20_000L) {
                        block.lastCycle = now;
                        runNursery(block, location);
                    }
                }
                default -> {
                }
            }
        }
        updateOreGlow();
        refreshGearBuffs();
    }

    /** Whether the world still holds the base block of this ability. */
    private static boolean actualBlock(AbilityBlock block, Location location) {
        Material type = location.getBlock().getType();
        if ("mix_cauldron".equals(block.kind)) {
            return type == Material.CAULDRON || type == Material.WATER_CAULDRON
                    || type == Material.LAVA_CAULDRON || type == Material.POWDER_SNOW_CAULDRON;
        }
        if ("forge_table".equals(block.kind)) {
            return type == Material.ANVIL || type == Material.CHIPPED_ANVIL
                    || type == Material.DAMAGED_ANVIL;
        }
        ThirdAbilityItems.Def def = ThirdAbilityItems.def(block.kind);
        return def == null || type == def.base();
    }

    private void tickTrap(AbilityBlock block, long now) {
        if (block.captures >= TRAP_MAX) {
            return;
        }
        if (block.lastCycle <= 0) {
            block.lastCycle = now;
            return;
        }
        long intervals = (now - block.lastCycle) / TRAP_INTERVAL_MS;
        if (intervals <= 0) {
            return;
        }
        int add = (int) Math.min(TRAP_MAX - block.captures, intervals);
        block.captures += add;
        block.lastCycle += intervals * TRAP_INTERVAL_MS;
        save(block);
    }

    private void runStable(AbilityBlock block, Location location) {
        World world = location.getWorld();
        if (world == null) {
            return;
        }
        Location center = location.clone().add(0.5, 0.5, 0.5);
        boolean changed = false;
        java.util.Collection<Entity> nearby = world.getNearbyEntities(center, STABLE_RADIUS,
                STABLE_RADIUS, STABLE_RADIUS);
        int processed = 0;
        for (Entity entity : nearby) {
            if (processed >= 8) {
                break;
            }
            if (!(entity instanceof Animals animal)) {
                continue;
            }
            boolean acted = false;
            if (animal instanceof Sheep sheep && !sheep.isSheared()) {
                sheep.setSheared(true);
                ItemStack rest = block.addItem(new ItemStack(woolOf(sheep), 1));
                if (rest != null) {
                    sheep.setSheared(false);
                } else {
                    changed = true;
                    acted = true;
                }
            } else if (animal instanceof Chicken chicken && chicken.isAdult()
                    && ThreadLocalRandom.current().nextDouble() < 0.5) {
                if (block.addItem(new ItemStack(Material.EGG, 1)) == null) {
                    changed = true;
                    acted = true;
                }
            } else if (animal instanceof Cow cow && cow.isAdult()
                    && block.countMaterial(Material.BUCKET) > 0) {
                if (block.takeMaterial(Material.BUCKET, 1) == 1) {
                    if (block.addItem(new ItemStack(Material.MILK_BUCKET, 1)) == null) {
                        changed = true;
                        acted = true;
                    } else {
                        // Storage full: put the empty bucket back.
                        block.addItem(new ItemStack(Material.BUCKET, 1));
                    }
                }
            }
            if (animal.canBreed() && !animal.isLoveMode()) {
                if (animal instanceof Chicken) {
                    for (Material seed : List.of(Material.WHEAT_SEEDS, Material.BEETROOT_SEEDS,
                            Material.MELON_SEEDS, Material.PUMPKIN_SEEDS)) {
                        if (block.takeMaterial(seed, 1) == 1) {
                            animal.setLoveModeTicks(600);
                            changed = true;
                            acted = true;
                            break;
                        }
                    }
                } else if (block.takeMaterial(Material.WHEAT, 1) == 1) {
                    animal.setLoveModeTicks(600);
                    changed = true;
                    acted = true;
                }
            }
            if (acted) {
                processed++;
            }
        }
        // Honey: look for a full hive/nest near the stable.
        if (block.countMaterial(Material.GLASS_BOTTLE) > 0) {
            int radius = STABLE_RADIUS;
            outer:
            for (int dx = -radius; dx <= radius; dx++) {
                for (int dy = -4; dy <= 6; dy++) {
                    for (int dz = -radius; dz <= radius; dz++) {
                        Block candidate = world.getBlockAt(location.getBlockX() + dx,
                                location.getBlockY() + dy, location.getBlockZ() + dz);
                        if (!Activities.isHoneySource(candidate.getType())) {
                            continue;
                        }
                        if (!(candidate.getBlockData() instanceof Beehive hive)
                                || hive.getHoneyLevel() < 5) {
                            continue;
                        }
                        if (block.takeMaterial(Material.GLASS_BOTTLE, 1) != 1) {
                            break outer;
                        }
                        if (block.addItem(new ItemStack(Material.HONEY_BOTTLE, 1)) == null) {
                            hive.setHoneyLevel(0);
                            candidate.setBlockData(hive, false);
                            changed = true;
                        } else {
                            // Storage full: refund the bottle and leave the hive full.
                            block.addItem(new ItemStack(Material.GLASS_BOTTLE, 1));
                        }
                        break outer;
                    }
                }
            }
        }
        if (changed) {
            save(block);
            refreshViewers(block);
        }
    }

    private static Material woolOf(Sheep sheep) {
        try {
            return Material.valueOf(sheep.getColor().name() + "_WOOL");
        } catch (IllegalArgumentException e) {
            return Material.WHITE_WOOL;
        }
    }

    private void runNursery(AbilityBlock block, Location location) {
        World world = location.getWorld();
        if (world == null || block.inventory == null) {
            return;
        }
        boolean changed = false;
        ThreadLocalRandom random = ThreadLocalRandom.current();
        // Plant one sapling on a valid soil spot if storage has one.
        Material sapling = firstSapling(block);
        if (sapling != null) {
            for (int tries = 0; tries < 64; tries++) {
                int x = location.getBlockX() + random.nextInt(-NURSERY_RADIUS, NURSERY_RADIUS + 1);
                int y = location.getBlockY() + random.nextInt(-2, 5);
                int z = location.getBlockZ() + random.nextInt(-NURSERY_RADIUS, NURSERY_RADIUS + 1);
                if (y < world.getMinHeight() + 1 || y >= world.getMaxHeight() - 1) {
                    continue;
                }
                Block ground = world.getBlockAt(x, y, z);
                Block above = world.getBlockAt(x, y + 1, z);
                if (soil(ground.getType()) && above.getType().isAir()) {
                    above.setType(sapling, false);
                    block.takeMaterial(sapling, 1);
                    changed = true;
                    break;
                }
            }
        }
        // Bonemeal up to four existing saplings in the radius.
        int grown = 0;
        for (int tries = 0; tries < 96 && grown < 4; tries++) {
            int x = location.getBlockX() + random.nextInt(-NURSERY_RADIUS, NURSERY_RADIUS + 1);
            int y = location.getBlockY() + random.nextInt(-2, 6);
            int z = location.getBlockZ() + random.nextInt(-NURSERY_RADIUS, NURSERY_RADIUS + 1);
            Block candidate = world.getBlockAt(x, y, z);
            if (Tag.SAPLINGS.isTagged(candidate.getType())
                    && candidate.applyBoneMeal(BlockFace.UP)) {
                grown++;
            }
        }
        if (changed) {
            save(block);
            refreshViewers(block);
        }
    }

    private static Material firstSapling(AbilityBlock block) {
        for (ItemStack stack : block.inventory) {
            if (stack != null && Tag.SAPLINGS.isTagged(stack.getType())
                    && stack.getAmount() > 0) {
                return stack.getType();
            }
        }
        return null;
    }

    private static boolean soil(Material type) {
        return type == Material.DIRT || type == Material.GRASS_BLOCK
                || type == Material.PODZOL || type == Material.MYCELIUM
                || type == Material.ROOTED_DIRT || type == Material.MOSS_BLOCK
                || type == Material.COARSE_DIRT;
    }

    private void fireTower(AbilityBlock block, Location location) {
        if (!block.enabled || block.arrows <= 0) {
            return;
        }
        World world = location.getWorld();
        if (world == null) {
            return;
        }
        Location center = location.clone().add(0.5, 1.0, 0.5);
        Entity target = null;
        double best = TOWER_RADIUS * TOWER_RADIUS;
        for (Entity entity : world.getNearbyEntities(center, TOWER_RADIUS,
                TOWER_RADIUS, TOWER_RADIUS)) {
            if (entity instanceof Enemy) {
                double distance = entity.getLocation().distanceSquared(center);
                if (distance < best) {
                    target = entity;
                    best = distance;
                }
            } else if (block.targetPlayers && entity instanceof Player candidate
                    && !candidate.getUniqueId().equals(block.owner)
                    && candidate.getGameMode() != GameMode.CREATIVE
                    && candidate.getGameMode() != GameMode.SPECTATOR) {
                double distance = candidate.getLocation().distanceSquared(center);
                if (distance < best) {
                    target = candidate;
                    best = distance;
                }
            }
        }
        if (target == null) {
            return;
        }
        org.bukkit.util.Vector direction = target.getLocation().add(0, 1, 0).toVector()
                .subtract(center.toVector());
        if (direction.lengthSquared() < 0.01) {
            return;
        }
        Arrow arrow = world.spawnArrow(center, direction.normalize(), 1.6f, 0.5f);
        arrow.setPickupStatus(AbstractArrow.PickupStatus.DISALLOWED);
        arrow.setDamage(3.0);
        Player owner = Bukkit.getPlayer(block.owner);
        if (owner != null) {
            arrow.setShooter(owner);
        }
        block.arrows--;
        save(block);
        refreshViewers(block);
        world.playSound(center, Sound.ENTITY_ARROW_SHOOT, 1f, 1f);
    }

    private void refreshViewers(AbilityBlock block) {
        for (Player online : Bukkit.getOnlinePlayers()) {
            Inventory top = online.getOpenInventory().getTopInventory();
            if (top.getHolder() instanceof AbilityMenu menu
                    && menu.block.key.equals(block.key)) {
                if (menu.type == AbilityMenu.Type.STORAGE && block.inventory != null) {
                    for (int i = 0; i < block.inventory.length && i < menu.inventory.getSize(); i++) {
                        menu.inventory.setItem(i, block.inventory[i] == null
                                ? null : block.inventory[i].clone());
                    }
                } else if (menu.type == AbilityMenu.Type.TOWER) {
                    refreshTowerMenu(menu, block);
                } else if (menu.type == AbilityMenu.Type.GREENHOUSE) {
                    refreshGreenhouseMenu(menu, block);
                }
            }
        }
    }

    /* -------------------------------------------------------- ore glow */

    private void updateOreGlow() {
        for (Player player : Bukkit.getOnlinePlayers()) {
            List<BlockDisplay> old = oreGlow.remove(player.getUniqueId());
            if (old != null) {
                for (BlockDisplay display : old) {
                    if (display.isValid()) {
                        display.remove();
                    }
                }
            }
            ItemStack helmet = player.getInventory().getHelmet();
            if (!hasEffect(player, Ability.Effect.ORE_GLOW)
                    || helmet == null || helmet.getType().isAir()) {
                continue;
            }
            World world = player.getWorld();
            Location center = player.getLocation();
            int bx = center.getBlockX();
            int by = center.getBlockY();
            int bz = center.getBlockZ();
            List<BlockDisplay> spawned = new ArrayList<>();
            for (int dx = -ORE_RADIUS; dx <= ORE_RADIUS && spawned.size() < 96; dx++) {
                for (int dy = -ORE_RADIUS; dy <= ORE_RADIUS && spawned.size() < 96; dy++) {
                    for (int dz = -ORE_RADIUS; dz <= ORE_RADIUS && spawned.size() < 96; dz++) {
                        int x = bx + dx, y = by + dy, z = bz + dz;
                        if (!world.isChunkLoaded(x >> 4, z >> 4)) {
                            continue;
                        }
                        Block block = world.getBlockAt(x, y, z);
                        Material type = block.getType();
                        if (!type.name().endsWith("_ORE") && type != Material.ANCIENT_DEBRIS) {
                            continue;
                        }
                        Location at = new Location(world, x + 0.5, y + 0.5, z + 0.5);
                        BlockDisplay display = world.spawn(at, BlockDisplay.class, d -> {
                            d.setBlock(block.getBlockData());
                            d.setGlowing(true);
                            d.setPersistent(false);
                            d.setVisibleByDefault(false);
                            d.setShadowRadius(0f);
                        });
                        player.showEntity(plugin, display);
                        spawned.add(display);
                    }
                }
            }
            oreGlow.put(player.getUniqueId(), spawned);
        }
    }

    /* ------------------------------------------------------- gear buffs */

    private void refreshGearBuffs() {
        for (Player player : Bukkit.getOnlinePlayers()) {
            applyGearBuffs(player);
        }
    }

    private void applyGearBuffs(Player player) {
        clearGearBuffs(player);
        if (hasEffect(player, Ability.Effect.PLATING_TABLE)) {
            int pieces = 0;
            for (ItemStack armor : player.getInventory().getArmorContents()) {
                if (items.has(armor, items.platingKey)) {
                    pieces++;
                }
            }
            AttributeInstance armorAttr = player.getAttribute(Attribute.ARMOR);
            if (armorAttr != null && pieces > 0) {
                armorAttr.addModifier(new AttributeModifier(platingModKey, pieces,
                        AttributeModifier.Operation.ADD_NUMBER, EquipmentSlotGroup.ANY));
            }
        }
        ItemStack hand = player.getInventory().getItemInMainHand();
        if (hasEffect(player, Ability.Effect.TOOL_BENCH)
                && items.has(hand, items.toolTipKey)) {
            AttributeInstance speed = player.getAttribute(Attribute.BLOCK_BREAK_SPEED);
            if (speed != null) {
                speed.addModifier(new AttributeModifier(toolTipModKey, 0.10,
                        AttributeModifier.Operation.ADD_SCALAR, EquipmentSlotGroup.MAINHAND));
            }
        }
        if (hasEffect(player, Ability.Effect.FORGE_TABLE)
                && items.has(hand, items.temperedKey)) {
            AttributeInstance damage = player.getAttribute(Attribute.ATTACK_DAMAGE);
            if (damage != null) {
                damage.addModifier(new AttributeModifier(temperingModKey, 1.0,
                        AttributeModifier.Operation.ADD_NUMBER, EquipmentSlotGroup.MAINHAND));
            }
        }
    }

    private void clearGearBuffs(Player player) {
        removeModifier(player, Attribute.ARMOR, platingModKey);
        removeModifier(player, Attribute.BLOCK_BREAK_SPEED, toolTipModKey);
        removeModifier(player, Attribute.ATTACK_DAMAGE, temperingModKey);
    }

    private static void removeModifier(Player player, Attribute attribute, NamespacedKey key) {
        AttributeInstance instance = player.getAttribute(attribute);
        if (instance == null) {
            return;
        }
        for (AttributeModifier modifier : List.copyOf(instance.getModifiers())) {
            if (key.equals(modifier.getKey())) {
                instance.removeModifier(modifier);
            }
        }
    }

    @EventHandler
    public void onHeld(PlayerItemHeldEvent event) {
        applyGearBuffs(event.getPlayer());
    }

    @EventHandler
    public void onJoin(PlayerJoinEvent event) {
        applyGearBuffs(event.getPlayer());
    }

    @EventHandler
    public void onQuit(PlayerQuitEvent event) {
        Player player = event.getPlayer();
        List<BlockDisplay> displays = oreGlow.remove(player.getUniqueId());
        if (displays != null) {
            for (BlockDisplay display : displays) {
                if (display.isValid()) {
                    display.remove();
                }
            }
        }
        clearGearBuffs(player);
    }

    /* ------------------------------------------------------------ helpers */

    private static void give(Player player, ItemStack stack) {
        if (stack == null || stack.getType().isAir()) {
            return;
        }
        Map<Integer, ItemStack> leftover = player.getInventory().addItem(stack);
        for (ItemStack rest : leftover.values()) {
            player.getWorld().dropItemNaturally(player.getLocation(), rest);
        }
    }
}
