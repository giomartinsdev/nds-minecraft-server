package dev.giomartins.minecraft.ndscommon;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.Random;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;
import org.bukkit.Bukkit;
import org.bukkit.GameMode;
import org.bukkit.Input;
import org.bukkit.Location;
import org.bukkit.Particle;
import org.bukkit.Sound;
import org.bukkit.World;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeInstance;
import org.bukkit.entity.AbstractHorse;
import org.bukkit.entity.Bee;
import org.bukkit.entity.Entity;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Mob;
import org.bukkit.entity.Monster;
import org.bukkit.entity.Phantom;
import org.bukkit.entity.Player;
import org.bukkit.entity.Sittable;
import org.bukkit.entity.Tameable;
import org.bukkit.entity.Wolf;
import org.bukkit.inventory.ItemStack;
import org.bukkit.persistence.PersistentDataContainer;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;
import org.bukkit.scheduler.BukkitTask;
import org.bukkit.util.Vector;

/**
 * The state of a ridden mount: attributes, saddle, stamina and passives.
 *
 * <p>## Why the session lives in memory
 *
 * <p>It is derived: entity + passenger + saddle + the active config. Nothing
 * here needs to survive a restart — and storing it on disk would create a second
 * truth that the next boot would have to reconcile with the world. What NEEDS to
 * survive (owner and saddle of non-horse mounts) lives in the entity's PDC.
 *
 * <p>## Why attributes are always restored
 *
 * <p>Speed and jump are mob attributes, not the plugin's. Multiplying without
 * keeping the base would leave the horse fast forever after a crash. The
 * base is stored in the PDC before the first buff and removed on dismount; a boot
 * that finds the mark knows the current value may be buffed and restores it to the
 * base.
 */
public final class Mounts {

    private static final LegacyComponentSerializer LEGACY =
            LegacyComponentSerializer.legacyAmpersand();

    private final NdsCommonPlugin plugin;
    private final Items items;
    private final Random random = new Random();

    private final Map<UUID, Session> sessions = new ConcurrentHashMap<>();
    private final Map<UUID, Long> lastTameAttempt = new ConcurrentHashMap<>();
    private final Map<UUID, Long> lastAtropelo = new ConcurrentHashMap<>();

    private volatile Settings settings;
    private BukkitTask task;

    public Mounts(NdsCommonPlugin plugin, Settings settings) {
        this.plugin = plugin;
        this.items = plugin.items();
        this.settings = settings;
    }

    public void setSettings(Settings settings) {
        this.settings = settings;
    }

    public Settings settings() {
        return settings;
    }

    public boolean isMounted(Player player) {
        return sessions.containsKey(player.getUniqueId());
    }

    /* ------------------------------------------------------------ lifecycle */

    public void startTask() {
        stopTask();
        // 1 tick: flight needs correcting every tick so it does not "slip".
        task = Bukkit.getScheduler().runTaskTimer(plugin, this::tick, 1L, 1L);
    }

    public void stopTask() {
        if (task != null) {
            task.cancel();
            task = null;
        }
    }

    public void shutdown() {
        stopTask();
        for (UUID playerId : List.copyOf(sessions.keySet())) {
            stop(playerId, false);
        }
    }

    /* --------------------------------------------------------- interaction */

    /**
     * Right-click on an entity. Returns {@code true} when the plugin
     * handled the event (and the listener should cancel vanilla).
     */
    public boolean interact(Player player, Entity entity, MountType type, ItemStack hand) {
        SaddleKind handSaddle = items.saddleOf(hand);
        UUID owner = ownerOf(entity);
        boolean tamed = isTamed(entity, type);

        if (!tamed) {
            if (handSaddle != SaddleKind.NONE) {
                message(player, "&eDome a montaria antes de colocar a sela.");
                return true;
            }
            if (acceptsTamingItem(type, hand)) {
                attemptTame(player, entity, type, hand);
                return true;
            }
            // Another item: let vanilla (food, breeding) happen.
            return false;
        }

        if (owner == null) {
            // Mob tamed by vanilla without an owner in the PDC: the real owner is the
            // AnimalTamer. If the player is the owner, store the mark that the
            // next clicks will read.
            if (entity instanceof Tameable tameable
                    && player.getUniqueId().equals(tameable.getOwnerUniqueId())) {
                claim(entity, player);
                owner = player.getUniqueId();
            }
        }

        if (owner == null || !owner.equals(player.getUniqueId())) {
            message(player, "&cEssa montaria pertence a outro jogador.");
            return true;
        }

        if (handSaddle != SaddleKind.NONE) {
            equipSaddle(player, entity, type, hand);
            return true;
        }
        if (player.isSneaking() && isEmpty(hand)) {
            removeSaddle(player, entity, type);
            return true;
        }
        if (isEmpty(hand)) {
            mount(player, entity, type);
            return true;
        }
        // Food in hand for an already tamed mob: let vanilla (breed, heal) happen.
        return false;
    }

    private boolean acceptsTamingItem(MountType type, ItemStack hand) {
        if (hand == null || hand.getType().isAir()) {
            return false;
        }
        String custom = items.idOf(hand);
        if (custom != null && type.acceptsGoldenItem(custom)) {
            return true;
        }
        return type.acceptsBaseItem(hand.getType());
    }

    /* ------------------------------------------------------------- doma */

    private void attemptTame(Player player, Entity entity, MountType type, ItemStack hand) {
        long now = System.currentTimeMillis();
        long cooldown = Math.max(0, settings.cooldownMs());
        Long previous = lastTameAttempt.get(player.getUniqueId());
        if (previous != null && now - previous < cooldown) {
            actionBar(player, "&7Calma... a montaria precisa de um instante.");
            return;
        }
        lastTameAttempt.put(player.getUniqueId(), now);

        boolean golden = type.acceptsGoldenItem(items.idOf(hand));
        double chance = settings.chance(type, golden);
        boolean success = random.nextDouble() * 100.0 < chance;
        consume(player, hand);

        Location at = entity.getLocation().add(0, 1, 0);
        if (success) {
            claim(entity, player);
            entity.getWorld().spawnParticle(Particle.HEART, at, 8, 0.4, 0.4, 0.4, 0.01);
            entity.getWorld().playSound(at, Sound.ENTITY_PLAYER_LEVELUP, 0.8f, 1.2f);
            message(player, "&aVocê domou " + article(type) + "&a! &7Agora coloque uma sela e monte.");
        } else {
            entity.getWorld().spawnParticle(Particle.SMOKE, at, 6, 0.3, 0.3, 0.3, 0.01);
            entity.getWorld().playSound(at, Sound.ENTITY_VILLAGER_NO, 0.7f, 1.0f);
            actionBar(player, "&7A " + type.displayName().toLowerCase()
                    + " ainda não confia em você. &8(" + format(chance) + "%)");
        }
    }

    private void claim(Entity entity, Player player) {
        PDC(entity).set(items.ownerKey(), PersistentDataType.STRING,
                player.getUniqueId().toString());
        if (entity instanceof Tameable tameable) {
            tameable.setTamed(true);
            tameable.setOwner(player);
        }
        if (entity instanceof Wolf wolf) {
            wolf.setAngry(false);
            wolf.setSitting(true);
        }
        if (entity instanceof Bee bee) {
            bee.setAnger(0);
        }
        if (entity instanceof Phantom phantom) {
            phantom.setTarget(null);
            phantom.setAware(false);
            // The sun is applied by our tick: vanilla burn would kill the mob
            // without the player understanding that it is the mount rule.
            phantom.setShouldBurnInDay(false);
        }
    }

    private UUID ownerOf(Entity entity) {
        String raw = PDC(entity).get(items.ownerKey(), PersistentDataType.STRING);
        if (raw != null) {
            try {
                return UUID.fromString(raw);
            } catch (IllegalArgumentException ignored) {
                // Corrupted PDC falls back to the vanilla owner below.
            }
        }
        if (entity instanceof Tameable tameable) {
            return tameable.getOwnerUniqueId();
        }
        return null;
    }

    private boolean isTamed(Entity entity, MountType type) {
        if (ownerOf(entity) != null) {
            return true;
        }
        return entity instanceof Tameable tameable && tameable.isTamed();
    }

    /* ------------------------------------------------------------- sela */

    private void equipSaddle(Player player, Entity entity, MountType type, ItemStack hand) {
        SaddleKind kind = items.saddleOf(hand);
        if (kind == SaddleKind.NONE) {
            return;
        }
        if (type == MountType.HORSE && entity instanceof AbstractHorse horse) {
            ItemStack current = horse.getInventory().getSaddle();
            if (current != null && !current.getType().isAir()) {
                message(player, "&eEsta montaria já tem sela. Agache e clique com a mão vazia para trocar.");
                return;
            }
            horse.getInventory().setSaddle(hand.asOne());
            consume(player, hand);
            entity.getWorld().playSound(entity.getLocation(), Sound.ENTITY_HORSE_SADDLE, 0.9f, 1.0f);
            message(player, saddleName(kind) + " &aequipada.");
            return;
        }

        String current = PDC(entity).get(items.saddleKey(), PersistentDataType.STRING);
        if (current != null) {
            message(player, "&eEsta montaria já tem sela. Agache e clique com a mão vazia para trocar.");
            return;
        }
        PDC(entity).set(items.saddleKey(), PersistentDataType.STRING, kind.id());
        consume(player, hand);
        entity.getWorld().playSound(entity.getLocation(), Sound.ITEM_ARMOR_EQUIP_LEATHER, 0.9f, 1.0f);
        message(player, saddleName(kind) + " &aequipada.");
    }

    private void removeSaddle(Player player, Entity entity, MountType type) {
        SaddleKind kind = saddleOf(entity, type);
        if (kind == SaddleKind.NONE) {
            message(player, "&7Esta montaria não tem sela.");
            return;
        }
        ItemStack removed = items.saddleItem(kind);
        if (type == MountType.HORSE && entity instanceof AbstractHorse horse) {
            horse.getInventory().setSaddle(null);
        } else {
            PDC(entity).remove(items.saddleKey());
        }
        give(player, removed);
        entity.getWorld().playSound(entity.getLocation(), Sound.ENTITY_ITEM_PICKUP, 0.7f, 1.0f);
        message(player, saddleName(kind) + " &7removida.");
    }

    /** The saddle in use: the horse's inventory one or the PDC mark. */
    public SaddleKind saddleOf(Entity entity, MountType type) {
        if (type == MountType.HORSE && entity instanceof AbstractHorse horse) {
            return items.saddleOf(horse.getInventory().getSaddle());
        }
        String raw = PDC(entity).get(items.saddleKey(), PersistentDataType.STRING);
        return SaddleKind.byId(raw);
    }

    private boolean hasSaddle(Entity entity, MountType type) {
        return saddleOf(entity, type) != SaddleKind.NONE;
    }

    /* ----------------------------------------------------------- montar */

    private void mount(Player player, Entity entity, MountType type) {
        if (!hasSaddle(entity, type)) {
            message(player, "&eColoque uma sela antes de montar.");
            return;
        }
        if (player.getVehicle() != null) {
            message(player, "&eVocê já está montado.");
            return;
        }
        if (!entity.getPassengers().isEmpty()) {
            message(player, "&eEssa montaria já está ocupada.");
            return;
        }
        if (!entity.addPassenger(player)) {
            message(player, "&cNão consegui montar agora. Tente de novo.");
            return;
        }
        start(player, entity, type);
    }

    public void start(Player player, Entity entity, MountType type) {
        stop(player.getUniqueId(), false);
        Session session = new Session(player.getUniqueId(), entity.getUniqueId(), type);
        session.saddle = saddleOf(entity, type);
        session.stamina = maxStamina(session);
        session.maxStamina = session.stamina;

        saveAndApply(session, entity, true);
        if (entity instanceof Mob mob) {
            session.wasAware = mob.isAware();
            mob.setAware(false);
        }
        if (entity instanceof LivingEntity living) {
            living.setAI(false);
        }
        if (type.flying()) {
            session.hadGravity = entity.hasGravity();
            entity.setGravity(false);
        }
        sessions.put(player.getUniqueId(), session);
        actionBar(player, "&6" + saddleName(session.saddle) + " &8• &f"
                + type.ability() + " &8• &a" + type.displayName());
    }

    /** Ends the session of whoever is riding THIS entity (death, removal). */
    public void stopForMount(UUID mountId) {
        for (Session session : List.copyOf(sessions.values())) {
            if (session.mountId.equals(mountId)) {
                stop(session.playerId, false);
            }
        }
    }

    /** {@code true} for an entity that has already been tamed by this plugin. */
    public boolean isTamedMount(Entity entity) {
        return MountType.of(entity) != null && isTamed(entity, MountType.of(entity));
    }

    public void stop(UUID playerId, boolean dismount) {
        Session session = sessions.remove(playerId);
        if (session == null) {
            return;
        }
        Entity entity = Bukkit.getEntity(session.mountId);
        if (entity != null && entity.isValid()) {
            restore(session, entity);
            if (dismount) {
                Player player = Bukkit.getPlayer(playerId);
                if (player != null && entity.getPassengers().contains(player)) {
                    entity.removePassenger(player);
                }
            }
        }
    }

    private void restore(Session session, Entity entity) {
        PersistentDataContainer pdc = PDC(entity);
        if (entity instanceof LivingEntity living) {
            AttributeInstance speed = living.getAttribute(Attribute.MOVEMENT_SPEED);
            Double base = pdc.get(items.baseSpeedKey(), PersistentDataType.DOUBLE);
            if (speed != null && base != null) {
                speed.setBaseValue(base);
                pdc.remove(items.baseSpeedKey());
            }
            living.setAI(true);
        }
        if (entity instanceof AbstractHorse horse) {
            Double jump = pdc.get(items.baseJumpKey(), PersistentDataType.DOUBLE);
            if (jump != null) {
                horse.setJumpStrength(jump);
                pdc.remove(items.baseJumpKey());
            }
        }
        if (entity instanceof Mob mob) {
            // A tamed Phantom stays `aware=false` forever: it cannot
            // attack the owner even when nobody is riding it.
            mob.setAware(session.type == MountType.PHANTOM ? false : session.wasAware);
        }
        if (session.type.flying()) {
            entity.setGravity(session.hadGravity);
        }
    }

    /* ----------------------------------------------------------- tick */

    private void tick() {
        if (sessions.isEmpty()) {
            return;
        }
        long now = System.currentTimeMillis();
        for (UUID playerId : List.copyOf(sessions.keySet())) {
            Session session = sessions.get(playerId);
            if (session == null) {
                continue;
            }
            Player player = Bukkit.getPlayer(playerId);
            Entity entity = Bukkit.getEntity(session.mountId);
            if (player == null || !player.isOnline() || entity == null || !entity.isValid()
                    || !entity.getPassengers().contains(player)) {
                stop(playerId, false);
                continue;
            }
            session.ticks++;
            if (session.ticks % 20 == 0) {
                SaddleKind current = saddleOf(entity, session.type);
                if (current != session.saddle) {
                    session.saddle = current;
                    if (current == SaddleKind.NONE) {
                        message(player, "&eA sela saiu: desmontando.");
                        stop(playerId, true);
                        continue;
                    }
                    saveAndApply(session, entity, false);
                }
                applyMovement(session, entity);
            }
            tickStamina(session, player, entity);
            if (session.type.flying()) {
                tickFlight(session, player, entity);
            } else if (session.type == MountType.CHICKEN) {
                tickChicken(session, player, entity);
            }
            if (session.ticks % 20 == 0) {
                tickAbility(session, player, entity);
            }
            if (session.type.flying() && session.ticks % 5 == 0) {
                actionBar(player, staminaBar(session));
            } else if (!session.type.flying() && session.ticks % 60 == 0) {
                actionBar(player, "&6" + saddleName(session.saddle) + " &8• &f"
                        + session.type.ability());
            }
        }
        if (now % 20 == 0) {
            lastTameAttempt.entrySet().removeIf(e -> now - e.getValue() > 60_000L);
            lastAtropelo.entrySet().removeIf(e -> now - e.getValue() > 5_000L);
        }
    }

    private void tickStamina(Session session, Player player, Entity entity) {
        if (!session.type.flying()) {
            return;
        }
        Input input = input(player);
        boolean ascend = input != null && input.isJump() && !session.exhausted;
        boolean moving = input != null
                && (input.isForward() || input.isBackward() || input.isLeft() || input.isRight());
        double drain = ascend ? settings.stamina("drain-ascend")
                : moving ? settings.stamina("drain-moving")
                : settings.stamina("drain-idle");
        session.stamina = Math.max(0, session.stamina - drain);
        if (session.stamina <= 0) {
            session.exhausted = true;
        }
        if (session.exhausted && (entity.isOnGround() || entity.isInWater())) {
            session.stamina = Math.min(session.maxStamina,
                    session.stamina + settings.stamina("regen-ground"));
            if (session.stamina >= session.maxStamina * settings.stamina("regen-threshold")) {
                session.exhausted = false;
            }
        }
    }

    private void tickFlight(Session session, Player player, Entity entity) {
        Input input = input(player);
        float yaw = player.getLocation().getYaw();
        double yawRad = Math.toRadians(yaw);
        Vector forward = new Vector(-Math.sin(yawRad), 0, Math.cos(yawRad));
        Vector right = new Vector(-Math.cos(yawRad), 0, -Math.sin(yawRad));

        double f = input == null ? 0 : (input.isForward() ? 1 : 0) - (input.isBackward() ? 1 : 0);
        double r = input == null ? 0 : (input.isRight() ? 1 : 0) - (input.isLeft() ? 1 : 0);
        Vector direction = forward.multiply(f).add(right.multiply(r));
        if (direction.lengthSquared() > 1) {
            direction.normalize();
        }
        double base = session.type == MountType.BEE
                ? settings.movement("bee-flight")
                : settings.movement("phantom-flight");
        double speed = base * settings.saddle(session.saddle).speed();
        Vector velocity = direction.multiply(speed);

        boolean ascend = input != null && input.isJump() && !session.exhausted;
        boolean descend = input != null && input.isSneak();
        if (ascend) {
            velocity.setY(speed * 0.9);
        } else if (descend) {
            velocity.setY(-speed * 0.9);
        } else if (session.exhausted) {
            velocity.setY(-0.08);
        } else {
            velocity.setY(0);
        }
        entity.setVelocity(velocity);
        entity.setRotation(yaw, 0);
        if (session.type == MountType.PHANTOM) {
            entity.getWorld().spawnParticle(Particle.SMOKE, entity.getLocation(), 1, 0.2, 0.2, 0.2, 0);
        }
    }

    private void tickChicken(Session session, Player player, Entity entity) {
        Input input = input(player);
        boolean jump = input != null && input.isJump();
        long now = System.currentTimeMillis();
        if (jump && !session.lastJump && !entity.isOnGround()
                && now - session.lastChickenJump > 1_500L) {
            session.lastChickenJump = now;
            Vector velocity = entity.getVelocity();
            velocity.setY(Math.max(velocity.getY(), 0.55));
            entity.setVelocity(velocity);
            player.addPotionEffect(new PotionEffect(PotionEffectType.SLOW_FALLING,
                    100, 0, true, false, true));
            entity.getWorld().playSound(entity.getLocation(), Sound.ENTITY_PHANTOM_FLAP, 0.8f, 1.3f);
            entity.getWorld().spawnParticle(Particle.CLOUD, entity.getLocation(), 6, 0.2, 0.1, 0.2, 0.02);
        }
        session.lastJump = jump;
    }

    private void tickAbility(Session session, Player player, Entity entity) {
        Settings.SaddleSpec spec = settings.saddle(session.saddle);
        if (!spec.hasAbility()) {
            return;
        }
        String tier = session.saddle == SaddleKind.DIAMOND ? "diamond" : "gold";
        switch (session.type) {
            case HORSE -> atropelo(session, player, entity, tier);
            case COW -> cowAura(player, entity, tier);
            case WOLF -> wolfHunt(player, entity, tier);
            case BEE -> beeBuzz(player);
            case TURTLE -> turtleShell(player, entity);
            case PHANTOM -> phantomSun(player, entity);
            case CHICKEN -> {
                // The chicken ability is the double jump, handled every tick.
            }
        }
    }

    private void atropelo(Session session, Player player, Entity mount, String tier) {
        double radius = settings.passive("horse.atropelo-radius-" + tier);
        double damage = settings.passive("horse.atropelo-damage-" + tier);
        if (radius <= 0 || damage <= 0) {
            return;
        }
        Vector velocity = mount.getVelocity();
        if (velocity.lengthSquared() < 0.05) {
            return;
        }
        Vector direction = velocity.clone().setY(0).normalize();
        Location center = mount.getLocation().add(direction.clone().multiply(radius * 0.8));
        long now = System.currentTimeMillis();
        for (Entity other : mount.getWorld().getNearbyEntities(center, radius, 2, radius)) {
            if (!(other instanceof LivingEntity target) || target == mount || target == player) {
                continue;
            }
            if (target instanceof Player || target instanceof AbstractHorse) {
                continue;
            }
            if (target instanceof Tameable tameable
                    && player.getUniqueId().equals(tameable.getOwnerUniqueId())) {
                continue;
            }
            Vector toTarget = target.getLocation().toVector()
                    .subtract(mount.getLocation().toVector()).setY(0);
            if (toTarget.lengthSquared() < 1e-4 || toTarget.normalize().dot(direction) < 0.35) {
                continue;
            }
            Long last = lastAtropelo.get(target.getUniqueId());
            if (last != null && now - last < 1_200L) {
                continue;
            }
            lastAtropelo.put(target.getUniqueId(), now);
            target.damage(damage, mount);
            target.setVelocity(direction.clone().multiply(0.55).setY(0.28));
            mount.getWorld().spawnParticle(Particle.CRIT, target.getLocation(), 8, 0.3, 0.3, 0.3, 0.1);
            mount.getWorld().playSound(target.getLocation(), Sound.ENTITY_HORSE_GALLOP, 0.6f, 1.0f);
        }
    }

    private void cowAura(Player player, Entity mount, String tier) {
        double chance = settings.passive("cow.hunger-chance-" + tier);
        if (random.nextDouble() >= chance) {
            return;
        }
        if (player.getFoodLevel() < 20) {
            player.setFoodLevel(Math.min(20, player.getFoodLevel() + 1));
            player.setSaturation(Math.min(player.getFoodLevel(),
                    player.getSaturation() + 1.0f));
        }
        for (PotionEffectType type : List.of(PotionEffectType.POISON, PotionEffectType.WITHER,
                PotionEffectType.NAUSEA, PotionEffectType.BLINDNESS)) {
            if (player.hasPotionEffect(type)) {
                player.removePotionEffect(type);
                break;
            }
        }
        mount.getWorld().spawnParticle(Particle.HAPPY_VILLAGER, player.getLocation(), 4,
                0.4, 0.6, 0.4, 0.01);
    }

    private void wolfHunt(Player player, Entity mount, String tier) {
        int amplifier = settings.passiveInt("wolf.strength-amplifier-" + tier);
        player.addPotionEffect(new PotionEffect(PotionEffectType.STRENGTH,
                60, amplifier, true, false, true));
        double radius = settings.passive("wolf.glow-radius-" + tier);
        if (radius <= 0) {
            return;
        }
        for (Entity other : mount.getWorld().getNearbyEntities(mount.getLocation(), radius, radius, radius)) {
            if (other instanceof Monster monster) {
                monster.addPotionEffect(new PotionEffect(PotionEffectType.GLOWING,
                        60, 0, true, false, false));
            }
        }
        mount.getWorld().spawnParticle(Particle.ELECTRIC_SPARK, mount.getLocation(), 2,
                0.6, 0.4, 0.6, 0.02);
    }

    private void beeBuzz(Player player) {
        player.addPotionEffect(new PotionEffect(PotionEffectType.REGENERATION,
                60, 0, true, false, true));
    }

    private void turtleShell(Player player, Entity mount) {
        if (!mount.isInWater()) {
            return;
        }
        player.addPotionEffect(new PotionEffect(PotionEffectType.WATER_BREATHING,
                60, 0, true, false, true));
        player.addPotionEffect(new PotionEffect(PotionEffectType.DOLPHINS_GRACE,
                60, 0, true, false, true));
    }

    private void phantomSun(Player player, Entity mount) {
        if (!inSun(mount)) {
            return;
        }
        double damage = settings.passive("phantom.sun-damage");
        if (damage <= 0) {
            return;
        }
        if (mount instanceof org.bukkit.entity.Damageable damageable) {
            damageable.damage(damage);
        }
        mount.setFireTicks(Math.max(mount.getFireTicks(), 40));
        actionBar(player, "&cO sol queima o phantom! &7Desça para a sombra.");
    }

    private boolean inSun(Entity entity) {
        World world = entity.getWorld();
        if (world.hasStorm() || entity.isInWater()) {
            return false;
        }
        long time = world.getTime();
        if (time >= 12_300 && time <= 23_600) {
            return false;
        }
        Location at = entity.getLocation();
        return at.getBlock().getLightFromSky() >= 15;
    }

    /* --------------------------------------------------------- atributos */

    private void saveAndApply(Session session, Entity entity, boolean first) {
        if (!(entity instanceof LivingEntity living)) {
            return;
        }
        AttributeInstance speed = living.getAttribute(Attribute.MOVEMENT_SPEED);
        PersistentDataContainer pdc = PDC(entity);
        if (speed != null) {
            Double saved = pdc.get(items.baseSpeedKey(), PersistentDataType.DOUBLE);
            if (saved == null) {
                saved = speed.getBaseValue();
                pdc.set(items.baseSpeedKey(), PersistentDataType.DOUBLE, saved);
            }
            session.baseSpeed = saved;
            double base = session.type == MountType.HORSE
                    ? saved
                    : movementBase(session, entity);
            speed.setBaseValue(base * settings.saddle(session.saddle).speed());
        }
        if (entity instanceof AbstractHorse horse) {
            Double savedJump = pdc.get(items.baseJumpKey(), PersistentDataType.DOUBLE);
            if (savedJump == null) {
                savedJump = horse.getJumpStrength();
                pdc.set(items.baseJumpKey(), PersistentDataType.DOUBLE, savedJump);
            }
            session.baseJump = savedJump;
            horse.setJumpStrength(savedJump * settings.saddle(session.saddle).jump());
        }
    }

    /**
     * Reapplies the base speed without touching the restore marks. A
     * turtle switches between water and land, and a config reloaded mid-ride
     * must apply on the next second — not only on the next mount.
     */
    private void applyMovement(Session session, Entity entity) {
        if (!(entity instanceof LivingEntity living)) {
            return;
        }
        AttributeInstance speed = living.getAttribute(Attribute.MOVEMENT_SPEED);
        if (speed == null) {
            return;
        }
        double base = session.type == MountType.HORSE ? session.baseSpeed : movementBase(session, entity);
        speed.setBaseValue(base * settings.saddle(session.saddle).speed());
        if (entity instanceof AbstractHorse horse) {
            Double savedJump = PDC(entity).get(items.baseJumpKey(), PersistentDataType.DOUBLE);
            if (savedJump != null) {
                horse.setJumpStrength(savedJump * settings.saddle(session.saddle).jump());
            }
        }
    }

    private double movementBase(Session session, Entity entity) {
        String key = switch (session.type) {
            case CHICKEN -> "chicken-ground";
            case COW -> "cow-ground";
            case WOLF -> "wolf-ground";
            case BEE -> "bee-flight";
            case TURTLE -> entity.isInWater() ? "turtle-water" : "turtle-land";
            case PHANTOM -> "phantom-flight";
            case HORSE -> "cow-ground";
        };
        return settings.movement(key);
    }

    private double maxStamina(Session session) {
        if (!session.type.flying()) {
            return 0;
        }
        double base = session.type == MountType.BEE
                ? settings.stamina("bee-max")
                : settings.stamina("phantom-max");
        double multiplier = switch (session.saddle) {
            case DIAMOND -> settings.stamina("diamond-multiplier");
            case GOLD -> settings.stamina("gold-multiplier");
            default -> 1.0;
        };
        return base * multiplier;
    }

    /* --------------------------------------------------------- utilidades */

    private Input input(Player player) {
        try {
            return player.getCurrentInput();
        } catch (RuntimeException e) {
            return null;
        }
    }

    private PersistentDataContainer PDC(Entity entity) {
        return entity.getPersistentDataContainer();
    }

    private void consume(Player player, ItemStack hand) {
        if (player.getGameMode() == GameMode.CREATIVE) {
            return;
        }
        if (hand == null || hand.getType().isAir()) {
            return;
        }
        hand.setAmount(hand.getAmount() - 1);
    }

    private void give(Player player, ItemStack stack) {
        if (stack == null) {
            return;
        }
        Map<Integer, ItemStack> left = player.getInventory().addItem(stack);
        for (ItemStack drop : left.values()) {
            player.getWorld().dropItemNaturally(player.getLocation(), drop);
        }
    }

    private static boolean isEmpty(ItemStack stack) {
        return stack == null || stack.getType().isAir();
    }

    private String staminaBar(Session session) {
        int segments = 20;
        double ratio = session.maxStamina <= 0 ? 0 : session.stamina / session.maxStamina;
        int filled = (int) Math.round(ratio * segments);
        String color = session.exhausted ? "&c" : ratio < 0.2 ? "&e" : "&a";
        return "&eFôlego " + color + "|".repeat(filled) + "&7" + "|".repeat(segments - filled)
                + " &f" + Math.round(ratio * 100) + "%";
    }

    private String saddleName(SaddleKind kind) {
        return switch (kind) {
            case GOLD -> "Sela de Ouro";
            case DIAMOND -> "Sela de Diamante";
            case NORMAL -> "Sela normal";
            case NONE -> "sem sela";
        };
    }

    private String article(MountType type) {
        return switch (type) {
            case HORSE -> "um cavalo";
            case CHICKEN -> "uma galinha";
            case COW -> "uma vaca";
            case WOLF -> "um lobo";
            case BEE -> "uma abelha";
            case TURTLE -> "uma tartaruga";
            case PHANTOM -> "um phantom";
        };
    }

    private String format(double value) {
        return value == Math.rint(value)
                ? Long.toString((long) value)
                : String.format(java.util.Locale.ROOT, "%.1f", value);
    }

    private void message(Player player, String text) {
        player.sendMessage(LEGACY.deserialize(text));
    }

    private void actionBar(Player player, String text) {
        player.sendActionBar(LEGACY.deserialize(text));
    }

    private static final class Session {
        final UUID playerId;
        final UUID mountId;
        final MountType type;
        SaddleKind saddle = SaddleKind.NONE;
        double baseSpeed;
        double baseJump;
        double stamina;
        double maxStamina;
        boolean exhausted;
        boolean lastJump;
        long lastChickenJump;
        boolean wasAware = true;
        boolean hadGravity = true;
        int ticks;

        Session(UUID playerId, UUID mountId, MountType type) {
            this.playerId = playerId;
            this.mountId = mountId;
            this.type = type;
        }
    }
}
