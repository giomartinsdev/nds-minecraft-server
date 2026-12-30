package dev.giomartins.minecraft.chestsimprovements;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNotNull;

import java.lang.reflect.InvocationHandler;
import java.lang.reflect.Proxy;
import org.bukkit.Location;
import org.bukkit.Material;
import org.bukkit.World;
import org.bukkit.block.Block;
import org.bukkit.entity.minecart.HopperMinecart;
import org.bukkit.inventory.BlockInventoryHolder;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.InventoryHolder;
import org.junit.jupiter.api.Test;

class ProtectionListenerTest {

    @Test
    void hopperMinecartAboveResolvesToUpFace() {
        World world = createWorld();
        Block hopper = block(world, 22, 122, 773, Material.HOPPER);
        Inventory cart = inventory(cartAt(world, 22.5, 123.0625, 773.5));

        Block source = ProtectionListener.blockOf(cart);

        assertNotNull(source);
        assertEquals(22, source.getX());
        assertEquals(123, source.getY());
        assertEquals(773, source.getZ());
        assertEquals("UP", ProtectionListener.faceFrom(hopper, source));
    }

    @Test
    void hopperMinecartBelowResolvesToDownFace() {
        World world = createWorld();
        Block hopper = block(world, 22, 122, 773, Material.HOPPER);
        Inventory cart = inventory(cartAt(world, 22.5, 121.0625, 773.5));

        Block other = ProtectionListener.blockOf(cart);

        assertNotNull(other);
        assertEquals(121, other.getY());
        assertEquals("DOWN", ProtectionListener.faceFrom(hopper, other));
    }

    @Test
    void blockInventoryStillResolvesToItsBlock() {
        World world = createWorld();
        Block hopper = block(world, 22, 122, 773, Material.HOPPER);
        BlockInventoryHolder holder = proxy(BlockInventoryHolder.class,
                (p, method, args) -> switch (method.getName()) {
                    case "getBlock" -> hopper;
                    default -> throw new UnsupportedOperationException(method.getName());
                });

        assertEquals(hopper, ProtectionListener.blockOf(inventory(holder)));
    }

    private static HopperMinecart cartAt(World world, double x, double y, double z) {
        return proxy(HopperMinecart.class, (p, method, args) -> switch (method.getName()) {
            case "getLocation" -> new Location(world, x, y, z);
            default -> throw new UnsupportedOperationException(method.getName());
        });
    }

    private static Inventory inventory(InventoryHolder holder) {
        return proxy(Inventory.class, (p, method, args) -> switch (method.getName()) {
            case "getHolder" -> holder;
            default -> throw new UnsupportedOperationException(method.getName());
        });
    }

    private static World createWorld() {
        return proxy(World.class, (p, method, args) -> switch (method.getName()) {
            case "getName" -> "world";
            case "getBlockAt" -> {
                Location loc = (Location) args[0];
                World self = (World) p;
                yield block(self, loc.getBlockX(), loc.getBlockY(), loc.getBlockZ(), Material.STONE);
            }
            default -> throw new UnsupportedOperationException(method.getName());
        });
    }

    private static Block block(World world, int x, int y, int z, Material type) {
        return proxy(Block.class, (p, method, args) -> switch (method.getName()) {
            case "getWorld" -> world;
            case "getX" -> x;
            case "getY" -> y;
            case "getZ" -> z;
            case "getType" -> type;
            default -> throw new UnsupportedOperationException(method.getName());
        });
    }

    private static <T> T proxy(Class<T> type, InvocationHandler handler) {
        return type.cast(Proxy.newProxyInstance(type.getClassLoader(), new Class<?>[] {type},
                (p, method, args) -> {
                    if (method.getDeclaringClass() == Object.class) {
                        return switch (method.getName()) {
                            case "toString" -> type.getSimpleName() + "@"
                                    + Integer.toHexString(System.identityHashCode(p));
                            case "hashCode" -> System.identityHashCode(p);
                            case "equals" -> p == (args == null || args.length == 0 ? null : args[0]);
                            default -> null;
                        };
                    }
                    return handler.invoke(p, method, args);
                }));
    }
}
