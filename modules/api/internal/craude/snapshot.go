package craude

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Source is one redacted text document from the server. Path is the citation
// shown to the model: `/plugins/.../config.yml` or
// `/world/datapacks/<zip>!/<entry>`.
type Source struct {
	Path    string
	Kind    string
	Content string
}

// Snapshot is the immutable set of sources read from the panel at one instant.
type Snapshot struct {
	BuiltAt time.Time
	Sources []Source
}

// Find returns the source with the exact path.
func (s Snapshot) Find(p string) (Source, bool) {
	p = strings.TrimSpace(p)
	for _, source := range s.Sources {
		if source.Path == p {
			return source, true
		}
	}
	return Source{}, false
}

// SourceProvider builds the snapshot. Implementations are read-only.
type SourceProvider interface {
	Snapshot(ctx context.Context) (Snapshot, error)
}

// PanelSnapshotProvider downloads a bounded, allowlisted set of config files
// and datapack entries from the panel API. Every file is size-capped and every
// text passes through Redact before entering the snapshot.
type PanelSnapshotProvider struct {
	Panel                 PanelReader
	MaxFileBytes          int64
	MaxFiles              int
	MaxTotalBytes         int64
	MaxDatapackZipBytes   int64
	MaxDatapackEntryBytes int64
	MaxDatapackEntries    int
	MaxDatapackTotalBytes int64
}

// NewPanelSnapshotProvider applies conservative limits suitable for the API pod
// (128MiB memory limit): a snapshot keeps at most a few MiB of text.
func NewPanelSnapshotProvider(panel PanelReader) *PanelSnapshotProvider {
	return &PanelSnapshotProvider{
		Panel:                 panel,
		MaxFileBytes:          256 << 10,
		MaxFiles:              400,
		MaxTotalBytes:         8 << 20,
		MaxDatapackZipBytes:   32 << 20,
		MaxDatapackEntryBytes: 128 << 10,
		MaxDatapackEntries:    4000,
		MaxDatapackTotalBytes: 12 << 20,
	}
}

var skipDirs = map[string]bool{
	"cache":                     true,
	"libs":                      true,
	"generated":                 true,
	"translations":              true,
	"__textures__":              true,
	"backups":                   true,
	".quarantine":               true,
	"locale":                    true,
	"logs":                      true,
	"playerdata":                true,
	"stats":                     true,
	"advancements":              true,
	"pending_storage":           true,
	"default_assets":            true,
	"default_feature_populator": true,
	"default_templates":         true,
	"internal":                  true,
	"legacy_armor":              true,
}

var textExtensions = map[string]bool{
	".yml":        true,
	".yaml":       true,
	".json":       true,
	".txt":        true,
	".properties": true,
	".conf":       true,
	".toml":       true,
}

func allowedTextEntry(name string, size, maxBytes int64) bool {
	if size <= 0 || size > maxBytes {
		return false
	}
	lower := strings.ToLower(name)
	if strings.HasPrefix(lower, ".") || strings.Contains(lower, ".bak") || strings.Contains(lower, ".disabled") {
		return false
	}
	if strings.Contains(lower, "secret") || strings.Contains(lower, "credential") ||
		strings.Contains(lower, "password") || strings.Contains(lower, "token") {
		return false
	}
	return textExtensions[path.Ext(lower)]
}

// Snapshot reads the allowlisted configs and the active datapacks. Missing
// individual directories/files are skipped; if nothing can be read it returns
// the first error.
func (p *PanelSnapshotProvider) Snapshot(ctx context.Context) (Snapshot, error) {
	builder := &snapshotBuilder{
		ctx:      ctx,
		provider: p,
		snap:     Snapshot{BuiltAt: time.Now().UTC()},
		seen:     map[string]bool{},
	}
	builder.readTopLevelConfigs()
	builder.readPluginConfigs()
	for _, root := range []struct {
		p     string
		depth int
	}{
		{"/plugins/CustomTrades", 4},
		{"/plugins/CraftEngine", 3},
		{"/plugins/ExecutableCrafting/recipes", 3},
		{"/plugins/ExecutableCrafting/groups", 3},
		{"/plugins/ExecutableItems/items", 3},
		{"/plugins/ExecutableItems/sets", 2},
	} {
		builder.walk(root.p, root.depth)
	}
	builder.readDatapacks()

	if len(builder.snap.Sources) == 0 {
		if builder.firstErr != nil {
			return Snapshot{}, fmt.Errorf("nenhuma fonte lida do painel: %w", builder.firstErr)
		}
		return Snapshot{}, errors.New("nenhuma fonte encontrada no painel")
	}
	return builder.snap, nil
}

type snapshotBuilder struct {
	ctx        context.Context
	provider   *PanelSnapshotProvider
	snap       Snapshot
	seen       map[string]bool
	totalBytes int64
	firstErr   error
	dpEntries  int
	dpBytes    int64
}

func (b *snapshotBuilder) noteErr(err error) {
	if err != nil && b.firstErr == nil {
		b.firstErr = err
	}
}

func (b *snapshotBuilder) addSource(p, kind string, data []byte) bool {
	if b.seen[p] {
		return true
	}
	if len(b.snap.Sources) >= b.provider.MaxFiles || b.totalBytes+int64(len(data)) > b.provider.MaxTotalBytes {
		return false
	}
	b.seen[p] = true
	b.totalBytes += int64(len(data))
	b.snap.Sources = append(b.snap.Sources, Source{
		Path:    p,
		Kind:    kind,
		Content: Redact(string(data)),
	})
	return true
}

func (b *snapshotBuilder) readFile(p string, size, maxBytes int64) {
	if !allowedTextEntry(path.Base(p), size, maxBytes) {
		return
	}
	if b.seen[p] || len(b.snap.Sources) >= b.provider.MaxFiles {
		return
	}
	data, err := b.provider.Panel.Download(b.ctx, p, maxBytes)
	if err != nil {
		if !errors.Is(err, ErrTooLarge) {
			b.noteErr(fmt.Errorf("baixar %s: %w", p, err))
		}
		return
	}
	b.addSource(p, "config", data)
}

func (b *snapshotBuilder) readTopLevelConfigs() {
	for _, p := range []string{
		"/server.properties", "/bukkit.yml", "/spigot.yml", "/purpur.yml", "/config.yml",
	} {
		if b.ctx.Err() != nil {
			return
		}
		data, err := b.provider.Panel.Download(b.ctx, p, b.provider.MaxFileBytes)
		if err != nil {
			b.noteErr(fmt.Errorf("baixar %s: %w", p, err))
			continue
		}
		b.addSource(p, "config", data)
	}
}

func (b *snapshotBuilder) readPluginConfigs() {
	plugins, err := b.provider.Panel.List(b.ctx, "/plugins")
	if err != nil {
		b.noteErr(fmt.Errorf("listar /plugins: %w", err))
		return
	}
	b.addListing("/plugins/_indice.txt", "/plugins", plugins)
	for _, entry := range plugins {
		if entry.IsFile || strings.HasPrefix(entry.Name, ".") || skipDirs[strings.ToLower(entry.Name)] {
			continue
		}
		base := "/plugins/" + entry.Name
		children, err := b.provider.Panel.List(b.ctx, base)
		if err != nil {
			b.noteErr(fmt.Errorf("listar %s: %w", base, err))
			continue
		}
		for _, child := range children {
			if !child.IsFile {
				continue
			}
			lower := strings.ToLower(child.Name)
			if lower == "config.yml" || lower == "config.yaml" || lower == "config.json" {
				b.readFile(base+"/"+child.Name, child.Size, b.provider.MaxFileBytes)
			}
		}
	}
}

func (b *snapshotBuilder) walk(dir string, depth int) {
	if depth < 0 || len(b.snap.Sources) >= b.provider.MaxFiles {
		return
	}
	entries, err := b.provider.Panel.List(b.ctx, dir)
	if err != nil {
		b.noteErr(fmt.Errorf("listar %s: %w", dir, err))
		return
	}
	for _, entry := range entries {
		if b.ctx.Err() != nil || len(b.snap.Sources) >= b.provider.MaxFiles {
			return
		}
		full := dir + "/" + entry.Name
		if entry.IsFile {
			b.readFile(full, entry.Size, b.provider.MaxFileBytes)
			continue
		}
		if skipDirs[strings.ToLower(entry.Name)] || strings.HasPrefix(entry.Name, ".") {
			continue
		}
		b.walk(full, depth-1)
	}
}

// addListing records what a directory contains. Questions like "quais plugins
// existem no servidor?" are answered from the panel's real listing instead of
// from memory; old backups are left out so the list matches the running set.
func (b *snapshotBuilder) addListing(path, dir string, entries []PanelEntry) {
	var out strings.Builder
	out.WriteString("Conteúdo de " + dir + " (listagem real do servidor):\n")
	count := 0
	for _, entry := range entries {
		lower := strings.ToLower(entry.Name)
		if strings.HasPrefix(lower, ".") || strings.Contains(lower, ".bak") ||
			strings.Contains(lower, ".failed") || count >= 200 {
			continue
		}
		kind := "arquivo"
		if !entry.IsFile {
			kind = "pasta"
		}
		out.WriteString("- " + entry.Name + " (" + kind + ")\n")
		count++
	}
	b.addSource(path, "listing", []byte(out.String()))
}

func (b *snapshotBuilder) readDatapacks() {
	if b.ctx.Err() != nil {
		return
	}
	zips, err := b.provider.Panel.List(b.ctx, "/world/datapacks")
	if err != nil {
		b.noteErr(fmt.Errorf("listar datapacks: %w", err))
		return
	}
	sort.Slice(zips, func(i, j int) bool { return zips[i].Name < zips[j].Name })
	b.addListing("/world/datapacks/_indice.txt", "/world/datapacks", zips)
	for _, entry := range zips {
		if b.ctx.Err() != nil {
			return
		}
		if !entry.IsFile || !strings.HasSuffix(strings.ToLower(entry.Name), ".zip") {
			continue
		}
		if entry.Size <= 0 || entry.Size > b.provider.MaxDatapackZipBytes {
			continue
		}
		zipPath := "/world/datapacks/" + entry.Name
		blob, err := b.provider.Panel.Download(b.ctx, zipPath, b.provider.MaxDatapackZipBytes)
		if err != nil {
			b.noteErr(fmt.Errorf("baixar %s: %w", zipPath, err))
			continue
		}
		reader, err := zip.NewReader(bytes.NewReader(blob), int64(len(blob)))
		if err != nil {
			b.noteErr(fmt.Errorf("abrir %s: %w", zipPath, err))
			continue
		}
		b.indexDatapack(zipPath, reader)
	}
}

func (b *snapshotBuilder) indexDatapack(zipPath string, reader *zip.Reader) {
	for _, file := range reader.File {
		if b.dpEntries >= b.provider.MaxDatapackEntries || b.dpBytes >= b.provider.MaxDatapackTotalBytes {
			return
		}
		if file.FileInfo().IsDir() || !strings.HasPrefix(file.Name, "data/") {
			continue
		}
		lower := strings.ToLower(file.Name)
		if !(strings.HasSuffix(lower, ".json") || strings.HasSuffix(lower, ".mcfunction") || strings.HasSuffix(lower, ".txt")) {
			continue
		}
		if file.UncompressedSize64 == 0 || file.UncompressedSize64 > uint64(b.provider.MaxDatapackEntryBytes) {
			continue
		}
		if strings.Contains(lower, "/structure/") {
			continue
		}
		src, err := file.Open()
		if err != nil {
			continue
		}
		data, err := readAllLimit(src, b.provider.MaxDatapackEntryBytes)
		src.Close()
		if err != nil {
			continue
		}
		if b.dpBytes+int64(len(data)) > b.provider.MaxDatapackTotalBytes {
			return
		}
		virtual := zipPath + "!/" + file.Name
		if b.seen[virtual] {
			continue
		}
		b.seen[virtual] = true
		b.dpEntries++
		b.dpBytes += int64(len(data))
		b.snap.Sources = append(b.snap.Sources, Source{
			Path:    virtual,
			Kind:    "datapack",
			Content: Redact(string(data)),
		})
	}
}

func readAllLimit(r io.Reader, max int64) ([]byte, error) {
	var buf bytes.Buffer
	tmp := make([]byte, 32<<10)
	var total int64
	for {
		n, err := r.Read(tmp)
		if n > 0 {
			total += int64(n)
			if total > max {
				return nil, ErrTooLarge
			}
			buf.Write(tmp[:n])
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
	}
	return buf.Bytes(), nil
}

func normalizeSearch(value string) string {
	var b strings.Builder
	b.Grow(len(value))
	for _, r := range strings.ToLower(value) {
		switch r {
		case 'á', 'à', 'â', 'ã', 'ä':
			b.WriteRune('a')
		case 'é', 'è', 'ê', 'ë':
			b.WriteRune('e')
		case 'í', 'ì', 'î', 'ï':
			b.WriteRune('i')
		case 'ó', 'ò', 'ô', 'õ', 'ö':
			b.WriteRune('o')
		case 'ú', 'ù', 'û', 'ü':
			b.WriteRune('u')
		case 'ç':
			b.WriteRune('c')
		default:
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(r)
			} else {
				b.WriteByte(' ')
			}
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}
