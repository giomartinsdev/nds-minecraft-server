package dev.giomartins.minecraft.urnas;

import java.time.Duration;
import java.time.ZoneId;
import java.time.ZonedDateTime;
import me.clip.placeholderapi.expansion.PlaceholderExpansion;
import org.bukkit.OfflinePlayer;

/**
 * Quanto falta para as urnas abrirem: {@code %urnas_countdown%} devolve o tempo
 * até a próxima 21h por extenso, tipo {@code 3 horas e 47 minutos}.
 *
 * <p>Nasceu porque o TAB não faz conta. Ele tem {@code %time%} e
 * {@code %server_time_HH:mm%}, que mostram a hora atual formatada, mas nenhum
 * placeholder consegue subtrair uma hora alvo de "agora" — placeholder que
 * devolve texto é o único jeito de o scoreboard mostrar um relógio regressivo.
 *
 * <p>Fuso: o do servidor ({@link ZoneId#systemDefault()}), que é o mesmo que o
 * {@code %time%} do TAB desenha ao lado. Fixar {@code America/Sao_Paulo} aqui
 * faria o countdown e a linha de hora discordarem caso o host mude de fuso.
 *
 * <p>Alvo: a próxima 21h. Depois das 21h o alvo vira a de amanhã, então a linha
 * sempre aponta para a próxima abertura em vez de zerar e ficar parada.
 */
public final class UrnasExpansion extends PlaceholderExpansion {

    /** Hora em que as urnas abrem. */
    private static final int ABERTURA_HORA = 21;

    @Override
    public String getIdentifier() {
        return "urnas";
    }

    @Override
    public String getAuthor() {
        return "gio";
    }

    @Override
    public String getVersion() {
        return "1.0.0";
    }

    /*
     * Sem persist(): expansão vinda da pasta `expansions/` já é registrada pelo
     * próprio PlaceholderAPI, não por um plugin. `persist() = true` a torna
     * impossível de descarregar, e com isso `/papi reload` nunca aceita um jar
     * novo — "Identifier is already in use". O default (false) é o que permite
     * atualizar a expansão sem restart.
     */

    @Override
    public String onRequest(OfflinePlayer player, String params) {
        if (!params.equalsIgnoreCase("countdown")) {
            return null;
        }
        return restante(ZonedDateTime.now(ZoneId.systemDefault()));
    }

    /**
     * Tempo até a próxima {@value #ABERTURA_HORA}h, a partir de {@code agora},
     * por extenso. Separado de {@link #onRequest} para ser verificável sem
     * servidor: {@code UrnasCheck} passa uma hora fixa.
     *
     * <p>Extenso e não {@code HH:mm} porque é o que o jogador lê de relance no
     * sidebar: "3 horas e 47 minutos" não precisa ser convertido de cabeça.
     */
    static String restante(ZonedDateTime agora) {
        ZonedDateTime alvo = agora.withHour(ABERTURA_HORA).withMinute(0).withSecond(0).withNano(0);
        if (!alvo.isAfter(agora)) {
            alvo = alvo.plusDays(1);
        }
        Duration falta = Duration.between(agora, alvo);
        long horas = falta.toHours();
        long minutos = falta.toMinutesPart();
        if (horas == 0 && minutos == 0) {
            // Último minuto: "0 minutos" leria como se já tivesse aberto.
            return "menos de 1 minuto";
        }
        if (horas == 0) {
            return minutos + (minutos == 1 ? " minuto" : " minutos");
        }
        String h = horas + (horas == 1 ? " hora" : " horas");
        if (minutos == 0) {
            return h;
        }
        return h + " e " + minutos + (minutos == 1 ? " minuto" : " minutos");
    }
}
