package dev.giomartins.minecraft.nascerdosol;

/**
 * Self-check for {@link GolemSpawnControl#allow}. No framework, no server: the
 * rule is a pure function so it can be exercised here before a villager ever
 * tries to spawn a golem.
 *
 * <pre>
 *   java -cp target/classes:target/test-classes \
 *     dev.giomartins.minecraft.nascerdosol.GolemSpawnCheck
 * </pre>
 */
public final class GolemSpawnCheck {

    public static void main(String[] args) {
        // 1.0 with no cap: vanilla. 0.0: off, not "almost off".
        check(GolemSpawnControl.allow(1.0, 0, 0, 0.999), "chance 1.0 allows");
        reject(GolemSpawnControl.allow(0.0, 0, 0, 0.0), "chance 0 cancels");

        // The cap is checked before the roll: even a lucky sample dies when the
        // area already has `limit` village golems.
        reject(GolemSpawnControl.allow(1.0, 2, 2, 0.0), "cap reached cancels");
        reject(GolemSpawnControl.allow(1.0, 2, 3, 0.0), "over cap cancels");
        check(GolemSpawnControl.allow(1.0, 2, 1, 0.0), "below cap allows");

        // A limit of 0 disables the cap (the "off" value in config.yml).
        check(GolemSpawnControl.allow(1.0, 0, 999, 0.0), "limit 0 has no cap");

        // The roll is a half-open interval: sample == chance is already a miss.
        check(GolemSpawnControl.allow(0.35, 0, 0, 0.34), "sample below chance");
        reject(GolemSpawnControl.allow(0.35, 0, 0, 0.35), "sample equal to chance");
        reject(GolemSpawnControl.allow(0.35, 0, 0, 0.99), "sample above chance");

        System.out.println("golemSpawn: todos os casos passaram");
    }

    private static void check(boolean ok, String what) {
        if (!ok) {
            throw new AssertionError(what);
        }
    }

    private static void reject(boolean ok, String what) {
        if (ok) {
            throw new AssertionError(what);
        }
    }
}
