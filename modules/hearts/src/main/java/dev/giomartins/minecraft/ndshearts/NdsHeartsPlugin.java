package dev.giomartins.minecraft.ndshearts;

import java.io.File;
import java.io.IOException;
import java.time.Duration;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.UUID;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.ThreadLocalRandom;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer;
import net.kyori.adventure.title.Title;
import org.bukkit.Bukkit;
import org.bukkit.NamespacedKey;
import org.bukkit.OfflinePlayer;
import org.bukkit.Particle;
import org.bukkit.Sound;
import org.bukkit.configuration.file.YamlConfiguration;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeInstance;
import org.bukkit.attribute.AttributeModifier;
import org.bukkit.entity.Player;
import org.bukkit.event.EventHandler;
import org.bukkit.event.Listener;
import org.bukkit.event.player.PlayerChangedWorldEvent;
import org.bukkit.event.player.PlayerJoinEvent;
import org.bukkit.event.player.PlayerQuitEvent;
import org.bukkit.event.player.PlayerRespawnEvent;
import org.bukkit.plugin.java.JavaPlugin;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;

/**
 * NDSHearts — corações como POSSE, não como item.
 *
 * <p>## O ciclo
 *
 * <pre>
 * craft (ou matar N mobs) -> o coração é seu (Postgres, um dono por kind)
 *   -> +2 HP por coração e efeitos passivos, para sempre
 *   -> doar, ou anunciar a POSSE na loja -> a posse muda de dono
 *      (até {@link Store#MAX_TRADES} trocas; depois, só abrir mão)
 *   -> matar outro jogador -> NÃO rouba nada
 *   -> morrer para mob/lava/queda -> pode devolver 1 ao pool (nunca o último)
 * </pre>
 *
 * <p>## Por que não há item, GUI de equipar nem craft
 *
 * Decisão do dono do servidor: “se a pessoa tem o coração, ela tem o coração”.
 * Equipar/desequipar virava uma segunda camada para o jogador esquecer, e o item
 * físico abria duplicação e drop no chão. A coleção é o Postgres; a GUI só
 * MOSTRA. O bônus é reaplicado em join, respawn, troca de mundo e transferência
 * de posse.
 *
 * <p>## Por que nada disso usa advancement
 *
 * {@code advancements.disable-saving: true} está ligado neste servidor. Um
 * advancement usado como “já pegou” morreria a cada restart e permitiria farmar
 * coração matando o mesmo mob.
 */
public final class NdsHeartsPlugin extends JavaPlugin {

    Catalog catalog;
    Store store;
    CastListener cast;
    PassiveListener passives;
    /** HE9: anti-grief de morte (respawn grace + "estava sozinho?"). */
    CombatGuard combat;
    HeartItems items;
    Recipes recipes;

    /** As regras de PvP, risco, inatividade e preço. Têm padrão seguro no código. */
    Rules rules;

    /**
     * Preço de reconquista por kind (multiplicador; ausente = 1,0).
     *
     * <p>Persistido em {@code prices.yml} no data folder: sobrevive a restart sem
     * tocar no Postgres/API. Só hearts {@code mob_kill} entram aqui.
     */
    private final Map<String, Double> prices = new ConcurrentHashMap<>();

    /** HE8: donos offline que ainda NÃO perderam — o placar "para perder". */
    private final Set<UUID> atRisk = ConcurrentHashMap.newKeySet();

    /**
     * Selo do excedente: prazo (epoch ms; ausente = sem selo) e quais kinds
     * continuam ATIVOS.
     *
     * <p>Persistido em {@code sealed.yml}. O prazo é do jogador, não do kind:
     * alternar ativo/selado não reinicia a contagem — é o que obriga a reduzir a
     * coleção em vez de só trocar quem fica no peito.
     */
    private final Map<UUID, Long> sealDeadline = new ConcurrentHashMap<>();
    private final Map<UUID, List<String>> sealActive = new ConcurrentHashMap<>();

    /**
     * Kinds que já saíram shiny em algum drop.
     *
     * <p>Shiny é cosmético e global: o coração é único no servidor, então a
     * variante acompanha a posse. Persistido em {@code shiny.yml} (arquivo do
     * plugin, como preços e selos) — não precisa de coluna nova na API.
     */
    private final Set<String> shinyKinds = ConcurrentHashMap.newKeySet();

    /** Avisos do selo para quem estava offline quando ele foi criado/venceu. */
    private final Map<UUID, List<String>> sealNotices = new ConcurrentHashMap<>();

    /** Aviso único da normalização do teto; cada jogador vê uma vez ao entrar. */
    private volatile String normalizationNotice;

    /** Quem já viu o aviso da normalização nesta execução. */
    private final Set<UUID> normalizationSeen = ConcurrentHashMap.newKeySet();

    /** Resumo pessoal da normalização, entregue quando o afetado entrar. */
    private final Map<UUID, String> normalizationByOwner = new ConcurrentHashMap<>();

    /** Evita repetir o mesmo placar de risco a cada varredura. */
    private volatile String lastRiskLine = "";

    /** Instante do último anúncio do placar (para respeitar o intervalo). */
    private volatile long lastBoardAt;

    /** Uma gravação de preços por segundo, no máximo (evita corrida de saves). */
    private final java.util.concurrent.atomic.AtomicBoolean priceSavePending =
            new java.util.concurrent.atomic.AtomicBoolean();

    /** A porta pública, para o NascerDoSol abrir a GUI e dar corações. */
    private HeartsApi api;

    /**
     * Marca de "esta JVM já ligou o NDSHearts uma vez".
     *
     * <p>System property, de propósito: é da JVM, então sobrevive ao
     * `onDisable`/`onEnable` do `/plugman reload` — que troca o classloader mas
     * não o processo — e desaparece no restart de verdade. É o que separa
     * "boot" (normaliza o teto) de "reload" (não mexe em posse).
     */
    private static final String BOOT_MARKER = "nds.hearts.booted";

    /**
     * A expansão do PlaceholderAPI registrada NESTA carga.
     *
     * <p>Guardada para o disable poder desregistrá-la. Com {@code persist=true}
     * ela não é removida automaticamente — e no {@code /plugman reload} a velha
     * continuaria respondendo do classloader morto, enquanto a nova não
     * conseguiria registrar o mesmo identificador.
     */
    private HeartsExpansion expansion;

    /** Modifier de vida: um só, reaplicado; nunca somado duas vezes. */
    private final NamespacedKey healthKey = new NamespacedKey(this, "hearts");

    /**
     * Passivos infinitos que ESTE plugin aplicou.
     *
     * <p>Serve para o reload: um passivo removido do `config.yml` não está mais
     * no catálogo novo, mas continua no jogador. A união com este conjunto no
     * {@link #applyState} é o que permite tirá-lo. Também é o que o disable usa
     * para não deixar buff eterno quando o jar sai do ar.
     */
    private final Set<PotionEffectType> appliedPassives = ConcurrentHashMap.newKeySet();

    /**
     * "kind já tem dono" que o jogador já viu nesta sessão.
     *
     * <p>No early game o mapa é o mesmo: matar 25 zumbis com o Coração de Zumbi
     * já em outra mão renderia 25 action bars iguais. Avisa uma vez por kind por
     * sessão; a GUI continua mostrando o dono para quem quiser lembrar.
     */
    private final Set<String> ownerNotices = ConcurrentHashMap.newKeySet();

    /** O contrato público. {@code null} só se o plugin ainda não ligou. */
    public HeartsApi hearts() {
        return api;
    }

    @Override
    public void onEnable() {
        saveDefaultConfig();
        api = new HeartsApi(this);

        catalog = new Catalog(this);
        catalog.load();

        store = new Store(getLogger(), getConfig());
        store.migrate();
        store.loadOwners();

        rules = Rules.of(getConfig());
        loadPrices();
        loadSeals();
        loadShiny();

        // `normalizeHearts()` sela/devolve o que passa do teto — é operação de
        // BOOT, não de reload. O `/plugman reload` chama este onEnable de novo,
        // e rodar a normalização aqui selaria corações de quem está acima do
        // teto só porque o jar foi trocado (por exemplo, logo depois de baixar
        // `pvp.max-hearts` no config).
        //
        // A marca é uma system property: sobrevive ao classloader (é da JVM) e
        // morre no restart de verdade. Primeiro enable da JVM = boot = normaliza;
        // qualquer enable posterior = reload = pula.
        if (System.getProperty(BOOT_MARKER) == null) {
            System.setProperty(BOOT_MARKER, "1");
            normalizeHearts();
        } else {
            getLogger().info("reload detectado: normalizeHearts() fica para o próximo boot");
        }

        items = new HeartItems(this);
        recipes = new Recipes(this, items);
        getServer().getPluginManager().registerEvents(recipes, this);
        recipes.register(catalog);

        getServer().getPluginManager().registerEvents(new EffectsListener(this), this);
        getServer().getPluginManager().registerEvents(new KillListener(this), this);
        getServer().getPluginManager().registerEvents(new UseListener(this), this);
        getServer().getPluginManager().registerEvents(new CollectionGui(this), this);
        getServer().getPluginManager().registerEvents(new AdminHeartsGui(this), this);
        cast = new CastListener(this);
        passives = new PassiveListener(this);
        getServer().getPluginManager().registerEvents(passives, this);
        passives.start();
        combat = new CombatGuard(this);
        getServer().getPluginManager().registerEvents(combat, this);
        combat.start();
        getServer().getPluginManager().registerEvents(new Lifecycle(), this);

        for (Player p : Bukkit.getOnlinePlayers()) {
            store.loadProgress(p.getUniqueId());
            applyState(p);
        }

        Bukkit.getServicesManager().register(HeartsApi.class, api, this,
                org.bukkit.plugin.ServicePriority.Normal);

        // O TAB lê `%ndshearts_count%`; sem o PlaceholderAPI o plugin segue
        // normal, só a linha do scoreboard não tem de onde ler.
        if (Bukkit.getPluginManager().getPlugin("PlaceholderAPI") != null) {
            try {
                expansion = new HeartsExpansion(this);
                expansion.register();
            } catch (LinkageError e) {
                expansion = null;
                getLogger().warning("PlaceholderAPI presente mas a expansão não carregou: " + e);
            }
        }

        startSweeps();

        getLogger().info("NDSHearts pronto: " + catalog.all().size() + " corações no catálogo");
    }

    @Override
    public void onDisable() {
        // O que precisa ir para o disco ANTES de qualquer coisa morrer. Preços e
        // selos são arquivos deste plugin; a posse é o flush do Store.
        savePricesNow();
        saveSealsNow();
        saveShinyNow();

        // Cancela as tasks ANTES de fechar o Store: uma varredura em voo não
        // pode tentar agendar escrita num executor já desligado.
        getServer().getScheduler().cancelTasks(this);

        if (store != null) {
            // close = flush + shutdown dos dois executores (writer/loader). Sem
            // o shutdown, cada reload deixaria threads da carga antiga vivas.
            store.close();
        }

        // Fecha só as telas DESTE plugin: a mochila e o baú do NascerDoSol não
        // são nossos, e fechar o inventário de todo mundo no reload seria um
        // efeito colateral visível. Aqui também saem os bônus: jar desligado não
        // deixa vida máxima nem passivo infinito no jogador.
        for (Player p : Bukkit.getOnlinePlayers()) {
            clearState(p);
            var holder = p.getOpenInventory().getTopInventory().getHolder();
            if (holder instanceof CollectionGui.Holder
                    || holder instanceof CollectionGui.TransferHolder
                    || holder instanceof AdminHeartsGui.Holder) {
                p.closeInventory();
            }
        }

        // Receitas não somem sozinhas quando o jar desliga: a tabela é do
        // servidor. Sem isto, um NDSHearts desligado deixaria receitas
        // craftáveis que o UseListener não conhece mais.
        if (recipes != null) {
            recipes.unregisterAll();
        }

        // `persist=true` mantém a expansão registrada; no reload ela precisa
        // sair para a nova poder entrar com o mesmo identificador.
        if (expansion != null) {
            try {
                expansion.unregister();
            } catch (Throwable e) {
                // LinkageError incluído: PAPI fora do ar no meio da sessão não
                // pode derrubar o disable.
                getLogger().warning("não consegui desregistrar a expansão do PAPI: " + e);
            }
            expansion = null;
        }

        if (api != null) {
            getServer().getServicesManager().unregister(HeartsApi.class, api);
        }

        // Listeners: o Paper remove os do plugin no disable, mas chamar aqui é
        // barato e deixa a invariante explícita para o caminho de reload.
        org.bukkit.event.HandlerList.unregisterAll(this);
    }

    /**
     * Relê {@code config.yml} (catálogo, regras, preços, selos) sem reiniciar.
     *
     * <p>## O que muda na hora
     *
     * Catálogo, vida máxima, passivos, receitas, preço de reconquista e prazos
     * de selo. Os jogadores online recebem o estado novo imediatamente
     * ({@link #applyState}), sem relogar.
     *
     * <p>## O que NÃO roda aqui
     *
     * {@link #normalizeHearts()} é uma operação DESTRUTIVA de boot: ela sela ou
     * devolve corações de quem passou do teto. Rodá-la num reload mudaria posse
     * por causa de uma edição de YAML, então a normalização continua sendo só
     * do boot. Diminuir {@code pvp.max-hearts} em produção pede restart (ou um
     * comando de admin explícito), de propósito.
     *
     * <p>As varreduras também não são reagendadas: as que já estão de pé leem a
     * config a cada execução onde importa, e reagendar duplicaria os timers.
     */
    void reloadFromDisk() {
        savePricesNow();
        saveSealsNow();
        saveShinyNow();
        reloadConfig();
        catalog.load();
        rules = Rules.of(getConfig());
        loadPrices();
        loadSeals();
        loadShiny();
        if (recipes != null) {
            recipes.register(catalog);
        }
        for (Player p : Bukkit.getOnlinePlayers()) {
            applyState(p);
        }
        getLogger().info("NDSHearts recarregado: " + catalog.all().size()
                + " corações no catálogo");
    }

    // ---------------------------------------------------------------- estado

    /**
     * Reaplica vida e passivos a partir da posse atual.
     *
     * <p>Idempotente: remove os modificadores/passivos DESTE plugin e recoloca o
     * que o jogador possui. É chamado em join, respawn, troca de mundo e em toda
     * transferência de posse — os quatro pontos onde o estado do jogador é
     * reconstruído pelo servidor.
     */
    void applyState(Player p) {
        AttributeInstance max = p.getAttribute(Attribute.MAX_HEALTH);
        removeHealthModifiers(p);

        // Só os passivos INFINITOS do catálogo são nossos. Remover todo efeito
        // de mesmo tipo apagaria uma poção que o jogador bebeu.
        //
        // A união com `appliedPassives` é o que faz o RELOAD limpar um passivo
        // que saiu do config: o catálogo novo não o conhece, mas o jogador
        // ainda o tem aplicado. O conjunto guarda o histórico da carga (é
        // pequeno, um tipo por passiva já usada), então um jogador que entra
        // depois do reload também perde o efeito órfão.
        Set<PotionEffectType> ours = new java.util.LinkedHashSet<>(catalog.passiveTypes());
        ours.addAll(appliedPassives);
        removeInfinitePassives(p, ours);

        int hearts = 0;
        for (String kind : activeKinds(p.getUniqueId())) {
            Heart h = catalog.get(kind);
            if (h == null) {
                continue;
            }
            hearts += h.hearts();
            for (PotionEffectType type : h.potions()) {
                p.addPotionEffect(new PotionEffect(type, PotionEffect.INFINITE_DURATION,
                        0, false, false, false));
                appliedPassives.add(type);
            }
        }

        // 1 coração de vida = 2 HP.
        if (max != null && hearts > 0) {
            max.addModifier(new AttributeModifier(healthKey, hearts * 2.0,
                    AttributeModifier.Operation.ADD_NUMBER));
        }

        // Descer o max corta a vida na hora. Subir NÃO enche: o jogador continua
        // com a vida que tinha, em vez de ganhar cura de graça ao ser premiado.
        if (max != null && p.getHealth() > max.getValue()) {
            p.setHealth(max.getValue());
        }
    }

    /** Tira os modificadores de vida deste plugin (namespace do próprio jar). */
    private void removeHealthModifiers(Player p) {
        AttributeInstance max = p.getAttribute(Attribute.MAX_HEALTH);
        if (max == null) {
            return;
        }
        String namespace = getName().toLowerCase(Locale.ROOT);
        for (AttributeModifier m : new ArrayList<>(max.getModifiers())) {
            if (m.getKey().getNamespace().equals(namespace)) {
                max.removeModifier(m);
            }
        }
    }

    /** Tira os passivos infinitos de tipos que pertencem a este plugin. */
    private void removeInfinitePassives(Player p, Set<PotionEffectType> ours) {
        for (PotionEffect effect : new ArrayList<>(p.getActivePotionEffects())) {
            if (effect.getDuration() == PotionEffect.INFINITE_DURATION
                    && ours.contains(effect.getType())) {
                p.removePotionEffect(effect.getType());
            }
        }
    }

    /**
     * Devolve o jogador ao estado sem os bônus deste plugin.
     *
     * <p>Só no disable: um jar desligado não pode continuar dando vida máxima e
     * passivo eterno. Os efeitos de poção que o jogador bebeu têm duração finita
     * e não entram aqui.
     */
    private void clearState(Player p) {
        removeHealthModifiers(p);
        removeInfinitePassives(p, appliedPassives);
    }

    // ---------------------------------------------------------------- posse

    /** O jogador tem algum coração ATIVO com a habilidade de código {@code ability}? */
    boolean owns(Player p, String ability) {
        for (String kind : activeKinds(p.getUniqueId())) {
            Heart h = catalog.get(kind);
            if (h != null && h.has(ability)) {
                return true;
            }
        }
        return false;
    }

    /**
     * Avança a conquista de um coração por morte de mob.
     *
     * <p>Só conta se o coração estiver LIVRE. Se já pertence a outra pessoa, ele
     * não é conquistável por PvE — a única forma de tomá-lo é matando o dono.
     */
    void award(Player p, Heart h) {
        UUID id = p.getUniqueId();
        UUID owner = store.ownerOf(h.kind());
        if (owner != null) {
            if (!owner.equals(id)) {
                noticeOwned(p, h, owner);
            }
            return;
        }

        // Teto de posse: quem já está cheio não junta progresso para um coração
        // que não poderia receber agora.
        if (atCap(id)) {
            p.sendActionBar(Catalog.MM.deserialize(
                    "<red>Teto de " + rules.maxHearts + " corações atingido."));
            return;
        }

        int need = requiredCount(h);
        int now = store.addProgress(id, h.kind(), 1);
        if (now < need) {
            p.sendActionBar(Catalog.MM.deserialize(
                    "<gray>" + h.name() + " <white>" + now + "<gray>/<white>" + need));
            return;
        }

        store.resetProgress(id, h.kind());
        if (store.grant(h.kind(), id)) {
            heartAcquired(h.kind());
            reconcileSeals(id);
            applyState(p);
            celebrate(p, List.of(h));
            announce("<white>" + p.getName() + " <gray>conquistou " + h.name() + "<gray>!");
        }
    }

    /**
     * Modelo encounter: cada abate rola uma chance de entregar a posse direto.
     *
     * <p>Sem item no chão de propósito — a posse é concedida na hora. Isso
     * mantém a unicidade (o segundo a matar não recebe) e fecha o dupe/roubo
     * que existiria com um drop físico.
     *
     * <p>Ordem das checagens: dono → teto → chance. Um coração já de outra
     * pessoa não consome roll; o aviso "já tem dono" continua limitado a uma vez
     * por sessão.
     */
    void encounterAward(Player p, Heart h, boolean wild) {
        Heart.Acquire a = h.acquire();
        if (a == null || !a.encounter() || (!a.anySource() && !wild)) {
            return;
        }
        UUID id = p.getUniqueId();
        UUID owner = store.ownerOf(h.kind());
        if (owner != null) {
            if (!owner.equals(id)) {
                noticeOwned(p, h, owner);
            }
            return;
        }
        if (atCap(id)) {
            p.sendActionBar(Catalog.MM.deserialize(
                    "<red>Teto de " + rules.maxHearts + " corações atingido."));
            return;
        }

        double chance = Rules.encounterChance(a.chance(), true, priceOf(h.kind()));
        if (chance <= 0 || ThreadLocalRandom.current().nextDouble() >= chance) {
            return;
        }
        if (!store.grant(h.kind(), id)) {
            return;
        }

        boolean shiny = shinyKinds.contains(h.kind()) || rollShiny(h);
        heartAcquired(h.kind());
        reconcileSeals(id);
        applyState(p);
        celebrate(p, List.of(h), shiny);
        if (shiny) {
            announce("<gradient:#ffd700:#fff3b0>✦ SHINY!</gradient> <white>" + p.getName()
                    + " <gray>encontrou " + h.name()
                    + " <gray>na variante <gold>✦ shiny</gold><gray>!");
        } else {
            announce("<white>" + p.getName() + " <gray>encontrou " + h.name() + "<gray>!");
        }
    }

    /** Rola a variante shiny; se cair, fica gravada para sempre naquele kind. */
    private boolean rollShiny(Heart h) {
        if (rules == null || !rules.shinyEnabled || rules.shinyChance <= 0) {
            return false;
        }
        if (ThreadLocalRandom.current().nextDouble() >= rules.shinyChance) {
            return false;
        }
        if (shinyKinds.add(h.kind())) {
            saveShinyAsync();
        }
        return true;
    }

    /** Este coração já saiu shiny? Cosmético e global (posse única). */
    boolean isShiny(String kind) {
        return kind != null && shinyKinds.contains(kind);
    }

    /**
     * Passa um coração de um jogador para outro, pela interface da coleção.
     *
     * <p>Só o dono pode doar; o alvo precisa estar online (a posse de um
     * jogador offline ficaria invisível até ele voltar). O coração continua
     * único: é o mesmo {@code kind} mudando de dono.
     *
     * @return {@code false} se o doador não tinha mais o coração
     */
    boolean transfer(Player from, Player to, Heart h) {
        if (from.getUniqueId().equals(to.getUniqueId())) {
            return false;
        }
        if (!from.getUniqueId().equals(store.ownerOf(h.kind()))) {
            return false;
        }
        if (atCap(to.getUniqueId())) {
            from.sendMessage(Catalog.MM.deserialize("<red>" + to.getName()
                    + " já está no teto de " + rules.maxHearts + " corações."));
            return false;
        }
        Store.Trade trade = store.trade(h.kind(), from.getUniqueId(), to.getUniqueId());
        if (trade == Store.Trade.NOT_OWNER) {
            return false;
        }
        if (trade == Store.Trade.RETIRED) {
            from.sendMessage(Catalog.MM.deserialize("<red>Esse coração já trocou de dono <white>"
                    + Store.MAX_TRADES + "<red> vezes. Agora só resta abrir mão dele."
                    + " <gray>O limite não zera."));
            return false;
        }
        heartAcquired(h.kind());
        reconcileSeals(from.getUniqueId());
        reconcileSeals(to.getUniqueId());
        applyState(from);
        applyState(to);
        celebrate(to, List.of(h));
        announce("<white>" + from.getName() + " <gray>deu " + h.name()
                + " <gray>para <white>" + to.getName() + "<gray>.");
        return true;
    }

    /**
     * Vende a POSSE de um coração no mercado.
     *
     * <p>Quem clica é o COMPRADOR: o dinheiro já saiu da carteira dele na API, e
     * esta é a única ponta que pode falhar. Devolver {@code false} é o sinal para
     * o menu estornar a venda ({@code sale_id}); por isso a recusa NUNCA é
     * silenciosa, e o vendedor pode estar offline (a posse não precisa dele).
     *
     * @return {@code true} se a posse passou para o comprador
     */
    public boolean sellHeart(Player buyer, String kind, String sellerUUID) {
        Heart h = catalog.get(kind == null ? "" : kind.toLowerCase(Locale.ROOT));
        if (h == null) {
            buyer.sendMessage(Catalog.MM.deserialize("<red>Esse coração não existe."));
            return false;
        }
        UUID seller;
        try {
            seller = UUID.fromString(sellerUUID);
        } catch (RuntimeException e) {
            buyer.sendMessage(Catalog.MM.deserialize("<red>O anúncio não diz quem vende."));
            return false;
        }
        if (seller.equals(buyer.getUniqueId())) {
            buyer.sendMessage(Catalog.MM.deserialize("<red>Você não pode comprar o seu próprio coração."));
            return false;
        }
        if (atCap(buyer.getUniqueId())) {
            buyer.sendMessage(Catalog.MM.deserialize("<red>Você já está no teto de "
                    + rules.maxHearts + " corações."));
            return false;
        }
        Store.Trade trade = store.trade(h.kind(), seller, buyer.getUniqueId());
        if (trade == Store.Trade.NOT_OWNER) {
            buyer.sendMessage(Catalog.MM.deserialize(
                    "<red>Esse coração não está mais com o vendedor."));
            return false;
        }
        if (trade == Store.Trade.RETIRED) {
            buyer.sendMessage(Catalog.MM.deserialize("<red>Esse coração já trocou de dono <white>"
                    + Store.MAX_TRADES + "<red> vezes e não pode mais ser vendido."
                    + " <gray>O limite não zera."));
            return false;
        }
        heartAcquired(h.kind());
        // O vendedor perdeu a posse (e o bônus) mesmo que esteja offline: o
        // applyState dele acontece no próximo join, lendo a tabela.
        Player onlineSeller = Bukkit.getPlayer(seller);
        if (onlineSeller != null) {
            reconcileSeals(seller);
            applyState(onlineSeller);
        }
        reconcileSeals(buyer.getUniqueId());
        applyState(buyer);
        celebrate(buyer, List.of(h));
        announce("<white>" + buyer.getName() + " <gray>comprou " + h.name()
                + " <gray>de <white>" + nameOf(Bukkit.getOfflinePlayer(seller)) + "<gray>.");
        buyer.sendMessage(Catalog.MM.deserialize(
                "<green>O coração " + h.name() + "<green> agora é seu."));
        return true;
    }

    // ------------------------------------------------------------- retrato

    /**
     * O retrato que as telas do menu desenham: catálogo, posse e o elenco
     * online.
     *
     * <p>## Por que um {@code Map} e não um record
     *
     * O NascerDoSol lê isto por REFLECTION, de outro classloader: um tipo
     * próprio não atravessa a fronteira. {@code Map}/{@code List} e valores
     * simples (String, Integer, Boolean) atravessam, e viram JSON do outro lado
     * sem uma segunda cópia do modelo.
     *
     * <p>## Por que o texto vai em PLAIN
     *
     * O nome no YAML é MiniMessage (com gradientes). O menu tem a paleta dele e
     * colore o texto por conta própria; se o jar mandasse as tags, a tela
     * mostraria a marcação crua. Aqui a cor sai, o texto fica.
     */
    public Map<String, Object> heartsPortrait(Player viewer) {
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("catalog", catalogRows());
        out.put("owned", new ArrayList<>(store.ownedBy(viewer.getUniqueId())));
        // Selo: 'owned' continua sendo a posse inteira (é ela que a doação usa);
        // 'active'/'sealed' dizem o que vale agora. O menu pinta os selados.
        out.put("active", new ArrayList<>(activeKinds(viewer.getUniqueId())));
        out.put("sealed", sealedKinds(viewer.getUniqueId()));
        out.put("bonus_hp", bonusHp(viewer.getUniqueId()));
        out.put("cap", rules == null ? 0 : rules.maxHearts);
        long until = sealUntil(viewer.getUniqueId());
        out.put("seal_until", until > 0 ? formatDay(until) : "");
        // Contador de TROCAS de dono por coração que o jogador possui. A API
        // desenha "Trocas: n/5" e recusa a sexta antes de emitir a linha; o
        // limite de verdade é aplicado aqui, no `store.trade`.
        Map<String, Integer> transfers = new LinkedHashMap<>();
        for (String kind : store.ownedBy(viewer.getUniqueId())) {
            transfers.put(kind, store.transfers(kind));
        }
        out.put("transfers", transfers);
        out.put("trade_max", Store.MAX_TRADES);
        // Handshake com a API: o botão "Vender na loja" e o "Abrir mão" só
        // aparecem quando este jar sabe aplicar `hearts vender` / `hearts
        // abrirmao`. Um jar antigo esconde os botões em vez de emitir uma linha
        // que ninguém aplica.
        out.put("trade", true);
        out.put("release", true);

        List<Player> online = new ArrayList<>(Bukkit.getOnlinePlayers());
        online.sort(Comparator.comparing(Player::getName, String.CASE_INSENSITIVE_ORDER));
        List<Map<String, Object>> roster = new ArrayList<>(online.size());
        for (Player p : online) {
            Map<String, Object> row = new LinkedHashMap<>();
            row.put("uuid", p.getUniqueId().toString());
            row.put("name", p.getName());
            row.put("owned", new ArrayList<>(store.ownedBy(p.getUniqueId())));
            row.put("active", new ArrayList<>(activeKinds(p.getUniqueId())));
            row.put("sealed", sealedKinds(p.getUniqueId()));
            row.put("bonus_hp", bonusHp(p.getUniqueId()));
            roster.add(row);
        }
        out.put("roster", roster);
        // HE8: quem está offline e pode perder os corações por inatividade —
        // sem dizer há quanto tempo (o placar não vira countdown).
        out.put("at_risk", riskBoard());
        return out;
    }

    /** HE8: o placar de risco, pronto para a aba Corações do menu. */
    public List<Map<String, Object>> riskBoard() {
        Map<UUID, Boolean> risk = new LinkedHashMap<>();
        for (UUID id : atRisk) {
            risk.put(id, false);
        }
        // Corações selados também estão "para perder": o prazo do selo vence.
        // Só entram no placar no último dia, para não virar lista de todo mundo.
        long soon = System.currentTimeMillis() + Rules.DAY_MS;
        for (Map.Entry<UUID, Long> entry : sealDeadline.entrySet()) {
            long until = entry.getValue();
            if (until > 0 && until <= soon) {
                risk.put(entry.getKey(), true);
            }
        }
        List<Map<String, Object>> out = new ArrayList<>(risk.size());
        for (Map.Entry<UUID, Boolean> entry : risk.entrySet()) {
            UUID id = entry.getKey();
            Map<String, Object> row = new LinkedHashMap<>();
            row.put("uuid", id.toString());
            row.put("name", nameOf(Bukkit.getOfflinePlayer(id)));
            row.put("owned", store.ownedBy(id).size());
            row.put("sealed", sealedKinds(id).size());
            row.put("reason", entry.getValue() ? "seal" : "inactivity");
            out.add(row);
        }
        out.sort(Comparator.comparing(row -> String.valueOf(row.get("name")),
                String.CASE_INSENSITIVE_ORDER));
        return out;
    }

    private List<Map<String, Object>> catalogRows() {
        List<Heart> hearts = new ArrayList<>(catalog.all());
        List<Map<String, Object>> rows = new ArrayList<>(hearts.size());
        for (Heart h : hearts) {
            try {
                rows.add(catalogRow(h));
            } catch (RuntimeException e) {
                // Um coração quebrado (YAML novo, efeito desconhecido) não pode
                // levar a coleção inteira: o menu abriria "Catálogo indisponível"
                // e o defeito real ficaria escondido atrás disso.
                getLogger().warning("catálogo: coração '" + h.kind()
                        + "' falhou e saiu do retrato: " + e);
            }
        }
        return rows;
    }

    private Map<String, Object> catalogRow(Heart h) {
        Map<String, Object> row = new LinkedHashMap<>();
        row.put("kind", h.kind());
        row.put("name", plain(h.name()));
        row.put("icon", h.icon().name());
        row.put("hearts", h.hearts());
        row.put("lore", plainAll(h.lore()));
        row.put("passives", components(HeartText.passives(h)));
        row.put("cast", components(HeartText.cast(h)));
        row.put("actives", components(HeartText.actives(h)));
        row.put("acquire", acquireLabel(h));
        // Quem tem a POSSE agora e a fração de drop. O menu do NDS desenha a
        // página "quem tem cada coração" a partir disto: o elenco online não
        // serve, porque o dono pode estar offline.
        UUID owner = store.ownerOf(h.kind());
        row.put("owner", owner == null ? "" : owner.toString());
        row.put("owner_name", owner == null ? "" : nameOf(Bukkit.getOfflinePlayer(owner)));
        Heart.Acquire acquire = h.acquire();
        row.put("chance", acquire != null && acquire.encounter() ? acquire.chance() : 0.0);
        // HE5: o menu mostra o custo real (com a multa de retorno ao pool).
        row.put("price", priceOf(h.kind()));
        row.put("required", requiredCount(h));
        return row;
    }

    /** O que o jogador precisa fazer para conquistar o coração, em uma linha. */
    private String acquireLabel(Heart h) {
        Heart.Acquire a = h.acquire();
        if (a == null) {
            return "";
        }
        if (Heart.Acquire.USE_ITEM.equals(a.type())) {
            String item = a.item() == null ? "?" : pretty(a.item().name());
            return "Use " + a.count() + "x " + item;
        }
        if (Heart.Acquire.CRAFT.equals(a.type())) {
            return "Craftável — veja o livro da bancada";
        }
        if (a.encounter()) {
            String line = "Encontre ao matar " + pretty(a.entity())
                    + " — 1 em " + oneIn(a.chance());
            if (a.anySource()) {
                line += " (qualquer fonte)";
            }
            double price = priceOf(h.kind());
            if (price > 1.0) {
                line += " (+" + percent(price) + " pela reconquista)";
            }
            return line;
        }
        String line = "Mate " + requiredCount(h) + "x " + pretty(a.entity());
        double price = priceOf(h.kind());
        if (price > 1.0) {
            line += " (+" + percent(price) + " pela reconquista)";
        }
        return line;
    }

    private static List<String> plainAll(List<String> raw) {
        List<String> out = new ArrayList<>(raw.size());
        for (String line : raw) {
            out.add(plain(line));
        }
        return out;
    }

    private static List<String> components(List<Component> lines) {
        List<String> out = new ArrayList<>(lines.size());
        for (Component line : lines) {
            out.add(plain(line));
        }
        return out;
    }

    /** MiniMessage/gradiente -> texto puro, sem as tags. */
    private static String plain(String miniMessage) {
        if (miniMessage == null || miniMessage.isBlank()) {
            return "";
        }
        return PlainTextComponentSerializer.plainText()
                .serialize(Catalog.MM.deserialize("<!italic>" + miniMessage));
    }

    private static String plain(Component component) {
        return PlainTextComponentSerializer.plainText().serialize(component);
    }

    private static String pretty(String raw) {
        if (raw == null) {
            return "?";
        }
        String s = raw.toLowerCase(Locale.ROOT).replace('_', ' ');
        return s.isEmpty() ? "?" : Character.toUpperCase(s.charAt(0)) + s.substring(1);
    }

    int bonusHp(UUID id) {
        int hp = 0;
        for (String kind : activeKinds(id)) {
            Heart h = catalog.get(kind);
            if (h != null) {
                hp += h.hearts() * 2;
            }
        }
        return hp;
    }

    // -------------------------------------------------------------- comandos

    /**
     * Aplica uma linha de {@code hearts ...} vinda do menu.
     *
     * <p>## Por que o menu manda a LINHA e não um método por verbo
     *
     * A API é quem decide o que um clique faz, mas não pode tocar no mundo. Ela
     * responde com a linha que o jar dono da posse entende, e este método é o
     * único parágrafo que precisa acompanhar os verbos. Um verbo novo é uma
     * linha aqui, não um método novo no contrato de reflection.
     *
     * <p>{@code args} é o texto DEPOIS de {@code hearts}: {@code doar zumbi
     * Alex}, {@code admin dar Alex zumbi}, {@code admin limpar Alex}.
     *
     * @return as mensagens para o jogador (texto com {@code &})
     */
    public List<String> heartsApply(Player actor, String args) {
        List<String> out = new ArrayList<>();
        String[] parts = args == null ? new String[0] : args.trim().split("\\s+");
        if (parts.length == 0 || parts[0].isBlank()) {
            return out;
        }
        String verb = parts[0].toLowerCase(Locale.ROOT);
        if (verb.equals("doar")) {
            return transferVerb(actor, parts);
        }
        if (verb.equals("vender")) {
            // O caminho normal intercepta esta linha no menu e chama
            // `sellHeart` para poder estornar. Este ramo existe para um menu
            // antigo (ou um `/` manual) não ver "verbo desconhecido".
            if (parts.length < 3) {
                out.add("&7Uso: hearts vender <kind> <uuid do vendedor>");
                return out;
            }
            sellHeart(actor, parts[1], parts[2]);
            return out;
        }
        if (verb.equals("abrirmao")) {
            return releaseVerb(actor, parts);
        }
        if (verb.equals("retirar")) {
            return withdrawVerb(actor, parts);
        }
        if (verb.equals("admin")) {
            return adminVerb(actor, parts);
        }
        if (verb.equals("ativar") || verb.equals("selar")) {
            return sealVerb(actor, parts, verb.equals("ativar"));
        }
        out.add("&7Verbo de corações desconhecido: " + verb);
        return out;
    }

    /**
     * {@code hearts abrirmao <kind>} — devolve o coração ao mundo.
     *
     * <p>É a saída depois do limite de trocas, e sempre foi a saída voluntária:
     * a posse some, o coração volta a poder ser conquistado, e o jogador não
     * recebe item nem NDSC. Sem inventário envolvido: não há nada para recusar.
     */
    private List<String> releaseVerb(Player actor, String[] parts) {
        List<String> out = new ArrayList<>();
        if (parts.length < 2) {
            out.add("&7Uso: hearts abrirmao <kind>");
            return out;
        }
        Heart h = catalog.get(parts[1].toLowerCase(Locale.ROOT));
        if (h == null) {
            out.add("&cEsse coração não existe.");
            return out;
        }
        if (store.release(h.kind()) == null) {
            out.add("&7Você não tem mais esse coração.");
            return out;
        }
        reconcileSeals(actor.getUniqueId());
        applyState(actor);
        out.add("&7Você abriu mão de " + plain(h.name())
                + "&7. Ele voltou ao mundo.");
        if (store.transfers(h.kind()) >= Store.MAX_TRADES) {
            out.add("&8Ele já bateu o limite de trocas: quem o conquistar de novo"
                    + " recebe um coração aposentado — o contador não zera.");
        }
        return out;
    }

    /**
     * {@code hearts retirar <kind>} — tira o coração da coleção e entrega o VALE.
     *
     * <p>É o caminho de VENDA: o vale é um item como outro qualquer e vai para
     * a loja pelo preço que o dono quiser. A posse volta ao pool no instante da
     * retirada; quem usar o vale vira dono. Um inventário sem slot livre recusa
     * ANTES de liberar, para o vale não cair no chão.
     */
    private List<String> withdrawVerb(Player actor, String[] parts) {
        List<String> out = new ArrayList<>();
        if (parts.length < 2) {
            out.add("&7Uso: hearts retirar <kind>");
            return out;
        }
        Heart h = catalog.get(parts[1].toLowerCase(Locale.ROOT));
        if (h == null) {
            out.add("&cEsse coração não existe.");
            return out;
        }
        UUID id = actor.getUniqueId();
        if (!id.equals(store.ownerOf(h.kind()))) {
            out.add("&7Você não tem mais esse coração.");
            return out;
        }
        if (actor.getInventory().firstEmpty() < 0) {
            out.add("&cAbra um slot no inventário para receber o vale.");
            return out;
        }
        if (store.release(h.kind()) == null) {
            out.add("&7Você não tem mais esse coração.");
            return out;
        }
        reconcileSeals(id);
        applyState(actor);
        actor.getInventory().addItem(items.make(h));
        out.add("&dVale de " + plain(h.name())
                + "&d no inventário. Anuncie na loja pelo preço que quiser.");
        return out;
    }

    private List<String> transferVerb(Player actor, String[] parts) {
        List<String> out = new ArrayList<>();
        if (parts.length < 3) {
            out.add("&7Uso: hearts doar <kind> <jogador>");
            return out;
        }
        Heart h = catalog.get(parts[1].toLowerCase(Locale.ROOT));
        if (h == null) {
            out.add("&cEsse coração não existe.");
            return out;
        }
        Player target = Bukkit.getPlayerExact(parts[2]);
        if (target == null) {
            out.add("&7" + parts[2] + " não está online.");
            return out;
        }
        if (!transfer(actor, target, h)) {
            out.add("&7Você não tem mais esse coração.");
            return out;
        }
        out.add("&dVocê deu " + plain(h.name()) + "&d para " + target.getName() + "&d.");
        return out;
    }

    /**
     * {@code hearts ativar <kind>} / {@code hearts selar <kind>} — a troca entre
     * ativo e selado, sem reiniciar o prazo.
     *
     * <p>O jogador escolhe qual coração ocupa as vagas ativas. Quando ele ativa
     * um selado, o ativo de MENOR bônus de vida cede o lugar (empate: o último
     * do catálogo) — assim a escolha nunca piora a vida máxima por acidente. O
     * prazo do selo é do jogador e não muda com a troca.
     */
    private List<String> sealVerb(Player actor, String[] parts, boolean activate) {
        List<String> out = new ArrayList<>();
        if (parts.length < 2) {
            out.add("&7Uso: hearts " + (activate ? "ativar" : "selar") + " <kind>");
            return out;
        }
        Heart h = catalog.get(parts[1].toLowerCase(Locale.ROOT));
        if (h == null) {
            out.add("&cEsse coração não existe.");
            return out;
        }
        UUID id = actor.getUniqueId();
        if (!store.ownedBy(id).contains(h.kind())) {
            out.add("&7Esse coração não é seu.");
            return out;
        }
        if (rules == null || rules.maxHearts <= 0 || ownedCount(id) <= rules.maxHearts) {
            out.add("&7Sua coleção está dentro do teto — não há o que selar.");
            return out;
        }
        List<String> active = new ArrayList<>(activeKinds(id));
        List<String> sealed = sealedKinds(id);
        boolean isActive = active.contains(h.kind());
        if (activate && isActive) {
            out.add("&7Ele já está ativo.");
            return out;
        }
        if (!activate && !isActive) {
            out.add("&7Ele já está selado.");
            return out;
        }

        String swapped;
        if (activate) {
            List<String> order = Rules.normalizeOrder(active, this::sealValue, this::sealOrder);
            swapped = order.get(order.size() - 1);
            active.remove(swapped);
            active.add(h.kind());
        } else {
            if (sealed.isEmpty()) {
                out.add("&7Não há outro coração para assumir o lugar.");
                return out;
            }
            swapped = Rules.normalizeOrder(sealed, this::sealValue, this::sealOrder).get(0);
            active.remove(h.kind());
            active.add(swapped);
        }
        sealActive.put(id, active);
        sealDeadline.computeIfAbsent(id,
                k -> Rules.sealDeadline(System.currentTimeMillis(), rules.sealDays));
        saveSealsAsync();
        applyState(actor);

        Heart other = catalog.get(swapped);
        String otherName = other == null ? swapped : other.name();
        announce("<white>" + actor.getName() + "<gray> "
                + (activate ? "ativou " : "selou ") + h.name()
                + (activate ? " <gray>e selou " : " <gray>— ") + otherName
                + "<gray>. O prazo do selo continua o mesmo (até <white>"
                + formatDay(sealUntil(id)) + "<gray>).");
        out.add("&dFeito. O prazo do selo não reiniciou.");
        return out;
    }

    private List<String> adminVerb(Player actor, String[] parts) {
        List<String> out = new ArrayList<>();
        // Segunda barreira: a API já recusou quem não é admin, e a permissão
        // continua valendo aqui caso a linha chegue por outro caminho.
        if (!actor.hasPermission("nascerdosol.admin")) {
            out.add("&cSó para admins.");
            return out;
        }
        if (parts.length < 2) {
            out.add("&7Uso: hearts admin dar|tirar <jogador> <kind> | limpar <jogador>");
            return out;
        }
        String verb = parts[1].toLowerCase(Locale.ROOT);
        if (verb.equals("limpar")) {
            if (parts.length < 3) {
                out.add("&7Uso: hearts admin limpar <jogador>");
                return out;
            }
            Player target = Bukkit.getPlayerExact(parts[2]);
            if (target == null) {
                out.add("&7" + parts[2] + " não está online.");
                return out;
            }
            int removed = revokeAllHearts(target);
            out.add("&7Removidos &f" + removed + "&7 corações de &f" + target.getName() + "&7.");
            return out;
        }
        if (!verb.equals("dar") && !verb.equals("tirar")) {
            out.add("&7Verbo de admin desconhecido: " + verb);
            return out;
        }
        if (parts.length < 4) {
            out.add("&7Uso: hearts admin " + verb + " <jogador> <kind>");
            return out;
        }
        Player target = Bukkit.getPlayerExact(parts[2]);
        if (target == null) {
            out.add("&7" + parts[2] + " não está online.");
            return out;
        }
        Heart h = catalog.get(parts[3].toLowerCase(Locale.ROOT));
        if (h == null) {
            out.add("&cEsse coração não existe.");
            return out;
        }
        if (verb.equals("dar")) {
            assignHeart(target, h);
            out.add("&a" + plain(h.name()) + "&a entregue a " + target.getName() + "&a.");
            return out;
        }
        if (!revokeHeart(target, h)) {
            out.add("&7" + target.getName() + " não tem " + plain(h.name()) + "&7.");
            return out;
        }
        out.add("&7" + plain(h.name()) + "&7 removido de " + target.getName() + "&7.");
        return out;
    }

    /** Mensagem para o servidor inteiro — conquista e doação. */
    void announce(String miniMessage) {
        Bukkit.getServer().sendMessage(Catalog.MM.deserialize(miniMessage));
    }

    /**
     * "Este coração já é de outra pessoa" — uma vez por kind por sessão.
     *
     * <p>Antes era action bar em toda morte; no early game (o mapa é o mesmo
     * zumbi, o mesmo esqueleto) virava spam silencioso que o jogador decorava
     * sem ler. Agora a primeira vez vai também no chat, com o motivo e a saída,
     * e as seguintes ficam em silêncio — a coleção continua mostrando o dono.
     */
    private void noticeOwned(Player p, Heart h, UUID owner) {
        if (!ownerNotices.add(p.getUniqueId() + "|" + h.kind())) {
            return;
        }
        String name = Bukkit.getOfflinePlayer(owner).getName();
        if (name == null) {
            name = owner.toString().substring(0, 8);
        }
        p.sendMessage(Catalog.MM.deserialize("<red>O " + h.name() + " <red>já é de <white>"
                + name + "<red>. <gray>Só se toma matando o dono."));
        p.sendActionBar(Catalog.MM.deserialize("<red>Já tem dono: " + h.name()));
    }

    /** Ato de admin: entrega o coração, tomando-o de quem tinha. */
    void assignHeart(Player p, Heart h) {
        UUID previous = store.assign(h.kind(), p.getUniqueId());
        heartAcquired(h.kind());
        reconcileSeals(p.getUniqueId());
        applyState(p);
        if (previous != null && !previous.equals(p.getUniqueId())) {
            reconcileSeals(previous);
            Player old = Bukkit.getPlayer(previous);
            if (old != null) {
                applyState(old);
                old.sendMessage(Catalog.MM.deserialize(
                        "<red>Você perdeu o " + h.name() + "<red>."));
            }
        }
        celebrate(p, List.of(h));
    }

    /**
     * Ato de admin: tira UM coração do jogador.
     *
     * @return {@code false} se o jogador não era o dono dele
     */
    boolean revokeHeart(Player p, Heart h) {
        if (!store.revoke(p.getUniqueId(), h.kind())) {
            return false;
        }
        reconcileSeals(p.getUniqueId());
        applyState(p);
        p.sendMessage(Catalog.MM.deserialize(
                "<gray>− " + h.name() + " <dark_gray>saiu do seu peito."));
        return true;
    }

    /**
     * Ato de admin: tira TODOS os corações do jogador.
     *
     * @return quantos corações foram removidos
     */
    int revokeAllHearts(Player p) {
        int count = store.ownedBy(p.getUniqueId()).size();
        store.revokeAll(p.getUniqueId());
        reconcileSeals(p.getUniqueId());
        applyState(p);
        if (count > 0) {
            p.sendMessage(Catalog.MM.deserialize(
                    "<gray>− <white>" + count + "<gray> corações saíram do seu peito."));
        }
        return count;
    }

    /** Quantos corações (kinds) o jogador possui, ativos e selados. */
    int ownedCount(UUID id) {
        return store.ownedBy(id).size();
    }

    /**
     * Os corações que VALEM: no máximo o teto. Os demais estão selados.
     *
     * <p>Sem registro de selo (coleção dentro do teto, ou servidor sem teto) a
     * resposta é a posse inteira. Com registro, a escolha do jogador manda; o
     * que ele doou/roubou desde então é descartado e o resto é completado pela
     * ordem determinística.
     */
    List<String> activeKinds(UUID id) {
        Set<String> owned = store.ownedBy(id);
        int cap = rules == null ? 0 : rules.maxHearts;
        if (cap <= 0 || owned.size() <= cap) {
            return new ArrayList<>(owned);
        }
        List<String> chosen = sealActive.get(id);
        return Rules.activeSet(owned, chosen, cap, this::sealValue, this::sealOrder);
    }

    /** O complemento de {@link #activeKinds(UUID)}. */
    List<String> sealedKinds(UUID id) {
        List<String> active = activeKinds(id);
        List<String> sealed = new ArrayList<>();
        for (String kind : store.ownedBy(id)) {
            if (!active.contains(kind)) {
                sealed.add(kind);
            }
        }
        return sealed;
    }

    private int sealValue(String kind) {
        Heart h = catalog.get(kind);
        return h == null ? 0 : h.hearts();
    }

    private int sealOrder(String kind) {
        int index = 0;
        for (Heart h : catalog.all()) {
            if (h.kind().equals(kind)) {
                return index;
            }
            index++;
        }
        return Integer.MAX_VALUE;
    }

    /** Prazo do selo deste jogador (0 = sem selo ativo). */
    long sealUntil(UUID id) {
        return sealDeadline.getOrDefault(id, 0L);
    }

    /** O jogador já está no teto de posse? Selado conta: ele precisa reduzir. */
    boolean atCap(UUID id) {
        return rules != null && rules.capReached(ownedCount(id));
    }

    /** Preço de reconquista do kind (1,0 = normal). */
    double priceOf(String kind) {
        return prices.getOrDefault(kind, 1.0);
    }

    private static boolean isKill(Heart h) {
        return h != null && h.acquire() != null
                && (Heart.Acquire.MOB_KILL.equals(h.acquire().type())
                        || Heart.Acquire.ENCOUNTER.equals(h.acquire().type()));
    }

    /** HE5: quantos abates/crafts este coração pede agora. */
    int requiredCount(Heart h) {
        if (h == null || h.acquire() == null) {
            return 1;
        }
        if (h.acquire().encounter()) {
            return 1;
        }
        return Rules.requiredCount(h.acquire().count(), isKill(h), priceOf(h.kind()));
    }

    /**
     * HE3: morte sem assassino pode custar 1 coração.
     *
     * <p>A chance cresce com o tamanho da coleção — quem acumula tem mais a
     * perder — e nunca tira o último. O coração volta ao pool e fica mais caro
     * (HE5) para quem quiser reconquistar.
     */
    void naturalDeath(Player victim) {
        if (rules == null || !rules.naturalLoss) {
            return;
        }
        int owned = ownedCount(victim.getUniqueId());
        double chance = rules.naturalChance(owned);
        if (chance <= 0 || ThreadLocalRandom.current().nextDouble() >= chance) {
            return;
        }
        List<String> kinds = new ArrayList<>(activeKinds(victim.getUniqueId()));
        if (kinds.isEmpty()) {
            return;
        }
        java.util.Collections.shuffle(kinds);
        String kind = kinds.get(0);
        Heart h = catalog.get(kind);
        if (store.release(kind) == null) {
            return;
        }
        double price = heartReleased(kind);
        reconcileSeals(victim.getUniqueId());
        applyState(victim);
        String name = h == null ? kind : h.name();
        victim.sendMessage(Catalog.MM.deserialize(
                "<red>Você perdeu " + name + " <red>para a morte. <gray>Ele voltou ao pool."));
        announce("<white>" + victim.getName() + " <red>perdeu " + name
                + " <red>para a morte<gray> — voltou ao pool"
                + (price > 1.0
                        ? " e agora custa <white>+" + percent(price) + "<gray> mais caro."
                        : "."));
    }

    /**
     * HE5: um coração voltou ao pool. Só conquista por abate encarece; craft
     * não muda (decisão do dono: o craft nunca fica mais difícil).
     *
     * @return o preço novo (1,0 quando não se aplica)
     */
    private double heartReleased(String kind) {
        Heart h = catalog.get(kind);
        if (!rules.priceEnabled || !isKill(h)) {
            return 1.0;
        }
        double before = priceOf(kind);
        double after = Rules.nextPrice(before, rules.priceStep, rules.priceCap);
        if (after > before) {
            prices.put(kind, after);
            savePricesAsync();
        }
        return after;
    }

    /** HE5: alguém reconquistou o coração — a multa é paga uma vez. */
    private void heartAcquired(String kind) {
        if (!rules.priceEnabled || !rules.priceResetOnAcquire) {
            return;
        }
        Double previous = prices.remove(kind);
        if (previous == null) {
            return;
        }
        savePricesAsync();
        Heart h = catalog.get(kind);
        String name = h == null ? kind : h.name();
        announce("<white>" + name + " <gray>reconquistado — o preço voltou ao normal.");
    }

    private void loadPrices() {
        prices.clear();
        File file = new File(getDataFolder(), "prices.yml");
        if (!file.exists()) {
            return;
        }
        YamlConfiguration yaml = YamlConfiguration.loadConfiguration(file);
        for (String kind : yaml.getKeys(false)) {
            double value = yaml.getDouble(kind, 1.0);
            if (value > 1.0) {
                prices.put(kind, Math.min(value, rules.priceCap));
            }
        }
    }

    private void savePricesAsync() {
        // Vários corações podem voltar no mesmo sweep. Sem coalescer, cada um
        // agenda um save inteiro e a última tarefa a terminar pode ser a que
        // tinha o mapa menor. Uma gravação por segundo resolve.
        if (!priceSavePending.compareAndSet(false, true)) {
            return;
        }
        Bukkit.getScheduler().runTaskLaterAsynchronously(this, () -> {
            priceSavePending.set(false);
            savePricesNow();
        }, 20L);
    }

    /** Grava só o que passa de 1,0 — o resto é o padrão e não precisa de linha. */
    void savePricesNow() {
        try {
            File file = new File(getDataFolder(), "prices.yml");
            YamlConfiguration yaml = new YamlConfiguration();
            for (Map.Entry<String, Double> entry : prices.entrySet()) {
                Double value = entry.getValue();
                if (value != null && value > 1.0) {
                    yaml.set(entry.getKey(), value);
                }
            }
            file.getParentFile().mkdirs();
            yaml.save(file);
        } catch (IOException e) {
            getLogger().warning("falha ao gravar prices.yml: " + e.getMessage());
        }
    }

    /**
     * HE2 (normalização única): ninguém USA mais que o teto.
     *
     * <p>A recusa em aquisição vale daqui pra frente; esta varredura resolve o
     * passado. Com o selo ligado, o excedente NÃO é apagado: ele fica na
     * coleção, inerte (sem vida, passivas ou habilidades), com um prazo de
     * {@code seal.days} dias para o dono reduzir — doar, vender, negociar.
     *
     * <p>O prazo é do jogador, não do kind: alternar quais corações ficam ativos
     * NÃO reinicia a contagem. Quando ele vence, o que continuar selado volta ao
     * pool e entra na regra de preço (HE5), como qualquer coração devolvido.
     *
     * <p>Com {@code seal.enabled: false} o comportamento é o antigo: o excedente
     * vai direto para o pool.
     */
    private void normalizeHearts() {
        int cap = rules == null ? 0 : rules.maxHearts;
        if (cap <= 0) {
            return;
        }

        Map<UUID, List<String>> byOwner = new java.util.HashMap<>();
        for (Map.Entry<String, UUID> entry : store.allOwners().entrySet()) {
            byOwner.computeIfAbsent(entry.getValue(), k -> new ArrayList<>())
                    .add(entry.getKey());
        }
        if (byOwner.isEmpty()) {
            return;
        }

        if (!rules.sealEnabled) {
            normalizeByRelease(cap, byOwner);
            return;
        }

        long now = System.currentTimeMillis();
        int affected = 0;
        int sealedTotal = 0;
        List<String> summary = new ArrayList<>();
        for (Map.Entry<UUID, List<String>> entry : byOwner.entrySet()) {
            UUID id = entry.getKey();
            List<String> kinds = entry.getValue();
            if (kinds.size() <= cap) {
                sealActive.remove(id);
                sealDeadline.remove(id);
                continue;
            }
            List<String> active = Rules.activeSet(kinds, sealActive.get(id), cap,
                    this::sealValue, this::sealOrder);
            sealActive.put(id, active);
            // Prazo existente é preservado: um restart não dá 3 dias novos.
            long deadline = sealDeadline.computeIfAbsent(id,
                    k -> Rules.sealDeadline(now, rules.sealDays));
            List<String> sealed = new ArrayList<>();
            for (String kind : kinds) {
                if (!active.contains(kind)) {
                    sealed.add(kind);
                }
            }
            affected++;
            sealedTotal += sealed.size();
            OfflinePlayer owner = Bukkit.getOfflinePlayer(id);
            String name = nameOf(owner);
            summary.add(name + " " + kinds.size() + "→" + active.size() + " ativo(s) + "
                    + sealed.size() + " selado(s)");

            String personal = "<gray>Normalização do teto: você tem <white>" + kinds.size()
                    + "<gray> corações. <white>" + active.size()
                    + "<gray> seguem <green>ativos<gray> e <white>" + sealed.size()
                    + "<gray> ficaram <yellow>selados<gray> (não contam vida nem efeitos). "
                    + "Reduza a coleção até <white>" + formatDay(deadline)
                    + "<gray>: o que sobrar selado volta ao pool e custa mais caro para "
                    + "reconquistar. Você pode alternar ativo/selado sem reiniciar o prazo.";
            Player online = Bukkit.getPlayer(id);
            if (online != null) {
                applyState(online);
                online.sendMessage(Catalog.MM.deserialize(personal));
            } else {
                sealNotices.computeIfAbsent(id, k -> new ArrayList<>()).add(personal);
            }
        }

        if (affected == 0) {
            saveSealsNow();
            return;
        }

        long firstDeadline = 0;
        for (UUID id : sealDeadline.keySet()) {
            firstDeadline = firstDeadline == 0 ? sealUntil(id) : Math.min(firstDeadline, sealUntil(id));
        }
        normalizationNotice = "<gray>Normalização do teto: agora cada jogador usa no máximo <white>"
                + cap + " corações<gray>. <white>" + affected + " jogador(es)<gray> estão acima: "
                + String.join("; ", summary)
                + "<gray>. O excedente ficou <yellow>selado<gray> até <white>"
                + formatDay(firstDeadline) + "<gray> — depois volta ao pool."
                + " Todos podem alternar ativo/selado sem reiniciar o prazo.";
        getLogger().info("selo do teto (" + cap + "): " + affected + " jogador(es), "
                + sealedTotal + " coração(es) selado(s) — " + String.join("; ", summary));
        for (Player p : Bukkit.getOnlinePlayers()) {
            p.sendMessage(Catalog.MM.deserialize(normalizationNotice));
            normalizationSeen.add(p.getUniqueId());
        }
        // Garante que o banco/API já tem o estado normalizado antes dos joins.
        store.flush();
        saveSealsNow();
    }

    /**
     * Caminho antigo (selo desligado): o excedente volta ao pool na hora.
     *
     * <p>Mantido porque é a válvula de escape: se o selo der problema em
     * produção, {@code seal.enabled: false} volta ao comportamento aprovado sem
     * trocar o jar.
     */
    private void normalizeByRelease(int cap, Map<UUID, List<String>> byOwner) {
        int affected = 0;
        int released = 0;
        int repriced = 0;
        List<String> summary = new ArrayList<>();
        for (Map.Entry<UUID, List<String>> entry : byOwner.entrySet()) {
            List<String> kinds = entry.getValue();
            if (kinds.size() <= cap) {
                continue;
            }
            int before = kinds.size();
            List<String> ordered = Rules.normalizeOrder(kinds,
                    this::sealValue, this::sealOrder);
            List<String> drop = ordered.subList(Math.min(cap, ordered.size()), ordered.size());
            List<String> droppedNames = new ArrayList<>();
            for (String kind : drop) {
                if (store.release(kind) == null) {
                    continue;
                }
                released++;
                if (heartReleased(kind) > 1.0) {
                    repriced++;
                }
                Heart h = catalog.get(kind);
                droppedNames.add(h == null ? kind : plain(h.name()));
            }
            if (droppedNames.isEmpty()) {
                continue;
            }
            affected++;
            OfflinePlayer owner = Bukkit.getOfflinePlayer(entry.getKey());
            String name = nameOf(owner);
            summary.add(name + " " + before + "→" + cap);
            String personal = "<gray>Normalização do teto: você tinha <white>" + before
                    + "<gray> corações e agora tem <white>" + cap
                    + "<gray>. Voltaram ao pool: <white>"
                    + String.join(", ", droppedNames) + "<gray>.";
            Player online = Bukkit.getPlayer(entry.getKey());
            if (online != null) {
                applyState(online);
                online.sendMessage(Catalog.MM.deserialize(personal));
            } else {
                sealNotices.computeIfAbsent(entry.getKey(), k -> new ArrayList<>()).add(personal);
            }
        }
        if (affected == 0) {
            return;
        }
        normalizationNotice = "<gray>Normalização do teto: agora cada jogador pode ter no máximo <white>"
                + cap + " corações<gray>. <white>" + affected + " jogador(es)<gray> estavam acima e <white>"
                + released + " coração(es)<gray> voltaram ao pool"
                + (repriced > 0
                        ? " <gray>(" + repriced + " ficaram <white>+20%<gray> mais caros)"
                        : "")
                + ": " + String.join("; ", summary) + ".";
        getLogger().info("normalização do teto (" + cap + "): " + affected
                + " jogador(es), " + released + " coração(es) liberado(s), "
                + repriced + " reajustado(s) — " + String.join("; ", summary));
        for (Player p : Bukkit.getOnlinePlayers()) {
            p.sendMessage(Catalog.MM.deserialize(normalizationNotice));
            normalizationSeen.add(p.getUniqueId());
        }
        store.flush();
    }

    /**
     * Rearruma o selo depois de qualquer mudança de posse (doação, roubo,
     * morte, admin). Se o jogador voltou para dentro do teto, o selo acaba —
     * não sobra prazo pendente para uma dívida que não existe mais.
     */
    void reconcileSeals(UUID id) {
        if (rules == null || rules.maxHearts <= 0) {
            return;
        }
        List<String> owned = new ArrayList<>(store.ownedBy(id));
        if (owned.size() <= rules.maxHearts) {
            if (sealActive.remove(id) != null || sealDeadline.remove(id) != null) {
                saveSealsAsync();
            }
            return;
        }
        List<String> active = Rules.activeSet(owned, sealActive.get(id), rules.maxHearts,
                this::sealValue, this::sealOrder);
        sealActive.put(id, active);
        sealDeadline.computeIfAbsent(id,
                k -> Rules.sealDeadline(System.currentTimeMillis(), rules.sealDays));
        saveSealsAsync();
    }

    /** Data (dia, sem hora) do vencimento — o placar não vira cronômetro. */
    private static String formatDay(long epochMs) {
        return java.time.Instant.ofEpochMilli(epochMs)
                .atZone(java.time.ZoneId.systemDefault())
                .format(java.time.format.DateTimeFormatter.ofPattern("dd/MM"));
    }

    /**
     * O prazo do selo venceu: o que continuar selado volta ao pool.
     *
     * <p>É o que obriga a reduzir a coleção. O aviso é global: o servidor todo
     * vê o excedente voltar, igual ao roubo e à morte natural.
     */
    void sweepSeals() {
        if (rules == null || rules.maxHearts <= 0) {
            return;
        }
        long now = System.currentTimeMillis();
        List<UUID> expired = new ArrayList<>();
        for (UUID id : sealDeadline.keySet()) {
            if (Rules.sealExpired(sealUntil(id), now)) {
                expired.add(id);
            }
        }
        for (UUID id : expired) {
            List<String> sealed = sealedKinds(id);
            List<String> names = new ArrayList<>();
            for (String kind : sealed) {
                if (store.release(kind) == null) {
                    continue;
                }
                heartReleased(kind);
                Heart h = catalog.get(kind);
                names.add(h == null ? kind : plain(h.name()));
            }
            sealDeadline.remove(id);
            sealActive.remove(id);
            saveSealsAsync();
            if (names.isEmpty()) {
                continue;
            }
            OfflinePlayer owner = Bukkit.getOfflinePlayer(id);
            String name = nameOf(owner);
            String personal = "<gray>O prazo dos seus corações selados venceu. Voltaram ao pool: "
                    + "<white>" + String.join(", ", names)
                    + "<gray>. Eles custam mais caro para reconquistar.";
            Player online = Bukkit.getPlayer(id);
            if (online != null) {
                applyState(online);
                online.sendMessage(Catalog.MM.deserialize(personal));
            } else {
                sealNotices.computeIfAbsent(id, k -> new ArrayList<>()).add(personal);
            }
            announce("<white>" + name + " <gray>não reduziu a coleção a tempo — <white>"
                    + names.size() + " coração(es) selado(s)<gray> voltaram ao pool: <white>"
                    + String.join(", ", names) + "<gray>.");
        }
    }

    // ---------------------------------------------------------------- selo (arquivo)

    private void loadSeals() {
        sealDeadline.clear();
        sealActive.clear();
        File file = new File(getDataFolder(), "sealed.yml");
        if (!file.exists()) {
            return;
        }
        YamlConfiguration yaml = YamlConfiguration.loadConfiguration(file);
        for (String key : yaml.getKeys(false)) {
            UUID id;
            try {
                id = UUID.fromString(key);
            } catch (RuntimeException e) {
                continue;
            }
            long deadline = yaml.getLong(key + ".deadline", 0L);
            List<String> active = new ArrayList<>(yaml.getStringList(key + ".active"));
            if (deadline > 0) {
                sealDeadline.put(id, deadline);
            }
            if (!active.isEmpty()) {
                sealActive.put(id, active);
            }
        }
    }

    private final java.util.concurrent.atomic.AtomicBoolean sealSavePending =
            new java.util.concurrent.atomic.AtomicBoolean();

    private void saveSealsAsync() {
        if (!sealSavePending.compareAndSet(false, true)) {
            return;
        }
        Bukkit.getScheduler().runTaskLaterAsynchronously(this, () -> {
            sealSavePending.set(false);
            saveSealsNow();
        }, 20L);
    }

    void saveSealsNow() {
        try {
            File file = new File(getDataFolder(), "sealed.yml");
            YamlConfiguration yaml = new YamlConfiguration();
            Set<UUID> ids = new java.util.LinkedHashSet<>(sealDeadline.keySet());
            ids.addAll(sealActive.keySet());
            for (UUID id : ids) {
                yaml.set(id + ".deadline", sealUntil(id));
                List<String> active = sealActive.get(id);
                yaml.set(id + ".active", active == null ? List.of() : active);
            }
            file.getParentFile().mkdirs();
            yaml.save(file);
        } catch (IOException e) {
            getLogger().warning("falha ao gravar sealed.yml: " + e.getMessage());
        }
    }

    private final java.util.concurrent.atomic.AtomicBoolean shinySavePending =
            new java.util.concurrent.atomic.AtomicBoolean();

    private void loadShiny() {
        shinyKinds.clear();
        File file = new File(getDataFolder(), "shiny.yml");
        if (!file.exists()) {
            return;
        }
        YamlConfiguration yaml = YamlConfiguration.loadConfiguration(file);
        for (String kind : yaml.getStringList("shiny")) {
            if (kind != null && !kind.isBlank()) {
                shinyKinds.add(kind.toLowerCase(Locale.ROOT));
            }
        }
    }

    private void saveShinyAsync() {
        if (!shinySavePending.compareAndSet(false, true)) {
            return;
        }
        Bukkit.getScheduler().runTaskLaterAsynchronously(this, () -> {
            shinySavePending.set(false);
            saveShinyNow();
        }, 20L);
    }

    void saveShinyNow() {
        try {
            File file = new File(getDataFolder(), "shiny.yml");
            YamlConfiguration yaml = new YamlConfiguration();
            yaml.set("shiny", new ArrayList<>(shinyKinds));
            file.getParentFile().mkdirs();
            yaml.save(file);
        } catch (IOException e) {
            getLogger().warning("falha ao gravar shiny.yml: " + e.getMessage());
        }
    }


    /**
     * HE4 + HE8: varredura de inatividade e placar de risco.
     *
     * <p>A varredura roda no intervalo de {@code inactivity.check-minutes}
     * (padrão 60). O placar só vai ao chat no intervalo de
     * {@code board.interval-minutes} (padrão 60) e nunca repete a mesma lista.
     */
    void startSweeps() {
        if (rules == null) {
            return;
        }
        long checkTicks = Math.max(1, getConfig().getInt("inactivity.check-minutes", 60))
                * 60L * 20L;
        // Primeira varredura um minuto depois do boot: espera os joins e o
        // `getLastSeen()` assentar antes de soltar coração de alguém.
        Bukkit.getScheduler().runTaskLater(this, this::sweepInactivity, 20L * 60L);
        Bukkit.getScheduler().runTaskTimer(this, this::sweepInactivity, checkTicks, checkTicks);
        // O prazo do selo é em dias; o mesmo relógio da inatividade serve.
        Bukkit.getScheduler().runTaskLater(this, this::sweepSeals, 20L * 60L);
        Bukkit.getScheduler().runTaskTimer(this, this::sweepSeals, checkTicks, checkTicks);
    }

    /**
     * HE4: solta os corações de quem está offline há N dias.
     *
     * <p>Usa {@link OfflinePlayer#getLastSeen()} do Paper — sem tabela nova. Quem
     * está online nunca perde; quem nunca entrou (lastSeen 0) não é punido.
     */
    void sweepInactivity() {
        if (rules == null || !rules.inactivityEnabled || rules.inactivityDays <= 0) {
            return;
        }
        long cutoff = System.currentTimeMillis() - rules.inactivityDays * Rules.DAY_MS;
        // "Para perder" = já entrou na última parte da janela (por padrão, 1 dia
        // antes do corte). Listar todo mundo que deslogou ontem seria ruído.
        long riskCutoff = System.currentTimeMillis()
                - Math.max(0, rules.inactivityDays - 1) * Rules.DAY_MS;
        Map<UUID, List<String>> byOwner = new java.util.HashMap<>();
        for (Map.Entry<String, UUID> entry : store.allOwners().entrySet()) {
            byOwner.computeIfAbsent(entry.getValue(), k -> new ArrayList<>())
                    .add(entry.getKey());
        }

        Set<UUID> risk = new java.util.LinkedHashSet<>();
        List<String> releasedNames = new ArrayList<>();
        for (Map.Entry<UUID, List<String>> entry : byOwner.entrySet()) {
            UUID id = entry.getKey();
            if (Bukkit.getPlayer(id) != null) {
                continue; // online nunca perde
            }
            OfflinePlayer offline = Bukkit.getOfflinePlayer(id);
            long lastSeen = offline.getLastSeen();
            if (lastSeen <= 0) {
                continue; // sem dado: não pune
            }
            if (lastSeen > cutoff) {
                if (lastSeen <= riskCutoff) {
                    risk.add(id);
                }
                continue;
            }
            int released = 0;
            for (String kind : entry.getValue()) {
                if (store.release(kind) != null) {
                    heartReleased(kind);
                    released++;
                }
            }
            if (released > 0) {
                sealActive.remove(id);
                sealDeadline.remove(id);
                releasedNames.add(nameOf(offline) + " (" + released + ")");
            }
        }

        atRisk.clear();
        atRisk.addAll(risk);

        if (!releasedNames.isEmpty()) {
            announce("<gray>Inatividade: <white>" + rules.inactivityDays
                    + " dias <gray>offline — corações voltaram ao pool: <white>"
                    + String.join(", ", releasedNames)
                    + "<gray>. Eles custam mais caro para reconquistar.");
        }

        if (rules.boardEnabled) {
            long every = Math.max(0, rules.boardIntervalMinutes) * 60_000L;
            long now = System.currentTimeMillis();
            if (every == 0 || now - lastBoardAt >= every) {
                lastBoardAt = now;
                announceRiskBoard();
            }
        }
    }

    /**
     * HE8: lista quem está para perder, SEM tempo exato.
     *
     * <p>Sem horário de propósito: o placar informa o risco, não entrega um
     * cronômetro para o jogador calcular quando voltar.
     */
    private void announceRiskBoard() {
        if (atRisk.isEmpty()) {
            return;
        }
        List<String> names = new ArrayList<>();
        for (UUID id : atRisk) {
            names.add(nameOf(Bukkit.getOfflinePlayer(id)));
        }
        names.sort(String.CASE_INSENSITIVE_ORDER);
        String line = String.join(", ", names);
        if (line.equals(lastRiskLine)) {
            return;
        }
        lastRiskLine = line;
        announce("<gray>Em risco de perder os corações por inatividade: <white>"
                + line + "<gray>. Entrem para manter a coleção.");
    }

    private static String nameOf(OfflinePlayer player) {
        String name = player.getName();
        return name != null ? name : player.getUniqueId().toString().substring(0, 8);
    }

    private static String percent(double multiplier) {
        return Math.round((multiplier - 1.0) * 100) + "%";
    }

    /** "1 em N" a partir de uma fração (0,0005 → 2000). */
    static String oneIn(double chance) {
        if (chance <= 0) {
            return "∞";
        }
        long n = Math.max(1, Math.round(1.0 / chance));
        return String.format(java.util.Locale.ROOT, "%,d", n).replace(',', '.');
    }

    // ---------------------------------------------------------------- celebração

    /**
     * O momento “FODA”: título, som e partículas.
     *
     * <p>O texto é o do catálogo; som e partícula são UM padrão para todos —
     * decisão do dono do servidor, para a celebração ser reconhecível.
     */
    void celebrate(Player p, List<Heart> hearts) {
        celebrate(p, hearts, false);
    }

    void celebrate(Player p, List<Heart> hearts, boolean shiny) {
        if (hearts.isEmpty()) {
            return;
        }
        String title = hearts.size() == 1
                ? (shiny
                        ? "<gradient:#ffd700:#fff3b0>✦ SHINY ✦</gradient>"
                        : "<gradient:#ff5f6d:#ffc371>" + hearts.get(0).name() + "</gradient>")
                : "<gradient:#ff5f6d:#ffc371>" + hearts.size() + " CORAÇÕES</gradient>";
        Component subtitle = Catalog.MM.deserialize(shiny
                ? "<gold>" + hearts.get(0).name() + "</gold> <gray>— variante rara"
                : "<gray>um novo coração pulsa em você");

        p.showTitle(Title.title(Catalog.MM.deserialize(title), subtitle,
                Title.Times.times(Duration.ofMillis(300), Duration.ofSeconds(2),
                        Duration.ofMillis(700))));
        p.playSound(p.getLocation(), Sound.UI_TOAST_CHALLENGE_COMPLETE, 1f, 1f);
        p.getWorld().spawnParticle(Particle.HEART, p.getLocation().add(0, 1, 0),
                40, 0.7, 1.0, 0.7, 0);
        if (shiny) {
            p.getWorld().spawnParticle(Particle.END_ROD, p.getLocation().add(0, 1, 0),
                    30, 0.5, 0.8, 0.5, 0.02);
        }

        for (Heart h : hearts) {
            p.sendMessage(Catalog.MM.deserialize(
                    "<gray>+ <white>" + (h.hearts() * 2) + " HP <dark_gray>— <reset>" + h.name()
                            + (shiny ? " <gold>✦</gold>" : "")));
        }
    }

    // ---------------------------------------------------------------- ciclo de vida

    private final class Lifecycle implements Listener {

        @EventHandler
        public void onJoin(PlayerJoinEvent e) {
            Player p = e.getPlayer();
            store.loadProgress(p.getUniqueId());

            // Aviso da normalização do teto: todos veem uma vez; quem estava
            // acima recebe o resumo pessoal do que voltou ao pool.
            String notice = normalizationNotice;
            if (notice != null && normalizationSeen.add(p.getUniqueId())) {
                p.sendMessage(Catalog.MM.deserialize(notice));
            }
            String personal = normalizationByOwner.remove(p.getUniqueId());
            if (personal != null) {
                p.sendMessage(Catalog.MM.deserialize(personal));
            }
            List<String> sealLines = sealNotices.remove(p.getUniqueId());
            if (sealLines != null) {
                for (String line : sealLines) {
                    p.sendMessage(Catalog.MM.deserialize(line));
                }
            }

            // Receitas no livro da bancada: o `addRecipe` do boot só registra no
            // servidor; quem vê no livro é a lista de descobertas do jogador.
            recipes.discover(p);
            // Um tick depois: no join o jogador ainda carrega a vida do
            // playerdata, e mexer no max antes disso é sobrescrito.
            Bukkit.getScheduler().runTask(NdsHeartsPlugin.this, () -> applyState(p));
        }

        @EventHandler
        public void onRespawn(PlayerRespawnEvent e) {
            // HE9: spawn kill não tira vida nem dá hit grátis. A proteção começa
            // já no respawn; atacar encerra (ver CombatGuard).
            combat.grace(e.getPlayer());
            Bukkit.getScheduler().runTask(NdsHeartsPlugin.this, () -> applyState(e.getPlayer()));
        }

        @EventHandler
        public void onWorld(PlayerChangedWorldEvent e) {
            applyState(e.getPlayer());
        }

        @EventHandler
        public void onQuit(PlayerQuitEvent e) {
            // A posse fica; só o progresso em memória é liberado.
            store.forget(e.getPlayer().getUniqueId());
            cast.forget(e.getPlayer());
            passives.forget(e.getPlayer());
            combat.forget(e.getPlayer());
            // Aviso "já tem dono" é por sessão: no próximo login ele fala de novo.
            ownerNotices.removeIf(key -> key.startsWith(e.getPlayer().getUniqueId() + "|"));
        }
    }
}
