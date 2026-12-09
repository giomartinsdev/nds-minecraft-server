package dev.giomartins.minecraft.nascerdosol;

import java.util.concurrent.ThreadLocalRandom;
import org.bukkit.entity.IronGolem;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.CreatureSpawnEvent;

/**
 * Reduz o golem de ferro que NASCE DE VILA, sem tocar no golem construído pelo
 * jogador.
 *
 * <p>## Por que um listener, e não config
 *
 * O Purpur expõe {@code mobs.villager.spawn-iron-golem.radius/limit}; o Paper não.
 * O {@code purpur.yml} que veio no backup é inerte aqui (o servidor roda Paper
 * 26.3) e não adianta editá-lo. A alternativa portátil é reagir ao evento que o
 * próprio Paper dispara: {@link CreatureSpawnEvent} com
 * {@link CreatureSpawnEvent.SpawnReason#VILLAGE_DEFENSE}.
 *
 * <p>## O que NÃO é nerfado
 *
 * - {@code BUILD_IRONGOLEM} (abóbora + 4 blocos de ferro) continua 100%.
 * - Golem de spawn egg, comando, spawner e {@code isPlayerCreated()} idem.
 * - Golem que já existe não é removido: o efeito é na TAXA e no TETO por área,
 *   que é o que uma farm de ferro explora.
 *
 * <p>## As duas alavancas
 *
 * {@code balance.iron-golem-spawn-chance} é a fração que passa (0..1). Sozinha
 * ela atrasa a produção, mas a vila tenta de novo; {@code
 * balance.iron-golem-limit} fecha o cerco: se já há N golems de vila no raio
 * configurado, a tentativa é cancelada. As duas juntas reduzem sem zerar.
 */
final class GolemSpawnControl implements Listener {

    private final NascerDoSolPlugin plugin;

    GolemSpawnControl(NascerDoSolPlugin plugin) {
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

        PluginSettings settings = plugin.settings();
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
     * A regra pura, sem Bukkit: chance primeiro (barato), teto depois.
     *
     * <p>{@code sample} é {@code [0,1)}. Com {@code chance == 1} tudo passa; com
     * {@code chance == 0} nada passa.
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
