package dev.giomartins.minecraft.ndshearts;

import java.util.ArrayList;
import java.util.List;
import net.kyori.adventure.text.Component;
import org.bukkit.Location;
import org.bukkit.Particle;
import org.bukkit.Sound;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeInstance;
import org.bukkit.entity.Entity;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Player;
import org.bukkit.entity.Projectile;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.EntityDamageByEntityEvent;
import org.bukkit.event.entity.EntityDamageEvent;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;
import org.bukkit.util.Vector;

/**
 * Os efeitos de combate dos corações: {@code on_hit}, {@code on_crit} e
 * {@code on_damaged}.
 *
 * <p>## Por que um handler só
 *
 * {@code EntityDamageByEntityEvent} estende {@code EntityDamageEvent}. Dois
 * handlers (um para cada) seriam chamados no mesmo evento e a ordem entre eles
 * viraria a ordem de registro — frágil. Aqui entra tudo por {@code EntityDamageEvent}
 * e o caso “quem bateu” é um {@code instanceof} no meio.
 *
 * <p>## Crítico sem API de crítico
 *
 * O Bukkit não expõe “este golpe foi crítico”. As condições da vanilla são
 * conhecidas: caindo (fall distance > 0), fora do chão, fora da água, sem
 * veículo. É a mesma checagem que o servidor usa para desenhar a partícula de
 * crítico — aproximação suficiente para um gatilho de catálogo.
 *
 * <p>## Por que o {@link #APPLYING} existe
 *
 * {@code damage} e {@code explosion} chamam {@code damage()} da vítima, que
 * dispara OUTRO evento. Sem a trava, o efeito de “+dano” reentraria e viraria
 * loop. A trava só impede os EFEITOS do plugin no evento aninhado; o dano base
 * do servidor continua valendo.
 */
final class EffectsListener implements Listener {

    private static final ThreadLocal<Boolean> APPLYING = ThreadLocal.withInitial(() -> false);

    private final NdsHeartsPlugin plugin;

    EffectsListener(NdsHeartsPlugin plugin) {
        this.plugin = plugin;
    }

    @EventHandler(priority = EventPriority.NORMAL, ignoreCancelled = true)
    public void onDamage(EntityDamageEvent e) {
        if (APPLYING.get()) {
            return;
        }
        APPLYING.set(true);
        try {
            handle(e);
        } finally {
            APPLYING.set(false);
        }
    }

    private void handle(EntityDamageEvent e) {
        if (!(e.getEntity() instanceof LivingEntity target)) {
            return;
        }

        // ---------------------------------------------------------- quem leva
        if (target instanceof Player victim) {
            LivingEntity damager = e instanceof EntityDamageByEntityEvent be
                    ? meleeDamager(be.getDamager())
                    : null;
            for (Heart h : owned(victim)) {
                for (Heart.Effect fx : h.onDamaged()) {
                    if (!fx.rolls()) {
                        continue;
                    }
                    if (damaged(victim, damager, fx, e)) {
                        return;
                    }
                }
            }
            if (e.isCancelled()) {
                return;
            }
        }

        // ---------------------------------------------------------- quem bate
        if (!(e instanceof EntityDamageByEntityEvent be)) {
            return;
        }
        Player attacker = attackerOf(be.getDamager());
        if (attacker == null || attacker.getUniqueId().equals(target.getUniqueId())) {
            return;
        }
        boolean crit = isCritical(attacker);
        for (Heart h : owned(attacker)) {
            for (Heart.Effect fx : h.onHit()) {
                if (fx.rolls()) {
                    apply(attacker, target, fx);
                }
            }
            if (crit) {
                for (Heart.Effect fx : h.onCrit()) {
                    if (fx.rolls()) {
                        apply(attacker, target, fx);
                    }
                }
            }
        }
    }

    /**
     * Um efeito de defesa.
     *
     * @return {@code true} se o golpe foi cancelado (esquiva/desvio) e o resto
     *         do evento deve parar
     */
    private boolean damaged(Player victim, LivingEntity damager, Heart.Effect fx,
            EntityDamageEvent e) {
        switch (fx.type()) {
            case "dodge" -> {
                feedback(victim, "Esquiva!");
                e.setCancelled(true);
                return true;
            }
            case "deflect" -> {
                feedback(victim, "Desvio!");
                e.setCancelled(true);
                return true;
            }
            case "heal" -> heal(victim, fx.amount());
            case "reflect_fire" -> {
                if (damager != null) {
                    damager.setFireTicks(Math.max(damager.getFireTicks(), fx.ticks()));
                    damager.getWorld().spawnParticle(Particle.FLAME,
                            damager.getLocation().add(0, 1, 0), 20, 0.3, 0.6, 0.3, 0.02);
                }
            }
            case "thorns" -> {
                if (damager != null && !damager.getUniqueId().equals(victim.getUniqueId())) {
                    double amount = fx.amount() <= 0 ? 2 : fx.amount();
                    damager.damage(amount, victim);
                    victim.getWorld().playSound(victim.getLocation(),
                            Sound.ENCHANT_THORNS_HIT, 0.9f, 1.1f);
                    victim.getWorld().spawnParticle(Particle.CRIT,
                            damager.getLocation().add(0, 1, 0), 12, 0.3, 0.4, 0.3, 0.1);
                }
            }
            case "ink" -> {
                if (damager != null) {
                    damager.addPotionEffect(new PotionEffect(PotionEffectType.BLINDNESS, 60, 0));
                    damager.addPotionEffect(new PotionEffect(PotionEffectType.NAUSEA, 80, 0));
                    damager.getWorld().spawnParticle(Particle.SQUID_INK,
                            damager.getLocation().add(0, 1, 0), 30, 0.5, 0.6, 0.5, 0.02);
                }
            }
            default -> { }
        }
        return false;
    }

    private void apply(Player attacker, LivingEntity target, Heart.Effect fx) {
        switch (fx.type()) {
            case "fire" -> target.setFireTicks(Math.max(target.getFireTicks(), fx.ticks()));
            case "slow" -> potion(target, "slowness", fx);
            case "poison" -> potion(target, "poison", fx);
            case "wither" -> potion(target, "wither", fx);
            case "levitation" -> potion(target, "levitation", fx);
            case "mining_fatigue" -> potion(target, "mining_fatigue", fx);
            case "blindness" -> potion(target, "blindness", fx);
            case "weakness" -> potion(target, "weakness", fx);
            case "nausea" -> potion(target, "nausea", fx);
            case "hunger" -> potion(target, "hunger", fx);
            case "darkness" -> potion(target, "darkness", fx);
            case "glowing" -> potion(target, "glowing", fx);
            case "explosion" -> explosion(attacker, target, fx);
            case "knockback" -> knockback(attacker, target, fx.power());
            case "damage" -> target.damage(fx.amount(), attacker);
            case "heal" -> heal(attacker, fx.amount());
            case "lifesteal" -> heal(attacker, fx.amount());
            default -> { }
        }
    }

    private void potion(LivingEntity target, String id, Heart.Effect fx) {
        PotionEffectType type = Heart.potion(id);
        if (type != null) {
            target.addPotionEffect(new PotionEffect(type, fx.ticks(), fx.amplifier()));
        }
    }

    /**
     * Explosão pequena: efeito visual + dano + empurrão, SEM quebrar bloco.
     *
     * <p>Uma {@code createExplosion} de verdade destruiria o terreno em PvP e
     * acertaria o próprio atacante. O que o jogador sente é a mesma coisa: boom,
     * dano a mais e a vítima voando.
     */
    private void explosion(Player attacker, LivingEntity target, Heart.Effect fx) {
        Location at = target.getLocation();
        at.getWorld().spawnParticle(Particle.EXPLOSION, at, 1);
        at.getWorld().playSound(at, Sound.ENTITY_GENERIC_EXPLODE, 1f, 1.2f);
        target.damage(Math.max(1.0, 3.0 * fx.power()), attacker);
        knockback(attacker, target, fx.power());
    }

    private void knockback(Player attacker, LivingEntity target, double power) {
        Vector dir = target.getLocation().toVector()
                .subtract(attacker.getLocation().toVector());
        if (dir.lengthSquared() < 0.01) {
            dir = attacker.getLocation().getDirection();
        }
        dir = dir.normalize().multiply(power).setY(0.4);
        target.setVelocity(target.getVelocity().add(dir));
    }

    private void heal(Player p, double amount) {
        AttributeInstance max = p.getAttribute(Attribute.MAX_HEALTH);
        double cap = max != null ? max.getValue() : 20;
        p.setHealth(Math.min(cap, p.getHealth() + amount));
    }

    private void feedback(Player p, String text) {
        p.sendActionBar(Component.text(text));
        p.getWorld().spawnParticle(Particle.CLOUD, p.getLocation().add(0, 1, 0),
                14, 0.4, 0.5, 0.4, 0.05);
        p.playSound(p.getLocation(), Sound.ENTITY_PLAYER_ATTACK_SWEEP, 1f, 1.4f);
    }

    /**
     * Crítico da vanilla: caindo, fora do chão, fora da água, sem veículo.
     */
    static boolean isCritical(Player p) {
        return p.getFallDistance() > 0
                && !p.isOnGround()
                && !p.isInWater()
                && p.getVehicle() == null;
    }

    /** O jogador por trás do golpe, inclusive flecha/tridente. */
    static Player attackerOf(Entity damager) {
        if (damager instanceof Player p) {
            return p;
        }
        if (damager instanceof Projectile proj && proj.getShooter() instanceof Player p) {
            return p;
        }
        return null;
    }

    /** A entidade viva por trás do golpe (para fogo, espinhos, tinta). */
    private static LivingEntity meleeDamager(Entity damager) {
        if (damager instanceof LivingEntity living) {
            return living;
        }
        if (damager instanceof Projectile proj && proj.getShooter() instanceof LivingEntity living) {
            return living;
        }
        return null;
    }

    private List<Heart> owned(Player p) {
        List<Heart> out = new ArrayList<>();
        for (String kind : plugin.activeKinds(p.getUniqueId())) {
            Heart h = plugin.catalog.get(kind);
            if (h != null) {
                out.add(h);
            }
        }
        return out;
    }
}
