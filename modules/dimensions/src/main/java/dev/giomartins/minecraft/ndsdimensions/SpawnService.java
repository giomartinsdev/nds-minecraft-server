package dev.giomartins.minecraft.ndsdimensions;

import java.util.Random;
import java.util.concurrent.ThreadLocalRandom;
import java.util.function.IntPredicate;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.Sound;
import org.bukkit.World;
import org.bukkit.block.Block;
import org.bukkit.entity.Player;
import org.bukkit.util.Vector;

/** Safe entry points for Nether/The End and the return point in the main world. */
final class SpawnService {

    /** Radius of the uniform random search area for Nether tickets. */
    static final double RANDOM_NETHER_RADIUS = 5000.0;

    private final NdsDimensionsPlugin plugin;

    SpawnService(NdsDimensionsPlugin plugin) {
        this.plugin = plugin;
    }

    Location mainSpawn() {
        DimensionSettings.Spawn spawn = plugin.settings().spawn(DimensionSettings.MAIN);
        World world = findWorld(spawn.world(), World.Environment.NORMAL);
        if (world == null) {
            if (Bukkit.getWorlds().isEmpty()) {
                return null;
            }
            world = Bukkit.getWorlds().get(0);
        }
        if (spawn.configured() && Bukkit.getWorld(spawn.world()) != null) {
            return new Location(world, spawn.x(), spawn.y(), spawn.z(), spawn.yaw(), spawn.pitch());
        }
        return world.getSpawnLocation();
    }

    boolean teleportMain(Player player) {
        Location target = mainSpawn();
        if (target == null) {
            plugin.getLogger().warning("dimensions: no main world available to teleport "
                    + player.getName());
            return false;
        }
        player.teleport(target);
        player.setFallDistance(0f);
        player.setVelocity(new Vector(0, 0, 0));
        player.playSound(target, Sound.ENTITY_ENDERMAN_TELEPORT, 0.6f, 1.2f);
        return true;
    }

    /**
     * Picks a randomized safe spot around the configured entry point, with air
     * at feet and head, solid non-hazard ground below, and no lava/void.
     */
    Location randomEntry(String dimension) {
        DimensionSettings.Spawn spawn = plugin.settings().spawn(dimension);
        World.Environment environment = DimensionSettings.NETHER.equals(dimension)
                ? World.Environment.NETHER : World.Environment.THE_END;
        // A configured world name wins only when it actually exists; a typo in
        // config.yml must fall back to the environment world's spawn instead of
        // reusing the missing world's coordinates somewhere else.
        World named = spawn.configured() ? Bukkit.getWorld(spawn.world().trim()) : null;
        World world = named != null ? named : findWorld(null, environment);
        if (world == null) {
            plugin.getLogger().warning("dimensions: no world for " + dimension
                    + " entry (configured '" + spawn.world() + "')");
            return null;
        }

        double centerX;
        double centerY;
        double centerZ;
        if (named != null) {
            centerX = spawn.x();
            centerY = spawn.y();
            centerZ = spawn.z();
        } else {
            Location fallback = world.getSpawnLocation();
            centerX = fallback.getX();
            centerY = fallback.getY();
            centerZ = fallback.getZ();
        }
        int centerYBlock = (int) Math.floor(centerY);
        world.getChunkAt(new Location(world, centerX, centerY, centerZ)).load();

        boolean fullRandom = DimensionSettings.NETHER.equals(dimension);
        int attempts = fullRandom ? 32 : 96;
        ThreadLocalRandom random = ThreadLocalRandom.current();
        for (int attempt = 0; attempt < attempts; attempt++) {
            int x;
            int z;
            if (fullRandom) {
                // Nether tickets land in a fresh random area of the dimension,
                // never around the configured spawn point, so two purchases do
                // not drop the player in the same place.
                double[] point = randomPointInCircle(random, centerX, centerZ,
                        RANDOM_NETHER_RADIUS);
                x = (int) Math.floor(point[0]);
                z = (int) Math.floor(point[1]);
            } else {
                double angle = random.nextDouble(Math.PI * 2.0);
                double radius = 2.0 + random.nextDouble(6.0);
                x = (int) Math.floor(centerX + Math.cos(angle) * radius);
                z = (int) Math.floor(centerZ + Math.sin(angle) * radius);
            }
            world.getChunkAt(new Location(world, x, centerY, z)).load();
            int y = findSafeY(world, x, centerYBlock, z);
            if (y >= 0) {
                return new Location(world, x + 0.5, y, z + 0.5,
                        random.nextFloat() * 360f, 0f);
            }
        }

        int x = (int) Math.floor(centerX);
        int z = (int) Math.floor(centerZ);
        int y = findSafeY(world, x, centerYBlock, z);
        if (y >= 0) {
            return new Location(world, x + 0.5, y, z + 0.5, spawn.yaw(), spawn.pitch());
        }
        plugin.getLogger().warning("dimensions: no safe entry found for " + dimension
                + " in world '" + world.getName() + "' around "
                + centerX + ", " + centerY + ", " + centerZ);
        return null;
    }

    private int findSafeY(World world, int x, int centerY, int z) {
        int minY = world.getMinHeight() + 2;
        int maxY = maxSafeY(world.getEnvironment(), world.getMinHeight(), world.getMaxHeight());
        return findSafeY(centerY, minY, maxY, y -> {
            Block feet = world.getBlockAt(x, y, z);
            Block head = world.getBlockAt(x, y + 1, z);
            if (!passable(feet.getType()) || !passable(head.getType())) {
                return false;
            }
            Block ground = world.getBlockAt(x, y - 1, z);
            return safeGround(ground.getType());
        });
    }

    /**
     * Walks the column outward from the configured entry height and returns the
     * closest standing spot. The configured Y is only a hint: terrain can be
     * far above it (Nether surfaces often sit around Y 90-120), so a narrow
     * window around it wrongly reported the dimension as unavailable.
     */
    static int findSafeY(int centerY, int minY, int maxY, IntPredicate safeAt) {
        if (minY > maxY) {
            return -1;
        }
        int center = Math.max(minY, Math.min(maxY, centerY));
        int maxDelta = Math.max(center - minY, maxY - center);
        for (int delta = 0; delta <= maxDelta; delta++) {
            int up = center + delta;
            if (up <= maxY && safeAt.test(up)) {
                return up;
            }
            int down = center - delta;
            if (delta > 0 && down >= minY && safeAt.test(down)) {
                return down;
            }
        }
        return -1;
    }

    /** Uniform random point in a circle, area-weighted so the center is not favored. */
    static double[] randomPointInCircle(Random random, double centerX, double centerZ,
                                        double radius) {
        double angle = random.nextDouble() * Math.PI * 2.0;
        double distance = Math.sqrt(random.nextDouble()) * radius;
        return new double[] {
                centerX + Math.cos(angle) * distance,
                centerZ + Math.sin(angle) * distance
        };
    }

    /**
     * Highest Y that may hold a player's feet. The Nether roof starts near
     * Y 127, so entries must stay below it instead of landing on the roof.
     */
    static int maxSafeY(World.Environment environment, int minHeight, int maxHeight) {
        int maxY = maxHeight - 3;
        if (environment == World.Environment.NETHER) {
            maxY = Math.min(maxY, 125);
        }
        return Math.max(maxY, minHeight + 2);
    }

    private static boolean passable(Material material) {
        return material == Material.AIR
                || material == Material.CAVE_AIR
                || material == Material.VOID_AIR;
    }

    private static boolean safeGround(Material material) {
        if (!material.isSolid() || material.isAir()) {
            return false;
        }
        return material != Material.LAVA
                && material != Material.WATER
                && material != Material.FIRE
                && material != Material.SOUL_FIRE
                && material != Material.CAMPFIRE
                && material != Material.SOUL_CAMPFIRE
                && material != Material.MAGMA_BLOCK
                && material != Material.CACTUS
                && material != Material.POWDER_SNOW;
    }

    private static World findWorld(String name, World.Environment environment) {
        if (name != null && !name.isBlank()) {
            World named = Bukkit.getWorld(name.trim());
            if (named != null) {
                return named;
            }
        }
        for (World world : Bukkit.getWorlds()) {
            if (world.getEnvironment() == environment) {
                return world;
            }
        }
        if (environment == World.Environment.NORMAL) {
            return Bukkit.getWorlds().isEmpty() ? null : Bukkit.getWorlds().get(0);
        }
        return null;
    }
}
