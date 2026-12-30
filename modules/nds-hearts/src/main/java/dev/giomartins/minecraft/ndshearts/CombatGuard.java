package dev.giomartins.minecraft.ndshearts;

import java.util.Map;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.NamedTextColor;
import org.bukkit.GameMode;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Player;
import org.bukkit.entity.Projectile;
import org.bukkit.entity.TNTPrimed;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.EntityDamageByEntityEvent;
import org.bukkit.event.entity.EntityDamageEvent;

/**
 * HE9 — "accidental" death does not become heart theft.
 *
 * <p>## The hole
 *
 * {@link KillListener} only rolls the loss when {@code getKiller() == null}.
 * Sword PvP never takes a heart — but lava, fall, TNT, void, drowning and
 * mobs also have no killer. Whoever wants to take a heart does not need to kill:
 * they need to push, light or wait. The chance (10–60% per death) does the rest.
 *
 * <p>## The rule
 *
 * A death without a killer only counts as natural if the victim is truly
 * alone: no player within {@code guard.witness-radius} at the moment
 * of death and no player damage (including TNT lit by a player) in the
 * last {@code guard.witness-seconds}. Pushing into lava requires being
 * close; blowing up/logging out is already a case for logs and moderation.
 *
 * <p>Respawn protection
 *
 * In the {@code guard.grace-seconds} after respawning, damage is cancelled to
 * prevent spawn kill. Attacking ends the protection immediately — otherwise it becomes a free hit
 * on someone coming back. VOID is not cancelled on purpose: cancelling it would leave
 * the player falling forever below the world.
 */
final class CombatGuard implements Listener {

    private final NdsHeartsPlugin plugin;

    /** victim uuid -> instant of the last damage caused by a player. */
    private final Map<UUID, Long> lastPlayerHit = new ConcurrentHashMap<>();

    /** uuid -> instant when respawn protection ends. */
    private final Map<UUID, Long> graceUntil = new ConcurrentHashMap<>();

    CombatGuard(NdsHeartsPlugin plugin) {
        this.plugin = plugin;
    }

    void start() {
        // Cheap: iterates only online players and, in practice, only those who respawned.
        plugin.getServer().getScheduler().runTaskTimer(plugin, this::tick, 20L, 20L);
    }

    void forget(Player p) {
        lastPlayerHit.remove(p.getUniqueId());
        graceUntil.remove(p.getUniqueId());
    }

    /**
     * Was the victim alone enough for the death to be natural?
     *
     * <p>It is the gate of {@link KillListener#onPlayerDeath}. Also used by the
     * log: when it returns {@code false}, the death costs no heart.
     */
    boolean aloneAtDeath(Player victim) {
        long now = System.currentTimeMillis();
        Long hit = lastPlayerHit.get(victim.getUniqueId());
        boolean hitRecently = hit != null && now - hit <= windowMs();
        return Rules.naturalAllowed(hitRecently, nearestPlayer(victim), radius());
    }

    /** Starts respawn protection (called in {@code PlayerRespawnEvent}). */
    void grace(Player p) {
        int seconds = graceSeconds();
        if (seconds <= 0) {
            return;
        }
        graceUntil.put(p.getUniqueId(), System.currentTimeMillis() + seconds * 1000L);
        p.sendActionBar(Component.text("Proteção de respawn: " + seconds + "s",
                NamedTextColor.AQUA));
    }

    /**
     * "Real" player damage: melee, projectile and lit TNT.
     *
     * <p>TNT is the incident case: {@code getKiller()} is null, but
     * {@code TNTPrimed} remembers who lit it. Counting that closes the window of
     * "light it and walk away".
     */
    private static Player attacker(Entity damager) {
        if (damager instanceof Player p) {
            return p;
        }
        if (damager instanceof Projectile proj && proj.getShooter() instanceof Player p) {
            return p;
        }
        if (damager instanceof TNTPrimed tnt && tnt.getSource() instanceof Player p) {
            return p;
        }
        return null;
    }

    private double nearestPlayer(Player victim) {
        double best = Double.MAX_VALUE;
        for (Player other : victim.getWorld().getPlayers()) {
            if (other.getUniqueId().equals(victim.getUniqueId())
                    || other.isDead()
                    || other.getGameMode() == GameMode.SPECTATOR
                    || other.getGameMode() == GameMode.CREATIVE) {
                continue;
            }
            double distance = other.getLocation().distance(victim.getLocation());
            if (distance < best) {
                best = distance;
            }
        }
        return best;
    }

    @EventHandler(priority = EventPriority.MONITOR, ignoreCancelled = true)
    public void onPlayerDamage(EntityDamageByEntityEvent e) {
        if (!(e.getEntity() instanceof Player victim)) {
            return;
        }
        Player damager = attacker(e.getDamager());
        if (damager == null || damager.getUniqueId().equals(victim.getUniqueId())) {
            return;
        }
        lastPlayerHit.put(victim.getUniqueId(), System.currentTimeMillis());
    }

    @EventHandler(priority = EventPriority.HIGHEST, ignoreCancelled = true)
    public void onGraceDamage(EntityDamageEvent e) {
        if (!(e.getEntity() instanceof Player p) || !graced(p)) {
            return;
        }
        // Void: cancelling it would leave the player falling forever.
        if (e.getCause() == EntityDamageEvent.DamageCause.VOID) {
            return;
        }
        e.setCancelled(true);
    }

    @EventHandler(priority = EventPriority.HIGHEST)
    public void onGraceAttack(EntityDamageByEntityEvent e) {
        Player damager = attacker(e.getDamager());
        if (damager != null && graced(damager)) {
            graceUntil.remove(damager.getUniqueId());
            damager.sendActionBar(Component.text("Proteção encerrada: você atacou.",
                    NamedTextColor.GRAY));
        }
    }

    private void tick() {
        long now = System.currentTimeMillis();
        for (Player p : plugin.getServer().getOnlinePlayers()) {
            Long until = graceUntil.get(p.getUniqueId());
            if (until == null) {
                continue;
            }
            long left = until - now;
            if (left <= 0) {
                graceUntil.remove(p.getUniqueId());
                p.sendActionBar(Component.empty());
                continue;
            }
            p.sendActionBar(Component.text("Proteção de respawn: " + ((left + 999) / 1000) + "s",
                    NamedTextColor.AQUA));
        }
    }

    private boolean graced(Player p) {
        Long until = graceUntil.get(p.getUniqueId());
        if (until == null) {
            return false;
        }
        if (System.currentTimeMillis() >= until) {
            graceUntil.remove(p.getUniqueId());
            return false;
        }
        return true;
    }

    private double radius() {
        return plugin.rules == null ? 10 : plugin.rules.guardRadius;
    }

    private long windowMs() {
        return (plugin.rules == null ? 15 : plugin.rules.guardWindowSeconds) * 1000L;
    }

    private int graceSeconds() {
        return plugin.rules == null ? 10 : plugin.rules.graceSeconds;
    }
}
