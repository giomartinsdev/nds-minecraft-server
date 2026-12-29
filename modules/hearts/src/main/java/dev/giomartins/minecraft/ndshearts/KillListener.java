package dev.giomartins.minecraft.ndshearts;

import org.bukkit.Location;
import org.bukkit.Particle;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.CreatureSpawnEvent;
import org.bukkit.event.entity.EntityDeathEvent;
import org.bukkit.event.entity.PlayerDeathEvent;

/**
 * Deaths: PvE acquisition and natural death risk.
 *
 * <p>## PvE — encounter model
 *
 * Each kill rolls, for each heart linked to that mob, a chance to drop ownership
 * directly (no item on the ground). The roll and grant live in
 * {@link NdsHeartsPlugin#encounterAward}, because they depend on the reclaim
 * price and the cap. The old counter (`mob_kill`) remains accepted.
 *
 * <p>## Source: wild by default
 *
 * Spawner, egg and `/summon` do not roll on normal hearts — otherwise "find in the
 * world" becomes a spawner farm. The exception is a heart marked
 * {@code source: any} (mobs that do not exist in the overworld).
 *
 * <p>## PvP — transfers NOTHING
 *
 * Killing another player steals no heart. Ownership only changes by acquisition,
 * by crafting/using the voucher, by donation (the collection has the give screen) and by the shop
 * listing. In the listing the heart does NOT become an item: the owner keeps ownership until
 * purchase, and whoever buys becomes owner directly. The craft voucher still exists
 * as a use item, but it is not the collection's sale path.
 *
 * <p>Death WITHOUT a killer — proportional risk
 *
 * Lava, fall, mob, void: the chance of losing 1 heart grows with the size of the
 * collection (HE3), never takes the last one and returns the heart to the pool more expensively
 * (HE5).
 */
final class KillListener implements Listener {

    private final NdsHeartsPlugin plugin;

    KillListener(NdsHeartsPlugin plugin) {
        this.plugin = plugin;
    }

    @EventHandler(priority = EventPriority.LOW)
    public void onMobDeath(EntityDeathEvent e) {
        LivingEntity dead = e.getEntity();
        // PlayerDeathEvent extends EntityDeathEvent: the PvP case is handled below.
        if (dead instanceof Player) {
            return;
        }
        Player killer = dead.getKiller();
        if (killer == null) {
            return;
        }
        boolean wild = wild(dead);
        for (Heart h : plugin.catalog.encounterAcquisitions(dead.getType())) {
            plugin.encounterAward(killer, h, wild);
        }
        // Old config: kill counter. The new catalog does not use it, but a
        // config.yml that has not been updated cannot simply stop rewarding.
        for (Heart h : plugin.catalog.mobAcquisitions(dead.getType())) {
            plugin.award(killer, h);
        }
    }

    /**
     * Was the mob born "in the world" or manufactured (spawner/egg/command)?
     *
     * <p>{@code fromMobSpawner()} alone does not cover eggs or `/summon`; the
     * spawn reason covers all three. Everything that is not explicitly artificial
     * counts as wild — raid, patrol, villager infection, enderman pearl and the like are natural
     * encounters in the overworld.
     */
    private static boolean wild(LivingEntity dead) {
        CreatureSpawnEvent.SpawnReason reason = dead.getEntitySpawnReason();
        if (reason == null) {
            return true;
        }
        return switch (reason) {
            case SPAWNER, TRIAL_SPAWNER, OMINOUS_ITEM_SPAWNER,
                    SPAWNER_EGG, EGG, DISPENSE_EGG, COMMAND, CUSTOM -> false;
            default -> true;
        };
    }

    /**
     * Necromancer: mobs killed nearby leave a soul.
     *
     * <p>It is not an inventory item — it is an extra XP orb that spawns where the mob
     * died. The heart's owner gets the XP if they are within 8 blocks; beyond that,
     * nothing happens. It keeps the rule "a heart does not generate an item": nothing that can be
     * stored, sold or duplicated.
     */
    @EventHandler(priority = EventPriority.MONITOR)
    public void onSoulHarvest(EntityDeathEvent e) {
        LivingEntity dead = e.getEntity();
        if (dead instanceof Player || dead.getKiller() != null) {
            return;
        }
        Location at = dead.getLocation();
        for (Player p : at.getWorld().getPlayers()) {
            if (p.getLocation().distanceSquared(at) > 64) {
                continue;
            }
            if (!plugin.owns(p, "soul_harvest")) {
                continue;
            }
            // `expToDrop` is already the mob's XP; adding 1 avoids a 0-XP mob (chicken)
            // giving nothing.
            e.setDroppedExp(Math.max(1, e.getDroppedExp()));
            at.getWorld().spawnParticle(Particle.SOUL, at.clone().add(0, 0.5, 0),
                    8, 0.3, 0.3, 0.3, 0.01);
            break;
        }
    }

    @EventHandler(priority = EventPriority.LOW)
    public void onPlayerDeath(PlayerDeathEvent e) {
        // PvP does not transfer a heart: the kill ended, the killer takes
        // nothing and the victim also does not pay the natural death rule — the risk
        // of HE3 is only for death WITHOUT a killer (mob, fall, lava, void).
        if (e.getEntity().getKiller() != null) {
            return;
        }
        // HE9: "no killer" is not the same as "alone". Pushing into lava,
        // lighting TNT and leaving, knocking into the void: none of these has a killer, and all
        // of them are the opposing team. The loss rolls only if the victim was alone.
        if (plugin.combat != null && !plugin.combat.aloneAtDeath(e.getEntity())) {
            plugin.getLogger().fine(e.getEntity().getName()
                    + " morreu com jogador por perto: morte não conta como natural");
            return;
        }
        plugin.naturalDeath(e.getEntity());
    }
}
