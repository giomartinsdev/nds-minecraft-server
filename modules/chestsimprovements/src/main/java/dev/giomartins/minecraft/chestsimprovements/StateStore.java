package dev.giomartins.minecraft.chestsimprovements;

import com.google.gson.JsonArray;
import com.google.gson.JsonElement;
import com.google.gson.JsonObject;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.atomic.AtomicLong;

/** Local cache of the API state, refreshed periodically and updated on every mutation. */
public final class StateStore {

    public record Tier(String id, String name, int capacity, int pageSize) {}

    private volatile Map<String, ContainerInfo> containers = new ConcurrentHashMap<>();
    private volatile Map<String, PipeInfo> pipes = new ConcurrentHashMap<>();
    private volatile Map<UUID, String> players = new ConcurrentHashMap<>();
    private volatile List<Tier> tiers = new ArrayList<>();
    private final AtomicLong lastSyncMs = new AtomicLong();
    private volatile boolean lastOk;

    public static int defaultCapacity(String tier) {
        return switch (tier == null ? "vanilla" : tier) {
            case "copper" -> 45;
            case "iron" -> 54;
            case "gold" -> 72;
            case "diamond" -> 90;
            case "netherite" -> 108;
            default -> 27;
        };
    }

    public static int defaultPageSize() {
        return 45;
    }

    public ContainerInfo container(BlockKey key) {
        return containers.get(key.toString());
    }

    public Map<String, ContainerInfo> containers() {
        return containers;
    }

    public PipeInfo pipe(BlockKey key) {
        return pipes.get(key.toString());
    }

    public Map<String, PipeInfo> pipes() {
        return pipes;
    }

    public Map<UUID, String> players() {
        return players;
    }

    public List<Tier> tiers() {
        return tiers;
    }

    public long lastSyncMs() {
        return lastSyncMs.get();
    }

    public boolean lastOk() {
        return lastOk;
    }

    public int capacityFor(String tier) {
        for (Tier t : tiers) {
            if (t.id().equals(tier)) {
                return t.capacity();
            }
        }
        return defaultCapacity(tier);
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
        Map<String, PipeInfo> nextPipes = new ConcurrentHashMap<>();
        if (state.has("pipes") && state.get("pipes").isJsonArray()) {
            for (JsonElement el : state.getAsJsonArray("pipes")) {
                if (el.isJsonObject()) {
                    PipeInfo p = PipeInfo.fromJson(el.getAsJsonObject());
                    nextPipes.put(p.key().toString(), p);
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
        List<Tier> nextTiers = new ArrayList<>();
        if (state.has("tiers") && state.get("tiers").isJsonArray()) {
            for (JsonElement el : state.getAsJsonArray("tiers")) {
                if (el.isJsonObject()) {
                    JsonObject t = el.getAsJsonObject();
                    nextTiers.add(new Tier(
                            t.has("id") ? t.get("id").getAsString() : "vanilla",
                            t.has("name") ? t.get("name").getAsString() : "Baú",
                            t.has("capacity") ? t.get("capacity").getAsInt() : 27,
                            t.has("page_size") ? t.get("page_size").getAsInt() : 45));
                }
            }
        }
        containers = nextContainers;
        pipes = nextPipes;
        players = nextPlayers;
        if (!nextTiers.isEmpty()) {
            tiers = nextTiers;
        }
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

    /** Applies a Container JSON response, preserving cached items when absent. */
    public ContainerInfo applyContainer(JsonObject json) {
        if (json == null) {
            return null;
        }
        ContainerInfo incoming = ContainerInfo.fromJson(json);
        if (incoming.key == null || incoming.key.world() == null || incoming.key.world().isBlank()) {
            return null;
        }
        ContainerInfo old = containers.get(incoming.key.toString());
        if (incoming.items == null && old != null && old.items != null && incoming.tier.equals(old.tier)) {
            incoming.items = old.items;
        }
        if (incoming.expanded() && incoming.items == null) {
            incoming.items = new ArrayList<>();
        }
        if (incoming.expanded() && incoming.items != null) {
            while (incoming.items.size() < incoming.capacity) {
                incoming.items.add(null);
            }
            if (incoming.items.size() > incoming.capacity) {
                incoming.items = new ArrayList<>(incoming.items.subList(0, incoming.capacity));
            }
        }
        containers.put(incoming.key.toString(), incoming);
        if (incoming.ownerUuid != null) {
            players.put(incoming.ownerUuid, incoming.ownerName);
        }
        return incoming;
    }

    public void applyPipe(JsonObject json) {
        PipeInfo p = PipeInfo.fromJson(json);
        pipes.put(p.key().toString(), p);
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

    public void removePipe(BlockKey key) {
        pipes.remove(key.toString());
    }

    /** All players known to the server (online heads are merged by the GUI). */
    public List<Map.Entry<UUID, String>> knownPlayers() {
        return new ArrayList<>(players.entrySet());
    }

    /** Guard for the client GUI to show only valid tier names. */
    public List<String> tierIds() {
        Map<String, Boolean> seen = new LinkedHashMap<>();
        for (Tier t : tiers) {
            seen.put(t.id(), true);
        }
        if (seen.isEmpty()) {
            for (String id : List.of("vanilla", "copper", "iron", "gold", "diamond", "netherite")) {
                seen.put(id, true);
            }
        }
        return new ArrayList<>(seen.keySet());
    }
}
