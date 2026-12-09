package dev.giomartins.minecraft.urnas;

import java.time.ZonedDateTime;
import java.time.ZoneId;

/**
 * Verificação do countdown sem servidor. Rode depois do {@code mvn compile}:
 * {@code java -cp /tmp/uchk:target/classes:<papi.jar> ...UrnasCheck}.
 *
 * <p>Os casos cobrem a virada do dia, o minuto exato da abertura, singular e
 * plural, e o último minuto — os quatro jeitos de o texto mentir na tela.
 */
public final class UrnasCheck {

    public static void main(String[] args) {
        ZoneId sp = ZoneId.of("America/Sao_Paulo");

        // Meio-dia: 9 horas cravadas, sem "e 0 minutos".
        eq("9 horas", at(sp, 12, 0));

        // Uma hora antes: singular.
        eq("1 hora", at(sp, 20, 0));

        // 20:59:30 -> menos de um minuto, nao "0 minutos".
        eq("menos de 1 minuto", at(sp, 20, 59, 30));

        // Exatamente 21:00 -> ja abriu, aponta para amanha.
        eq("24 horas", at(sp, 21, 0));

        // 21:30 -> 23h30 ate a de amanha.
        eq("23 horas e 30 minutos", at(sp, 21, 30));

        // 00:05 -> 20h55.
        eq("20 horas e 55 minutos", at(sp, 0, 5));

        // 18:00 -> 3 horas.
        eq("3 horas", at(sp, 18, 0));

        // Meia-noite e meia: 20h30, plural em ambos.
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
