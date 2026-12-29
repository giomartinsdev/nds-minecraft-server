package dev.giomartins.minecraft.urnas;

import java.time.ZonedDateTime;
import java.time.ZoneId;

/**
 * Countdown verification without a server. Run after {@code mvn compile}:
 * {@code java -cp /tmp/uchk:target/classes:<papi.jar> ...UrnasCheck}.
 *
 * <p>The cases cover the day rollover, the exact opening minute, singular and
 * plural, and the last minute — the four ways the text could lie on screen.
 */
public final class UrnasCheck {

    public static void main(String[] args) {
        ZoneId sp = ZoneId.of("America/Sao_Paulo");

        // Noon: 9 whole hours, with no "e 0 minutos".
        eq("9 horas", at(sp, 12, 0));

        // One hour before: singular.
        eq("1 hora", at(sp, 20, 0));

        // 20:59:30 -> less than a minute, not "0 minutos".
        eq("menos de 1 minuto", at(sp, 20, 59, 30));

        // Exactly 21:00 -> already open, points to tomorrow.
        eq("24 horas", at(sp, 21, 0));

        // 21:30 -> 23h30 until tomorrow's.
        eq("23 horas e 30 minutos", at(sp, 21, 30));

        // 00:05 -> 20h55.
        eq("20 horas e 55 minutos", at(sp, 0, 5));

        // 18:00 -> 3 hours.
        eq("3 horas", at(sp, 18, 0));

        // Half past midnight: 20h30, plural in both.
        eq("20 horas e 30 minutos", at(sp, 0, 30));

        System.out.println("UrnasCheck OK");
    }

    private static String at(ZoneId zone, int hour, int minute) {
        return at(zone, hour, minute, 0);
    }

    private static String at(ZoneId zone, int hour, int minute, int second) {
        return UrnasExpansion.restante(
                ZonedDateTime.of(2026, 11, 18, hour, minute, second, 0, zone));
    }

    private static void eq(String expected, String actual) {
        if (!expected.equals(actual)) {
            throw new AssertionError("esperado " + expected + ", veio " + actual);
        }
    }
}
