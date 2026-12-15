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
 * As passivas de CÓDIGO — as que nenhuma poção cobre.
 *
 * <p>Escalar parede, atirar sem flecha, não sentir fome, não ser perseguido:
 * são eventos e uma tarefa, não efeitos. Cada uma pergunta "quem tem a posse?"
 * na hora, então perder o coração desliga a habilidade no mesmo instante.
 *
 * <p>## A tarefa periódica
 *
 * A cada 3 ticks, só os jogadores online, e só quem tem passiva que precisa de
 * tick (escalar, flutuar na lava, aura). Com 20 jogadores é ruído — não uma
 * segunda thread.
 *
 * <p>## Onde ficam os casts
 *
 * Aqui não. Cast é o botão (F no PC, 3 agachadas no celular) e mora no {@link CastListener}; esta
 * classe é o que o jogador NÃO aperta.
 */
final class PassiveListener implements Listener {

    private static final int[][] SIDES = {{1, 0}, {-1, 0}, {0, 1}, {0, -1}};
    private static final int AURA_RADIUS = 8;
    /** Até quantos lobos um único dono buffa por tick (anti-lag de pet). */
    private static final int PACK_MAX = 8;

    private final NdsHeartsPlugin plugin;
    /** uuid -> está subindo parede agora (para cancelar ao soltar o agachamento). */
    private final Set<UUID> climbing = ConcurrentHashMap.newKeySet();

    PassiveListener(NdsHeartsPlugin plugin) {
        this.plugin = plugin;
    }

    void start() {
        Bukkit.getScheduler().runTaskTimer(plugin, this::tick, 40L, 3L);
    }

    /** Esquece o estado em memória do jogador (chamado no quit). */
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
     * Arpão: com pouca vida, o corpo acelera sozinho.
     *
     * <p>Uma vez por minuto: abaixo de 4 corações, Speed II por 5s. A recarga
     * usa a mesma tabela persistida dos casts, então relog não devolve o efeito.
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
     * Phantom: à noite, AGACHADO no ar, o corpo planeia.
     *
     * <p>É queda controlada, não voo: corta a velocidade vertical e empurra na
     * direção do olhar. Soltar o agachamento devolve a queda normal na hora — o
     * mesmo contrato do {@link #climb(Player)}, para o jogador nunca ficar
     * "grudado" sem entender por quê. De dia não faz nada: o phantom queima.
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

    /** Lobo: seus lobos domados por perto correm junto com você. */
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
            // Não rebaixa um Speed mais forte/longo (ex.: o uivo do coração).
            PotionEffect current = wolf.getPotionEffect(PotionEffectType.SPEED);
            if (current != null && (current.getAmplifier() > 0 || current.getDuration() > 40)) {
                continue;
            }
            wolf.addPotionEffect(aura);
        }
    }

    /**
     * Aranha: sobe parede AGACHADO.
     *
     * <p>Sem agachar, encostar na parede não faz nada — subir sem pedir estava
     * empurrando o jogador para cima em escada, cerca e canto de casa. Segurar
     * agachado é o pedido explícito: soltou no meio da parede, o impulso para e
     * a gravidade retoma (a escalada é cancelada, não fica "grudada").
     */
    private void climb(Player p) {
        if (!p.isSneaking()) {
            // Soltou o agachamento no meio da parede: a escalada é cancelada e o
            // corpo volta a cair na hora. Sem isto o impulso do último tick
            // continuava subindo meio bloco — o "fica grudado" que o dono viu.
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
     * Retorno: perto da própria cama, a vida se recupera sozinha.
     *
     * <p>Era pra ser `saturation` aqui — só que fome é a passiva do ZUMBI, e dois
     * corações dando a mesma coisa é o catálogo chato que o `ConfigCheck` existe
     * para impedir. Regeneração só em casa cabe no tema ("a casa puxa você de
     * volta") e não pisa em ninguém.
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

    /** Strider: lava vira água quente — flutua em vez de afundar. */
    private void floatLava(Player p) {
        if (p.getLocation().getBlock().getType() != Material.LAVA) {
            return;
        }
        Vector v = p.getVelocity();
        v.setY(Math.max(v.getY(), 0.12));
        p.setVelocity(v);
    }

    /** Allay: Velocidade para todo mundo a até 8 blocos. */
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

    // ------------------------------------------------------------------ eventos

    /**
     * Jardineiro: colher plantação madura replanta sozinho.
     *
     * <p>Sem isto o jogador colhe e fica com o bloco vazio; com isto o mesmo
     * bloco volta como semente no mesmo tick. Só em {@code Ageable} maduro —
     * plantar em bloco vazio não é "replantar".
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
        // Um tick depois: o vanilla ainda vai processar o drop e o estado.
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

    /** Bibliotecário: metade a mais de experiência. */
    @EventHandler(priority = EventPriority.HIGH, ignoreCancelled = true)
    public void onExp(PlayerExpChangeEvent e) {
        if (e.getAmount() > 0 && plugin.owns(e.getPlayer(), "scholar")) {
            e.setAmount(e.getAmount() + (e.getAmount() + 1) / 2);
        }
    }

    /**
     * Esqueleto: atirar não gasta flecha.
     *
     * <p>{@code setConsumeArrow} é alias de {@code setConsumeItem} no 26.3
     * (mesmo bytecode) — o consumo em si já era zerado. O que faltava é o caso
     * que o dono viu: **sem nenhuma flecha** o vanilla não começa o saque, e sem
     * saque este evento nunca dispara. Ver {@link #onDrawBow}.
     */
    @EventHandler(priority = EventPriority.HIGH, ignoreCancelled = true)
    public void onShoot(EntityShootBowEvent e) {
        if (!(e.getEntity() instanceof Player p) || !plugin.owns(p, "arrow_hoard")) {
            return;
        }
        e.setConsumeArrow(false);
    }

    /**
     * Esqueleto: o arco nunca fica sem munição.
     *
     * <p>O vanilla nem começa o saque quando o inventário não tem flecha, e sem
     * saque o {@code EntityShootBowEvent} nunca dispara — não adianta zerar o
     * consumo de uma flecha que não existe. Então, no clique com o arco na mão,
     * se a aljava estiver vazia, entra UMA flecha. Somada ao consumo zero, ela
     * fica para sempre: é uma aljava de um slot, não um item por tiro.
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

    /** Raposa: monstros desistem de te perseguir com frequência. */
    @EventHandler(ignoreCancelled = true)
    public void onTarget(EntityTargetLivingEntityEvent e) {
        // Lobo: selvagem não escolhe quem tem a matilha como presa.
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
     * Sentinela: um golpe fatal, uma vez por dia, deixa 1 coração.
     *
     * <p>Roda no {@code LOWEST} — antes de qualquer outro plugin cancelar ou
     * reduzir. Se o dano que chega mata, ele é cortado para o que falta para
     * sobrar 1 HP. Não é "imune": o dano do golpe ainda entra pela metade da
     * vida se a vida for maior que 2. A recarga de 24h usa a mesma tabela
     * persistida dos casts.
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
        // Corta o dano no que sobra para ficar com 1 HP. `Math.max(0, ...)`
        // porque um golpe com dano maior que a vida inteira não pode virar
        // dano negativo.
        e.setDamage(Math.max(0, p.getHealth() - keep));
        plugin.store.setCooldown(p.getUniqueId(), key, now + 86_400_000L);
        p.getWorld().playSound(p.getLocation(), Sound.ITEM_TOTEM_USE, 1f, 1f);
        p.getWorld().spawnParticle(Particle.TOTEM_OF_UNDYING, p.getLocation().add(0, 1, 0),
                40, 0.5, 1.0, 0.5, 0.2);
        p.sendActionBar(Component.text("✦ Último suspiro!"));
    }

    /**
     * Engenheiro: explosão não machuca.
     *
     * <p>Só {@code ENTITY_EXPLOSION} e {@code BLOCK_EXPLOSION}. O estrago no chão
     * continua acontecendo — o que o jogador não sente é o dano.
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

        // Dragão: o PRÓPRIO bafo não machuca quem tem o coração. A nuvem nasce
        // com `setSource(p)`, então "minha nuvem" é comparar quem causou o dano
        // com quem levou. O bafo do dragão de verdade continua doendo: lá quem
        // causa é a entidade do dragão, não o jogador.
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
        // Sem empurrão: a velocidade de ANTES do golpe volta no tick seguinte.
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

    /** Creeper: explode ao morrer — dano em volta, chão intacto. */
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
     * Gatilho do PC: a tecla F (trocar de mão).
     *
     * <p>Jogador de Bedrock é ignorado aqui de propósito. Ele não tem F, e o
     * cliente dele manda este pacote em situações que não são um botão — o
     * `/geyser offhand`, por exemplo. Deixar passar faria o cast disparar
     * quando alguém só quisesse trocar o item de mão.
     *
     * <p>O evento só é cancelado quando um coração REALMENTE dispara: cancelar
     * sempre tiraria do jogador a troca de mão normal. Em recarga, a troca
     * acontece e a barra de ação só avisa quanto falta.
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
     * Gatilho do Bedrock: 3 agachadas.
     *
     * <p>Não é escolha estética — o Bedrock estável não tem controle que mande
     * o pacote de troca de mão (o botão chega no 26.70, com lançamento previsto
     * para 2027). Agachar é o único controle que existe em todo aparelho, então
     * é o que sobra para quem joga no celular.
     *
     * <p>Java não entra aqui: no PC o shift é usado o tempo todo na construção,
     * e três toques acidentais não deveriam gastar uma recarga de 45s.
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

    // ------------------------------------------------------------------ posse

    /** O jogador tem ATIVO um coração cujo CAST é {@code cast}? */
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
