package dev.giomartins.minecraft.chestsimprovements;

import com.google.gson.JsonObject;
import java.util.UUID;

public final class PipeInfo {
    public String world;
    public int x;
    public int y;
    public int z;
    public String mode = "DISABLED";
    public UUID ownerUuid;
    public String ownerName;

    public BlockKey key() {
        return new BlockKey(world, x, y, z);
    }

    public boolean isOwner(UUID player) {
        return ownerUuid != null && ownerUuid.equals(player);
    }

    public static PipeInfo fromJson(JsonObject o) {
        PipeInfo p = new PipeInfo();
        p.world = o.has("world") && o.get("world").isJsonPrimitive() ? o.get("world").getAsString() : "";
        p.x = intOf(o, "x");
        p.y = intOf(o, "y");
        p.z = intOf(o, "z");
        p.mode = o.has("mode") && o.get("mode").isJsonPrimitive() ? o.get("mode").getAsString() : "DISABLED";
        String owner = o.has("owner_uuid") && o.get("owner_uuid").isJsonPrimitive() ? o.get("owner_uuid").getAsString() : "";
        try {
            p.ownerUuid = owner.isBlank() ? null : UUID.fromString(owner);
        } catch (IllegalArgumentException e) {
            p.ownerUuid = null;
        }
        p.ownerName = o.has("owner_name") && o.get("owner_name").isJsonPrimitive() ? o.get("owner_name").getAsString() : "";
        return p;
    }

    private static int intOf(JsonObject o, String key) {
        try {
            return o.has(key) && o.get(key).isJsonPrimitive() ? o.get(key).getAsInt() : 0;
        } catch (RuntimeException e) {
            return 0;
        }
    }
}
