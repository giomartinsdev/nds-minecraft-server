package dev.giomartins.minecraft.nascerdosol;

import java.util.concurrent.ThreadLocalRandom;
import org.bukkit.plugin.Plugin;
import org.bukkit.entity.IronGolem;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.CreatureSpawnEvent;

/**
 * Reduces the iron golem that SPAWNS IN A VILLAGE, without touching the golem
 * built by the player.
 *
 * <p>## Why a listener and not config
 *
 * Purpur exposes {@code mobs.villager.spawn-iron-golem.radius/limit}; Paper does
 * not. The {@code purpur.yml} that came in the backup is inert here (the server
 * runs Paper 26.3), and editing it does no good. The portable alternative is to
 * react to the event Paper itself fires: {@link CreatureSpawnEvent} with
 * {@link CreatureSpawnEvent.SpawnReason#VILLAGE_DEFENSE}.
 *
 * <p>## What is NOT nerfed
 *
 * - {@code BUILD_IRONGOLEM} (pumpkin + 4 iron blocks) remains 100%.
 * - Golem from a spawn egg, command, spawner and {@code isPlayerCreated()} as well.
 * - An existing golem is not removed: the effect is on the RATE and the CAP per
 *   area, which is what an iron farm exploits.
 *
 * <p>## The two levers
 *
 * {@code balance.iron-golem-spawn-chance} is the fraction that passes (0..1). On
 * its own it slows production, but the village tries again;
 * {@code balance.iron-golem-limit} closes the gate: if there are already N
 * village golems within the configured radius, the attempt is cancelled. Both
 * together reduce without zeroing out.
 */
public final class GolemSpawnControl implements Listener {

    private final Plugin plugin;

    public GolemSpawnControl(Plugin plugin) {
        this.plugin = plugin;
    }

    @EventHandler(priority = EventPriority.HIGHEST, ignoreCancelled = true)
    public void onCreatureSpawn(CreatureSpawnEvent event) {
        if (event.getSpawnReason() != CreatureSpawnEvent.SpawnReason.VILLAGE_DEFENSE) {
            return;
        }
        if (!(event.getEntity() instanceof IronGolem golem) || golem.isPlayerCreated()) {
            return;
        }

        PluginSettings settings = NdsRuntime.settings();
        if (settings == null) {
            return;
        }
        int existing = settings.ironGolemLimit() > 0
                ? countVillageGolems(golem, settings.ironGolemRadius())
                : 0;
        if (!allow(settings.ironGolemSpawnChance(), settings.ironGolemLimit(),
                existing, ThreadLocalRandom.current().nextDouble())) {
            event.setCancelled(true);
        }
    }

    /**
     * The pure rule, without Bukkit: chance first (cheap), cap second.
     *
     * <p>{@code sample} is {@code [0,1)}. With {@code chance == 1} everything
     * passes; with {@code chance == 0} nothing passes.
     */
    static boolean allow(double chance, int limit, int existing, double sample) {
        if (chance <= 0.0) {
            return false;
        }
        if (limit > 0 && existing >= limit) {
            return false;
        }
        return sample < chance;
    }

    private static int countVillageGolems(IronGolem fresh, int radius) {
        int count = 0;
        for (org.bukkit.entity.Entity entity : fresh.getWorld()
                .getNearbyEntities(fresh.getLocation(), radius, radius, radius)) {
            if (entity instanceof IronGolem golem && !golem.isPlayerCreated()) {
                count++;
            }
        }
        return count;
    }
}
