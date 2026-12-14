package dev.giomartins.minecraft.ndshearts;

import java.util.ArrayList;
import java.util.Collection;
import java.util.Comparator;
import java.util.List;
import java.util.function.ToIntFunction;
import org.bukkit.configuration.file.FileConfiguration;

/**
 * As regras de convivência do servidor, lidas do {@code config.yml}.
 *
 * <p>## Por que uma classe só de números
 *
 * Teto de posse, risco de morte natural, inatividade e preço são decisões do
 * dono do servidor que mudam de tempos em tempos. Isoladas aqui,
 * elas têm uma fonte única, valores padrão seguros (o servidor de produção tem
 * um {@code config.yml} antigo, sem estas seções — o plugin precisa subir mesmo
 * assim) e viram testáveis sem servidor ({@link RulesCheck}).
 *
 * <p>## Os padrões
 *
 * O padrão é o desenho aprovado: ninguém passa de 3 corações (o excedente é
 * selado), morte natural pode custar 1 coração (nunca o último), dono offline
 * por 3 dias solta os corações e cada retorno encarece 20% em abates (craft não
 * muda). PvP não transfere coração — matar jogador não rouba nada.
 */
final class Rules {

    /** Um dia em ms. Usado pela inatividade. */
    static final long DAY_MS = 86_400_000L;

    // Posse
    final int maxHearts;

    // Morte natural
    final boolean naturalLoss;
    final double baseChance;
    final double maxChance;
    final int minHearts;

    // HE9 — anti-grief de morte
    final double guardRadius;
    final int guardWindowSeconds;
    final int graceSeconds;

    // Inatividade
    final boolean inactivityEnabled;
    final int inactivityDays;

    // Preço por retorno ao pool
    final boolean priceEnabled;
    final double priceStep;
    final double priceCap;
    final boolean priceResetOnAcquire;

    // Placar de risco
    final boolean boardEnabled;
    final int boardIntervalMinutes;

    // Selo do excedente do teto
    final boolean sealEnabled;
    final int sealDays;

    // Shiny — variante cosmética rara de um coração
    final boolean shinyEnabled;
    final double shinyChance;

    private Rules(int maxHearts, boolean naturalLoss, double baseChance, double maxChance, int minHearts,
            double guardRadius, int guardWindowSeconds, int graceSeconds,
            boolean inactivityEnabled, int inactivityDays,
            boolean priceEnabled, double priceStep, double priceCap, boolean priceResetOnAcquire,
            boolean boardEnabled, int boardIntervalMinutes,
            boolean sealEnabled, int sealDays,
            boolean shinyEnabled, double shinyChance) {
        this.maxHearts = maxHearts;
        this.naturalLoss = naturalLoss;
        this.baseChance = baseChance;
        this.maxChance = maxChance;
        this.minHearts = minHearts;
        this.guardRadius = guardRadius;
        this.guardWindowSeconds = guardWindowSeconds;
        this.graceSeconds = graceSeconds;
        this.inactivityEnabled = inactivityEnabled;
        this.inactivityDays = inactivityDays;
        this.priceEnabled = priceEnabled;
        this.priceStep = priceStep;
        this.priceCap = priceCap;
        this.priceResetOnAcquire = priceResetOnAcquire;
        this.boardEnabled = boardEnabled;
        this.boardIntervalMinutes = boardIntervalMinutes;
        this.sealEnabled = sealEnabled;
        this.sealDays = sealDays;
        this.shinyEnabled = shinyEnabled;
        this.shinyChance = shinyChance;
    }

    static Rules of(FileConfiguration c) {
        return new Rules(
                Math.max(0, c.getInt("pvp.max-hearts", 3)),
                c.getBoolean("death.natural-loss", true),
                clamp(c.getDouble("death.base-chance", 0.10)),
                clamp(c.getDouble("death.max-chance", 0.60)),
                Math.max(0, c.getInt("death.min-hearts", 1)),
                Math.max(0, c.getDouble("guard.witness-radius", 10)),
                Math.max(0, c.getInt("guard.witness-seconds", 15)),
                Math.max(0, c.getInt("guard.grace-seconds", 10)),
                c.getBoolean("inactivity.enabled", true),
                Math.max(0, c.getInt("inactivity.days", 3)),
                c.getBoolean("price.enabled", true),
                Math.max(0, c.getDouble("price.step", 0.20)),
                Math.max(1, c.getDouble("price.cap", 3.0)),
                c.getBoolean("price.reset-on-acquire", true),
                c.getBoolean("board.enabled", true),
                Math.max(0, c.getInt("board.interval-minutes", 60)),
                c.getBoolean("seal.enabled", true),
                Math.max(1, c.getInt("seal.days", 3)),
                c.getBoolean("shiny.enabled", true),
                clamp(c.getDouble("shiny.chance", 1.0 / 16.0)));
    }

    /**
     * Encounter: chance efetiva de o coração cair neste abate.
     *
     * <p>O preço de reconquista (HE5) DIVIDE a chance: quem já trocou muito
     * reconquista mais difícil. Só se aplica a corações por abate.
     */
    static double encounterChance(double base, boolean kill, double price) {
        if (base <= 0) {
            return 0;
        }
        double penalty = kill && price > 1.0 ? price : 1.0;
        return Math.max(0, Math.min(1, base / penalty));
    }

    /** O teto de posse foi atingido? {@code maxHearts} 0 = sem teto. */
    boolean capReached(int owned) {
        return maxHearts > 0 && owned >= maxHearts;
    }

    /**
     * Chance de perder 1 coração numa morte natural.
     *
     * <p>{@code base × (owned − minHearts)}, com piso no {@code minHearts}: quem
     * tem o mínimo (1) não perde nada, e o teto impede 100%. Com os padrões:
     * 1 coração 0%, 2 → 10%, 3 → 20%, 4 → 30%, 5 → 40%.
     */
    double naturalChance(int owned) {
        if (!naturalLoss || owned <= minHearts) {
            return 0;
        }
        return Math.min(maxChance, baseChance * (owned - minHearts));
    }

    /**
     * HE9: a morte sem assassino só conta se a vítima estava sozinha.
     *
     * <p>{@code hitRecently} = dano de jogador (ou de TNT acesa por jogador) nos
     * últimos {@code guard.witness-seconds}. {@code nearest} = distância do
     * jogador mais próximo no momento da morte, em blocos. Empurrar alguém para
     * a lava exige estar perto; acender TNT e sair cai na janela de dano.
     */
    static boolean naturalAllowed(boolean hitRecently, double nearest, double radius) {
        return !hitRecently && nearest > radius;
    }

    /**
     * Quantos abates/crafts a conquista pede.
     *
     * <p>O preço só encarece {@code mob_kill}; craft fica como está, de propósito
     * (decisão do dono: o craft não pode ficar mais difícil). {@code ceil} porque
     * não existe meio abate.
     */
    static int requiredCount(int base, boolean mobKill, double price) {
        int b = Math.max(1, base);
        if (!mobKill || price <= 1.0) {
            return b;
        }
        return Math.max(b, (int) Math.ceil(b * price));
    }

    /** Próximo preço: soma {@code step}, sem passar do teto e sem descer de 1. */
    static double nextPrice(double current, double step, double cap) {
        double next = Math.max(1, current) + Math.max(0, step);
        return Math.min(Math.max(1, cap), next);
    }

    /**
     * Ordem da normalização do teto: quem tem MAIS bônus de vida fica; empate
     * desempata pela ordem do catálogo. Determinístico de propósito — a mesma
     * coleção sempre libera os mesmos kinds, e o jogador pode conferir a regra.
     *
     * @param value bônus de vida do kind (corações)
     * @param order posição do kind no catálogo
     */
    static List<String> normalizeOrder(Collection<String> kinds,
            ToIntFunction<String> value, ToIntFunction<String> order) {
        List<String> sorted = new ArrayList<>(kinds);
        sorted.sort(Comparator
                .comparingInt(value).reversed()
                .thenComparingInt(order));
        return sorted;
    }

    /**
     * O conjunto ATIVO de uma coleção maior que o teto.
     *
     * <p>Quem tem mais que {@code cap} corações só pode usar {@code cap}: os
     * outros ficam selados (posse preservada, sem vida/passivas/habilidades). A
     * escolha do jogador vem primeiro; o resto é completado pela ordem
     * determinística de {@link #normalizeOrder}. Assim a mesma coleção sempre
     * resulta no mesmo conjunto ativo e a regra é auditável.
     *
     * <p>{@code cap <= 0} (sem teto) devolve tudo: nada é selado.
     */
    static List<String> activeSet(Collection<String> owned, Collection<String> preferred,
            int cap, ToIntFunction<String> value, ToIntFunction<String> order) {
        List<String> all = new ArrayList<>(owned);
        if (cap <= 0 || all.size() <= cap) {
            return all;
        }
        List<String> chosen = new ArrayList<>(cap);
        if (preferred != null) {
            for (String kind : preferred) {
                if (chosen.size() >= cap) {
                    break;
                }
                if (all.contains(kind) && !chosen.contains(kind)) {
                    chosen.add(kind);
                }
            }
        }
        for (String kind : normalizeOrder(all, value, order)) {
            if (chosen.size() >= cap) {
                break;
            }
            if (!chosen.contains(kind)) {
                chosen.add(kind);
            }
        }
        return chosen;
    }

    /** Quando o selo vence (epoch ms). {@code days <= 0} = nunca. */
    static long sealDeadline(long now, int days) {
        return days <= 0 ? 0L : now + days * DAY_MS;
    }

    /** O selo venceu? {@code deadline <= 0} = sem prazo, nunca vence. */
    static boolean sealExpired(long deadline, long now) {
        return deadline > 0 && now >= deadline;
    }

    private static double clamp(double value) {
        return Math.max(0, Math.min(1, value));
    }
}
