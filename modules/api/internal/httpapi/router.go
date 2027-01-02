// Package httpapi is the HTTP boundary of the menu service: the plugin talks only
// to these routes, and the rest of the service does not know there is a Minecraft
// server on the other side.
//
// ## Why the key is compared in constant time
//
// The plugin sends `X-Api-Key` on every request. Comparing with `==` leaks, through
// the response time, how many leading bytes of the key are right — and the key does
// not change, so the leak is permanent. `subtle.ConstantTimeCompare` costs nothing
// and closes that.
//
// ## Why admin is a boolean in the body, and not a second key
//
// Paper decides who is an admin (`nascerdosol.admin`), because that is where the
// permission already exists and is editable by the operator. The plugin sends
// `admin: true` only after checking. A second admin key in the API would not know
// who is who and would be one more secret to rotate.
package httpapi

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/balance"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/changelog"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/chestsim"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/dimensions"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/heartstore"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/inbox"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/notifications"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/pets"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/portal"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/professionstore"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/shelf"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/shop"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/statistics"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/storage"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/metrics"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/portalweb"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/errs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// MaxBodyBytes caps a click body. The largest one carries the full rankings
// (~50 rows per axis), so 64 KiB is generous and still rejects junk.
const MaxBodyBytes = 1 << 18

// statsQueryPrefix is the prefix of the statistics keys in the query string.
//
// Why in the SAME request as the menu instead of a separate POST: the number must
// be the one from the instant the player opened the profile. Two calls open a
// window where the render carries an older reading — and, worse, a failing call
// leaves the profile waiting for something that never comes.
const statsQueryPrefix = "st_"

// voiceQueryKey carries the voice snapshot.
//
// Why JSON in a single parameter, and not flat keys like the statistics: a group
// has members, and members are a list of lists. `voice_g0_m1_name` is not a
// format, it is a schema invented in the key name — and a positional list breaks
// on the first group with no member. The whole snapshot fits one field because it
// is already JSON on the other side.
const voiceQueryKey = "voice"

// professionsQueryKey carries the professions portrait the plugin sent: the
// viewer's own line, the profession catalog and (on the ranking screen)
// everybody else. One key and one object, the same shape `voice` uses — three
// flat keys would let a half-arrived payload claim a catalog it does not have.
const professionsQueryKey = "professions"

// heartsQueryKey carries the heart collection portrait: the catalog, what the
// viewer owns and the online roster. It is the same one-object pattern, for the
// same reason — the API cannot read a chest or an ownership table.
const heartsQueryKey = "hearts"

// petsQueryKey carries the pet portrait (collection, species catalog, roster).
// It rides the click body for the same reason as hearts: the catalog does not
// fit the ingress URL budget.
const petsQueryKey = "pets"

// Handlers carries the bus and the key.
type Handlers struct {
	Bus     *cqrs.Bus
	Storage *storage.Repo
	Shelf   *shelf.Repo
	APIKey  string
	Log     *slog.Logger
	// Icons supplies the runtime icon overrides for GET /v1/icons. Nil
	// disables the route: the menu keeps rendering with the defaults, only the
	// native chest stops following the editor. Structural interface so the
	// icon package stays out of the HTTP layer.
	Icons IconSource
	// Metrics records traffic for Prometheus. Nil disables instrumentation —
	// the tests that do not care about metrics pass nil and get none, instead of
	// a global registry that leaks counters between scenarios.
	Metrics *metrics.Metrics
	// Balances is the wallet aggregate the sidebar reads. Nil disables the route.
	Balances *balance.Service
	// Stats receives the snapshot sweep. Nil disables the batch route — a test
	// that does not care about statistics gets no route instead of a nil panic.
	Stats StatsSink
	// Hearts is the dumb mirror of the NDSHearts plugin's ownership. Nil
	// disables the persistence routes: the menu keeps rendering the portrait
	// the plugin sends, which never reads these tables.
	Hearts *heartstore.Repo
	// Professions is the dumb mirror of the NDSProfessions plugin's player rows,
	// settings and ability blocks. Nil disables the persistence routes; the
	// profession portrait keeps coming from the plugin in every request.
	Professions *professionstore.Repo
	// Welcome grants the one-time first-join bonus. Nil disables the route.
	Welcome WelcomeSink
	// Adjust moves a wallet by a signed amount (charge/refund). Nil disables
	// the route, and `/nds ai` answers "não configurado" instead of charging.
	Adjust WalletAdjuster
	// Inbox serves the structured novidades (JSON). Nil disables the route; the
	// chest keeps drawing the same data through the menu renderer.
	Inbox InboxSource
	// Guilds serves the tag map behind `%ndsguilds_tag%`. The rest of the
	// guilds feature is a screen in `/nds`; only the TAB line needs a route.
	// Nil disables the route.
	Guilds GuildTagsSource
	// Notifications serves the live feed the plugin drains every few seconds.
	// Nil disables the route; the menus keep working, the player simply stops
	// receiving on-screen notices.
	Notifications NotificationsSource
	// Changelog serves the newest published entry to the world board. Nil
	// disables the route; the admin screen still works through the bus.
	Changelog ChangelogSource
	// Dimensions owns the paid Nether/The End passes: resolved config, atomic
	// purchase, session lifecycle and the next-login return marker. Nil
	// disables the routes.
	Dimensions *dimensions.Repo
	// Domain serves the central economy/currency/rule catalogue resolved from
	// `ops.server_settings`. Nil disables the route.
	Domain DomainConfigSource
	// Craude answers `/nds ai` questions from the current server sources. Nil
	// disables the route; the plugin sees a failed call and refunds the coins.
	Craude CraudeAnswerer
	// ChestSim owns locks and migration.
	ChestSim *chestsim.Service
	// Portal is the browser portal backend: sessions, link codes, player tabs
	// and the admin panel. Nil disables the portal API routes (the static SPA
	// still serves the shell and JSON 404s).
	Portal *portal.Service
	// portalLimiter throttles failed link/dev attempts per IP in memory.
	portalLimiter *portalRateLimiter
}

// IconSource is what GET /v1/icons reads: icon id → what replaces the default.
type IconSource interface {
	IconOverrides(ctx context.Context) (map[string]ui.IconOverride, error)
}

// StatsSink receives the snapshot sweep. Structural interface for the same reason
// as IconSource: the HTTP layer stays out of the statistics package's concrete
// repo, and a nil sink disables the route.
type StatsSink interface {
	UpsertBatch(ctx context.Context, rows []statistics.Row) (int, error)
}

// InboxSource is the structured read of the inbox. The chest draws the data
// through the menu renderer; this interface exposes the SAME snapshot as JSON so
// a future SSE (or the web panel) can stream it without parsing menu slots.
type InboxSource interface {
	Feed(ctx context.Context, playerUUID string) (inbox.Snapshot, error)
}

// NotificationsSource is the live feed. It is a read of the same derived rows
// the inbox draws, filtered per player, plus the notices and guild invites.
type NotificationsSource interface {
	Feed(ctx context.Context, requests []notifications.FeedRequest) (notifications.Answer, error)
}

// ChangelogSource is the newest published changelog entry, read by the world
// board. Publishing is not exposed here: the admin screen owns it.
type ChangelogSource interface {
	Latest(ctx context.Context) (changelog.Snapshot, error)
}

// NewRouter mounts the routes. `/healthz` is public (the kubelet probe cannot send
// the key); everything else requires `X-Api-Key`.
func NewRouter(h *Handlers) http.Handler {
	router := chi.NewRouter()
	// Registered with `router.Use`, not wrapped around the returned handler: the
	// metrics middleware reads `chi.RouteContext(r.Context())`, which only exists
	// after chi's mux has put it there. Wrapped outside, every series would be
	// `unmatched`.
	if h.Metrics != nil {
		router.Use(h.Metrics.Middleware(h.Log))
	}
	router.Use(recoverPanic(h.Log))

	router.Get("/healthz", h.Healthz)

	// Browser portal API: outside the apiKey group because the browser cannot
	// hold the plugin key; it authenticates with the session cookie instead.
	if h.Portal != nil {
		h.portalLimiter = newPortalRateLimiter()
	}
	h.registerPortalAPI(router)
	// Unknown /api/portal paths are JSON 404 for any method (portalweb alone
	// only answers GET/HEAD).
	router.Handle("/api/portal", http.HandlerFunc(portalNotFound))
	router.Handle("/api/portal/*", http.HandlerFunc(portalNotFound))

	router.Group(func(router chi.Router) {
		router.Use(h.apiKey)
		router.Get("/v1/screens/{id}", h.Screen)
		router.Post("/v1/click", h.Click)
		router.Get("/v1/icons", h.ListIcons)
		if h.Portal != nil {
			router.Post("/v1/portal/link-codes", h.PortalLinkCode)
		}
		// The sidebar's aggregate: every coin balance of the players on screen,
		// in one request. The plugin redraws it once a second.
		router.Get("/v1/wallets", h.Wallets)
		// Signed wallet movement: `/nds ai` charges before the model call and
		// refunds when the gateway fails. One route for both directions.
		if h.Adjust != nil {
			router.Post("/v1/wallets/adjust", h.AdjustWallet)
		}
		// The sweep's batch: the statistics of EVERY player, read from the world
		// files by the CronJob. One request, one transaction.
		router.Post("/v1/stats/batch", h.StatsBatch)
		// The poll RESULT queue: the plugin polls it and broadcasts each line to
		// everyone. It is a route and not a menu render because the audience is
		// the whole server, not the player holding the chest open.
		router.Get("/v1/announcements", h.Announcements)
		router.Post("/v1/announcements/{id}", h.MarkAnnounced)
		// The tag the TAB draws: the only guild data that does not fit on a
		// `/nds` screen. Guild, role, members and chat never come through here.
		if h.Guilds != nil {
			router.Get("/v1/guilds/tags", h.GuildTags)
			// The direct `/nds guild <tag> <message>` chat: one line, without opening
			// a chest. The message enters the SAME table the feed reads.
			router.Post("/v1/guilds/say", h.GuildSay)
		}
		router.Get("/v1/storage", h.GetStorage)
		router.Post("/v1/storage/sync", h.SyncStorage)
		router.Get("/v1/shelf", h.GetShelf)
		router.Post("/v1/shelf/sync", h.SyncShelf)
		router.Post("/v1/sales/{id}/refund", h.RefundSale)
		// Pets: delivery confirmation and refund of a charged pet purchase.
		router.Post("/v1/pets/purchases/{id}/deliver", h.PetPurchaseDeliver)
		router.Post("/v1/pets/purchases/{id}/refund", h.PetPurchaseRefund)

		// The plugin reports a join here; the route credits the one-time
		// welcome bonus. A route and not part of a screen render because the
		// player may never open the menu on their first session.
		if h.Welcome != nil {
			router.Post("/v1/players/joined", h.Joined)
		}
		// The novidades as JSON: the badge number and the events inside the
		// window. It reads the SAME tables the chest renderer does and does NOT
		// move the watermark; it exists so a future SSE/panel streams the same
		// truth instead of re-deriving the query.
		if h.Inbox != nil {
			router.Get("/v1/inbox", h.InboxSnapshot)
		}
		// The live feed: the plugin sends the ONLINE roster in a batch and receives
		// what happened since each player's last notice. It is pure read; the
		// cursor lives in the notifier's memory.
		if h.Notifications != nil {
			router.Post("/v1/notifications", h.NotificationsFeed)
		}
		// The changelog board: the plugin reads only the most recent entry, which
		// is what the TextDisplay in the world draws. Publishing remains only
		// through the admin panel (no write route).
		if h.Changelog != nil {
			router.Get("/v1/changelog", h.ChangelogLatest)
		}
		// Central domain settings: the resolved catalogue for API-native code and
		// the Java plugins. Editing lives in the admin panel, never on this route.
		if h.Domain != nil {
			router.Get("/v1/nds-domain/config", h.DomainConfig)
		}
		// NDSDimensions: paid passes for Nether/The End. The API decides
		// price/duration and debits the wallet in the same transaction as the session.
		if h.Dimensions != nil {
			router.Get("/v1/nds-dimensions/config", h.DimensionsConfig)
			router.Post("/v1/nds-dimensions/purchase", h.DimensionsPurchase)
			router.Post("/v1/nds-dimensions/sessions/end", h.DimensionsEnd)
			router.Post("/v1/nds-dimensions/return/claim", h.DimensionsClaimReturn)
			router.Get("/v1/nds-dimensions/active", h.DimensionsActive)
			router.Put("/v1/nds-dimensions/spawns/{dim}", h.DimensionsSetSpawn)
		}
		if h.ChestSim != nil {
			router.Get("/v1/chestsim/state", h.ChestSimState)
			router.Post("/v1/chestsim/containers/ensure", h.ChestSimEnsure)
			router.Post("/v1/chestsim/containers/authorize", h.ChestSimAuthorize)
			router.Post("/v1/chestsim/containers/delete", h.ChestSimDelete)
			router.Post("/v1/chestsim/containers/move", h.ChestSimMove)
			router.Post("/v1/chestsim/trusted/add", h.ChestSimTrustedAdd)
			router.Post("/v1/chestsim/trusted/remove", h.ChestSimTrustedRemove)
			router.Post("/v1/chestsim/password/set", h.ChestSimPasswordSet)
			router.Post("/v1/chestsim/password/remove", h.ChestSimPasswordRemove)
			router.Post("/v1/chestsim/password/verify", h.ChestSimPasswordVerify)
			router.Post("/v1/chestsim/hopper/face", h.ChestSimHopperFace)
			router.Post("/v1/chestsim/hopper/faces", h.ChestSimHopperFaces)
			router.Post("/v1/chestsim/migrate", h.ChestSimMigrate)
			router.Get("/v1/chestsim/stats", h.ChestSimStats)
		}
		// `/nds ai`: a question answered only from the server's real sources
		// (configs and datapacks read from the panel), with read-only tools. The AI
		// key and the panel token stay only in the API.
		if h.Craude != nil {
			router.Post("/v1/craude/ask", h.CraudeAsk)
		}
		router.Post("/v1/listings/{id}/restore", h.RestoreListing)
		router.Post("/v1/listings/{id}/cancel", h.CancelListing)
		router.Post("/v1/storage/{id}/restore", h.RestoreStorage)
		router.Post("/v1/storage/{id}/trim", h.TrimStorage)
		router.Post("/v1/shelf/{id}/restore", h.RestoreShelf)
		router.Post("/v1/shelf/{id}/trim", h.TrimShelf)
		router.Post("/v1/orders/fulfillments/{id}/trim", h.TrimOrderFulfillment)
		router.Post("/v1/orders/claims/{id}/restore", h.RestoreOrderClaim)

		// NDSHearts persistence: a dumb mirror of the plugin's ownership,
		// progress and cooldowns. The game server may live outside the cluster
		// and cannot reach Postgres directly; the public API is the bridge.
		// Nothing here feeds the collection screen — the portrait keeps coming
		// from the plugin in every request.
		if h.Hearts != nil {
			router.Get("/v1/nds-hearts/owners", h.ListHeartOwners)
			router.Put("/v1/nds-hearts/owners/{kind}", h.PutHeartOwner)
			router.Delete("/v1/nds-hearts/owners/{kind}", h.DeleteHeartOwner)
			router.Delete("/v1/nds-hearts/owners", h.DeleteHeartOwners)
			router.Get("/v1/nds-hearts/progress/{uuid}", h.GetHeartProgress)
			router.Put("/v1/nds-hearts/progress/{uuid}/{kind}", h.PutHeartProgress)
			router.Delete("/v1/nds-hearts/progress/{uuid}/{kind}", h.DeleteHeartProgressKind)
			router.Delete("/v1/nds-hearts/progress/{uuid}", h.DeleteHeartProgress)
			router.Get("/v1/nds-hearts/cooldowns/{uuid}", h.GetHeartCooldowns)
			router.Get("/v1/nds-hearts/cooldowns/{uuid}/{ability}", h.GetHeartCooldown)
			router.Put("/v1/nds-hearts/cooldowns/{uuid}/{ability}", h.PutHeartCooldown)
		}

		// NDSProfessions persistence: a dumb mirror of the plugin's player rows,
		// server settings and placed ability blocks. The plugin loads its snapshot
		// on boot and writes asynchronously; the menu keeps reading the portrait
		// the plugin sends in every request.
		if h.Professions != nil {
			router.Get("/v1/nds-professions/players", h.ListProfessionPlayers)
			router.Get("/v1/nds-professions/players/{uuid}", h.GetProfessionPlayer)
			router.Put("/v1/nds-professions/players", h.PutProfessionPlayers)
			router.Put("/v1/nds-professions/players/{uuid}", h.PutProfessionPlayer)
			router.Get("/v1/nds-professions/settings", h.ListProfessionSettings)
			router.Put("/v1/nds-professions/settings/{key}", h.PutProfessionSetting)
			router.Delete("/v1/nds-professions/settings/{key}", h.DeleteProfessionSetting)
			router.Delete("/v1/nds-professions/settings", h.DeleteProfessionSettingsPrefix)
			router.Get("/v1/nds-professions/blocks", h.ListProfessionBlocks)
			router.Put("/v1/nds-professions/blocks", h.PutProfessionBlock)
			router.Delete("/v1/nds-professions/blocks/{world}/{x}/{y}/{z}", h.DeleteProfessionBlock)
			router.Post("/v1/nds-professions/import", h.ImportProfessionLegacy)
		}
	})

	// Static SPA fallback registered last: portalweb returns JSON 404 for any
	// leftover /api/, /v1/, /healthz or /metrics path and serves the SPA for
	// everything else.
	router.Handle("/*", portalweb.Handler())
	return router
}

// idParam reads the `{id}` path parameter, UNESCAPED.
//
// ## Why the parameter needs decoding at all
//
// The plugin builds the screen URL with Java's `URLEncoder.encode(screenId)`, so
// `shop:<uuid>` reaches us as `shop%3Auuid`. chi hands back the raw segment, so
// without this the menu kernel looked up a screen literally named
// `shop%3Auuid` and answered 404 "não encontrado" — which meant that EVERY
// slugged screen (a player's shop, a prompt screen, a voice group) was
// unopenable in the game while the suite stayed green: the tests built the URL
// by hand, with the `:` intact.
//
// The decode happens here instead of in a middleware because it applies to the
// path parameter only. Decoding the whole path would also turn `%2F` into `/`
// and split a route that matched.
//
// An id that is not valid percent-encoding is returned as-is: a literal `%` in
// an id is a bug elsewhere, and this layer says "not found" rather than 400.
func idParam(r *http.Request) string {
	raw := chi.URLParam(r, "id")
	if decoded, err := url.PathUnescape(raw); err == nil {
		raw = decoded
	}
	return strings.TrimSpace(raw)
}

// RefundSale is the compensation path for a delivery that failed.
//
// It is NOT a click and NOT a menu: the plugin reports it after the player is
// gone (disconnected between the purchase and the item, an inventory that
// refused the stack). The sale id is the idempotency key — replaying the call is
// safe and does nothing the second time — so a network retry cannot pay the
// buyer twice.
//
// `bus` carries the command; the HTTP layer only parses the id and maps the
// answer. Refusals are `ok:false` with a sentence: "the seller already spent the
// money" is a business state, not a transport error.
func (h *Handlers) RefundSale(w http.ResponseWriter, r *http.Request) {
	id := idParam(r)
	if id == "" {
		writeErr(w, http.StatusBadRequest, "id da venda é obrigatório")
		return
	}
	outcome, err := h.Bus.Send(r.Context(), shop.RefundCommand{SaleID: id})
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, outcome.Result)
}

// PetPurchaseDeliver confirms that the FMM bridge granted the pet.
func (h *Handlers) PetPurchaseDeliver(w http.ResponseWriter, r *http.Request) {
	id := idParam(r)
	if id == "" {
		writeErr(w, http.StatusBadRequest, "id da compra é obrigatório")
		return
	}
	outcome, err := h.Bus.Send(r.Context(), pets.DeliverCommand{PurchaseID: id})
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, outcome.Result)
}

// PetPurchaseRefund reverses a charged pet purchase whose grant failed.
func (h *Handlers) PetPurchaseRefund(w http.ResponseWriter, r *http.Request) {
	id := idParam(r)
	if id == "" {
		writeErr(w, http.StatusBadRequest, "id da compra é obrigatório")
		return
	}
	outcome, err := h.Bus.Send(r.Context(), pets.RefundCommand{PurchaseID: id})
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, outcome.Result)
}

// TrimOrderFulfillment corrects an order delivery to the units that really left
// the provider's inventory. Zero reverses the whole fulfillment: escrow returns
// to the order, provider payment is reversed, and requester custody rows are
// removed.
func (h *Handlers) TrimOrderFulfillment(w http.ResponseWriter, r *http.Request) {
	id := idParam(r)
	if id == "" {
		writeErr(w, http.StatusBadRequest, "id da entrega do pedido é obrigatório")
		return
	}
	caller, ok := callerOrBadRequest(w, r)
	if !ok {
		return
	}
	taken, ok := decodeTrimTaken(w, r)
	if !ok {
		return
	}
	h.sendCommand(w, r, shop.TrimOrderFulfillmentCommand{
		FulfillmentID: id, Taken: taken, CallerUUID: caller,
	})
}

// RestoreOrderClaim puts a claimed order delivery back into the pending list
// when the plugin could not fit the item in the requester's inventory.
func (h *Handlers) RestoreOrderClaim(w http.ResponseWriter, r *http.Request) {
	id := idParam(r)
	if id == "" {
		writeErr(w, http.StatusBadRequest, "id do resgate é obrigatório")
		return
	}
	caller, ok := callerOrBadRequest(w, r)
	if !ok {
		return
	}
	h.sendCommand(w, r, shop.RestoreOrderClaimCommand{ClaimID: id, CallerUUID: caller})
}

// RestoreStorage is the compensation path for a chest withdrawal whose delivery
// failed.
//
// Same shape and same reasoning as RestoreListing, without money and without a
// listing: the player took the item out of the chest, the plugin found no room in
// the inventory, and the item must return to the chest instead of being
// destroyed. The storage id is the idempotency key, so a retried call puts
// nothing back twice.
func (h *Handlers) RestoreStorage(w http.ResponseWriter, r *http.Request) {
	id := idParam(r)
	if id == "" {
		writeErr(w, http.StatusBadRequest, "id do item é obrigatório")
		return
	}
	caller, ok := callerOrBadRequest(w, r)
	if !ok {
		return
	}
	h.sendCommand(w, r, storage.RestoreCommand{StorageID: id, CallerUUID: caller})
}

// GetStorage returns the native chest contents and current version.
func (h *Handlers) GetStorage(w http.ResponseWriter, r *http.Request) {
	playerUUID := strings.TrimSpace(r.URL.Query().Get("uuid"))
	if !validUUID(playerUUID) {
		writeErr(w, http.StatusBadRequest, "uuid do jogador inválido")
		return
	}
	if h.Storage == nil {
		writeErr(w, http.StatusInternalServerError, "storage não configurado")
		return
	}
	version, err := h.Storage.GetVersion(r.Context(), playerUUID)
	if err != nil {
		h.mapError(w, err)
		return
	}
	entries, err := h.Storage.List(r.Context(), playerUUID)
	if err != nil {
		h.mapError(w, err)
		return
	}
	type slotResp struct {
		Slot     int    `json:"slot"`
		Material string `json:"material"`
		Name     string `json:"name"`
		Data     string `json:"data"`
		Qty      int    `json:"qty"`
	}
	slots := make([]slotResp, 0, len(entries))
	for _, e := range entries {
		slots = append(slots, slotResp{
			Slot:     e.Slot,
			Material: e.Material,
			Name:     e.ItemName,
			Data:     e.ItemData,
			Qty:      e.Qty,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version": version,
		"slots":   slots,
	})
}

// SyncStorage atomically synchronizes the native chest slots.
func (h *Handlers) SyncStorage(w http.ResponseWriter, r *http.Request) {
	if h.Storage == nil {
		writeErr(w, http.StatusInternalServerError, "storage não configurado")
		return
	}
	var body struct {
		Player struct {
			UUID string `json:"uuid"`
			Name string `json:"name"`
		} `json:"player"`
		Version int64                    `json:"version"`
		Slots   []storage.NativeSyncSlot `json:"slots"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBodyBytes)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	if !validUUID(body.Player.UUID) {
		writeErr(w, http.StatusBadRequest, "uuid do jogador inválido")
		return
	}
	if body.Player.Name == "" {
		writeErr(w, http.StatusBadRequest, "nome do jogador é obrigatório")
		return
	}
	nextVersion, err := h.Storage.SyncNative(r.Context(), storage.NativeSyncRequest{
		PlayerUUID: body.Player.UUID,
		PlayerName: body.Player.Name,
		Version:    body.Version,
		Slots:      body.Slots,
	})
	switch {
	case errors.Is(err, storage.ErrVersionConflict):
		writeErr(w, http.StatusConflict, err.Error())
		return
	case err != nil:
		// If it is a validation error (e.g. duplicate slot, out of range), 400
		if strings.Contains(err.Error(), "slot") || strings.Contains(err.Error(), "quantidade") || strings.Contains(err.Error(), "vazia") {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"version": nextVersion,
	})
}

// TrimStorage corrects a chest deposit to the units that really left the
// inventory.
//
// The deposit writes the row before the plugin removes the stack, so the plugin
// is the only side that knows how many units were really there. `taken` is a
// claim and the API refuses one larger than the row: an inflated report would
// invent custody that never existed.
func (h *Handlers) TrimStorage(w http.ResponseWriter, r *http.Request) {
	id := idParam(r)
	if id == "" {
		writeErr(w, http.StatusBadRequest, "id do item é obrigatório")
		return
	}
	caller, ok := callerOrBadRequest(w, r)
	if !ok {
		return
	}
	taken, ok := decodeTrimTaken(w, r)
	if !ok {
		return
	}
	h.sendCommand(w, r, storage.TrimCommand{StorageID: id, Taken: taken, CallerUUID: caller})
}

// TrimShelf is the same correction for a bench deposit.
func (h *Handlers) TrimShelf(w http.ResponseWriter, r *http.Request) {
	id := idParam(r)
	if id == "" {
		writeErr(w, http.StatusBadRequest, "id do item é obrigatório")
		return
	}
	caller, ok := callerOrBadRequest(w, r)
	if !ok {
		return
	}
	taken, ok := decodeTrimTaken(w, r)
	if !ok {
		return
	}
	h.sendCommand(w, r, shelf.TrimCommand{ShelfID: id, Taken: taken, CallerUUID: caller})
}

// RestoreShelf is the compensation path for a bench withdrawal whose delivery
// failed.
//
// Same shape as RestoreStorage: the player took an item off the selling bench,
// the plugin found no room in the inventory, and the item must return to the
// bench instead of being destroyed. The shelf id is the idempotency key.
func (h *Handlers) RestoreShelf(w http.ResponseWriter, r *http.Request) {
	id := idParam(r)
	if id == "" {
		writeErr(w, http.StatusBadRequest, "id do item é obrigatório")
		return
	}
	caller, ok := callerOrBadRequest(w, r)
	if !ok {
		return
	}
	h.sendCommand(w, r, shelf.RestoreCommand{ShelfID: id, CallerUUID: caller})
}

// RestoreListing is the compensation path for a removal whose delivery failed.
//
// Same shape and same reasoning as {@link RefundSale}, without money: the owner
// took the listing back, the plugin found no room in the inventory, and the item
// must return to custody instead of being destroyed. The listing id is the
// idempotency key, so a retried call puts nothing back twice.
func (h *Handlers) RestoreListing(w http.ResponseWriter, r *http.Request) {
	id := idParam(r)
	if id == "" {
		writeErr(w, http.StatusBadRequest, "id do anúncio é obrigatório")
		return
	}
	caller, ok := callerOrBadRequest(w, r)
	if !ok {
		return
	}
	h.sendCommand(w, r, shop.RestoreCommand{ListingID: id, CallerUUID: caller})
}

// CancelListing is the compensation path for a listing whose item never left the
// seller's inventory.
//
// The price prompt creates the listing from the payload the plugin sent; only
// afterwards does the plugin remove the stack. If the stack is gone by then, the
// listing promises an item nobody handed over and the seller would keep both.
//
// `taken` is a NUMBER because a partial outcome is real: the player split the
// stack while typing, and the shop must show exactly what entered custody.
func (h *Handlers) CancelListing(w http.ResponseWriter, r *http.Request) {
	id := idParam(r)
	if id == "" {
		writeErr(w, http.StatusBadRequest, "id do anúncio é obrigatório")
		return
	}
	var body struct {
		Taken *int `json:"taken"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	if body.Taken == nil || *body.Taken < 0 {
		writeErr(w, http.StatusBadRequest, "taken é obrigatório e não pode ser negativo")
		return
	}
	caller, ok := callerOrBadRequest(w, r)
	if !ok {
		return
	}
	h.sendCommand(w, r, shop.CancelListingCommand{ListingID: id, Taken: *body.Taken, CallerUUID: caller})
}

// Healthz is the liveness probe.
func (*Handlers) Healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// Screen renders a screen. `uuid` and `name` are the player's: the UUID is the
// identity, the name only appears in placeholders. `admin=true` unlocks the admin
// screens — without it they are 403 (not 404: a regular player does not need to
// know the panel exists, but the operator needs to know the permission was
// missing).
func (h *Handlers) Screen(w http.ResponseWriter, r *http.Request) {
	player, err := playerFrom(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	outcome, err := h.Bus.Send(r.Context(), menu.RenderQuery{
		Screen:      idParam(r),
		Player:      player,
		Admin:       r.URL.Query().Get("admin") == "true",
		Stats:       statsFromQuery(r),
		Voice:       voiceFromQuery(r),
		Professions: professionsFromQuery(r),
		Hearts:      heartsFromQuery(r),
		Pets:        petsFromQuery(r),
	})
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, outcome.Result)
}

// ListIcons delivers the runtime icon overrides to the PLUGIN.
//
// ## Why a route and not a menu render
//
// The native chest draws its own control row in Java (a real chest has no menu
// render), so it needs the overrides OUTSIDE a screen response. It fetches this
// route periodically and caches it — the chest has no per-open dependency on
// the answer being fresh: an icon is a look, not money.
//
// Only OVERRIDES travel: an id with no row is absent, and the plugin falls
// back to its own defaults. The route never sends the whole catalog.
func (h *Handlers) ListIcons(w http.ResponseWriter, r *http.Request) {
	if h.Icons == nil {
		writeErr(w, http.StatusInternalServerError, "icons não configurado")
		return
	}
	overrides, err := h.Icons.IconOverrides(r.Context())
	if err != nil {
		h.mapError(w, err)
		return
	}
	type iconPayload struct {
		Material       string             `json:"material"`
		BannerPatterns []ui.BannerPattern `json:"banner_patterns,omitempty"`
	}
	payload := make(map[string]iconPayload, len(overrides))
	for id, override := range overrides {
		// The same rule the kernel overlay applies: an override that renders
		// EMPTY must never reach the plugin — the chest would lose its Voltar.
		if !menu.OverrideRenderable(override) {
			continue
		}
		payload[id] = iconPayload{
			Material:       override.Material,
			BannerPatterns: override.BannerPatterns,
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"icons": payload})
}

// Click is what the plugin calls when the player clicks a slot or answers a prompt.
func (h *Handlers) Click(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Screen string `json:"screen"`
		Slot   *int   `json:"slot"`
		Key    string `json:"key"`
		Admin  bool   `json:"admin"`
		Prompt string `json:"prompt"`
		Text   string `json:"text"`
		Player struct {
			UUID string `json:"uuid"`
			Name string `json:"name"`
		} `json:"player"`
		Stats struct {
			PlaySeconds   int    `json:"play_seconds"`
			MobsKilled    int    `json:"mobs_killed"`
			BlocksMined   int    `json:"blocks_mined"`
			ItemsUsed     int    `json:"items_used"`
			Deaths        int    `json:"deaths"`
			DistanceCm    int    `json:"distance_cm"`
			PlayersKilled int    `json:"players_killed"`
			FishCaught    int    `json:"fish_caught"`
			TopMob        string `json:"top_mob"`
			TopMobCount   int    `json:"top_mob_count"`
			TopBlock      string `json:"top_block"`
			TopBlockCount int    `json:"top_block_count"`
			// Rankings travel only in the click: a list of ~50 names per axis
			// does not fit the GET query, and the GET does not know when the
			// player will want the detail.
			Mobs   []statLine `json:"mobs"`
			Blocks []statLine `json:"blocks"`
			Items  []statLine `json:"items"`
		} `json:"stats"`
		// The voice snapshot comes in EVERY click while the player is on the
		// voice screens, because it is state the plugin already has on the main
		// thread. Without it the API would not know whether the group has a
		// password or whether the session is open — and the `open` back would
		// lose the state.
		Voice ui.VoiceState `json:"voice"`
		// The professions portrait rides EVERY click, like the stats: the answer
		// may OPEN the professions screens and they must be drawn with the
		// numbers from the instant of the click — not from a later read.
		Professions ui.Professions `json:"professions"`
		// The hearts portrait rides EVERY click too: the collection, the
		// donation list and the admin grid can all be the answer to a click.
		Hearts ui.Hearts `json:"hearts"`
		// Pets portrait rides every click while the player is on pets screens.
		Pets ui.Pets `json:"pets"`
		// Held is the item in the player's hand when a prompt asks for a price.
		// It rides the answer to the prompt, so the item and the intention
		// arrive in the same request — there is no window where the APi knows
		// "a listing is coming" and the payload does not exist yet.
		Held *ui.HeldItem `json:"held"`
		// Materials is the plugin's item catalog, sent on Orders screens so the
		// name search can list matching Minecraft items.
		Materials []ui.Material `json:"materials"`
		// Chest is the list of stacks deposited in a temporary chest, sent on
		// its confirm/cancel click.
		Chest []ui.ChestItem `json:"chest"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBodyBytes)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	if body.Screen == "" {
		writeErr(w, http.StatusBadRequest, "screen é obrigatório")
		return
	}
	if !validUUID(body.Player.UUID) {
		writeErr(w, http.StatusBadRequest, "uuid do jogador inválido")
		return
	}
	if body.Player.Name == "" {
		writeErr(w, http.StatusBadRequest, "nome do jogador é obrigatório")
		return
	}
	// An item click needs a slot or a key; a prompt answer needs neither.
	if body.Slot == nil && body.Key == "" && body.Prompt == "" {
		writeErr(w, http.StatusBadRequest, "slot ou key é obrigatório")
		return
	}

	outcome, err := h.Bus.Send(r.Context(), menu.ClickCommand{
		Screen: body.Screen,
		Slot:   body.Slot,
		Key:    body.Key,
		Admin:  body.Admin,
		Prompt: body.Prompt,
		Text:   body.Text,
		Player: ui.Player{UUID: body.Player.UUID, Name: body.Player.Name},
		Stats: ui.Stats{
			PlaySeconds:   body.Stats.PlaySeconds,
			MobsKilled:    body.Stats.MobsKilled,
			BlocksMined:   body.Stats.BlocksMined,
			ItemsUsed:     body.Stats.ItemsUsed,
			Deaths:        body.Stats.Deaths,
			DistanceCm:    body.Stats.DistanceCm,
			PlayersKilled: body.Stats.PlayersKilled,
			FishCaught:    body.Stats.FishCaught,
			TopMob:        strings.TrimSpace(body.Stats.TopMob),
			TopMobCount:   body.Stats.TopMobCount,
			TopBlock:      strings.TrimSpace(body.Stats.TopBlock),
			TopBlockCount: body.Stats.TopBlockCount,
			TopMobs:       statLines(body.Stats.Mobs),
			TopBlocks:     statLines(body.Stats.Blocks),
			TopItems:      statLines(body.Stats.Items),
		},
		Voice:       body.Voice,
		Professions: body.Professions,
		Hearts:      body.Hearts,
		Pets:        body.Pets,
		Held:        body.Held,
		Chest:       body.Chest,
		Materials:   body.Materials,
	})
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, outcome.Result)
}

/* ------------------------------------------------------------------- wire */

// statLine is one ranking row as the plugin sends it.
type statLine struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
	Icon  string `json:"icon"`
}

// statLines drops rows that would be invisible: a blank name or a non-positive
// count.
func statLines(raw []statLine) []ui.StatLine {
	if len(raw) == 0 {
		return nil
	}
	out := make([]ui.StatLine, 0, len(raw))
	for _, line := range raw {
		name := strings.TrimSpace(line.Name)
		if name == "" || line.Count <= 0 {
			continue
		}
		out = append(out, ui.StatLine{
			Name:  name,
			Count: line.Count,
			Icon:  strings.TrimSpace(line.Icon),
		})
	}
	return out
}

// statsFromQuery reads `st_*` from the query. A missing key is zero, not an error:
// an older plugin (which sends no statistics) keeps opening the profile, just with
// zeros.
func statsFromQuery(r *http.Request) ui.Stats {
	query := r.URL.Query()
	number := func(key string) int {
		// Atoi ignores the error on purpose: dirty query becomes 0, and the
		// profile shows "0" instead of taking the whole screen down for one wrong
		// number.
		value, _ := strconv.Atoi(query.Get(key))
		return value
	}
	return ui.Stats{
		PlaySeconds:   number(statsQueryPrefix + "play_seconds"),
		MobsKilled:    number(statsQueryPrefix + "mobs_killed"),
		BlocksMined:   number(statsQueryPrefix + "blocks_mined"),
		ItemsUsed:     number(statsQueryPrefix + "items_used"),
		Deaths:        number(statsQueryPrefix + "deaths"),
		DistanceCm:    number(statsQueryPrefix + "distance_cm"),
		PlayersKilled: number(statsQueryPrefix + "players_killed"),
		FishCaught:    number(statsQueryPrefix + "fish_caught"),
		TopMob:        strings.TrimSpace(query.Get(statsQueryPrefix + "top_mob")),
		TopMobCount:   number(statsQueryPrefix + "top_mob_count"),
		TopBlock:      strings.TrimSpace(query.Get(statsQueryPrefix + "top_block")),
		TopBlockCount: number(statsQueryPrefix + "top_block_count"),
	}
}

// voiceFromQuery reads the voice snapshot. Broken JSON becomes an empty snapshot,
// not an error: the voice screen is auxiliary, and a dirty query cannot take the
// menu down — the player would see "internal error" where they should see "voice
// unavailable".
func voiceFromQuery(r *http.Request) ui.VoiceState {
	raw := r.URL.Query().Get(voiceQueryKey)
	if raw == "" {
		return ui.VoiceState{}
	}
	var state ui.VoiceState
	if err := json.Unmarshal([]byte(raw), &state); err != nil {
		return ui.VoiceState{}
	}
	return state
}

// professionsFromQuery reads the professions portrait. Broken JSON becomes an
// empty portrait, not an error: the professions screen is auxiliary, and a dirty
// query cannot take the menu down — the player must still see "sem profissão
// escolhida" instead of "internal error".
//
// A payload with no catalog (an older plugin) is kept as is: the screen says the
// catalog is unavailable instead of inventing professions here.
func professionsFromQuery(r *http.Request) ui.Professions {
	raw := r.URL.Query().Get(professionsQueryKey)
	if raw == "" {
		return ui.Professions{}
	}
	var payload ui.Professions
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return ui.Professions{}
	}
	return payload
}

// heartsFromQuery reads the heart portrait. Broken JSON becomes an empty
// portrait: the collection screen then says the catalog is unavailable instead of
// taking the menu down.
func heartsFromQuery(r *http.Request) ui.Hearts {
	raw := r.URL.Query().Get(heartsQueryKey)
	if raw == "" {
		return ui.Hearts{}
	}
	var payload ui.Hearts
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return ui.Hearts{}
	}
	return payload
}

// petsFromQuery reads the pet portrait, with the same graceful fallback as
// hearts: broken JSON becomes an empty portrait.
func petsFromQuery(r *http.Request) ui.Pets {
	raw := r.URL.Query().Get(petsQueryKey)
	if raw == "" {
		return ui.Pets{}
	}
	var payload ui.Pets
	if err := json.Unmarshal([]byte(raw), &payload); err != nil {
		return ui.Pets{}
	}
	return payload
}

/* ------------------------------------------------------------------ support */

func (h *Handlers) apiKey(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := r.Header.Get("X-Api-Key")
		if h.APIKey == "" || subtle.ConstantTimeCompare([]byte(got), []byte(h.APIKey)) != 1 {
			writeErr(w, http.StatusUnauthorized, "chave da API inválida")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handlers) mapError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, errs.ErrNotFound):
		writeErr(w, http.StatusNotFound, "não encontrado")
	case errors.Is(err, errs.ErrForbidden):
		writeErr(w, http.StatusForbidden, "sem permissão")
	default:
		h.Log.Error("erro interno", "error", err)
		writeErr(w, http.StatusInternalServerError, "erro interno")
	}
}

func playerFrom(r *http.Request) (ui.Player, error) {
	query := r.URL.Query()
	uuid, name := query.Get("uuid"), query.Get("name")
	if !validUUID(uuid) {
		return ui.Player{}, errMsg("uuid do jogador inválido")
	}
	if name == "" {
		return ui.Player{}, errMsg("nome do jogador é obrigatório")
	}
	return ui.Player{UUID: uuid, Name: name}, nil
}

type errMsg string

func (e errMsg) Error() string { return string(e) }

// callerFrom is the identity of the player a compensation route is acting for.
//
// It is REQUIRED and checked against the listing's owner. The old tolerance for
// a missing caller ("an older plugin keeps its rollback working") made absence
// mean "anybody": a restore would put a removed listing back on sale — an item
// the seller already has in hand — and a cancel would shrink or delete somebody
// else's listing. Both are custody changes, so the route refuses to guess.
//
// The check is in the HANDLER as well as the repository: the handler answers a
// clear 400, and the repository fails closed if any other caller forgets.
func callerFrom(r *http.Request) (string, error) {
	caller := strings.TrimSpace(r.URL.Query().Get("caller"))
	if caller == "" {
		return "", errMsg("caller é obrigatório")
	}
	if !validUUID(caller) {
		return "", errMsg("uuid do jogador inválido")
	}
	return caller, nil
}

func callerOrBadRequest(w http.ResponseWriter, r *http.Request) (string, bool) {
	caller, err := callerFrom(r)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return "", false
	}
	return caller, true
}

func decodeTrimTaken(w http.ResponseWriter, r *http.Request) (int, bool) {
	var body struct {
		Taken int `json:"taken"`
	}
	if r.Body != nil {
		// An unreadable body is a client bug, not a server error: answering 400
		// keeps the failure where it happened.
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			body.Taken = -1
		}
	}
	if body.Taken < 0 {
		writeErr(w, http.StatusBadRequest, "taken inválido")
		return 0, false
	}
	return body.Taken, true
}

func (h *Handlers) sendCommand(w http.ResponseWriter, r *http.Request, command any) {
	outcome, err := h.Bus.Send(r.Context(), command)
	if err != nil {
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, outcome.Result)
}

// validUUID accepts both shapes Bukkit produces: hyphenated (36) and compact (32).
// Validating the format here keeps arbitrary strings from becoming a row key in
// the database.
func validUUID(s string) bool {
	compact := strings.ReplaceAll(s, "-", "")
	if len(compact) != 32 {
		return false
	}
	for _, c := range compact {
		isDigit := c >= '0' && c <= '9'
		isLower := c >= 'a' && c <= 'f'
		isUpper := c >= 'A' && c <= 'F'
		if !isDigit && !isLower && !isUpper {
			return false
		}
	}
	return true
}

// GetShelf returns the native shelf contents and current version.
func (h *Handlers) GetShelf(w http.ResponseWriter, r *http.Request) {
	sellerUUID := strings.TrimSpace(r.URL.Query().Get("uuid"))
	if !validUUID(sellerUUID) {
		writeErr(w, http.StatusBadRequest, "uuid do jogador inválido")
		return
	}
	if h.Shelf == nil {
		writeErr(w, http.StatusInternalServerError, "shelf não configurado")
		return
	}
	version, err := h.Shelf.GetVersion(r.Context(), sellerUUID)
	if err != nil {
		h.mapError(w, err)
		return
	}
	entries, err := h.Shelf.List(r.Context(), sellerUUID)
	if err != nil {
		h.mapError(w, err)
		return
	}
	type slotResp struct {
		Slot     int    `json:"slot"`
		Material string `json:"material"`
		Name     string `json:"name"`
		Data     string `json:"data"`
		Qty      int    `json:"qty"`
	}
	slots := make([]slotResp, 0, len(entries))
	for _, e := range entries {
		if e.Slot == nil {
			continue
		}
		slots = append(slots, slotResp{
			Slot:     *e.Slot,
			Material: e.Material,
			Name:     e.ItemName,
			Data:     e.ItemData,
			Qty:      e.Qty,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version": version,
		"slots":   slots,
	})
}

// SyncShelf atomically synchronizes the native shelf slots.
func (h *Handlers) SyncShelf(w http.ResponseWriter, r *http.Request) {
	if h.Shelf == nil {
		writeErr(w, http.StatusInternalServerError, "shelf não configurado")
		return
	}
	var body struct {
		Player struct {
			UUID string `json:"uuid"`
			Name string `json:"name"`
		} `json:"player"`
		Version int64                  `json:"version"`
		Slots   []shelf.NativeSyncSlot `json:"slots"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxBodyBytes)).Decode(&body); err != nil {
		writeErr(w, http.StatusBadRequest, "corpo inválido")
		return
	}
	if !validUUID(body.Player.UUID) {
		writeErr(w, http.StatusBadRequest, "uuid do jogador inválido")
		return
	}
	if body.Player.Name == "" {
		writeErr(w, http.StatusBadRequest, "nome do jogador é obrigatório")
		return
	}
	nextVersion, err := h.Shelf.SyncNative(r.Context(), shelf.NativeSyncRequest{
		SellerUUID: body.Player.UUID,
		SellerName: body.Player.Name,
		Version:    body.Version,
		Slots:      body.Slots,
	})
	switch {
	case errors.Is(err, shelf.ErrVersionConflict):
		writeErr(w, http.StatusConflict, err.Error())
		return
	case err != nil:
		if strings.Contains(err.Error(), "slot") || strings.Contains(err.Error(), "quantidade") || strings.Contains(err.Error(), "vazia") {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		h.mapError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"version": nextVersion,
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(v); err != nil {
		return
	}
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func recoverPanic(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if rec := recover(); rec != nil {
					log.Error("panic", "path", r.URL.Path, "panic", rec)
					writeErr(w, http.StatusInternalServerError, "erro interno")
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
