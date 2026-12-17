package dev.giomartins.minecraft.nascerdosol;

import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.bukkit.Bukkit;
import org.bukkit.entity.Player;
import org.bukkit.plugin.Plugin;

/**
 * Ponte para o {@code NDSHearts}: lê o retrato de corações, aplica as linhas de
 * posse e executa os verbos de admin.
 *
 * <p>## Por que a interface de corações mora AQUI
 *
 * O NDSHearts é mecanismo, não porta de entrada: ele não tem comando nenhum.
 * Quem desenha a coleção é a API, dentro do plugin de menus; este jar só manda
 * o catálogo, a posse e o elenco online — o mesmo arranjo das profissões.
 *
 * <p>Já "dar coração" é ato de admin e mora no {@code /ndsa}, que é o outro
 * lado deste mesmo jar. O NDSHearts fica com o ciclo (usar, colecionar,
 * morrer) e nada de comando.
 *
 * <p>## Por que reflection e não o tipo {@code HeartsApi}
 *
 * Dois jars, dois classloaders: o {@code HeartsApi} que o NDSHearts registra é
 * uma classe DIFERENTE da que este jar veria. O contrato é o nome do método
 * ({@code hearts() -> heartsPortrait(Player) / heartsApply(Player, String)}), e
 * cada chamada atravessa só tipos do JDK e do servidor. Sem o jar, a tela diz
 * "indisponível" em vez de quebrar o menu.
 */
final class HeartsBridge {

    /** A tela da coleção. O clique na porta abre esta tela da API. */
    static final String SCREEN = "hearts";

    private final Plugin plugin;
    /** Resolvido uma vez, depois confiado: plugin não aparece no meio da sessão. */
    private Plugin source;
    /** O primeiro aviso de falha já foi emitido? Um clique não vira 100 linhas. */
    private volatile boolean warned;
    /** A causa da primeira falha já teve stack trace? */
    private volatile boolean traced;
    /** O sucesso já foi logado uma vez? É como se prova que o retrato sai. */
    private volatile boolean logged;

    HeartsBridge(Plugin plugin) {
        this.plugin = plugin;
    }

    /**
     * O retrato de corações que as telas da API desenham.
     *
     * <p>Só viaja nas telas que podem mostrar um coração: a coleção, a doação,
     * o painel do admin e as duas casas v2 (de onde se abre a coleção). O
     * catálogo tem 30 corações com lore e efeitos — mandá-lo em todo clique do
     * servidor seria pagar 20 KB por um voto em enquete.
     *
     * @return {@code null} quando a tela não usa corações ou o jar não está lá
     */
    Map<String, Object> payload(Player viewer, String screen) {
        if (!relevant(screen)) {
            return null;
        }
        Object api = api();
        if (api == null) {
            warnOnce("hearts bridge: o jar NDSHearts não respondeu; a coleção abre sem catálogo");
            return null;
        }
        try {
            Method method = api.getClass().getMethod("heartsPortrait", Player.class);
            Object value = method.invoke(api, viewer);
            if (!(value instanceof Map<?, ?> map)) {
                warnOnce("hearts bridge: heartsPortrait devolveu " + value);
                return null;
            }
            if (!logged) {
                logged = true;
                Object catalog = map.get("catalog");
                int count = catalog instanceof java.util.Collection<?> c ? c.size() : -1;
                plugin.getLogger().info("hearts bridge: catálogo com " + count + " corações");
            }
            return copy(map);
        } catch (ReflectiveOperationException | RuntimeException e) {
            // `InvocationTargetException` esconde a causa: sem desembrulhar, o log
            // só diz "falhou" e a exceção real do NDSHearts fica invisível.
            Throwable cause = e instanceof java.lang.reflect.InvocationTargetException ite
                    && ite.getCause() != null ? ite.getCause() : e;
            warnOnce("hearts bridge: heartsPortrait falhou: " + cause);
            if (!traced) {
                traced = true;
                cause.printStackTrace();
            }
            return null;
        }
    }

    /** Um aviso por sessão: um clique não pode virar 100 linhas de log. */
    private void warnOnce(String message) {
        if (warned) {
            return;
        }
        warned = true;
        plugin.getLogger().warning(message);
    }

    /**
     * Aplica uma linha {@code hearts ...} decidida pela API.
     *
     * @param args o texto depois de {@code hearts} ("doar zumbi Alex",
     *             "admin dar Alex zumbi")
     * @return as mensagens para o jogador; vazio quando o jar não responde
     */
    List<String> apply(Player actor, String args) {
        Object api = api();
        if (api == null) {
            return List.of();
        }
        try {
            Method method = api.getClass()
                    .getMethod("heartsApply", Player.class, String.class);
            Object value = method.invoke(api, actor, args);
            return lines(value);
        } catch (ReflectiveOperationException | RuntimeException e) {
            plugin.getLogger().warning("hearts bridge: heartsApply falhou: " + e);
            return List.of();
        }
    }

    /**
     * Vende a POSSE de um coração, aplicando a linha {@code hearts vender}.
     *
     * <p>Diferente de {@link #apply}, o retorno é BOOLEANO: a API já cobrou o
     * comprador, então uma recusa aqui tem de virar estorno do {@code sale_id}.
     * O contrato de reflection é {@code sellHeart(Player, String, String)} no
     * {@code HeartsApi} do outro jar.
     *
     * @return {@code false} quando o jar recusou ou não respondeu
     */
    boolean sell(Player buyer, String kind, String sellerUUID) {
        Object api = api();
        if (api == null) {
            return false;
        }
        try {
            Method method = api.getClass()
                    .getMethod("sellHeart", Player.class, String.class, String.class);
            Object result = method.invoke(api, buyer, kind, sellerUUID);
            return result instanceof Boolean ok && ok;
        } catch (ReflectiveOperationException | RuntimeException e) {
            plugin.getLogger().warning("hearts bridge: sellHeart falhou: " + e);
            return false;
        }
    }

    /** Uma tela que pode desenhar (ou abrir) um coração. */
    static boolean relevant(String screen) {
        if (screen == null) {
            return false;
        }
        String base = screen.contains(":")
                ? screen.substring(0, screen.indexOf(':'))
                : screen;
        return base.equals(SCREEN)
                || base.equals("hearts_admin")
                // O catálogo "quem tem cada coração" pagina em ids
                // `hearts_catalog:<n>`: sem o retrato o clique da página 2
                // chegaria sem catálogo e a tela diria "indisponível".
                || base.equals("hearts_catalog")
                || base.startsWith("hearts_transfer")
                // O teclado de preço do coração lê o catálogo, a posse e o
                // contador de trocas do retrato: sem ele a tela abriria vazia.
                || base.equals("hearts_price")
                // O Pix usa o MESMO elenco online: sem o retrato a lista de
                // destinatários (e a página seguinte) viria vazia. A porta do
                // Pix mora na NDSCoin, então o clique DE DENTRO dela também
                // precisa levar o retrato — é ele que abre a tela.
                || base.equals("pix")
                || base.equals("ndscoin")
                || base.equals("nds")
                || base.equals("ndsa")
                // A central antiga ainda existe no seed e tem a porta
                // `admin.hearts`; sem o retrato ela abriria uma grade vazia.
                || base.equals("admin");
    }

    private static Map<String, Object> copy(Map<?, ?> map) {
        Map<String, Object> out = new LinkedHashMap<>();
        for (Map.Entry<?, ?> entry : map.entrySet()) {
            out.put(String.valueOf(entry.getKey()), entry.getValue());
        }
        return out;
    }

    private static List<String> lines(Object value) {
        if (!(value instanceof List<?> raw)) {
            return List.of();
        }
        List<String> out = new ArrayList<>(raw.size());
        for (Object line : raw) {
            if (line != null) {
                out.add(String.valueOf(line));
            }
        }
        return out;
    }

    /**
     * Dá o item de um coração ao jogador — o verbo de admin do {@code /ndsa}.
     *
     * @return {@code false} se o jar está ausente ou o kind não existe
     */
    boolean give(Player player, String kind) {
        Object api = api();
        if (api == null) {
            return false;
        }
        try {
            Method method = api.getClass()
                    .getMethod("giveHeart", Player.class, String.class);
            Object result = method.invoke(api, player, kind);
            return !(result instanceof Boolean ok) || ok;
        } catch (ReflectiveOperationException | RuntimeException e) {
            plugin.getLogger().warning("hearts bridge: giveHeart falhou: " + e);
            return false;
        }
    }

    /**
     * Tira um coração do jogador — o "tirar" da aba de admin.
     *
     * @return {@code false} se o jar está ausente, o kind não existe ou não é
     *         do jogador
     */
    boolean take(Player player, String kind) {
        Object api = api();
        if (api == null) {
            return false;
        }
        try {
            Method method = api.getClass()
                    .getMethod("takeHeart", Player.class, String.class);
            Object result = method.invoke(api, player, kind);
            return result instanceof Boolean ok && ok;
        } catch (ReflectiveOperationException | RuntimeException e) {
            plugin.getLogger().warning("hearts bridge: takeHeart falhou: " + e);
            return false;
        }
    }

    /**
     * Tira TODOS os corações do jogador.
     *
     * @return quantos foram removidos; {@code -1} se o jar está ausente
     */
    int takeAll(Player player) {
        Object api = api();
        if (api == null) {
            return -1;
        }
        try {
            Method method = api.getClass().getMethod("takeAllHearts", Player.class);
            Object result = method.invoke(api, player);
            return result instanceof Integer count ? count : 0;
        } catch (ReflectiveOperationException | RuntimeException e) {
            plugin.getLogger().warning("hearts bridge: takeAllHearts falhou: " + e);
            return -1;
        }
    }

    /**
     * Relê o {@code config.yml} do NDSHearts sem reiniciar o servidor.
     *
     * <p>Reflection como o resto da ponte: o método vive no {@link
     * dev.giomartins.minecraft.ndshearts.HeartsApi} do outro jar, e o contrato é
     * o nome {@code reloadFromDisk()}. Um jar antigo sem o método devolve
     * {@code false} em vez de derrubar o comando.
     *
     * @return {@code true} se o jar respondeu e recarregou
     */
    boolean reload() {
        Object api = api();
        if (api == null) {
            return false;
        }
        try {
            api.getClass().getMethod("reloadFromDisk").invoke(api);
            return true;
        } catch (ReflectiveOperationException | RuntimeException e) {
            plugin.getLogger().warning("hearts bridge: reloadFromDisk falhou: " + e);
            return false;
        }
    }

    /** O jar do NDSHearts, ou {@code null} quando ele não está instalado. */
    boolean available() {
        return api() != null;
    }
    /**
     * O objeto {@code HeartsApi} do NDSHearts — a instância daquele classloader.
     *
     * <p>Não guardamos o objeto: um reload do NDSHearts troca a instância, e um
     * campo preso continuaria falando com o plugin morto. O custo de resolver
     * de novo é dois {@code getMethod} sobre um objeto já carregado.
     */
    private Object api() {
        Plugin jar = source();
        if (jar == null) {
            return null;
        }
        try {
            Method hearts = jar.getClass().getMethod("hearts");
            return hearts.invoke(jar);
        } catch (ReflectiveOperationException | RuntimeException e) {
            warnOnce("hearts bridge: hearts() indisponível: " + e);
            return null;
        }
    }

    private Plugin source() {
        Plugin cached = source;
        if (cached != null && cached.isEnabled()) {
            return cached;
        }
        source = null;
        Plugin found = Bukkit.getPluginManager().getPlugin("NDSHearts");
        if (found == null || !found.isEnabled()) {
            return null;
        }
        source = found;
        return found;
    }
}
