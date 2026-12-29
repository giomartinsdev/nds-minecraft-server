package dev.giomartins.minecraft.ndshearts;

import org.bukkit.configuration.file.YamlConfiguration;

/**
 * Self-check of the anti-monopoly rules (HE1–HE8), without a server and without network.
 *
 * <pre>
 *   mvn -q test-compile
 *   mvn -q dependency:build-classpath -Dmdep.outputFile=target/cp.txt
 *   java -cp "target/test-classes:target/classes:$(cat target/cp.txt)" \
 *       dev.giomartins.minecraft.ndshearts.RulesCheck
 * </pre>
 *
 * <p>What it protects is the number that cannot slip: natural death chance,
 * ownership cap and reclaim price. An error here does not bring down the
 * server — it just lets the monopoly return silently.
 */
public final class RulesCheck {

    public static void main(String[] args) {
        defaultsAreTheApprovedDesign();
        naturalChanceGrowsAndHasFloor();
        guardDefaults();
        capStopsAtMaxHearts();
        priceOnlyScalesMobKill();
        encounterChanceShrinksWithPrice();
        nextPriceHasCapAndStep();
        normalizeKeepsTheMostValuableFirst();
        activeSetKeepsThePlayersChoice();
        sealDeadlineIsAbsolute();
        domainOverridesWin();

        System.out.println("RulesCheck OK");
    }

    private static void domainOverridesWin() {
        YamlConfiguration local = new YamlConfiguration();
        local.set("pvp.max-hearts", 2);
        local.set("death.natural-loss", true);
        local.set("inactivity.days", 9);
        java.util.Map<String, String> overrides = java.util.Map.ofEntries(
                java.util.Map.entry("hearts.max_hearts", "5"),
                java.util.Map.entry("hearts.natural_loss", "false"),
                java.util.Map.entry("hearts.natural_base_chance", "0.25"),
                java.util.Map.entry("hearts.natural_max_chance", "0.75"),
                java.util.Map.entry("hearts.natural_min_hearts", "2"),
                java.util.Map.entry("hearts.guard_radius", "12"),
                java.util.Map.entry("hearts.guard_window_seconds", "20"),
                java.util.Map.entry("hearts.grace_seconds", "4"),
                java.util.Map.entry("hearts.inactivity_enabled", "false"),
                java.util.Map.entry("hearts.inactivity_days", "7"),
                java.util.Map.entry("hearts.price_enabled", "false"),
                java.util.Map.entry("hearts.price_step", "0.5"),
                java.util.Map.entry("hearts.price_cap", "4"),
                java.util.Map.entry("hearts.price_reset_on_acquire", "false"),
                java.util.Map.entry("hearts.board_enabled", "false"),
                java.util.Map.entry("hearts.board_interval_minutes", "15"),
                java.util.Map.entry("hearts.seal_enabled", "false"),
                java.util.Map.entry("hearts.seal_days", "9"),
                java.util.Map.entry("hearts.shiny_enabled", "false"),
                java.util.Map.entry("hearts.shiny_chance", "0.5"));
        Rules r = Rules.of(local, overrides);
        ok(r.maxHearts == 5, "domain: max_hearts override wins over local 2");
        ok(!r.naturalLoss, "domain: natural_loss false wins");
        ok(close(r.baseChance, 0.25) && close(r.maxChance, 0.75),
                "domain: natural chance bounds win");
        ok(r.minHearts == 2, "domain: natural_min_hearts wins");
        ok(r.guardRadius == 12 && r.guardWindowSeconds == 20 && r.graceSeconds == 4,
                "domain: guard overrides win");
        ok(!r.inactivityEnabled && r.inactivityDays == 7, "domain: inactivity overrides win");
        ok(!r.priceEnabled && close(r.priceStep, 0.5) && close(r.priceCap, 4.0)
                && !r.priceResetOnAcquire, "domain: price overrides win");
        ok(!r.boardEnabled && r.boardIntervalMinutes == 15, "domain: board overrides win");
        ok(!r.sealEnabled && r.sealDays == 9, "domain: seal overrides win");
        ok(!r.shinyEnabled && close(r.shinyChance, 0.5), "domain: shiny overrides win");

        Rules fallback = Rules.of(local, java.util.Map.of("hearts.max_hearts", "4"));
        ok(fallback.maxHearts == 4, "domain: explicit key wins");
        ok(fallback.inactivityDays == 9, "domain: absent key keeps local config fallback");
    }

    private static void defaultsAreTheApprovedDesign() {
        Rules r = Rules.of(new YamlConfiguration());
        ok(r.maxHearts == 3, "HE2: teto padrão é 3");
        ok(r.naturalLoss, "HE3: morte natural ligada por padrão");
        ok(r.minHearts == 1, "HE3: piso de 1 coração");
        ok(r.inactivityEnabled && r.inactivityDays == 3, "HE4: 3 dias offline");
        ok(r.priceEnabled && r.priceStep == 0.20 && r.priceCap == 3.0,
                "HE5: +20% por retorno, teto 3x");
        ok(r.priceResetOnAcquire, "HE5: preço reseta ao adquirir");
        ok(r.boardEnabled, "HE8: placar ligado");
        ok(r.sealEnabled && r.sealDays == 3, "HE2: selo ligado por 3 dias");
    }

    private static void naturalChanceGrowsAndHasFloor() {
        Rules r = Rules.of(new YamlConfiguration());
        ok(r.naturalChance(1) == 0.0, "HE3: 1 coração nunca perde para mob");
        ok(close(r.naturalChance(2), 0.10), "HE3: 2 corações = 10%");
        ok(close(r.naturalChance(3), 0.20), "HE3: 3 corações = 20%");
        ok(close(r.naturalChance(4), 0.30), "HE3: 4 corações = 30%");
        ok(close(r.naturalChance(5), 0.40), "HE3: 5 corações = 40%");
        ok(close(r.naturalChance(100), 0.60), "HE3: teto de 60% mesmo com muitos");
    }

    /**
     * HE9: "killerless" death only loses a heart if the victim was alone.
     * The default radius is 10 — pushing into lava requires being close; 11 blocks
     * no longer counts.
     */
    private static void guardDefaults() {
        Rules r = Rules.of(new YamlConfiguration());
        ok(r.guardRadius == 10, "HE9: raio de testemunha padrão = 10");
        ok(r.guardWindowSeconds == 15, "HE9: janela de dano padrão = 15s");
        ok(r.graceSeconds == 10, "HE9: proteção de respawn padrão = 10s");

        ok(!Rules.naturalAllowed(true, 100, 10), "HE9: dano recente de jogador bloqueia");
        ok(!Rules.naturalAllowed(false, 10, 10), "HE9: jogador a 10 blocos bloqueia");
        ok(!Rules.naturalAllowed(false, 0, 10), "HE9: jogador colado bloqueia");
        ok(Rules.naturalAllowed(false, 10.01, 10), "HE9: além do raio conta como natural");
        ok(Rules.naturalAllowed(false, Double.MAX_VALUE, 10), "HE9: sozinho conta como natural");
    }

    private static void capStopsAtMaxHearts() {
        Rules r = Rules.of(new YamlConfiguration());
        ok(!r.capReached(2), "HE2: 2 ainda pode receber");
        ok(r.capReached(3), "HE2: 3 está no teto");
        ok(r.capReached(4), "HE2: acima do teto continua bloqueado");

        YamlConfiguration unlimited = new YamlConfiguration();
        unlimited.set("pvp.max-hearts", 0);
        ok(!Rules.of(unlimited).capReached(30), "HE2: 0 desliga o teto");
    }

    private static void priceOnlyScalesMobKill() {
        ok(Rules.requiredCount(50, true, 1.0) == 50, "HE5: preço 1,0 não muda nada");
        ok(Rules.requiredCount(50, true, 1.2) == 60, "HE5: +20% em 50 = 60 abates");
        ok(Rules.requiredCount(3, true, 1.2) == 4, "HE5: arredonda para cima");
        ok(Rules.requiredCount(50, false, 3.0) == 50, "HE5: craft não encarece");
    }

    private static void encounterChanceShrinksWithPrice() {
        ok(Rules.encounterChance(0.001, true, 1.0) == 0.001,
                "encounter: preço 1,0 mantém a chance");
        ok(close(Rules.encounterChance(0.001, true, 2.0), 0.0005),
                "encounter: preço 2,0 divide a chance");
        ok(Rules.encounterChance(0.001, false, 2.0) == 0.001,
                "encounter: craft não divide a chance");
        ok(Rules.encounterChance(0, true, 1.0) == 0,
                "encounter: chance 0 nunca cai");
        ok(Rules.encounterChance(2.0, true, 1.0) == 1.0,
                "encounter: chance acima de 1 é travada em 1");
    }

    private static void nextPriceHasCapAndStep() {
        ok(Rules.nextPrice(1.0, 0.2, 3.0) == 1.2, "HE5: primeiro retorno +20%");
        ok(Rules.nextPrice(1.2, 0.2, 3.0) == 1.4, "HE5: segundo retorno +20%");
        ok(Rules.nextPrice(2.9, 0.2, 3.0) == 3.0, "HE5: não passa do teto");
        ok(Rules.nextPrice(3.0, 0.2, 3.0) == 3.0, "HE5: no teto fica no teto");
        ok(Rules.nextPrice(0.5, 0.2, 3.0) == 1.2, "HE5: nunca desce de 1,0");
    }

    private static boolean close(double a, double b) {
        return Math.abs(a - b) < 1e-9;
    }

    /**
     * HE2: normalization keeps the highest health bonus and, on ties, catalog
     * order. The excess is the rest of the list.
     */
    private static void normalizeKeepsTheMostValuableFirst() {
        java.util.List<String> kinds = java.util.List.of("a", "b", "c", "d");
        java.util.Map<String, Integer> hp = java.util.Map.of("a", 1, "b", 1, "c", 1, "d", 2);
        java.util.Map<String, Integer> order = java.util.Map.of("a", 3, "b", 1, "c", 2, "d", 4);
        java.util.List<String> sorted = Rules.normalizeOrder(kinds, hp::get, order::get);
        ok(sorted.equals(java.util.List.of("d", "b", "c", "a")),
                "HE2: normalização = maior HP, empate pela ordem do catálogo");
        java.util.List<String> keep = sorted.subList(0, 3);
        ok(keep.equals(java.util.List.of("d", "b", "c")), "HE2: mantém os 3 primeiros");
    }

    /**
     * HE2 (seal): the player's choice wins; the rest is filled by deterministic
     * order. A collection within the cap has no seal.
     */
    private static void activeSetKeepsThePlayersChoice() {
        java.util.List<String> owned =
                java.util.List.of("a", "b", "c", "d", "e", "f", "g", "h", "i");
        java.util.Map<String, Integer> hp = java.util.Map.of(
                "a", 1, "b", 1, "c", 1, "d", 2, "e", 1, "f", 1, "g", 3, "h", 1, "i", 1);
        java.util.Map<String, Integer> order = java.util.Map.of(
                "a", 1, "b", 2, "c", 3, "d", 4, "e", 5, "f", 6, "g", 7, "h", 8, "i", 9);

        // No choice: the 3 highest bonuses (g=3, d=2) and the first from the catalog.
        java.util.List<String> active = Rules.activeSet(owned, null, 3, hp::get, order::get);
        ok(active.size() == 3, "HE2: o teto ativo é 3");
        ok(active.get(0).equals("g") && active.get(1).equals("d") && active.get(2).equals("a"),
                "HE2: ativo padrão = maior bônus, empate pela ordem");

        // The player's choice is respected, even swapping one with a higher bonus.
        java.util.List<String> chosen = java.util.List.of("i", "h", "g");
        active = Rules.activeSet(owned, chosen, 3, hp::get, order::get);
        ok(active.equals(java.util.List.of("i", "h", "g")),
                "HE2: a escolha do jogador manda, na ordem em que veio");

        // Invalid choice (kind that left) is discarded and the rest fills in.
        active = Rules.activeSet(owned, java.util.List.of("sumiu", "i"), 3, hp::get, order::get);
        ok(active.size() == 3 && active.contains("i") && active.contains("g"),
                "HE2: kind doado sai da escolha sem furar o teto");

        // Within the cap there is no seal.
        ok(Rules.activeSet(java.util.List.of("a", "b"), chosen, 3, hp::get, order::get)
                .equals(java.util.List.of("a", "b")), "HE2: dentro do teto tudo ativo");
        ok(Rules.activeSet(owned, null, 0, hp::get, order::get).size() == owned.size(),
                "HE2: teto 0 desliga o selo");
    }

    /** HE2 (seal): the deadline is absolute — toggling active/sealed does not give 3 new days. */
    private static void sealDeadlineIsAbsolute() {
        long now = 1_000_000_000_000L;
        long deadline = Rules.sealDeadline(now, 3);
        ok(deadline == now + 3L * Rules.DAY_MS, "HE2: prazo = agora + dias");
        ok(!Rules.sealExpired(deadline, now), "HE2: antes do prazo não vence");
        ok(!Rules.sealExpired(deadline, deadline - 1), "HE2: um ms antes não vence");
        ok(Rules.sealExpired(deadline, deadline), "HE2: no instante do prazo vence");
        ok(Rules.sealExpired(deadline, deadline + 1), "HE2: depois do prazo vence");
        ok(!Rules.sealExpired(0, deadline), "HE2: sem prazo (0) nunca vence");
        ok(Rules.sealDeadline(now, 0) == 0, "HE2: 0 dias = sem prazo");
    }

    private static void ok(boolean condition, String what) {
        if (!condition) {
            throw new AssertionError(what);
        }
    }
}
