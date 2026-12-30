package dev.giomartins.minecraft.ndshearts;

import java.util.ArrayList;
import java.util.List;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.NamedTextColor;

/**
 * The Portuguese description of what a heart DOES — the source of the GUI lines.
 *
 * <p>Three blocks, always in the same order: passive (what is always on), cast (the
 * button) and combat actives (the seasoning). All text comes from the same {@link Heart}
 * the engine uses, so there is no description that ages without the effect changing.
 */
final class HeartText {

    private HeartText() {
    }

    /** The passives, one line per ability/potion. */
    static List<Component> passives(Heart h) {
        List<Component> out = new ArrayList<>();
        for (String id : h.abilities()) {
            out.add(line("Passiva: ", Abilities.describe(id)));
        }
        for (String id : potionIds(h)) {
            out.add(line("Passiva: ", Abilities.describe(id)));
        }
        return out;
    }

    /**
     * The heart button: what it does and the cooldown.
     *
     * <p>The trigger does NOT enter here: it is the same for every heart and appears
     * only once, on the "Como usar" item in the collection bar. Repeating "F / 3
     * agachadas" across 30 lore lines becomes noise.
     */
    static List<Component> cast(Heart h) {
        if (h.cast() == null) {
            return List.of();
        }
        String when = Casts.describe(h.cast())
                + " (recarga " + cooldown(h.castCooldown()) + ")";
        return List.of(line("Habilidade: ", when));
    }

    /** The active triggers, grouped by moment. */
    static List<Component> actives(Heart h) {
        List<Component> out = new ArrayList<>();
        addTrigger(out, "Ao acertar: ", h.onHit());
        addTrigger(out, "No crítico: ", h.onCrit());
        addTrigger(out, "Ao levar dano: ", h.onDamaged());
        return out;
    }

    private static void addTrigger(List<Component> out, String label, List<Heart.Effect> effects) {
        for (Heart.Effect fx : effects) {
            out.add(line(label, describe(fx)));
        }
    }

    private static Component line(String label, String text) {
        return Component.text(label, NamedTextColor.DARK_AQUA)
                .append(Component.text(text, NamedTextColor.AQUA));
    }

    /** "8s", "45s", "2h", "12h". */
    static String cooldown(int seconds) {
        if (seconds % 3600 == 0) {
            return (seconds / 3600) + "h";
        }
        if (seconds > 90) {
            long minutes = Math.round(seconds / 60.0);
            return minutes + "min";
        }
        return seconds + "s";
    }

    /** One sentence per effect, with chance and duration when they make sense. */
    static String describe(Heart.Effect fx) {
        String chance = percent(fx.chance());
        return switch (fx.type()) {
            case "fire" -> chance + " de queimar por " + seconds(fx.ticks()) + "s";
            case "slow" -> chance + " de Lentidão " + roman(fx.amplifier()) + " por "
                    + seconds(fx.ticks()) + "s";
            case "poison" -> chance + " de Veneno " + roman(fx.amplifier()) + " por "
                    + seconds(fx.ticks()) + "s";
            case "wither" -> chance + " de Wither " + roman(fx.amplifier()) + " por "
                    + seconds(fx.ticks()) + "s";
            case "levitation" -> chance + " de Levitação " + roman(fx.amplifier()) + " por "
                    + seconds(fx.ticks()) + "s";
            case "mining_fatigue" -> chance + " de Fadiga " + roman(fx.amplifier()) + " por "
                    + seconds(fx.ticks()) + "s";
            case "blindness" -> chance + " de Cegueira por " + seconds(fx.ticks()) + "s";
            case "weakness" -> chance + " de Fraqueza " + roman(fx.amplifier()) + " por "
                    + seconds(fx.ticks()) + "s";
            case "nausea" -> chance + " de Náusea por " + seconds(fx.ticks()) + "s";
            case "hunger" -> chance + " de Fome " + roman(fx.amplifier()) + " por "
                    + seconds(fx.ticks()) + "s";
            case "darkness" -> chance + " de Escuridão por " + seconds(fx.ticks()) + "s";
            case "glowing" -> chance + " de Brilho por " + seconds(fx.ticks()) + "s";
            case "explosion" -> chance + " de explosão: +dano e a vítima voa";
            case "knockback" -> chance + " de arremessar longe";
            case "damage" -> chance + " de +" + trim(fx.amount()) + " de dano";
            case "heal" -> chance + " de curar " + trim(fx.amount()) + " de vida";
            case "lifesteal" -> chance + " de roubar " + trim(fx.amount()) + " de vida";
            case "dodge" -> chance + " de esquivar";
            case "deflect" -> chance + " de desviar do golpe";
            case "reflect_fire" -> chance + " de devolver fogo a quem bate";
            case "thorns" -> "devolve " + trim(fx.amount() <= 0 ? 2 : fx.amount())
                    + " de dano a quem bate";
            case "ink" -> chance + " de cegar e confundir quem bate";
            default -> chance.isEmpty() ? pretty(fx.type()) : chance + " de " + pretty(fx.type());
        };
    }

    static String percent(double chance) {
        if (chance >= 0.999) {
            return "sempre";
        }
        return Math.round(chance * 100) + "%";
    }

    static String seconds(int ticks) {
        return trim(ticks / 20.0);
    }

    static String roman(int amplifier) {
        return switch (amplifier) {
            case 0 -> "I";
            case 1 -> "II";
            case 2 -> "III";
            case 3 -> "IV";
            case 4 -> "V";
            default -> String.valueOf(amplifier + 1);
        };
    }

    static String trim(double v) {
        return v == Math.rint(v)
                ? String.valueOf((long) v)
                : String.format(java.util.Locale.ROOT, "%.1f", v);
    }

    static String pretty(String raw) {
        if (raw == null) {
            return "?";
        }
        String s = raw.toLowerCase(java.util.Locale.ROOT).replace('_', ' ');
        return s.isEmpty() ? "?" : Character.toUpperCase(s.charAt(0)) + s.substring(1);
    }

    /** The heart's potion ids, in the order YAML declared them. */
    static List<String> potionIds(Heart h) {
        List<String> out = new ArrayList<>();
        for (org.bukkit.potion.PotionEffectType type : h.potions()) {
            out.add(type.getKey().getKey());
        }
        return out;
    }
}
