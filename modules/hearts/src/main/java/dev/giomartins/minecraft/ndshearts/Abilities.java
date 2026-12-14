package dev.giomartins.minecraft.ndshearts;

import java.util.Map;
import java.util.Set;
import java.util.TreeMap;

/**
 * As passivas que o plugin sabe executar.
 *
 * <p>## Duas famílias
 *
 * Uma passiva é uma POÇÃO infinita (visão noturna, resistência, pula alto...) ou
 * uma HABILIDADE deste jar (escalar parede, atirar sem flecha, não sentir
 * fome...). O YAML escreve as duas na mesma lista `passive:`; o parser separa
 * pelo id.
 *
 * <p>## Regra do catálogo
 *
 * Cada passiva aparece em UM coração só. Se dois corações davam a mesma coisa,
 * um deles não tinha motivo para existir — e o jogador sentia isso ao coletar os
 * dois. `slow_falling` é do gelo, `night_vision` do warden, `resistance` do
 * guardião: o resto é comportamento próprio do mob.
 *
 * <p>## Por que um mapa de texto aqui
 *
 * A coleção mostra o que cada coração FAZ. Se a descrição morasse no `lore` do
 * YAML, ela envelheceria em silêncio quando o efeito mudasse. Aqui o texto é a
 * mesma fonte que o código usa para reconhecer o id.
 */
final class Abilities {

    /** Habilidades de verdade (eventos/tarefas), com uma linha de descrição. */
    static final Map<String, String> CUSTOM;
    /** Poções que podem ser passivas. */
    static final Set<String> POTIONS;
    /** Texto das poções, na mesma ordem em que aparecem na GUI. */
    static final Map<String, String> POTION_TEXT;

    static {
        Map<String, String> custom = new TreeMap<>();
        custom.put("arrow_hoard", "Suas flechas não gastam: o arco atira sem munição.");
        custom.put("climb", "Agachado, sobe parede; soltou o agachamento, a escalada acaba.");
        custom.put("demolition", "Explosão não te machuca — só o estrago no chão fica.");
        custom.put("explosive_end", "Explode ao morrer — dano em volta, sem quebrar blocos.");
        custom.put("feather_boots", "Não toma dano de queda.");
        custom.put("green_thumb", "Colher plantação madura replanta sozinho.");
        custom.put("group_speed", "Aura: quem está a até 8 blocos corre junto com você.");
        custom.put("home_comfort", "Perto da sua cama, você se cura sozinho.");
        custom.put("last_stand", "Uma vez por dia, um golpe fatal te deixa com 1 coração.");
        custom.put("lava_walker", "Anda e nada na lava sem queimar.");
        custom.put("night_glide", "À noite, agachado no ar, planeia: cai devagar e desliza para onde olha.");
        custom.put("no_hunger", "A fome nunca desce.");
        custom.put("no_knockback", "Não é empurrado por golpes.");
        custom.put("pack_howl", "Lobos selvagens não te caçam; os seus ganham velocidade por perto.");
        custom.put("quiet_step", "Monstros perdem o interesse em você com frequência.");
        custom.put("scholar", "Ganha metade a mais de experiência.");
        custom.put("second_wind", "Com pouca vida, corre mais rápido por 5s.");
        custom.put("slow_blood", "Veneno e wither não te afetam.");
        custom.put("soul_harvest", "Mobs mortos por perto deixam uma alma para trás.");
        CUSTOM = Map.copyOf(custom);

        POTIONS = Set.of(
                "absorption", "dolphins_grace", "fire_resistance", "haste", "health_boost",
                "jump_boost", "luck", "night_vision", "regeneration", "resistance",
                "saturation", "slow_falling", "speed", "strength", "water_breathing");

        Map<String, String> text = new TreeMap<>();
        text.put("absorption", "Casca do End: absorve parte do primeiro golpe.");
        text.put("dolphins_grace", "Nada muito mais rápido.");
        text.put("fire_resistance", "Imune a fogo e lava.");
        text.put("haste", "Minera mais rápido.");
        text.put("health_boost", "Vida máxima extra.");
        text.put("jump_boost", "Pula mais alto.");
        text.put("luck", "Sorte em loot.");
        text.put("night_vision", "Enxerga no escuro.");
        text.put("regeneration", "Regenera vida sem parar.");
        text.put("resistance", "Leva menos dano, sempre.");
        text.put("saturation", "A fome não desce.");
        text.put("slow_falling", "Cai devagar, como uma pena.");
        text.put("speed", "Corre mais rápido.");
        text.put("strength", "Bate mais forte.");
        text.put("water_breathing", "Respira debaixo d'água.");
        POTION_TEXT = Map.copyOf(text);
    }

    private Abilities() {
    }

    /** Um id que o plugin reconhece (poção ou habilidade). */
    static boolean known(String id) {
        return POTIONS.contains(id) || CUSTOM.containsKey(id);
    }

    /** É habilidade de código (não poção)? */
    static boolean custom(String id) {
        return CUSTOM.containsKey(id);
    }

    /** A linha da GUI para um id de passiva. */
    static String describe(String id) {
        String custom = CUSTOM.get(id);
        if (custom != null) {
            return custom;
        }
        String potion = POTION_TEXT.get(id);
        return potion != null ? potion : "Passiva " + id;
    }
}
