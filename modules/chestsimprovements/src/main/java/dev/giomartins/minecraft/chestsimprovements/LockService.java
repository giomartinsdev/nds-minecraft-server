package dev.giomartins.minecraft.chestsimprovements;

import com.google.gson.JsonArray;
import com.google.gson.JsonObject;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.CompletableFuture;
import java.util.function.Supplier;
import org.bukkit.Material;
import org.bukkit.block.Block;
import org.bukkit.entity.Player;

/** All lock/relock/password/hopper state mutations, always through the API. */
public final class LockService {

    public enum Access { ALLOWED_OWNER, ALLOWED_TRUSTED, NEEDS_PASSWORD, DENIED, UNLOCKED_SESSION }

    private static final List<Material> LOCKABLE = List.of(
            Material.CHEST, Material.TRAPPED_CHEST, Material.BARREL, Material.FURNACE,
            Material.BLAST_FURNACE, Material.SMOKER, Material.HOPPER, Material.SHULKER_BOX,
            Material.WHITE_SHULKER_BOX, Material.ORANGE_SHULKER_BOX, Material.MAGENTA_SHULKER_BOX,
            Material.LIGHT_BLUE_SHULKER_BOX, Material.YELLOW_SHULKER_BOX, Material.LIME_SHULKER_BOX,
            Material.PINK_SHULKER_BOX, Material.GRAY_SHULKER_BOX, Material.LIGHT_GRAY_SHULKER_BOX,
            Material.CYAN_SHULKER_BOX, Material.PURPLE_SHULKER_BOX, Material.BLUE_SHULKER_BOX,
            Material.BROWN_SHULKER_BOX, Material.GREEN_SHULKER_BOX, Material.RED_SHULKER_BOX,
            Material.BLACK_SHULKER_BOX, Material.DISPENSER, Material.DROPPER, Material.BREWING_STAND,
            Material.CRAFTER);

    private final ChestSimPlugin plugin;
    private final ApiClient api;
    private final StateStore store;
    private final Object mutationLock = new Object();
    private CompletableFuture<Void> mutationTail = CompletableFuture.completedFuture(null);

    /**
     * Runs mutating API calls in event order. Without this, placing/breaking
     * chests quickly can deliver an earlier ensure/move after a later delete
     * and resurrect or orphan a lock.
     */
    private <T> CompletableFuture<T> mutate(Supplier<CompletableFuture<T>> action) {
        synchronized (mutationLock) {
            CompletableFuture<T> next = mutationTail.handle((ignored, err) -> null)
                    .thenCompose(v -> {
                        try {
                            return action.get();
                        } catch (RuntimeException e) {
                            return CompletableFuture.failedFuture(e);
                        }
                    });
            mutationTail = next.handle((ignored, err) -> null);
            return next;
        }
    }

    public LockService(ChestSimPlugin plugin, ApiClient api, StateStore store) {
        this.plugin = plugin;
        this.api = api;
        this.store = store;
    }

    public static boolean isLockable(Material material) {
        return LOCKABLE.contains(material);
    }

    public static boolean isChestBlock(Material material) {
        return material == Material.CHEST || material == Material.TRAPPED_CHEST;
    }

    /** Horizontal offset from the left half to the right half of a double chest. */
    private static int[] rightOffset(org.bukkit.block.data.type.Chest data) {
        return switch (data.getFacing()) {
            case NORTH -> new int[] { 1, 0 };
            case SOUTH -> new int[] { -1, 0 };
            case EAST -> new int[] { 0, 1 };
            case WEST -> new int[] { 0, -1 };
            default -> new int[] { 0, 0 };
        };
    }

    private static boolean sameChestFacing(Block block, Block other, org.bukkit.block.BlockFace facing) {
        if (other == null || other.getType() != block.getType()) {
            return false;
        }
        org.bukkit.block.data.BlockData raw = other.getBlockData();
        return raw instanceof org.bukkit.block.data.type.Chest chest && chest.getFacing() == facing;
    }

    /**
     * The canonical key of a double chest is its right half, matching the
     * keys stored by the legacy ChestLockLite database the locks were
     * migrated from. Single chests keep their own coordinates.
     *
     * <p>During BlockPlaceEvent the placed half can still report itself as
     * SINGLE before the server updates the pair, so a single chest also checks
     * its two width neighbours for a matching facing.
     */
    public BlockKey keyOf(Block block) {
        BlockKey own = BlockKey.of(block);
        if (!isChestBlock(block.getType())) {
            return own;
        }
        org.bukkit.block.data.BlockData raw = block.getBlockData();
        if (!(raw instanceof org.bukkit.block.data.type.Chest data)) {
            return own;
        }
        int[] off = rightOffset(data);
        if (off[0] == 0 && off[1] == 0) {
            return own;
        }
        switch (data.getType()) {
            case RIGHT:
                return own;
            case LEFT: {
                Block neighbor = block.getRelative(off[0], 0, off[1]);
                return sameChestFacing(block, neighbor, data.getFacing())
                        ? BlockKey.of(neighbor) : own;
            }
            default: {
                Block leftSide = block.getRelative(-off[0], 0, -off[1]);
                if (sameChestFacing(block, leftSide, data.getFacing())) {
                    return own;
                }
                Block rightSide = block.getRelative(off[0], 0, off[1]);
                if (sameChestFacing(block, rightSide, data.getFacing())) {
                    return BlockKey.of(rightSide);
                }
                return own;
            }
        }
    }

    /**
     * Exact key of the other half of a double chest (null for single chests).
     * Used when placing a chest next to an already locked one.
     */
    public BlockKey otherHalfKey(Block block) {
        if (!isChestBlock(block.getType())) {
            return null;
        }
        org.bukkit.block.data.BlockData raw = block.getBlockData();
        if (!(raw instanceof org.bukkit.block.data.type.Chest data)) {
            return null;
        }
        int[] off = rightOffset(data);
        if (off[0] == 0 && off[1] == 0) {
            return null;
        }
        switch (data.getType()) {
            case RIGHT: {
                Block neighbor = block.getRelative(-off[0], 0, -off[1]);
                return sameChestFacing(block, neighbor, data.getFacing())
                        ? BlockKey.of(neighbor) : null;
            }
            case LEFT: {
                Block neighbor = block.getRelative(off[0], 0, off[1]);
                return sameChestFacing(block, neighbor, data.getFacing())
                        ? BlockKey.of(neighbor) : null;
            }
            default: {
                Block leftSide = block.getRelative(-off[0], 0, -off[1]);
                if (sameChestFacing(block, leftSide, data.getFacing())) {
                    return BlockKey.of(leftSide);
                }
                Block rightSide = block.getRelative(off[0], 0, off[1]);
                if (sameChestFacing(block, rightSide, data.getFacing())) {
                    return BlockKey.of(rightSide);
                }
                return null;
            }
        }
    }

    public CompletableFuture<ContainerInfo> moveContainer(BlockKey from, BlockKey to) {
        JsonObject body = new JsonObject();
        body.addProperty("world", from.world());
        body.addProperty("from_x", from.x());
        body.addProperty("from_y", from.y());
        body.addProperty("from_z", from.z());
        body.addProperty("to_x", to.x());
        body.addProperty("to_y", to.y());
        body.addProperty("to_z", to.z());
        return mutate(() -> api.post("/v1/chestsim/containers/move", body).thenApply(res -> {
            ContainerInfo moved = store.applyContainer(res);
            if (moved != null) {
                store.removeContainer(from);
            }
            return moved;
        }));
    }

    public ContainerInfo ensure(Block block, Player owner) {
        ContainerInfo info = registerLocalContainer(block, owner);
        postEnsure(block, info);
        return info;
    }

    public CompletableFuture<ContainerInfo> ensureAsync(Block block, Player owner) {
        ContainerInfo info = registerLocalContainer(block, owner);
        JsonObject body = ensureBody(block, info);
        return mutate(() -> api.post("/v1/chestsim/containers/ensure", body).thenApply(res -> {
            ContainerInfo applied = store.applyContainer(res);
            return applied != null ? applied : info;
        }));
    }

    private ContainerInfo registerLocalContainer(Block block, Player owner) {
        BlockKey key = keyOf(block);
        ContainerInfo info = store.container(key);
        if (info == null) {
            info = new ContainerInfo();
            info.key = key;
            info.blockType = block.getType().name();
            info.ownerUuid = owner.getUniqueId();
            info.ownerName = owner.getName();
            for (String f : List.of("UP", "DOWN", "NORTH", "SOUTH", "EAST", "WEST")) {
                info.hopperFaces.put(f, false);
            }
            store.putContainer(info);
        }
        return info;
    }

    private JsonObject ensureBody(Block block, ContainerInfo info) {
        JsonObject body = coords(info.key);
        body.addProperty("block_type", block.getType().name());
        body.addProperty("owner_uuid", info.ownerUuid.toString());
        body.addProperty("owner_name", info.ownerName);
        return body;
    }

    private void postEnsure(Block block, ContainerInfo info) {
        mutate(() -> api.post("/v1/chestsim/containers/ensure", ensureBody(block, info))
                .thenApply(res -> {
                    store.applyContainer(res);
                    return res;
                })).whenComplete((res, err) -> {
                    if (err != null) {
                        api.logFailure("ensure " + info.key, err);
                    }
                });
    }

    public CompletableFuture<JsonObject> authorize(BlockKey key, UUID actor, String action) {
        JsonObject body = coords(key);
        body.addProperty("actor_uuid", actor.toString());
        body.addProperty("action", action);
        return api.post("/v1/chestsim/containers/authorize", body);
    }

    public Access access(ContainerInfo info, UUID player) {
        if (info == null) {
            return Access.DENIED;
        }
        if (info.isOwner(player)) {
            return Access.ALLOWED_OWNER;
        }
        if (info.isTrusted(player)) {
            return Access.ALLOWED_TRUSTED;
        }
        if (info.passwordSet) {
            if (info.hasPasswordAccess(player)) {
                return Access.UNLOCKED_SESSION;
            }
            return Access.NEEDS_PASSWORD;
        }
        return Access.DENIED;
    }

    public CompletableFuture<ContainerInfo> deleteContainer(BlockKey key, UUID actor) {
        JsonObject body = coords(key);
        body.addProperty("actor_uuid", actor.toString());
        return mutate(() -> api.post("/v1/chestsim/containers/delete", body).thenApply(res -> {
            store.removeContainer(key);
            return null;
        }));
    }

    public CompletableFuture<ContainerInfo> addTrusted(BlockKey key, UUID actor, UUID target, String targetName) {
        JsonObject body = coords(key);
        body.addProperty("actor_uuid", actor.toString());
        body.addProperty("target_uuid", target.toString());
        body.addProperty("target_name", targetName);
        return mutate(() -> api.post("/v1/chestsim/trusted/add", body).thenApply(store::applyContainer));
    }

    public CompletableFuture<ContainerInfo> removeTrusted(BlockKey key, UUID actor, UUID target) {
        JsonObject body = coords(key);
        body.addProperty("actor_uuid", actor.toString());
        body.addProperty("target_uuid", target.toString());
        return mutate(() -> api.post("/v1/chestsim/trusted/remove", body).thenApply(store::applyContainer));
    }

    public CompletableFuture<ContainerInfo> setPassword(BlockKey key, UUID actor, String password) {
        JsonObject body = coords(key);
        body.addProperty("actor_uuid", actor.toString());
        body.addProperty("password", password);
        return mutate(() -> api.post("/v1/chestsim/password/set", body).thenApply(res -> {
            ContainerInfo info = store.container(key);
            if (info != null) {
                info.passwordSet = true;
                info.passwordAccess.clear();
            }
            return info;
        }));
    }

    public CompletableFuture<ContainerInfo> removePassword(BlockKey key, UUID actor) {
        JsonObject body = coords(key);
        body.addProperty("actor_uuid", actor.toString());
        return mutate(() -> api.post("/v1/chestsim/password/remove", body).thenApply(res -> {
            ContainerInfo info = store.container(key);
            if (info != null) {
                info.passwordSet = false;
                info.passwordAccess.clear();
            }
            return info;
        }));
    }

    public CompletableFuture<JsonObject> verifyPassword(BlockKey key, UUID actor, String password) {
        JsonObject body = coords(key);
        body.addProperty("actor_uuid", actor.toString());
        body.addProperty("password", password);
        return mutate(() -> api.post("/v1/chestsim/password/verify", body).thenApply(res -> {
            boolean allowed = res.has("allowed") && res.get("allowed").getAsJsonPrimitive().getAsBoolean();
            if (allowed) {
                ContainerInfo info = store.container(key);
                if (info != null) {
                    info.passwordAccess.add(actor);
                }
            }
            return res;
        }));
    }

    public CompletableFuture<ContainerInfo> toggleHopperFace(BlockKey key, UUID actor, String face) {
        ContainerInfo info = store.container(key);
        boolean next = info == null || !info.faceEnabled(face);
        JsonObject body = coords(key);
        body.addProperty("actor_uuid", actor.toString());
        body.addProperty("face", face);
        body.addProperty("enabled", next);
        return mutate(() -> api.post("/v1/chestsim/hopper/face", body).thenApply(store::applyContainer));
    }

    public CompletableFuture<ContainerInfo> setHopperFaces(BlockKey key, UUID actor, List<String> faces, boolean enabled) {
        JsonObject body = coords(key);
        body.addProperty("actor_uuid", actor.toString());
        JsonArray arr = new JsonArray();
        for (String face : faces) {
            arr.add(face);
        }
        body.add("faces", arr);
        body.addProperty("enabled", enabled);
        return mutate(() -> api.post("/v1/chestsim/hopper/faces", body).thenApply(store::applyContainer));
    }

    public static JsonObject coords(BlockKey key) {
        JsonObject body = new JsonObject();
        body.addProperty("world", key.world());
        body.addProperty("x", key.x());
        body.addProperty("y", key.y());
        body.addProperty("z", key.z());
        return body;
    }

    public static String enc(String value) {
        return java.net.URLEncoder.encode(value, java.nio.charset.StandardCharsets.UTF_8);
    }
}
