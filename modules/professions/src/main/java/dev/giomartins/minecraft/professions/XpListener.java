package dev.giomartins.minecraft.professions;

import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.Bukkit;
import org.bukkit.Material;
import org.bukkit.block.Block;
import org.bukkit.block.data.type.Beehive;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.entity.AbstractArrow;
import org.bukkit.entity.Cow;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Item;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Monster;
import org.bukkit.entity.Player;
import org.bukkit.entity.Sheep;
import org.bukkit.entity.Witch;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.block.Action;
import org.bukkit.event.block.BlockBreakEvent;
import org.bukkit.event.enchantment.EnchantItemEvent;
import org.bukkit.event.entity.EntityBreedEvent;
import org.bukkit.event.entity.EntityDamageByEntityEvent;
import org.bukkit.event.entity.EntityDamageEvent;
import org.bukkit.event.entity.EntityDeathEvent;
import org.bukkit.event.entity.EntityPickupItemEvent;
import org.bukkit.event.inventory.BrewEvent;
import org.bukkit.event.inventory.CraftItemEvent;
import org.bukkit.event.inventory.FurnaceExtractEvent;
import org.bukkit.event.inventory.InventoryClickEvent;
import org.bukkit.event.inventory.SmithItemEvent;
import org.bukkit.event.player.AsyncPlayerPreLoginEvent;
import org.bukkit.event.player.PlayerFishEvent;
import org.bukkit.event.player.PlayerInteractEntityEvent;
import org.bukkit.event.player.PlayerInteractEvent;
import org.bukkit.event.player.PlayerJoinEvent;
import org.bukkit.event.player.PlayerQuitEvent;
import org.bukkit.event.player.PlayerShearEntityEvent;
import org.bukkit.inventory.AnvilInventory;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.SmithingInventory;
import org.bukkit.inventory.SmithingTransformRecipe;

/**
 * The listener that turns the world into XP.
 *
 * <p>## Why this is separate from {@link AbilityEngine}
 *
 * <p>One class answers "how fast does the bar fill" and the other "what does the
 * full bar give you". They share most events, and that is fine: a listener
 * registered twice costs a dispatch, and merging them would put a probability
 * table in the same file as the curve. A bug in the vein mine must not be able
 * to change the XP rate.
 *
 * <p>## Why the listener only names ACTIVITIES
 *
 * <p>It never decides a number. It answers "what did the player do?" with an
 * {@link XpTable} key ({@code tronco}, {@code ferro_ouro}, {@code bigorna}) and
 * {@link Professions} decides whether that key belongs to the player's trade and
 * how much it pays. The admin can nerf a rate without touching this file.
 *
 * <p>{@code ignoreCancelled = true} everywhere: a block broken by WorldGuard, a
 * fish caught by a cancelled event or a furnace extraction in a protected area is
 * not the player working. Without it, a grief-protected region would be the
 * fastest way to level a profession.
 */
final class XpListener implements Listener {

    private final NdsProfessionsPlugin plugin;
    private final Professions professions;
    private final PlacedBlocks placed;
    private final BrewOwners brews;
    /** Last anvil result click per player, to swallow a double-click. */
    private final Map<UUID, Long> anvilAt = new ConcurrentHashMap<>();
    /**
     * Last smithing result click per player. A SEPARATE map from {@link #anvilAt}
     * on purpose: an anvil click and a smithing click are different gestures, and
     * sharing the 400 ms window meant upgrading a sword at the smithing table and
     * then repairing a pickaxe at the anvil within the same breath paid only one
     * of them. The guard exists to swallow the SECOND click of one gesture, not
     * to rate-limit the player.
     */
    private final Map<UUID, Long> smithAt = new ConcurrentHashMap<>();
    /**
     * Last milk/honey gesture per player. Both events fire once per hand and the
     * offhand pass is not a second bucket; the 400 ms window swallows the twin
     * of ONE gesture without rate-limiting the trade.
     */
    private final Map<UUID, Long> milkAt = new ConcurrentHashMap<>();
    private final Map<UUID, Long> honeyAt = new ConcurrentHashMap<>();

    XpListener(NdsProfessionsPlugin plugin, Professions professions, PlacedBlocks placed,
            BrewOwners brews) {
        this.plugin = plugin;
        this.professions = professions;
        this.placed = placed;
        this.brews = brews;
    }

    /**
     * Reads the row BEFORE the player reaches the world.
     *
     * <p>This event fires on an async thread, so the SQLite read stays off the
     * tick. With two thousand players reconnecting after a restart, loading on
     * {@code PlayerJoinEvent} meant two thousand seeks on the main thread.
     */
    @EventHandler(priority = EventPriority.MONITOR)
    public void onPreLogin(AsyncPlayerPreLoginEvent event) {
        professions.preload(event.getUniqueId(), event.getName());
    }

    /**
     * Confirms the row is in the cache on join. The pre-login event already
     * loaded it; this is the fallback for a server that skipped the earlier
     * stage (plugins reloaded between the two events).
     */
    @EventHandler(priority = EventPriority.MONITOR)
    public void onJoin(PlayerJoinEvent event) {
        Player player = event.getPlayer();
        professions.get(player.getUniqueId(), player.getName());
    }

    /** Writes and drops the row on quit — off-thread, never on the tick. */
    @EventHandler(priority = EventPriority.MONITOR)
    public void onQuit(PlayerQuitEvent event) {
        UUID uuid = event.getPlayer().getUniqueId();
        anvilAt.remove(uuid);
        smithAt.remove(uuid);
        milkAt.remove(uuid);
        honeyAt.remove(uuid);
        professions.forgetNudge(uuid);
        professions.unload(uuid);
    }

    /* --------------------------------------------------------------- blocks */

    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onBlockBreak(BlockBreakEvent event) {
        Player player = event.getPlayer();
        Block block = event.getBlock();
        Material type = block.getType();
        // A block a player placed is not world progress: place-and-break would
        // be an infinite XP farm (and the fastest way to level, not mining).
        boolean wasPlaced = placed.consume(block.getLocation());
        if (Activities.isCrop(type)) {
            // A CROP grows in place: the player plants an age-0 seed and comes
            // back to a ripe plant, so the location is in the placed set but the
            // harvest is real work (and an age-0 crop pays nothing anyway).
            // Melon/pumpkin are not Ageable: a PLACED one stays blocked, or one
            // pumpkin would pay forever.
            if (wasPlaced && !(block.getBlockData() instanceof org.bukkit.block.data.Ageable)) {
                return;
            }
            // An immature crop is a mistake, not a harvest: the Agricultor pays
            // for the produce, not for the sprout.
            if (Activities.isMature(block)) {
                professions.grant(player.getUniqueId(), player.getName(), "colheita");
            }
            return;
        }
        if (wasPlaced) {
            return;
        }
        if (Activities.isMushroom(type)) {
            professions.grant(player.getUniqueId(), player.getName(), "cogumelo");
            return;
        }
        String activity = Activities.blockActivity(type);
        if (activity != null) {
            professions.grant(player.getUniqueId(), player.getName(), activity);
        }
    }

    /* -------------------------------------------------------------- fishing */

    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onFish(PlayerFishEvent event) {
        if (event.getState() != PlayerFishEvent.State.CAUGHT_FISH) {
            return;
        }
        Player player = event.getPlayer();
        ItemStack caught = event.getCaught() instanceof Item item
                ? item.getItemStack() : null;
        professions.grant(player.getUniqueId(), player.getName(),
                Activities.fishActivity(caught));
    }

    /* --------------------------------------------------------------- combat */

    /**
     * Combat XP. The killer is read from the entity and not from the damager
     * event: a mob that dies of fire after the player hit it still counts, and
     * the death event is the only place that happens once.
     */
    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onEntityDeath(EntityDeathEvent event) {
        LivingEntity victim = event.getEntity();
        Player killer = victim.getKiller();
        if (killer == null) {
            return;
        }

        String animal = Activities.animalActivity(victim.getType());
        if (animal != null) {
            professions.grantFor(killer.getUniqueId(), killer.getName(),
                    "acougueiro", animal);
            return;
        }

        // The witch is the Overworld's brewing shop: glowstone, redstone, sugar,
        // spider eye, gunpowder. Before this row the Alquimista had no source of
        // XP that did not pass through the Nether.
        if (victim instanceof Witch) {
            professions.grantFor(killer.getUniqueId(), killer.getName(),
                    "alquimista", "bruxa");
        }

        if (victim instanceof Monster) {
            String dimension = Activities.dimensionActivity(
                    victim.getWorld().getEnvironment());
            String profession = rangedKill(victim) ? "flecheiro" : "cacador";
            professions.grantFor(killer.getUniqueId(), killer.getName(),
                    profession, dimension);
            // A player who HUNTS holding a weapon is also a Ferreiro working: the
            // trade owns "armas para combate", and a melee kill with a sword or
            // axe is the weapon doing its job. The row is pinned to the trade, so
            // a Cacador wielding a sword still earns only from the Cacador table.
            ItemStack hand = killer.getInventory().getItemInMainHand();
            if (!rangedKill(victim) && Activities.isWeapon(hand.getType())) {
                professions.grantFor(killer.getUniqueId(), killer.getName(),
                        "ferreiro", dimension);
            }
        }
    }

    /** True when the killing blow was a projectile the player shot. */
    private static boolean rangedKill(LivingEntity victim) {
        EntityDamageEvent last = victim.getLastDamageCause();
        return last instanceof EntityDamageByEntityEvent byEntity
                && byEntity.getDamager() instanceof AbstractArrow;
    }

    /* --------------------------------------------------------------- food */

    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onFurnaceExtract(FurnaceExtractEvent event) {
        if (!Activities.isFood(event.getItemType())) {
            return;
        }
        Player player = event.getPlayer();
        professions.grant(player.getUniqueId(), player.getName(), "forno");
    }

    /**
     * Crafting XP: the product decides the trade, not the recipe book.
     *
     * <p>Armour pays the Armeiro, the Ferreiro's craft band (weapons, the shield
     * and the arrows) pays the Ferreiro, tools the Ferramenteiro and edible
     * results the Cozinheiro. The tier is the material, which is exactly the
     * column of the owner's XP table. The key is pinned to the profession
     * because {@code ferro} exists in all three gear tables.
     *
     * <p>The Ferreiro branch asks {@link Activities#craftsForFerreiro} and not
     * {@code isWeapon}: a shield and an arrow are combat gear worth XP when
     * crafted, but they are not weapons of the hunt and must not reach the
     * kill and craft-ability paths.
     *
     * <p>## Why the batch factor
     *
     * <p>A shift-click on the result is ONE event for the whole batch. Paying
     * the recipe's single result made a stack of forty shovels pay one shovel:
     * the owner hit it and read "40 pás, nível 2". {@link #batchOf} counts the
     * units from the grid so every craft in the batch is paid.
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
        int batch = batchOf(event);
        for (Activities.Award award : Activities.craftAwards(type)) {
            professions.grantFor(player.getUniqueId(), player.getName(),
                    award.profession(), award.activityKey(), batch);
        }
    }

    /**
     * The number of crafts one event performed.
     *
     * <p>A plain click crafts one result. A shift-click is ONE event for the
     * whole batch, so the units have to be counted from the grid: the smallest
     * stack among the occupied slots, capped by the result's max stack. Reading
     * the grid is safe at MONITOR — {@code AbilityEngine.refundMatrix} already
     * does it and only the WRITE has to be deferred a tick.
     */
    private static int batchOf(CraftItemEvent event) {
        if (!event.isShiftClick()) {
            return 1;
        }
        ItemStack result = event.getRecipe().getResult();
        if (result == null || result.getType().isAir()) {
            return 1;
        }
        ItemStack[] matrix = event.getInventory().getMatrix();
        int[] counts = new int[matrix.length];
        for (int i = 0; i < matrix.length; i++) {
            ItemStack slot = matrix[i];
            counts[i] = slot == null || slot.getType().isAir() ? 0 : slot.getAmount();
        }
        return Activities.batchSize(counts);
    }

    /**
     * Smithing XP: the table that CRAFT never touched.
     *
     * <p>## Why a listener of its own
     *
     * <p>A netherite sword, axe, spear, pickaxe or chestplate is a
     * {@code smithing_transform}, and its result leaves from the SMITHING TABLE
     * through {@code SmithItemEvent}, not {@code CraftItemEvent}. Before this,
     * the single most expensive upgrade in a survival world paid NOTHING in every
     * trade — a player who spent four netherite ingots and a template ended the
     * session at the same level they started.
     *
     * <p>## Why only a TRANSFORM recipe, and only when the tier rises
     *
     * <p>The smithing table also applies ARMOUR TRIMS, and a trim is cosmetic:
     * a {@code SmithingTrimRecipe} turns a diamond chestplate into a different
     * diamond chestplate, and it can be reapplied with another material on the
     * same piece. Paying for the RESULT alone would have made a trim an infinite
     * XP farm — the exact shape of the old anvil bug. So the recipe has to be a
     * {@link SmithingTransformRecipe}, and the base item's tier has to be BELOW
     * the result's. A transform that does not raise the tier pays nothing.
     *
     * <p>The base item is read at CLICK time (before the table consumes it): one
     * tick later the slots are empty and the comparison would be impossible.
     *
     * <p>## Why the double-click guard is separate from the anvil's
     *
     * <p>This event is an {@link InventoryClickEvent}, so one physical upgrade can
     * arrive as more than one click (the second one finds an empty slot). Paying
     * both would double every upgrade. The result is read one tick later, like the
     * anvil: if the result slot still holds an item, the upgrade did not leave and
     * the profession is not paid.
     */
    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onSmith(SmithItemEvent event) {
        if (!(event.getWhoClicked() instanceof Player player)
                || !(event.getInventory() instanceof SmithingInventory smithing)) {
            return;
        }
        ItemStack result = smithing.getResult();
        if (result == null || result.getType().isAir()) {
            return;
        }
        // A trim is not an upgrade: it keeps the tier and repeats forever.
        if (!(smithing.getRecipe() instanceof SmithingTransformRecipe)) {
            return;
        }
        List<Activities.Award> awards = Activities.smithAwards(result.getType());
        if (awards.isEmpty()) {
            return;
        }
        // Only pay when the upgrade actually RAISED the tier. Comparing at click
        // time is the last moment the base item still exists.
        ItemStack base = smithing.getInputEquipment();
        int baseRank = base == null || base.getType().isAir()
                ? 0 : Activities.tierRank(base.getType());
        if (baseRank == 0 || Activities.tierRank(result.getType()) <= baseRank) {
            return;
        }
        UUID uuid = player.getUniqueId();
        long now = System.currentTimeMillis();
        Long last = smithAt.put(uuid, now);
        if (last != null && now - last < 400) {
            return;
        }
        String name = player.getName();
        Bukkit.getScheduler().runTask(plugin, () -> {
            ItemStack left;
            try {
                left = smithing.getResult();
            } catch (RuntimeException e) {
                return;
            }
            if (left != null && !left.getType().isAir()) {
                // The click was refused (full inventory, cancelled pickup): no
                // item left the table, so the work was not done.
                return;
            }
            for (Activities.Award award : awards) {
                professions.grantFor(uuid, name, award.profession(), award.activityKey());
            }
        });
    }

    /* ------------------------------------------------------------- alchemy */

    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onBrew(BrewEvent event) {
        // The API never names the brewer, so pay the player who worked THIS
        // stand (opened it or stacked the ingredient). No claim means no player
        // did the work — a hopper-fed stand pays nobody.
        UUID owner = brews.consumeOwner(event.getBlock().getLocation());
        Player brewer = owner == null ? null : Bukkit.getPlayer(owner);
        if (brewer == null) {
            return;
        }
        ItemStack ingredient = event.getContents().getIngredient();
        // One batch, several rows: the potion itself and the ingredient band.
        // The stand only starts with a valid ingredient, so the base row is
        // always deserved; an item the table does not know pays nothing.
        for (String activity : Activities.brewActivities(ingredient)) {
            professions.grant(brewer.getUniqueId(), brewer.getName(), activity);
        }
    }

    /* --------------------------------------------------------------- pastor */

    /**
     * Breeding pays the Pastor. {@code EntityBreedEvent} fires for every way
     * animals multiply, so the breeder has to be a player: a dispenser feeding
     * two cows is not someone raising livestock.
     */
    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onBreed(EntityBreedEvent event) {
        if (!(event.getBreeder() instanceof Player player)) {
            return;
        }
        professions.grant(player.getUniqueId(), player.getName(), "cria");
    }

    /**
     * Milking pays the Pastor, once per bucket. Both hands are accepted — a
     * bucket in the offhand milks in vanilla — but the event fires once per
     * hand, so the second pass must not pay a second time.
     */
    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onMilk(PlayerInteractEntityEvent event) {
        if (!(event.getRightClicked() instanceof Cow cow) || !cow.isAdult()) {
            return;
        }
        Player player = event.getPlayer();
        ItemStack hand = event.getHand() == EquipmentSlot.OFF_HAND
                ? player.getInventory().getItemInOffHand()
                : player.getInventory().getItemInMainHand();
        if (hand.getType() != Material.MILK_BUCKET) {
            return;
        }
        if (!once(player, milkAt)) {
            return;
        }
        professions.grant(player.getUniqueId(), player.getName(), "leite");
    }

    /* -------------------------------------------------------------- florista */

    /**
     * Harvesting a FULL hive pays the Florista. The block stays a hive: the
     * honey level is the vanilla cooldown that makes this a trip, not a farm.
     * A dispenser with bottles never fires this event, so automation pays
     * nobody — the trade is the walk to the bees.
     */
    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onHarvestHoney(PlayerInteractEvent event) {
        if (event.getAction() != Action.RIGHT_CLICK_BLOCK
                || event.getClickedBlock() == null
                || !Activities.isHoneySource(event.getClickedBlock().getType())) {
            return;
        }
        ItemStack item = event.getItem();
        if (item == null || (item.getType() != Material.GLASS_BOTTLE
                && item.getType() != Material.SHEARS)) {
            return;
        }
        if (!(event.getClickedBlock().getBlockData() instanceof Beehive hive)
                || hive.getHoneyLevel() < hive.getMaximumHoneyLevel()) {
            return;
        }
        Player player = event.getPlayer();
        // Both hands fire; the full hive is one harvest, so pay once.
        if (!once(player, honeyAt)) {
            return;
        }
        professions.grant(player.getUniqueId(), player.getName(), "mel");
    }

    /**
     * An egg laid by a chicken and picked up pays the Pastor. The owner guard
     * is the difference between a chicken coop and a dupe: an item a PLAYER
     * dropped carries them as owner, and dropping a stack of eggs to pick it up
     * again would be an XP farm.
     */
    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onPickup(EntityPickupItemEvent event) {
        if (!(event.getEntity() instanceof Player player)
                || event.getItem().getItemStack().getType() != Material.EGG
                || event.getItem().getOwner() != null) {
            return;
        }
        professions.grant(player.getUniqueId(), player.getName(), "ovo");
    }

    /* ---------------------------------------------------------- enchanting */

    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onEnchant(EnchantItemEvent event) {
        Player player = event.getEnchanter();
        professions.grant(player.getUniqueId(), player.getName(), "mesa");
    }

    /**
     * The anvil's XP is paid when the RESULT IS TAKEN, not when the preview is
     * drawn: {@code PrepareAnvilEvent} fires on every keystroke of the rename
     * box, and paying there would let a rename farm the profession.
     */
    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onAnvilResult(InventoryClickEvent event) {
        if (!(event.getWhoClicked() instanceof Player player)
                || event.getRawSlot() != 2
                || !(event.getClickedInventory() instanceof AnvilInventory anvil)) {
            return;
        }
        ItemStack result = anvil.getResult();
        if (result == null || result.getType().isAir()) {
            return;
        }
        UUID uuid = player.getUniqueId();
        long now = System.currentTimeMillis();
        Long last = anvilAt.put(uuid, now);
        if (last != null && now - last < 400) {
            // Two clicks in the same gesture: the second one did not take a
            // second item, so it must not pay a second time.
            return;
        }
        // The click is only a REQUEST. If the inventory is full (or another
        // plugin cancels the pickup) the result stays in the slot and no item
        // left the anvil; paying here was a repeatable XP farm.
        String name = player.getName();
        Bukkit.getScheduler().runTask(plugin, () -> {
            ItemStack left;
            try {
                left = anvil.getResult();
            } catch (RuntimeException e) {
                return;
            }
            if (left != null && !left.getType().isAir()) {
                return;
            }
            professions.grant(uuid, name, "bigorna");
        });
    }

    /* ------------------------------------------------------------ shearing */

    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onShear(PlayerShearEntityEvent event) {
        Entity entity = event.getEntity();
        if (!(entity instanceof Sheep)) {
            return;
        }
        Player player = event.getPlayer();
        professions.grant(player.getUniqueId(), player.getName(), "la");
    }

    /* ------------------------------------------------------------- helpers */

    /** True once per 400 ms window for this player — the twin of one gesture. */
    private static boolean once(Player player, Map<UUID, Long> at) {
        long now = System.currentTimeMillis();
        Long last = at.put(player.getUniqueId(), now);
        return last == null || now - last >= 400;
    }

}
