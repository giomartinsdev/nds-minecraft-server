package dev.giomartins.minecraft.ndsdimensions;

import java.util.ArrayList;
import java.util.HashMap;
import java.util.Map;
import java.util.UUID;
import org.bukkit.Bukkit;
import org.bukkit.entity.Player;
import org.bukkit.plugin.Plugin;
import org.bukkit.scoreboard.Criteria;
import org.bukkit.scoreboard.DisplaySlot;
import org.bukkit.scoreboard.Objective;
import org.bukkit.scoreboard.Scoreboard;

/**
 * Per-player countdown sidebar.
 *
 * <p>If NascerDoSol's coin sidebar is installed, its private board already has
 * the {@code nds_coins} objective. We reuse that board and add our own
 * {@code ndsdim} objective so the two plugins do not replace each other's
 * scoreboard every second.
 */
final class SessionSidebar {

    private static final String OBJECTIVE = "ndsdim";
    private static final String COMPANION_COINS = "nds_coins";
    private static final String TITLE = "&6&lGuardião das Dimensões";

    private final Map<UUID, Lines> drawn = new HashMap<>();

    private record Lines(Scoreboard board, String line1, String line2) {}

    void draw(Player player, DimensionSettings settings, ActiveSession session, long now) {
        UUID uuid = player.getUniqueId();
        Scoreboard board = player.getScoreboard();
        Objective objective = board.getObjective(OBJECTIVE);
        if (objective == null) {
            if (board.getObjective(COMPANION_COINS) == null) {
                board = Bukkit.getScoreboardManager().getNewScoreboard();
                if (coinsSidebarPresent()) {
                    // Companion objective keeps NascerDoSol's Sidebar on this
                    // same board instead of replacing it with a fresh one.
                    board.registerNewObjective(COMPANION_COINS, Criteria.DUMMY,
                            Text.component("&6☀ &e&lNDSCoins"));
                }
                player.setScoreboard(board);
            }
            objective = board.registerNewObjective(OBJECTIVE, Criteria.DUMMY, Text.component(TITLE));
            objective.setDisplaySlot(DisplaySlot.SIDEBAR);
        }

        String dimLine = "Dimensão: " + settings.dimensionName(session.dimension());
        String timeLine = "Tempo: " + DimensionSettings.formatTime(session.remainingSeconds(now));

        Lines previous = drawn.get(uuid);
        if (previous != null) {
            if (previous.board() == board) {
                if (!previous.line1().equals(dimLine)) {
                    board.resetScores(previous.line1());
                }
                if (!previous.line2().equals(timeLine)) {
                    board.resetScores(previous.line2());
                }
            } else {
                clearBoardLines(previous);
            }
        }
        objective.getScore(dimLine).setScore(2);
        objective.getScore(timeLine).setScore(1);
        drawn.put(uuid, new Lines(board, dimLine, timeLine));
    }

    void clear(Player player) {
        UUID uuid = player.getUniqueId();
        Lines previous = drawn.remove(uuid);
        if (previous != null) {
            clearBoardLines(previous);
        }
        Scoreboard board = player.getScoreboard();
        Objective objective = board.getObjective(OBJECTIVE);
        if (objective == null) {
            return;
        }
        try {
            objective.unregister();
        } catch (RuntimeException ignored) {
            // Already gone; the board reference is all that mattered.
        }
        Objective coins = board.getObjective(COMPANION_COINS);
        if (coins != null && coinsSidebarPresent()) {
            coins.setDisplaySlot(DisplaySlot.SIDEBAR);
        } else {
            player.setScoreboard(Bukkit.getScoreboardManager().getMainScoreboard());
        }
    }

    void clearOffline(UUID uuid) {
        drawn.remove(uuid);
    }

    void clearOnline() {
        for (UUID uuid : new ArrayList<>(drawn.keySet())) {
            Player player = Bukkit.getPlayer(uuid);
            if (player != null && player.isOnline()) {
                clear(player);
            } else {
                drawn.remove(uuid);
            }
        }
    }

    private static void clearBoardLines(Lines lines) {
        if (lines == null || lines.board() == null) {
            return;
        }
        try {
            lines.board().resetScores(lines.line1());
            lines.board().resetScores(lines.line2());
        } catch (RuntimeException ignored) {
            // Board was already discarded.
        }
    }

    private static boolean coinsSidebarPresent() {
        Plugin plugin = Bukkit.getPluginManager().getPlugin("NascerDoSol");
        return plugin != null && plugin.isEnabled();
    }
}
