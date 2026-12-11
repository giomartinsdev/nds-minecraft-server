package dev.giomartins.minecraft.nascerdosol;

import java.util.List;
import java.util.Map;
import java.util.UUID;

/**
 * Self-check for {@code %ndsguilds_tag%}. No framework, no server.
 *
 * <pre>
 *   mvn -q -o test-compile
 *   mvn -q -o dependency:build-classpath -Dmdep.outputFile=/tmp/cp.txt
 *   java -cp "target/test-classes:target/classes:$(cat /tmp/cp.txt)" \
 *       dev.giomartins.minecraft.nascerdosol.GuildTagCheck
 * </pre>
 *
 * <p>What is at risk: the placeholder returns {@code null} for a player who did
 * not choose a tag, and a null placeholder is drawn RAW in the TAB ({@code
 * %ndsguilds_tag%} literal). The cache therefore answers with an empty string —
 * never null — and only for a UUID present in the chosen-tags map. Guild and
 * membership are not part of this map at all: being in a guild is not the same
 * as choosing to show its tag.
 */
public final class GuildTagCheck {

    public static void main(String[] args) {
        UUID bia = UUID.fromString("00000000-0000-0000-0009-01f290d81a27");
        UUID alex = UUID.fromString("00000000-0000-0000-0009-01f290d81b28");
        Map<String, String> tags = Map.of(bia.toString(), "VIP");

        // 1. Quem escolheu recebe a tag.
        eq("VIP", GuildTagCache.tagFor(tags, bia), "chosen tag");

        // 2. Quem não escolheu (mesmo sendo membro) devolve vazio, não a tag
        //    da guilda e não null.
        eq("", GuildTagCache.tagFor(tags, alex), "no choice -> empty");

        // 3. Entradas ausentes não explodem nem imprimem "null".
        eq("", GuildTagCache.tagFor(tags, null), "null player -> empty");
        eq("", GuildTagCache.tagFor(null, bia), "null map -> empty");
        eq("", GuildTagCache.tagFor(Map.of(), bia), "empty map -> empty");

        // 4. O formato do TAB: o banco guarda a tag CRUA, e a exibição leva os
        //    colchetes e o espaço que separa do nome; quem não tem tag não
        //    deixa buraco (`%ndsguilds_tag%%player%`).
        eq("[LOB] ", GuildTagExpansion.text("LOB"), "tag is bracketed");
        eq("", GuildTagExpansion.text(""), "no tag -> no space");
        eq("", GuildTagExpansion.text(null), "null tag -> no space");

        // 5. A cor: a API manda `&cLOB` quando o plugin pede `colors=1`, e o
        //    TAB desenha `§`. O corpo sai sem o código e sem o "&" cru.
        eq("§c[LOB] ", GuildTagExpansion.text("&cLOB"), "colored tag -> §, brackets kept");
        eq("§f[VIP] ", GuildTagExpansion.text("&fVIP"), "white is a color too");

        // 6. O autocompletar do /guild: só TAG, filtrada pelo que já foi
        //    digitado, sem diferenciar maiúsculas. Lista vazia é a resposta que
        //    impede o Bukkit de sugerir nomes de jogadores online.
        List<String> catalog = List.of("LOB", "COR", "LOBO");
        eqList(List.of("LOB", "LOBO"), GuildTagCache.complete(catalog, "lo"), "prefix, case-insensitive");
        eqList(List.of("LOB", "COR", "LOBO"), GuildTagCache.complete(catalog, ""), "empty prefix -> all");
        eqList(List.of(), GuildTagCache.complete(catalog, "zzz"), "no match -> empty");
        eqList(List.of(), GuildTagCache.complete(null, "lo"), "null catalog -> empty");
        eqList(List.of(), GuildTagCache.complete(List.of(), "lo"), "empty catalog -> empty");

        System.out.println("GuildTagCheck: OK");
    }

    private static void eqList(List<String> want, List<String> got, String what) {
        if (!want.equals(got)) {
            fail(what + ": expected " + want + ", got " + got);
        }
    }

    private static void eq(String want, String got, String what) {
        if (!want.equals(got)) {
            fail(what + ": expected \"" + want + "\", got \"" + got + "\"");
        }
    }

    private static void fail(String message) {
        throw new AssertionError(message);
    }
}
