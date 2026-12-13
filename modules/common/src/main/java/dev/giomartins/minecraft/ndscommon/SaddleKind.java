package dev.giomartins.minecraft.ndscommon;

/**
 * As três selas que o servidor conhece.
 *
 * <p>A vanilla foi NERFADA: continua montável, mas é a pior opção (75%). A de
 * ouro é a "sela normal" (100%) e a primeira que liga a habilidade. A de
 * diamante é 125% melhor que a de ouro (2,25×) e leva a habilidade ao nível
 * máximo.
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

    /** O id do item customizado, ou {@code null} na sela vanilla. */
    public String itemId() {
        return itemId;
    }

    /** Ordem de força: NONE &lt; NORMAL &lt; GOLD &lt; DIAMOND. */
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
