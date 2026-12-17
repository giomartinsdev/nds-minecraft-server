package craude

import (
	"strings"
	"testing"
)

func TestSearchRankedFindsMultiWordWithStopwords(t *testing.T) {
	snap := Snapshot{Sources: []Source{
		{
			Path:    "/world/datapacks/DNT.zip!/data/nova_structures/villager_trade/librarian_mending.json",
			Kind:    "datapack",
			Content: "{\"offers\":[{\"wanted\":\"minecraft:emerald\",\"result\":\"minecraft:enchanted_book\"}]}\n# mending trade",
		},
		{
			Path:    "/plugins/NascerDoSol/config.yml",
			Kind:    "config",
			Content: "craude:\n  enabled: true\n",
		},
	}, BuiltAt: testSnapshot().BuiltAt}
	text, cited := searchSnapshot(snap, "como conseguir mending no servidor")
	if len(cited) == 0 || !strings.Contains(cited[0], "librarian_mending.json") {
		t.Fatalf("expected mending file first, cited=%v text=%s", cited, text)
	}
	if strings.Contains(text, "/plugins/NascerDoSol/config.yml") {
		t.Fatalf("unrelated config should not match mending query: %s", text)
	}
}

func TestSearchFindsPluginListing(t *testing.T) {
	snap := Snapshot{Sources: []Source{
		{Path: "/plugins/_indice.txt", Kind: "listing", Content: "Conteúdo de /plugins:\n- CraftEngine (pasta)\n- NascerDoSol (pasta)\n"},
		{Path: "/server.properties", Kind: "config", Content: "view-distance=8\n"},
	}}
	text, cited := searchSnapshot(snap, "quais plugins tem no servidor")
	if len(cited) != 1 || cited[0] != "/plugins/_indice.txt" {
		t.Fatalf("expected plugin index cited, got %v\n%s", cited, text)
	}
	if !strings.Contains(text, "CraftEngine") {
		t.Fatalf("listing content missing: %s", text)
	}
}
