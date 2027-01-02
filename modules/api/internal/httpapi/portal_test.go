package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/portal"
)

func discardLog() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newPortalRouter(t *testing.T, devLogin bool, apiKey string) http.Handler {
	t.Helper()
	log := discardLog()
	svc := portal.NewService(nil, portal.Config{
		PublicURL:      "https://portal.test",
		JavaAddress:    "java.test:1",
		BedrockAddress: "bedrock.test:2",
		ServerName:     "Test",
		DevLogin:       devLogin,
	}, log)
	return NewRouter(&Handlers{Portal: svc, Log: log, APIKey: apiKey})
}

func doPortalRequest(t *testing.T, router http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var reader io.Reader
	if body != "" {
		reader = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, reader)
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func assertJSONError(t *testing.T, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, status, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type = %q, want application/json", ct)
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("body is not JSON: %v; body = %s", err, rec.Body.String())
	}
	if _, ok := payload["error"]; !ok {
		t.Fatalf("JSON error missing error key: %s", rec.Body.String())
	}
}

func TestPortalUnknownRoutesReturnJSON404(t *testing.T) {
	router := newPortalRouter(t, false, "plugin-key")
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete} {
		headers := map[string]string{}
		if method != http.MethodGet {
			headers["X-Portal-Request"] = "web"
		}
		rec := doPortalRequest(t, router, method, "/api/portal/does-not-exist", "", headers)
		assertJSONError(t, rec, http.StatusNotFound)
	}
	rec := doPortalRequest(t, router, http.MethodGet, "/api/portal", "", nil)
	assertJSONError(t, rec, http.StatusNotFound)
}

func TestPortalDisabledDevRoutesReturnJSON404(t *testing.T) {
	router := newPortalRouter(t, false, "plugin-key")
	// GET without CSRF concerns.
	assertJSONError(t, doPortalRequest(t, router, http.MethodGet, "/api/portal/auth/dev/accounts", "", nil), http.StatusNotFound)
	// Disabled POST is 404 even without the CSRF header.
	assertJSONError(t, doPortalRequest(t, router, http.MethodPost, "/api/portal/auth/dev", `{"uuid":"`+portal.DevAdminUUID+`"}`, nil), http.StatusNotFound)
	assertJSONError(t, doPortalRequest(t, router, http.MethodPost, "/api/portal/auth/dev", `{"uuid":"`+portal.DevAdminUUID+`"}`, map[string]string{"X-Portal-Request": "web"}), http.StatusNotFound)
}

func TestPortalCSRFHeaderOnNonGet(t *testing.T) {
	router := newPortalRouter(t, false, "plugin-key")

	assertJSONError(t, doPortalRequest(t, router, http.MethodPost, "/api/portal/auth/link", `{}`, nil), http.StatusForbidden)
	assertJSONError(t, doPortalRequest(t, router, http.MethodPost, "/api/portal/auth/link", `{}`, map[string]string{"X-Portal-Request": "other"}), http.StatusForbidden)
	assertJSONError(t, doPortalRequest(t, router, http.MethodPost, "/api/portal/auth/logout", ``, nil), http.StatusForbidden)

	// With the header, the same route reaches the portal auth logic and refuses
	// the malformed code with 401 (not the plugin API-key error).
	rec := doPortalRequest(t, router, http.MethodPost, "/api/portal/auth/link", `{"name":"Gio","code":"bad"}`, map[string]string{"X-Portal-Request": "web"})
	assertJSONError(t, rec, http.StatusUnauthorized)
	if strings.Contains(rec.Body.String(), "chave da API") {
		t.Fatalf("portal route hit apiKey middleware: %s", rec.Body.String())
	}
}

func TestPortalAuthInvalidBodyAndLogout(t *testing.T) {
	router := newPortalRouter(t, false, "plugin-key")
	web := map[string]string{"X-Portal-Request": "web"}

	assertJSONError(t, doPortalRequest(t, router, http.MethodPost, "/api/portal/auth/link", `{"name":`, web), http.StatusBadRequest)

	rec := doPortalRequest(t, router, http.MethodPost, "/api/portal/auth/logout", ``, web)
	if rec.Code != http.StatusOK {
		t.Fatalf("logout status = %d body = %s", rec.Code, rec.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["ok"] != true {
		t.Fatalf("logout payload = %v", payload)
	}
	cookies := rec.Result().Cookies()
	var sessionCookie *http.Cookie
	for _, c := range cookies {
		if c.Name == portal.SessionCookieName {
			sessionCookie = c
		}
	}
	if sessionCookie == nil {
		t.Fatalf("logout did not clear cookie: %v", rec.Header().Get("Set-Cookie"))
	}
	if sessionCookie.MaxAge != -1 && sessionCookie.MaxAge != 0 {
		t.Fatalf("logout cookie MaxAge = %d, want cleared", sessionCookie.MaxAge)
	}
	if !sessionCookie.HttpOnly || sessionCookie.Path != "/" || sessionCookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("logout cookie attributes = %+v", sessionCookie)
	}
}

func TestPortalSessionRoutesRequireCookie(t *testing.T) {
	router := newPortalRouter(t, false, "plugin-key")
	for _, path := range []string{
		"/api/portal/me",
		"/api/portal/me/profile",
		"/api/portal/me/wallet",
		"/api/portal/me/shop",
		"/api/portal/me/storage",
		"/api/portal/me/pets",
		"/api/portal/me/guild",
		"/api/portal/me/hearts",
		"/api/portal/me/professions",
		"/api/portal/me/polls",
		"/api/portal/me/inbox",
		"/api/portal/me/dimensions",
		"/api/portal/admin/overview",
		"/api/portal/admin/players",
		"/api/portal/admin/polls",
		"/api/portal/admin/notices",
		"/api/portal/admin/changelog",
		"/api/portal/admin/settings",
		"/api/portal/admin/listings",
		"/api/portal/admin/audit",
	} {
		assertJSONError(t, doPortalRequest(t, router, http.MethodGet, path, "", nil), http.StatusUnauthorized)
	}
}

func TestPortalAdminMiddleware(t *testing.T) {
	h := &Handlers{Log: discardLog()}
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, map[string]any{"ok": true}) })
	wrapped := h.portalAdmin(ok)

	// No player in context => 401.
	rec := httptest.NewRecorder()
	wrapped.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/portal/admin/overview", nil))
	assertJSONError(t, rec, http.StatusUnauthorized)

	// Player without is_admin => 403.
	req := httptest.NewRequest(http.MethodGet, "/api/portal/admin/overview", nil)
	req = req.WithContext(context.WithValue(req.Context(), portalCtxKey{}, portal.Player{UUID: "u", Name: "N", IsAdmin: false}))
	rec = httptest.NewRecorder()
	wrapped.ServeHTTP(rec, req)
	assertJSONError(t, rec, http.StatusForbidden)

	// Admin => passes through.
	req = httptest.NewRequest(http.MethodGet, "/api/portal/admin/overview", nil)
	req = req.WithContext(context.WithValue(req.Context(), portalCtxKey{}, portal.Player{UUID: "u", Name: "A", IsAdmin: true}))
	rec = httptest.NewRecorder()
	wrapped.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("admin pass status = %d body = %s", rec.Code, rec.Body.String())
	}
}

func TestPortalWebHeaderMiddleware(t *testing.T) {
	h := &Handlers{Log: discardLog()}
	called := 0
	inner := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called++
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	})
	wrapped := h.portalWebHeader(inner)

	cases := []struct {
		method string
		header string
		want   int
	}{
		{http.MethodGet, "", http.StatusOK},
		{http.MethodHead, "", http.StatusOK},
		{http.MethodPost, "", http.StatusForbidden},
		{http.MethodPut, "web", http.StatusOK},
		{http.MethodPatch, "", http.StatusForbidden},
		{http.MethodDelete, "web", http.StatusOK},
		{http.MethodPost, " web ", http.StatusOK},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, "/api/portal/x", nil)
		if tc.header != "" {
			req.Header.Set("X-Portal-Request", tc.header)
		}
		rec := httptest.NewRecorder()
		wrapped.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Fatalf("%s header=%q status = %d, want %d", tc.method, tc.header, rec.Code, tc.want)
		}
	}
	if called == 0 {
		t.Fatal("inner handler never called")
	}
}

func TestPortalErrorMapping(t *testing.T) {
	h := &Handlers{Log: discardLog()}
	cases := []struct {
		err  error
		want int
	}{
		{&portal.InvalidError{Msg: "campo inválido"}, http.StatusBadRequest},
		{portal.ErrDisabled, http.StatusNotFound},
		{portal.ErrUnauthorized, http.StatusUnauthorized},
		{portal.ErrForbidden, http.StatusForbidden},
		{portal.ErrNotFound, http.StatusNotFound},
		{portal.ErrInsufficientFunds, http.StatusConflict},
		{portal.ErrConflict, http.StatusConflict},
		{portal.ErrInvalid, http.StatusBadRequest},
	}
	for _, tc := range cases {
		rec := httptest.NewRecorder()
		h.portalError(rec, tc.err)
		assertJSONError(t, rec, tc.want)
	}
	rec := httptest.NewRecorder()
	h.portalError(rec, errors.New("SQL secret select * from portal.sessions"))
	assertJSONError(t, rec, http.StatusInternalServerError)
	if strings.Contains(rec.Body.String(), "SQL") || strings.Contains(rec.Body.String(), "portal.sessions") {
		t.Fatalf("internal error leaked: %s", rec.Body.String())
	}
}

func TestPortalLinkCodeRouteRequiresAPIKey(t *testing.T) {
	router := newPortalRouter(t, false, "plugin-key")
	rec := doPortalRequest(t, router, http.MethodPost, "/v1/portal/link-codes", `{"uuid":"`+portal.DevAdminUUID+`","name":"Admin","admin":false}`, nil)
	assertJSONError(t, rec, http.StatusUnauthorized)

	// With the key, validation happens before any database call.
	rec = doPortalRequest(t, router, http.MethodPost, "/v1/portal/link-codes", `{"uuid":"not-a-uuid","name":"Admin","admin":false}`, map[string]string{"X-Api-Key": "plugin-key"})
	assertJSONError(t, rec, http.StatusBadRequest)
}

func TestPortalCookieHelperFlags(t *testing.T) {
	h := &Handlers{Log: discardLog()}

	req := httptest.NewRequest(http.MethodPost, "/api/portal/auth/link", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	h.setPortalCookie(rec, req, "token-value")
	cookies := rec.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("cookies = %d, want 1", len(cookies))
	}
	c := cookies[0]
	if c.Name != portal.SessionCookieName || c.Value != "token-value" || c.Path != "/" ||
		!c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode ||
		c.MaxAge != int(portal.SessionTTL/time.Second) {
		t.Fatalf("cookie = %+v", c)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/portal/auth/link", nil)
	rec = httptest.NewRecorder()
	h.setPortalCookie(rec, req, "token-value")
	if rec.Result().Cookies()[0].Secure {
		t.Fatal("cookie marked Secure on plain HTTP")
	}
}

func TestPortalMiscHelpers(t *testing.T) {
	if got := queryInt(httptest.NewRequest(http.MethodGet, "/?limit=42", nil), "limit", "10"); got != 42 {
		t.Fatalf("queryInt = %d, want 42", got)
	}
	if got := queryInt(httptest.NewRequest(http.MethodGet, "/?limit=oops", nil), "limit", "10"); got != 0 {
		t.Fatalf("queryInt invalid = %d, want 0", got)
	}
	if got := queryInt(httptest.NewRequest(http.MethodGet, "/", nil), "limit", "10"); got != 10 {
		t.Fatalf("queryInt fallback = %d, want 10", got)
	}

	if got := portalClientIP(httptest.NewRequest(http.MethodGet, "/", nil)); got == "" {
		t.Fatal("portalClientIP returned empty")
	}
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.7, 10.0.0.1")
	if got := portalClientIP(req); got != "203.0.113.7" {
		t.Fatalf("forwarded ip = %q", got)
	}

	limiter := newPortalRateLimiter()
	now := time.Unix(1000, 0)
	for i := 0; i < portalAuthFailLimit; i++ {
		if limiter.blocked("ip", now) {
			t.Fatalf("blocked early at attempt %d", i)
		}
		limiter.fail("ip", now)
	}
	if !limiter.blocked("ip", now) {
		t.Fatal("limiter did not block after limit")
	}
	if limiter.blocked("other", now) {
		t.Fatal("limiter blocked another ip")
	}
	if limiter.blocked("ip", now.Add(portalAuthFailWindow+time.Second)) {
		t.Fatal("limiter did not expire old failures")
	}

	cases := []struct {
		raw   string
		value string
		ok    bool
	}{
		{`"10"`, "10", true},
		{`10`, "10", true},
		{`true`, "true", true},
		{`0.5`, "0.5", true},
		{``, "", true},
		{`null`, "", false},
		{`{}`, "", false},
		{`[]`, "", false},
	}
	for _, tc := range cases {
		value, ok := decodeSettingValue(json.RawMessage(tc.raw))
		if ok != tc.ok || value != tc.value {
			t.Fatalf("decodeSettingValue(%q) = (%q, %v), want (%q, %v)", tc.raw, value, ok, tc.value, tc.ok)
		}
	}
}

func TestPortalNilDisablesRoutesAndServesSPA(t *testing.T) {
	log := discardLog()
	router := NewRouter(&Handlers{Log: log, APIKey: "plugin-key"})
	assertJSONError(t, doPortalRequest(t, router, http.MethodGet, "/api/portal/public/overview", "", nil), http.StatusNotFound)
	web := map[string]string{"X-Portal-Request": "web"}
	assertJSONError(t, doPortalRequest(t, router, http.MethodPost, "/api/portal/auth/link", `{}`, web), http.StatusNotFound)

	rec := doPortalRequest(t, router, http.MethodGet, "/app.js", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /app.js status = %d, want 200", rec.Code)
	}
	if strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("GET /app.js Content-Type = %q", rec.Header().Get("Content-Type"))
	}
}
