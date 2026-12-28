package dev.giomartins.minecraft.ndsdimensions;

import java.util.ArrayList;
import java.util.List;
import java.util.logging.Level;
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

/**
 * The immortal, stationary Guardião das Dimensões NPC.
 *
 * <p>Identity is a PDC tag, never the name: a renamed villager cannot open the
 * pass GUI, and a reload finds the same entity instead of spawning a duplicate.
 */
final class DimensionNpc implements Listener {

    private static final String TAG = "ndsdimensions_npc_v1";

    private final NdsDimensionsPlugin plugin;
    private final NamespacedKey key;

    DimensionNpc(NdsDimensionsPlugin plugin) {
        this.plugin = plugin;
        this.key = new NamespacedKey(plugin, TAG);
    }

    void start() {
        Bukkit.getPluginManager().registerEvents(this, plugin);
        Bukkit.getScheduler().runTask(plugin, this::ensure);
    }

    /** Spawns or reuses the single tagged villager at the configured position. */
    void ensure() {
        DimensionSettings.Npc npc = plugin.settings().npc();
        World world = Bukkit.getWorld(npc.world());
        if (world == null) {
            plugin.getLogger().warning("Guardião das Dimensões: mundo '" + npc.world()
                    + "' não existe; NPC não nasceu.");
            return;
        }
        Location target = new Location(world, npc.x(), npc.y(), npc.z(), npc.yaw(), npc.pitch());
        // Load the chunk first: the existing persistent villager lives there,
        // and searching only loaded chunks would miss it and spawn a duplicate.
        world.getChunkAt(target).load();

        List<Villager> found = new ArrayList<>();
        for (World candidate : Bukkit.getWorlds()) {
            for (Villager villager : candidate.getEntitiesByClass(Villager.class)) {
                if (isNpc(villager)) {
                    found.add(villager);
                }
            }
        }

        Villager entity;
        if (found.isEmpty()) {
            entity = world.spawn(target, Villager.class);
        } else {
            entity = found.get(0);
            for (int i = 1; i < found.size(); i++) {
                found.get(i).remove();
            }
            if (!samePlace(entity.getLocation(), target)) {
                entity.teleport(target);
            }
        }
        configure(entity, npc);
    }

    private void configure(Villager npc, DimensionSettings.Npc settings) {
        npc.setAI(false);
        npc.setAware(false);
        npc.setInvulnerable(true);
        npc.setPersistent(true);
        npc.setRemoveWhenFarAway(false);
        npc.setSilent(true);
        npc.setCollidable(false);
        npc.setProfession(Villager.Profession.NITWIT);
        npc.customName(Text.component(settings.name()));
        npc.setCustomNameVisible(true);
        npc.getPersistentDataContainer().set(key, PersistentDataType.BYTE, (byte) 1);
    }

    boolean isNpc(Villager villager) {
        return villager.getPersistentDataContainer().has(key, PersistentDataType.BYTE);
    }

    private static boolean samePlace(Location a, Location b) {
        return a.getWorld() != null && a.getWorld().equals(b.getWorld())
                && Math.abs(a.getX() - b.getX()) < 1e-6
                && Math.abs(a.getY() - b.getY()) < 1e-6
                && Math.abs(a.getZ() - b.getZ()) < 1e-6
                && Math.abs(a.getYaw() - b.getYaw()) < 1e-4
                && Math.abs(a.getPitch() - b.getPitch()) < 1e-4;
    }

    @EventHandler(priority = EventPriority.HIGHEST)
    public void onInteract(PlayerInteractEntityEvent event) {
        if (!(event.getRightClicked() instanceof Villager villager) || !isNpc(villager)) {
            return;
        }
        // Cancel both hands so the vanilla villager trade UI never opens.
        event.setCancelled(true);
        if (event.getHand() != EquipmentSlot.HAND) {
            return;
        }
        Player player = event.getPlayer();
        Bukkit.getScheduler().runTask(plugin, () -> plugin.menu().open(player));
    }

    @EventHandler(priority = EventPriority.HIGHEST)
    public void onDamage(EntityDamageEvent event) {
        if (event.getEntity() instanceof Villager villager && isNpc(villager)) {
            event.setCancelled(true);
        }
    }
}
