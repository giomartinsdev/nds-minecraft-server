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
 * As sete montarias do servidor e o que cada uma aceita para ser domada.
 *
 * <p>O tipo é derivado da ENTIDADE, nunca do item: um osso na mão de um jogador
 * perto de uma galinha não é uma tentativa de doma. Isso mantém a tabela de
 * chances num lugar só e evita que um item novo vire, sem querer, um atalho
 * para domar outro bicho.
 *
 * <p>O cavalo e o lobo são {@code Tameable} do vanilla. Os outros cinco não
 * são: para eles o dono vive no PDC da entidade, que é a mesma persistência do
 * save do mundo e sobrevive a restart.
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

    /** {@code true} quando este tipo usa a doma vanilla (dono no próprio mob). */
    public boolean vanillaTameable() {
        return this == HORSE || this == WOLF;
    }

    /** {@code true} quando a montaria voa e gasta fôlego. */
    public boolean flying() {
        return this == BEE || this == PHANTOM;
    }

    /** O tipo da entidade, ou {@code null} quando não é uma das sete. */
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
     * O item BASE de doma (o vanilla, chance baixa).
     *
     * <p>Abelha é a exceção: qualquer flor serve. O tag é de ITEM para não
     * aceitar, por engano, um bloco de flor que não existe na mão.
     */
    public boolean acceptsBaseItem(Material material) {
        if (this == BEE) {
            return Tag.ITEMS_FLOWERS.isTagged(material);
        }
        return baseItem != null && baseItem == material;
    }

    /** O item dourado específico, que vale a chance alta. */
    public boolean acceptsGoldenItem(String customId) {
        return goldenItemId.equals(customId);
    }
}
