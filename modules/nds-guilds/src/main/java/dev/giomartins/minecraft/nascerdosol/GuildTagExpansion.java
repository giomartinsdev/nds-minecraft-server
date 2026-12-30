package dev.giomartins.minecraft.nascerdosol;

import me.clip.placeholderapi.expansion.PlaceholderExpansion;
import org.bukkit.OfflinePlayer;

/**
 * {@code %ndsguilds_tag%} — the guild tag the player chose to show.
 *
 * <p>It is the only guild datum that goes to TAB. A player may be in more than
 * one guild without anyone knowing; the tag is precisely the label they decided
 * to display, and it comes from the same cache that feeds the rest of the expansion.
 *
 * <p>{@code persist() = true} because the expansion belongs to this plugin: without
 * that, PlaceholderAPI would try to unload it on a reload and fail touching a class
 * that is not its own.
 */
public final class GuildTagExpansion extends PlaceholderExpansion {

    private final GuildTagCache cache;
    private final String version;

    public GuildTagExpansion(GuildTagCache cache, String version) {
        this.cache = cache;
        this.version = version;
    }

    @Override
    public String getIdentifier() {
        return "ndsguilds";
    }

    @Override
    public String getAuthor() {
        return "gio";
    }

    @Override
    public String getVersion() {
        return version;
    }

    @Override
    public boolean persist() {
        return true;
    }

    @Override
    public String onRequest(OfflinePlayer player, String params) {
        if (player == null || !params.equalsIgnoreCase("tag")) {
            return null;
        }
        return text(cache.tagOf(player.getUniqueId()));
    }

    /**
     * The tag as TAB needs it: {@code [TAG] }, with the space that separates it
     * from the name, and EMPTY when the player chose none.
     *
     * <p>The database stores the RAW tag ({@code LOB}); the brackets are the display
     * form everywhere else in the plugin and its screens. The TAB format is
     * {@code %ndsguilds_tag%%player%}: without the space here, the line would become
     * {@code [LOB]Alex}, and without the brackets the tag would float in the middle of the name.
     * Returning empty (never {@code null}) avoids the raw placeholder in the list.
     *
     * <p>## Color
     *
     * <p>The API may send the tag already painted as {@code &cLOB}, a Minecraft
     * formatting code. TAB draws {@code §}, so the code is translated here —
     * {@code &} is the form the database and the API speak, and the player never
     * sees the raw "&".
     */
    static String text(String tag) {
        if (tag == null || tag.isEmpty()) {
            return "";
        }
        String body = tag;
        String color = "";
        if (tag.length() >= 2 && tag.charAt(0) == '&') {
            color = "§" + Character.toLowerCase(tag.charAt(1));
            body = tag.substring(2);
        }
        return color + "[" + body + "] ";
    }
}
