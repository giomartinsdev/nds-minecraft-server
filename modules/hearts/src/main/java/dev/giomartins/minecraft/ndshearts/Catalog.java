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
 * O catálogo, na ordem do {@code config.yml}.
 *
 * <p>Ordem importa: é a ordem dos slots da GUI e a ordem em que o jogador vê os
 * corações. {@code LinkedHashMap}, nunca {@code HashMap}.
 *
 * <p>Não há mais item: o catálogo não gera {@code ItemStack} de coração. Ele só
 * descreve POSSE e efeitos; quem materializa uma posse é o {@link Store}.
 */
final class Catalog {

    static final MiniMessage MM = MiniMessage.miniMessage();

    private final Plugin plugin;

    private Map<String, Heart> hearts = Map.of();
    /** União dos passivos do catálogo — o que o plugin pode ter aplicado. */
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

    /** Os kinds na ordem do YAML (a ordem que a GUI e o cast usam). */
    List<String> kinds() {
        return List.copyOf(hearts.keySet());
    }

    Heart get(String kind) {
        return kind == null ? null : hearts.get(kind.toLowerCase(Locale.ROOT));
    }

    /** Os passivos que este plugin aplica — usado para limpar antes de reaplicar. */
    Set<PotionEffectType> passiveTypes() {
        return passiveTypes;
    }

    /** Corações conquistados matando {@code type} por contador (schema antigo). */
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

    /** Corações que podem cair ao matar {@code type} (modelo encounter). */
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

    /** Corações conquistados usando {@code material}. */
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
