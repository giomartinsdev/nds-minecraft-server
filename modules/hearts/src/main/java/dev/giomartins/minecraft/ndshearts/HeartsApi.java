package dev.giomartins.minecraft.ndshearts;

import java.util.List;
import java.util.Map;
import org.bukkit.entity.Player;

/**
 * The public port of NDSHearts, for other plugins.
 *
 * <p>## Why a separate class, and not calling {@link NdsHeartsPlugin} directly
 *
 * The plugin that opens the GUI must not know {@link Catalog}, {@link Store}
 * or NDSHearts' internal lifecycle — it only needs "open this player's screen"
 * and "give this player a heart". A small class is the contract; the
 * rest stays private, and an internal change does not break the caller.
 *
 * <p>Callers use reflection (two jars, two classloaders): the contract is the
 * names {@code heartsPortrait(Player)}, {@code heartsApply(Player, String)},
 * {@code sellHeart(Player, String, String)}, {@code openCollection(Player)},
 * {@code openAdmin(Player)}, {@code giveHeart(Player, String)},
 * {@code takeHeart(Player, String)}, {@code takeAllHearts(Player)} and
 * {@code reloadFromDisk()} — the last one is what {@code /ndsa coracoes
 * recarregar} uses to apply YAML without a restart.
 */
public final class HeartsApi {

    private final NdsHeartsPlugin plugin;

    HeartsApi(NdsHeartsPlugin plugin) {
        this.plugin = plugin;
    }

    /**
     * The portrait that menu screens draw: catalog, ownership and online roster.
     *
     * <p>Returns {@code Map}/{@code List} of simple values on purpose: the
     * other jar reads this by reflection, and a type from this jar does not cross the
     * classloader boundary.
     */
    public Map<String, Object> heartsPortrait(Player viewer) {
        return plugin.heartsPortrait(viewer);
    }

    /**
     * Applies a {@code hearts ...} line coming from a menu click.
     *
     * @return the messages for the player
     */
    public List<String> heartsApply(Player actor, String args) {
        return plugin.heartsApply(actor, args);
    }

    /**
     * Sells OWNERSHIP of a heart: the buyer becomes owner and the seller loses it.
     *
     * <p>It is the only market operation that needs a BOOLEAN response: the API
     * already charged the buyer, and a failure here must become a refund of
     * {@code sale_id}. That is why it is not a text verb.
     *
     * @return {@code false} when ownership was no longer with the seller, the
     *         heart already spent its trades or the buyer is at the cap
     */
    public boolean sellHeart(Player buyer, String kind, String sellerUUID) {
        return plugin.sellHeart(buyer, kind, sellerUUID);
    }

    /** Opens the player's collection (read-only screen). */
    public void openCollection(Player player) {
        new CollectionGui(plugin).open(player);
    }

    /**
     * Opens the admin "Corações" tab: choose an online player and give/take.
     *
     * <p>The permission check belongs to NascerDoSol (only {@code /ndsa} calls this);
     * this jar does not know the other plugin's permissions.
     */
    public void openAdmin(Player player) {
        new AdminHeartsGui(plugin).open(player);
    }

    /**
     * Gives OWNERSHIP of a heart to the player, taking it from whoever had it.
     *
     * <p>It is the admin verb (`/ndsa coracoes dar`). There is no item: ownership is
     * recorded and the bonus is applied immediately.
     *
     * @return {@code false} if the kind does not exist in the catalog
     */
    public boolean giveHeart(Player player, String kind) {
        Heart h = plugin.catalog.get(kind);
        if (h == null) {
            return false;
        }
        plugin.assignHeart(player, h);
        return true;
    }

    /**
     * Takes ONE heart from the player, if they are the owner.
     *
     * @return {@code false} if the kind does not exist or is not the player's
     */
    public boolean takeHeart(Player player, String kind) {
        Heart h = plugin.catalog.get(kind);
        if (h == null) {
            return false;
        }
        return plugin.revokeHeart(player, h);
    }

    /**
     * Takes ALL hearts from the player.
     *
     * @return how many were removed
     */
    public int takeAllHearts(Player player) {
        return plugin.revokeAllHearts(player);
    }

    /**
     * Re-reads this jar's {@code config.yml} without restarting the server.
     *
     * <p>It is the owner's "adjust heart number/text" path: the mechanic
     * stays in the jar, but catalog, health, passives, prices and recipes take
     * effect immediately. Called by reflection from NascerDoSol
     * ({@code /ndsa coracoes recarregar}) — NDSHearts has no command of its own.
     *
     * <p>Does not normalize ownership or reschedule sweeps: see
     * {@link NdsHeartsPlugin#reloadFromDisk()}.
     */
    public void reloadFromDisk() {
        plugin.reloadFromDisk();
    }
}
