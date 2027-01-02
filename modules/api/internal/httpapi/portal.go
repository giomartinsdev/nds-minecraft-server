package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/portal"
)

/* ------------------------------------------------------------------ wiring */

// registerPortalAPI mounts every browser portal route OUTSIDE the apiKey group:
// the browser cannot hold the plugin key, it proves identity with a link code and
// a session cookie. `/v1/portal/link-codes` stays inside the keyed group.
func (h *Handlers) registerPortalAPI(router chi.Router) {
	if h.Portal == nil {
		return
	}
	router.Get("/api/portal/public/overview", h.PortalPublicOverview)

	router.Group(func(auth chi.Router) {
		auth.Use(h.portalWebHeader)
		auth.Post("/api/portal/auth/link", h.PortalAuthLink)
		auth.Post("/api/portal/auth/logout", h.PortalAuthLogout)
	})

	// Dev routes report 404 when the flag is off, before the CSRF header is
	// inspected: a disabled feature should look absent, not forbidden.
	router.Group(func(dev chi.Router) {
		dev.Use(h.portalDevGate)
		dev.Get("/api/portal/auth/dev/accounts", h.PortalDevAccounts)
		dev.Post("/api/portal/auth/dev", h.PortalDevLogin)
	})

	router.Group(func(me chi.Router) {
		me.Use(h.portalWebHeader, h.portalSession)
		me.Get("/api/portal/me", h.PortalMe)
		me.Get("/api/portal/me/profile", h.PortalProfile)
		me.Get("/api/portal/me/wallet", h.PortalWallet)
		me.Get("/api/portal/me/shop", h.PortalShop)
		me.Get("/api/portal/me/storage", h.PortalStorage)
		me.Get("/api/portal/me/pets", h.PortalPets)
		me.Get("/api/portal/me/guild", h.PortalGuild)
		me.Get("/api/portal/me/hearts", h.PortalHearts)
		me.Get("/api/portal/me/professions", h.PortalProfessions)
		me.Get("/api/portal/me/polls", h.PortalPolls)
		me.Post("/api/portal/me/polls/{slug}/vote", h.PortalVotePoll)
		me.Get("/api/portal/me/inbox", h.PortalInbox)
		me.Post("/api/portal/me/inbox/read", h.PortalInboxRead)
		me.Get("/api/portal/me/dimensions", h.PortalDimensions)
		// Chest → bench, and bench → listing. Both ends are Postgres, so these
		// are writes: the 200 carries the row the site should draw.
		me.Post("/api/portal/me/storage/{id}/sell", h.PortalShelfFromChest)
		me.Post("/api/portal/me/shelf/{id}/announce", h.PortalAnnounceShelf)
	})

	router.Group(func(adm chi.Router) {
		adm.Use(h.portalWebHeader, h.portalSession, h.portalAdmin)
		adm.Get("/api/portal/admin/overview", h.PortalAdminOverview)
		adm.Get("/api/portal/admin/players", h.PortalAdminPlayers)
		adm.Post("/api/portal/admin/players/{uuid}/wallet", h.PortalAdminAdjustWallet)
		adm.Get("/api/portal/admin/polls", h.PortalAdminPolls)
		adm.Post("/api/portal/admin/polls", h.PortalAdminCreatePoll)
		adm.Put("/api/portal/admin/polls/{slug}", h.PortalAdminUpdatePoll)
		adm.Delete("/api/portal/admin/polls/{slug}", h.PortalAdminDeletePoll)
		adm.Get("/api/portal/admin/notices", h.PortalAdminNotices)
		adm.Post("/api/portal/admin/notices", h.PortalAdminCreateNotice)
		adm.Delete("/api/portal/admin/notices/{id}", h.PortalAdminDeleteNotice)
		adm.Get("/api/portal/admin/changelog", h.PortalAdminChangelog)
		adm.Post("/api/portal/admin/changelog", h.PortalAdminCreateChangelog)
		adm.Delete("/api/portal/admin/changelog/{id}", h.PortalAdminDeleteChangelog)
		adm.Get("/api/portal/admin/settings", h.PortalAdminSettings)
		adm.Put("/api/portal/admin/settings/{key}", h.PortalAdminSetSetting)
		adm.Get("/api/portal/admin/listings", h.PortalAdminListings)
		adm.Get("/api/portal/admin/audit", h.PortalAdminAudit)
	})
}

// portalNotFound is the JSON 404 for every unknown `/api/portal` path, whatever
// the method. portalweb also answers GETs, but this catches POST/PUT/DELETE too.
func portalNotFound(w http.ResponseWriter, _ *http.Request) {
	writeErr(w, http.StatusNotFound, "rota não encontrada")
}

/* -------------------------------------------------------------- middleware */

func (h *Handlers) portalDevGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h.Portal == nil || !h.Portal.DevLoginEnabled() {
			writeErr(w, http.StatusNotFound, "recurso não encontrado")
			return
		}
		h.portalWebHeader(next).ServeHTTP(w, r)
	})
}

func (h *Handlers) portalWebHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			if strings.TrimSpace(r.Header.Get("X-Portal-Request")) != "web" {
				writeErr(w, http.StatusForbidden, "requisição não permitida")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

type portalCtxKey struct{}

func portalPlayerFrom(r *http.Request) (portal.Player, bool) {
	player, ok := r.Context().Value(portalCtxKey{}).(portal.Player)
	return player, ok
}

func (h *Handlers) portalSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(portal.SessionCookieName)
		if err != nil || strings.TrimSpace(cookie.Value) == "" {
			writeErr(w, http.StatusUnauthorized, "faça login para continuar")
			return
		}
		player, err := h.Portal.Authenticate(r.Context(), cookie.Value)
		if err != nil {
			if errors.Is(err, portal.ErrUnauthorized) {
				writeErr(w, http.StatusUnauthorized, "sessão inválida ou expirada")
				return
			}
			h.portalError(w, err)
			return
		}
		ctx := context.WithValue(r.Context(), portalCtxKey{}, player)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (h *Handlers) portalAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		player, ok := portalPlayerFrom(r)
		if !ok {
			writeErr(w, http.StatusUnauthorized, "faça login para continuar")
			return
		}
		if !player.IsAdmin {
			writeErr(w, http.StatusForbidden, "acesso restrito a administradores")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (h *Handlers) portalLogger() *slog.Logger {
	if h.Log != nil {
		return h.Log
	}
	return slog.Default()
}

// portalError maps portal refusals to HTTP statuses. Internal errors are logged
// and never echoed: SQL text and driver noise must not reach the browser.
func (h *Handlers) portalError(w http.ResponseWriter, err error) {
	var invalid *portal.InvalidError
	switch {
	case errors.As(err, &invalid):
		msg := invalid.Msg
		if strings.TrimSpace(msg) == "" {
			msg = "dados inválidos"
		}
		writeErr(w, http.StatusBadRequest, msg)
	case errors.Is(err, portal.ErrDisabled):
		writeErr(w, http.StatusNotFound, "recurso não encontrado")
	case errors.Is(err, portal.ErrUnauthorized):
		writeErr(w, http.StatusUnauthorized, "não autorizado")
	case errors.Is(err, portal.ErrForbidden):
		writeErr(w, http.StatusForbidden, "sem permissão")
	case errors.Is(err, portal.ErrNotFound):
		writeErr(w, http.StatusNotFound, "não encontrado")
	case errors.Is(err, portal.ErrInsufficientFunds):
		writeErr(w, http.StatusConflict, "saldo insuficiente")
	case errors.Is(err, portal.ErrConflict):
		writeErr(w, http.StatusConflict, "operação não permitida")
	case errors.Is(err, portal.ErrInvalid):
		writeErr(w, http.StatusBadRequest, "dados inválidos")
	default:
		h.portalLogger().Error("portal: erro interno", "error", err)
		writeErr(w, http.StatusInternalServerError, "erro interno")
	}
}

/* -------------------------------------------------------------- cookie/auth */

func (h *Handlers) setPortalCookie(w http.ResponseWriter, r *http.Request, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     portal.SessionCookieName,
		Value:    token,
		Path:     "/",
		MaxAge:   int(portal.SessionTTL / time.Second),
		Expires:  time.Now().Add(portal.SessionTTL),
		HttpOnly: true,
		Secure:   portal.IsSecureRequest(r.TLS != nil, r.Header.Get("X-Forwarded-Proto")),
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *Handlers) clearPortalCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     portal.SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		Expires:  time.Unix(1, 0),
		HttpOnly: true,
		Secure:   portal.IsSecureRequest(r.TLS != nil, r.Header.Get("X-Forwarded-Proto")),
		SameSite: http.SameSiteLaxMode,
	})
}

func decodePortalJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	r.Body = http.MaxBytesReader(w, r.Body, MaxBodyBytes)
	if err := json.NewDecoder(r.Body).Decode(dst); err != nil {
		writeErr(w, http.StatusBadRequest, "corpo inválido")
		return false
	}
	return true
}

func portalParam(r *http.Request, key string) string {
	raw := chi.URLParam(r, key)
	if decoded, err := url.PathUnescape(raw); err == nil {
		raw = decoded
	}
	return strings.TrimSpace(raw)
}

func queryInt(r *http.Request, key, fallback string) int {
	raw := strings.TrimSpace(r.URL.Query().Get(key))
	if raw == "" {
		raw = fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil {
		return 0
	}
	return n
}

// light in-memory limiter for failed auth attempts. Only FAILED link/dev logins
// count, so normal testing and successful logins are never throttled; 20 misses
// per IP in five minutes is enough to stop code guessing without hurting a user
// who mistyped a letter.
type portalRateLimiter struct {
	mu    sync.Mutex
	fails map[string][]time.Time
}

const (
	portalAuthFailLimit  = 20
	portalAuthFailWindow = 5 * time.Minute
)

func newPortalRateLimiter() *portalRateLimiter {
	return &portalRateLimiter{fails: make(map[string][]time.Time)}
}

func (l *portalRateLimiter) blocked(ip string, now time.Time) bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	cutoff := now.Add(-portalAuthFailWindow)
	kept := l.fails[ip][:0]
	for _, t := range l.fails[ip] {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(l.fails, ip)
	} else {
		l.fails[ip] = kept
	}
	return len(kept) >= portalAuthFailLimit
}

func (l *portalRateLimiter) fail(ip string, now time.Time) {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.fails[ip] = append(l.fails[ip], now)
	if len(l.fails) > 10000 {
		// Bound the map under a distributed flood; the cutoff on the next read
		// still drops stale entries per IP.
		cutoff := now.Add(-portalAuthFailWindow)
		for key, times := range l.fails {
			kept := times[:0]
			for _, t := range times {
				if t.After(cutoff) {
					kept = append(kept, t)
				}
			}
			if len(kept) == 0 {
				delete(l.fails, key)
			} else {
				l.fails[key] = kept
			}
		}
	}
}

func portalClientIP(r *http.Request) string {
	if forwarded := r.Header.Get("X-Forwarded-For"); forwarded != "" {
		first := forwarded
		if i := strings.IndexByte(first, ','); i >= 0 {
			first = first[:i]
		}
		if trimmed := strings.TrimSpace(first); trimmed != "" {
			return trimmed
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return strings.TrimSpace(r.RemoteAddr)
}

func (h *Handlers) portalAuthBlocked(w http.ResponseWriter, r *http.Request) bool {
	if h.portalLimiter == nil {
		return false
	}
	if h.portalLimiter.blocked(portalClientIP(r), time.Now()) {
		writeErr(w, http.StatusTooManyRequests, "muitas tentativas; aguarde alguns minutos")
		return true
	}
	return false
}

func (h *Handlers) portalAuthFailed(r *http.Request) {
	if h.portalLimiter != nil {
		h.portalLimiter.fail(portalClientIP(r), time.Now())
	}
}

/* -------------------------------------------------------------- plugin route */

// PortalLinkCode is the plugin-only route (inside the apiKey group).
func (h *Handlers) PortalLinkCode(w http.ResponseWriter, r *http.Request) {
	if h.Portal == nil {
		writeErr(w, http.StatusInternalServerError, "portal não configurado")
		return
	}
	var body struct {
		UUID  string `json:"uuid"`
		Name  string `json:"name"`
		Admin bool   `json:"admin"`
	}
	if !decodePortalJSON(w, r, &body) {
		return
	}
	resp, err := h.Portal.IssueLinkCode(r.Context(), portal.LinkCodeRequest{
		UUID: body.UUID, Name: body.Name, Admin: body.Admin,
	})
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

/* ---------------------------------------------------------------- public/auth */

func (h *Handlers) PortalPublicOverview(w http.ResponseWriter, r *http.Request) {
	out, err := h.Portal.Overview(r.Context())
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handlers) PortalAuthLink(w http.ResponseWriter, r *http.Request) {
	if h.portalAuthBlocked(w, r) {
		return
	}
	var body struct {
		Name string `json:"name"`
		Code string `json:"code"`
	}
	if !decodePortalJSON(w, r, &body) {
		return
	}
	player, token, err := h.Portal.LoginWithLinkCode(r.Context(), body.Code, body.Name)
	if err != nil {
		if errors.Is(err, portal.ErrUnauthorized) {
			h.portalAuthFailed(r)
			writeErr(w, http.StatusUnauthorized, "código inválido, expirado ou nome não confere")
			return
		}
		h.portalError(w, err)
		return
	}
	h.setPortalCookie(w, r, token)
	writeJSON(w, http.StatusOK, map[string]any{"player": player})
}

func (h *Handlers) PortalAuthLogout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(portal.SessionCookieName); err == nil && strings.TrimSpace(cookie.Value) != "" {
		if err := h.Portal.Logout(r.Context(), cookie.Value); err != nil {
			h.portalError(w, err)
			return
		}
	}
	h.clearPortalCookie(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handlers) PortalMe(w http.ResponseWriter, r *http.Request) {
	player, ok := portalPlayerFrom(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "faça login para continuar")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"player": player})
}

func (h *Handlers) PortalDevAccounts(w http.ResponseWriter, r *http.Request) {
	if !h.Portal.DevLoginEnabled() {
		writeErr(w, http.StatusNotFound, "recurso não encontrado")
		return
	}
	accounts, err := h.Portal.DevAccounts(r.Context())
	if err != nil {
		h.portalError(w, err)
		return
	}
	if accounts == nil {
		accounts = []portal.DevAccount{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"accounts": accounts})
}

func (h *Handlers) PortalDevLogin(w http.ResponseWriter, r *http.Request) {
	if !h.Portal.DevLoginEnabled() {
		writeErr(w, http.StatusNotFound, "recurso não encontrado")
		return
	}
	if h.portalAuthBlocked(w, r) {
		return
	}
	var body struct {
		UUID string `json:"uuid"`
	}
	if !decodePortalJSON(w, r, &body) {
		return
	}
	player, token, err := h.Portal.DevLogin(r.Context(), body.UUID)
	if err != nil {
		if !errors.Is(err, portal.ErrDisabled) {
			h.portalAuthFailed(r)
		}
		h.portalError(w, err)
		return
	}
	h.setPortalCookie(w, r, token)
	writeJSON(w, http.StatusOK, map[string]any{"player": player})
}

/* -------------------------------------------------------------------- player */

func (h *Handlers) portalSessionPlayer(w http.ResponseWriter, r *http.Request) (portal.Player, bool) {
	player, ok := portalPlayerFrom(r)
	if !ok {
		writeErr(w, http.StatusUnauthorized, "faça login para continuar")
		return portal.Player{}, false
	}
	return player, true
}

func (h *Handlers) PortalProfile(w http.ResponseWriter, r *http.Request) {
	player, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	out, err := h.Portal.Profile(r.Context(), player)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handlers) PortalWallet(w http.ResponseWriter, r *http.Request) {
	player, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	limit := queryInt(r, "limit", "100")
	if limit <= 0 {
		limit = 100
	}
	out, err := h.Portal.Wallet(r.Context(), player, limit)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handlers) PortalShop(w http.ResponseWriter, r *http.Request) {
	player, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	out, err := h.Portal.Shop(r.Context(), player)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handlers) PortalStorage(w http.ResponseWriter, r *http.Request) {
	player, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	out, err := h.Portal.Storage(r.Context(), player)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handlers) PortalPets(w http.ResponseWriter, r *http.Request) {
	player, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	out, err := h.Portal.Pets(r.Context(), player)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// PortalShelfFromChest moves a chest row onto the selling bench, with its price.
//
// This is the site's "vender do baú": both ends are Postgres, so it is a write and
// not a request — the 200 carries the new bench row. Post is the idempotency-free
// path on purpose: a second click finds the chest row already out of custody and
// gets a 400 saying so, which is the honest answer and not a duplicate move.
func (h *Handlers) PortalShelfFromChest(w http.ResponseWriter, r *http.Request) {
	player, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	var body struct {
		Price int64  `json:"price"`
		Mode  string `json:"price_mode"`
	}
	if !decodePortalJSON(w, r, &body) {
		return
	}
	out, err := h.Portal.ShelfFromChest(r.Context(), player, portalParam(r, "id"), body.Price, body.Mode)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// PortalAnnounceShelf puts one priced bench row on sale.
func (h *Handlers) PortalAnnounceShelf(w http.ResponseWriter, r *http.Request) {
	player, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	out, err := h.Portal.AnnounceShelf(r.Context(), player, portalParam(r, "id"))
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handlers) PortalGuild(w http.ResponseWriter, r *http.Request) {
	player, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	out, err := h.Portal.Guilds(r.Context(), player)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handlers) PortalHearts(w http.ResponseWriter, r *http.Request) {
	player, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	out, err := h.Portal.Hearts(r.Context(), player)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handlers) PortalProfessions(w http.ResponseWriter, r *http.Request) {
	player, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	out, err := h.Portal.Professions(r.Context(), player)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handlers) PortalPolls(w http.ResponseWriter, r *http.Request) {
	player, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	out, err := h.Portal.Polls(r.Context(), player)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handlers) PortalVotePoll(w http.ResponseWriter, r *http.Request) {
	player, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	slug := portalParam(r, "slug")
	if slug == "" {
		writeErr(w, http.StatusBadRequest, "enquete inválida")
		return
	}
	var body struct {
		OptionID string `json:"option_id"`
	}
	if !decodePortalJSON(w, r, &body) {
		return
	}
	poll, err := h.Portal.VotePoll(r.Context(), player, slug, body.OptionID)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "poll": poll})
}

func (h *Handlers) PortalInbox(w http.ResponseWriter, r *http.Request) {
	player, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	out, err := h.Portal.Inbox(r.Context(), player)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handlers) PortalInboxRead(w http.ResponseWriter, r *http.Request) {
	player, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	if err := h.Portal.InboxRead(r.Context(), player); err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handlers) PortalDimensions(w http.ResponseWriter, r *http.Request) {
	player, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	out, err := h.Portal.Dimensions(r.Context(), player)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

/* --------------------------------------------------------------------- admin */

func (h *Handlers) PortalAdminOverview(w http.ResponseWriter, r *http.Request) {
	out, err := h.Portal.AdminOverview(r.Context())
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handlers) PortalAdminPlayers(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	limit := queryInt(r, "limit", "50")
	offset := queryInt(r, "offset", "0")
	out, err := h.Portal.AdminPlayers(r.Context(), q, limit, offset)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handlers) PortalAdminAdjustWallet(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	uuid := portalParam(r, "uuid")
	if uuid == "" {
		writeErr(w, http.StatusBadRequest, "uuid do jogador inválido")
		return
	}
	var body struct {
		Amount int64  `json:"amount"`
		Reason string `json:"reason"`
	}
	if !decodePortalJSON(w, r, &body) {
		return
	}
	balance, err := h.Portal.AdminAdjustWallet(r.Context(), actor, uuid, body.Amount, body.Reason)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "balance": balance})
}

func (h *Handlers) PortalAdminPolls(w http.ResponseWriter, r *http.Request) {
	polls, err := h.Portal.AdminPolls(r.Context())
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"polls": polls})
}

func (h *Handlers) PortalAdminCreatePoll(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	var req portal.PollCreateRequest
	if !decodePortalJSON(w, r, &req) {
		return
	}
	poll, err := h.Portal.AdminCreatePoll(r.Context(), actor, req)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "poll": poll})
}

func (h *Handlers) PortalAdminUpdatePoll(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	slug := portalParam(r, "slug")
	if slug == "" {
		writeErr(w, http.StatusBadRequest, "enquete inválida")
		return
	}
	var req portal.PollUpdateRequest
	if !decodePortalJSON(w, r, &req) {
		return
	}
	poll, err := h.Portal.AdminUpdatePoll(r.Context(), actor, slug, req)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "poll": poll})
}

func (h *Handlers) PortalAdminDeletePoll(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	slug := portalParam(r, "slug")
	if slug == "" {
		writeErr(w, http.StatusBadRequest, "enquete inválida")
		return
	}
	if err := h.Portal.AdminDeletePoll(r.Context(), actor, slug); err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handlers) PortalAdminNotices(w http.ResponseWriter, r *http.Request) {
	limit := queryInt(r, "limit", "100")
	notices, err := h.Portal.AdminNotices(r.Context(), limit)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"notices": notices})
}

func (h *Handlers) PortalAdminCreateNotice(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	var body struct {
		Text       string  `json:"text"`
		TargetUUID *string `json:"target_uuid"`
		TargetName *string `json:"target_name"`
	}
	if !decodePortalJSON(w, r, &body) {
		return
	}
	notice, err := h.Portal.AdminCreateNotice(r.Context(), actor, body.Text, body.TargetUUID, body.TargetName)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "notice": notice})
}

func (h *Handlers) PortalAdminDeleteNotice(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(portalParam(r, "id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "id do aviso inválido")
		return
	}
	if err := h.Portal.AdminDeleteNotice(r.Context(), actor, id); err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handlers) PortalAdminChangelog(w http.ResponseWriter, r *http.Request) {
	limit := queryInt(r, "limit", "50")
	entries, err := h.Portal.AdminChangelog(r.Context(), limit)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}

func (h *Handlers) PortalAdminCreateChangelog(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	var body struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	}
	if !decodePortalJSON(w, r, &body) {
		return
	}
	entry, err := h.Portal.AdminCreateChangelog(r.Context(), actor, body.Title, body.Body)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "entry": entry})
}

func (h *Handlers) PortalAdminDeleteChangelog(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	id, err := strconv.ParseInt(portalParam(r, "id"), 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "id do changelog inválido")
		return
	}
	if err := h.Portal.AdminDeleteChangelog(r.Context(), actor, id); err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (h *Handlers) PortalAdminSettings(w http.ResponseWriter, r *http.Request) {
	page, err := h.Portal.AdminSettings(r.Context())
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (h *Handlers) PortalAdminSetSetting(w http.ResponseWriter, r *http.Request) {
	actor, ok := h.portalSessionPlayer(w, r)
	if !ok {
		return
	}
	key := portalParam(r, "key")
	if key == "" {
		writeErr(w, http.StatusBadRequest, "chave da configuração é obrigatória")
		return
	}
	var body struct {
		Value json.RawMessage `json:"value"`
	}
	if !decodePortalJSON(w, r, &body) {
		return
	}
	value, ok := decodeSettingValue(body.Value)
	if !ok {
		writeErr(w, http.StatusBadRequest, "valor inválido")
		return
	}
	view, err := h.Portal.AdminSetSetting(r.Context(), actor, key, value)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "setting": view})
}

func decodeSettingValue(raw json.RawMessage) (string, bool) {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return "", true
	}
	switch trimmed[0] {
	case '"':
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return "", false
		}
		return text, true
	case '{', '[', 'n':
		return "", false
	default:
		// Numbers and booleans are accepted as text so both `"10"` and `10`
		// work; the catalogue's canonical parser still validates the value.
		return trimmed, true
	}
}

func (h *Handlers) PortalAdminListings(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	status := strings.TrimSpace(r.URL.Query().Get("status"))
	limit := queryInt(r, "limit", "100")
	out, err := h.Portal.AdminListings(r.Context(), status, q, limit)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handlers) PortalAdminAudit(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	limit := queryInt(r, "limit", "100")
	entries, err := h.Portal.AdminAudit(r.Context(), limit, q)
	if err != nil {
		h.portalError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries})
}
