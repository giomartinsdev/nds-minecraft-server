package dev.giomartins.minecraft.urnas;

import java.time.Duration;
import java.time.ZoneId;
import java.time.ZonedDateTime;
import me.clip.placeholderapi.expansion.PlaceholderExpansion;
import org.bukkit.OfflinePlayer;

/**
 * How long until the urns open: {@code %urnas_countdown%} returns the time
 * until the next 21h in words, like {@code 3 horas e 47 minutos}.
 *
 * <p>It was born because TAB does not do math. It has {@code %time%} and
 * {@code %server_time_HH:mm%}, which show the formatted current time, but no
 * placeholder can subtract a target hour from "now" — a placeholder that
 * returns text is the only way for the scoreboard to show a countdown clock.
 *
 * <p>Timezone: the server's ({@link ZoneId#systemDefault()}), which is the same one the
 * TAB {@code %time%} draws next to it. Pinning {@code America/Sao_Paulo} here
 * would make the countdown and the time line disagree if the host changes timezone.
 *
 * <p>Target: the next 21h. After 21h the target becomes tomorrow's, so the line
 * always points to the next opening instead of zeroing and stopping.
 */
public final class UrnasExpansion extends PlaceholderExpansion {

    /** Hour when the urns open. */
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
     * No persist(): an expansion coming from the `expansions/` folder is already
     * registered by PlaceholderAPI itself, not by a plugin. `persist() = true` makes it
     * impossible to unload, and then `/papi reload` never accepts a new
     * jar — "Identifier is already in use". The default (false) is what allows
     * updating the expansion without a restart.
     */

    @Override
    public String onRequest(OfflinePlayer player, String params) {
        if (!params.equalsIgnoreCase("countdown")) {
            return null;
        }
        return restante(ZonedDateTime.now(ZoneId.systemDefault()));
    }

    /**
     * Time until the next {@value #ABERTURA_HORA}h, starting from {@code now},
     * in words. Separated from {@link #onRequest} so it is verifiable without a
     * server: {@code UrnasCheck} passes a fixed time.
     *
     * <p>Words and not {@code HH:mm} because that is what the player reads at a glance on the
     * sidebar: "3 horas e 47 minutos" needs no mental conversion.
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
            // Last minute: "0 minutos" would read as if it were already open.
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
