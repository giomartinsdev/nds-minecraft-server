package dev.giomartins.minecraft.ndscommon;

import org.bukkit.Material;
import org.bukkit.Tag;
import org.bukkit.entity.Bee;
import org.bukkit.entity.Chicken;
import org.bukkit.entity.Cow;
import org.bukkit.entity.Entity;
import org.bukkit.entity.Horse;
import org.bukkit.entity.Phantom;
import org.bukkit.entity.Turtle;
import org.bukkit.entity.Wolf;

/**
 * The seven server mounts and what each accepts to be tamed.
 *
 * <p>The type is derived from the ENTITY, never from the item: a bone in a player's hand
 * next to a chicken is not a taming attempt. That keeps the chance table in a single
 * place and prevents a new item from accidentally becoming a shortcut
 * to taming another animal.
 *
 * <p>The horse and the wolf are vanilla {@code Tameable}. The other five are
 * not: for them the owner lives in the entity's PDC, which is the same persistence
 * as the world save and survives a restart.
 */
public enum MountType {
    HORSE("horse", "Cavalo", "Atropelo", "supreme_apple", Material.APPLE),
    CHICKEN("chicken", "Galinha", "Asas de Pluma", "golden_seed", Material.WHEAT_SEEDS),
    COW("cow", "Vaca", "Aura Purificadora", "golden_wheat", Material.WHEAT),
    WOLF("wolf", "Lobo", "Instinto de Caça", "golden_bone", Material.BONE),
    BEE("bee", "Abelha", "Zumbido Vital", "golden_honeycomb", null),
    TURTLE("turtle", "Tartaruga", "Casco Submarino", "golden_kelp", Material.SEAGRASS),
    PHANTOM("phantom", "Phantom", "Voo Sombrio", "star_membrane", Material.PHANTOM_MEMBRANE);

    private final String id;
    private final String displayName;
    private final String ability;
    private final String goldenItemId;
    private final Material baseItem;

    MountType(String id, String displayName, String ability, String goldenItemId, Material baseItem) {
        this.id = id;
        this.displayName = displayName;
        this.ability = ability;
        this.goldenItemId = goldenItemId;
        this.baseItem = baseItem;
    }

    public String id() {
        return id;
    }

    public String displayName() {
        return displayName;
    }

    public String ability() {
        return ability;
    }

    public String goldenItemId() {
        return goldenItemId;
    }

    /** {@code true} when this type uses vanilla taming (owner on the mob itself). */
    public boolean vanillaTameable() {
        return this == HORSE || this == WOLF;
    }

    /** {@code true} when the mount flies and spends stamina. */
    public boolean flying() {
        return this == BEE || this == PHANTOM;
    }

    /** The entity type, or {@code null} when it is not one of the seven. */
    public static MountType of(Entity entity) {
        if (entity instanceof Horse) {
            return HORSE;
        }
        if (entity instanceof Chicken) {
            return CHICKEN;
        }
        if (entity instanceof Cow) {
            return COW;
        }
        if (entity instanceof Wolf) {
            return WOLF;
        }
        if (entity instanceof Bee) {
            return BEE;
        }
        if (entity instanceof Turtle) {
            return TURTLE;
        }
        if (entity instanceof Phantom) {
            return PHANTOM;
        }
        return null;
    }

    /**
     * The BASE taming item (the vanilla one, low chance).
     *
     * <p>Bee is the exception: any flower works. The tag is an ITEM so it cannot
     * accidentally accept a flower block that does not exist in hand.
     */
    public boolean acceptsBaseItem(Material material) {
        if (this == BEE) {
            return Tag.ITEMS_FLOWERS.isTagged(material);
        }
        return baseItem != null && baseItem == material;
    }

    /** The specific golden item, which is worth the high chance. */
    public boolean acceptsGoldenItem(String customId) {
        return goldenItemId.equals(customId);
    }
}
