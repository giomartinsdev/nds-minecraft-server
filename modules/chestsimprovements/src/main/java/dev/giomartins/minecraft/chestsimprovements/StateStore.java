package dev.giomartins.minecraft.chestsimprovements;

import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.atomic.AtomicLong;

/** Local cache of the API lock state, refreshed periodically and updated on every mutation. */
public final class StateStore {

    private volatile Map<String, ContainerInfo> containers = new ConcurrentHashMap<>();
    private volatile Map<UUID, String> players = new ConcurrentHashMap<>();
    private final AtomicLong lastSyncMs = new AtomicLong();
    private volatile boolean lastOk;

    public ContainerInfo container(BlockKey key) {
        return containers.get(key.toString());
    }

    public Map<String, ContainerInfo> containers() {
        return containers;
    }

    public Map<UUID, String> players() {
        return players;
    }

    public long lastSyncMs() {
        return lastSyncMs.get();
    }

    public boolean lastOk() {
        return lastOk;
    }

    public void replaceFromState(JsonObject state) {
        Map<String, ContainerInfo> nextContainers = new ConcurrentHashMap<>();
        if (state.has("containers") && state.get("containers").isJsonArray()) {
            for (JsonElement el : state.getAsJsonArray("containers")) {
                if (el.isJsonObject()) {
                    ContainerInfo c = ContainerInfo.fromJson(el.getAsJsonObject());
                    if (c.key != null && c.key.world() != null && !c.key.world().isBlank()) {
                        nextContainers.put(c.key.toString(), c);
                    }
                }
            }
        }
        Map<UUID, String> nextPlayers = new ConcurrentHashMap<>();
        if (state.has("players") && state.get("players").isJsonArray()) {
            for (JsonElement el : state.getAsJsonArray("players")) {
                if (el.isJsonObject()) {
                    JsonObject p = el.getAsJsonObject();
                    try {
                        if (p.has("uuid") && p.has("name")) {
                            nextPlayers.put(UUID.fromString(p.get("uuid").getAsString()), p.get("name").getAsString());
                        }
                    } catch (RuntimeException ignored) {
                    }
                }
            }
        }
        containers = nextContainers;
        players = nextPlayers;
        lastSyncMs.set(System.currentTimeMillis());
        lastOk = true;
    }

    public void markFailure() {
        lastOk = false;
    }

    public void putContainer(ContainerInfo info) {
        if (info == null || info.key == null) {
            return;
        }
        containers.put(info.key.toString(), info);
    }

    /** Applies a Container JSON response from the API. */
    public ContainerInfo applyContainer(JsonObject json) {
        if (json == null) {
            return null;
        }
        ContainerInfo incoming = ContainerInfo.fromJson(json);
        if (incoming.key == null || incoming.key.world() == null || incoming.key.world().isBlank()) {
            return null;
        }
        containers.put(incoming.key.toString(), incoming);
        if (incoming.ownerUuid != null) {
            players.put(incoming.ownerUuid, incoming.ownerName);
        }
        return incoming;
    }

    public void removeContainer(BlockKey key) {
        containers.remove(key.toString());
    }

    /** Moves a cached lock to a new key (e.g. when a single chest becomes double). */
    public ContainerInfo moveContainer(BlockKey from, BlockKey to) {
        if (from == null || to == null || from.equals(to)) {
            return from == null ? null : containers.get(from.toString());
        }
        ContainerInfo info = containers.remove(from.toString());
        if (info == null) {
            return null;
        }
        info.key = to;
        containers.put(to.toString(), info);
        return info;
    }

    /** All players known to the server (online heads are merged by the GUI). */
    public List<Map.Entry<UUID, String>> knownPlayers() {
        return new ArrayList<>(players.entrySet());
    }
}
