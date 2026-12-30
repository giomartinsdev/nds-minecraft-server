package dev.giomartins.minecraft.nascerdosol;

import org.bukkit.NamespacedKey;

/**
 * Stable identifiers that predate the module split.
 *
 * <p>PDC keys and entities created by the old {@code NascerDoSol} plugin live in
 * the {@code nascerdosol} namespace. Keeping the namespace explicit means a
 * module rename never loses an existing NPC or notice board.
 */
public final class NdsKeys {

    /** Namespace used by every PDC tag and item model since the first release. */
    public static final String NAMESPACE = "nascerdosol";

    public static final String PORTAL_PLAYER = "nds";
    public static final String PORTAL_ADMIN = "ndsa";
    public static final String PORTAL_SHOP = "nds_shop";

    private NdsKeys() { }

    public static NamespacedKey of(String key) {
        return new NamespacedKey(NAMESPACE, key);
    }
}
