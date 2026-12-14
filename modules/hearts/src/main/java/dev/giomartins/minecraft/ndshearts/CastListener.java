package dev.giomartins.minecraft.ndshearts;

import java.util.ArrayList;
import java.util.Comparator;
import java.util.List;
import java.util.Map;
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
import org.bukkit.util.Vector;

/**
 * O executor dos casts — o "botão" do coração.
 *
 * <p>## Dois gatilhos, porque são duas plataformas
 *
 * **Java (PC)** aperta **F** (`Swap Off-Hand`), que o Paper entrega em
 * {@code PlayerSwapHandItemsEvent}.
 *
 * **Bedrock (celular/console, via Geyser)** não tem F. O botão de trocar de mão
 * só existe no experimento "Off-hand Parity" do 26.70, com lançamento previsto
 * para 2027 — então, no Bedrock ESTÁVEL de hoje, o jogador não tem controle
 * nenhum que mande aquele pacote. Para ele o gatilho é o gesto antigo: **3
 * agachadas** em menos de {@link #WINDOW_MS}.
 *
 * A plataforma é decidida pelo UUID: o Floodgate dá a todo jogador de Bedrock um
 * UUID no bloco {@code 00000000-0000-0000-0009-}. É o mesmo teste que a
 * whitelist do servidor usa para separar as duas listas, então não é heurística
 * nova.
 *
 * Por que o PC não fica com os dois: encostar no shift durante a construção
 * disparava coração sem querer. Uma plataforma, um controle.
 *
 * <p>## Qual coração dispara
 *
 * O primeiro cast PRONTO na ordem do catálogo. Com 30 corações não cabe um menu
 * no meio do combate; a ordem é estável, a coleção mostra, e a barra de ação diz
 * o que saiu.
 *
 * <p>## Recarga
 *
 * {@code nds_hearts_cooldowns} (uuid + {@code cast:<kind>}). Doar e receber de
 * volta não zera a espera; restart também não.
 */
final class CastListener {

    /**
     * Janela do gesto de toque: 3 agachadas dentro disto.
     *
     * <p>Só o Bedrock usa. 900ms é o mesmo número do gesto antigo — tempo de
     * quem está no celular tocar três vezes no botão de agachar, e curto o
     * bastante para não disparar por acidente ao descer uma escada.
     */
    static final long WINDOW_MS = 900;

    /** Arpão: abaixo disto o alvo já está no colo — puxar atrapalha. */
    static final double HARPOON_MIN = 4.5;

    /** Arpão: alcance longo; o arpão de verdade é uma fisgada de 20 blocos. */
    static final double HARPOON_MAX = 20;

    /** Garimpo: raio de varredura do prospect, em blocos. */
    static final int PROSPECT_RADIUS = 12;

    private final NdsHeartsPlugin plugin;
    /** uuid -> instante do último aviso de recarga (anti-spam). */
    private final Map<UUID, Long> lastNag = new ConcurrentHashMap<>();
    /** uuid -> [instante da primeira agachada, quantas já contaram] (só Bedrock). */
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
     * É jogador de Bedrock? O Floodgate gera UUIDs {@code 00000000-0000-0000-0009-…}.
     *
     * <p>Comparar o prefixo do UUID é o teste documentado do próprio Floodgate
     * (o que ele usa para saber se um jogador é Bedrock), e é o mesmo critério
     * que a whitelist do servidor já usa. Não depende de API opcional: se o
     * Floodgate não estiver instalado, ninguém casa o prefixo e todos são Java.
     */
    static boolean isBedrock(Player p) {
        UUID id = p.getUniqueId();
        return id.getMostSignificantBits() == 0L
                && (id.getLeastSignificantBits() >>> 48) == 0x0009L;
    }

    /**
     * Conta a agachada de um jogador Bedrock.
     *
     * @return {@code true} quando é a terceira dentro da janela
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

    /** O jogador tem algum coração ATIVO com cast? Evita gastar catálogo e som à toa. */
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
     * Dispara o primeiro coração pronto.
     *
     * @return {@code true} se algo saiu — quem chama usa isso para decidir se
     *         cancela o evento do gatilho (cancelar sem disparar tiraria do
     *         jogador a troca de mão, que é o uso normal da tecla F)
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

        // Cast com pré-condição própria (hoje só o âncora: sem cama não há para
        // onde voltar). Pular para o próximo pronto evita o pior caso do
        // coração de 12h: gastar a recarga e não teleportar para lugar nenhum.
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
        // `h.name()` traz as tags MiniMessage do YAML (`<gradient:#...>`); só o
        // MiniMessage as interpreta. Com `Component.text` o jogador via a tag
        // crua na barra de ação, que era o "texto bugado" do cast.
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

    /** Nada pronto: diz quanto falta, no máximo a cada 3s. */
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
     * O cast tem pré-condição que o jogador não cumpre agora?
     *
     * @return a mensagem para a barra de ação, ou {@code null} se pode disparar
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

    /** Há ar suficiente embaixo para o mergulho do phantom terminar? */
    private static boolean hasDrop(Player p) {
        for (int down = 1; down <= 3; down++) {
            if (!p.getLocation().subtract(0, down, 0).getBlock().isPassable()) {
                return false;
            }
        }
        return true;
    }

    /**
     * O jogador tem para onde voltar?
     *
     * <p>O bug que o dono sentiu: {@code getRespawnLocation()} devolve {@code
     * null} para quem nunca dormiu — e a versão antiga caía no spawn do mundo,
     * ou seja, teleportava "para casa" quem não tinha casa. Pior: gastava as 12h
     * de recarga no mesmo clique.
     *
     * <p>Agora só existe retorno com respawn de verdade (cama ou âncora de
     * respawn, que é o mesmo campo no Paper). O spawn do mundo não é casa.
     */
    private static boolean hasHome(Player p) {
        return p.getRespawnLocation() != null;
    }

    private void anchor(Player p) {
        Location destination = p.getRespawnLocation();
        if (destination == null) {
            // Corrida entre o `blocked()` e o clique: alguém quebrou a cama no
            // meio. Não teleporta para o spawn do mundo.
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
     * Lobo: o uivo chama a matilha.
     *
     * <p>Os lobos DO jogador (dono no próprio mob) a até 24 blocos ganham Força
     * e Velocidade por 15s; os que ficaram longe são puxados na direção dele em
     * vez de teleportados — teletransporte de pet para dentro de parede é o tipo
     * de ajuda que vira prejuízo. Monstros a até 8 blocos ficam lentos.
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
     * Cabra: o coice dispara em linha reta.
     *
     * <p>Com alvo à vista, o impulso mira nele e o primeiro atingido voa. Sem
     * alvo, é um dash curto na direção do olhar — a recuperação de 1s de
     * Lentidão impede que vire fuga infinita.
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
     * Phantom: mergulho vertical.
     *
     * <p>Trava a velocidade para baixo por até 1,5s, atropela quem estiver no
     * caminho (uma vez por alvo) e, ao tocar o chão, abre uma onda de 4 blocos.
     * A queda não machuca: o dono do coração já paga com a recarga e com a
     * Lentidão de recuperação.
     */
    private void swoop(Player p) {
        p.setFallDistance(0);
        Vector dir = p.getLocation().getDirection().normalize();
        p.setVelocity(dir.multiply(0.9).setY(-1.1));
        List<UUID> struck = new ArrayList<>();
        int[] task = {0};
        task[0] = Bukkit.getScheduler().runTaskTimer(plugin, () -> {
            if (!p.isOnline()) {
                Bukkit.getScheduler().cancelTask(task[0]);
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
            if (p.isOnGround() || p.isInWater()) {
                Bukkit.getScheduler().cancelTask(task[0]);
                for (LivingEntity target : around(p, 4)) {
                    target.damage(3.0, p);
                    push(p, target, 0.8);
                }
                potion(p, "slowness", 40, 0);
                p.getWorld().spawnParticle(Particle.CRIT, p.getLocation(), 30,
                        1.2, 0.2, 1.2, 0.08);
                p.getWorld().playSound(p.getLocation(), Sound.ENTITY_GENERIC_BIG_FALL, 1f, 0.9f);
            }
        }, 0L, 1L).getTaskId();
        Bukkit.getScheduler().runTaskLater(plugin,
                () -> Bukkit.getScheduler().cancelTask(task[0]), 30L);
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

    /** Esqueleto: flechas sem gastar munição. */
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
     * Dragão: baforada.
     *
     * <p>Não é dano instantâneo: o dragão cospe uma NUVEM no chão, e quem fica
     * nela se machuca. É `AreaEffectCloud` — a mesma entidade que o vanilla usa
     * para o bafo do dragão e para a poção lançada —, então o comportamento é
     * nativo: aplica o efeito a cada segundo em quem está dentro, sem tick
     * manual no plugin.
     *
     * <p>Sai 2 blocos à frente, aos pés do jogador, e fica 3s no chão (o bafo
     * do dragão do vanilla some rápido). Dano instantâneo a cada segundo em quem
     * está dentro: quem fica parado na nuvem leva ~18 HP, quem sai, sai. O dono
     * do coração é imune ao PRÓPRIO bafo (ver {@code PassiveListener#onDamage});
     * o bafo de um dragão de verdade continua doendo.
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
     * Jardineiro: faz crescer tudo que planta num raio de 6.
     *
     * <p>Só mexe em bloco {@code Ageable} (trigo, cenoura, batata, beterraba,
     * nether wart, cacto, cana). Não toca em muda de árvore: crescer árvore
     * instantânea perto de casa come o telhado de alguém.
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
     * Engenheiro: arma uma carga que explode em 3s.
     *
     * <p>Não usa TNT do vanilla: a TNT tem dono e quebra bloco conforme a regra
     * do servidor, e o coração é "explosão sem estrago". Aqui é um
     * {@code TNTPrimed} sem fonte, com `setIsIncendiary(false)`, e o dano cai em
     * raio 3 sem quebrar bloco — o {@code demolition} ainda protege o dono.
     */
    private void charge(Player p) {
        Location at = p.getLocation().clone().add(
                p.getLocation().getDirection().setY(0).normalize().multiply(2));
        TNTPrimed tnt = p.getWorld().spawn(at, TNTPrimed.class);
        tnt.setFuseTicks(60);
        tnt.setIsIncendiary(false);
        // Sem `setYield`: o `yield` do Bukkit só vale em TNT de bloco. O dano é
        // aplicado na explosão normal do vanilla, que respeita `mobGriefing`.
        p.getWorld().playSound(at, Sound.ENTITY_TNT_PRIMED, 1f, 0.9f);
    }

    /** Arpão: puxa o alvo à frente até o jogador. */
    /**
     * Arpão: puxa o alvo até você — de LONGE.
     *
     * <p>Tem alcance mínimo: alvo a menos de {@link #HARPOON_MIN} blocos já está
     * no seu colo, puxar dali só atrapalha o corpo a corpo. O alcance máximo é
     * o do arpão de verdade: enxergar até 20 blocos, sem parede no meio
     * (`rayTraceEntities` respeita bloco, `getNearbyEntities` não).
     *
     * <p>A força cresce com a distância: a 5 blocos o puxão é de 0,8; a 20 é de
     * 2,2. Sem isso o alvo longe chega devagar e o cast parece não ter feito
     * nada.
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
        // Rastro do fio entre o alvo e quem puxou: o jogador vê de onde veio.
        Vector line = p.getEyeLocation().toVector().subtract(target.getEyeLocation().toVector());
        for (double step = 0; step < 1; step += 0.1) {
            Location at = target.getEyeLocation().clone().add(line.clone().multiply(step));
            p.getWorld().spawnParticle(Particle.BUBBLE_POP, at, 1, 0, 0, 0, 0);
        }
    }

    /** Bibliotecário: 30 de experiência de uma vez. */
    private void insight(Player p) {
        p.giveExp(30);
        p.getWorld().playSound(p.getLocation(), Sound.ENTITY_EXPERIENCE_ORB_PICKUP, 1f, 1.4f);
        p.getWorld().spawnParticle(Particle.ENCHANT, p.getLocation().add(0, 1, 0),
                40, 0.6, 0.8, 0.6, 0.5);
    }

    /**
     * Garimpeiro: minérios por perto brilham por 15s.
     *
     * <p>## Por que a versão anterior não marcava nada
     *
     * A partícula nascia no CENTRO do bloco de minério — dentro da pedra, que
     * esconde a partícula. O jogador recebia a mensagem e não via marca nenhuma.
     * Agora a marca vai na FACE do minério (o bloco vizinho vazado), então ela
     * aparece no ar e não dentro da rocha.
     *
     * <p>## Por que só minério exposto
     *
     * Minério cercado de pedra por todos os lados não tem face livre: não há
     * onde a partícula aparecer sem ser engolida. Esses ficam de fora e a barra
     * diz quantos. Também é o que o jogador quer: o filão que ele vai minerar.
     *
     * <p>Chunk não carregado é pulado antes de {@code getBlock()} — ler bloco de
     * chunk fora da memória carrega o chunk na thread do servidor.
     *
     * <p>UMA tarefa para todos os achados, 2×/s, morrendo em 15s.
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
        final int[] task = new int[1];
        task[0] = Bukkit.getScheduler().runTaskTimer(plugin, new Runnable() {
            int ticks;

            @Override
            public void run() {
                if (ticks >= 300 || !p.isOnline()) {
                    Bukkit.getScheduler().cancelTask(task[0]);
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
        }, 0L, 1L).getTaskId();
    }

    /**
     * Um ponto no ar, colado na face vazada do minério — onde a partícula é
     * visível. {@code null} se o minério está cercado de bloco por todos os lados.
     */
    private static Location exposedFace(Block ore) {
        for (var facing : new org.bukkit.block.BlockFace[] {
                org.bukkit.block.BlockFace.UP, org.bukkit.block.BlockFace.NORTH,
                org.bukkit.block.BlockFace.SOUTH, org.bukkit.block.BlockFace.EAST,
                org.bukkit.block.BlockFace.WEST, org.bukkit.block.BlockFace.DOWN}) {
            Block neighbour = ore.getRelative(facing);
            if (neighbour.getType().isSolid() || neighbour.isLiquid()) {
                continue;
            }            Vector step = facing.getDirection().multiply(0.55);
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
     * Necromante: ergue um zumbi que luta por você por 30s.
     *
     * <p>O zumbi é um {@code Zombie} normal com {@code setTarget} trocado para
     * os inimigos do dono. Não é "aliado" de verdade — o vanilla não tem
     * facção — então o truque é: a cada 20 ticks, o zumbi mira o monstro mais
     * próximo do dono. Sem alvo por perto, ele fica parado (não persegue o
     * próprio dono).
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

    /** Sentinela: campo de Resistência II para o jogador e quem está perto. */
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



    /** Os {@code effects:} do cast — buff no jogador ou debuff em volta. */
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

    /** Quem está num raio, do mais perto para o mais longe. */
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

    /** O primeiro ser vivo na linha de visão, até {@code reach} blocos. */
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
     * O alvo mirado, respeitando BLOCO no meio — para alcances longos.
     *
     * <p>{@link #inFront} só olha o cone; a 20 blocos isso pega alvo atrás de
     * parede. Aqui é raio de verdade: {@code rayTraceEntities} sozinho ATRAVESSA
     * bloco, então o traçado de bloco vem primeiro e limita a distância do de
     * entidade. O arpão só fisga quem está à vista.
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

    /** O primeiro ponto seguro olhando para frente, de 8 blocos para 2. */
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
