package dev.giomartins.minecraft.ndshearts;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.GameMode;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.Particle;
import org.bukkit.Sound;
import org.bukkit.World;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeInstance;
import org.bukkit.block.Block;
import org.bukkit.block.data.Ageable;
import org.bukkit.entity.Entity;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Monster;
import org.bukkit.entity.Player;
import org.bukkit.entity.Wolf;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.block.Action;
import org.bukkit.event.block.BlockBreakEvent;
import org.bukkit.event.entity.EntityDamageEvent;
import org.bukkit.event.entity.EntityShootBowEvent;
import org.bukkit.event.entity.EntityTargetLivingEntityEvent;
import org.bukkit.event.entity.FoodLevelChangeEvent;
import org.bukkit.event.entity.PlayerDeathEvent;
import org.bukkit.event.player.PlayerExpChangeEvent;
import org.bukkit.event.player.PlayerInteractEvent;
import org.bukkit.event.player.PlayerSwapHandItemsEvent;
import org.bukkit.event.player.PlayerToggleSneakEvent;
import org.bukkit.inventory.ItemStack;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;
import org.bukkit.util.Vector;

/**
 * The CODE passives — the ones no potion covers.
 *
 * <p>Climb walls, shoot without an arrow, feel no hunger, not be chased:
 * they are events and a task, not effects. Each one asks "who owns it?"
 * at the moment, so losing the heart turns off the ability at the same instant.
 *
 * <p>## The periodic task
 *
 * Every 3 ticks, only online players, and only those who have a passive that needs a
 * tick (climb, float on lava, aura). With 20 players it is noise — not a
 * second thread.
 *
 * <p>## Where the casts live
 *
 * Not here. A cast is the button (F on PC, 3 sneaks on mobile) and lives in {@link CastListener}; this
 * class is what the player does NOT press.
 */
final class PassiveListener implements Listener {

    private static final int[][] SIDES = {{1, 0}, {-1, 0}, {0, 1}, {0, -1}};
    private static final int AURA_RADIUS = 8;
    /** Up to how many wolves a single owner buffs per tick (pet anti-lag). */
    private static final int PACK_MAX = 8;

    private final NdsHeartsPlugin plugin;
    /** uuid -> is climbing a wall now (to cancel on releasing sneak). */
    private final Set<UUID> climbing = ConcurrentHashMap.newKeySet();

    PassiveListener(NdsHeartsPlugin plugin) {
        this.plugin = plugin;
    }

    void start() {
        Bukkit.getScheduler().runTaskTimer(plugin, this::tick, 40L, 3L);
    }

    /** Forgets the player's in-memory state (called on quit). */
    void forget(Player p) {
        climbing.remove(p.getUniqueId());
    }

    // ------------------------------------------------------------------ tarefa

    private void tick() {
        for (Player p : Bukkit.getOnlinePlayers()) {
            if (plugin.owns(p, "climb")) {
                climb(p);
            }
            if (plugin.owns(p, "lava_walker")) {
                floatLava(p);
            }
            if (plugin.owns(p, "group_speed")) {
                aura(p);
            }
            if (plugin.owns(p, "home_comfort")) {
                homeComfort(p);
            }
            if (plugin.owns(p, "second_wind")) {
                secondWind(p);
            }
            if (plugin.owns(p, "night_glide")) {
                nightGlide(p);
            }
            if (plugin.owns(p, "pack_howl")) {
                packAura(p);
            }
        }
    }

    /**
     * Harpoon: with low health, the body speeds up on its own.
     *
     * <p>Once per minute: below 4 hearts, Speed II for 5s. The cooldown
     * uses the same persisted table as casts, so relog does not give the effect back.
     */
    private void secondWind(Player p) {
        AttributeInstance max = p.getAttribute(Attribute.MAX_HEALTH);
        double cap = max != null ? max.getValue() : 20;
        if (p.getHealth() > cap * 0.2) {
            return;
        }
        long now = System.currentTimeMillis();
        String key = "passive:second_wind";
        if (plugin.store.cooldownReady(p.getUniqueId(), key) > now) {
            return;
        }
        plugin.store.setCooldown(p.getUniqueId(), key, now + 60_000L);
        p.addPotionEffect(new PotionEffect(PotionEffectType.SPEED, 100, 1, true, false, false));
        p.getWorld().playSound(p.getLocation(), Sound.ENTITY_PLAYER_BREATH, 0.8f, 1.4f);
        p.sendActionBar(Component.text("✦ Segundo fôlego!"));
    }

    /**
     * Phantom: at night, SNEAKING in the air, the body glides.
     *
     * <p>It is controlled falling, not flight: cuts vertical speed and pushes in the
     * direction of the gaze. Releasing sneak restores normal falling immediately — the
     * same contract as {@link #climb(Player)}, so the player is never left
     * "stuck" without understanding why. During the day it does nothing: the phantom burns.
     */
    private void nightGlide(Player p) {
        if (!p.isSneaking() || p.isOnGround() || p.isInWater()) {
            return;
        }
        long time = p.getWorld().getTime();
        boolean night = time >= 13000 && time <= 23000;
        if (!night) {
            return;
        }
        Vector v = p.getVelocity();
        if (v.getY() < -0.16) {
            v.setY(-0.16);
            p.setVelocity(v);
        }
        p.setFallDistance(0);
        Vector look = p.getLocation().getDirection().setY(0);
        if (look.lengthSquared() > 0.01) {
            p.setVelocity(p.getVelocity().add(look.normalize().multiply(0.08)));
        }
        if (Math.random() < 0.04) {
            p.getWorld().spawnParticle(Particle.ASH, p.getLocation().add(0, 1, 0),
                    2, 0.25, 0.2, 0.25, 0.01);
        }
    }

    /** Wolf: your tamed wolves nearby run along with you. */
    private void packAura(Player owner) {
        PotionEffect aura = new PotionEffect(PotionEffectType.SPEED, 60, 0,
                true, false, false);
        int boosted = 0;
        for (Entity entity : owner.getWorld().getNearbyEntities(owner.getLocation(),
                16, 8, 16)) {
            if (boosted >= PACK_MAX) {
                break;
            }
            if (!(entity instanceof Wolf wolf) || !wolf.isTamed()) {
                continue;
            }
            if (!owner.getUniqueId().equals(wolf.getOwnerUniqueId())) {
                continue;
            }
            boosted++;
            // Does not lower a stronger/longer Speed (e.g. the heart's howl).
            PotionEffect current = wolf.getPotionEffect(PotionEffectType.SPEED);
            if (current != null && (current.getAmplifier() > 0 || current.getDuration() > 40)) {
                continue;
            }
            wolf.addPotionEffect(aura);
        }
    }

    /**
     * Spider: climbs a wall while SNEAKING.
     *
     * <p>Without sneaking, touching the wall does nothing — climbing without asking was
     * pushing the player up on stairs, fences and house corners. Holding
     * sneak is the explicit request: released mid-wall, the impulse stops and
     * gravity takes over (the climb is cancelled, it does not stay "stuck").
     */
    private void climb(Player p) {
        if (!p.isSneaking()) {
            // Released sneak mid-wall: the climb is cancelled and the
            // body falls again immediately. Without this the last tick's impulse
            // kept rising half a block — the "stuck" the owner saw.
            if (climbing.remove(p.getUniqueId())) {
                Vector v = p.getVelocity();
                v.setY(Math.min(v.getY(), 0));
                p.setVelocity(v);
            }
            return;
        }
        Location l = p.getLocation();
        boolean touching = false;
        for (int[] side : SIDES) {
            if (l.clone().add(side[0], 0, side[1]).getBlock().getType().isSolid()
                    || l.clone().add(side[0], 1, side[1]).getBlock().getType().isSolid()) {
                touching = true;
                break;
            }
        }
        if (!touching) {
            if (climbing.remove(p.getUniqueId())) {
                Vector v = p.getVelocity();
                v.setY(Math.min(v.getY(), 0));
                p.setVelocity(v);
            }
            return;
        }
        climbing.add(p.getUniqueId());
        Vector v = p.getVelocity();
        v.setY(Math.max(v.getY(), 0.18));
        p.setVelocity(v);
        p.setFallDistance(0);
        if (Math.random() < 0.12) {
            p.getWorld().spawnParticle(Particle.CRIT, p.getLocation().add(0, 1, 0),
                    3, 0.25, 0.25, 0.25, 0.01);
        }
    }

    /**
     * Return: near your own bed, health recovers on its own.
     *
     * <p>It was supposed to be `saturation` here — except hunger is the ZOMBIE's passive, and two
     * hearts giving the same thing is the boring catalog that `ConfigCheck` exists
     * to prevent. Regeneration only at home fits the theme ("home pulls you back")
     * and does not step on anyone.
     */
    private void homeComfort(Player p) {
        Location home = p.getRespawnLocation();
        if (home == null || home.getWorld() != p.getWorld()) {
            return;
        }
        if (home.distanceSquared(p.getLocation()) > 64) {
            return;
        }
        AttributeInstance max = p.getAttribute(Attribute.MAX_HEALTH);
        if (max != null && p.getHealth() < max.getValue()) {
            p.addPotionEffect(new PotionEffect(PotionEffectType.REGENERATION, 60, 0, true, false, false));
        }
    }

    /** Strider: lava becomes hot water — floats instead of sinking. */
    private void floatLava(Player p) {
        if (p.getLocation().getBlock().getType() != Material.LAVA) {
            return;
        }
        Vector v = p.getVelocity();
        v.setY(Math.max(v.getY(), 0.12));
        p.setVelocity(v);
    }

    /** Allay: Speed for everyone within 8 blocks. */
    private void aura(Player owner) {
        PotionEffect speed = new PotionEffect(PotionEffectType.SPEED, 60, 0, true, false, false);
        double radius = (double) AURA_RADIUS * AURA_RADIUS;
        for (Player near : owner.getWorld().getPlayers()) {
            if (near.getLocation().distanceSquared(owner.getLocation()) > radius) {
                continue;
            }
            PotionEffect current = near.getPotionEffect(PotionEffectType.SPEED);
            if (current != null && (current.getAmplifier() > 0 || current.getDuration() > 40)) {
                continue;
            }
            near.addPotionEffect(speed);
        }
    }

    // ------------------------------------------------------------------ events

    /**
     * Gardener: harvesting a mature crop replants itself.
     *
     * <p>Without this the player harvests and is left with an empty block; with this the same
     * block comes back as a seed on the same tick. Only on mature {@code Ageable} —
     * planting on an empty block is not "replanting".
     */
    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onHarvest(BlockBreakEvent e) {
        Player p = e.getPlayer();
        if (!plugin.owns(p, "green_thumb") || e.getBlock().getType() == Material.AIR) {
            return;
        }
        Block b = e.getBlock();
        if (!(b.getBlockData() instanceof Ageable age) || age.getAge() < age.getMaximumAge()) {
            return;
        }
        Material crop = b.getType();
        if (!isReplantable(crop)) {
            return;
        }
        // One tick later: vanilla still has to process the drop and the state.
        Bukkit.getScheduler().runTask(plugin, () -> {
            if (b.getType() == Material.AIR) {
                b.setType(crop);
                if (b.getBlockData() instanceof Ageable fresh) {
                    fresh.setAge(0);
                    b.setBlockData(fresh);
                }
            }
        });
    }

    private static boolean isReplantable(Material crop) {
        return switch (crop) {
            case WHEAT, CARROTS, POTATOES, BEETROOTS, NETHER_WART, PUMPKIN_STEM,
                    MELON_STEM -> true;
            default -> false;
        };
    }

    /** Librarian: half again more experience. */
    @EventHandler(priority = EventPriority.HIGH, ignoreCancelled = true)
    public void onExp(PlayerExpChangeEvent e) {
        if (e.getAmount() > 0 && plugin.owns(e.getPlayer(), "scholar")) {
            e.setAmount(e.getAmount() + (e.getAmount() + 1) / 2);
        }
    }

    /**
     * Skeleton: shooting does not spend an arrow.
     *
     * <p>{@code setConsumeArrow} is an alias of {@code setConsumeItem} in 26.3
     * (same bytecode) — the consumption itself was already zeroed. What was missing is the case
     * the owner saw: **with no arrow at all** vanilla does not start the draw, and without
     * a draw this event never fires. See {@link #onDrawBow}.
     */
    @EventHandler(priority = EventPriority.HIGH, ignoreCancelled = true)
    public void onShoot(EntityShootBowEvent e) {
        if (!(e.getEntity() instanceof Player p) || !plugin.owns(p, "arrow_hoard")) {
            return;
        }
        e.setConsumeArrow(false);
    }

    /**
     * Skeleton: the bow never runs out of ammo.
     *
     * <p>Vanilla does not even start the draw when the inventory has no arrow, and without
     * a draw {@code EntityShootBowEvent} never fires — zeroing the
     * consumption of an arrow that does not exist does no good. So, on the click with the bow in hand,
     * if the quiver is empty, ONE arrow enters. Added to zero consumption, it
     * stays forever: it is a one-slot quiver, not an item per shot.
     */
    @EventHandler(priority = EventPriority.MONITOR)
    public void onDrawBow(PlayerInteractEvent e) {
        if (e.getAction() != Action.RIGHT_CLICK_AIR && e.getAction() != Action.RIGHT_CLICK_BLOCK) {
            return;
        }
        Player p = e.getPlayer();
        if (p.getGameMode() == GameMode.CREATIVE || !plugin.owns(p, "arrow_hoard")) {
            return;
        }
        if (p.getInventory().getItemInMainHand().getType() != Material.BOW
                && p.getInventory().getItemInOffHand().getType() != Material.BOW) {
            return;
        }
        if (p.getInventory().contains(Material.ARROW)
                || p.getInventory().contains(Material.TIPPED_ARROW)
                || p.getInventory().contains(Material.SPECTRAL_ARROW)) {
            return;
        }
        p.getInventory().addItem(new ItemStack(Material.ARROW));
    }

    /** Fox: monsters give up chasing you often. */
    @EventHandler(ignoreCancelled = true)
    public void onTarget(EntityTargetLivingEntityEvent e) {
        // Wolf: wild ones do not choose someone with the pack as prey.
        if (e.getTarget() instanceof Player hunted && e.getEntity() instanceof Wolf wolf
                && !wolf.isTamed() && plugin.owns(hunted, "pack_howl")) {
            e.setCancelled(true);
            return;
        }
        if (!(e.getTarget() instanceof Player p) || !(e.getEntity() instanceof Monster)) {
            return;
        }
        if (plugin.owns(p, "quiet_step") && Math.random() < 0.6) {
            e.setCancelled(true);
        }
    }

    @EventHandler(priority = EventPriority.HIGH, ignoreCancelled = true)
    public void onFood(FoodLevelChangeEvent e) {
        if (!(e.getEntity() instanceof Player p)) {
            return;
        }
        if (e.getFoodLevel() < p.getFoodLevel() && plugin.owns(p, "no_hunger")) {
            e.setCancelled(true);
        }
    }

    /**
     * Sentinel: a fatal hit, once per day, leaves 1 heart.
     *
     * <p>Runs at {@code LOWEST} — before any other plugin cancels or
     * reduces. If the incoming damage kills, it is cut to what is missing to
     * leave 1 HP. It is not "immune": the hit's damage still enters for half
     * health if health is greater than 2. The 24h cooldown uses the same
     * persisted table as casts.
     */
    @EventHandler(priority = EventPriority.LOWEST, ignoreCancelled = true)
    public void onLethal(EntityDamageEvent e) {
        if (!(e.getEntity() instanceof Player p) || !plugin.owns(p, "last_stand")) {
            return;
        }
        double after = p.getHealth() - e.getFinalDamage();
        if (after > 0) {
            return;
        }
        long now = System.currentTimeMillis();
        String key = "passive:last_stand";
        if (plugin.store.cooldownReady(p.getUniqueId(), key) > now) {
            return;
        }
        double keep = Math.min(1.0, p.getHealth());
        if (keep <= 0) {
            return;
        }
        // Cuts the damage to what is left to keep 1 HP. `Math.max(0, ...)`
        // because a hit with damage greater than the whole health cannot become
        // negative damage.
        e.setDamage(Math.max(0, p.getHealth() - keep));
        plugin.store.setCooldown(p.getUniqueId(), key, now + 86_400_000L);
        p.getWorld().playSound(p.getLocation(), Sound.ITEM_TOTEM_USE, 1f, 1f);
        p.getWorld().spawnParticle(Particle.TOTEM_OF_UNDYING, p.getLocation().add(0, 1, 0),
                40, 0.5, 1.0, 0.5, 0.2);
        p.sendActionBar(Component.text("✦ Último suspiro!"));
    }

    /**
     * Engineer: explosions do not hurt.
     *
     * <p>Only {@code ENTITY_EXPLOSION} and {@code BLOCK_EXPLOSION}. Damage to the ground
     * still happens — what the player does not feel is the damage.
     */
    private boolean immuneToExplosion(EntityDamageEvent.DamageCause cause) {
        return cause == EntityDamageEvent.DamageCause.ENTITY_EXPLOSION
                || cause == EntityDamageEvent.DamageCause.BLOCK_EXPLOSION;
    }

    @EventHandler(priority = EventPriority.HIGH, ignoreCancelled = true)
    public void onDamage(EntityDamageEvent e) {
        if (!(e.getEntity() instanceof Player p)) {
            return;
        }
        EntityDamageEvent.DamageCause cause = e.getCause();

        if (plugin.owns(p, "demolition") && immuneToExplosion(cause)) {
            e.setCancelled(true);
            return;
        }

        // Dragon: its OWN breath does not hurt the heart owner. The cloud is born
        // with `setSource(p)`, so "my cloud" is comparing who caused the damage
        // with who took it. A real dragon's breath still hurts: there who
        // causes it is the dragon entity, not the player.
        if (cause == EntityDamageEvent.DamageCause.DRAGON_BREATH && ownsCast(p, "wing")
                && e.getDamageSource().getCausingEntity() != null
                && e.getDamageSource().getCausingEntity().getUniqueId().equals(p.getUniqueId())) {
            e.setCancelled(true);
            return;
        }

        if (cause == EntityDamageEvent.DamageCause.FALL && plugin.owns(p, "feather_boots")) {
            e.setCancelled(true);
            p.getWorld().spawnParticle(Particle.CLOUD, p.getLocation(), 8, 0.3, 0.1, 0.3, 0.02);
            return;
        }
        if ((cause == EntityDamageEvent.DamageCause.POISON
                || cause == EntityDamageEvent.DamageCause.WITHER)
                && plugin.owns(p, "slow_blood")) {
            e.setCancelled(true);
            return;
        }
        if ((cause == EntityDamageEvent.DamageCause.LAVA
                || cause == EntityDamageEvent.DamageCause.FIRE
                || cause == EntityDamageEvent.DamageCause.FIRE_TICK
                || cause == EntityDamageEvent.DamageCause.HOT_FLOOR)
                && plugin.owns(p, "lava_walker")) {
            e.setCancelled(true);
            return;
        }
        if (cause == EntityDamageEvent.DamageCause.PROJECTILE && plugin.owns(p, "web_sense")
                && Math.random() < 0.25) {
            e.setCancelled(true);
            p.sendActionBar(Component.text("Desvio!"));
            p.getWorld().playSound(p.getLocation(), Sound.ENTITY_ENDERMAN_TELEPORT, 0.6f, 1.6f);
            p.getWorld().spawnParticle(Particle.SMOKE, p.getLocation().add(0, 1, 0),
                    10, 0.3, 0.4, 0.3, 0.02);
            return;
        }
        // No knockback: the velocity from BEFORE the hit returns on the next tick.
        if (plugin.owns(p, "no_knockback") && knocks(cause)) {
            Vector before = p.getVelocity().clone();
            Bukkit.getScheduler().runTask(plugin, () -> {
                if (p.isOnline()) {
                    p.setVelocity(before);
                }
            });
        }
    }

    private static boolean knocks(EntityDamageEvent.DamageCause cause) {
        return cause == EntityDamageEvent.DamageCause.ENTITY_ATTACK
                || cause == EntityDamageEvent.DamageCause.ENTITY_SWEEP_ATTACK
                || cause == EntityDamageEvent.DamageCause.PROJECTILE;
    }

    /** Creeper: explodes on death — damage around, ground intact. */
    @EventHandler(priority = EventPriority.NORMAL)
    public void onDeath(PlayerDeathEvent e) {
        Player p = e.getEntity();
        if (!plugin.owns(p, "explosive_end")) {
            return;
        }
        Location at = p.getLocation();
        World w = at.getWorld();
        w.spawnParticle(Particle.EXPLOSION_EMITTER, at, 1);
        w.playSound(at, Sound.ENTITY_GENERIC_EXPLODE, 1.2f, 0.7f);
        for (Entity entity : w.getNearbyEntities(at, 4, 3, 4)) {
            if (!(entity instanceof LivingEntity living)
                    || living.getUniqueId().equals(p.getUniqueId())) {
                continue;
            }
            double distance = living.getLocation().distance(at);
            living.damage(Math.max(1.0, 8.0 - distance * 1.6));
        }
    }

    /**
     * PC trigger: the F key (swap hands).
     *
     * <p>Bedrock players are ignored here on purpose. They do not have F, and their
     * client sends this packet in situations that are not a button — for example
     * `/geyser offhand`. Letting it through would make the cast fire
     * when someone just wanted to swap the item in their hand.
     *
     * <p>The event is only cancelled when a heart REALLY fires: cancelling
     * always would take normal hand swapping away from the player. On cooldown, the swap
     * happens and the action bar only says how long is left.
     */
    @EventHandler(priority = EventPriority.HIGH)
    public void onSwapHands(PlayerSwapHandItemsEvent e) {
        Player p = e.getPlayer();
        if (CastListener.isBedrock(p) || !plugin.cast.hasCast(p)) {
            return;
        }
        if (plugin.cast.trigger(p)) {
            e.setCancelled(true);
        }
    }

    /**
     * Bedrock trigger: 3 sneaks.
     *
     * <p>It is not an aesthetic choice — stable Bedrock has no control that sends
     * the swap-hand packet (the button arrives in 26.70, scheduled for release
     * in 2027). Sneaking is the only control that exists on every device, so
     * that is what remains for mobile players.
     *
     * <p>Java does not enter here: on PC shift is used all the time in building,
     * and three accidental taps should not spend a 45s cooldown.
     */
    @EventHandler
    public void onSneak(PlayerToggleSneakEvent e) {
        if (!e.isSneaking()) {
            return;
        }
        Player p = e.getPlayer();
        if (!CastListener.isBedrock(p) || !plugin.cast.hasCast(p)) {
            return;
        }
        if (plugin.cast.registerSneak(p)) {
            plugin.cast.trigger(p);
        }
    }

    // ------------------------------------------------------------------ ownership

    /** Does the player have an ACTIVE heart whose CAST is {@code cast}? */
    private boolean ownsCast(Player p, String cast) {
        for (String kind : plugin.activeKinds(p.getUniqueId())) {
            Heart h = plugin.catalog.get(kind);
            if (h != null && cast.equals(h.cast())) {
                return true;
            }
        }
        return false;
    }
}
