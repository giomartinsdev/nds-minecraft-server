package dev.giomartins.minecraft.ndscommon;

/**
 * The three saddles the server knows.
 *
 * <p>Vanilla was NERFED: it remains rideable, but is the worst option (75%). Gold
 * is the "normal saddle" (100%) and the first to enable the ability. Diamond is
 * 125% better than gold (2.25×) and takes the ability to the maximum
 * level.
 */
public enum SaddleKind {
    NONE("none", null, 0),
    NORMAL("normal", null, 1),
    GOLD("gold", "gold_saddle", 2),
    DIAMOND("diamond", "diamond_saddle", 3);

    private final String id;
    private final String itemId;
    private final int tier;

    SaddleKind(String id, String itemId, int tier) {
        this.id = id;
        this.itemId = itemId;
        this.tier = tier;
    }

    public String id() {
        return id;
    }

    /** The custom item id, or {@code null} on the vanilla saddle. */
    public String itemId() {
        return itemId;
    }

    /** Strength order: NONE &lt; NORMAL &lt; GOLD &lt; DIAMOND. */
    public int tier() {
        return tier;
    }

    public boolean custom() {
        return itemId != null;
    }

    public static SaddleKind byId(String id) {
        if (id == null) {
            return NONE;
        }
        for (SaddleKind kind : values()) {
            if (kind.id.equalsIgnoreCase(id)) {
                return kind;
            }
        }
        return NONE;
    }

    public static SaddleKind byItemId(String itemId) {
        if (itemId == null) {
            return NONE;
        }
        for (SaddleKind kind : values()) {
            if (itemId.equals(kind.itemId)) {
                return kind;
            }
        }
        return NONE;
    }
}
