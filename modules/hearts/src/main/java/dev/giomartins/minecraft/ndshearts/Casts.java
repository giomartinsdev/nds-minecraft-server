package dev.giomartins.minecraft.ndshearts;

import java.util.Map;
import java.util.Set;
import java.util.TreeMap;

/**
 * The CASTS — each heart's "button": F on PC, 3 sneaks on mobile.
 *
 * <p>## Why two controls and not a command
 *
 * F is Java's `Swap Off-Hand` and works well on PC. Stable Bedrock does not have
 * that button (the swap-hand one arrives in 26.70, scheduled for
 * 2027), so mobile keeps the sneak gesture. A command would be the
 * third door, and the only one that gets in the way in combat.
 *
 * <p>## One cast per heart, no repetition
 *
 * Each id is a behavior with its own code. If two hearts fired the
 * same cast, one of them would have no reason to exist. The 22 here are used once
 * each, and {@link ConfigCheck} rejects the catalog if an id appears twice.
 *
 * <p>Cooldown
 *
 * In seconds, in YAML, per heart, persisted in {@code nds_hearts_cooldowns}.
 * The text is the GUI's single source.
 */
final class Casts {

    /** id -> what the player sees in the collection. */
    static final Map<String, String> TEXT;

    /** Effects a cast can declare in YAML. */
    static final Set<String> EFFECTS = Set.of(
            "fire", "slow", "poison", "wither", "levitation", "mining_fatigue", "blindness",
            "weakness", "nausea", "hunger", "darkness", "glowing", "speed", "strength",
            "resistance", "regeneration", "jump_boost", "absorption", "haste", "invisibility",
            "health_boost", "dolphins_grace", "night_vision", "slow_falling", "saturation",
            "damage", "heal", "knockback");

    static {
        Map<String, String> text = new TreeMap<>();
        text.put("anchor", "Volta à sua cama — uma vez por dia, e só com cama.");
        text.put("bloom", "Faz crescer tudo que planta num raio de 6 blocos.");
        text.put("charge", "Carga armada: explode em 3s onde você olha.");
        text.put("harpoon", "Arpão: puxa o alvo até você.");
        text.put("insight", "Conhecimento: 30 de experiência de uma vez.");
        text.put("prospect", "Garimpo: minérios por perto brilham por 15s.");
        text.put("raise", "Ergue um zumbi aliado que luta por você por 30s.");
        text.put("ram", "Coice: dispara em frente e arremessa o primeiro que acertar.");
        text.put("ward", "Sentinela: campo de Resistência II para você e quem está perto.");
        text.put("wing", "Baforada: cospe uma nuvem de bafo de dragão no chão, que machuca quem fica nela.");
        text.put("blight", "Maldição: Wither curto em quem está perto.");
        text.put("blink", "Teleporta até 8 blocos para onde você olha.");
        text.put("burrow", "Crava no chão: Resistência II por 4s, sem se mover.");
        text.put("burst", "Explosão curta: empurra quem está perto, sem quebrar bloco.");
        text.put("call_herd", "Puxa os itens caídos num raio de 8 blocos.");
        text.put("clam", "Fecha o casco: Resistência II, mais lento por 4s.");
        text.put("cloud", "Nuvem de tinta: cega quem está a até 5 blocos.");
        text.put("glide", "Plana por 5s, caindo devagar.");
        text.put("growl", "Grito: Escuridão ao redor por 3s.");
        text.put("howl", "Uivo: seus lobos ganham força e vêm; monstros perto ficam lentos.");
        text.put("ignite", "Ateia fogo em quem está à frente.");
        text.put("leap", "Salto alto para onde você olha.");
        text.put("magma", "Deixa fogo no chão por onde passar, por 5s.");
        text.put("pounce", "Pulo curto em cima do alvo, com dano extra.");
        text.put("scuttle", "Some por 3s, mas não pode atacar.");
        text.put("shell", "Concha: Resistência para você e quem está perto.");
        text.put("slam", "Batida no chão: empurra quem está em volta.");
        text.put("sprint", "Corrida: Velocidade II por 5s para você e quem estiver perto.");
        text.put("swoop", "Mergulho: desce em linha reta, atropela quem está no caminho e abre uma onda no chão.");
        text.put("venom", "Mordida: Veneno curto e Lentidão.");
        text.put("volley", "Rajada de 3 flechas de graça, em cone.");
        text.put("wail", "Lamento: Lentidão e Náusea em quem está perto.");
        text.put("web", "Teia: Lentidão em quem está perto.");
        TEXT = Map.copyOf(text);
    }

    private Casts() {
    }

    static boolean known(String id) {
        return TEXT.containsKey(id);
    }

    static boolean knownEffect(String type) {
        return EFFECTS.contains(type);
    }

    /** The GUI line for the cast. */
    static String describe(String id) {
        return TEXT.getOrDefault(id, "Habilidade " + id);
    }

    static java.util.Collection<String> all() {
        return TEXT.keySet();
    }
}
