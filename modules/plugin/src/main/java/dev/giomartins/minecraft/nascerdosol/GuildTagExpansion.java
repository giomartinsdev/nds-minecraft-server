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
        return text(cache.tagOf(player.getUniqueId()));
    }

    /**
     * A tag como o TAB precisa dela: {@code [TAG] }, com o espaço que separa do
     * nome, e VAZIA quando o jogador não escolheu nenhuma.
     *
     * <p>O banco guarda a tag CRUA ({@code LOB}); o colchete é a forma de
     * exibição em todo o resto do plugin e das telas. O formato do TAB é
     * {@code %ndsguilds_tag%%player%}: sem o espaço aqui, a linha viraria
     * {@code [LOB]Alex}, e sem os colchetes a tag sairia solta no meio do nome.
     * Devolver vazio (nunca {@code null}) evita o placeholder cru na lista.
     *
     * <p>## Cor
     *
     * <p>A API pode mandar a tag já pintada como {@code &cLOB}, um código de
     * formatação do Minecraft. O TAB desenha {@code §}, então o código é
     * traduzido aqui — {@code &} é a forma que o banco e a API falam, e o
     * jogador nunca vê o "&" cru.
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
