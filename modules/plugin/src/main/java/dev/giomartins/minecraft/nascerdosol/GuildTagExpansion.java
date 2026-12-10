package dev.giomartins.minecraft.nascerdosol;

import me.clip.placeholderapi.expansion.PlaceholderExpansion;
import org.bukkit.OfflinePlayer;

/**
 * {@code %ndsguilds_tag%} — a tag de guilda que o jogador escolheu mostrar.
 *
 * <p>É o único dado de guilda que vai ao TAB. O jogador pode estar em mais de
 * uma guilda sem que ninguém saiba; a tag é justamente o rótulo que ele decidiu
 * exibir, e vem do mesmo cache que alimenta o resto da expansão.
 *
 * <p>{@code persist() = true} porque a expansão pertence a este plugin: sem
 * isso, o PlaceholderAPI tentaria descarregá-la num reload e falharia ao tocar
 * uma classe que não é dele.
 */
public final class GuildTagExpansion extends PlaceholderExpansion {

    private final GuildTagCache cache;
    private final String version;

    GuildTagExpansion(GuildTagCache cache, String version) {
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
        return cache.tagOf(player.getUniqueId());
    }
}
