package dev.giomartins.minecraft.ndshearts;

import java.util.Map;
import java.util.Set;
import java.util.TreeMap;

/**
 * Os CASTS — o "botão" de cada coração: F no PC, 3 agachadas no celular.
 *
 * <p>## Por que dois controles e não um comando
 *
 * F é o `Swap Off-Hand` do Java e funciona bem no PC. O Bedrock estável não tem
 * esse botão (o de trocar de mão chega no 26.70, lançamento previsto para
 * 2027), então o celular continua com o gesto de agachar. Um comando seria a
 * terceira porta, e a única que atrapalha no combate.
 *
 * <p>## Um cast por coração, sem repetição
 *
 * Cada id é um comportamento com código próprio. Se dois corações disparassem o
 * mesmo cast, um deles não teria motivo para existir. Os 22 aqui são usados uma
 * vez cada, e o {@link ConfigCheck} reprova o catálogo se um id aparecer duas
 * vezes.
 *
 * <p>## Recarga
 *
 * Em segundos, no YAML, por coração, persistida em {@code nds_hearts_cooldowns}.
 * O texto é a fonte única da GUI.
 */
final class Casts {

    /** id -> o que o jogador vê na coleção. */
    static final Map<String, String> TEXT;

    /** Efeitos que um cast pode declarar no YAML. */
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

    /** A linha da GUI para o cast. */
    static String describe(String id) {
        return TEXT.getOrDefault(id, "Habilidade " + id);
    }

    static java.util.Collection<String> all() {
        return TEXT.keySet();
    }
}
