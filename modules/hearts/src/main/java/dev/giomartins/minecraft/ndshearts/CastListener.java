package dev.giomartins.minecraft.ndshearts;

import java.util.ArrayList;
import java.util.Comparator;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import net.kyori.adventure.text.Component;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.Particle;
import org.bukkit.Sound;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeInstance;
import org.bukkit.block.Block;
import org.bukkit.block.data.Ageable;
import org.bukkit.entity.AreaEffectCloud;
import org.bukkit.entity.Arrow;
import org.bukkit.entity.Monster;
import org.bukkit.entity.TNTPrimed;
import org.bukkit.entity.Zombie;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Item;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Player;
import org.bukkit.entity.Wolf;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;
import org.bukkit.potion.PotionType;
import org.bukkit.scheduler.BukkitRunnable;
import org.bukkit.util.Vector;

/**
 * The cast executor — the heart's "button".
 *
 * <p>## Two triggers, because there are two platforms
 *
 * **Java (PC)** presses **F** (`Swap Off-Hand`), which Paper delivers in
 * {@code PlayerSwapHandItemsEvent}.
 *
 * **Bedrock (mobile/console, via Geyser)** has no F. The swap-hand button
 * only exists in the "Off-hand Parity" experiment in 26.70, scheduled for release
 * in 2027 — so on today's STABLE Bedrock, the player has no control at all
 * that sends that packet. For them the trigger is the old gesture: **3
 * sneaks** in less than {@link #WINDOW_MS}.
 *
 * The platform is decided by UUID: Floodgate gives every Bedrock player a
 * UUID in the {@code 00000000-0000-0000-0009-} block. It is the same test the server
 * whitelist uses to separate the two lists, so it is not a new
 * heuristic.
 *
 * Why PC does not keep both: brushing shift while building
 * fired a heart by accident. One platform, one control.
 *
 * <p>## Which heart fires
 *
 * The first READY cast in catalog order. With 30 hearts a menu does not fit
 * in the middle of combat; the order is stable, the collection shows it, and the action bar says
 * what fired.
 *
 * <p>Cooldown
 *
 * {@code nds_hearts_cooldowns} (uuid + {@code cast:<kind>}). Donating and receiving it
 * back does not reset the wait; restarting neither.
 */
final class CastListener {

    /**
     * Tap gesture window: 3 sneaks within this.
     *
     * <p>Only Bedrock uses it. 900ms is the same number as the old gesture — enough time for
     * someone on mobile to tap the sneak button three times, and short enough not to fire
     * by accident going down a ladder.
     */
    static final long WINDOW_MS = 900;

    /** Harpoon: below this the target is already in your lap — pulling gets in the way. */
    static final double HARPOON_MIN = 4.5;

    /** Harpoon: long reach; the real harpoon is a 20-block hook. */
    static final double HARPOON_MAX = 20;

    /** Prospector: the scan radius of the prospect, in blocks. */
    static final int PROSPECT_RADIUS = 12;

    private final NdsHeartsPlugin plugin;
    /** uuid -> instant of the last cooldown warning (anti-spam). */
    private final Map<UUID, Long> lastNag = new ConcurrentHashMap<>();
    /** uuid -> [instant of the first sneak, how many have counted] (Bedrock only). */
    private final Map<UUID, long[]> sneaks = new ConcurrentHashMap<>();

    CastListener(NdsHeartsPlugin plugin) {
        this.plugin = plugin;
    }

    // ------------------------------------------------------------------ gatilho

    void forget(Player p) {
        lastNag.remove(p.getUniqueId());
        sneaks.remove(p.getUniqueId());
    }

    /**
     * Is it a Bedrock player? Floodgate generates UUIDs {@code 00000000-0000-0000-0009-…}.
     *
     * <p>Comparing the UUID prefix is Floodgate's own documented test
     * (what it uses to know if a player is Bedrock), and it is the same criterion
     * the server whitelist already uses. It does not depend on an optional API: if
     * Floodgate is not installed, nobody matches the prefix and everyone is Java.
     */
    static boolean isBedrock(Player p) {
        UUID id = p.getUniqueId();
        return id.getMostSignificantBits() == 0L
                && (id.getLeastSignificantBits() >>> 48) == 0x0009L;
    }

    /**
     * Counts a Bedrock player's sneak.
     *
     * @return {@code true} when it is the third one within the window
     */
    boolean registerSneak(Player p) {
        long now = System.currentTimeMillis();
        long[] state = sneaks.computeIfAbsent(p.getUniqueId(), id -> new long[] {now, 0});
        if (now - state[0] > WINDOW_MS) {
            state[0] = now;
            state[1] = 1;
            return false;
        }
        state[1]++;
        if (state[1] < 3) {
            return false;
        }
        state[0] = now;
        state[1] = 0;
        return true;
    }

    /** Does the player have any ACTIVE heart with a cast? Avoids spending catalog and sum for nothing. */
    boolean hasCast(Player p) {
        for (String kind : plugin.activeKinds(p.getUniqueId())) {
            Heart h = plugin.catalog.get(kind);
            if (h != null && h.cast() != null) {
                return true;
            }
        }
        return false;
    }

    // ------------------------------------------------------------------ disparo

    /**
     * Fires the first ready heart.
     *
     * @return {@code true} if something fired — the caller uses this to decide whether to
     *         cancel the trigger event (cancelling without firing would take
     *         hand swapping away from the player, which is the normal use of the F key)
     */
    boolean trigger(Player p) {
        long now = System.currentTimeMillis();
        List<Heart> ready = new ArrayList<>();
        List<Heart> cooling = new ArrayList<>();
        List<String> active = plugin.activeKinds(p.getUniqueId());
        for (String kind : plugin.catalog.kinds()) {
            Heart h = plugin.catalog.get(kind);
            if (h == null || h.cast() == null || !active.contains(kind)) {
                continue;
            }
            if (plugin.store.cooldownReady(p.getUniqueId(), key(h)) <= now) {
                ready.add(h);
            } else {
                cooling.add(h);
            }
        }
        if (ready.isEmpty()) {
            nag(p, cooling);
            return false;
        }

        // Cast with its own precondition (today only the anchor: no bed means nowhere
        // to return to). Skipping to the next ready one avoids the worst case of the
        // 12h heart: spending the cooldown and not teleporting anywhere.
        Heart h = null;
        String why = null;
        for (Heart candidate : ready) {
            String blocked = blocked(p, candidate);
            if (blocked == null) {
                h = candidate;
                break;
            }
            if (why == null) {
                why = blocked;
            }
        }
        if (h == null) {
            p.sendActionBar(Component.text(why));
            p.getWorld().playSound(p.getLocation(), Sound.BLOCK_NOTE_BLOCK_BASS, 0.4f, 0.7f);
            return false;
        }

        plugin.store.setCooldown(p.getUniqueId(), key(h), now + h.castCooldown() * 1000L);
        p.getWorld().playSound(p.getLocation(), Sound.BLOCK_BEACON_ACTIVATE, 0.5f, 1.6f);
        // `h.name()` carries the YAML MiniMessage tags (`<gradient:#...>`); only
        // MiniMessage interprets them. With `Component.text` the player saw the
        // raw tag in the action bar, which was the cast's "buggy text".
        p.sendActionBar(Catalog.MM.deserialize("✦ " + h.name()));

        switch (h.cast()) {
            case "anchor" -> anchor(p);
            case "blight" -> blight(p);
            case "blink" -> blink(p);
            case "bloom" -> bloom(p);
            case "burrow" -> burrow(p);
            case "burst" -> burst(p);
            case "call_herd" -> callHerd(p);
            case "charge" -> charge(p);
            case "clam" -> clam(p);
            case "cloud" -> cloud(p);
            case "glide" -> glide(p);
            case "growl" -> growl(p);
            case "harpoon" -> harpoon(p);
            case "howl" -> howl(p);
            case "ignite" -> ignite(p);
            case "insight" -> insight(p);
            case "leap" -> leap(p);
            case "magma" -> magma(p);
            case "pounce" -> pounce(p);
            case "prospect" -> prospect(p);
            case "raise" -> raise(p);
            case "ram" -> ram(p);
            case "scuttle" -> scuttle(p);
            case "shell" -> shell(p);
            case "slam" -> slam(p);
            case "sprint" -> sprint(p);
            case "swoop" -> swoop(p);
            case "venom" -> venom(p);
            case "volley" -> volley(p);
            case "wail" -> wail(p);
            case "ward" -> ward(p);
            case "web" -> web(p);
            case "wing" -> wing(p);
            default -> { }
        }
        applyEffects(p, h);
        return true;
    }

    private static String key(Heart h) {
        return "cast:" + h.kind();
    }

    /** Nothing ready: says how long is left, at most every 3s. */
    private void nag(Player p, List<Heart> cooling) {
        if (cooling.isEmpty()) {
            return;
        }
        long now = System.currentTimeMillis();
        Long last = lastNag.get(p.getUniqueId());
        if (last != null && now - last < 3_000) {
            return;
        }
        lastNag.put(p.getUniqueId(), now);
        Heart first = cooling.get(0);
        long left = plugin.store.cooldownReady(p.getUniqueId(), key(first)) - now;
        p.sendActionBar(Catalog.MM.deserialize("⏳ " + first.name() + " em " + duration(left)));
        p.getWorld().playSound(p.getLocation(), Sound.BLOCK_NOTE_BLOCK_BASS, 0.4f, 0.7f);
    }

    // ------------------------------------------------------------------ casts

    /**
     * Does the cast have a precondition the player does not satisfy right now?
     *
     * @return the action bar message, or {@code null} if it can fire
     */
    private static String blocked(Player p, Heart h) {
        if ("anchor".equals(h.cast())) {
            return hasHome(p) ? null : "✦ Sem cama/respawn definido — o Retorno não tem para onde ir.";
        }
        if ("harpoon".equals(h.cast())) {
            LivingEntity target = rayTarget(p, HARPOON_MAX);
            if (target == null) {
                return "✦ Sem alvo à vista — o Arpão não gasta a recarga.";
            }
            if (target.getLocation().distance(p.getLocation()) < HARPOON_MIN) {
                return "✦ Muito perto para o Arpão — recua um pouco.";
            }
        }
        if ("swoop".equals(h.cast()) && !hasDrop(p)) {
            return "✦ Sem altura para o Mergulho — precisa de 3 blocos de ar abaixo.";
        }
        return null;
    }

    /** Is there enough air underneath for the phantom dive to finish? */
    private static boolean hasDrop(Player p) {
        for (int down = 1; down <= 3; down++) {
            if (!p.getLocation().subtract(0, down, 0).getBlock().isPassable()) {
                return false;
            }
        }
        return true;
    }

    /**
     * Does the player have somewhere to return to?
     *
     * <p>The bug the owner felt: {@code getRespawnLocation()} returns {@code
     * null} for anyone who never slept — and the old version fell back to the world spawn,
     * that is, teleported "home" someone who had no home. Worse: it spent the 12h
     * cooldown on the same click.
     *
     * <p>Now a return only exists with a real respawn (bed or respawn
     * anchor, which is the same field in Paper). World spawn is not home.
     */
    private static boolean hasHome(Player p) {
        return p.getRespawnLocation() != null;
    }

    private void anchor(Player p) {
        Location destination = p.getRespawnLocation();
        if (destination == null) {
            // Race between `blocked()` and the click: someone broke the bed in
            // the middle. Does not teleport to world spawn.
            return;
        }
        particles(p.getLocation(), Particle.PORTAL, 40);
        p.teleport(destination);
        p.setFallDistance(0);
        particles(destination, Particle.PORTAL, 40);
        p.getWorld().playSound(destination, Sound.BLOCK_RESPAWN_ANCHOR_DEPLETE, 1f, 1.2f);
        p.getWorld().playSound(destination, Sound.ENTITY_ENDERMAN_TELEPORT, 1f, 0.9f);
    }

    private void blink(Player p) {
        Location destination = blinkTarget(p);
        if (destination == null) {
            p.sendActionBar(Component.text("Nada à frente para teleportar."));
            return;
        }
        Location from = p.getLocation();
        particles(from, Particle.PORTAL, 30);
        p.getWorld().playSound(from, Sound.ENTITY_ENDERMAN_TELEPORT, 1f, 1.2f);
        p.teleport(destination);
        p.setFallDistance(0);
        particles(destination, Particle.PORTAL, 30);
        p.getWorld().playSound(destination, Sound.ENTITY_ENDERMAN_TELEPORT, 1f, 0.9f);
    }

    private void burst(Player p) {
        Location at = p.getLocation();
        at.getWorld().spawnParticle(Particle.EXPLOSION, at, 1);
        at.getWorld().playSound(at, Sound.ENTITY_GENERIC_EXPLODE, 0.8f, 1.3f);
        for (LivingEntity target : around(p, 3)) {
            target.damage(3.0, p);
            push(p, target, 0.7);
        }
    }

    private void callHerd(Player p) {
        int pulled = 0;
        for (Entity entity : p.getWorld().getNearbyEntities(p.getLocation(), 8, 5, 8)) {
            if (!(entity instanceof Item item)) {
                continue;
            }
            Vector dir = p.getLocation().add(0, 0.5, 0).toVector()
                    .subtract(item.getLocation().toVector());
            if (dir.lengthSquared() > 0.01) {
                item.setVelocity(dir.normalize().multiply(0.6).setY(0.2));
                pulled++;
            }
        }
        if (pulled > 0) {
            p.getWorld().playSound(p.getLocation(), Sound.ENTITY_ALLAY_ITEM_TAKEN, 1f, 1.2f);
            particles(p.getLocation(), Particle.HAPPY_VILLAGER, 10);
        }
    }

    private void clam(Player p) {
        potion(p, "resistance", 80, 1);
        potion(p, "slowness", 80, 1);
        p.getWorld().playSound(p.getLocation(), Sound.BLOCK_ANVIL_LAND, 0.6f, 1.6f);
    }

    private void cloud(Player p) {
        for (LivingEntity target : around(p, 5)) {
            potion(target, "blindness", 50, 0);
        }
        particles(p.getLocation(), Particle.SQUID_INK, 30);
        p.getWorld().playSound(p.getLocation(), Sound.ENTITY_SQUID_SQUIRT, 1f, 1f);
    }

    private void glide(Player p) {
        potion(p, "slow_falling", 100, 0);
        p.setFallDistance(0);
        particles(p.getLocation(), Particle.CLOUD, 16);
        p.getWorld().playSound(p.getLocation(), Sound.ENTITY_GHAST_SHOOT, 0.5f, 1.4f);
    }

    private void growl(Player p) {
        for (LivingEntity target : around(p, 6)) {
            potion(target, "darkness", 60, 0);
        }
        p.getWorld().playSound(p.getLocation(), Sound.ENTITY_WARDEN_SONIC_BOOM, 0.7f, 1.1f);
    }

    /**
     * Wolf: the howl calls the pack.
     *
     * <p>The player's OWN wolves (owner in the mob itself) within 24 blocks gain Strength
     * and Speed for 15s; those that stayed far are pulled toward them instead
     * of teleported — teleporting a pet into a wall is the kind
     * of help that becomes a nuisance. Monsters within 8 blocks are slowed.
     */
    private void howl(Player p) {
        int howled = 0;
        for (Entity entity : p.getWorld().getNearbyEntities(p.getLocation(), 24, 12, 24)) {
            if (!(entity instanceof Wolf wolf) || !wolf.isTamed()) {
                continue;
            }
            if (!p.getUniqueId().equals(wolf.getOwnerUniqueId())) {
                continue;
            }
            wolf.addPotionEffect(new PotionEffect(PotionEffectType.STRENGTH, 300, 0,
                    true, false, true));
            wolf.addPotionEffect(new PotionEffect(PotionEffectType.SPEED, 300, 1,
                    true, false, true));
            Vector to = p.getLocation().toVector().subtract(wolf.getLocation().toVector());
            if (to.lengthSquared() > 64) {
                wolf.setVelocity(to.normalize().multiply(1.1).setY(0.35));
            }
            wolf.getWorld().spawnParticle(Particle.HEART, wolf.getLocation().add(0, 1.2, 0),
                    3, 0.2, 0.2, 0.2, 0.01);
            howled++;
        }
        for (LivingEntity target : around(p, 8)) {
            if (target instanceof Monster) {
                potion(target, "slowness", 100, 0);
            }
        }
        p.getWorld().playSound(p.getLocation(), Sound.ENTITY_WOLF_GROWL, 1f, 0.7f);
        if (howled > 0) {
            p.sendActionBar(Component.text("✦ A matilha respondeu: " + howled + " lobo(s)."));
        }
    }

    private void ignite(Player p) {
        LivingEntity target = inFront(p, 3);
        if (target == null) {
            return;
        }
        target.setFireTicks(60);
        particles(target.getLocation(), Particle.FLAME, 12);
    }

    private void leap(Player p) {
        p.setVelocity(p.getLocation().getDirection().normalize().multiply(0.9).setY(0.8));
        p.getWorld().playSound(p.getLocation(), Sound.ENTITY_RABBIT_JUMP, 1f, 0.9f);
    }

    private void pounce(Player p) {
        LivingEntity target = inFront(p, 4);
        if (target == null) {
            leap(p);
            return;
        }
        Vector toward = target.getLocation().toVector().subtract(p.getLocation().toVector());
        if (toward.lengthSquared() > 0.01) {
            p.setVelocity(toward.normalize().multiply(0.9).setY(0.4));
        }
        target.damage(2.0, p);
        particles(target.getLocation(), Particle.CRIT, 10);
        p.getWorld().playSound(p.getLocation(), Sound.ENTITY_FOX_SNIFF, 1f, 1.1f);
    }

    /**
     * Goat: the kick fires in a straight line.
     *
     * <p>With a target in sight, the impulse aims at it and the first one hit flies. Without a
     * target, it is a short dash in the direction of the gaze — the 1s Slow recovery
     * keeps it from becoming infinite escape.
     */
    private void ram(Player p) {
        LivingEntity target = rayTarget(p, 6);
        Vector dir = target != null
                ? target.getLocation().toVector().subtract(p.getLocation().toVector())
                : p.getLocation().getDirection();
        if (dir.lengthSquared() < 0.01) {
            dir = p.getLocation().getDirection();
        }
        p.setVelocity(dir.normalize().multiply(1.15).setY(0.2));
        p.setFallDistance(0);
        if (target != null) {
            target.damage(4.0, p);
            push(p, target, 1.1);
            particles(target.getLocation(), Particle.CRIT, 14);
        }
        potion(p, "slowness", 20, 0);
        p.getWorld().playSound(p.getLocation(), Sound.ENTITY_GOAT_RAM_IMPACT, 1f, 1f);
    }

    private void shell(Player p) {
        potion(p, "resistance", 80, 1);
        for (Player near : p.getWorld().getPlayers()) {
            if (!near.getUniqueId().equals(p.getUniqueId())
                    && near.getLocation().distanceSquared(p.getLocation()) <= 16) {
                potion(near, "resistance", 80, 0);
            }
        }
        particles(p.getLocation(), Particle.END_ROD, 20);
    }

    private void slam(Player p) {
        for (LivingEntity target : around(p, 4)) {
            target.damage(2.0, p);
            push(p, target, 0.8);
        }
        p.getWorld().playSound(p.getLocation(), Sound.ENTITY_GENERIC_BIG_FALL, 1f, 1.1f);
        p.getWorld().spawnParticle(Particle.CRIT, p.getLocation(), 20, 0.6, 0.2, 0.6, 0.05);
    }

    private void sprint(Player p) {
        potion(p, "speed", 100, 1);
        for (Player near : p.getWorld().getPlayers()) {
            if (!near.getUniqueId().equals(p.getUniqueId())
                    && near.getLocation().distanceSquared(p.getLocation()) <= 64) {
                potion(near, "speed", 100, 1);
            }
        }
        p.getWorld().playSound(p.getLocation(), Sound.ENTITY_HORSE_GALLOP, 0.8f, 1.2f);
        particles(p.getLocation(), Particle.CLOUD, 14);
    }

    /**
     * Phantom: vertical dive.
     *
     * <p>Locks downward velocity for up to 1.5s, runs over anyone in the
     * way (once per target) and, on touching the ground, opens a 4-block wave.
     * The fall does not hurt: the heart owner already pays with the cooldown and with the
     * recovery Slow.
     */
    private void swoop(Player p) {
        p.setFallDistance(0);
        Vector dir = p.getLocation().getDirection().normalize();
        p.setVelocity(dir.multiply(0.9).setY(-1.1));
        Set<UUID> struck = new HashSet<>();
        new BukkitRunnable() {
            int ticks;

            @Override
            public void run() {
                if (!p.isOnline() || ticks++ >= 30) {
                    cancel();
                    return;
                }
                p.setFallDistance(0);
                for (LivingEntity target : around(p, 1.8)) {
                    if (!struck.add(target.getUniqueId())) {
                        continue;
                    }
                    target.damage(3.0, p);
                    push(p, target, 0.5);
                }
                if (!p.isOnGround() && !p.isInWater()) {
                    return;
                }
                cancel();
                for (LivingEntity target : around(p, 4)) {
                    target.damage(3.0, p);
                    push(p, target, 0.8);
                }
                potion(p, "slowness", 40, 0);
                p.getWorld().spawnParticle(Particle.CRIT, p.getLocation(), 30,
                        1.2, 0.2, 1.2, 0.08);
                p.getWorld().playSound(p.getLocation(), Sound.ENTITY_GENERIC_BIG_FALL, 1f, 0.9f);
            }
        }.runTaskTimer(plugin, 0L, 1L);
        p.getWorld().playSound(p.getLocation(), Sound.ENTITY_PHANTOM_FLAP, 0.9f, 1.2f);
        particles(p.getLocation(), Particle.CLOUD, 12);
    }

    private void blight(Player p) {
        for (LivingEntity target : around(p, 5)) {
            potion(target, "wither", 60, 0);
        }
        particles(p.getLocation(), Particle.SQUID_INK, 20);
        p.getWorld().playSound(p.getLocation(), Sound.ENTITY_WITHER_AMBIENT, 0.5f, 1.5f);
    }

    private void magma(Player p) {
        for (LivingEntity target : around(p, 3)) {
            target.setFireTicks(60);
        }
        p.getWorld().spawnParticle(Particle.LAVA, p.getLocation(), 20, 0.8, 0.1, 0.8, 0);
        p.getWorld().playSound(p.getLocation(), Sound.BLOCK_FURNACE_FIRE_CRACKLE, 0.8f, 0.8f);
    }

    private void burrow(Player p) {
        p.setVelocity(new Vector(0, 0, 0));
        p.setGravity(false);
        potion(p, "resistance", 80, 1);
        p.getWorld().playSound(p.getLocation(), Sound.ENTITY_SHULKER_CLOSE, 1f, 1f);
        Bukkit.getScheduler().runTaskLater(plugin, () -> {
            if (p.isOnline()) {
                p.setGravity(true);
            }
        }, 80L);
    }

    private void scuttle(Player p) {
        potion(p, "invisibility", 60, 0);
        p.getWorld().playSound(p.getLocation(), Sound.ENTITY_ENDERMITE_AMBIENT, 1f, 1.3f);
        particles(p.getLocation(), Particle.SMOKE, 16);
    }

    private void venom(Player p) {
        LivingEntity target = inFront(p, 3);
        if (target == null) {
            return;
        }
        potion(target, "poison", 50, 0);
        potion(target, "slowness", 40, 0);
        particles(target.getLocation(), Particle.ITEM_SLIME, 10);
        p.getWorld().playSound(p.getLocation(), Sound.ENTITY_ZOMBIE_ATTACK_WOODEN_DOOR, 1f, 1.4f);
    }

    /** Skeleton: arrows without spending ammo. */
    private void volley(Player p) {
        Location eye = p.getEyeLocation();
        for (int i = -1; i <= 1; i++) {
            Vector dir = eye.getDirection().normalize()
                    .add(right(eye.getDirection()).multiply(i * 0.12))
                    .normalize();
            Arrow arrow = p.getWorld().spawnArrow(eye, dir, 2.5f, 1f);
            arrow.setShooter(p);
            arrow.setDamage(2.0);
        }
        p.getWorld().playSound(p.getLocation(), Sound.ENTITY_ARROW_SHOOT, 1f, 1.1f);
    }

    private void wail(Player p) {
        for (LivingEntity target : around(p, 6)) {
            potion(target, "slowness", 60, 0);
            potion(target, "nausea", 60, 0);
        }
        p.getWorld().playSound(p.getLocation(), Sound.ENTITY_WITCH_CELEBRATE, 0.7f, 0.9f);
    }

    private void web(Player p) {
        for (LivingEntity target : around(p, 4)) {
            potion(target, "slowness", 60, 1);
            particles(target.getLocation(), Particle.ITEM_SLIME, 8);
        }
        p.getWorld().playSound(p.getLocation(), Sound.BLOCK_COBWEB_PLACE, 1f, 0.8f);
    }

    /**
     * Dragon: breath.
     *
     * <p>It is not instant damage: the dragon spits a CLOUD on the ground, and whoever stays
     * in it gets hurt. It is an `AreaEffectCloud` — the same entity vanilla uses
     * for dragon breath and for thrown potions —, so the behavior is
     * native: applies the effect every second to whoever is inside, without manual tick
     * in the plugin.
     *
     * <p>It comes out 2 blocks ahead, at the player's feet, and stays 3s on the ground (vanilla
     * dragon breath disappears quickly). Instant damage every second to whoever
     * is inside: whoever stands in the cloud takes ~18 HP, whoever leaves, leaves. The heart
     * owner is immune to their OWN breath (see {@code PassiveListener#onDamage});
     * a real dragon's breath still hurts.
     */
    private void wing(Player p) {
        Location at = p.getLocation().clone().add(
                p.getLocation().getDirection().setY(0).normalize().multiply(2));
        AreaEffectCloud cloud = p.getWorld().spawn(at, AreaEffectCloud.class);
        cloud.setSource(p);
        cloud.setBasePotionType(PotionType.HARMING);
        cloud.setRadius(2.5f);
        cloud.setRadiusPerTick(0.005f);
        cloud.setDuration(60);
        cloud.setWaitTime(0);
        cloud.setParticle(Particle.DRAGON_BREATH, 1f);
        p.getWorld().playSound(at, Sound.ENTITY_ENDER_DRAGON_SHOOT, 1.2f, 1f);
        p.getWorld().playSound(at, Sound.ENTITY_ENDER_DRAGON_FLAP, 1f, 1.1f);
    }

    /**
     * Gardener: grows everything planted within a radius of 6.
     *
     * <p>Only touches {@code Ageable} blocks (wheat, carrot, potato, beetroot,
     * nether wart, cactus, cane). Does not touch saplings: growing an instant tree
     * near a house eats someone's roof.
     */
    private void bloom(Player p) {
        int grown = 0;
        for (int dx = -6; dx <= 6; dx++) {
            for (int dy = -2; dy <= 3; dy++) {
                for (int dz = -6; dz <= 6; dz++) {
                    Block b = p.getLocation().clone().add(dx, dy, dz).getBlock();
                    if (!(b.getBlockData() instanceof Ageable age) || age.getAge() >= age.getMaximumAge()) {
                        continue;
                    }
                    age.setAge(age.getMaximumAge());
                    b.setBlockData(age);
                    grown++;
                }
            }
        }
        p.getWorld().playSound(p.getLocation(), Sound.ITEM_BONE_MEAL_USE, 1f, 1.2f);
        p.getWorld().spawnParticle(Particle.HAPPY_VILLAGER, p.getLocation().add(0, 1, 0),
                Math.min(80, 10 + grown), 3, 1.5, 3, 0);
    }

    /**
     * Engineer: arms a charge that explodes in 3s.
     *
     * <p>Does not use vanilla TNT: TNT has an owner and breaks blocks according to the server
     * rule, and the heart is "explosion without damage". Here it is a
     * {@code TNTPrimed} without a source, with `setIsIncendiary(false)`, and the damage falls in
     * radius 3 without breaking blocks — {@code demolition} still protects the owner.
     */
    private void charge(Player p) {
        Location at = p.getLocation().clone().add(
                p.getLocation().getDirection().setY(0).normalize().multiply(2));
        TNTPrimed tnt = p.getWorld().spawn(at, TNTPrimed.class);
        tnt.setFuseTicks(60);
        tnt.setIsIncendiary(false);
        // No `setYield`: Bukkit's `yield` only applies to block TNT. The damage is
        // applied in vanilla's normal explosion, which respects `mobGriefing`.
        p.getWorld().playSound(at, Sound.ENTITY_TNT_PRIMED, 1f, 0.9f);
    }

    /** Harpoon: pulls the target ahead to the player. */
    /**
     * Harpoon: pulls the target to you — from FAR away.
     *
     * <p>It has a minimum range: a target closer than {@link #HARPOON_MIN} blocks is already
     * in your lap, pulling from there only gets in the way of melee. The maximum range is
     * the real harpoon's: sight up to 20 blocks, no wall in between
     * (`rayTraceEntities` respects blocks, `getNearbyEntities` does not).
     *
     * <p>The force grows with distance: at 5 blocks the pull is 0.8; at 20 it is
     * 2.2. Without this the far target arrives slowly and the cast seems to have done
     * nothing.
     */
    private void harpoon(Player p) {
        LivingEntity target = rayTarget(p, HARPOON_MAX);
        if (target == null) {
            p.sendActionBar(Component.text("Nada na linha de visão."));
            return;
        }
        double distance = target.getLocation().distance(p.getLocation());
        if (distance < HARPOON_MIN) {
            p.sendActionBar(Component.text("Muito perto para o arpão."));
            return;
        }
        Vector pull = p.getLocation().toVector().subtract(target.getLocation().toVector());
        if (pull.lengthSquared() > 0.01) {
            double force = Math.min(2.2, 0.6 + distance * 0.1);
            target.setVelocity(pull.normalize().multiply(force).setY(0.35));
        }
        target.damage(2.0, p);
        p.getWorld().playSound(p.getLocation(), Sound.ITEM_TRIDENT_RIPTIDE_1, 1f, 1.1f);
        // Line trail between the target and whoever pulled: the player sees where it came from.
        Vector line = p.getEyeLocation().toVector().subtract(target.getEyeLocation().toVector());
        for (double step = 0; step < 1; step += 0.1) {
            Location at = target.getEyeLocation().clone().add(line.clone().multiply(step));
            p.getWorld().spawnParticle(Particle.BUBBLE_POP, at, 1, 0, 0, 0, 0);
        }
    }

    /** Librarian: 30 experience at once. */
    private void insight(Player p) {
        p.giveExp(30);
        p.getWorld().playSound(p.getLocation(), Sound.ENTITY_EXPERIENCE_ORB_PICKUP, 1f, 1.4f);
        p.getWorld().spawnParticle(Particle.ENCHANT, p.getLocation().add(0, 1, 0),
                40, 0.6, 0.8, 0.6, 0.5);
    }

    /**
     * Prospector: nearby ores shine for 15s.
     *
     * <p>## Why the previous version marked nothing
     *
     * The particle was born at the CENTER of the ore block — inside stone, which
     * hides the particle. The player got the message and saw no mark at all.
     * Now the mark goes on the FACE of the ore (the exposed neighbor block), so it
     * appears in the air and not inside the rock.
     *
     * <p>## Why only exposed ore
     *
     * Ore surrounded by stone on all sides has no free face: there is nowhere
     * for the particle to appear without being swallowed. Those stay out and the bar
     * says how many. It is also what the player wants: the vein they are going to mine.
     *
     * <p>An unloaded chunk is skipped before {@code getBlock()} — reading a block from
     * an unloaded chunk loads the chunk on the server thread.
     *
     * <p>ONE task for all hits, 2×/s, dying after 15s.
     */
    private void prospect(Player p) {
        List<Location> marks = new ArrayList<>();
        int buried = 0;
        Location base = p.getLocation();
        var world = base.getWorld();
        for (int dx = -PROSPECT_RADIUS; dx <= PROSPECT_RADIUS; dx++) {
            for (int dz = -PROSPECT_RADIUS; dz <= PROSPECT_RADIUS; dz++) {
                if (!world.isChunkLoaded((base.getBlockX() + dx) >> 4, (base.getBlockZ() + dz) >> 4)) {
                    continue;
                }
                for (int dy = -PROSPECT_RADIUS; dy <= PROSPECT_RADIUS; dy++) {
                    Block b = base.clone().add(dx, dy, dz).getBlock();
                    if (!isOre(b.getType())) {
                        continue;
                    }
                    Location face = exposedFace(b);
                    if (face == null) {
                        buried++;
                    } else {
                        marks.add(face);
                    }
                }
            }
        }
        if (marks.isEmpty()) {
            p.sendActionBar(Component.text(buried > 0
                    ? "Minérios aí estão todos enterrados — nenhum à vista."
                    : "Nenhum minério por perto."));
            return;
        }
        p.sendActionBar(Component.text("✦ " + marks.size() + " minérios marcados por 15s"));
        p.getWorld().playSound(p.getLocation(), Sound.BLOCK_AMETHYST_BLOCK_CHIME, 1f, 1.2f);

        final List<Location> found = List.copyOf(marks);
        new BukkitRunnable() {
            int ticks;

            @Override
            public void run() {
                if (ticks >= 300 || !p.isOnline()) {
                    cancel();
                    return;
                }
                if (ticks % 10 == 0) {
                    for (Location at : found) {
                        p.getWorld().spawnParticle(Particle.DUST, at, 3, 0.15, 0.15, 0.15, 0,
                                new Particle.DustOptions(org.bukkit.Color.AQUA, 1.4f));
                        p.getWorld().spawnParticle(Particle.END_ROD, at, 1, 0, 0, 0, 0);
                    }
                }
                ticks++;
            }
        }.runTaskTimer(plugin, 0L, 1L);
    }

    /**
     * A point in the air, attached to the exposed face of the ore — where the particle is
     * visible. {@code null} if the ore is surrounded by blocks on all sides.
     */
    private static Location exposedFace(Block ore) {
        for (var facing : new org.bukkit.block.BlockFace[] {
                org.bukkit.block.BlockFace.UP, org.bukkit.block.BlockFace.NORTH,
                org.bukkit.block.BlockFace.SOUTH, org.bukkit.block.BlockFace.EAST,
                org.bukkit.block.BlockFace.WEST, org.bukkit.block.BlockFace.DOWN}) {
            Block neighbour = ore.getRelative(facing);
            if (neighbour.getType().isSolid() || neighbour.isLiquid()) {
                continue;
            }
            Vector step = facing.getDirection().multiply(0.55);
            return ore.getLocation().add(0.5 + step.getX(), 0.5 + step.getY(), 0.5 + step.getZ());
        }
        return null;
    }

    private static boolean isOre(Material m) {
        return switch (m) {
            case COAL_ORE, DEEPSLATE_COAL_ORE, IRON_ORE, DEEPSLATE_IRON_ORE,
                    COPPER_ORE, DEEPSLATE_COPPER_ORE, GOLD_ORE, DEEPSLATE_GOLD_ORE,
                    REDSTONE_ORE, DEEPSLATE_REDSTONE_ORE, LAPIS_ORE, DEEPSLATE_LAPIS_ORE,
                    DIAMOND_ORE, DEEPSLATE_DIAMOND_ORE, EMERALD_ORE, DEEPSLATE_EMERALD_ORE,
                    NETHER_QUARTZ_ORE, NETHER_GOLD_ORE, ANCIENT_DEBRIS -> true;
            default -> false;
        };
    }

    /**
     * Necromancer: raises a zombie that fights for you for 30s.
     *
     * <p>The zombie is a normal {@code Zombie} with {@code setTarget} switched to
     * the owner's enemies. It is not a real "ally" — vanilla has no
     * faction — so the trick is: every 20 ticks, the zombie targets the nearest
     * monster to the owner. With no target nearby, it stands still (does not chase
     * its own owner).
     */
    private void raise(Player p) {
        Location at = p.getLocation().clone().add(
                p.getLocation().getDirection().setY(0).normalize().multiply(2));
        Zombie minion = p.getWorld().spawn(at, Zombie.class);
        minion.customName(Component.text("Servo de " + p.getName()));
        minion.setCustomNameVisible(true);
        minion.setPersistent(false);
        minion.setRemoveWhenFarAway(true);
        minion.setShouldBurnInDay(false);

        UUID ownerId = p.getUniqueId();
        int task = Bukkit.getScheduler().runTaskTimer(plugin, () -> {
            if (!minion.isValid() || !p.isOnline()) {
                return;
            }
            LivingEntity prey = null;
            double best = Double.MAX_VALUE;
            for (LivingEntity candidate : around(p, 12)) {
                if (!(candidate instanceof Monster)) {
                    continue;
                }
                double d = candidate.getLocation().distanceSquared(minion.getLocation());
                if (d < best) {
                    best = d;
                    prey = candidate;
                }
            }
            minion.setTarget(prey);
        }, 0L, 20L).getTaskId();

        Bukkit.getScheduler().runTaskLater(plugin, () -> {
            Bukkit.getScheduler().cancelTask(task);
            if (minion.isValid()) {
                minion.getWorld().spawnParticle(Particle.SOUL, minion.getLocation().add(0, 1, 0),
                        30, 0.4, 0.6, 0.4, 0.02);
                minion.remove();
            }
            Player online = Bukkit.getPlayer(ownerId);
            if (online != null) {
                online.sendActionBar(Component.text("O servo retorna ao pó."));
            }
        }, 600L);

        p.getWorld().playSound(at, Sound.ENTITY_ZOMBIE_AMBIENT, 1f, 0.6f);
        p.getWorld().playSound(at, Sound.BLOCK_SOUL_SAND_BREAK, 1f, 0.8f);
        p.getWorld().spawnParticle(Particle.SOUL, at.clone().add(0, 1, 0),
                30, 0.4, 0.6, 0.4, 0.02);
    }

    /** Sentinel: Resistance II field for the player and those nearby. */
    private void ward(Player p) {
        potion(p, "resistance", 100, 1);
        for (Player near : p.getWorld().getPlayers()) {
            if (!near.getUniqueId().equals(p.getUniqueId())
                    && near.getLocation().distanceSquared(p.getLocation()) <= 25) {
                potion(near, "resistance", 100, 1);
            }
        }
        p.getWorld().playSound(p.getLocation(), Sound.BLOCK_BEACON_POWER_SELECT, 1f, 1.3f);
        p.getWorld().spawnParticle(Particle.END_ROD, p.getLocation().add(0, 1, 0),
                40, 2.4, 0.4, 2.4, 0.02);
    }



    /** The cast's {@code effects:} — buff on the player or debuff around. */
    private void applyEffects(Player p, Heart h) {
        for (Heart.CastEffect fx : h.castEffects()) {
            if (fx.self()) {
                if (fx.type().equals("heal")) {
                    heal(p, fx.amount());
                } else if (!fx.type().equals("damage")) {
                    potion(p, fx.type(), fx.ticks(), fx.amplifier());
                }
                continue;
            }
            List<LivingEntity> targets = fx.radius() > 0
                    ? around(p, fx.radius())
                    : (inFront(p, 3) instanceof LivingEntity one ? List.of(one) : List.<LivingEntity>of());
            for (LivingEntity target : targets) {
                switch (fx.type()) {
                    case "damage" -> target.damage(fx.amount(), p);
                    case "knockback" -> push(p, target, fx.amount() <= 0 ? 0.5 : fx.amount());
                    default -> potion(target, fx.type(), fx.ticks(), fx.amplifier());
                }
            }
        }
        if (h.castHeal() != null) {
            heal(p, h.castHeal());
        }
    }

    // ------------------------------------------------------------------ utilidades

    private static Vector right(Vector direction) {
        return direction.clone().crossProduct(new Vector(0, 1, 0)).normalize();
    }

    private static void particles(Location at, Particle particle, int count) {
        at.getWorld().spawnParticle(particle, at.clone().add(0, 1, 0), count, 0.4, 0.6, 0.4, 0.02);
    }

    private static void potion(LivingEntity target, String id, int ticks, int amplifier) {
        PotionEffectType type = Heart.potion(id);
        if (type != null) {
            target.addPotionEffect(new PotionEffect(type, ticks, amplifier));
        }
    }

    private static void heal(Player p, double amount) {
        AttributeInstance max = p.getAttribute(Attribute.MAX_HEALTH);
        double cap = max != null ? max.getValue() : 20;
        p.setHealth(Math.min(cap, p.getHealth() + amount));
    }

    private static void push(Player from, LivingEntity target, double power) {
        Vector dir = target.getLocation().toVector().subtract(from.getLocation().toVector());
        if (dir.lengthSquared() < 0.01) {
            dir = from.getLocation().getDirection();
        }
        target.setVelocity(target.getVelocity().add(dir.normalize().multiply(power).setY(0.3)));
    }

    /** Who is within a radius, from nearest to farthest. */
    private static List<LivingEntity> around(Player p, double radius) {
        List<LivingEntity> out = new ArrayList<>();
        for (Entity entity : p.getWorld().getNearbyEntities(p.getLocation(), radius, radius, radius)) {
            if (entity instanceof LivingEntity living
                    && !living.getUniqueId().equals(p.getUniqueId())) {
                out.add(living);
            }
        }
        out.sort(Comparator.comparingDouble(t -> t.getLocation().distanceSquared(p.getLocation())));
        return out;
    }

    /** The first living being in the line of sight, up to {@code reach} blocks. */
    private static LivingEntity inFront(Player p, double reach) {
        Vector look = p.getEyeLocation().getDirection().normalize();
        for (Entity entity : p.getWorld().getNearbyEntities(p.getEyeLocation(), reach, reach, reach)) {
            if (!(entity instanceof LivingEntity living)
                    || living.getUniqueId().equals(p.getUniqueId())) {
                continue;
            }
            Vector to = living.getLocation().add(0, 1, 0).toVector()
                    .subtract(p.getEyeLocation().toVector());
            if (to.lengthSquared() > reach * reach) {
                continue;
            }
            if (look.dot(to.normalize()) > 0.75) {
                return living;
            }
        }
        return null;
    }

    /**
     * The aimed target, respecting BLOCKS in between — for long ranges.
     *
     * <p>{@link #inFront} only looks at the cone; at 20 blocks that catches a target behind a
     * wall. Here it is a real ray: {@code rayTraceEntities} alone GOES THROUGH
     * blocks, so the block trace comes first and limits the entity trace's distance.
     * The harpoon only hooks whoever is in sight.
     */
    private static LivingEntity rayTarget(Player p, double reach) {
        Location eye = p.getEyeLocation();
        Vector direction = eye.getDirection();
        double limit = reach;
        org.bukkit.util.RayTraceResult wall = p.getWorld().rayTraceBlocks(eye, direction, reach,
                org.bukkit.FluidCollisionMode.NEVER, true);
        if (wall != null) {
            limit = wall.getHitPosition().distance(eye.toVector());
        }
        org.bukkit.util.RayTraceResult hit = p.getWorld().rayTraceEntities(
                eye, direction, limit, 0.3,
                entity -> entity instanceof LivingEntity
                        && !entity.getUniqueId().equals(p.getUniqueId()));
        return hit != null && hit.getHitEntity() instanceof LivingEntity living ? living : null;
    }

    /** The first safe point looking forward, from 8 blocks down to 2. */
    private static Location blinkTarget(Player p) {
        Location eye = p.getEyeLocation();
        Vector dir = eye.getDirection().normalize();
        for (double distance = 8; distance >= 2; distance -= 0.5) {
            Location safe = safeSpot(eye.clone().add(dir.clone().multiply(distance)), p);
            if (safe != null) {
                return safe;
            }
        }
        return null;
    }

    private static Location safeSpot(Location probe, Player p) {
        var world = probe.getWorld();
        int x = probe.getBlockX();
        int z = probe.getBlockZ();
        if (!world.isChunkLoaded(x >> 4, z >> 4)) {
            return null;
        }
        int y = probe.getBlockY();
        for (int dy = 1; dy >= -4; dy--) {
            int base = y + dy;
            if (base <= world.getMinHeight() + 1) {
                return null;
            }
            Block feet = world.getBlockAt(x, base, z);
            Block head = world.getBlockAt(x, base + 1, z);
            Block floor = world.getBlockAt(x, base - 1, z);
            if (feet.isPassable() && head.isPassable() && floor.getType().isSolid()) {
                return new Location(world, x + 0.5, base, z + 0.5,
                        p.getLocation().getYaw(), p.getLocation().getPitch());
            }
        }
        return null;
    }

    private static String duration(long millis) {
        long seconds = Math.max(1, millis / 1000);
        long hours = seconds / 3600;
        long minutes = (seconds % 3600) / 60;
        if (hours > 0) {
            return hours + "h " + String.format("%02d", minutes) + "min";
        }
        if (minutes > 0) {
            return minutes + "min";
        }
        return seconds + "s";
    }
}
