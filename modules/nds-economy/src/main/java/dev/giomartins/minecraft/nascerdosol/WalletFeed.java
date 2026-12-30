package dev.giomartins.minecraft.nascerdosol;

import java.util.Collection;
import java.util.Collections;
import java.util.HashMap;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.bukkit.Bukkit;
import org.bukkit.entity.Player;
import org.bukkit.plugin.Plugin;

/**
 * The coin balance of everybody online, refreshed once a second.
 *
 * <p>It is the ONLY place that asks the API for the wallet aggregate: a sidebar
 * that called the route per player would multiply the round trip by how many
 * are online, and two rows of the same screen would describe two different
 * instants. One request, one answer, one snapshot.
 *
 * <p>The rendering is not here on purpose. This class keeps the last snapshot and
 * answers {@link #balanceOf(UUID)} for whoever draws it — a scoreboard, a tab
 * list or a boss bar — so a change of look never touches the polling.
 *
 * <p>A failed tick keeps the previous snapshot: a coin balance one second old is
 * what a scoreboard is, and blanking the line because the API hiccuped would be
 * worse than the number it was showing.
 */
public final class WalletFeed {

    /**
     * Cadence: 20 ticks is one second, matching the sidebar's own refresh. The
     * API caches the aggregate for a few seconds and drops it on every coin
     * movement, so this is a cheap request and not a query per tick.
     */
    private static final long POLL_TICKS = 20L;

    private final Plugin plugin;
    private final ApiClient api;
    /** Guards against two overlapping ticks: a slow answer must not stack. */
    private boolean busy;
    /** Last snapshot, keyed by player UUID. Empty until the first answer. */
    private volatile Map<UUID, Long> balances = Collections.emptyMap();

    public WalletFeed(Plugin plugin, ApiClient api) {
        this.plugin = plugin;
        this.api = api;
    }

    /** Polls once now and every second after. */
    public void start() {
        poll();
        // The timer runs on the MAIN thread on purpose: it only reads the online
        // list (which Bukkit does not allow from an async task) and fires an
        // asynchronous request. The blocking part — the HTTP round trip — happens
        // in {@link ApiClient}, never here.
        Bukkit.getScheduler().runTaskTimer(plugin, this::poll, POLL_TICKS, POLL_TICKS);
    }

    /**
     * The last known balance of one player, or zero when the snapshot does not
     * know them yet (offline, or the first tick has not landed).
     */
    public long balanceOf(UUID player) {
        Long balance = balances.get(player);
        return balance == null ? 0L : balance;
    }

    /** The whole snapshot, for a renderer that draws every line at once. */
    public Map<UUID, Long> snapshot() {
        return balances;
    }

    private void poll() {
        if (busy) {
            return;
        }
        // The online list is read on the MAIN thread: Bukkit's player collection
        // is not safe to walk from an async task.
        Collection<? extends Player> online = Bukkit.getOnlinePlayers();
        if (online.isEmpty()) {
            balances = Collections.emptyMap();
            return;
        }
        List<String> uuids = online.stream().map(player -> player.getUniqueId().toString()).toList();

        busy = true;
        api.wallets(uuids).whenComplete((answer, error) -> {
            try {
                if (error != null || answer == null || answer.wallets() == null) {
                    // Keep the previous snapshot: see the class comment.
                    return;
                }
                Map<UUID, Long> next = new HashMap<>(answer.wallets().size());
                for (Dto.Wallet wallet : answer.wallets()) {
                    if (wallet == null || wallet.uuid() == null) {
                        continue;
                    }
                    try {
                        next.put(UUID.fromString(wallet.uuid()), wallet.balance());
                    } catch (IllegalArgumentException ignored) {
                        // Not a uuid the plugin can key on: skip it rather than
                        // fail the whole snapshot over one bad row.
                    }
                }
                balances = Map.copyOf(next);
            } finally {
                busy = false;
            }
        });
    }
}
