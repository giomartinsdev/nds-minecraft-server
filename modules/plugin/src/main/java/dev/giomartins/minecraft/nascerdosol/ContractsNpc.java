package dev.giomartins.minecraft.nascerdosol;

import java.util.ArrayList;
import java.util.List;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.NamespacedKey;
import org.bukkit.World;
import org.bukkit.entity.Player;
import org.bukkit.entity.Villager;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.entity.EntityDamageEvent;
import org.bukkit.event.player.PlayerInteractEntityEvent;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.plugin.Plugin;

/**
 * O aldeão dos contratos diários.
 *
 * <p>Ele é só uma PORTA: clique direito abre a tela {@code contracts} pela API,
 * que é quem desenha os três contratos do dia. Não tem porta no {@code /nds},
 * nem comando de jogador; o NPC é a única entrada.
 *
 * <p>Identidade por PDC, nunca por nome: um aldeão renomeado por jogador não
 * abre a tela, e um reload do plugin encontra o mesmo aldeão pelo marcador em
 * vez de nascer um segundo. A IA e o comércio ficam desligados; dano é cancelado.
 */
final class ContractsNpc implements Listener {

    private static final String TAG = "contracts_npc_v1";

    /** The screen the API renders for the contracts. */
    static final String SCREEN = "contracts";

    private final Plugin plugin;
    private final MenuSession session;
    private final NamespacedKey key;
    private volatile PluginSettings settings;

    ContractsNpc(Plugin plugin, MenuSession session, PluginSettings settings) {
        this.plugin = plugin;
        this.session = session;
        this.settings = settings;
        this.key = new NamespacedKey(plugin, TAG);
    }

    /** Re-reads the config for the next interaction/ensure. */
    void settings(PluginSettings settings) {
        this.settings = settings;
    }

    /** Registers the listener and ensures the villager on the next tick. */
    void start() {
        Bukkit.getPluginManager().registerEvents(this, plugin);
        if (!settings.contractsNpcEnabled()) {
            return;
        }
        // One tick: worlds and chunks are fully loaded by the time the plugin's
        // first scheduled task runs.
        Bukkit.getScheduler().runTask(plugin, this::ensure);
    }

    /** Spawns or reuses the single tagged villager at the configured spot. */
    void ensure() {
        PluginSettings current = settings;
        if (!current.contractsNpcEnabled()) {
            return;
        }
        World world = Bukkit.getWorld(current.contractsNpcWorld());
        if (world == null) {
            plugin.getLogger().warning("NPC de contratos: mundo '"
                    + current.contractsNpcWorld() + "' não existe; aldeão não nasceu.");
            return;
        }
        Location target = new Location(world,
                current.contractsNpcX(), current.contractsNpcY(), current.contractsNpcZ(),
                current.contractsNpcYaw(), current.contractsNpcPitch());
        // Load the target chunk first: an existing persistent villager lives in
        // that chunk, and searching only loaded chunks would miss it and spawn
        // a duplicate.
        world.getChunkAt(target).load();

        List<Villager> found = new ArrayList<>();
        for (World candidate : Bukkit.getWorlds()) {
            for (Villager villager : candidate.getEntitiesByClass(Villager.class)) {
                if (isNpc(villager)) {
                    found.add(villager);
                }
            }
        }

        Villager npc;
        if (found.isEmpty()) {
            npc = world.spawn(target, Villager.class);
        } else {
            npc = found.get(0);
            for (int i = 1; i < found.size(); i++) {
                found.get(i).remove();
            }
            if (!samePlace(npc.getLocation(), target)) {
                npc.teleport(target);
            }
        }
        configure(npc, current);
    }

    private void configure(Villager npc, PluginSettings current) {
        npc.setAI(false);
        npc.setAware(false);
        npc.setInvulnerable(true);
        npc.setPersistent(true);
        npc.setRemoveWhenFarAway(false);
        npc.setSilent(true);
        npc.setCollidable(false);
        npc.setProfession(Villager.Profession.NITWIT);
        npc.customName(Renderer.text(current.contractsNpcName()));
        npc.setCustomNameVisible(true);
        npc.getPersistentDataContainer().set(key, PersistentDataType.BYTE, (byte) 1);
    }

    private boolean isNpc(Villager villager) {
        return villager.getPersistentDataContainer().has(key, PersistentDataType.BYTE);
    }

    private static boolean samePlace(Location a, Location b) {
        return a.getWorld() != null && a.getWorld().equals(b.getWorld())
                && a.getX() == b.getX() && a.getY() == b.getY() && a.getZ() == b.getZ();
    }

    /** Right-click opens the contracts screen; the vanilla trade UI never opens. */
    @EventHandler(priority = EventPriority.HIGHEST)
    public void onInteract(PlayerInteractEntityEvent event) {
        if (!(event.getRightClicked() instanceof Villager villager) || !isNpc(villager)) {
            return;
        }
        // Cancel both hands: the off-hand must not fall through to the
        // vanilla villager trade screen.
        event.setCancelled(true);
        if (event.getHand() != EquipmentSlot.HAND) {
            return;
        }
        Player player = event.getPlayer();
        if (player.isSneaking()) {
            return;
        }
        Bukkit.getScheduler().runTask(plugin, () -> session.open(player, SCREEN));
    }

    /** The NPC cannot be hurt or killed by players, mobs or the environment. */
    @EventHandler(priority = EventPriority.HIGHEST)
    public void onDamage(EntityDamageEvent event) {
        if (event.getEntity() instanceof Villager villager && isNpc(villager)) {
            event.setCancelled(true);
        }
    }
}
