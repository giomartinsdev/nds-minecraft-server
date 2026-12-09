package dev.giomartins.minecraft.nascerdosol;

import com.google.gson.Gson;
import com.google.gson.reflect.TypeToken;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.EnumMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import org.bukkit.Bukkit;
import org.bukkit.Material;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.EventPriority;
import org.bukkit.event.Listener;
import org.bukkit.event.player.PlayerJoinEvent;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;
import org.bukkit.plugin.java.JavaPlugin;
import org.bukkit.scheduler.BukkitTask;

/**
 * {@code /hidearmor} — hides a player's armor from EVERYBODY ELSE.
 *
 * <p>## Why per-viewer packets instead of changing the inventory
 *
 * <p>Taking the armor off would change the player's defence and could drop the
 * items. What changes is only what the OTHER clients are told: Paper's
 * {@link Player#sendEquipmentChange} sends one equipment update to one viewer,
 * so the armor keeps working and only its rendering disappears. The player
 * himself keeps seeing his own armor — hiding it from the owner would be a
 * confusing side effect of "esconder dos outros".
 *
 * <p>## Why a once-a-second refresh
 *
 * <p>Any later equipment broadcast (taking damage that breaks a piece, changing
 * armor, a respawn, the client re-requesting entities) carries the real armor
 * again. Instead of trying to intercept every one of those paths — which would
 * need packet-level hooks — the state is re-sent once a second for the hidden
 * players only. It is a single small packet per viewer, cheap, and it makes the
 * state self-healing.
 *
 * <p>The set of hidden players is persisted in {@code hidearmor.json}, so a
 * restart does not make everybody's armor pop back.
 */
final class HideArmor implements Listener {

    private static final Gson GSON = new Gson();

    private final JavaPlugin plugin;
    private final Path file;
    private final boolean enabled;
    private final Set<UUID> hidden = ConcurrentHashMap.newKeySet();
    private BukkitTask task;

    HideArmor(JavaPlugin plugin, boolean enabled) {
        this.plugin = plugin;
        this.enabled = enabled;
        this.file = plugin.getDataFolder().toPath().resolve("hidearmor.json");
    }

    void start() {
        load();
        if (!enabled) {
            plugin.getLogger().info("HideArmor desligado (hidearmor.enabled = false).");
            return;
        }
        Bukkit.getPluginManager().registerEvents(this, plugin);
        this.task = Bukkit.getScheduler().runTaskTimer(plugin, this::refresh, 40L, 20L);
    }

    /** Stops the refresh task and restores the armor of whoever is online. */
    void stop() {
        if (task != null) {
            task.cancel();
            task = null;
        }
        for (UUID id : hidden) {
            Player player = Bukkit.getPlayer(id);
            if (player != null) {
                show(player);
            }
        }
    }

    boolean enabled() {
        return enabled;
    }

    /** Flips the state and answers the NEW state ({@code true} = hidden). */
    boolean toggle(Player player) {
        UUID id = player.getUniqueId();
        if (hidden.remove(id)) {
            show(player);
            save();
            return false;
        }
        hidden.add(id);
        hide(player);
        save();
        return true;
    }

    boolean isHidden(UUID id) {
        return hidden.contains(id);
    }

    private void refresh() {
        for (UUID id : hidden) {
            Player target = Bukkit.getPlayer(id);
            if (target != null) {
                hide(target);
            }
        }
    }

    /** Sends AIR in every armor slot to every viewer except the owner. */
    private void hide(Player target) {
        Map<EquipmentSlot, ItemStack> empty = new EnumMap<>(EquipmentSlot.class);
        for (EquipmentSlot slot : armorSlots()) {
            empty.put(slot, new ItemStack(Material.AIR));
        }
        for (Player viewer : Bukkit.getOnlinePlayers()) {
            if (!viewer.equals(target)) {
                viewer.sendEquipmentChange(target, empty);
            }
        }
    }

    /** Sends the real armor back to every viewer. */
    private void show(Player target) {
        ItemStack[] armor = target.getInventory().getArmorContents(); // feet, legs, chest, head
        Map<EquipmentSlot, ItemStack> real = new EnumMap<>(EquipmentSlot.class);
        real.put(EquipmentSlot.FEET, armor.length > 0 ? armor[0] : new ItemStack(Material.AIR));
        real.put(EquipmentSlot.LEGS, armor.length > 1 ? armor[1] : new ItemStack(Material.AIR));
        real.put(EquipmentSlot.CHEST, armor.length > 2 ? armor[2] : new ItemStack(Material.AIR));
        real.put(EquipmentSlot.HEAD, armor.length > 3 ? armor[3] : new ItemStack(Material.AIR));
        for (Player viewer : Bukkit.getOnlinePlayers()) {
            if (!viewer.equals(target)) {
                viewer.sendEquipmentChange(target, real);
            }
        }
    }

    private static EquipmentSlot[] armorSlots() {
        return new EquipmentSlot[] {
                EquipmentSlot.HEAD, EquipmentSlot.CHEST, EquipmentSlot.LEGS, EquipmentSlot.FEET};
    }

    /**
     * A joining viewer must see the current state immediately, not after the
     * one-second refresh: otherwise the armor flashes for a moment.
     */
    @EventHandler(priority = EventPriority.MONITOR)
    public void onJoin(PlayerJoinEvent event) {
        Player joined = event.getPlayer();
        for (UUID id : hidden) {
            Player target = Bukkit.getPlayer(id);
            if (target != null && !target.equals(joined)) {
                hideTo(joined, target);
            }
        }
        if (hidden.contains(joined.getUniqueId())) {
            hide(joined);
        }
    }

    private static void hideTo(Player viewer, Player target) {
        Map<EquipmentSlot, ItemStack> empty = new EnumMap<>(EquipmentSlot.class);
        for (EquipmentSlot slot : armorSlots()) {
            empty.put(slot, new ItemStack(Material.AIR));
        }
        viewer.sendEquipmentChange(target, empty);
    }

    private void load() {
        if (!enabled || !Files.isRegularFile(file)) {
            return;
        }
        try {
            List<String> ids = GSON.fromJson(Files.readString(file, StandardCharsets.UTF_8),
                    new TypeToken<List<String>>() { }.getType());
            if (ids != null) {
                for (String id : ids) {
                    try {
                        hidden.add(UUID.fromString(id));
                    } catch (IllegalArgumentException ignored) {
                        // A hand-edited file must not stop the plugin from booting.
                    }
                }
            }
            plugin.getLogger().info("HideArmor: " + hidden.size() + " jogador(es) com armadura escondida.");
        } catch (IOException | RuntimeException e) {
            plugin.getLogger().warning("HideArmor: não consegui ler " + file + ": " + e);
        }
    }

    private void save() {
        List<String> ids = new ArrayList<>();
        for (UUID id : hidden) {
            ids.add(id.toString());
        }
        try {
            Files.createDirectories(file.getParent());
            Files.writeString(file, GSON.toJson(ids), StandardCharsets.UTF_8);
        } catch (IOException e) {
            // The state lives in memory for this session; a failed save only
            // means the hiding has to be redone after a restart.
            plugin.getLogger().warning("HideArmor: não consegui gravar " + file + ": " + e);
        }
    }
}
