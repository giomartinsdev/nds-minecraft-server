package dev.giomartins.minecraft.ndshearts;

import java.util.List;
import java.util.Map;
import org.bukkit.entity.Player;

/**
 * A porta pública do NDSHearts, para outros plugins.
 *
 * <p>## Por que uma classe separada, e não chamar o {@link NdsHeartsPlugin} direto
 *
 * O plugin que abre a GUI não deve conhecer o {@link Catalog}, o {@link Store}
 * ou o ciclo de vida interno do NDSHearts — só precisa de "abre a tela desse
 * jogador" e "dá um coração a esse jogador". Uma classe pequena é o contrato; o
 * resto fica privado, e uma mudança interna não quebra quem chama.
 *
 * <p>Quem chama usa reflection (dois jars, dois classloaders): o contrato são os
 * nomes {@code heartsPortrait(Player)}, {@code heartsApply(Player, String)},
 * {@code sellHeart(Player, String, String)}, {@code openCollection(Player)},
 * {@code openAdmin(Player)}, {@code giveHeart(Player, String)},
 * {@code takeHeart(Player, String)}, {@code takeAllHearts(Player)} e
 * {@code reloadFromDisk()} — este último é o que o {@code /ndsa coracoes
 * recarregar} usa para aplicar YAML sem restart.
 */
public final class HeartsApi {

    private final NdsHeartsPlugin plugin;

    HeartsApi(NdsHeartsPlugin plugin) {
        this.plugin = plugin;
    }

    /**
     * O retrato que as telas do menu desenham: catálogo, posse e elenco online.
     *
     * <p>Devolve {@code Map}/{@code List} de valores simples de propósito: o
     * outro jar lê isto por reflection, e um tipo deste jar não atravessa a
     * fronteira dos classloaders.
     */
    public Map<String, Object> heartsPortrait(Player viewer) {
        return plugin.heartsPortrait(viewer);
    }

    /**
     * Aplica uma linha {@code hearts ...} vinda de um clique do menu.
     *
     * @return as mensagens para o jogador
     */
    public List<String> heartsApply(Player actor, String args) {
        return plugin.heartsApply(actor, args);
    }

    /**
     * Vende a POSSE de um coração: o comprador vira dono e o vendedor perde.
     *
     * <p>É a única operação do mercado que precisa de resposta BOOLEANA: a API
     * já cobrou o comprador, e uma falha aqui tem de virar estorno do
     * {@code sale_id}. Por isso não é verbo de texto.
     *
     * @return {@code false} quando a posse não estava mais com o vendedor, o
     *         coração já gastou as trocas ou o comprador está no teto
     */
    public boolean sellHeart(Player buyer, String kind, String sellerUUID) {
        return plugin.sellHeart(buyer, kind, sellerUUID);
    }

    /** Abre a coleção (tela de leitura) do jogador. */
    public void openCollection(Player player) {
        new CollectionGui(plugin).open(player);
    }

    /**
     * Abre a aba “Corações” do admin: escolher um jogador online e dar/tirar.
     *
     * <p>A trava de permissão é do NascerDoSol (só o {@code /ndsa} chama isto);
     * este jar não conhece as permissões do outro plugin.
     */
    public void openAdmin(Player player) {
        new AdminHeartsGui(plugin).open(player);
    }

    /**
     * Entrega a POSSE de um coração ao jogador, tomando-a de quem tinha.
     *
     * <p>É o verbo de admin (`/ndsa coracoes dar`). Não existe item: a posse é
     * registrada e o bônus é aplicado na hora.
     *
     * @return {@code false} se o kind não existe no catálogo
     */
    public boolean giveHeart(Player player, String kind) {
        Heart h = plugin.catalog.get(kind);
        if (h == null) {
            return false;
        }
        plugin.assignHeart(player, h);
        return true;
    }

    /**
     * Tira UM coração do jogador, se ele for o dono.
     *
     * @return {@code false} se o kind não existe ou não é do jogador
     */
    public boolean takeHeart(Player player, String kind) {
        Heart h = plugin.catalog.get(kind);
        if (h == null) {
            return false;
        }
        return plugin.revokeHeart(player, h);
    }

    /**
     * Tira TODOS os corações do jogador.
     *
     * @return quantos foram removidos
     */
    public int takeAllHearts(Player player) {
        return plugin.revokeAllHearts(player);
    }

    /**
     * Relê o {@code config.yml} deste jar sem reiniciar o servidor.
     *
     * <p>É o caminho de "ajustar número/texto de coração" do dono: a mecânica
     * continua no jar, mas catálogo, vida, passivos, preços e receitas passam a
     * valer na hora. Chamado por reflection pelo NascerDoSol
     * ({@code /ndsa coracoes recarregar}) — o NDSHearts não tem comando próprio.
     *
     * <p>Não normaliza posse nem reagenda varreduras: ver
     * {@link NdsHeartsPlugin#reloadFromDisk()}.
     */
    public void reloadFromDisk() {
        plugin.reloadFromDisk();
    }
}
