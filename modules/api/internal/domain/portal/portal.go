// Package portal owns the browser portal backend: session cookies, one-time
// in-game link codes, the public server overview and the player/admin queries
// and mutations exposed under `/api/portal`.
//
// ## Why the portal has its own package
//
// The game menu and the web portal answer different audiences from the same
// database. Keeping the portal queries here keeps the screen kernel unchanged
// and gives one place to enforce the two portal-specific rules: a player route
// is always scoped to the session UUID, and every admin write leaves an
// `ops.audit_journal` row with source `app`.
//
// ## Why tokens and codes are hashed at rest
//
// A session cookie is a bearer token and an in-game code is a short-lived
// password. Storing either raw would make a read-only database leak enough to
// impersonate players. SHA-256 is enough because the input has 256 bits of
// entropy (cookie) or is short-lived and rate-limited (code); no password
// stretching is warranted for random secrets.
package portal

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	// SessionCookieName is the browser cookie carrying the portal session token.
	SessionCookieName = "nds_portal_session"
	// SessionTTL is how long a portal login stays valid.
	SessionTTL = 7 * 24 * time.Hour
	// LinkCodeTTL is how long an in-game code can be redeemed.
	LinkCodeTTL = 10 * time.Minute
	// LinkCodeLength is the number of characters in a link code.
	LinkCodeLength = 8
	// LinkCodeAlphabet omits look-alike characters (I, O, 0, 1) so a code read
	// from the game chat can be typed back without ambiguity.
	LinkCodeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

	// DevAdminUUID is the synthetic administrator offered only by dev login.
	DevAdminUUID  = "00000000-0000-0000-0000-0000000000ad"
	DevAdminName  = "Admin"
	DevAdminLabel = "Admin (dev)"

	// MaxWalletAdjust is the absolute limit of one admin wallet adjustment.
	MaxWalletAdjust int64 = 1_000_000
	// MaxReasonRunes is the admin adjustment reason cap.
	MaxReasonRunes = 200
)

// Config is what the portal needs from the environment.
type Config struct {
	PublicURL      string
	JavaAddress    string
	BedrockAddress string
	ServerName     string
	DevLogin       bool
}

// DefaultConfig mirrors the config package defaults; it keeps a zero Config in
// tests and wiring safe without panicking on missing strings.
func DefaultConfig() Config {
	return Config{
		PublicURL:      "https://nds-dev.giomartins.dev",
		JavaAddress:    "190.115.198.238:10073",
		BedrockAddress: "190.115.198.238:10074",
		ServerName:     "Nascer do Sol",
	}
}

func (c Config) normalized() Config {
	def := DefaultConfig()
	if strings.TrimSpace(c.PublicURL) == "" {
		c.PublicURL = def.PublicURL
	}
	if strings.TrimSpace(c.JavaAddress) == "" {
		c.JavaAddress = def.JavaAddress
	}
	if strings.TrimSpace(c.BedrockAddress) == "" {
		c.BedrockAddress = def.BedrockAddress
	}
	if strings.TrimSpace(c.ServerName) == "" {
		c.ServerName = def.ServerName
	}
	return c
}

// DevEnabled is the single guard for every dev-login route.
func (c Config) DevEnabled() bool { return c.DevLogin }

// Player is the authenticated identity carried in responses.
type Player struct {
	UUID    string `json:"uuid"`
	Name    string `json:"name"`
	IsAdmin bool   `json:"is_admin"`
}

// DevAccount is one row of the dev login picker.
type DevAccount struct {
	UUID    string `json:"uuid"`
	Name    string `json:"name"`
	IsAdmin bool   `json:"is_admin"`
	Label   string `json:"label"`
}

// LinkCodeRequest is the plugin's request to issue a login code.
type LinkCodeRequest struct {
	UUID  string
	Name  string
	Admin bool
}

// LinkCodeResponse is what the plugin prints in game.
type LinkCodeResponse struct {
	Code      string    `json:"code"`
	ExpiresAt time.Time `json:"expires_at"`
	LoginURL  string    `json:"login_url"`
}

// Validation and transport-neutral refusals. The HTTP layer maps each one to
// its status and Portuguese sentence.
var (
	ErrDisabled          = errors.New("portal: recurso desativado")
	ErrUnauthorized      = errors.New("portal: não autorizado")
	ErrForbidden         = errors.New("portal: sem permissão")
	ErrNotFound          = errors.New("portal: não encontrado")
	ErrConflict          = errors.New("portal: conflito")
	ErrInsufficientFunds = errors.New("portal: saldo insuficiente")
	ErrInvalid           = errors.New("portal: dados inválidos")
)

// InvalidError carries the Portuguese reason for a 400 response.
type InvalidError struct{ Msg string }

func (e *InvalidError) Error() string { return e.Msg }

// Unwrap lets errors.Is(err, ErrInvalid) work.
func (e *InvalidError) Unwrap() error { return ErrInvalid }

func invalid(msg string) error { return &InvalidError{Msg: msg} }

/* ------------------------------------------------------------- pure helpers */

// NewLinkCode draws a code of LinkCodeLength unambiguous characters. Rejection
// sampling keeps the distribution uniform for any alphabet size.
func NewLinkCode(reader io.Reader) (string, error) {
	return randomFromAlphabet(reader, LinkCodeAlphabet, LinkCodeLength)
}

func randomFromAlphabet(reader io.Reader, alphabet string, length int) (string, error) {
	if reader == nil {
		reader = rand.Reader
	}
	if len(alphabet) == 0 || length <= 0 {
		return "", errors.New("portal: invalid alphabet or length")
	}
	// The largest multiple of len(alphabet) that fits a byte; bytes above it
	// are rejected instead of folded, which would bias low indices. Kept as int
	// because byte(256) overflows to 0 and would reject every draw.
	limit := 256 - (256 % len(alphabet))
	out := make([]byte, 0, length)
	buf := make([]byte, 1)
	for len(out) < length {
		if _, err := io.ReadFull(reader, buf); err != nil {
			return "", fmt.Errorf("portal: generate code: %w", err)
		}
		if int(buf[0]) >= limit {
			continue
		}
		out = append(out, alphabet[int(buf[0])%len(alphabet)])
	}
	return string(out), nil
}

// NormalizeLinkCode canonicalizes what the browser typed: trimming spaces and
// accepting lower case is friendlier and the code alphabet is unambiguous.
func NormalizeLinkCode(code string) string {
	return strings.ToUpper(strings.TrimSpace(code))
}

// ValidLinkCode checks the canonical format (length and alphabet).
func ValidLinkCode(code string) bool {
	code = NormalizeLinkCode(code)
	if len(code) != LinkCodeLength {
		return false
	}
	for i := 0; i < len(code); i++ {
		if !strings.ContainsRune(LinkCodeAlphabet, rune(code[i])) {
			return false
		}
	}
	return true
}

// NewSessionToken draws 32 random bytes encoded as hex (64 characters).
func NewSessionToken(reader io.Reader) (string, error) {
	if reader == nil {
		reader = rand.Reader
	}
	buf := make([]byte, 32)
	if _, err := io.ReadFull(reader, buf); err != nil {
		return "", fmt.Errorf("portal: generate session token: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

// HashToken is the SHA-256 hex digest stored in portal.sessions and
// portal.link_codes.
func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// LinkCodeLoginURL is the one-click login link handed to the player in chat.
//
// The code and the nick travel inside the hash fragment: browsers never send
// the fragment to the server, so the code stays out of the API access logs and
// out of the ingress while the SPA still reads it and logs in on load. An empty
// code falls back to the passwordless login page.
func LinkCodeLoginURL(publicURL, code, name string) string {
	base := strings.TrimRight(publicURL, "/") + "/#/entrar"
	code = NormalizeLinkCode(code)
	if !ValidLinkCode(code) {
		return base
	}
	link := base + "/" + encodeURIPath(code)
	if name = strings.TrimSpace(name); name != "" {
		link += "/" + encodeURIPath(name)
	}
	return link
}

// IsSecureRequest decides whether the session cookie gets the Secure flag.
// TLS terminating at the ingress sets X-Forwarded-Proto; a comma list can
// appear when there are several proxies, so only the first hop is inspected.
func IsSecureRequest(tls bool, forwardedProto string) bool {
	if tls {
		return true
	}
	first := forwardedProto
	if i := strings.IndexByte(first, ','); i >= 0 {
		first = first[:i]
	}
	return strings.EqualFold(strings.TrimSpace(first), "https")
}

// NormalizeUUID accepts hyphenated and compact forms and returns the canonical
// lower-case hyphenated UUID.
func NormalizeUUID(raw string) (string, bool) {
	parsed, err := uuid.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", false
	}
	return parsed.String(), true
}

// IsDevAdminUUID reports whether the id is the synthetic development admin.
func IsDevAdminUUID(raw string) bool {
	id, ok := NormalizeUUID(raw)
	if !ok {
		return false
	}
	admin, _ := NormalizeUUID(DevAdminUUID)
	return id == admin
}

// DevLoginAllowed is the explicit guard used by the dev routes and tests: the
// feature only exists when the deployment opted in.
func DevLoginAllowed(enabled bool) bool { return enabled }

// encodeURIPath protects path segments from accidental escaping when the
// browser sends a slug. Kept tiny and pure for tests.
func encodeURIPath(segment string) string { return url.PathEscape(segment) }
