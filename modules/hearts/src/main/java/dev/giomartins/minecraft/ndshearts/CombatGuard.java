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
 * HE9 — a morte "acidental" não vira roubo de coração.
 *
 * <p>## O furo
 *
 * {@link KillListener} só rolla a perda quando {@code getKiller() == null}.
 * PvP de espada nunca tira coração — mas lava, queda, TNT, void, afogamento e
 * mob também não têm assassino. Quem quer tirar um coração não precisa matar:
 * precisa empurrar, acender ou esperar. A chance (10–60% por morte) faz o resto.
 *
 * <p>## A regra
 *
 * A morte sem assassino só conta como natural se a vítima estiver realmente
 * sozinha: nenhum jogador num raio de {@code guard.witness-radius} no momento
 * da morte e nenhum dano de jogador (inclusive TNT acesa por jogador) nos
 * últimos {@code guard.witness-seconds}. Empurrar para a lava exige estar
 * perto; explodir/logar já é caso de log e moderação.
 *
 * <p>## Proteção de respawn
 *
 * Nos {@code guard.grace-seconds} depois de renascer, o dano é cancelado para
 * impedir spawn kill. Atacar encerra a proteção na hora — senão vira hit grátis
 * em quem está voltando. O VOID não é cancelado de propósito: cancelar deixaria
 * o jogador caindo para sempre abaixo do mundo.
 */
final class CombatGuard implements Listener {

    private final NdsHeartsPlugin plugin;

    /** uuid da vítima -> instante do último dano causado por jogador. */
    private final Map<UUID, Long> lastPlayerHit = new ConcurrentHashMap<>();

    /** uuid -> instante em que a proteção de respawn acaba. */
    private final Map<UUID, Long> graceUntil = new ConcurrentHashMap<>();

    CombatGuard(NdsHeartsPlugin plugin) {
        this.plugin = plugin;
    }

    void start() {
        // Barato: itera só quem está online e, na prática, só quem renasceu.
        plugin.getServer().getScheduler().runTaskTimer(plugin, this::tick, 20L, 20L);
    }

    void forget(Player p) {
        lastPlayerHit.remove(p.getUniqueId());
        graceUntil.remove(p.getUniqueId());
    }

    /**
     * A vítima estava sozinha o bastante para a morte ser natural?
     *
     * <p>É o portão de {@link KillListener#onPlayerDeath}. Também usado pelo
     * log: quando devolve {@code false}, a morte não custa coração.
     */
    boolean aloneAtDeath(Player victim) {
        long now = System.currentTimeMillis();
        Long hit = lastPlayerHit.get(victim.getUniqueId());
        boolean hitRecently = hit != null && now - hit <= windowMs();
        return Rules.naturalAllowed(hitRecently, nearestPlayer(victim), radius());
    }

    /** Começa a proteção de respawn (chamado no {@code PlayerRespawnEvent}). */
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
     * Dano de jogador "de verdade": corpo a corpo, projétil e TNT acesa.
     *
     * <p>TNT é o caso do incidente: {@code getKiller()} fica nulo, mas o
     * {@code TNTPrimed} guarda quem acendeu. Contar isso fecha a janela de
     * "acende e sai de perto".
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
        // Void: cancelar deixaria o jogador caindo para sempre.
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
