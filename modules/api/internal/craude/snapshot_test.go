package craude

import (
	"archive/zip"
	"bytes"
	"context"
	"strings"
	"testing"
)

type fakePanel struct {
	dirs     map[string][]PanelEntry
	files    map[string][]byte
	requests []string
}

func (f *fakePanel) List(_ context.Context, dir string) ([]PanelEntry, error) {
	f.requests = append(f.requests, "list:"+dir)
	return f.dirs[dir], nil
}

func (f *fakePanel) Download(_ context.Context, p string, maxBytes int64) ([]byte, error) {
	f.requests = append(f.requests, "download:"+p)
	data, ok := f.files[p]
	if !ok {
		return nil, ErrTooLarge
	}
	if int64(len(data)) > maxBytes {
		return nil, ErrTooLarge
	}
	return append([]byte(nil), data...), nil
}

func makeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, content := range files {
		fw, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestPanelSnapshotProviderIndexesConfigsAndDatapacksReadOnly(t *testing.T) {
	pack := makeZip(t, map[string]string{
		"data/nova_structures/enchantment/photosynthesis.json": `{"description":"photosynthesis heals","value":1}`,
		"data/nova_structures/villager_trade/secret.json":      "token: hidden-trade-token\nphotosynthesis offers: jungle",
		"data/nova_structures/function/tick.mcfunction":        "say hello",
		"assets/nova_structures/lang/en_us.json":               `{"photosynthesis":"Photosynthesis"}`,
		"data/nova_structures/structure/temple.nbt":            "binary",
		"pack.mcmeta": `{"pack":{}}`,
	})
	panel := &fakePanel{
		dirs: map[string][]PanelEntry{
			"/plugins": {
				{Name: "NascerDoSol", IsFile: false},
				{Name: "CraftEngine", IsFile: false},
				{Name: "cache", IsFile: false},
			},
			"/plugins/NascerDoSol": {
				{Name: "config.yml", IsFile: true, Size: int64(len("api-key: abc\nfeature: true\n"))},
				{Name: "notes.secret.yml", IsFile: true, Size: 10},
				{Name: "backup.yml.bak", IsFile: true, Size: 10},
			},
			"/plugins/CraftEngine": {
				{Name: "items", IsFile: false},
			},
			"/plugins/CraftEngine/items": {
				{Name: "custom.yml", IsFile: true, Size: int64(len("item: sword\n"))},
				{Name: "config.yml", IsFile: true, Size: int64(len("secret.yml"))},
			},
			"/world/datapacks": {
				{Name: "Dungeons and Taverns v6.2.0.zip", IsFile: true, Size: int64(len(pack))},
			},
		},
		files: map[string][]byte{
			"/server.properties":                               []byte("rcon.password=top-secret\nview-distance=8\n"),
			"/plugins/NascerDoSol/config.yml":                  []byte("api-key: abc\nfeature: true\n"),
			"/plugins/NascerDoSol/notes.secret.yml":            []byte("x"),
			"/plugins/NascerDoSol/backup.yml.bak":              []byte("x"),
			"/plugins/CraftEngine/items/custom.yml":            []byte("item: sword\n"),
			"/plugins/CraftEngine/items/config.yml":            []byte("x"),
			"/world/datapacks/Dungeons and Taverns v6.2.0.zip": pack,
		},
	}
	provider := NewPanelSnapshotProvider(panel)
	snap, err := provider.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	all := ""
	paths := map[string]bool{}
	for _, source := range snap.Sources {
		paths[source.Path] = true
		all += source.Content + "\n"
	}
	if strings.Contains(all, "top-secret") || strings.Contains(all, "abc") || strings.Contains(all, "hidden-trade-token") {
		t.Fatalf("snapshot leaked secret: %s", all)
	}
	if !paths["/server.properties"] || !paths["/plugins/NascerDoSol/config.yml"] || !paths["/plugins/CraftEngine/items/custom.yml"] {
		t.Fatalf("missing allowlisted configs: %v", paths)
	}
	if !paths["/plugins/_indice.txt"] || !paths["/world/datapacks/_indice.txt"] {
		t.Fatalf("missing directory listings: %v", paths)
	}
	for _, source := range snap.Sources {
		if source.Path == "/plugins/_indice.txt" && (!strings.Contains(source.Content, "NascerDoSol") || !strings.Contains(source.Content, "CraftEngine")) {
			t.Fatalf("plugin listing incomplete: %s", source.Content)
		}
	}
	zipPath := "/world/datapacks/Dungeons and Taverns v6.2.0.zip!/data/nova_structures/enchantment/photosynthesis.json"
	if !paths[zipPath] {
		t.Fatalf("missing datapack entry %s in %v", zipPath, paths)
	}
	if paths["/plugins/NascerDoSol/notes.secret.yml"] || paths["/plugins/NascerDoSol/backup.yml.bak"] {
		t.Fatalf("disallowed config was indexed: %v", paths)
	}
	for p := range paths {
		if strings.Contains(p, "/assets/") || strings.Contains(p, "/structure/") || strings.HasSuffix(p, ".mcmeta") || strings.HasSuffix(p, ".nbt") {
			t.Fatalf("disallowed datapack entry indexed: %s", p)
		}
	}
	if !strings.Contains(all, "photosynthesis heals") || !strings.Contains(all, "say hello") {
		t.Fatalf("datapack content missing: %s", all)
	}
	for _, req := range panel.requests {
		if strings.Contains(req, "write") || strings.Contains(req, "command") {
			t.Fatalf("unexpected panel request: %s", req)
		}
	}
}
