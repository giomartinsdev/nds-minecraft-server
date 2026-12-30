package dev.giomartins.minecraft.nascerdosol;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.bukkit.Bukkit;
import org.bukkit.plugin.Plugin;

/**
 * The player → tag map that TAB reads in {@code %ndsguilds_tag%}.
 *
 * <p>## Why a cache and not a query per placeholder
 *
 * <p>TAB redraws each player's scoreboard once per second. One API request per
 * placeholder would be one request per player per second to read data that
 * changes when someone opens the menu and chooses another tag — something that
 * happens a few times a day. The cache fetches the whole map from time to time
 * and answers from memory.
 *
 * <p>## Only the chosen tag is public
 *
 * <p>The endpoint returns exclusively what the player decided to show. Guild,
 * role, member list and invites never go through here: the tag is the only part
 * of the association the player agreed to make visible.
 */
public final class GuildTagCache {

    /**
     * Cadence: 60 s. The tag changes when the player chooses another one in the
     * menu; a minute of delay is imperceptible for a TAB decoration, and the route is cheap.
     */
    private static final long POLL_TICKS = 20L * 60;

    private final Plugin plugin;
    private final ApiClient api;
    /** Last good response. A failure does not erase the tags already known. */
    private volatile Map<String, String> tags = Map.of();
    /**
     * The list of tags of active guilds, the "catalog" that {@code /nds guild} completes.
     * It comes in the SAME response as the map: one poll for TAB and for chat.
     */
    private volatile List<String> guildTags = List.of();
    private boolean busy;

    public GuildTagCache(Plugin plugin, ApiClient api) {
        this.plugin = plugin;
        this.api = api;
    }

    /** Fetches now and then every minute. */
    public void start() {
        poll();
        Bukkit.getScheduler().runTaskTimerAsynchronously(plugin, this::poll,
                POLL_TICKS, POLL_TICKS);
    }

    /** The tag the player chose to show, or an empty string. */
    public String tagOf(UUID player) {
        return tagFor(tags, player);
    }

    /**
     * The pure read: absence of a tag becomes an empty string, never {@code null} —
     * a placeholder that returns {@code null} appears raw in TAB.
     */
    static String tagFor(Map<String, String> tags, UUID player) {
        if (player == null || tags == null) {
            return "";
        }
        String tag = tags.get(player.toString());
        return tag == null ? "" : tag;
    }

    /**
     * The tags that {@code /nds guild <tag>} offers for what was already typed.
     *
     * <p>Empty is a legitimate answer (and the one that stops Bukkit from suggesting
     * online player names): the command only accepts a guild tag.
     */
    public List<String> completions(String typed) {
        return complete(guildTags, typed);
    }

    /** The pure filtering, testable without a server. */
    static List<String> complete(List<String> tags, String typed) {
        if (tags == null || tags.isEmpty()) {
            return List.of();
        }
        String prefix = typed == null ? "" : typed;
        List<String> out = new ArrayList<>();
        for (String tag : tags) {
            if (tag == null || tag.isBlank()) {
                continue;
            }
            // `regionMatches(true, ...)` compares case-insensitively: the
            // tag is always uppercase, but whoever types starts in lowercase.
            if (tag.regionMatches(true, 0, prefix, 0, prefix.length())) {
                out.add(tag);
            }
        }
        return out;
    }

    private void poll() {
        if (busy) {
            return;
        }
        busy = true;
        api.guildTags().whenComplete((answer, error) -> {
            try {
                if (error != null || answer == null || answer.tags() == null) {
                    // An API that is down does not erase what was already known: the next
                    // tick tries again and TAB keeps drawing the tag.
                    return;
                }
                tags = Map.copyOf(answer.tags());
                // The list may be missing from an old API: then autocomplete
                // stays empty instead of breaking the command, and the TAB map
                // keeps applying.
                guildTags = answer.guildTags() == null
                        ? List.of()
                        : List.copyOf(answer.guildTags());
            } finally {
                busy = false;
            }
        });
    }
}
