package dev.giomartins.minecraft.chestsimprovements;

import java.util.ArrayList;
import java.util.HashMap;
import java.util.Iterator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.UUID;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.World;
import org.bukkit.block.Block;
import org.bukkit.block.Container;
import org.bukkit.block.data.type.Chest;
import org.bukkit.entity.Display;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Interaction;
import org.bukkit.entity.ItemDisplay;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.player.PlayerChangedWorldEvent;
import org.bukkit.event.player.PlayerJoinEvent;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.util.BoundingBox;
import org.bukkit.util.Transformation;
import org.joml.Quaternionf;
import org.joml.Vector3f;

/**
 * Renders the upgraded chests (Iron Chests style) and the pipes (Pipes style)
 * in the world using ItemDisplay entities, without changing the real blocks
 * or any item/container state. Each display is persistent and addressed by a
 * stable PDC id, so it survives reloads/restarts and is reconciled against the
 * API state.
 */
public final class VisualRenderer implements Listener {

    private static final String[] PIPE_DIRS = {"NORTH", "SOUTH", "EAST", "WEST", "UP", "DOWN"};
    private static final int[][] PIPE_OFFSETS = {
            {0, 0, -1}, {0, 0, 1}, {1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}
    };

    private final ChestSimPlugin plugin;
    private final StateStore store;
    private final NamespacedKey vidKey;
    private final NamespacedKey sigKey;
    private final Map<String, Entity> tracked = new HashMap<>();
    private boolean reconcileScheduled;
    private boolean discovered;

    private static final class Spec {
        final String vid;
        final boolean interaction;
        final Location location;
        final Location search;
        final float yaw;
        final ItemStack item;
        final String signature;

        Spec(String vid, boolean interaction, Location location, Location search,
             float yaw, ItemStack item, String signature) {
            this.vid = vid;
            this.interaction = interaction;
            this.location = location;
            this.search = search;
            this.yaw = yaw;
            this.item = item;
            this.signature = signature;
        }
    }

    public VisualRenderer(ChestSimPlugin plugin, StateStore store) {
        this.plugin = plugin;
        this.store = store;
        this.vidKey = new NamespacedKey(plugin, "visual_vid");
        this.sigKey = new NamespacedKey(plugin, "visual_sig");
    }

    /* ------------------------------------------------------------- lifecycle */

    public void requestReconcile() {
        if (!plugin.isEnabled()) {
            return;
        }
        if (Bukkit.isPrimaryThread()) {
            if (reconcileScheduled) {
                return;
            }
            reconcileScheduled = true;
            Bukkit.getScheduler().runTask(plugin, () -> {
                reconcileScheduled = false;
                reconcile();
            });
        } else {
            Bukkit.getScheduler().runTask(plugin, this::reconcile);
        }
    }

    public void reconcile() {
        if (!plugin.isEnabled() || store.lastSyncMs() == 0L) {
            return;
        }
        if (!discovered) {
            discovered = true;
            discoverLoadedEntities();
        }
        Map<String, Spec> desired = buildDesired();
        for (Spec spec : desired.values()) {
            ensure(spec);
        }
        Iterator<Map.Entry<String, Entity>> it = tracked.entrySet().iterator();
        while (it.hasNext()) {
            Map.Entry<String, Entity> entry = it.next();
            if (desired.containsKey(entry.getKey())) {
                continue;
            }
            Entity entity = entry.getValue();
            if (entity != null && entity.isValid()) {
                entity.remove();
            }
            it.remove();
        }
        syncHiddenToOnlinePlayers();
    }

    private void discoverLoadedEntities() {
        for (World world : Bukkit.getWorlds()) {
            for (Entity entity : world.getEntities()) {
                String vid = vidOf(entity);
                if (vid == null) {
                    continue;
                }
                Entity existing = tracked.get(vid);
                if (existing != null && existing.isValid()) {
                    entity.remove();
                } else {
                    tracked.put(vid, entity);
                }
            }
        }
    }

    /* --------------------------------------------------------------- desired */

    private Map<String, Spec> buildDesired() {
        Map<String, Spec> desired = new LinkedHashMap<>();
        for (ContainerInfo info : new ArrayList<>(store.containers().values())) {
            if (info == null || info.key == null || !info.expanded()) {
                continue;
            }
            Spec spec = chestSpec(info);
            if (spec != null) {
                desired.put(spec.vid, spec);
            }
        }
        for (PipeInfo pipe : new ArrayList<>(store.pipes().values())) {
            if (pipe == null) {
                continue;
            }
            addPipeSpecs(desired, pipe);
        }
        return desired;
    }

    private Spec chestSpec(ContainerInfo info) {
        World world = Bukkit.getWorld(info.key.world());
        if (world == null) {
            return null;
        }
        BlockKey key = info.key;
        if (!world.isChunkLoaded(key.x() >> 4, key.z() >> 4)) {
            return null;
        }
        Block block = world.getBlockAt(key.x(), key.y(), key.z());
        if (!(block.getBlockData() instanceof Chest data) || !LockService.isChestBlock(block.getType())) {
            return null;
        }
        if (data.getFacing().getModX() == 0 && data.getFacing().getModZ() == 0) {
            return null;
        }
        int rx = 0;
        int rz = 0;
        switch (data.getFacing()) {
            case NORTH -> rx = 1;
            case SOUTH -> rx = -1;
            case EAST -> rz = 1;
            case WEST -> rz = -1;
            default -> {
                return null;
            }
        }
        Block other = null;
        if (data.getType() == Chest.Type.RIGHT) {
            Block candidate = block.getRelative(-rx, 0, -rz);
            if (sameChest(candidate, block, data.getFacing())) {
                other = candidate;
            }
        } else if (data.getType() == Chest.Type.LEFT) {
            Block candidate = block.getRelative(rx, 0, rz);
            if (sameChest(candidate, block, data.getFacing())) {
                other = candidate;
            }
        }
        boolean doubleChest = other != null;
        double cx = block.getX() + 0.5;
        double cz = block.getZ() + 0.5;
        if (other != null) {
            cx = (cx + other.getX() + 0.5) / 2.0;
            cz = (cz + other.getZ() + 0.5) / 2.0;
        }
        Location center = new Location(world, cx, block.getY() + 0.5, cz);
        float yaw = switch (data.getFacing()) {
            case EAST -> 90f;
            case SOUTH -> 180f;
            case WEST -> -90f;
            default -> 0f;
        };
        String tier = info.tier == null ? "" : info.tier.toLowerCase(Locale.ROOT);
        if (!List.of("copper", "iron", "gold", "diamond", "netherite").contains(tier)) {
            return null;
        }
        String modelId = doubleChest ? "chest_" + tier + "_double" : "chest_" + tier;
        String vid = "chest|" + key;
        String sig = modelId + "|" + yaw + "|" + round(cx) + "," + round(center.getY()) + "," + round(cz);
        return new Spec(vid, false, center, center, yaw,
                modelStack(modelId, Material.CHEST), sig);
    }

    private static boolean sameChest(Block candidate, Block block, org.bukkit.block.BlockFace facing) {
        if (!candidate.getType().equals(block.getType())) {
            return false;
        }
        return candidate.getBlockData() instanceof Chest chest
                && chest.getFacing() == facing
                && chest.getType() != Chest.Type.SINGLE;
    }

    private void addPipeSpecs(Map<String, Spec> desired, PipeInfo pipe) {
        World world = Bukkit.getWorld(pipe.world);
        if (world == null) {
            return;
        }
        if (!world.isChunkLoaded(pipe.x >> 4, pipe.z >> 4)) {
            return;
        }
        Block block = world.getBlockAt(pipe.x, pipe.y, pipe.z);
        if (block.getType() != Material.IRON_BARS) {
            return;
        }
        BlockKey key = pipe.key();
        Location center = new Location(world, pipe.x + 0.5, pipe.y + 0.5, pipe.z + 0.5);
        String coreVid = "pipe|" + key + "|CORE";
        desired.put(coreVid, new Spec(coreVid, false, center, center, 0f,
                modelStack("pipe_core", Material.IRON_BARS), "pipe_core|" + pipe.x + "," + pipe.y + "," + pipe.z));
        for (int i = 0; i < PIPE_DIRS.length; i++) {
            int nx = pipe.x + PIPE_OFFSETS[i][0];
            int ny = pipe.y + PIPE_OFFSETS[i][1];
            int nz = pipe.z + PIPE_OFFSETS[i][2];
            if (!connectsTo(world, nx, ny, nz)) {
                continue;
            }
            String dir = PIPE_DIRS[i].toLowerCase(Locale.ROOT);
            String modelId = "pipe_arm_" + dir;
            String vid = "pipe|" + key + "|" + PIPE_DIRS[i];
            desired.put(vid, new Spec(vid, false, center, center, 0f,
                    modelStack(modelId, Material.IRON_BARS),
                    modelId + "|" + pipe.x + "," + pipe.y + "," + pipe.z));
        }
        Location hitLoc = new Location(world, pipe.x + 0.5, pipe.y + 0.03, pipe.z + 0.5);
        String hitVid = "pipe_hit|" + key;
        desired.put(hitVid, new Spec(hitVid, true, hitLoc, center, 0f, null,
                "hit|" + pipe.x + "," + pipe.y + "," + pipe.z));
    }

    private boolean connectsTo(World world, int x, int y, int z) {
        BlockKey nkey = new BlockKey(world.getName(), x, y, z);
        if (store.pipe(nkey) != null) {
            return true;
        }
        if (!world.isChunkLoaded(x >> 4, z >> 4)) {
            return false;
        }
        Block neighbor = world.getBlockAt(x, y, z);
        if (LockService.isLockable(neighbor.getType())) {
            return true;
        }
        return neighbor.getState() instanceof Container;
    }

    /* ------------------------------------------------------------- entities */

    private void ensure(Spec spec) {
        Entity entity = tracked.get(spec.vid);
        if (entity != null && (!entity.isValid()
                || entity.getWorld() != spec.location.getWorld())) {
            tracked.remove(spec.vid);
            entity = null;
        }
        if (entity == null) {
            entity = findNearby(spec);
            if (entity != null) {
                tracked.put(spec.vid, entity);
            }
        }
        if (entity == null) {
            entity = spawn(spec);
            if (entity == null) {
                return;
            }
            tracked.put(spec.vid, entity);
        }
        apply(entity, spec);
    }

    private Entity findNearby(Spec spec) {
        Location search = spec.search;
        BoundingBox box = new BoundingBox(
                search.getX() - 1.25, search.getY() - 1.25, search.getZ() - 1.25,
                search.getX() + 1.25, search.getY() + 1.25, search.getZ() + 1.25);
        Entity found = null;
        for (Entity candidate : search.getWorld().getNearbyEntities(box)) {
            if (!spec.vid.equals(vidOf(candidate))) {
                continue;
            }
            if (spec.interaction && !(candidate instanceof Interaction)) {
                continue;
            }
            if (!spec.interaction && !(candidate instanceof ItemDisplay)) {
                continue;
            }
            if (found == null) {
                found = candidate;
            } else {
                candidate.remove();
            }
        }
        return found;
    }

    private Entity spawn(Spec spec) {
        World world = spec.location.getWorld();
        if (world == null) {
            return null;
        }
        if (spec.interaction) {
            Interaction hit = world.spawn(spec.location, Interaction.class);
            hit.setPersistent(true);
            hit.setInvulnerable(true);
            hit.setGravity(false);
            hit.setSilent(true);
            hit.setResponsive(true);
            hit.setInteractionWidth(0.95f);
            hit.setInteractionHeight(0.95f);
            hit.getPersistentDataContainer().set(vidKey, PersistentDataType.STRING, spec.vid);
            return hit;
        }
        ItemDisplay display = world.spawn(spec.location, ItemDisplay.class);
        display.setPersistent(true);
        display.setInvulnerable(true);
        display.setGravity(false);
        display.setSilent(true);
        display.setBillboard(Display.Billboard.FIXED);
        display.setViewRange(1.0f);
        display.setShadowRadius(0f);
        display.setShadowStrength(0f);
        display.setInterpolationDuration(0);
        display.setTeleportDuration(0);
        display.setItemDisplayTransform(ItemDisplay.ItemDisplayTransform.NONE);
        display.setTransformation(new Transformation(
                new Vector3f(0f, 0f, 0f),
                new Quaternionf(),
                new Vector3f(1f, 1f, 1f),
                new Quaternionf()));
        display.getPersistentDataContainer().set(vidKey, PersistentDataType.STRING, spec.vid);
        return display;
    }

    private void apply(Entity entity, Spec spec) {
        var pdc = entity.getPersistentDataContainer();
        pdc.set(vidKey, PersistentDataType.STRING, spec.vid);
        String currentSig = pdc.get(sigKey, PersistentDataType.STRING);
        if (spec.signature.equals(currentSig)) {
            return;
        }
        if (entity instanceof ItemDisplay display) {
            display.setItemStack(spec.item.clone());
            display.teleport(spec.location);
            display.setRotation(spec.yaw, 0f);
        } else if (entity instanceof Interaction hit) {
            hit.teleport(spec.location);
        }
        pdc.set(sigKey, PersistentDataType.STRING, spec.signature);
    }

    private static ItemStack modelStack(String modelId, Material material) {
        ItemStack stack = new ItemStack(material);
        ItemMeta meta = stack.getItemMeta();
        meta.setItemModel(new NamespacedKey("ndschestsimprovements", modelId));
        stack.setItemMeta(meta);
        return stack;
    }

    private String vidOf(Entity entity) {
        if (entity == null) {
            return null;
        }
        return entity.getPersistentDataContainer().get(vidKey, PersistentDataType.STRING);
    }

    /** BlockKey of a pipe interaction entity, or null for anything else. */
    public BlockKey pipeKeyOf(Entity entity) {
        String vid = vidOf(entity);
        if (vid == null || !vid.startsWith("pipe_hit|")) {
            return null;
        }
        return parseKey(vid.substring("pipe_hit|".length()));
    }

    private static BlockKey parseKey(String raw) {
        int last = raw.lastIndexOf(':');
        int mid = last < 0 ? -1 : raw.lastIndexOf(':', last - 1);
        int first = mid < 0 ? -1 : raw.lastIndexOf(':', mid - 1);
        if (first < 0) {
            return null;
        }
        try {
            String world = raw.substring(0, first);
            int x = Integer.parseInt(raw.substring(first + 1, mid));
            int y = Integer.parseInt(raw.substring(mid + 1, last));
            int z = Integer.parseInt(raw.substring(last + 1));
            return new BlockKey(world, x, y, z);
        } catch (NumberFormatException e) {
            return null;
        }
    }

    /* --------------------------------------------------------- hidden blocks */

    @EventHandler
    public void onJoin(PlayerJoinEvent event) {
        Bukkit.getScheduler().runTaskLater(plugin, () -> syncHiddenTo(event.getPlayer()), 20L);
    }

    @EventHandler
    public void onChangedWorld(PlayerChangedWorldEvent event) {
        Bukkit.getScheduler().runTaskLater(plugin, () -> syncHiddenTo(event.getPlayer()), 20L);
    }

    public void syncHiddenToOnlinePlayers() {
        if (store.pipes().isEmpty()) {
            return;
        }
        for (Player player : Bukkit.getOnlinePlayers()) {
            syncHiddenTo(player);
        }
    }

    public void syncHiddenTo(Player player) {
        if (store.pipes().isEmpty()) {
            return;
        }
        World world = player.getWorld();
        String worldName = world.getName();
        for (PipeInfo pipe : store.pipes().values()) {
            if (!worldName.equals(pipe.world)) {
                continue;
            }
            if (Math.abs(pipe.x - player.getX()) > 64
                    || Math.abs(pipe.y - player.getY()) > 48
                    || Math.abs(pipe.z - player.getZ()) > 64) {
                continue;
            }
            if (!world.isChunkLoaded(pipe.x >> 4, pipe.z >> 4)) {
                continue;
            }
            Block block = world.getBlockAt(pipe.x, pipe.y, pipe.z);
            if (block.getType() == Material.IRON_BARS) {
                player.sendBlockChange(block.getLocation(), Material.AIR.createBlockData());
            }
        }
    }

    private static double round(double value) {
        return Math.round(value * 1000.0) / 1000.0;
    }
}
