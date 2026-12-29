package dev.giomartins.minecraft.nascerdosol;

import java.util.List;
import java.util.Map;

/**
 * Self-check for {@link PluginSettings#withDomainOverrides(Map)} without a
 * running server: the panel's explicit overrides must win while absent rows
 * keep the local {@code config.yml} fallback.
 */
public final class DomainSettingsCheck {

    public static void main(String[] args) {
        PluginSettings local = local();
        PluginSettings overridden = local.withDomainOverrides(Map.of(
                "shop.enabled", "true",
                "balance.iron_golem_spawn_chance", "0.25",
                "balance.iron_golem_limit", "2",
                "balance.iron_golem_radius", "32",
                "anti_kick.minutes", "0",
                "craude.enabled", "true",
                "craude.cost", "0",
                "craude.cooldown_seconds", "30"));

        check(overridden.shopEnabled(), "shop.enabled override wins");
        check(close(overridden.ironGolemSpawnChance(), 0.25),
                "iron golem spawn chance override wins");
        check(overridden.ironGolemLimit() == 2, "iron golem limit override wins");
        check(overridden.ironGolemRadius() == 32, "iron golem radius override wins");
        check(overridden.antiKickMinutes() == 0, "anti-kick override wins");
        check(overridden.craudeEnabled(), "craude enabled override wins");
        check(overridden.craudeCost() == 0, "craude cost 0 (free) override wins");
        check(overridden.craudeCooldownSeconds() == 30, "craude cooldown override wins");
        check(overridden.sidebarEnabled() == local.sidebarEnabled()
                && overridden.timeoutSeconds() == local.timeoutSeconds()
                && overridden.rootScreen().equals(local.rootScreen())
                && overridden.petExamples().equals(local.petExamples()),
                "unrelated settings stay untouched");

        PluginSettings partial = local.withDomainOverrides(Map.of("shop.enabled", "true"));
        check(partial.shopEnabled(), "explicit key wins");
        check(partial.antiKickMinutes() == 7, "absent key keeps local fallback");
        check(partial.craudeCost() == 4, "absent craude cost keeps local fallback");

        PluginSettings invalid = local.withDomainOverrides(Map.of(
                "anti_kick.minutes", "not-a-number",
                "balance.iron_golem_spawn_chance", "9"));
        check(invalid.antiKickMinutes() == 7, "invalid number keeps local fallback");
        check(close(invalid.ironGolemSpawnChance(), 1.0), "out-of-range chance is clamped");

        System.out.println("DomainSettingsCheck OK");
    }

    private static PluginSettings local() {
        return new PluginSettings(
                "http://127.0.0.1:8099", "chave-de-teste", 5,
                "nds", "&cindisponível", "&csem permissão",
                false, "&eloja fechada", true, "&6saldo", 15,
                1.0, 0, 16,
                7, false,
                4, 12,
                npc("contracts"), npc("guilds"), npc("professions"), npc("pets"),
                List.of(),
                false, "world", -13.0, 67.0, 319.0, 0f, 0f);
    }

    private static NpcConfig npc(String id) {
        return new NpcConfig(id, id + "_npc_v1", id, false, "world",
                0.0, 64.0, 0.0, 0f, 0f, id);
    }

    private static boolean close(double a, double b) {
        return Math.abs(a - b) < 1e-9;
    }

    private static void check(boolean condition, String what) {
        if (!condition) {
            throw new AssertionError(what);
        }
    }
}
