package dev.giomartins.minecraft.ndshearts;

import java.util.Map;
import java.util.Set;
import java.util.TreeMap;

/**
 * The passives the plugin knows how to run.
 *
 * <p>## Two families
 *
 * A passive is either an infinite POTION (night vision, resistance, high jump...) or
 * an ABILITY of this jar (climb walls, shoot without an arrow, feel no
 * hunger...). The YAML writes both in the same `passive:` list; the parser separates
 * them by id.
 *
 * <p>## Catalog rule
 *
 * Each passive appears on ONE heart only. If two hearts gave the same thing,
 * one of them had no reason to exist — and the player felt that when collecting
 * both. `slow_falling` belongs to ice, `night_vision` to warden, `resistance` to
 * guardian: the rest is the mob's own behavior.
 *
 * <p>## Why a text map here
 *
 * The collection shows what each heart DOES. If the description lived in the YAML
 * `lore`, it would age silently when the effect changed. Here the text is the
 * same source the code uses to recognize the id.
 */
final class Abilities {

    /** Real abilities (events/tasks), with one description line. */
    static final Map<String, String> CUSTOM;
    /** Potions that can be passive. */
    static final Set<String> POTIONS;
    /** Potion text, in the same order they appear in the GUI. */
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

    /** An id the plugin recognizes (potion or ability). */
    static boolean known(String id) {
        return POTIONS.contains(id) || CUSTOM.containsKey(id);
    }

    /** Is it a code ability (not a potion)? */
    static boolean custom(String id) {
        return CUSTOM.containsKey(id);
    }

    /** The GUI line for a passive id. */
    static String describe(String id) {
        String custom = CUSTOM.get(id);
        if (custom != null) {
            return custom;
        }
        String potion = POTION_TEXT.get(id);
        return potion != null ? potion : "Passiva " + id;
    }
}
