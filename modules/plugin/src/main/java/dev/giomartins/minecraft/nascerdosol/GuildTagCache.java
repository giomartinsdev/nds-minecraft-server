package dev.giomartins.minecraft.nascerdosol;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import org.bukkit.Bukkit;
import org.bukkit.plugin.Plugin;

/**
 * O mapa jogador → tag que o TAB lê em {@code %ndsguilds_tag%}.
 *
 * <p>## Por que um cache e não uma consulta por placeholder
 *
 * <p>O TAB redesenha o scoreboard de cada jogador uma vez por segundo. Uma
 * requisição à API por placeholder seria uma requisição por jogador por segundo
 * para ler um dado que muda quando alguém abre o menu e escolhe outra tag — algo
 * que acontece algumas vezes por dia. O cache busca o mapa inteiro de tempos em
 * tempos e responde da memória.
 *
 * <p>## Só a tag escolhida é pública
 *
 * <p>O endpoint devolve exclusivamente o que o jogador decidiu mostrar. Guilda,
 * cargo, lista de membros e convites nunca passam por aqui: a tag é a única
 * parte da associação que o jogador aceitou tornar visível.
 */
final class GuildTagCache {

    /**
     * Cadência: 60 s. A tag muda quando o jogador escolhe outra no menu; um
     * minuto de atraso é imperceptível para um enfeite de TAB, e a rota é barata.
     */
    private static final long POLL_TICKS = 20L * 60;

    private final Plugin plugin;
    private final ApiClient api;
    /** Última resposta boa. Uma falha não apaga as tags já conhecidas. */
    private volatile Map<String, String> tags = Map.of();
    /**
     * A lista de tags das guildas ativas, o "catálogo" que o `/guild` completa.
     * Vem na MESMA resposta do mapa: um poll só para o TAB e para o chat.
     */
    private volatile List<String> guildTags = List.of();
    private boolean busy;

    GuildTagCache(Plugin plugin, ApiClient api) {
        this.plugin = plugin;
        this.api = api;
    }

    /** Busca agora e depois a cada minuto. */
    void start() {
        poll();
        Bukkit.getScheduler().runTaskTimerAsynchronously(plugin, this::poll,
                POLL_TICKS, POLL_TICKS);
    }

    /** A tag que o jogador escolheu mostrar, ou string vazia. */
    String tagOf(UUID player) {
        return tagFor(tags, player);
    }

    /**
     * A leitura pura: ausência de tag vira string vazia, nunca {@code null} —
     * um placeholder que devolve {@code null} aparece cru no TAB.
     */
    static String tagFor(Map<String, String> tags, UUID player) {
        if (player == null || tags == null) {
            return "";
        }
        String tag = tags.get(player.toString());
        return tag == null ? "" : tag;
    }

    /**
     * As tags que o {@code /guild <tag>} oferece para o que já foi digitado.
     *
     * <p>Vazio é uma resposta legítima (e a que impede o Bukkit de sugerir
     * nomes de jogadores online): o comando só aceita tag de guilda.
     */
    List<String> completions(String typed) {
        return complete(guildTags, typed);
    }

    /** A filtragem pura, testável sem servidor. */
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
            // `regionMatches(true, ...)` compara sem diferenciar maiúsculas: a
            // tag é sempre maiúscula, mas quem digita começa em minúscula.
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
                    // Uma API fora do ar não apaga o que já se sabia: o próximo
                    // tick tenta de novo e o TAB continua desenhando a tag.
                    return;
                }
                tags = Map.copyOf(answer.tags());
                // A lista pode vir ausente de uma API antiga: aí o autocompletar
                // fica vazio em vez de derrubar o comando, e o mapa do TAB
                // continua valendo.
                guildTags = answer.guildTags() == null
                        ? List.of()
                        : List.copyOf(answer.guildTags());
            } finally {
                busy = false;
            }
        });
    }
}
