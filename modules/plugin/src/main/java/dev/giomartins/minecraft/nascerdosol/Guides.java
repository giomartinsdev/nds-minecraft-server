package dev.giomartins.minecraft.nascerdosol;

import java.util.List;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;
import org.bukkit.Material;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.BookMeta;

/**
 * The "how it works" books the menu can open.
 *
 * <p>The pages live HERE and not in the API because a written book is a
 * client-side item: the API would have to ship pages as JSON and the plugin
 * would rebuild an {@link ItemStack} from it — the same reason the API never
 * parses an item payload. The API only names the guide ({@code Result.guide})
 * and the plugin, which is the only side that can build a real book, opens it.
 *
 * <p>A book is written for the PLAYER, so the text is Portuguese and addresses
 * the reader directly. Two rules make it readable in the book window: every page
 * is short, and no page needs the previous one to make sense. There are no
 * colour codes — the page already has its own dark text on parchment, and a
 * colour would only make it harder to read on the Bedrock client.
 */
final class Guides {

    /** The chest and how it cannot lose an item. */
    static final String STORAGE = "storage";
    /** The selling bench: item first, price second, then the shop. */
    static final String SHELF = "shop_shelf";

    private static final String AUTHOR = "Nascer do Sol";

    private Guides() {}

    /**
     * Builds the book for one guide name.
     *
     * <p>An unknown name answers a book with one honest page instead of
     * throwing: a newer API naming a guide this build does not have yet must not
     * break the click, and an empty book would look like a broken menu.
     */
    static ItemStack book(String guide) {
        ItemStack book = new ItemStack(Material.WRITTEN_BOOK);
        BookMeta meta = (BookMeta) book.getItemMeta();
        if (meta == null) {
            return book;
        }
        // The Adventure setters, not the String ones: Paper deprecates the
        // legacy pair, and the book is the one place the text is ours and not
        // the database's.
        meta.title(Component.text(title(guide)));
        meta.author(Component.text(AUTHOR));
        meta.pages(pages(guide).stream().map(Guides::page).toList());
        book.setItemMeta(meta);
        return book;
    }

    /**
     * One page as a Component.
     *
     * <p>The SECTION serializer, not the ampersand one: these strings are written
     * with `§l` and any literal `&` a future editor types must stay an `&`
     * instead of silently becoming a colour code.
     */
    private static Component page(String legacy) {
        return LegacyComponentSerializer.legacySection().deserialize(legacy);
    }

    private static String title(String guide) {
        return switch (guide) {
            case STORAGE -> "Baú virtual";
            case SHELF -> "Prateleira de venda";
            default -> "Como funciona";
        };
    }

    private static List<String> pages(String guide) {
        return switch (guide) {
            case STORAGE -> storagePages();
            case SHELF -> shelfPages();
            default -> List.of("Este guia ainda não existe.");
        };
    }

    /**
     * The chest guide.
     *
     * <p>The "can I lose something?" page comes early on purpose: a player opens
     * a tutorial because they are afraid of losing an item, not because they
     * want a manual.
     */
    private static List<String> storagePages() {
        return List.of(
                """
                §lBaú virtual

                Seu baú pessoal, aberto de qualquer lugar do mapa.

                São 36 slots só seus. Ninguém mais vê nem mexe.""",
                """
                §lGuardar

                Segure o item na mão e clique em "Guardar item da mão".

                Uma pilha por clique. O item sai da mão e aparece aqui.""",
                """
                §lPegar de volta

                Clique no item para levar para a mão.

                Se a mochila estiver cheia, o item volta para o baú sozinho. Nada se perde.""",
                """
                §lPosso perder algo?

                Não.

                O baú move um item por vez, e nada é apagado: o servidor guarda tudo e devolve se a entrega falhar.""",
                """
                §lDica

                O baú não é a loja.

                Para vender, abra a Loja e use a prateleira de venda.""");
    }

    /** The bench guide: the three clicks, in the order the player does them. */
    private static List<String> shelfPages() {
        return List.of(
                """
                §lPrateleira de venda

                O lugar onde o item espera pelo preço.

                Nada aqui aparece para os outros até você anunciar.""",
                """
                §lPasso 1

                Segure o item na mão e clique em "Adicionar item da mão".

                Ele sai da mochila e fica guardado aqui.""",
                """
                §lPasso 2

                Clique no item e digite o preço no teclado.

                O modo começa em "por unidade". A tecla "Modo de preço" troca para "estoque inteiro": aí o valor é o do lote todo e o comprador leva tudo de uma vez, sem digitar quantidade.""",
                """
                §lPasso 3

                Com o preço definido, clique no item de novo.

                Ele vira um anúncio na loja e fica visível para todos.""",
                """
                §lSe mudar de ideia

                No teclado do preço, use "Tirar da prateleira".

                O item volta para a mochila. Se ela estiver cheia, ele continua aqui.""");
    }
}
