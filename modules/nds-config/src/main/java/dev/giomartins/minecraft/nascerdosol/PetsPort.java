package dev.giomartins.minecraft.nascerdosol;

import java.util.List;
import java.util.Map;
import org.bukkit.Location;
import org.bukkit.entity.Player;

/** FreeMinecraftModels pet capability exposed by {@code nds-pets}. */
public interface PetsPort {

    Map<String, Object> payload(Player viewer, String screen, boolean withRoster);

    List<String> apply(Player actor, String args);

    String givePet(Player player, String speciesId);

    List<String> ownedSummary(Player target);

    List<String> adminRelease(Player target, String petId);

    boolean available();

    boolean ensureExample(String speciesId, Location location);

    int ownedCount(Player player);

    static PetsPort none() {
        return new PetsPort() {
            @Override
            public Map<String, Object> payload(Player viewer, String screen, boolean withRoster) {
                return null;
            }

            @Override
            public List<String> apply(Player actor, String args) {
                return List.of("&cO módulo de pets não está disponível neste servidor.");
            }

            @Override
            public String givePet(Player player, String speciesId) {
                return null;
            }

            @Override
            public List<String> ownedSummary(Player target) {
                return List.of("&cO módulo de pets não está disponível neste servidor.");
            }

            @Override
            public List<String> adminRelease(Player target, String petId) {
                return List.of("&cO módulo de pets não está disponível neste servidor.");
            }

            @Override
            public boolean available() {
                return false;
            }

            @Override
            public boolean ensureExample(String speciesId, Location location) {
                return false;
            }

            @Override
            public int ownedCount(Player player) {
                return 0;
            }
        };
    }
}
