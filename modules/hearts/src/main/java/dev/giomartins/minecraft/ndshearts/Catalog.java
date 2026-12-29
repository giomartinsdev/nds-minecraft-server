package dev.giomartins.minecraft.ndshearts;

import java.util.ArrayList;
import java.util.Collection;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import net.kyori.adventure.text.minimessage.MiniMessage;
import org.bukkit.Material;
import org.bukkit.configuration.ConfigurationSection;
import org.bukkit.entity.EntityType;
import org.bukkit.plugin.Plugin;
import org.bukkit.potion.PotionEffectType;

/**
 * The catalog, in {@code config.yml} order.
 *
 * <p>Order matters: it is the GUI slot order and the order in which the player sees
 * hearts. {@code LinkedHashMap}, never {@code HashMap}.
 *
 * <p>There is no item anymore: the catalog does not generate a heart {@code ItemStack}. It only
 * describes OWNERSHIP and effects; whoever materializes ownership is {@link Store}.
 */
final class Catalog {

    static final MiniMessage MM = MiniMessage.miniMessage();

    private final Plugin plugin;

    private Map<String, Heart> hearts = Map.of();
    /** Union of the catalog's passives — what the plugin may have applied. */
    private Set<PotionEffectType> passiveTypes = Set.of();

    Catalog(Plugin plugin) {
        this.plugin = plugin;
    }

    void load() {
        Map<String, Heart> next = new LinkedHashMap<>();
        ConfigurationSection root = plugin.getConfig().getConfigurationSection("hearts");
        if (root != null) {
            for (String kind : root.getKeys(false)) {
                ConfigurationSection s = root.getConfigurationSection(kind);
                if (s == null) {
                    continue;
                }
                Heart h = Heart.parse(kind, s);
                next.put(h.kind(), h);
            }
        }
        this.hearts = next;

        Set<PotionEffectType> passives = new LinkedHashSet<>();
        for (Heart h : next.values()) {
            passives.addAll(h.potions());
        }
        this.passiveTypes = Set.copyOf(passives);
    }

    Collection<Heart> all() {
        return hearts.values();
    }

    /** The kinds in YAML order (the order the GUI and the cast use). */
    List<String> kinds() {
        return List.copyOf(hearts.keySet());
    }

    Heart get(String kind) {
        return kind == null ? null : hearts.get(kind.toLowerCase(Locale.ROOT));
    }

    /** The passives this plugin applies — used to clean up before reapplying. */
    Set<PotionEffectType> passiveTypes() {
        return passiveTypes;
    }

    /** Hearts earned by killing {@code type} by counter (old schema). */
    List<Heart> mobAcquisitions(EntityType type) {
        List<Heart> out = new ArrayList<>();
        for (Heart h : hearts.values()) {
            if (h.acquire().type().equals(Heart.Acquire.MOB_KILL)
                    && h.acquire().entity().equalsIgnoreCase(type.name())) {
                out.add(h);
            }
        }
        return out;
    }

    /** Hearts that can drop when killing {@code type} (encounter model). */
    List<Heart> encounterAcquisitions(EntityType type) {
        List<Heart> out = new ArrayList<>();
        for (Heart h : hearts.values()) {
            if (h.acquire().encounter()
                    && h.acquire().entity().equalsIgnoreCase(type.name())) {
                out.add(h);
            }
        }
        return out;
    }

    /** Hearts earned by using {@code material}. */
    List<Heart> itemAcquisitions(Material material) {
        List<Heart> out = new ArrayList<>();
        for (Heart h : hearts.values()) {
            if (h.acquire().type().equals(Heart.Acquire.USE_ITEM)
                    && h.acquire().item() == material) {
                out.add(h);
            }
        }
        return out;
    }
}
