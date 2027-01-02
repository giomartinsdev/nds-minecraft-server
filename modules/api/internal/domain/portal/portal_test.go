package portal

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

func TestLinkCodeConstants(t *testing.T) {
	if LinkCodeLength != 8 {
		t.Fatalf("LinkCodeLength = %d, want 8", LinkCodeLength)
	}
	if LinkCodeTTL != 10*time.Minute {
		t.Fatalf("LinkCodeTTL = %v, want 10m", LinkCodeTTL)
	}
	if SessionTTL != 7*24*time.Hour {
		t.Fatalf("SessionTTL = %v, want 7d", SessionTTL)
	}
	if len(LinkCodeAlphabet) != 32 {
		t.Fatalf("alphabet len = %d, want 32", len(LinkCodeAlphabet))
	}
	for _, banned := range []string{"I", "O", "0", "1"} {
		if strings.Contains(LinkCodeAlphabet, banned) {
			t.Fatalf("alphabet contains ambiguous character %q", banned)
		}
	}
}

func TestNewLinkCodeDeterministicAndUniformIndexing(t *testing.T) {
	// One byte per character; with a 32-character alphabet every byte is valid.
	in := []byte{0, 1, 2, 3, 30, 31, 8, 9}
	code, err := NewLinkCode(bytes.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	wantBytes := make([]byte, len(in))
	for i, b := range in {
		wantBytes[i] = LinkCodeAlphabet[int(b)]
	}
	if code != string(wantBytes) {
		t.Fatalf("code = %q, want %q", code, string(wantBytes))
	}
	if !ValidLinkCode(code) {
		t.Fatalf("generated code %q failed validation", code)
	}
}

func TestNewLinkCodeSkipsRejectedBytesForOddAlphabet(t *testing.T) {
	// The helper is generic; with a 10-byte alphabet, byte 250 is rejected and
	// the next byte (5) produces the first character.
	code, err := randomFromAlphabet(bytes.NewReader([]byte{250, 251, 252, 5, 6}), "abcdefghij", 2)
	if err != nil {
		t.Fatal(err)
	}
	if code != "fg" {
		t.Fatalf("code = %q, want fg", code)
	}
	if _, err := randomFromAlphabet(bytes.NewReader(nil), "", 1); err == nil {
		t.Fatal("expected error for empty alphabet")
	}
}

func TestNewLinkCodeReaderError(t *testing.T) {
	_, err := NewLinkCode(errorReader{})
	if err == nil {
		t.Fatal("expected reader error")
	}
}

type errorReader struct{}

func (errorReader) Read([]byte) (int, error) { return 0, io.ErrUnexpectedEOF }

func TestLinkCodeValidationAndNormalization(t *testing.T) {
	if got := NormalizeLinkCode("  abcd2345 \n"); got != "ABCD2345" {
		t.Fatalf("NormalizeLinkCode = %q", got)
	}
	valid := []string{"ABCD2345", "abcd2345", "  ABCD2345 ", "ZZZZ9999", "AAAA2222"}
	for _, code := range valid {
		if !ValidLinkCode(code) {
			t.Fatalf("ValidLinkCode(%q) = false, want true", code)
		}
	}
	invalid := []string{"", "ABCD234", "ABCD23456", "ABCD234I", "ABCD234O", "ABCD2340", "ABCD2341", "ABCD-345", "ABCD 345"}
	for _, code := range invalid {
		if ValidLinkCode(code) {
			t.Fatalf("ValidLinkCode(%q) = true, want false", code)
		}
	}
}

func TestSessionTokenAndHash(t *testing.T) {
	raw := make([]byte, 32)
	for i := range raw {
		raw[i] = byte(i)
	}
	token, err := NewSessionToken(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	want := "000102030405060708090a0b0c0d0e0f101112131415161718191a1b1c1d1e1f"
	if token != want {
		t.Fatalf("token = %q, want %q", token, want)
	}
	if len(token) != 64 {
		t.Fatalf("token len = %d, want 64", len(token))
	}
	if _, err := NewSessionToken(errorReader{}); err == nil {
		t.Fatal("expected token reader error")
	}

	sum := sha256.Sum256([]byte("abc"))
	if got, want := HashToken("abc"), hex.EncodeToString(sum[:]); got != want {
		t.Fatalf("HashToken(abc) = %q, want %q", got, want)
	}
	if HashToken("abc") == "abc" {
		t.Fatal("HashToken returned raw input")
	}
	if len(HashToken("")) != 64 {
		t.Fatalf("HashToken length = %d", len(HashToken("")))
	}
}

func TestLinkCodeLoginURL(t *testing.T) {
	cases := []struct{ in, code, name, want string }{
		{"https://example.test", "", "", "https://example.test/#/entrar"},
		{"https://example.test/", "", "", "https://example.test/#/entrar"},
		{"https://example.test///", "", "", "https://example.test/#/entrar"},
		{"https://example.test/portal", "", "", "https://example.test/portal/#/entrar"},
		{"https://example.test/portal//", "", "", "https://example.test/portal/#/entrar"},
		{"", "", "", "/#/entrar"},
		// The code and the nick ride in the fragment, never in the query, so
		// they never reach the server logs.
		{"https://example.test", "ABCD2345", "Steve", "https://example.test/#/entrar/ABCD2345/Steve"},
		{"https://example.test/", "abcd2345", " Steve ", "https://example.test/#/entrar/ABCD2345/Steve"},
		{"https://example.test", "ABCD2345", "", "https://example.test/#/entrar/ABCD2345"},
		// A malformed code is dropped instead of producing a link that 401s.
		{"https://example.test", "ABC", "Steve", "https://example.test/#/entrar"},
		// A nick with a slash must stay one fragment segment.
		{"https://example.test", "ABCD2345", "a/b", "https://example.test/#/entrar/ABCD2345/a%2Fb"},
	}
	for _, c := range cases {
		if got := LinkCodeLoginURL(c.in, c.code, c.name); got != c.want {
			t.Fatalf("LinkCodeLoginURL(%q, %q, %q) = %q, want %q", c.in, c.code, c.name, got, c.want)
		}
	}
}

func TestIsSecureRequest(t *testing.T) {
	cases := []struct {
		tls      bool
		forward  string
		expected bool
	}{
		{false, "", false},
		{true, "", true},
		{true, "http", true},
		{false, "https", true},
		{false, "HTTPS", true},
		{false, " https ", true},
		{false, "https, http", true},
		{false, "http, https", false},
		{false, "http", false},
	}
	for _, tc := range cases {
		if got := IsSecureRequest(tc.tls, tc.forward); got != tc.expected {
			t.Fatalf("IsSecureRequest(%v, %q) = %v, want %v", tc.tls, tc.forward, got, tc.expected)
		}
	}
}

func TestNormalizeUUID(t *testing.T) {
	want := "00000000-0000-0000-0000-0000000000ad"
	cases := []string{
		DevAdminUUID,
		strings.ToUpper(DevAdminUUID),
		"000000000000000000000000000000ad",
		"  00000000-0000-0000-0000-0000000000AD  ",
	}
	for _, input := range cases {
		got, ok := NormalizeUUID(input)
		if !ok || got != want {
			t.Fatalf("NormalizeUUID(%q) = (%q, %v), want (%q, true)", input, got, ok, want)
		}
	}
	for _, bad := range []string{"", "nope", "00000000-0000-0000-0000-0000000000ag", "123"} {
		if got, ok := NormalizeUUID(bad); ok || got != "" {
			t.Fatalf("NormalizeUUID(%q) = (%q, %v), want failure", bad, got, ok)
		}
	}
}

func TestDevAdminAndConfigGuard(t *testing.T) {
	if !IsDevAdminUUID(DevAdminUUID) {
		t.Fatal("DevAdminUUID not recognized")
	}
	if !IsDevAdminUUID("000000000000000000000000000000AD") {
		t.Fatal("compact uppercase DevAdminUUID not recognized")
	}
	if IsDevAdminUUID("11111111-1111-1111-1111-111111111111") {
		t.Fatal("random UUID recognized as dev admin")
	}
	if DevLoginAllowed(true) != true || DevLoginAllowed(false) != false {
		t.Fatal("DevLoginAllowed does not mirror its input")
	}

	zero := Config{}.normalized()
	def := DefaultConfig()
	if zero != def {
		t.Fatalf("normalized zero config = %+v, want %+v", zero, def)
	}
	if zero.DevLogin {
		t.Fatal("dev login default must be false")
	}
	custom := Config{PublicURL: "https://x.test", JavaAddress: "j:1", BedrockAddress: "b:2", ServerName: "S", DevLogin: true}.normalized()
	if custom.PublicURL != "https://x.test" || custom.JavaAddress != "j:1" ||
		custom.BedrockAddress != "b:2" || custom.ServerName != "S" || !custom.DevEnabled() {
		t.Fatalf("custom config changed: %+v", custom)
	}
}

func TestInvalidError(t *testing.T) {
	err := invalid("dados ruins")
	var typed *InvalidError
	if !errors.As(err, &typed) || typed.Msg != "dados ruins" {
		t.Fatalf("invalid error = %#v", err)
	}
	if !errors.Is(err, ErrInvalid) {
		t.Fatal("InvalidError does not unwrap to ErrInvalid")
	}
}

func TestCuratedFeatures(t *testing.T) {
	features := curatedFeatures()
	if len(features) < 8 || len(features) > 10 {
		t.Fatalf("features len = %d, want 8..10", len(features))
	}
	seen := make(map[string]bool)
	for _, f := range features {
		if f.ID == "" || f.Title == "" || f.Description == "" || f.Tag == "" {
			t.Fatalf("feature has empty field: %+v", f)
		}
		if seen[f.ID] {
			t.Fatalf("duplicate feature id %q", f.ID)
		}
		seen[f.ID] = true
	}
}
