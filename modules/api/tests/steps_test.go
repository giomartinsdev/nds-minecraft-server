package tests

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cucumber/godog"
	"github.com/jackc/pgx/v5/pgxpool"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/balance"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/changelog"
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
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// The scenarios run against a REAL Postgres (testcontainers) and the REAL router
// (httptest). What must be proven here is exactly what a fake would hide: the
// UNIQUE that prevents two candidate rows for the same player, the UPSERT that
// moves a vote instead of adding a second row, the DELETE that removes without
// leaving trash, and the derived count that gives the vote back to the previous
// candidate with no special code.
//
// Without Docker the whole suite is skipped (the rest of `go test` continues).

const (
	apiKey   = "test-key"
	uuidAlex = "11111111-1111-1111-1111-111111111111"
	uuidBia  = "22222222-2222-2222-2222-222222222222"
	uuidCaio = "33333333-3333-3333-3333-333333333333"
	// uuidPedro is the admin: the scenario only needs the API to receive
	// admin=true, and the plugin is what decides that.
	uuidPedro = "44444444-4444-4444-4444-444444444444"
)

var (
	pool     *pgxpool.Pool
	testLog  = slog.New(slog.NewTextHandler(io.Discard, nil))
	dockerOK bool
)

func TestMain(m *testing.M) {
	ctx := context.Background()
	container, err := tcpostgres.Run(ctx, "postgres:16-alpine",
		tcpostgres.WithDatabase("minecraft_test"),
		tcpostgres.WithUsername("mc"),
		tcpostgres.WithPassword("mc"),
		tcpostgres.BasicWaitStrategies(),
	)
	if err != nil {
		fmt.Fprintln(os.Stderr, "docker unavailable; skipping integration tests:", err)
		os.Exit(0)
	}
	dsn, err := container.ConnectionString(ctx, "sslmode=disable")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		_ = container.Terminate(ctx)
		os.Exit(1)
	}
	pool, err = pgxpool.New(ctx, dsn)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		_ = container.Terminate(ctx)
		os.Exit(1)
	}
	if err := pool.Ping(ctx); err != nil {
		fmt.Fprintln(os.Stderr, "ping:", err)
		_ = container.Terminate(ctx)
		os.Exit(1)
	}
	// The DDL is applied ONCE for the whole run. It is idempotent, but it is
	// 800+ lines of CREATE/ALTER: re-applying it before every scenario (twice,
	// because reset() used to call Migrate on both ends) was the largest cost of
	// the suite. reset() now only truncates and re-seeds the rows.
	if err := postgres.Schema(ctx, pool); err != nil {
		fmt.Fprintln(os.Stderr, "schema:", err)
		_ = container.Terminate(ctx)
		os.Exit(1)
	}
	dockerOK = true

	code := m.Run()
	pool.Close()
	_ = container.Terminate(ctx)
	os.Exit(code)
}

func TestMenu(t *testing.T)       { runFeature(t, "menu.feature") }
func TestPortal(t *testing.T)     { runFeature(t, "portal.feature") }
func TestEnquetes(t *testing.T)   { runFeature(t, "enquetes.feature") }
func TestHearts(t *testing.T)     { runFeature(t, "hearts.feature") }
func TestHeartStore(t *testing.T) { runFeature(t, "heart_store.feature") }
func TestProfessionStore(t *testing.T) {
	runFeature(t, "profession_store.feature")
}
func TestHeartMarket(t *testing.T) {
	runFeature(t, "heart_market.feature")
}
func TestPoll(t *testing.T)       { runFeature(t, "poll.feature") }
func TestAdmin(t *testing.T)      { runFeature(t, "admin.feature") }
func TestIcons(t *testing.T)      { runFeature(t, "icons.feature") }
func TestProfile(t *testing.T)    { runFeature(t, "profile.feature") }
func TestDetail(t *testing.T)     { runFeature(t, "profile_detail.feature") }
func TestNavigation(t *testing.T) { runFeature(t, "navigation.feature") }
func TestGrid(t *testing.T)       { runFeature(t, "grid.feature") }
func TestVoice(t *testing.T)      { runFeature(t, "voice.feature") }
func TestShop(t *testing.T)       { runFeature(t, "shop.feature") }

// TestShopMarket is the market as ONE screen: every seller's items grouped by
// item, the offers of one item behind a click, and the sort orders. It lives
// apart from `shop.feature` because that one is about money and custody, and
// this one is about DISCOVERY.
func TestShopMarket(t *testing.T) { runFeature(t, "shop_market.feature") }

func TestStorage(t *testing.T)      { runFeature(t, "storage.feature") }
func TestAudit(t *testing.T)        { runFeature(t, "audit.feature") }
func TestE2E(t *testing.T)          { runFeature(t, "e2e.feature") }
func TestBalance(t *testing.T)      { runFeature(t, "balance.feature") }
func TestWalletAdjust(t *testing.T) { runFeature(t, "wallet_adjust.feature") }
func TestPix(t *testing.T)          { runFeature(t, "pix.feature") }
func TestNDSCoin(t *testing.T)      { runFeature(t, "ndscoin.feature") }
func TestTax(t *testing.T)          { runFeature(t, "tax.feature") }
func TestStatsSweep(t *testing.T)   { runFeature(t, "stats_sweep.feature") }
func TestObservability(t *testing.T) {
	runFeature(t, "observability.feature")
}

// TestSingleTrail is the consolidation of the four audit tables into one. The
// property is not "it records" (audit.feature already proves that) but "every
// path lands in the SAME table, with the origin that says which kind of record
// it is" — and that the old tables are gone for good.
func TestSingleTrail(t *testing.T) { runFeature(t, "audit_single_table.feature") }

// TestShopAbuse is the adversarial half of the market: the same money and
// custody rules, attacked from the paths the functional feature never touches.
func TestShopAbuse(t *testing.T) { runFeature(t, "shop_abuse.feature") }

// TestShopWholesale is the mode of a price: per unit or for the whole batch.
// It lives apart from `shop.feature` because it changes the PURCHASE flow (a
// wholesale listing has no quantity keypad), not just the number in the lore.
func TestShopWholesale(t *testing.T) { runFeature(t, "shop_wholesale.feature") }

// TestItemTooltip is the payload riding the render: an enchanted book and a
// plain book are the same material, so the slot must carry the bytes the plugin
// serialized or the tooltip the player sees is a guess.
func TestItemTooltip(t *testing.T) { runFeature(t, "item_tooltip.feature") }

// TestShopRoutes attacks the HTTP routes directly, including the middleware.
// The functional feature sends commands through the bus and therefore cannot
// see a handler that forgets to validate `caller` or `taken`.
func TestShopRoutes(t *testing.T)  { runFeature(t, "shop_routes.feature") }
func TestShopOrders(t *testing.T)  { runFeature(t, "shop_orders.feature") }
func TestRanks(t *testing.T)       { runFeature(t, "ranks.feature") }
func TestHeartRank(t *testing.T)   { runFeature(t, "rank_hearts.feature") }
func TestLedger(t *testing.T)      { runFeature(t, "ledger.feature") }
func TestInbox(t *testing.T)       { runFeature(t, "inbox.feature") }
func TestToggles(t *testing.T)     { runFeature(t, "toggles.feature") }
func TestProfessions(t *testing.T) { runFeature(t, "professions.feature") }
func TestPets(t *testing.T)        { runFeature(t, "pets.feature") }
func TestGuilds(t *testing.T)      { runFeature(t, "guilds.feature") }
func TestGuildTags(t *testing.T)   { runFeature(t, "guild_tags.feature") }

// TestNotifications is the live feed: the same derived news as the inbox,
// filtered by the player's switches, plus the admin notices and guild invites.
func TestNotifications(t *testing.T) { runFeature(t, "notifications.feature") }

// TestChangelog is the world board: the admin publishes in two prompts, the
// plugin polls only the latest entry, and publishing never gets a write route.
func TestChangelog(t *testing.T) { runFeature(t, "changelog.feature") }

// TestDimensions covers the /ndsa dimensions screen: price/duration in
// server_settings, validation and the public contract the plugin reads.
func TestDimensions(t *testing.T) { runFeature(t, "dimensions.feature") }

// TestDomain covers the /ndsa domain screen: central settings in
// server_settings, validation and the public contract the plugins read.
func TestDomain(t *testing.T) { runFeature(t, "domain.feature") }

// TestPollAnnounce is the END of a poll: the queue the plugin broadcasts and the
// `announced_at` that makes it happen once.
func TestPollAnnounce(t *testing.T) { runFeature(t, "poll_announce.feature") }

// TestDVCInstall guards the WIRING of the Discord bridge, not the Go code: the
// Voice Mobile bug was a dependency that was never installed, which no service
// test can see. It reads the real manifests from the repository.
func TestDVCInstall(t *testing.T) { runFeature(t, "voice_dvc_install.feature") }

func runFeature(t *testing.T, file string) {
	if !dockerOK {
		t.Skip("docker unavailable")
	}
	suite := godog.TestSuite{
		Name: file,
		ScenarioInitializer: func(sc *godog.ScenarioContext) {
			w := &world{t: t}
			sc.Before(func(ctx context.Context, _ *godog.Scenario) (context.Context, error) {
				if err := w.reset(); err != nil {
					return ctx, err
				}
				return ctx, nil
			})
			registerSteps(sc, w)
			registerPollSteps(sc, w)
			registerAdminSteps(sc, w)
			registerIconSteps(sc, w)
			registerPerfilSteps(sc, w)
			registerVoiceSteps(sc, w)
			registerShopSteps(sc, w)
			registerOrderSteps(sc, w)
			registerShopWholesaleSteps(sc, w)
			registerTooltipSteps(sc, w)
			registerShopRouteSteps(sc, w)
			registerAuditSteps(sc, w)
			registerSingleTrailSteps(sc, w)
			registerStorageSteps(sc, w)
			registerGridSteps(sc, w)
			registerObservabilitySteps(sc, w)
			registerDVCSteps(sc, w)
			registerCommunitySteps(sc, w)
			registerProfessionsSteps(sc, w)
			registerPetsSteps(sc, w)
			registerHeartsSteps(sc, w)
			registerHeartStoreSteps(sc, w)
			registerProfessionStoreSteps(sc, w)
			registerAnnounceSteps(sc, w)
			registerBalanceSteps(sc, w)
			registerWalletAdjustSteps(sc, w)
			registerPixSteps(sc, w)
			registerRankHeartsSteps(sc, w)
			registerNDSCoinSteps(sc, w)
			registerTaxSteps(sc, w)
			registerStatsSweepSteps(sc, w)
			registerGuildsSteps(sc, w)
			registerGuildTagsSteps(sc, w)
			registerNotificationSteps(sc, w)
			registerChangelogSteps(sc, w)
			registerDimensionsSteps(sc, w)
			registerDomainSteps(sc, w)
		},
		Options: &godog.Options{
			Format:   "pretty",
			Paths:    []string{"features/" + file},
			TestingT: t,
			Strict:   true,
		},
	}
	if suite.Run() != 0 {
		t.Fatal("feature failed")
	}
}

/* -------------------------------------------------------------------- world */

type world struct {
	t      *testing.T
	bus    *cqrs.Bus
	inbox  *inbox.Module
	server *httptest.Server

	// Repositories are used only by the Given steps, to prepare state without
	// going through the menu. Every assertion reads the RENDER.
	screens *menu.ScreenRepo
	polls   *poll.Repo
	shop    *shop.Repo
	storage *storage.Repo
	shelf   *shelf.Repo
	guilds  *guilds.Repo

	// The tag map behind `%ndsguilds_tag%`, read from the only guild route
	// that is not a screen in `/nds`.
	guildTags map[string]string
	// guildTagList is the address book `/nds guild <tag>` completes from, on the
	// same response as the map.
	guildTagList []string

	// notifSince is the cursor the plugin would hold for each player: the
	// instant of the last live notice shown. It lives in the scenario, not in
	// the database — the feed is a pure read.
	notifSince map[string]time.Time

	// notifStats is the live mission portrait the plugin sends with a poll. A
	// player absent from the map sends none, exactly like an older plugin.
	notifStats map[string]stats

	// lastStorageID / lastShelfID remember the row a withdrawal took out, so a
	// scenario can restore the SAME id twice — the only way to prove the
	// compensation is idempotent.
	lastStorageID string
	lastShelfID   string
	// withdrawalStorageID is the id of a CHEST WITHDRAWAL, which is a different
	// thing from a deposit id: both travel in `storage_id`, but only the
	// withdrawal one is restorable. Mixing them would silently restore a
	// deposit row.
	withdrawalStorageID string
	// currentPriceRow is the bench row whose keypad is open, used by the
	// "confirm with no digits" case.
	currentPriceRow string

	// held is the item the plugin would serialize from the player's hand. It is
	// set by a Given and sent with the price answer, exactly like the real
	// plugin does — the item and the intention travel together.
	held *ui.HeldItem
	// chest is the list of stacks the player deposited in a temporary chest.
	// It rides a confirm/cancel click, exactly like the plugin does.
	chest []ui.ChestItem
	// materials is the plugin's item catalog sent on Orders clicks.
	materials []ui.Material
	// orderFulfillmentID remembers the last fulfillment returned by a click,
	// so the trim steps can report how many units really left the hand.
	orderFulfillmentID string
	// orderClaimID remembers the last claim redeemed by a click, so a scenario
	// can retry the same claim or restore it after a full-inventory failure.
	orderClaimID string
	// saleID remembers the last sale so a scenario can retry the same refund,
	// which is what proves the reversal is idempotent.
	saleID string
	// purchaseID remembers the last city-shop purchase, for the same reason.
	purchaseID string

	status int
	body   []byte
	render ui.Render
	result ui.Result
	// adjust is the answer of the signed wallet movement (`/nds ai`).
	adjust walletAdjust
	// announcements is the poll-result queue the plugin drains, in the shape the
	// route returns it.
	announcements announcementList
	// balances is the wallet aggregate the sidebar reads. cache is the same cache
	// the router uses — a scenario proves the invalidation by changing the
	// database behind its back. cacheOff disables it mid-scenario ("without Redis"),
	// and balanceReads counts the reads that actually reached Postgres.
	// statsBatch is the answer to the CronJob's bulk snapshot, and lastStatsBatch
	// remembers what a scenario sent so it can repeat the SAME rows.
	statsBatch     statsBatchResult
	lastStatsBatch map[string]statsRow

	balances     balanceList
	cache        *balance.MemoryCache
	cacheOff     *atomic.Bool
	balanceReads *atomic.Int64

	// professionsSelf is the viewer's profession line as the LAST GET sent it. The
	// click carries the same portrait, exactly like NDSProfessions does: without
	// it the API would answer "trocar" with the no-loss path (a free change),
	// which is the bug this field exists to keep out of the steps.
	professionsSelf professionState
	// professionsRanking rides the CLICK: the ranking screen opens from a click
	// and the API renders it inside that answer, so the rows must be the ones
	// from that instant.
	professionsRanking []professionState

	// hearts is the portrait the LAST hearts request carried. A click can open
	// a hearts screen, and the API renders it inside that click with the same
	// portrait — exactly like NDSHearts sends it.
	hearts ui.Hearts
	// pets is the FMM portrait carried by requests on pets/nds screens.
	pets ui.Pets

	// voice is the Simple Voice Chat snapshot the plugin sends on every request
	// while the player is on the voice screens. It lives in the world because
	// the REAL plugin also sends it on every click: without it the API cannot
	// know whether a group has a password.
	voice *voiceState

	// joined is the answer of the last first-join call; lastMission is the
	// mission the current scenario is exercising. Both live here because the
	// assertion steps read them after the helper returned.
	joined      joinAnswer
	lastMission ndscoin.Mission

	// balanceNotes is a tiny before/after ledger for scenarios that prove an
	// automatic payout did not happen twice.
	balanceNotes map[string]int64

	// metrics is the registry the instrumented router writes to, and metricsBody
	// is the last /metrics scrape. Rebuilt per scenario in reset(), so a counter
	// from the previous scenario cannot satisfy the assertion.
	metrics     *metrics.Metrics
	metricsBody string
	// logSink captures the request log lines. It is a buffer, not os.Stdout, so
	// the scenario can assert on what was written without parsing test output.
	logSink *syncBuffer
}

func (w *world) reset() error {
	w.materials = nil
	w.held = nil
	w.orderFulfillmentID = ""
	w.orderClaimID = ""
	ctx := context.Background()
	// TRUNCATE and not DELETE: the seed is reapplied right after, and a scenario
	// that created its own menu must not leak into the next one.
	if _, err := pool.Exec(ctx,
		`TRUNCATE shop.sales, shop.listings, shop.shelf_items, shop.order_fulfillments, shop.orders, shop.shelf_state, storage.virtual_slots,
		          storage.virtual_state,
		          coins.pix_transfers,
		          coins.daily_claims, coins.wallets, content.poll_votes, content.poll_options, content.polls,
		          content.icons, ops.module_flags, ops.server_settings, content.player_stats, content.inbox_reads,
		          content.notices, content.changelog,
		          coins.welcome_bonuses, missions.daily_baselines, missions.daily_claims, missions.contract_accepts,
		          missions.weekly_baselines, missions.weekly_claims,
		          ops.dev_bootstrap,
		          guild.messages, guild.invites, guild.members, guild.tags,
		          guild.tag_choices, guild.creations, guild.registry,
		          hearts.owners, hearts.transfers, hearts.progress,
		          hearts.cooldowns,
		          professions.players, professions.settings,
		          professions.blocks,
		          pets.purchases, pets.species,
		          content.screen_items, content.screens CASCADE`); err != nil {
		return fmt.Errorf("clean database: %w", err)
	}
	// The journal refuses DELETE by trigger (append-only), so TRUNCATE is the
	// only way to empty it — the same reason there is no cleanup path in
	// production.
	if _, err := pool.Exec(ctx, `TRUNCATE ops.audit_journal`); err != nil {
		return fmt.Errorf("clean journals: %w", err)
	}
	// Seed only: the schema is already applied for the whole run in TestMain.
	if err := postgres.Seed(ctx, pool); err != nil {
		return fmt.Errorf("seed: %w", err)
	}
	// The production seed starts with NO poll (the players create their own). The
	// scenarios that talk about options and votes need one, so the fixture
	// creates it here — a Given, not the seed. The owner is Alex: inside
	// `poll:mayor` HE is the one who sees the controls.
	if _, err := pool.Exec(ctx, `
		INSERT INTO content.polls (slug, title, owner_uuid, owner_name, position)
		VALUES ('mayor', '&e&lMelhor mob do servidor', $1, 'Alex', 10)
		ON CONFLICT (slug) DO NOTHING`, uuidAlex); err != nil {
		return fmt.Errorf("fixture poll: %w", err)
	}

	w.screens = menu.NewScreenRepo(pool)
	w.polls = poll.NewRepo(pool)
	w.shop = shop.NewRepo(pool)
	w.storage = storage.NewRepo(pool)
	w.shelf = shelf.NewRepo(pool, clock)
	w.guilds = guilds.NewRepo(pool)
	var clans *guilds.Module
	var notify *notifications.Module
	var changelogModule *changelog.Module
	w.bus, w.inbox, clans, notify, changelogModule = composeForTests(w.screens, w.polls, w.shop,
		w.storage, w.shelf, w.guilds)

	// A fresh registry and a fresh log buffer per scenario: a counter incremented
	// by the previous scenario would make "at least 1 request" pass without
	// this one making a request.
	w.metrics = w.metricsForTests()
	w.metricsBody = ""
	w.logSink = &syncBuffer{}
	reqLog := slog.New(slog.NewTextHandler(w.logSink, &slog.HandlerOptions{Level: slog.LevelInfo}))

	// A fresh cache per scenario, and a store that counts its own reads: the
	// cache's only observable benefit is a read that never reaches Postgres, so
	// the counter lives at the boundary that proves it.
	w.cache = balance.NewMemoryCache()
	w.cacheOff = &atomic.Bool{}
	w.balanceReads = &atomic.Int64{}

	// Metrics goes INTO the Handlers, so NewRouter can register it with
	// `router.Use` and read chi's RouteContext. Wrapping the router from outside
	// labels every series `unmatched`.
	w.server = httptest.NewServer(httpapi.NewRouter(&httpapi.Handlers{
		Bus:           w.bus,
		Storage:       w.storage,
		Shelf:         w.shelf,
		Icons:         icon.NewRepo(pool),
		APIKey:        apiKey,
		Log:           reqLog,
		Metrics:       w.metrics,
		Stats:         statistics.NewRepo(pool),
		Hearts:        heartstore.NewRepo(pool),
		Professions:   professionstore.NewRepo(pool),
		Welcome:       ndscoin.NewRepo(pool),
		Adjust:        ndscoin.NewRepo(pool),
		Inbox:         w.inbox,
		Guilds:        clans,
		Notifications: notify,
		Changelog:     changelogModule,
		Dimensions:    dimensions.NewRepo(pool),
		Domain:        domainconfig.NewRepo(pool),
		Balances: balance.New(
			countingStore{inner: balance.NewRepo(pool), reads: w.balanceReads},
			switchableCache{inner: w.cache, off: w.cacheOff},
		),
	}))
	w.t.Cleanup(w.server.Close)
	w.t.Cleanup(w.server.Close)

	w.status, w.body, w.render, w.result = 0, nil, ui.Render{}, ui.Result{}
	w.statsBatch = statsBatchResult{}
	w.lastStatsBatch = nil
	w.joined = joinAnswer{}
	w.lastMission = ndscoin.Mission{}
	w.voice = nil
	w.held = nil
	w.chest = nil
	w.hearts = ui.Hearts{}
	w.pets = ui.Pets{}
	w.saleID = ""
	w.purchaseID = ""
	w.lastStorageID = ""
	w.lastShelfID = ""
	w.withdrawalStorageID = ""
	w.currentPriceRow = ""
	w.guildTags = nil
	w.guildTagList = nil
	w.professionsSelf = professionState{}
	w.professionsRanking = nil
	w.notifSince = map[string]time.Time{}
	w.notifStats = map[string]stats{}
	w.result = ui.Result{}
	w.balanceNotes = map[string]int64{}
	dayOffset = 0
	return nil
}

// composeForTests wires the same modules as main.compose, with the repositories
// bound to the test pool. Keeping it explicit makes a new module fail here too.
func composeForTests(
	screens *menu.ScreenRepo,
	polls *poll.Repo,
	market *shop.Repo,
	chest *storage.Repo,
	bench *shelf.Repo,
	guildRepo *guilds.Repo,
) (*cqrs.Bus, *inbox.Module, *guilds.Module, *notifications.Module, *changelog.Module) {
	switches := toggles.NewModule(toggles.NewRepo(pool))
	shopModule := shop.NewModule(market, clock).SetHearts(heartstore.NewRepo(pool))
	storageModule := storage.NewModule(chest)
	shelfModule := shelf.NewModule(bench)
	iconsRepo := icon.NewRepo(pool)
	pollModule := poll.NewModule(polls, time.Now)
	mail := inbox.NewModule(inbox.NewRepo(pool), time.Now)
	clans := guilds.NewModule(guildRepo)
	coin := ndscoin.NewModule(ndscoin.NewRepo(pool), clock)
	npcContracts := contracts.NewModule(contracts.NewRepo(pool), clock)
	notify := notifications.NewModule(notifications.NewRepo(pool), mail, coin, switches, clock)
	petsModule := pets.NewModule(pets.NewRepo(pool))
	changelogModule := changelog.NewModule(changelog.NewRepo(pool), switches, clock)
	modules := []menu.Module{
		pollModule,
		shopModule,
		storageModule,
		shelfModule,
		statistics.NewModule(statistics.NewRepo(pool)),
		clans,
		ledger.NewModule(ledger.NewRepo(pool), time.Now),
		mail,
		notify,
		professions.NewModule(),
		hearts.NewModule(),
		heartrank.NewModule(heartrank.NewRepo(pool)),
		pix.NewModule(pix.NewRepo(pool)),
		coin,
		npcContracts,
		switches,
		voice.NewModule(),
		icon.NewModule(iconsRepo),
		dimensions.NewModule(dimensions.NewRepo(pool)),
		domainconfig.NewModule(domainconfig.NewRepo(pool)),
		petsModule,
		changelogModule,
	}
	kernel := menu.New(menu.Deps{Store: screens, Log: testLog, Icons: iconsRepo,
		Flags: switches, Stopped: switches, Modules: modules, Hidden: hiddenKeys()})
	bus := cqrs.NewBus(testLog)
	// The journal observes every event in the tests too: a scenario that proves
	// an event was persisted must go through the same wiring the server uses.
	cqrs.Observe(bus, "journal", journal.NewRecorder(pool).Record)
	cqrs.Query(bus, kernel.Render)
	cqrs.Command(bus, kernel.Click)
	// The direct `/nds guild <tag> <message>` chat, outside the menu.
	cqrs.Command(bus, clans.Say)
	// One module instance, used for both commands: `Restore` and `Refund` are
	// handlers on the same object, and a second `NewModule` would work but makes
	// the wiring look like two modules exist.
	cqrs.Command(bus, shopModule.Refund)
	cqrs.Command(bus, shopModule.Restore)
	cqrs.Command(bus, shopModule.CancelListing)
	cqrs.Command(bus, shopModule.TrimOrderFulfillment)
	cqrs.Command(bus, shopModule.RestoreOrderClaim)
	cqrs.Command(bus, storageModule.Restore)
	cqrs.Command(bus, storageModule.Trim)
	cqrs.Command(bus, shelfModule.Restore)
	cqrs.Command(bus, shelfModule.Trim)
	cqrs.Command(bus, petsModule.Deliver)
	cqrs.Command(bus, petsModule.Refund)
	cqrs.Query(bus, pollModule.AnnounceQueue)
	cqrs.Command(bus, pollModule.Announce)
	return bus, mail, clans, notify, changelogModule
}

// uuids fixed per name: the scenario says "Alex" and the database always gets
// the same UUID, so vote assertions do not depend on randomness.
func uuidOf(name string) string {
	switch strings.ToLower(name) {
	case "alex":
		return uuidAlex
	case "bia":
		return uuidBia
	case "caio":
		return uuidCaio
	case "pedrodkk", "admin":
		return uuidPedro
	}
	return "00000000-0000-0000-0000-" + fmt.Sprintf("%012x", len(name))
}

// adminNames is who the scenario treats as an admin. In real life Paper decides
// it; here it is what the plugin would send as `admin:true`.
var adminNames = map[string]bool{"PedroDkk": true, "UkesleyJ": true, "Thiagooxsila": true}

func isAdmin(name string) bool { return adminNames[name] }

func (w *world) open(screen, player string) error {
	admin := ""
	if isAdmin(player) {
		admin = "&admin=true"
	}
	extra := ""
	if w.pets.Available {
		if raw, err := json.Marshal(w.pets); err == nil {
			extra = "&pets=" + url.QueryEscape(string(raw))
		}
	}
	return w.getScreenRaw(fmt.Sprintf("%s/v1/screens/%s?uuid=%s&name=%s%s%s",
		w.server.URL, screen, uuidOf(player), player, admin, extra))
}

// getScreenRaw requests an already built screen URL and stores status/render in
// the world. It exists apart from `open` because the profile sends statistics in
// the query and should not give the other menus six ignored parameters.
// openEncoded opens a screen the way the PLUGIN does: the id goes through
// `URLEncoder.encode`, so every `:` becomes `%3A`.
//
// This is not a stylistic variant of `open`. The real client encodes, the raw
// `:` in `open` does not, and the difference hid a shipped bug: slugged screens
// (`shop:<uuid>`, the keypads, a voting, a voice group) answered 404 in the game
// while every test was green.
func (w *world) openEncoded(screen, player string) error {
	// `url.QueryEscape`, not `PathEscape`: the plugin calls
	// `URLEncoder.encode`, which is the query encoder and DOES escape `:`.
	// `PathEscape` leaves `:` alone, and a test using it would prove nothing.
	return w.getScreenRaw(fmt.Sprintf("%s/v1/screens/%s?uuid=%s&name=%s",
		w.server.URL, url.QueryEscape(screen), uuidOf(player), player))
}

func (w *world) getScreenRaw(url string) error {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("X-Api-Key", apiKey)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	w.status = resp.StatusCode
	w.body, err = io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	w.render = ui.Render{}
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(w.body, &w.render); err != nil {
			return fmt.Errorf("decode menu: %w (body: %s)", err, w.body)
		}
	}
	return nil
}

func (w *world) get(screen string, headers map[string]string) error {
	req, err := http.NewRequest(http.MethodGet, w.server.URL+"/v1/screens/"+screen, nil)
	if err != nil {
		return err
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	w.status = resp.StatusCode
	w.body, err = io.ReadAll(resp.Body)
	return err
}

func (w *world) click(screen, player string, slot *int, key string) error {
	return w.clickWithStats(screen, player, slot, key, nil)
}

// clickWithStats is the normal click plus the `stats` object in the body. It
// exists because the RANKING (one line per mob/block/item) does not fit in a URL:
// only the totals travel in the GET query; the list rides the click.
func (w *world) clickWithStats(screen, player string, slot *int, key string, s *stats) error {
	payload := map[string]any{
		"screen": screen,
		"player": map[string]string{"uuid": uuidOf(player), "name": player},
	}
	if slot != nil {
		payload["slot"] = *slot
	}
	if key != "" {
		payload["key"] = key
	}
	if isAdmin(player) {
		payload["admin"] = true
	}
	if s != nil {
		payload["stats"] = s.body()
	}
	// The plugin sends the voice snapshot on EVERY click while the voice screen
	// is open, so the generic click carries it too. Without that, a scenario
	// would click a group without saying whether it has a password.
	if w.voice != nil {
		payload["voice"] = w.voice.body()
	}
	// The plugin always serializes the item in the hand: the API decides whether
	// the click cares about it. Sending it only for the deposit would hide the
	// case where a stale hand reaches a screen that does not use it.
	if w.held != nil {
		payload["held"] = w.held
	}
	if w.chest != nil {
		payload["chest"] = w.chest
	}
	return w.postClick(payload)
}

// clickWithChest is a confirm/cancel click of a temporary chest. The stacks
// deposited by the player ride the click, just like held.
func (w *world) clickWithChest(screen, player, key string, chest []ui.ChestItem) error {
	payload := map[string]any{
		"screen": screen,
		"player": map[string]string{"uuid": uuidOf(player), "name": player},
		"key":    key,
	}
	if isAdmin(player) {
		payload["admin"] = true
	}
	if w.voice != nil {
		payload["voice"] = w.voice.body()
	}
	if chest != nil {
		payload["chest"] = chest
	}
	return w.postClick(payload)
}

// answer returns a text to a prompt (the "typed in chat" part).
func (w *world) answer(screen, player, prompt, text string) error {
	payload := map[string]any{
		"screen": screen,
		"player": map[string]string{"uuid": uuidOf(player), "name": player},
		"prompt": prompt,
		"text":   text,
		"admin":  isAdmin(player),
	}
	if w.held != nil {
		payload["held"] = w.held
	}
	return w.postClick(payload)
}

func (w *world) postClick(payload map[string]any) error {
	// The online roster travels ON CLICK, as the plugin sends when opening a screen that
	// draws heads. The explicit `hearts` of a click (Pix's `clickHearts`)
	// takes precedence: an empty portrait is a case the test wants to prove.
	if _, explicit := payload["hearts"]; !explicit && len(w.hearts.Roster) > 0 {
		payload["hearts"] = w.hearts
	}
	if _, explicit := payload["pets"]; !explicit && w.pets.Available {
		payload["pets"] = w.pets
	}
	if w.materials != nil {
		if _, explicit := payload["materials"]; !explicit {
			payload["materials"] = w.materials
		}
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	req, err := http.NewRequest(http.MethodPost, w.server.URL+"/v1/click", strings.NewReader(string(raw)))
	if err != nil {
		return err
	}
	req.Header.Set("X-Api-Key", apiKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	w.status = resp.StatusCode
	w.body, err = io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	w.result = ui.Result{}
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(w.body, &w.result); err != nil {
			return fmt.Errorf("decode click: %w (body: %s)", err, w.body)
		}
		if w.result.Open != nil {
			w.render = *w.result.Open
		}
	}
	return nil
}

// item returns the rendered item of a slot. It does not use the database: the
// assertion is about what the plugin would receive.
func (w *world) item(slot int) (ui.Item, bool) {
	for _, it := range w.render.Items {
		if it.Slot == slot {
			return it, true
		}
	}
	return ui.Item{}, false
}

// itemNamed finds an item by NAME (colour stripped). That is how a scenario
// talks: the player clicks "Votação", not slot 10.
func (w *world) itemNamed(name string) (ui.Item, bool) {
	for _, it := range w.render.Items {
		if strings.EqualFold(strings.TrimSpace(ui.StripColors(it.Name)), strings.TrimSpace(ui.StripColors(name))) {
			return it, true
		}
	}
	return ui.Item{}, false
}

// countKeys counts the DERIVED rows of a list by their click keys. A name can
// repeat between two kinds of rows ("Loja" as title and as button), a key
// prefix cannot. Only the LIST BAND counts (slots 9..44): the fixed controls
// ("forbes.info", "forbes.back") share the prefix but are not rows, the pager
// arrows ("forbes.page.next") live outside the band, and the generic glass of
// an unused slot carries the screen's own prefix ("forbes.glass.12").
func (w *world) countKeys(prefix string, want int) error {
	got := 0
	for _, it := range w.render.Items {
		if !strings.HasPrefix(it.Key, prefix) || it.Slot < 9 || it.Slot > 44 {
			continue
		}
		if strings.Contains(it.Key, ".glass.") || strings.Contains(it.Key, ".filler.") {
			continue
		}
		got++
	}
	if got != want {
		return fmt.Errorf("menu %q shows %d items with key prefix %q, expected %d", w.render.Screen, got, prefix, want)
	}
	return nil
}

func (w *world) headOf(name string) (ui.Item, bool) {
	for _, it := range w.render.Items {
		if it.Head != nil && strings.EqualFold(it.Head.Name, name) {
			return it, true
		}
	}
	return ui.Item{}, false
}

func ptr(i int) *int { return &i }

func (w *world) now() time.Time { return time.Now() }

/* -------------------------------------------------------------------- steps */

func registerSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^a test server with the seed applied$`, func() error {
		// reset already ran in Before; nothing to do but confirm the seed landed.
		// The home is now v2; `main` was deliberately removed.
		if _, _, err := w.screens.Screen(context.Background(), "nds"); err != nil {
			return fmt.Errorf("seed has no nds screen: %w", err)
		}
		return nil
	})

	sc.Step(`^the player "([^"]*)" opens the menu "([^"]*)"$`, func(player, screen string) error {
		return w.open(screen, player)
	})

	sc.Step(`^the player "([^"]*)" clicks slot (\d+)$`, func(player string, slot int) error {
		return w.click(w.render.Screen, player, ptr(slot), "")
	})

	sc.Step(`^the player "([^"]*)" clicks the key of slot (\d+)$`, func(player string, slot int) error {
		it, ok := w.item(slot)
		if !ok {
			return fmt.Errorf("slot %d is not rendered", slot)
		}
		return w.click(w.render.Screen, player, nil, it.Key)
	})

	sc.Step(`^the player "([^"]*)" clicks the item "([^"]*)"$`, func(player, name string) error {
		it, ok := w.itemNamed(name)
		if !ok {
			return fmt.Errorf("menu %q has no item %q", w.render.Screen, name)
		}
		return w.click(w.render.Screen, player, nil, it.Key)
	})

	sc.Step(`^the player "([^"]*)" types "([^"]*)" at the prompt "([^"]*)"$`,
		func(player, text, prompt string) error {
			return w.answer(w.render.Screen, player, prompt, text)
		})

	sc.Step(`^the response is (\d+)$`, func(code int) error {
		if w.status != code {
			return fmt.Errorf("status %d, expected %d (body: %s)", w.status, code, w.body)
		}
		return nil
	})

	sc.Step(`^the player "([^"]*)" tries to click the key "([^"]*)" of the menu "([^"]*)"$`,
		func(player, key, screen string) error {
			return w.click(screen, player, nil, key)
		})

	sc.Step(`^the response is ok$`, func() error {
		if !w.result.OK {
			return fmt.Errorf("result not ok: %s", w.body)
		}
		return nil
	})

	sc.Step(`^the response is not ok$`, func() error {
		if w.result.OK {
			return fmt.Errorf("result ok, expected refusal: %s", w.body)
		}
		return nil
	})

	sc.Step(`^the response closes the menu$`, func() error {
		if !w.result.Close {
			return fmt.Errorf("result does not close: %s", w.body)
		}
		return nil
	})

	sc.Step(`^the response does not open a menu$`, func() error {
		if w.result.Open != nil {
			return fmt.Errorf("result opened %q, expected nothing", w.result.Open.Screen)
		}
		return nil
	})

	sc.Step(`^the open menu is "([^"]*)"$`, func(screen string) error {
		if w.render.Screen != screen {
			return fmt.Errorf("open menu %q, expected %q", w.render.Screen, screen)
		}
		return nil
	})

	sc.Step(`^the open menu is not "([^"]*)"$`, func(screen string) error {
		if w.render.Screen == screen {
			return fmt.Errorf("open menu is %q, and it should not be", screen)
		}
		return nil
	})

	sc.Step(`^the open menu has the title "([^"]*)"$`, func(title string) error {
		if w.render.Title != title {
			return fmt.Errorf("title %q, expected %q", w.render.Title, title)
		}
		return nil
	})

	sc.Step(`^the open menu has (\d+) slots$`, func(size int) error {
		if w.render.Size != size {
			return fmt.Errorf("size %d, expected %d", w.render.Size, size)
		}
		return nil
	})

	sc.Step(`^the open menu has the item "([^"]*)"$`, func(name string) error {
		if _, ok := w.itemNamed(name); !ok {
			return fmt.Errorf("menu %q has no item %q", w.render.Screen, name)
		}
		return nil
	})

	sc.Step(`^the open menu does not have the item "([^"]*)"$`, func(name string) error {
		if _, ok := w.itemNamed(name); ok {
			return fmt.Errorf("menu %q has item %q, expected it absent", w.render.Screen, name)
		}
		return nil
	})

	// A PLAYER_HEAD without a `head` is Steve for everybody: the plugin draws
	// the default skin when the item carries no name and UUID. The assertion
	// reads both fields, because a head with the wrong UUID is as wrong as none.
	sc.Step(`^the item "([^"]*)" has the head of "([^"]*)"$`, func(item, player string) error {
		it, ok := w.itemNamed(item)
		if !ok {
			return fmt.Errorf("menu %q has no item %q", w.render.Screen, item)
		}
		if it.Head == nil {
			return fmt.Errorf("item %q (slot %d) has no head: Steve would be drawn", item, it.Slot)
		}
		if it.Head.Name != player {
			return fmt.Errorf("item %q has the head of %q, expected %q", item, it.Head.Name, player)
		}
		// The UUID is the skin's identity; the NAME is only the fallback for an
		// offline-mode lookup. The fixtures carry their own UUIDs (the plugin
		// sends what Paper knows), so the check is "carries one", not "equals
		// this test's hash".
		if it.Head.UUID == "" {
			return fmt.Errorf("item %q has a head without uuid: the skin would not load", item)
		}
		return nil
	})

	// The same head rule, addressed by SLOT: a control that moved rows must
	// still carry the viewer's skin where the seed put the face.
	sc.Step(`^the item in slot (\d+) has the head of "([^"]*)"$`, func(slot int, player string) error {
		it, ok := w.item(slot)
		if !ok {
			return fmt.Errorf("slot %d is empty, expected the head of %q", slot, player)
		}
		if it.Head == nil {
			return fmt.Errorf("slot %d (%q) has no head: Steve would be drawn", slot, ui.StripColors(it.Name))
		}
		if it.Head.Name != player {
			return fmt.Errorf("slot %d has the head of %q, expected %q", slot, it.Head.Name, player)
		}
		if it.Head.UUID == "" {
			return fmt.Errorf("slot %d has a head without uuid: the skin would not load", slot)
		}
		return nil
	})

	// A slot is one key in the map the plugin draws: two items in the same slot
	// means one overwrites the other in the client — whoever arrives later wins,
	// and the player sees a menu the API did not "send".
	sc.Step(`^the open menu does not have two items in the same slot$`, func() error {
		seen := map[int]string{}
		for _, it := range w.render.Items {
			if prev, ok := seen[it.Slot]; ok {
				return fmt.Errorf("slot %d has two items: %q and %q", it.Slot, prev, it.Key)
			}
			seen[it.Slot] = it.Key
		}
		return nil
	})

	sc.Step(`^the message mentions "([^"]*)"$`, func(needle string) error {
		if !strings.Contains(strings.ToLower(ui.StripColors(w.result.Message)), strings.ToLower(needle)) {
			return fmt.Errorf("message %q does not mention %q", w.result.Message, needle)
		}
		return nil
	})

	sc.Step(`^the message does not mention "([^"]*)"$`, func(needle string) error {
		if strings.Contains(strings.ToLower(ui.StripColors(w.result.Message)), strings.ToLower(needle)) {
			return fmt.Errorf("message %q mentions %q", w.result.Message, needle)
		}
		return nil
	})

	sc.Step(`^the response asks for text in chat$`, func() error {
		if w.result.Prompt == nil {
			return fmt.Errorf("result without prompt: %s", w.body)
		}
		return nil
	})

	// The value the anvil field is pre-filled with. It is what makes "type the
	// word" a "take the item": the player reads the expected answer instead of
	// typing over a placeholder.
	sc.Step(`^the prompt expects the text "([^"]*)"$`, func(value string) error {
		if w.result.Prompt == nil {
			return fmt.Errorf("result without prompt: %s", w.body)
		}
		if w.result.Prompt.Value != value {
			return fmt.Errorf("prompt value %q, expected %q: %s",
				w.result.Prompt.Value, value, w.body)
		}
		return nil
	})

	sc.Step(`^I request the menu "([^"]*)" without the API key$`, func(screen string) error {
		return w.get(screen, nil)
	})

	sc.Step(`^I request the menu "([^"]*)" with the wrong API key$`, func(screen string) error {
		return w.get(screen, map[string]string{"X-Api-Key": "not-this-one"})
	})

	sc.Step(`^I request the menu "([^"]*)" with the uuid "([^"]*)"$`, func(screen, uuid string) error {
		return w.get(screen+"?uuid="+uuid+"&name=Alex", map[string]string{"X-Api-Key": apiKey})
	})

	sc.Step(`^a menu "([^"]*)" defined only in the database with the item in slot (\d+) opening "([^"]*)"$`,
		func(screen string, slot int, target string) error {
			return w.insertScreen(screen, "&aExtra", map[int]string{
				slot: fmt.Sprintf(`{"type":"open","screen":%q}`, target),
			})
		})

	sc.Step(`^a menu "([^"]*)" with the item in slot (\d+) showing the player's name$`,
		func(screen string, slot int) error {
			ctx := context.Background()
			if err := w.insertScreen(screen, "&aExtra", nil); err != nil {
				return err
			}
			_, err := pool.Exec(ctx, `
				INSERT INTO content.screen_items (screen_id, slot, key, material, name, lore)
				VALUES ($1, $2, 'extra.profile', 'PAPER', '&eOlá, {player}', '["&7Jogador: &f{player}"]')
				ON CONFLICT (screen_id, slot) DO UPDATE
				SET name = EXCLUDED.name, lore = EXCLUDED.lore`, screen, slot)
			return err
		})

	sc.Step(`^the item in slot (\d+) has the action "([^"]*)"$`, func(slot int, want string) error {
		it, ok := w.item(slot)
		if !ok {
			return fmt.Errorf("slot %d is not rendered", slot)
		}
		a, err := w.screens.ItemActionByKey(context.Background(), baseScreen(w.render.Screen), it.Key)
		if err != nil {
			return err
		}
		if a.Type != want {
			return fmt.Errorf("action of slot %d is %q, expected %q", slot, a.Type, want)
		}
		return nil
	})

	sc.Step(`^the lore of slot (\d+) mentions "([^"]*)"$`, func(slot int, needle string) error {
		it, ok := w.item(slot)
		if !ok {
			return fmt.Errorf("slot %d is not rendered", slot)
		}
		return loreContains(it.Lore, needle)
	})

	sc.Step(`^the lore of the item "([^"]*)" mentions "([^"]*)"$`, func(name, needle string) error {
		it, ok := w.itemNamed(name)
		if !ok {
			return fmt.Errorf("menu %q has no item %q", w.render.Screen, name)
		}
		return loreContains(it.Lore, needle)
	})

	sc.Step(`^the lore of the item "([^"]*)" does not mention "([^"]*)"$`, func(name, needle string) error {
		it, ok := w.itemNamed(name)
		if !ok {
			return fmt.Errorf("menu %q has no item %q", w.render.Screen, name)
		}
		for _, l := range it.Lore {
			if strings.Contains(ui.StripColors(l), needle) {
				return fmt.Errorf("lore of %q mentions %q: %v", name, needle, it.Lore)
			}
		}
		return nil
	})
}

func loreContains(lore []string, needle string) error {
	// Case-insensitive like `the message mentions`: "mentions" does not ask for
	// case, and a bold lore starts with a capital for style.
	for _, l := range lore {
		if strings.Contains(strings.ToLower(ui.StripColors(l)), strings.ToLower(needle)) {
			return nil
		}
	}
	return fmt.Errorf("lore (%v) does not mention %q", lore, needle)
}

// baseScreen is the template that draws an id with a suffix. It mirrors
// `menu.ParseScreenID`.
func baseScreen(id string) string {
	base, _ := menu.ParseScreenID(id)
	return base
}

// insertScreen creates a screen straight in the database. It is the test of the
// most important contract of the service: a new menu needs no deploy.
func (w *world) insertScreen(id, title string, items map[int]string) error {
	ctx := context.Background()
	_, err := pool.Exec(ctx, `
		INSERT INTO content.screens (id, title, size) VALUES ($1, $2, 27)
		ON CONFLICT (id) DO NOTHING`, id, title)
	if err != nil {
		return err
	}
	for slot, action := range items {
		_, err = pool.Exec(ctx, `
			INSERT INTO content.screen_items (screen_id, slot, key, material, name, action)
			VALUES ($1, $2, $3, 'PAPER', '&fItem', $4::jsonb)
			ON CONFLICT (screen_id, slot) DO UPDATE SET action = EXCLUDED.action`,
			id, slot, fmt.Sprintf("%s.item.%d", id, slot), action)
		if err != nil {
			return err
		}
	}
	return nil
}

// hiddenKeys mirrors the server's wiring (main.go): the seed rows a module
// hides while it is off. It lives here so a scenario proves the SWITCH, not a
// different kernel configuration than production runs.
func hiddenKeys() map[string][]menu.Hidden {
	out := map[string][]menu.Hidden{}
	for base, keys := range hearts.HiddenKeys() {
		for _, key := range keys {
			out[base] = append(out[base], menu.Hidden{Key: key, Module: hearts.Name})
		}
	}
	for base, keys := range pix.HiddenKeys() {
		for _, key := range keys {
			out[base] = append(out[base], menu.Hidden{Key: key, Module: pix.Name})
		}
	}
	for base, keys := range guilds.HiddenKeys() {
		for _, key := range keys {
			out[base] = append(out[base], menu.Hidden{Key: key, Module: guilds.Name})
		}
	}
	for base, keys := range notifications.HiddenKeys() {
		for _, key := range keys {
			out[base] = append(out[base], menu.Hidden{Key: key, Module: notifications.Name})
		}
	}
	for base, keys := range voice.HiddenKeys() {
		for _, key := range keys {
			out[base] = append(out[base], menu.Hidden{Key: key, Module: voice.Name})
		}
	}
	for base, keys := range pets.HiddenKeys() {
		for _, key := range keys {
			out[base] = append(out[base], menu.Hidden{Key: key, Module: pets.Name})
		}
	}
	for base, keys := range changelog.HiddenKeys() {
		for _, key := range keys {
			out[base] = append(out[base], menu.Hidden{Key: key, Module: changelog.Name})
		}
	}
	return out
}
