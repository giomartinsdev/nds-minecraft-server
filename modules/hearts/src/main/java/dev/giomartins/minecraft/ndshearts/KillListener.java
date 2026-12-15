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
 * Mortes: conquista por PvE e risco da morte natural.
 *
 * <p>## PvE — modelo encounter
 *
 * Cada abate rola, por coração ligado àquele mob, uma chance de soltar a posse
 * direto (sem item no chão). O roll e a concessão ficam em
 * {@link NdsHeartsPlugin#encounterAward}, porque dependem do preço de
 * reconquista e do teto. O contador antigo (`mob_kill`) continua aceito.
 *
 * <p>## Fonte: selvagem por padrão
 *
 * Spawner, ovo e `/summon` não rolam nos corações normais — senão "encontrar no
 * mundo" vira farm de spawner. A exceção é o coração marcado
 * {@code source: any} (mobs que não existem no overworld).
 *
 * <p>## PvP — NÃO transfere nada
 *
 * Matar outro jogador não rouba coração nenhum. A posse só muda por conquista,
 * por craft/uso do vale, por doação (a coleção tem a tela de dar) e pelo anúncio
 * na loja. No anúncio o coração NÃO vira item: o dono continua com a posse até a
 * compra, e quem compra vira dono direto. O vale de craft continua existindo
 * como item de uso, mas não é o caminho de venda da coleção.
 *
 * <p>## Morte SEM assassino — risco proporcional
 *
 * Lava, queda, mob, void: a chance de perder 1 coração cresce com o tamanho da
 * coleção (HE3), nunca tira o último e devolve o coração ao pool mais caro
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
        // PlayerDeathEvent estende EntityDeathEvent: o caso PvP é tratado abaixo.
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
        // Config antiga: contador de abates. O catálogo novo não usa, mas um
        // config.yml não atualizado não pode simplesmente parar de premiar.
        for (Heart h : plugin.catalog.mobAcquisitions(dead.getType())) {
            plugin.award(killer, h);
        }
    }

    /**
     * O mob nasceu "no mundo" ou foi fabricado (spawner/ovo/comando)?
     *
     * <p>O {@code fromMobSpawner()} sozinho não cobre ovo nem `/summon`; o
     * motivo de spawn cobre os três. Tudo que não é explicitamente artificial
     * conta como selvagem — raid, patrulha, infecção de aldeão, pérola de
     * enderman e afins são encontros naturais no overworld.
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
     * Necromante: mobs mortos por perto deixam uma alma.
     *
     * <p>Não é item de inventário — é um orbe de XP extra que nasce onde o mob
     * morreu. O dono do coração ganha o XP se estiver a 8 blocos; longe disso,
     * nada acontece. Mantém a regra "coração não gera item": nada que dê para
     * guardar, vender ou duplicar.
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
            // `expToDrop` já é o XP do mob; somar 1 evita mob de XP 0 (galinha)
            // não dar nada.
            e.setDroppedExp(Math.max(1, e.getDroppedExp()));
            at.getWorld().spawnParticle(Particle.SOUL, at.clone().add(0, 0.5, 0),
                    8, 0.3, 0.3, 0.3, 0.01);
            break;
        }
    }

    @EventHandler(priority = EventPriority.LOW)
    public void onPlayerDeath(PlayerDeathEvent e) {
        // PvP não transfere coração: o abate terminou, o assassino não leva
        // nada e a vítima também não paga a regra de morte natural — o risco
        // de HE3 é só para morte SEM assassino (mob, queda, lava, void).
        if (e.getEntity().getKiller() != null) {
            return;
        }
        // HE9: "sem assassino" não é o mesmo que "sozinho". Empurrar na lava,
        // acender TNT e sair, derrubar no void: nada disso tem killer, e tudo
        // isso é o time adversário. Só rola a perda se a vítima estava só.
        if (plugin.combat != null && !plugin.combat.aloneAtDeath(e.getEntity())) {
            plugin.getLogger().fine(e.getEntity().getName()
                    + " morreu com jogador por perto: morte não conta como natural");
            return;
        }
        plugin.naturalDeath(e.getEntity());
    }
}
