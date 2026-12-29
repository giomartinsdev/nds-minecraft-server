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
import java.util.concurrent.atomic.AtomicBoolean;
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
 * NDSHearts — hearts as OWNERSHIP, not as an item.
 *
 * <p>## The cycle
 *
 * <pre>
 * craft (or kill N mobs) -> the heart is yours (Postgres, one owner per kind)
 *   -> +2 HP per heart and passive effects, forever
 *   -> donate, or list the OWNERSHIP in the shop -> ownership changes owner
 *      (up to {@link Store#MAX_TRADES} trades; after that, only letting go)
 *   -> kill another player -> steals NOTHING
 *   -> die to mob/lava/fall -> may return 1 to the pool (never the last)
 * </pre>
 *
 * <p>## Why there is no item, equip GUI or craft
 *
 * Server owner's decision: "if the person has the heart, they have the heart".
 * Equipping/unequipping became a second layer for the player to forget, and the physical
 * item opened duplication and dropping on the ground. The collection is Postgres; the GUI only
 * SHOWS. The bonus is reapplied on join, respawn, world change and ownership
 * transfer.
 *
 * <p>## Why none of this uses advancements
 *
 * {@code advancements.disable-saving: true} is on in this server. An
 * advancement used as "already got it" would die on every restart and allow farming
 * a heart by killing the same mob.
 */
public final class NdsHeartsPlugin extends JavaPlugin {

    Catalog catalog;
    Store store;
    CastListener cast;
    PassiveListener passives;
    /** HE9: death anti-grief (respawn grace + "was I alone?"). */
    CombatGuard combat;
    HeartItems items;
    Recipes recipes;

    /** The PvP, risk, inactivity and price rules. They have safe defaults in code. */
    Rules rules;

    /** Central domain overrides from the API; empty means local config only. */
    private volatile Map<String, String> domainOverrides = Map.of();
    private DomainConfigClient domainClient;
    private final AtomicBoolean domainSyncing = new AtomicBoolean();

    /**
     * Reclaim price per kind (multiplier; absent = 1.0).
     *
     * <p>Persisted in {@code prices.yml} in the data folder: survives a restart without
     * touching Postgres/API. Only {@code mob_kill} hearts enter here.
     */
    private final Map<String, Double> prices = new ConcurrentHashMap<>();

    /** HE8: offline owners who have NOT lost yet — the "about to lose" board. */
    private final Set<UUID> atRisk = ConcurrentHashMap.newKeySet();

    /**
     * Seal of the excess: deadline (epoch ms; absent = no seal) and which kinds
     * remain ACTIVE.
     *
     * <p>Persisted in {@code sealed.yml}. The deadline belongs to the player, not the kind:
     * toggling active/sealed does not restart the count — that is what forces reducing the
     * collection instead of only swapping who stays on the chest.
     */
    private final Map<UUID, Long> sealDeadline = new ConcurrentHashMap<>();
    private final Map<UUID, List<String>> sealActive = new ConcurrentHashMap<>();

    /**
     * Kinds that have already come out shiny on some drop.
     *
     * <p>Shiny is cosmetic and global: the heart is unique on the server, so the
     * variant follows ownership. Persisted in {@code shiny.yml} (a plugin file, like prices and seals) — no
     * new API column needed.
     */
    private final Set<String> shinyKinds = ConcurrentHashMap.newKeySet();

    /** Seal notices for those who were offline when it was created/expired. */
    private final Map<UUID, List<String>> sealNotices = new ConcurrentHashMap<>();

    /** One-time cap normalization notice; each player sees it once on join. */
    private volatile String normalizationNotice;

    /** Who has already seen the normalization notice in this run. */
    private final Set<UUID> normalizationSeen = ConcurrentHashMap.newKeySet();

    /** Personal normalization summary, delivered when the affected player joins. */
    private final Map<UUID, String> normalizationByOwner = new ConcurrentHashMap<>();

    /** Avoids repeating the same risk board on every sweep. */
    private volatile String lastRiskLine = "";

    /** Instant of the last board announcement (to respect the interval). */
    private volatile long lastBoardAt;

    /** At most one price save per second (avoids save races). */
    private final AtomicBoolean priceSavePending = new AtomicBoolean();

    /** The public port, for NascerDoSol to open the GUI and give hearts. */
    private HeartsApi api;

    /**
     * Marker that "this JVM has already started NDSHearts once".
     *
     * <p>System property, on purpose: it belongs to the JVM, so it survives
     * `onDisable`/`onEnable` from `/plugman reload` — which replaces the classloader but
     * not the process — and disappears on a real restart. It is what separates
     * "boot" (normalizes the cap) from "reload" (does not touch ownership).
     */
    private static final String BOOT_MARKER = "nds.hearts.booted";

    /**
     * The PlaceholderAPI expansion registered in THIS load.
     *
     * <p>Kept so disable can unregister it. With {@code persist=true}
     * it is not removed automatically — and on {@code /plugman reload} the old one
     * would keep answering from the dead classloader, while the new one could not
     * register the same identifier.
     */
    private HeartsExpansion expansion;

    /** Health modifier: one, reapplied; never added twice. */
    private final NamespacedKey healthKey = new NamespacedKey(this, "hearts");

    /**
     * Infinite passives that THIS plugin applied.
     *
     * <p>Used for reload: a passive removed from `config.yml` is no longer
     * in the new catalog, but remains on the player. The union with this set in
     * {@link #applyState} is what allows removing it. It is also what disable uses
     * to avoid leaving an eternal buff when the jar goes offline.
     */
    private final Set<PotionEffectType> appliedPassives = ConcurrentHashMap.newKeySet();

    /**
     * "kind already has an owner" that the player has already seen this session.
     *
     * <p>In the early game the map is the same: killing 25 zombies with the Zombie Heart
     * already in another hand would yield 25 identical action bars. Warns once per kind per
     * session; the GUI keeps showing the owner for anyone who wants to remember.
     */
    private final Set<String> ownerNotices = ConcurrentHashMap.newKeySet();

    /** The public contract. {@code null} only if the plugin has not started yet. */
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

        domainClient = buildDomainClient();
        rules = Rules.of(getConfig(), domainOverrides);
        loadPrices();
        loadSeals();
        loadShiny();

        // `normalizeHearts()` seals/returns what exceeds the cap — it is a
        // BOOT operation, not reload. `/plugman reload` calls this onEnable again,
        // and running normalization here would seal hearts of those above the
        // cap just because the jar was swapped (for example, right after downloading
        // `pvp.max-hearts` no config).
        //
        // The marker is a system property: it survives the classloader (it belongs to the JVM) and
        // dies on a real restart. First enable of the JVM = boot = normalize;
        // any later enable = reload = skip.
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

        // TAB reads `%ndshearts_count%`; without PlaceholderAPI the plugin continues
        // normally, only the scoreboard line has nowhere to read from.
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
        startDomainSync();

        getLogger().info("NDSHearts pronto: " + catalog.all().size() + " corações no catálogo");
    }

    @Override
    public void onDisable() {
        // What needs to go to disk BEFORE anything dies. Prices and
        // seals are files of this plugin; ownership is the Store flush.
        savePricesNow();
        saveSealsNow();
        saveShinyNow();

        // Cancels tasks BEFORE closing the Store: an in-flight sweep
        // cannot try to schedule a write on an executor already shut down.
        getServer().getScheduler().cancelTasks(this);

        if (store != null) {
            // close = flush + shutdown of both executors (writer/loader). Without
            // shutdown, each reload would leave threads from the old load alive.
            store.close();
        }

        // Closes only THIS plugin's screens: NascerDoSol's backpack and chest are not
        // ours, and closing everyone's inventory on reload would be a
        // visible side effect. Bonuses also leave here: a disabled jar does not
        // leave max health or an infinite passive on the player.
        for (Player p : Bukkit.getOnlinePlayers()) {
            clearState(p);
            var holder = p.getOpenInventory().getTopInventory().getHolder();
            if (holder instanceof CollectionGui.Holder
                    || holder instanceof CollectionGui.TransferHolder
                    || holder instanceof AdminHeartsGui.Holder) {
                p.closeInventory();
            }
        }

        // Recipes do not disappear by themselves when the jar disables: the table is the
        // server's. Without this, a disabled NDSHearts would leave craftable
        // recipes that UseListener no longer knows.
        if (recipes != null) {
            recipes.unregisterAll();
        }

        // `persist=true` keeps the expansion registered; on reload it must
        // leave so the new one can enter with the same identifier.
        if (expansion != null) {
            try {
                expansion.unregister();
            } catch (Throwable e) {
                // LinkageError included: PAPI down mid-session cannot
                // take down disable.
                getLogger().warning("não consegui desregistrar a expansão do PAPI: " + e);
            }
            expansion = null;
        }

        if (api != null) {
            getServer().getServicesManager().unregister(HeartsApi.class, api);
        }

        // Listeners: Paper removes the plugin's listeners on disable, but calling here is
        // cheap and makes the invariant explicit for the reload path.
        org.bukkit.event.HandlerList.unregisterAll(this);
    }

    /**
     * Re-reads {@code config.yml} (catalog, rules, prices, seals) without restarting.
     *
     * <p>## What changes immediately
     *
     * Catalog, max health, passives, recipes, reclaim price and seal
     * deadlines. Online players receive the new state immediately
     * ({@link #applyState}), without relogging.
     *
     * <p>## What does NOT run here
     *
     * {@link #normalizeHearts()} is a DESTRUCTIVE boot operation: it seals or
     * returns hearts from those over the cap. Running it on reload would change ownership
     * because of a YAML edit, so normalization remains boot-only. Lowering
     * {@code pvp.max-hearts} in production requires a restart (or an explicit
     * admin command), on purpose.
     *
     * <p>Sweeps are not rescheduled either: those already running read the
     * config on every run where it matters, and rescheduling would duplicate timers.
     */
    void reloadFromDisk() {
        savePricesNow();
        saveSealsNow();
        saveShinyNow();
        reloadConfig();
        catalog.load();
        rules = Rules.of(getConfig(), domainOverrides);
        loadPrices();
        loadSeals();
        loadShiny();
        if (recipes != null) {
            recipes.register(catalog);
        }
        for (Player p : Bukkit.getOnlinePlayers()) {
            applyState(p);
        }
        if (domainClient != null && domainClient.configured()) {
            Bukkit.getScheduler().runTaskAsynchronously(this, this::refreshDomainConfig);
        }
        getLogger().info("NDSHearts recarregado: " + catalog.all().size()
                + " corações no catálogo");
    }

    // ------------------------------------------------------------ domain sync

    /** Builds the domain-settings client, preferring domain-specific credentials. */
    private DomainConfigClient buildDomainClient() {
        String url = firstNonBlank(
                env("NDS_DOMAIN_API_URL"),
                env("NDS_HEARTS_API_URL"),
                getConfig().getString("domain.api-url", ""),
                getConfig().getString("storage.api-url", ""));
        String key = firstNonBlank(
                env("NDS_DOMAIN_API_KEY"),
                env("NDS_HEARTS_API_KEY"),
                getConfig().getString("domain.api-key", ""),
                getConfig().getString("storage.api-key", ""));
        int timeout = Math.max(1, getConfig().getInt("domain.timeout-seconds", 5));
        return new DomainConfigClient(url, key, timeout);
    }

    private static String env(String name) {
        String value = System.getenv(name);
        return value == null ? "" : value.trim();
    }

    private static String firstNonBlank(String... values) {
        for (String value : values) {
            if (value != null && !value.isBlank()) {
                return value.trim();
            }
        }
        return "";
    }

    /**
     * Starts the periodic domain-config read. The fetch blocks, so it always
     * runs off the tick thread and applies the result back on the main thread.
     */
    private void startDomainSync() {
        if (domainClient == null || !domainClient.configured()) {
            getLogger().info("Domínio central não configurado; usando regras locais do config.yml.");
            return;
        }
        Bukkit.getScheduler().runTaskAsynchronously(this, this::refreshDomainConfig);
        long ticks = Math.max(3, getConfig().getInt("domain-sync-seconds", 30)) * 20L;
        Bukkit.getScheduler().runTaskTimerAsynchronously(
                this, this::refreshDomainConfig, ticks, ticks);
    }

    private void refreshDomainConfig() {
        if (!isEnabled() || domainClient == null || !domainClient.configured()) {
            return;
        }
        if (!domainSyncing.compareAndSet(false, true)) {
            return;
        }
        try {
            Map<String, String> overrides = domainClient.fetchOverrides();
            Map<String, String> snapshot = Map.copyOf(overrides);
            if (!isEnabled()) {
                domainSyncing.set(false);
                return;
            }
            Bukkit.getScheduler().runTask(this, () -> {
                try {
                    applyDomainOverrides(snapshot);
                } finally {
                    domainSyncing.set(false);
                }
            });
        } catch (Exception e) {
            domainSyncing.set(false);
            if (isEnabled()) {
                getLogger().warning("não consegui ler a config de domínio da API: "
                        + e.getMessage());
            }
        }
    }

    /** Swaps the rule snapshot while keeping the local config as unset-row fallback. */
    private void applyDomainOverrides(Map<String, String> overrides) {
        if (overrides.equals(domainOverrides)) {
            return;
        }
        domainOverrides = overrides;
        rules = Rules.of(getConfig(), overrides);
        for (Player p : Bukkit.getOnlinePlayers()) {
            applyState(p);
        }
        getLogger().info("Regras de domínio atualizadas pela API ("
                + overrides.size() + " ajustes explícitos).");
    }

    // ---------------------------------------------------------------- state

    /**
     * Reapplies health and passives from current ownership.
     *
     * <p>Idempotent: removes THIS plugin's modifiers/passives and puts back
     * what the player owns. Called on join, respawn, world change and on every
     * ownership transfer — the four points where player state is
     * rebuilt by the server.
     */
    void applyState(Player p) {
        AttributeInstance max = p.getAttribute(Attribute.MAX_HEALTH);
        removeHealthModifiers(p);

        // Only the catalog's INFINITE passives are ours. Removing every effect
        // of the same type would erase a potion the player drank.
        //
        // The union with `appliedPassives` is what makes RELOAD clean up a passive
        // that left the config: the new catalog does not know it, but the player
        // still has it applied. The set keeps the history of the load (it is
        // small, one type per passive ever used), so a player who joins
        // after reload also loses the orphan effect.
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

        // 1 heart of health = 2 HP.
        if (max != null && hearts > 0) {
            max.addModifier(new AttributeModifier(healthKey, hearts * 2.0,
                    AttributeModifier.Operation.ADD_NUMBER));
        }

        // Lowering max cuts health immediately. Raising does NOT fill: the player keeps
        // the health they had, instead of getting free healing when rewarded.
        if (max != null && p.getHealth() > max.getValue()) {
            p.setHealth(max.getValue());
        }
    }

    /** Removes this plugin's health modifiers (the jar's own namespace). */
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

    /** Removes infinite passives of types that belong to this plugin. */
    private void removeInfinitePassives(Player p, Set<PotionEffectType> ours) {
        for (PotionEffect effect : new ArrayList<>(p.getActivePotionEffects())) {
            if (effect.getDuration() == PotionEffect.INFINITE_DURATION
                    && ours.contains(effect.getType())) {
                p.removePotionEffect(effect.getType());
            }
        }
    }

    /**
     * Returns the player to the state without this plugin's bonuses.
     *
     * <p>Only on disable: a disabled jar cannot keep giving max health and
     * eternal passive. Potion effects the player drank have finite duration
     * and do not enter here.
     */
    private void clearState(Player p) {
        removeHealthModifiers(p);
        removeInfinitePassives(p, appliedPassives);
    }

    // ---------------------------------------------------------------- ownership

    /** Does the player have any ACTIVE heart with the code ability {@code ability}? */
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
     * The player cannot receive this heart now (already has an owner or is at the
     * cap)? Warns when it makes sense and returns {@code true} so the caller
     * stops before consuming progress or rolling the chance.
     */
    private boolean acquisitionBlocked(Player p, Heart h, UUID id) {
        UUID owner = store.ownerOf(h.kind());
        if (owner != null) {
            if (!owner.equals(id)) {
                noticeOwned(p, h, owner);
            }
            return true;
        }
        if (atCap(id)) {
            p.sendActionBar(Catalog.MM.deserialize(
                    "<red>Teto de " + rules.maxHearts + " corações atingido."));
            return true;
        }
        return false;
    }

    /**
     * Advances acquisition of a heart by mob death.
     *
     * <p>Only counts if the heart is FREE. If it already belongs to someone else, it
     * is not acquirable by PvE — the only way to take it is killing the owner.
     */
    void award(Player p, Heart h) {
        UUID id = p.getUniqueId();
        if (acquisitionBlocked(p, h, id)) {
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
     * Encounter model: each kill rolls a chance to grant ownership directly.
     *
     * <p>No item on the ground on purpose — ownership is granted immediately. This
     * maintains uniqueness (the second to kill does not receive) and closes the dupe/steal
     * that would exist with a physical drop.
     *
     * <p>Check order: owner → cap → chance. A heart already belonging to someone
     * else does not consume a roll; the "already has an owner" warning remains limited to once
     * per session.
     */
    void encounterAward(Player p, Heart h, boolean wild) {
        Heart.Acquire a = h.acquire();
        if (a == null || !a.encounter() || (!a.anySource() && !wild)) {
            return;
        }
        UUID id = p.getUniqueId();
        if (acquisitionBlocked(p, h, id)) {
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

    /** Rolls the shiny variant; if it lands, it is recorded forever for that kind. */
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

    /** Has this heart already come out shiny? Cosmetic and global (single ownership). */
    boolean isShiny(String kind) {
        return kind != null && shinyKinds.contains(kind);
    }

    /**
     * Passes a heart from one player to another, through the collection interface.
     *
     * <p>Only the owner can donate; the target must be online (the ownership of an
     * offline player would be invisible until they return). The heart remains
     * unique: it is the same {@code kind} changing owner.
     *
     * @return {@code false} if the donor no longer had the heart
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
     * Sells OWNERSHIP of a heart in the market.
     *
     * <p>Whoever clicks is the BUYER: the money already left their wallet in the API, and
     * this is the only end that can fail. Returning {@code false} is the signal for
     * the menu to refund the sale ({@code sale_id}); that is why refusal is NEVER
     * silent, and the seller may be offline (ownership does not need them).
     *
     * @return {@code true} if ownership passed to the buyer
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
        // The seller lost ownership (and the bonus) even if offline: their
        // applyState happens on the next join, reading the table.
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
     * The portrait menu screens draw: catalog, ownership and the online
     * roster.
     *
     * <p>## Why a {@code Map} and not a record
     *
     * NascerDoSol reads this by REFLECTION, from another classloader: an own
     * type does not cross the boundary. {@code Map}/{@code List} and simple
     * values (String, Integer, Boolean) cross, and become JSON on the other side
     * without a second copy of the model.
     *
     * <p>## Why the text goes in PLAIN
     *
     * The name in YAML is MiniMessage (with gradients). The menu has its own palette and
     * colors the text on its own; if the jar sent the tags, the screen
     * would show raw markup. Here the color leaves, the text stays.
     */
    public Map<String, Object> heartsPortrait(Player viewer) {
        Map<String, Object> out = new LinkedHashMap<>();
        out.put("catalog", catalogRows());
        out.put("owned", new ArrayList<>(store.ownedBy(viewer.getUniqueId())));
        // Seal: 'owned' remains all ownership (it is what donation uses);
        // 'active'/'sealed' say what applies now. The menu paints sealed ones.
        out.put("active", new ArrayList<>(activeKinds(viewer.getUniqueId())));
        out.put("sealed", sealedKinds(viewer.getUniqueId()));
        out.put("bonus_hp", bonusHp(viewer.getUniqueId()));
        out.put("cap", rules == null ? 0 : rules.maxHearts);
        long until = sealUntil(viewer.getUniqueId());
        out.put("seal_until", until > 0 ? formatDay(until) : "");
        // Counter of owner TRADES per heart the player owns. The API
        // draws "Trocas: n/5" and refuses the sixth before issuing the line; the
        // real limit is applied here, in `store.trade`.
        Map<String, Integer> transfers = new LinkedHashMap<>();
        for (String kind : store.ownedBy(viewer.getUniqueId())) {
            transfers.put(kind, store.transfers(kind));
        }
        out.put("transfers", transfers);
        out.put("trade_max", Store.MAX_TRADES);
        // Handshake with the API: the "Vender na loja" and "Abrir mão" buttons only
        // appear when this jar knows how to apply `hearts vender` / `hearts
        // abrirmao`. An old jar hides the buttons instead of issuing a line
        // that nobody applies.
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
        // HE8: who is offline and can lose hearts to inactivity —
        // without saying for how long (the board does not become a countdown).
        out.put("at_risk", riskBoard());
        return out;
    }

    /** HE8: the risk board, ready for the Hearts tab of the menu. */
    public List<Map<String, Object>> riskBoard() {
        Map<UUID, Boolean> risk = new LinkedHashMap<>();
        for (UUID id : atRisk) {
            risk.put(id, false);
        }
        // Sealed hearts are also "about to lose": the seal deadline expires.
        // They only enter the board on the last day, so it does not become a list of everyone.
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
                // A broken heart (new YAML, unknown effect) cannot
                // take down the whole collection: the menu would open "Catálogo indisponível"
                // and the real defect would be hidden behind that.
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
        // Who has OWNERSHIP now and the drop fraction. NDS's menu draws the
        // "who owns each heart" page from this: the online roster does not
        // work, because the owner may be offline.
        UUID owner = store.ownerOf(h.kind());
        row.put("owner", owner == null ? "" : owner.toString());
        row.put("owner_name", owner == null ? "" : nameOf(Bukkit.getOfflinePlayer(owner)));
        Heart.Acquire acquire = h.acquire();
        row.put("chance", acquire != null && acquire.encounter() ? acquire.chance() : 0.0);
        // HE5: the menu shows the real cost (with the return-to-pool penalty).
        row.put("price", priceOf(h.kind()));
        row.put("required", requiredCount(h));
        return row;
    }

    /** What the player needs to do to acquire the heart, in one line. */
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
            String line = "Encontre ao matar " + pretty(a.entity());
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

    /** MiniMessage/gradient -> plain text, without tags. */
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

    // -------------------------------------------------------------- commands

    /**
     * Applies a {@code hearts ...} line coming from the menu.
     *
     * <p>## Why the menu sends the LINE and not a method per verb
     *
     * The API decides what a click does, but cannot touch the world. It
     * answers with the line that the ownership-owning jar understands, and this method is the
     * only paragraph that must follow the verbs. A new verb is a
     * line here, not a new method in the reflection contract.
     *
     * <p>{@code args} is the text AFTER {@code hearts}: {@code doar zumbi
     * Alex}, {@code admin dar Alex zumbi}, {@code admin limpar Alex}.
     *
     * @return the messages for the player (text with {@code &})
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
            // The normal path intercepts this line in the menu and calls
            // `sellHeart` so it can refund. This branch exists for an old menu
            // (or a manual `/`) not to see "unknown verb".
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
     * {@code hearts abrirmao <kind>} — returns the heart to the world.
     *
     * <p>It is the exit after the trade limit, and has always been the voluntary exit:
     * ownership disappears, the heart can be acquired again, and the player does not
     * receive an item or NDSC. No inventory involved: there is nothing to refuse.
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
     * {@code hearts retirar <kind>} — takes the heart out of the collection and hands over the VOUCHER.
     *
     * <p>It is the SALE path: the voucher is an item like any other and goes to
     * the shop at whatever price the owner wants. Ownership returns to the pool at the instant of
     * withdrawal; whoever uses the voucher becomes owner. An inventory with no free slot refuses
     * BEFORE releasing, so the voucher does not drop on the ground.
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
     * {@code hearts ativar <kind>} / {@code hearts selar <kind>} — the swap between
     * active and sealed, without restarting the deadline.
     *
     * <p>The player chooses which heart occupies the active slots. When they activate
     * a sealed one, the active one with the LOWEST health bonus gives up its place (tie: the last
     * in the catalog) — so the choice never worsens max health by accident. The
     * seal deadline belongs to the player and does not change with the swap.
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
        // Second barrier: the API already refused non-admins, and the permission
        // still applies here in case the line arrives by another path.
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

    /** Message to the whole server — acquisition and donation. */
    void announce(String miniMessage) {
        Bukkit.getServer().sendMessage(Catalog.MM.deserialize(miniMessage));
    }

    /**
     * "This heart already belongs to someone else" — once per kind per session.
     *
     * <p>Before it was an action bar on every death; in the early game (the map is the same
     * zombie, the same skeleton) it became silent spam the player memorized
     * without reading. Now the first time also goes to chat, with the reason and the exit,
     * and the following ones stay silent — the collection keeps showing the owner.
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

    /** Admin act: delivers the heart, taking it from whoever had it. */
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
     * Admin act: takes ONE heart from the player.
     *
     * @return {@code false} if the player was not its owner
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
     * Admin act: takes ALL hearts from the player.
     *
     * @return how many hearts were removed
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

    /** How many hearts (kinds) the player owns, active and sealed. */
    int ownedCount(UUID id) {
        return store.ownedBy(id).size();
    }

    /**
     * The hearts that COUNT: at most the cap. The rest are sealed.
     *
     * <p>Without a seal record (collection within the cap, or server without a cap) the
     * answer is all ownership. With a record, the player's choice wins; what
     * they donated/stole since then is discarded and the rest is filled by
     * deterministic order.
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

    /** The complement of {@link #activeKinds(UUID)}. */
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

    /** Seal deadline for this player (0 = no active seal). */
    long sealUntil(UUID id) {
        return sealDeadline.getOrDefault(id, 0L);
    }

    /** Is the player already at the ownership cap? Sealed counts: they need to reduce. */
    boolean atCap(UUID id) {
        return rules != null && rules.capReached(ownedCount(id));
    }

    /** Reclaim price of the kind (1.0 = normal). */
    double priceOf(String kind) {
        return prices.getOrDefault(kind, 1.0);
    }

    private static boolean isKill(Heart h) {
        return h != null && h.acquire() != null
                && (Heart.Acquire.MOB_KILL.equals(h.acquire().type())
                        || Heart.Acquire.ENCOUNTER.equals(h.acquire().type()));
    }

    /** HE5: how many kills/crafts this heart asks for now. */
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
     * HE3: death without a killer can cost 1 heart.
     *
     * <p>The chance grows with the size of the collection — whoever accumulates has more to
     * lose — and never takes the last one. The heart returns to the pool and becomes more
     * expensive (HE5) for whoever wants to acquire it again.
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
     * HE5: a heart returned to the pool. Only kill acquisition becomes more expensive; craft
     * does not change (owner's decision: crafting never gets harder).
     *
     * @return the new price (1.0 when not applicable)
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

    /** HE5: someone acquired the heart again — the penalty is paid once. */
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
        // Several hearts can return in the same sweep. Without coalescing, each one
        // schedules a full save and the last task to finish may be the one that
        // had the smaller map. One save per second solves it.
        if (!priceSavePending.compareAndSet(false, true)) {
            return;
        }
        Bukkit.getScheduler().runTaskLaterAsynchronously(this, () -> {
            priceSavePending.set(false);
            savePricesNow();
        }, 20L);
    }

    /** Writes only what exceeds 1.0 — the rest is the default and needs no line. */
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
     * HE2 (one-time normalization): nobody USES more than the cap.
     *
     * <p>Refusal on acquisition applies from now on; this sweep fixes the
     * past. With the seal on, the excess is NOT erased: it stays in the
     * collection, inert (without health, passives or abilities), with a deadline of
     * {@code seal.days} days for the owner to reduce — donate, sell, negotiate.
     *
     * <p>The deadline belongs to the player, not the kind: toggling which hearts stay active
     * does NOT restart the count. When it expires, whatever remains sealed returns to the
     * pool and enters the price rule (HE5), like any returned heart.
     *
     * <p>With {@code seal.enabled: false} the behavior is the old one: the excess
     * goes straight to the pool.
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
            // Existing deadline is preserved: a restart does not give 3 new days.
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
        // Ensures the database/API already has the normalized state before joins.
        store.flush();
        saveSealsNow();
    }

    /**
     * Old path (seal off): the excess returns to the pool immediately.
     *
     * <p>Kept because it is the escape valve: if the seal causes trouble in
     * production, {@code seal.enabled: false} returns to the approved behavior without
     * swapping the jar.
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
     * Rearranges the seal after any ownership change (donation, theft,
     * death, admin). If the player is back within the cap, the seal ends —
     * no pending deadline remains for a debt that no longer exists.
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

    /** Date (day, no time) of expiry — the board does not become a stopwatch. */
    private static String formatDay(long epochMs) {
        return java.time.Instant.ofEpochMilli(epochMs)
                .atZone(java.time.ZoneId.systemDefault())
                .format(java.time.format.DateTimeFormatter.ofPattern("dd/MM"));
    }

    /**
     * The seal deadline expired: whatever remains sealed returns to the pool.
     *
     * <p>It is what forces reducing the collection. The notice is global: the whole server
     * sees the excess return, like theft and natural death.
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

    // ---------------------------------------------------------------- seal (file)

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

    private final AtomicBoolean sealSavePending = new AtomicBoolean();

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

    private final AtomicBoolean shinySavePending = new AtomicBoolean();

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
     * HE4 + HE8: inactivity sweep and risk board.
     *
     * <p>The sweep runs at {@code inactivity.check-minutes}
     * (default 60). The board only goes to chat at {@code board.interval-minutes}
     * (default 60) and never repeats the same list.
     */
    void startSweeps() {
        if (rules == null) {
            return;
        }
        long checkTicks = Math.max(1, getConfig().getInt("inactivity.check-minutes", 60))
                * 60L * 20L;
        // First sweep one minute after boot: waits for joins and
        // `getLastSeen()` to settle before releasing anyone's heart.
        Bukkit.getScheduler().runTaskLater(this, this::sweepInactivity, 20L * 60L);
        Bukkit.getScheduler().runTaskTimer(this, this::sweepInactivity, checkTicks, checkTicks);
        // The seal deadline is in days; the same clock as inactivity works.
        Bukkit.getScheduler().runTaskLater(this, this::sweepSeals, 20L * 60L);
        Bukkit.getScheduler().runTaskTimer(this, this::sweepSeals, checkTicks, checkTicks);
    }

    /**
     * HE4: releases the hearts of anyone offline for N days.
     *
     * <p>Uses Paper's {@link OfflinePlayer#getLastSeen()} — without a new table. Who
     * is online never loses; who never joined (lastSeen 0) is not punished.
     */
    void sweepInactivity() {
        if (rules == null || !rules.inactivityEnabled || rules.inactivityDays <= 0) {
            return;
        }
        long cutoff = System.currentTimeMillis() - rules.inactivityDays * Rules.DAY_MS;
        // "About to lose" = entered the last part of the window (by default, 1 day
        // before the cutoff). Listing everyone who logged out yesterday would be noise.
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
                continue; // online never loses
            }
            OfflinePlayer offline = Bukkit.getOfflinePlayer(id);
            long lastSeen = offline.getLastSeen();
            if (lastSeen <= 0) {
                continue; // no data: does not punish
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
     * HE8: lists who is about to lose, WITHOUT exact time.
     *
     * <p>No time on purpose: the board informs the risk, does not hand over a
     * stopwatch for the player to calculate when to return.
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

    /** "1 in N" from a fraction (0.0005 → 2000). */
    static String oneIn(double chance) {
        if (chance <= 0) {
            return "∞";
        }
        long n = Math.max(1, Math.round(1.0 / chance));
        return String.format(Locale.ROOT, "%,d", n).replace(',', '.');
    }

    // ---------------------------------------------------------------- celebration

    /**
     * The "FODA" moment: title, sound and particles.
     *
     * <p>The text is the catalog's; sound and particle are ONE default for everyone —
     * server owner's decision, so the celebration is recognizable.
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

    // ---------------------------------------------------------------- lifecycle

    private final class Lifecycle implements Listener {

        @EventHandler
        public void onJoin(PlayerJoinEvent e) {
            Player p = e.getPlayer();
            store.loadProgress(p.getUniqueId());

            // Cap normalization notice: everyone sees it once; whoever was
            // above gets the personal summary of what returned to the pool.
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

            // Recipes in the bench book: boot's `addRecipe` only registers on the
            // server; what the player sees in the book is the list of discoveries.
            recipes.discover(p);
            // One tick later: on join the player still carries the health from
            // playerdata, and touching max before that is overwritten.
            Bukkit.getScheduler().runTask(NdsHeartsPlugin.this, () -> applyState(p));
        }

        @EventHandler
        public void onRespawn(PlayerRespawnEvent e) {
            // HE9: spawn kill takes no health and gives no free hit. Protection starts
            // already on respawn; attacking ends it (see CombatGuard).
            combat.grace(e.getPlayer());
            Bukkit.getScheduler().runTask(NdsHeartsPlugin.this, () -> applyState(e.getPlayer()));
        }

        @EventHandler
        public void onWorld(PlayerChangedWorldEvent e) {
            applyState(e.getPlayer());
        }

        @EventHandler
        public void onQuit(PlayerQuitEvent e) {
            // Ownership stays; only progress in memory is released.
            store.forget(e.getPlayer().getUniqueId());
            cast.forget(e.getPlayer());
            passives.forget(e.getPlayer());
            combat.forget(e.getPlayer());
            // "already has an owner" warning is per session: on the next login it speaks again.
            ownerNotices.removeIf(key -> key.startsWith(e.getPlayer().getUniqueId() + "|"));
        }
    }
}
