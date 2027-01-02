// minecraft-api is the brain of the Minecraft server menus. The plugin installed
// on the server is a dumb renderer: it asks for the menu, draws the slots and
// returns the click. All curation (what appears, in which slot, with which text
// and what the click does) lives in the Postgres of this service.
//
// ## The contract, in three routes
//
//	GET  /v1/screens/{id}?uuid=…&name=…  → the whole menu, rendered
//	POST /v1/click                       → the result of the click (message,
//	                                       close, or another whole menu)
//	GET  /healthz                        → kubelet probe (no key)
//
// Every response that opens a menu carries the WHOLE menu, never an id. That is
// what keeps the plugin stateless: a restart leaves nobody stuck on a stale menu,
// and an edit in the database applies to the next click of every player.
//
// ## What this service owns
//
// The tables in `internal/postgres/schema.sql`. The DDL and the seed are embedded
// in the binary and applied on boot, idempotently — the seed is only additive
// (`ON CONFLICT DO NOTHING`), so a restart never undoes curation.
//
// ## Why CQRS on the inside
//
// Inside the process there are only two messages — `menu.RenderQuery` and
// `menu.ClickCommand` — and the bus calls the registered handler. Modules
// (poll, statistics, voice) plug renderers, actions, prompts and
// placeholders into the screen kernel and publish domain events after a change.
// HTTP does not know any of them, and a module never talks to HTTP.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	// Embedded tzdata: the final image is distroless/scratch and has no system
	// zones. Without it `time.LoadLocation("America/Sao_Paulo")` fails and the
	// admin panel dates would come out in UTC (3h off, silently).
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/config"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/craude"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/balance"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/changelog"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/chestsim"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/contracts"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/dimensions"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/domainconfig"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/guilds"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/heartrank"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/hearts"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/heartstore"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/icon"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/inbox"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/journal"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/ledger"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/ndscoin"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/notifications"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/pets"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/pix"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/poll"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/portal"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/professions"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/professionstore"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/shelf"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/shop"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/statistics"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/storage"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/toggles"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/voice"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/httpapi"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/metrics"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/postgres"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
)

const shutdownTimeout = 10 * time.Second

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	cfg, err := config.Load()
	if err != nil {
		log.Error("invalid config", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Error("postgres: connect", "error", err)
		os.Exit(1)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		log.Error("postgres: ping", "error", err)
		os.Exit(1)
	}
	if err := postgres.Migrate(ctx, pool); err != nil {
		log.Error("postgres: schema", "error", err)
		os.Exit(1)
	}
	// Dev-only: pin the existing wallets to an exact starting balance once.
	// Production leaves the variable empty, so this block never runs there.
	if cfg.DevSeedBalance > 0 {
		applied, err := postgres.ApplyDevBalance(ctx, pool, cfg.DevSeedBalance)
		if err != nil {
			log.Error("postgres: dev balance", "error", err)
			os.Exit(1)
		}
		log.Info("dev balance bootstrap", "amount", cfg.DevSeedBalance, "applied", applied)
	}
	bus, shelfRepo, inboxModule, guildsModule, notifyModule, changelogModule, kernel := compose(log, pool)

	// ## The wallet aggregate behind the sidebar
	//
	// Redis is OPTIONAL: without `REDIS_URL` the route reads Postgres directly.
	// A scoreboard that goes blank because the cache died would be worse than a
	// scoreboard paying one indexed query a second.
	balances := newBalances(log, pool, cfg.RedisURL)
	// Every event drops the cache — the same reasoning as the journal observer:
	// a per-type list is a list to keep in sync, and the money event nobody added
	// would be the one that leaves the sidebar drawing a stale balance. The TTL
	// covers whatever does not publish an event at all, so the worst case is a
	// few seconds of staleness, never forever.
	cqrs.Observe(bus, "balance-cache", func(ctx context.Context, _ cqrs.Event) error {
		balances.Drop(ctx)
		return nil
	})

	// ## Two listeners, and the reason is the Ingress
	//
	// `minecraft-api.giomartins.dev` publishes `path: /`, so ANY route on the app
	// port is reachable from the internet. Serving `/metrics` there would publish
	// request counts, route names and latency to whoever asks.
	//
	// The metrics port (`:9090`) is not in the Service's exposed port nor in the
	// Ingress: only Prometheus reaches it, by the Service name inside the cluster.
	// `METRICS_ADDR` empty disables the listener entirely.
	mx := metrics.New()

	var craudeSvc *craude.Service
	if strings.TrimSpace(cfg.AIKey) == "" || strings.TrimSpace(cfg.PanelURL) == "" || strings.TrimSpace(cfg.PanelToken) == "" {
		log.Info("craude desativado: configure AI_KEY, PANEL_URL e PANEL_TOKEN")
	} else {
		panel := craude.NewPanelClient(cfg.PanelURL, cfg.PanelToken)
		provider := craude.NewPanelSnapshotProvider(panel)
		chat := craude.NewOpenAIClient(
			cfg.AIURL, cfg.AIKey, cfg.AIModel, cfg.AIMaxTokens,
			time.Duration(cfg.AITimeoutSeconds)*time.Second, nil)
		craudeSvc = craude.NewService(provider, chat, craude.NewSettingsRepo(pool), log).
			WithTTL(time.Duration(cfg.CraudeTTLSeconds) * time.Second)
		log.Info("craude ativo", "model", cfg.AIModel, "snapshot_ttl_seconds", cfg.CraudeTTLSeconds)
	}

	handlers := &httpapi.Handlers{
		Bus:     bus,
		Storage: storage.NewRepo(pool),
		Shelf:   shelfRepo,
		// A second repo instance is fine: the repo is stateless, and the
		// handlers already receive their own Storage/Shelf instances.
		Icons:   icon.NewRepo(pool),
		APIKey:  cfg.APIKey,
		Log:     log,
		Metrics: mx,

		Balances: balances,
		// The sweep's batch writes the snapshot read off the world files by the
		// CronJob. Same repo the ranking reads: one table, one vocabulary.
		Stats: statistics.NewRepo(pool),
		// The NDSHearts mirror: the plugin keeps deciding, the API only
		// persists. The game server outside the cluster reaches it here.
		Hearts: heartstore.NewRepo(pool),
		// The NDSProfessions mirror: player rows, server settings and placed
		// ability blocks. Same bridge for the game server outside the cluster.
		Professions: professionstore.NewRepo(pool),
		// The first-join bonus writes the wallet directly: the plugin reports
		// the join and this route makes the 100 a one-time event.
		Welcome: ndscoin.NewRepo(pool),
		// The same stateless repo serves the signed wallet movement behind
		// `/nds ai`: charge before the model call, refund when it fails.
		Adjust: ndscoin.NewRepo(pool),

		// The JSON feed behind the inbox: the same novidades the chest draws,
		// exposed for a future SSE/panel. Reading does not move the watermark.
		Inbox: inboxModule,

		// The tag map behind `%ndsguilds_tag%`: the only guild read that is not
		// a screen in `/nds`.
		Guilds: guildsModule,

		// The live feed the plugin drains every three seconds. Reads the same
		// rows derived from the inbox, filtered by the player's choices.
		Notifications: notifyModule,

		// The most recent changelog entry, drawn on the world board.
		Changelog: changelogModule,

		// The dimension passes: config, atomic purchase and sessions. Same
		// stateless repo; Postgres stores the session and the debit together.
		Dimensions: dimensions.NewRepo(pool),

		// The central domain settings (economy, currency and rules) resolved from
		// ops.server_settings for API-native code and the Java plugins.
		Domain: domainconfig.NewRepo(pool),

		// The `/nds ai` assistant: only exists when the AI gateway and the
		// panel read-only reader are configured. Without them the route disappears
		// and the plugin refunds the NDSCoins.
		Craude: craudeSvc,

		ChestSim: chestsim.New(pool),

		// The browser portal: session login by in-game link code (or dev
		// picker), player tabs scoped to the session UUID and the admin panel.
		Portal: portal.NewService(pool, portal.Config{
			PublicURL:      cfg.PortalPublicURL,
			JavaAddress:    cfg.PortalJavaAddress,
			BedrockAddress: cfg.PortalBedrockAddress,
			ServerName:     cfg.PortalServerName,
			DevLogin:       cfg.PortalDevLogin,
		}, log),
	}

	// Every request here is a short JSON round-trip (one click, one render),
	// so generous but finite limits keep a stalled client or a slow database
	// from holding connections open while many players click at once.
	server := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpapi.NewRouter(handlers),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		// The `/nds ai` route runs a bounded model tool-calling loop and may
		// take longer than a menu click. The plugin waits up to 90s.
		WriteTimeout: 120 * time.Second,
		IdleTimeout:  60 * time.Second,
	}

	var metricsServer *http.Server
	if cfg.MetricsAddr != "" {
		metricsServer = &http.Server{
			Addr:              cfg.MetricsAddr,
			Handler:           mx.Handler(),
			ReadHeaderTimeout: 5 * time.Second,
			ReadTimeout:       10 * time.Second,
			WriteTimeout:      30 * time.Second,
			IdleTimeout:       60 * time.Second,
		}
		go func() {
			log.Info("metrics listening", "addr", cfg.MetricsAddr)
			if err := metricsServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				// A dead metrics endpoint must not take the API down: the menu
				// keeps working, the dashboard goes blind. Logged at Warn so the
				// pod is not restarted over it.
				log.Warn("metrics serve", "error", err)
			}
		}()
	}

	go func() {
		log.Info("listening", "addr", cfg.HTTPAddr, "modules", kernel)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("serve", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdown, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if metricsServer != nil {
		if err := metricsServer.Shutdown(shutdown); err != nil {
			log.Error("metrics shutdown", "error", err)
		}
	}
	if err := server.Shutdown(shutdown); err != nil {
		log.Error("shutdown", "error", err)
	}
	log.Info("stopped")
}

// newBalances builds the wallet aggregate, with Redis in front when it is
// configured.
//
// A Redis that does not answer at boot is a WARNING, not a failed start: the
// service degrades to reading Postgres, which is the documented behaviour of a
// nil cache. Refusing to boot would take the whole menu down over an
// optimization.
func newBalances(log *slog.Logger, pool *pgxpool.Pool, redisURL string) *balance.Service {
	store := balance.NewRepo(pool)
	if redisURL == "" {
		log.Info("balance cache desativado (REDIS_URL vazio)")
		return balance.New(store, nil)
	}
	options, err := redis.ParseURL(redisURL)
	if err != nil {
		log.Warn("balance cache: REDIS_URL inválida, seguindo sem cache", "error", err)
		return balance.New(store, nil)
	}
	client := redis.NewClient(options)
	cache := balance.NewRedisCache(client, log, balance.TTL)
	if err := cache.Ping(context.Background()); err != nil {
		log.Warn("balance cache: ping falhou, seguindo sem cache", "error", err)
		return balance.New(store, nil)
	}
	log.Info("balance cache ativo", "ttl", balance.TTL)
	return balance.New(store, cache)
}

// hiddenKeys maps each module's seed-hidden rows to the module that owns them,
// so the kernel can hide buttons while that module is off. The click action for
// a hidden row lives inside `content.screen_items` (for example `open: hearts`), so
// removing the row would be a migration for a switch.
func hiddenKeys() map[string][]menu.Hidden {
	out := map[string][]menu.Hidden{}
	add := func(module string, keys map[string][]string) {
		for base, list := range keys {
			for _, key := range list {
				out[base] = append(out[base], menu.Hidden{Key: key, Module: module})
			}
		}
	}
	add(hearts.Name, hearts.HiddenKeys())
	add(pix.Name, pix.HiddenKeys())
	add(ndscoin.Name, ndscoin.HiddenKeys())
	add(guilds.Name, guilds.HiddenKeys())
	add(notifications.Name, notifications.HiddenKeys())
	add(voice.Name, voice.HiddenKeys())
	add(pets.Name, pets.HiddenKeys())
	add(changelog.Name, changelog.HiddenKeys())
	return out
}

// compose wires the composition root: repositories, domain modules, the kernel and
// the bus. Every module is registered here and nowhere else, so reading this
// function tells you the whole feature set of the service.
func compose(log *slog.Logger, pool *pgxpool.Pool) (*cqrs.Bus, *shelf.Repo, *inbox.Module, *guilds.Module, *notifications.Module, *changelog.Module, []string) {
	switches := toggles.NewModule(toggles.NewRepo(pool))
	market := shop.NewModule(shop.NewRepo(pool), time.Now).
		SetHearts(heartstore.NewRepo(pool))
	shelfRepo := shelf.NewRepo(pool, time.Now)
	chest := storage.NewModule(storage.NewRepo(pool))
	bench := shelf.NewModule(shelfRepo)
	iconsRepo := icon.NewRepo(pool)
	icons := icon.NewModule(iconsRepo)
	polls := poll.NewModule(poll.NewRepo(pool), time.Now)
	// The inbox module is returned as well as registered: the HTTP layer serves
	// its Snapshot on /v1/inbox, and a second instance would be a second clock.
	mail := inbox.NewModule(inbox.NewRepo(pool), time.Now)
	// The guilds module is returned for the same reason: the live chat routes
	// (`/g`, the feed, the tag map) belong to the same instance the screens use,
	// so both see the same rows and the same arithmetic.
	guildClans := guilds.NewModule(guilds.NewRepo(pool))
	// The same missions instance feeds the screen and the feed: day rotation,
	// baseline and "já resgatou" come from one place.
	coin := ndscoin.NewModule(ndscoin.NewRepo(pool), time.Now)
	// The NPC contracts: daily rotation of three contracts, one active per
	// player per day. The screen opens only from the villager; it has no door in /nds.
	npcContracts := contracts.NewModule(contracts.NewRepo(pool), time.Now)
	// The preferences screen and the feed use the SAME inbox instance: the feed
	// must not re-derive the novelties UNION in a second place.
	notify := notifications.NewModule(notifications.NewRepo(pool), mail, coin, switches, time.Now)
	petsModule := pets.NewModule(pets.NewRepo(pool))
	changelogModule := changelog.NewModule(changelog.NewRepo(pool), switches, time.Now)

	modules := []menu.Module{
		polls,
		market,
		chest,
		bench,
		statistics.NewModule(statistics.NewRepo(pool)),
		guildClans,
		professions.NewModule(),
		hearts.NewModule(),
		heartrank.NewModule(heartrank.NewRepo(pool)),
		pix.NewModule(pix.NewRepo(pool)),
		coin,
		npcContracts,
		ledger.NewModule(ledger.NewRepo(pool), time.Now),
		mail,
		notify,
		switches,
		voice.NewModule(),
		icons,
		// The dimension passes: the `admin_dimensions` screen in `/ndsa` and the
		// `ndsdimensions.*` rows the plugin reads at `/v1/nds-dimensions/config`.
		dimensions.NewModule(dimensions.NewRepo(pool)),
		// The central domain editor: economy, currency, hearts and professions
		// rules in `ops.server_settings`, consumed by the API and the Java plugins.
		domainconfig.NewModule(domainconfig.NewRepo(pool)),
		petsModule,
		changelogModule,
	}
	kernel := menu.New(menu.Deps{
		Store:   menu.NewScreenRepo(pool),
		Log:     log,
		Icons:   iconsRepo,
		Flags:   switches,
		Stopped: switches,
		Modules: modules,
		Hidden:  hiddenKeys(),
	})

	bus := cqrs.NewBus(log)
	// The journal observes EVERY event: a per-type subscription would be a list
	// to keep in sync, and the event nobody added would be the one that went
	// unaudited. A write failure is logged by the bus and never fails the click.
	cqrs.Observe(bus, "journal", journal.NewRecorder(pool).Record)
	cqrs.Query(bus, kernel.Render)
	cqrs.Command(bus, kernel.Click)
	// The direct `/nds guild <tag> <message>` chat: one line without opening a menu,
	// publishing the same event as the chest flow.
	cqrs.Command(bus, guildClans.Say)
	cqrs.Command(bus, market.Refund)
	cqrs.Command(bus, market.Restore)
	cqrs.Command(bus, market.CancelListing)
	cqrs.Command(bus, market.TrimOrderFulfillment)
	cqrs.Command(bus, market.RestoreOrderClaim)
	cqrs.Command(bus, chest.Restore)
	cqrs.Command(bus, chest.Trim)
	cqrs.Command(bus, bench.Restore)
	cqrs.Command(bus, bench.Trim)
	cqrs.Command(bus, petsModule.Deliver)
	cqrs.Command(bus, petsModule.Refund)
	cqrs.Query(bus, polls.AnnounceQueue)
	cqrs.Command(bus, polls.Announce)

	names := make([]string, 0, len(modules))
	for _, module := range modules {
		names = append(names, module.Name())
	}
	return bus, shelfRepo, mail, guildClans, notify, changelogModule, names
}
