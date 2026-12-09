package dev.giomartins.minecraft.ndshearts;

import me.clip.placeholderapi.expansion.PlaceholderExpansion;
import org.bukkit.OfflinePlayer;

/**
 * Placeholders do NDSHearts para o TAB: {@code %ndshearts_count%}.
 *
 * <p>## Por que existe
 *
 * <p>O scoreboard do TAB mostra quantos corações o jogador possui. O número vive
 * no {@link Store} deste jar (posse no Postgres, espelhada em memória), e o TAB
 * só sabe ler placeholders — não fala com outro plugin. Sem esta classe, a linha
 * teria que ser deduzida de {@code %player_max_health%} (base 20 + 2 por
 * coração), o que quebra assim que outra coisa mexe na vida máxima.
 *
 * <p>## Por que {@code persist() = true}
 *
 * <p>Expansão registrada por um plugin não é "local" (não veio da pasta
 * {@code expansions/}). {@code persist() = true} diz ao PlaceholderAPI para
 * mantê-la registrada em recarregamentos, em vez de tentar descarregar uma
 * classe que pertence a este plugin.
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
