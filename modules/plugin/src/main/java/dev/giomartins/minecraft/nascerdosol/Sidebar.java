package dev.giomartins.minecraft.nascerdosol;

import org.bukkit.Bukkit;
import org.bukkit.entity.Player;
import org.bukkit.plugin.Plugin;
import org.bukkit.scoreboard.Criteria;
import org.bukkit.scoreboard.DisplaySlot;
import org.bukkit.scoreboard.Objective;
import org.bukkit.scoreboard.Scoreboard;

/**
 * The sidebar: the viewer's OWN coin balance, redrawn once a second. It reads
 * like a `.wallet` — a number about you, not a leaderboard.
 *
 * <p>It reads {@link WalletFeed}'s last snapshot and never touches the network
 * itself. The feed knows EVERYBODY online; the sidebar deliberately shows one
 * line. Whoever wants the full picture reads {@link WalletFeed#snapshot()}, so a
 * different screen can be built later without polling differently.
 *
 * <p>## Why the entry is a fixed label and the score is the balance
 *
 * <p>A sidebar line is "entry text ......... score". The entry is what the player
 * reads, the score is the number in the column. With a CONSTANT label the text
 * never changes, so each tick writes only a number — nothing is removed and
 * re-added, which is what makes a sidebar flicker. A label carrying the balance
 * would rewrite the whole line every second.
 *
 * <p>## Why one board per player
 *
 * <p>Bukkit's main scoreboard is shared with vanilla mechanics (death counters,
 * team colours). Drawing there would fight them, and a plugin reload would leave
 * the lines behind. A private board owns only what this class put on it.
 */
final class Sidebar {

    /** One second, the same cadence the wallet feed polls at. */
    private static final long REFRESH_TICKS = 20L;

    /** Objective name, stable so a reload finds its own board instead of adding one. */
    private static final String OBJECTIVE = "nds_coins";

    /** The one line a player reads. Constant on purpose: see the class comment. */
    private static final String LABEL = "Sua carteira";

    /**
     * The second line: novidades. It appears only when the inbox badge is not
     * zero — a permanent "Novidades: 0" would be a line the player learns to
     * ignore.
     */
    private static final String NOTICES = "Novidades";

    private final Plugin plugin;
    private final WalletFeed wallets;
    private final NotificationFeed notifications;
    private final String title;

    Sidebar(Plugin plugin, WalletFeed wallets, NotificationFeed notifications, String title) {
        this.plugin = plugin;
        this.wallets = wallets;
        this.notifications = notifications;
        this.title = title;
    }

    /** Draws once now and every second after. */
    void start() {
        Bukkit.getScheduler().runTaskTimer(plugin, this::refresh, 1L, REFRESH_TICKS);
    }

    private void refresh() {
        for (Player viewer : Bukkit.getOnlinePlayers()) {
            draw(viewer);
        }
    }

    private void draw(Player viewer) {
        Scoreboard board = viewer.getScoreboard();
        Objective objective = board.getObjective(OBJECTIVE);
        if (objective == null) {
            board = Bukkit.getScoreboardManager().getNewScoreboard();
            objective = board.registerNewObjective(OBJECTIVE, Criteria.DUMMY, Renderer.text(title));
            objective.setDisplaySlot(DisplaySlot.SIDEBAR);
            viewer.setScoreboard(board);
        }
        objective.getScore(LABEL).setScore(scoreOf(viewer));

        // The badge line: drawn from the live feed's last answer, never from a
        // second request. A zero news count removes the line instead of drawing
        // a constant zero.
        int news = notifications == null ? 0 : notifications.unreadOf(viewer.getUniqueId());
        if (news > 0) {
            objective.getScore(NOTICES).setScore(Math.min(Integer.MAX_VALUE, news));
        } else {
            board.resetScores(NOTICES);
        }
    }

    /** The score column is an int; the balance is a long, but not by that much. */
    private int scoreOf(Player player) {
        return (int) Math.min(Integer.MAX_VALUE, Math.max(0, wallets.balanceOf(player.getUniqueId())));
    }
}
