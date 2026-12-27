package dev.giomartins.minecraft.chestsimprovements;

import com.google.gson.JsonArray;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;

/** Parsed server-side lock/chest state. */
public final class ContainerInfo {

    public record Trusted(UUID uuid, String name) {}

    public String id;
    public BlockKey key;
    public String blockType;
    public UUID ownerUuid;
    public String ownerName;
    public boolean passwordSet;
    public String tier = "vanilla";
    public boolean doubleChest;
    public int capacity = 27;
    public final Map<String, Boolean> hopperFaces = new LinkedHashMap<>();
    public final List<Trusted> trusted = new ArrayList<>();
    /** Base64 stacks (null = empty slot); only for upgraded chests. */
    public List<String> items;

    public boolean isOwner(UUID player) {
        return ownerUuid != null && ownerUuid.equals(player);
    }

    public boolean isTrusted(UUID player) {
        for (Trusted t : trusted) {
            if (t.uuid().equals(player)) {
                return true;
            }
        }
        return false;
    }

    public boolean canUse(UUID player) {
        return isOwner(player) || isTrusted(player);
    }

    public boolean faceEnabled(String face) {
        return Boolean.TRUE.equals(hopperFaces.get(face));
    }

    public boolean expanded() {
        return !"vanilla".equals(tier);
    }

    public static ContainerInfo fromJson(JsonObject o) {
        ContainerInfo c = new ContainerInfo();
        c.id = str(o, "id");
        String world = str(o, "world");
        int x = num(o, "x");
        int y = num(o, "y");
        int z = num(o, "z");
        c.key = new BlockKey(world, x, y, z);
        c.blockType = str(o, "block_type");
        c.ownerUuid = uuid(str(o, "owner_uuid"));
        c.ownerName = str(o, "owner_name");
        c.passwordSet = bool(o, "password_set");
        c.tier = o.has("tier") ? str(o, "tier") : "vanilla";
        c.doubleChest = bool(o, "double");
        int baseCapacity = StateStore.defaultCapacity(c.tier);
        c.capacity = o.has("capacity")
                ? num(o, "capacity")
                : (c.doubleChest ? baseCapacity * 2 : baseCapacity);
        if (o.has("hopper_faces") && o.get("hopper_faces").isJsonObject()) {
            for (Map.Entry<String, JsonElement> e : o.getAsJsonObject("hopper_faces").entrySet()) {
                c.hopperFaces.put(e.getKey(), e.getValue().isJsonPrimitive() && e.getValue().getAsBoolean());
            }
        }
        for (String f : List.of("UP", "DOWN", "NORTH", "SOUTH", "EAST", "WEST")) {
            c.hopperFaces.putIfAbsent(f, false);
        }
        if (o.has("trusted") && o.get("trusted").isJsonArray()) {
            for (JsonElement el : o.getAsJsonArray("trusted")) {
                if (el.isJsonObject()) {
                    JsonObject t = el.getAsJsonObject();
                    UUID u = uuid(str(t, "uuid"));
                    if (u != null) {
                        c.trusted.add(new Trusted(u, str(t, "name")));
                    }
                }
            }
        }
        if (o.has("items") && o.get("items").isJsonArray()) {
            JsonArray arr = o.getAsJsonArray("items");
            List<String> list = new ArrayList<>(Math.max(c.capacity, arr.size()));
            for (JsonElement el : arr) {
                list.add(el == null || el.isJsonNull() ? null : el.getAsString());
            }
            c.items = list;
        }
        return c;
    }

    private static String str(JsonObject o, String key) {
        return o.has(key) && o.get(key).isJsonPrimitive() ? o.get(key).getAsString() : "";
    }

    private static int num(JsonObject o, String key) {
        try {
            return o.has(key) && o.get(key).isJsonPrimitive() ? o.get(key).getAsInt() : 0;
        } catch (RuntimeException e) {
            return 0;
        }
    }

    private static boolean bool(JsonObject o, String key) {
        return o.has(key) && o.get(key).isJsonPrimitive() && o.get(key).getAsBoolean();
    }

    private static UUID uuid(String raw) {
        try {
            return raw == null || raw.isBlank() ? null : UUID.fromString(raw);
        } catch (IllegalArgumentException e) {
            return null;
        }
    }
}
