package craude

import (
	"strings"
	"testing"
)

func TestRedactSecretsAndKeepsGameplay(t *testing.T) {
	input := strings.Join([]string{
		"api-key: \"super-secret-key\"",
		"craude:",
		"  token: abc123",
		"  password: hunter2",
		"  auth: basic-xyz",
		"  webhook-url: https://example.test/hook",
		"  max-tokens: 600",
		"  photosynthesis: true",
		`{"apiKey":"json-secret","value":15,"secret_note":"hidden"}`,
		"Authorization: Bearer abcdef1234567890",
	}, "\n")

	got := Redact(input)
	for _, leaked := range []string{"super-secret-key", "abc123", "hunter2", "basic-xyz", "example.test/hook", "json-secret", "hidden", "abcdef1234567890"} {
		if strings.Contains(got, leaked) {
			t.Fatalf("redaction leaked %q in:\n%s", leaked, got)
		}
	}
	for _, kept := range []string{"max-tokens: 600", "photosynthesis: true", `"value":15`} {
		if !strings.Contains(got, kept) {
			t.Fatalf("redaction removed gameplay data %q in:\n%s", kept, got)
		}
	}
}

func TestNormalizeSearchAccents(t *testing.T) {
	if got := normalizeSearch("Fotossíntese, Templo!"); got != "fotossintese templo" {
		t.Fatalf("normalizeSearch = %q", got)
	}
}
