package dev.giomartins.minecraft.ndshearts;

import me.clip.placeholderapi.expansion.PlaceholderExpansion;
import org.bukkit.OfflinePlayer;

/**
 * NDSHearts placeholders for TAB: {@code %ndshearts_count%}.
 *
 * <p>## Why it exists
 *
 * <p>The TAB scoreboard shows how many hearts the player owns. The number lives
 * in this jar's {@link Store} (ownership in Postgres, mirrored in memory), and TAB
 * only knows how to read placeholders — it does not talk to another plugin. Without this class, the line
 * would have to be deduced from {@code %player_max_health%} (base 20 + 2 per
 * heart), which breaks as soon as anything else changes max health.
 *
 * <p>## Why {@code persist() = true}
 *
 * <p>An expansion registered by a plugin is not "local" (it did not come from the
 * {@code expansions/} folder). {@code persist() = true} tells PlaceholderAPI to
 * keep it registered across reloads, instead of trying to unload a
 * class that belongs to this plugin.
 */
public final class HeartsExpansion extends PlaceholderExpansion {

    private final NdsHeartsPlugin plugin;

    HeartsExpansion(NdsHeartsPlugin plugin) {
        this.plugin = plugin;
    }

    @Override
    public String getIdentifier() {
        return "ndshearts";
    }

    @Override
    public String getAuthor() {
        return "gio";
    }

    @Override
    public String getVersion() {
        return plugin.getPluginMeta().getVersion();
    }

    @Override
    public boolean persist() {
        return true;
    }

    @Override
    public String onRequest(OfflinePlayer player, String params) {
        if (player == null) {
            return null;
        }
        if (params.equalsIgnoreCase("count")) {
            return Integer.toString(plugin.store.ownedBy(player.getUniqueId()).size());
        }
        return null;
    }
}
