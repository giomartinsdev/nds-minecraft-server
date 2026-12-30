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
 * Villagers that open menu screens in the world.
 *
 * <p>Each NPC is only a DOOR: right-click opens the screen configured by the API.
 * Identity comes from PDC (one tag per NPC), never from the name: a villager renamed
 * by a player does not open the screen, and a reload finds the same villager by the marker
 * instead of spawning a second one. AI and trading are disabled; damage is cancelled.
 */
public final class ScreenNpcs implements Listener {

    private final Plugin plugin;
    private volatile PluginSettings settings;

    public ScreenNpcs(Plugin plugin, PluginSettings settings) {
        this.plugin = plugin;
        this.settings = settings;
    }

    /** Re-reads the config for the next interaction/ensure. */
    public void settings(PluginSettings settings) {
        this.settings = settings;
    }

    /** Registers the listener and ensures the villagers on the next tick. */
    public void start() {
        Bukkit.getPluginManager().registerEvents(this, plugin);
        if (!anyEnabled(settings)) {
            return;
        }
        // One tick: worlds and chunks are fully loaded by the time the plugin's
        // first scheduled task runs.
        Bukkit.getScheduler().runTask(plugin, this::ensure);
    }

    /** Spawns or reuses each enabled tagged villager at its configured spot. */
    public void ensure() {
        PluginSettings current = settings;
        for (NpcConfig npc : current.npcs()) {
            if (npc.enabled()) {
                ensureOne(npc);
            }
        }
        for (PetExampleConfig example : current.petExamples()) {
            ensureExample(example);
        }
    }

    private static boolean anyEnabled(PluginSettings settings) {
        for (NpcConfig npc : settings.npcs()) {
            if (npc.enabled()) {
                return true;
            }
        }
        return !settings.petExamples().isEmpty();
    }

    private void ensureOne(NpcConfig config) {
        World world = Bukkit.getWorld(config.world());
        if (world == null) {
            plugin.getLogger().warning("NPC de " + config.id() + ": mundo '"
                    + config.world() + "' não existe; aldeão não nasceu.");
            return;
        }
        Location target = new Location(world,
                config.x(), config.y(), config.z(), config.yaw(), config.pitch());
        // Load the target chunk first: an existing persistent villager lives in
        // that chunk, and searching only loaded chunks would miss it and spawn
        // a duplicate.
        world.getChunkAt(target).load();

        List<Villager> found = new ArrayList<>();
        for (World candidate : Bukkit.getWorlds()) {
            for (Villager villager : candidate.getEntitiesByClass(Villager.class)) {
                if (isNpc(villager, config)) {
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
        configure(npc, config);
    }

    private void ensureExample(PetExampleConfig example) {
        World world = Bukkit.getWorld(example.world());
        if (world == null) {
            plugin.getLogger().warning("Pet de exemplo '" + example.species() + "': mundo '"
                    + example.world() + "' não existe; exemplo não nasceu.");
            return;
        }
        Location target = new Location(world, example.x(), example.y(), example.z());
        // Chunk first: if FMM already restored the persistent pet, the search
        // finds it instead of creating a second example.
        world.getChunkAt(target).load();
        PetsPort pets = NdsServices.get(PetsPort.class);
        if (pets != null) {
            pets.ensureExample(example.species(), target);
        }
    }

    private void configure(Villager npc, NpcConfig config) {
        npc.setAI(false);
        npc.setAware(false);
        npc.setInvulnerable(true);
        npc.setPersistent(true);
        npc.setRemoveWhenFarAway(false);
        npc.setSilent(true);
        npc.setCollidable(false);
        npc.setProfession(Villager.Profession.NITWIT);
        npc.customName(Renderer.text(config.name()));
        npc.setCustomNameVisible(true);
        npc.getPersistentDataContainer().set(key(config), PersistentDataType.BYTE, (byte) 1);
    }

    private NamespacedKey key(NpcConfig config) {
        return NdsKeys.of(config.tag());
    }

    private boolean isNpc(Villager villager, NpcConfig config) {
        return villager.getPersistentDataContainer().has(key(config), PersistentDataType.BYTE);
    }

    private NpcConfig portalFor(Villager villager) {
        for (NpcConfig npc : settings.npcs()) {
            if (isNpc(villager, npc)) {
                return npc;
            }
        }
        return null;
    }

    private static boolean samePlace(Location a, Location b) {
        return a.getWorld() != null && a.getWorld().equals(b.getWorld())
                && a.getX() == b.getX() && a.getY() == b.getY() && a.getZ() == b.getZ()
                && a.getYaw() == b.getYaw() && a.getPitch() == b.getPitch();
    }

    /** Right-click opens the configured screen; the vanilla trade UI never opens. */
    @EventHandler(priority = EventPriority.HIGHEST)
    public void onInteract(PlayerInteractEntityEvent event) {
        if (!(event.getRightClicked() instanceof Villager villager)) {
            return;
        }
        NpcConfig npc = portalFor(villager);
        if (npc == null) {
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
        Bukkit.getScheduler().runTask(plugin, () -> {
            SessionBridge session = NdsServices.get(SessionBridge.class);
            if (session != null) {
                session.open(player, npc.screen());
            }
        });
    }

    /** The NPC cannot be hurt or killed by players, mobs or the environment. */
    @EventHandler(priority = EventPriority.HIGHEST)
    public void onDamage(EntityDamageEvent event) {
        if (event.getEntity() instanceof Villager villager && portalFor(villager) != null) {
            event.setCancelled(true);
        }
    }
}
