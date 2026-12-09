package dev.giomartins.minecraft.ndshearts;

import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import net.kyori.adventure.text.Component;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.plugin.Plugin;

/**
 * O ITEM do coração craftável — a ponte entre a bancada e a posse.
 *
 * <p>## Por que existe um item, se "coração não é item"
 *
 * A regra continua: o efeito é POSSE. O item é só o que sai da bancada. Sem ele
 * não há craft: uma receita precisa de um resultado, e o jogador tem que carregar
 * esse resultado até o clique que o consome.
 *
 * <p>O que sai da bancada é um {@code NETHER_STAR} renomeado, com a chave
 * {@link #KEY} gravada no PDC. A aparência vem do ícone do catálogo, o texto do
 * nome/lore do YAML. Nada disso é o coração — é um vale.
 *
 * <p>## Por que PDC e não comparar material
 *
 * Porque {@code NETHER_STAR} é um item do vanilla: qualquer estrela do Wither
 * viraria um coração de graça. O PDC carrega o {@code kind}, então o
 * {@link UseListener} sabe exatamente qual coração aquele item vale, e um
 * {@code NETHER_STAR} comum não casa nada.
 */
final class HeartItems {

    /** Chave no PDC de todo item de coração: valor = {@code kind}. */
    static final String KEY = "heart";

    private final Plugin plugin;
    private final NamespacedKey key;

    HeartItems(Plugin plugin) {
        this.plugin = plugin;
        this.key = new NamespacedKey(plugin, KEY);
    }

    NamespacedKey key() {
        return key;
    }

    /** O item que a bancada produz para {@code h}. */
    ItemStack make(Heart h) {
        ItemStack item = new ItemStack(Material.NETHER_STAR);
        ItemMeta meta = item.getItemMeta();

        meta.displayName(Catalog.MM.deserialize("<!italic>" + h.name()));
        List<Component> lore = new ArrayList<>();
        lore.add(Catalog.MM.deserialize("<dark_gray>Use com o botão direito para absorver."));
        for (String line : h.lore()) {
            lore.add(Catalog.MM.deserialize(line));
        }
        lore.add(Catalog.MM.deserialize("<dark_gray>Coração craftável."));
        meta.lore(lore);

        // Aparência de coração: o glint é só visual. `setEnchantmentGlintOverride`
        // existe no 26.3 e não inventa um encantamento de verdade no item.
        meta.setEnchantmentGlintOverride(Boolean.TRUE);
        meta.getPersistentDataContainer().set(key, PersistentDataType.STRING, h.kind());

        item.setItemMeta(meta);
        return item;
    }

    /**
     * O {@code kind} gravado neste item, ou {@code null} se não é um coração.
     *
     * <p>Tolerante a {@code null}: chamado em todo clique, inclusive com a mão
     * vazia.
     */
    String kindOf(ItemStack stack) {
        if (stack == null || stack.getType() != Material.NETHER_STAR || !stack.hasItemMeta()) {
            return null;
        }
        ItemMeta meta = stack.getItemMeta();
        if (meta == null) {
            return null;
        }
        String kind = meta.getPersistentDataContainer().get(key, PersistentDataType.STRING);
        return kind == null ? null : kind.toLowerCase(Locale.ROOT);
    }
}
