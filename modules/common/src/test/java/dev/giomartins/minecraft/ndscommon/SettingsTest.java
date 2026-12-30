package dev.giomartins.minecraft.ndscommon;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.util.Map;
import org.junit.jupiter.api.Test;

/**
 * The table is the contract with the API: the defaults here and those in
 * {@code settings.go} must be the same number, and the database read cannot
 * escape the range.
 *
 * <p>Without a server: {@code Settings} does not touch Bukkit, so the test runs in
 * {@code mvn package} (and therefore in the image build).
 */
class SettingsTest {

    @Test
    void chancesSaoAsDaTabelaDoDono() {
        Settings settings = Settings.defaults();
        assertEquals(2.0, settings.chance(MountType.HORSE, false));
        assertEquals(7.0, settings.chance(MountType.HORSE, true));
        assertEquals(1.0, settings.chance(MountType.CHICKEN, false));
        assertEquals(6.0, settings.chance(MountType.CHICKEN, true));
        assertEquals(1.5, settings.chance(MountType.COW, false));
        assertEquals(6.5, settings.chance(MountType.COW, true));
        assertEquals(1.5, settings.chance(MountType.WOLF, false));
        assertEquals(6.5, settings.chance(MountType.WOLF, true));
        assertEquals(1.0, settings.chance(MountType.BEE, false));
        assertEquals(6.0, settings.chance(MountType.BEE, true));
        assertEquals(1.5, settings.chance(MountType.TURTLE, false));
        assertEquals(6.5, settings.chance(MountType.TURTLE, true));
        assertEquals(0.8, settings.chance(MountType.PHANTOM, false));
        assertEquals(5.8, settings.chance(MountType.PHANTOM, true));
    }

    @Test
    void escadaDasSelas() {
        Settings settings = Settings.defaults();
        Settings.SaddleSpec normal = settings.saddle(SaddleKind.NORMAL);
        assertEquals(0.75, normal.speed());
        assertEquals(0.75, normal.jump());
        assertFalse(normal.hasAbility());

        Settings.SaddleSpec gold = settings.saddle(SaddleKind.GOLD);
        assertEquals(1.0, gold.speed());
        assertEquals(1, gold.abilityLevel());
        assertTrue(gold.hasAbility());

        Settings.SaddleSpec diamond = settings.saddle(SaddleKind.DIAMOND);
        assertEquals(2.25, diamond.speed());
        assertEquals(2, diamond.abilityLevel());
        assertEquals(2.25, diamond.jump());
    }

    @Test
    void overrideComEPrefixoFuncionamIgual() {
        Settings plain = Settings.fromOverrides(Map.of("taming.horse.golden", "9.5"));
        Settings prefixed = Settings.fromOverrides(Map.of("ndscommon.taming.horse.golden", "9.5"));
        assertEquals(9.5, plain.chance(MountType.HORSE, true));
        assertEquals(9.5, prefixed.chance(MountType.HORSE, true));
    }

    @Test
    void virgulaDecimalEhAceita() {
        Settings settings = Settings.fromOverrides(Map.of("taming.cow.base", "3,5"));
        assertEquals(3.5, settings.chance(MountType.COW, false));
    }

    @Test
    void valorForaDaFaixaEhLimitadoNaoAceito() {
        // Taming is %, so 9999 becomes 100 — never an accidental "instant tame".
        Settings high = Settings.fromOverrides(Map.of("taming.horse.base", "9999"));
        assertEquals(100.0, high.chance(MountType.HORSE, false));
        Settings low = Settings.fromOverrides(Map.of("taming.horse.base", "-5"));
        assertEquals(0.0, low.chance(MountType.HORSE, false));
    }

    @Test
    void lixoNaoQuebraAConta() {
        Settings settings = Settings.fromOverrides(Map.of(
                "taming.horse.golden", "abc",
                "saddle.diamond.speed", "NaN",
                "chave.que.nao.existe", "42"));
        assertEquals(7.0, settings.chance(MountType.HORSE, true));
        assertEquals(2.25, settings.saddle(SaddleKind.DIAMOND).speed());
    }

    @Test
    void cooldownCLampaNoIntervaloDoPainel() {
        assertEquals(900, Settings.defaults().cooldownMs());
        assertEquals(0, Settings.fromOverrides(Map.of("taming.cooldown-ms", "-200")).cooldownMs());
        assertEquals(60000, Settings.fromOverrides(Map.of("taming.cooldown-ms", "999999")).cooldownMs());
    }
}
