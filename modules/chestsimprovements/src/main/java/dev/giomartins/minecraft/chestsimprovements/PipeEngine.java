package dev.giomartins.minecraft.chestsimprovements;

import com.google.gson.JsonArray;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.atomic.AtomicBoolean;
import org.bukkit.Bukkit;
import org.bukkit.World;
import org.bukkit.block.Block;
import org.bukkit.block.Container;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.ItemStack;

/** Executes the API's pipe plan; the API decides routes and space, the plugin moves items atomically. */
public final class PipeEngine {

    private static final int[][] NEIGHBOURS = {
            {0, 1, 0}, {0, -1, 0}, {0, 0, -1}, {0, 0, 1}, {1, 0, 0}, {-1, 0, 0}
    };

    private final ChestSimPlugin plugin;
    private final ApiClient api;
    private final StateStore store;
    private final LockService lock;
    private final AtomicBoolean inFlight = new AtomicBoolean(false);

    public PipeEngine(ChestSimPlugin plugin, ApiClient api, StateStore store, LockService lock) {
        this.plugin = plugin;
        this.api = api;
        this.store = store;
        this.lock = lock;
    }

    public void tick() {
        if (!api.configured() || store.pipes().isEmpty()) {
            return;
        }
        if (!inFlight.compareAndSet(false, true)) {
            return;
        }
        Map<String, List<PipeInfo>> byWorld = new LinkedHashMap<>();
        for (PipeInfo p : store.pipes().values()) {
            byWorld.computeIfAbsent(p.world, k -> new ArrayList<>()).add(p);
        }
        if (byWorld.isEmpty()) {
            inFlight.set(false);
            return;
        }
        // One world per tick is plenty: the common case has a single world and
        // this avoids piling parallel requests on the API.
        String world = byWorld.keySet().iterator().next();
        List<PipeInfo> pipes = byWorld.get(world);
        JsonObject body = new JsonObject();
        body.addProperty("world", world);
        JsonArray containers = new JsonArray();
        Map<String, ContainerInfo> infos = new LinkedHashMap<>();

        for (PipeInfo pipe : pipes) {
            for (int[] d : NEIGHBOURS) {
                int nx = pipe.x + d[0];
                int ny = pipe.y + d[1];
                int nz = pipe.z + d[2];
                BlockKey key = new BlockKey(world, nx, ny, nz);
                if (store.pipe(key) != null) {
                    continue;
                }
                ContainerInfo info = store.container(key);
                if (info != null && info.expanded()) {
                    if (infos.putIfAbsent(key.toString(), info) == null) {
                        JsonObject snapshot = snapshotOf(key, info);
                        if (snapshot != null) {
                            containers.add(snapshot);
                        }
                    }
                    continue;
                }
                Block block = blockAt(key);
                if (block == null) {
                    continue;
                }
                if (block.getState() instanceof Container || LockService.isLockable(block.getType())) {
                    if (infos.putIfAbsent(key.toString(), info) == null) {
                        JsonObject snapshot = snapshotOf(key, info);
                        if (snapshot != null) {
                            containers.add(snapshot);
                        }
                    }
                }
            }
        }
        body.add("containers", containers);
        if (containers.isEmpty()) {
            inFlight.set(false);
            return;
        }
        api.post("/v1/chestsim/pipes/plan", body).whenComplete((res, err) -> {
            if (err != null) {
                api.logFailure("pipe plan", err);
                plugin.sync(() -> inFlight.set(false));
                return;
            }
            plugin.sync(() -> {
                try {
                    applyPlan(world, res);
                } finally {
                    inFlight.set(false);
                }
            });
        });
    }

    private JsonObject snapshotOf(BlockKey key, ContainerInfo info) {
        List<LockService.PipeSlot> slots = readSlots(key, info);
        if (slots == null) {
            return null;
        }
        JsonObject snap = LockService.coords(key);
        JsonArray arr = new JsonArray();
        for (LockService.PipeSlot slot : slots) {
            JsonObject item = new JsonObject();
            if (slot.item() == null || slot.count() <= 0) {
                item.addProperty("item", "");
                item.addProperty("count", 0);
            } else {
                item.addProperty("item", slot.item());
                item.addProperty("count", slot.count());
            }
            arr.add(item);
        }
        snap.add("slots", arr);
        return snap;
    }

    private List<LockService.PipeSlot> readSlots(BlockKey key, ContainerInfo info) {
        if (info != null && info.expanded()) {
            if (info.items == null) {
                return null;
            }
            List<LockService.PipeSlot> out = new ArrayList<>(info.items.size());
            for (String encoded : info.items) {
                ItemStack stack = ItemCodec.decodeStack(encoded);
                if (stack == null) {
                    out.add(new LockService.PipeSlot("", 0));
                } else {
                    out.add(new LockService.PipeSlot(ItemCodec.encodeIdentity(stack), stack.getAmount()));
                }
            }
            return out;
        }
        Block block = blockAt(key);
        if (block == null || !(block.getState() instanceof Container container)) {
            return null;
        }
        Inventory inv = container.getInventory();
        List<LockService.PipeSlot> out = new ArrayList<>(inv.getSize());
        for (int i = 0; i < inv.getSize(); i++) {
            ItemStack stack = inv.getItem(i);
            if (stack == null || stack.getType().isAir()) {
                out.add(new LockService.PipeSlot("", 0));
            } else {
                out.add(new LockService.PipeSlot(ItemCodec.encodeIdentity(stack), stack.getAmount()));
            }
        }
        return out;
    }

    private void applyPlan(String world, JsonObject res) {
        if (res == null || !res.has("moves") || !res.get("moves").isJsonArray()) {
            return;
        }
        for (JsonElement el : res.getAsJsonArray("moves")) {
            if (!el.isJsonObject()) {
                continue;
            }
            JsonObject m = el.getAsJsonObject();
            try {
                String fromWorld = stringOf(m, "from_world", world);
                BlockKey from = new BlockKey(fromWorld, intOf(m, "from_x"), intOf(m, "from_y"), intOf(m, "from_z"));
                String toWorld = stringOf(m, "to_world", world);
                BlockKey to = new BlockKey(toWorld, intOf(m, "to_x"), intOf(m, "to_y"), intOf(m, "to_z"));
                int fromSlot = intOf(m, "from_slot");
                int toSlot = intOf(m, "to_slot");
                String item = stringOf(m, "item", "");
                int count = intOf(m, "count");
                if (item.isBlank() || count <= 0) {
                    continue;
                }
                applyMove(from, fromSlot, to, toSlot, item, count);
            } catch (RuntimeException e) {
                plugin.getLogger().warning("pipe move inválido: " + e.getMessage());
            }
        }
    }

    private static final class SlotRef {
        final ContainerInfo info;
        final Inventory inventory;
        final int slot;

        SlotRef(ContainerInfo info, Inventory inventory, int slot) {
            this.info = info;
            this.inventory = inventory;
            this.slot = slot;
        }
    }

    private SlotRef slotRef(BlockKey key, int slot) {
        ContainerInfo info = store.container(key);
        if (info != null && info.expanded()) {
            if (info.items == null || slot < 0 || slot >= info.items.size()) {
                return null;
            }
            return new SlotRef(info, null, slot);
        }
        Block block = blockAt(key);
        if (block == null || !(block.getState() instanceof Container container)) {
            return null;
        }
        Inventory inv = container.getInventory();
        if (slot < 0 || slot >= inv.getSize()) {
            return null;
        }
        return new SlotRef(info, inv, slot);
    }

    private static ItemStack readSlot(SlotRef ref) {
        if (ref == null) {
            return null;
        }
        if (ref.inventory == null) {
            if (ref.info == null || ref.info.items == null || ref.slot < 0 || ref.slot >= ref.info.items.size()) {
                return null;
            }
            return ItemCodec.decodeStack(ref.info.items.get(ref.slot));
        }
        return ref.inventory.getItem(ref.slot);
    }

    private void writeSlot(SlotRef ref, ItemStack stack) {
        if (ref == null) {
            return;
        }
        if (ref.inventory == null) {
            if (ref.info != null && ref.info.items != null && ref.slot >= 0 && ref.slot < ref.info.items.size()) {
                ref.info.items.set(ref.slot, ItemCodec.encodeStack(stack));
            }
            return;
        }
        ref.inventory.setItem(ref.slot, stack == null || stack.getType().isAir() ? null : stack);
    }

    private void applyMove(BlockKey fromKey, int fromSlot, BlockKey toKey, int toSlot, String item, int count) {
        if (fromKey.equals(toKey)) {
            return;
        }
        SlotRef srcRef = slotRef(fromKey, fromSlot);
        SlotRef dstRef = slotRef(toKey, toSlot);
        if (srcRef == null || dstRef == null) {
            return;
        }
        ItemStack srcStack = readSlot(srcRef);
        ItemStack dstStack = readSlot(dstRef);
        if (!matches(srcStack, item) || srcStack.getAmount() < count) {
            return;
        }
        if (!canAccept(dstStack, item, count, dstStack == null ? 64 : dstStack.getMaxStackSize())) {
            return;
        }
        ItemStack updatedSrc = srcStack.clone();
        updatedSrc.setAmount(srcStack.getAmount() - count);
        ItemStack updatedDst = dstStack == null ? ItemCodec.decodeWithCount(item, count) : dstStack.clone();
        if (updatedDst == null) {
            return;
        }
        updatedDst.setAmount((dstStack == null ? 0 : dstStack.getAmount()) + count);
        writeSlot(srcRef, updatedSrc.getAmount() <= 0 ? null : updatedSrc);
        writeSlot(dstRef, updatedDst);
        if (srcRef.inventory == null && srcRef.info != null) {
            saveExpanded(fromKey, srcRef.info);
        }
        if (dstRef.inventory == null && dstRef.info != null) {
            saveExpanded(toKey, dstRef.info);
        }
    }

    private void saveExpanded(BlockKey key, ContainerInfo info) {
        if (info.ownerUuid == null || info.items == null) {
            return;
        }
        lock.saveChestItems(key, info.ownerUuid, new ArrayList<>(info.items)).whenComplete((res, err) -> {
            if (err != null) {
                api.logFailure("pipe save chest " + key, err);
            }
        });
    }

    private static String encodeWith(ItemStack stack, int amount) {
        ItemStack copy = stack.clone();
        copy.setAmount(amount);
        return ItemCodec.encodeStack(copy);
    }

    private static boolean matches(ItemStack stack, String item) {
        return stack != null && !stack.getType().isAir() && item.equals(ItemCodec.encodeIdentity(stack));
    }

    private static boolean canAccept(ItemStack dest, String item, int count, int maxStack) {
        if (dest == null || dest.getType().isAir()) {
            return count <= 64;
        }
        if (!item.equals(ItemCodec.encodeIdentity(dest))) {
            return false;
        }
        return dest.getAmount() + count <= Math.min(64, maxStack);
    }

    private Block blockAt(BlockKey key) {
        World world = Bukkit.getWorld(key.world());
        if (world == null) {
            return null;
        }
        return world.getBlockAt(key.x(), key.y(), key.z());
    }

    private static String stringOf(JsonObject o, String key, String fallback) {
        return o.has(key) && o.get(key).isJsonPrimitive() ? o.get(key).getAsString() : fallback;
    }

    private static int intOf(JsonObject o, String key) {
        return o.has(key) && o.get(key).isJsonPrimitive() ? o.get(key).getAsInt() : 0;
    }
}
