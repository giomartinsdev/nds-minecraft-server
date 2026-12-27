package dev.giomartins.minecraft.chestsimprovements;

import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.Set;
import java.util.List;
import java.util.Map;
import java.util.UUID;

/** Parsed server-side lock state. */
public final class ContainerInfo {

    public record Trusted(UUID uuid, String name) {}

    public String id;
    public BlockKey key;
    public String blockType;
    public UUID ownerUuid;
    public String ownerName;
    public boolean passwordSet;
    public final Set<UUID> passwordAccess = new LinkedHashSet<>();
    public final Map<String, Boolean> hopperFaces = new LinkedHashMap<>();
    public final List<Trusted> trusted = new ArrayList<>();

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

    public boolean hasPasswordAccess(UUID player) {
        return player != null && passwordAccess.contains(player);
    }

    public boolean faceEnabled(String face) {
        return Boolean.TRUE.equals(hopperFaces.get(face));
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
        if (o.has("password_access") && o.get("password_access").isJsonArray()) {
            for (JsonElement el : o.getAsJsonArray("password_access")) {
                if (el.isJsonPrimitive()) {
                    UUID u = uuid(el.getAsString());
                    if (u != null) {
                        c.passwordAccess.add(u);
                    }
                }
            }
        }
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
