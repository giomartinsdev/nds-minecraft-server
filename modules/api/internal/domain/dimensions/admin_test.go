package dimensions

import (
	"strconv"
	"testing"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
)

// The catalogue is the contract between the screen, the API and the plugin:
// the displayed default must match the resolved config, the bounds must match
// the reader/writer, and two rows cannot share a key.
func TestAdminCatalogMatchesDefaultsAndBounds(t *testing.T) {
	cfg := DefaultConfig()
	seen := make(map[string]bool, len(adminCatalog))
	for _, entry := range adminCatalog {
		if seen[entry.Key] {
			t.Errorf("chave duplicada no catálogo: %s", entry.Key)
		}
		seen[entry.Key] = true
		if entry.Label == "" || entry.Material == "" {
			t.Errorf("%s: label/material vazios", entry.Key)
		}
		if entry.Min > entry.Max {
			t.Errorf("%s: faixa invertida [%d, %d]", entry.Key, entry.Min, entry.Max)
		}
		value, err := strconv.ParseInt(entry.Def, 10, 64)
		if err != nil || value < entry.Min || value > entry.Max {
			t.Errorf("%s: default %q fora da faixa [%d, %d]",
				entry.Key, entry.Def, entry.Min, entry.Max)
		}
		if got := adminValue(cfg, entry.Key); got != entry.Def {
			t.Errorf("%s: config default = %q, catálogo = %q", entry.Key, got, entry.Def)
		}
	}
	for _, key := range []string{
		"price.nether", "price.end", "duration-seconds.nether", "duration-seconds.end",
	} {
		if _, ok := adminCatalogByKey[key]; !ok {
			t.Errorf("catálogo não tem a chave %s", key)
		}
	}
}

func TestParseAdminSetting(t *testing.T) {
	price := adminCatalogByKey["price.nether"]
	cases := []struct {
		raw  string
		want string
		ok   bool
	}{
		{"0", "0", true},
		{" 9999 ", "9999", true},
		{"09999", "9999", true},
		{"1000000000", "1000000000", true},
		{"", "", false},
		{"abc", "", false},
		{"-1", "", false},
		{"1.5", "", false},
		{"1000000001", "", false},
	}
	for _, c := range cases {
		got, ok := parseAdminSetting(price, c.raw)
		if ok != c.ok || got != c.want {
			t.Errorf("parseAdminSetting(price, %q) = (%q, %v), quer (%q, %v)",
				c.raw, got, ok, c.want, c.ok)
		}
	}

	duration := adminCatalogByKey["duration-seconds.nether"]
	for _, c := range []struct {
		raw string
		ok  bool
	}{
		{"0", false},
		{"1", true},
		{"1800", true},
		{"86400", true},
		{"86401", false},
	} {
		if _, ok := parseAdminSetting(duration, c.raw); ok != c.ok {
			t.Errorf("parseAdminSetting(duration, %q) ok = %v, quer %v", c.raw, ok, c.ok)
		}
	}
}

func TestAdminModuleResolveKeyUnderstandsRowsAndPager(t *testing.T) {
	module := &Module{}
	req := menu.Request{}
	for _, key := range []string{
		"dimensions.set.price.nether",
		"dimensions.set.price.end",
		"dimensions.set.duration-seconds.nether",
		"dimensions.set.duration-seconds.end",
	} {
		action, ok := module.ResolveKey(nil, key, req)
		if !ok || action.Type != ActionEdit || action.Ref == "" {
			t.Errorf("ResolveKey(%s) = (%+v, %v)", key, action, ok)
		}
	}
	action, ok := module.ResolveKey(nil, Screen+".page.next", req)
	if !ok || action.Ref != "1" {
		t.Errorf("pager next = (%+v, %v)", action, ok)
	}
	action, ok = module.ResolveKey(nil, Screen+".page.prev", req)
	if !ok || action.Ref != "-1" {
		t.Errorf("pager prev = (%+v, %v)", action, ok)
	}
	if _, ok := module.ResolveKey(nil, "outra.coisa", req); ok {
		t.Error("uma chave qualquer foi reconhecida como linha do editor")
	}
	if got := adminScreenID(0); got != Screen {
		t.Errorf("adminScreenID(0) = %s, quer %s", got, Screen)
	}
	if got := adminScreenID(2); got != "admin_dimensions:2" {
		t.Errorf("adminScreenID(2) = %s", got)
	}
}

func TestApplySettingAndAdminReaderStayInSync(t *testing.T) {
	cfg := DefaultConfig()
	for _, key := range []string{
		"price.nether", "price.end", "duration-seconds.nether", "duration-seconds.end",
	} {
		entry := adminCatalogByKey[key]
		applySetting(&cfg, key, entry.Def)
		if got := adminValue(cfg, key); got != entry.Def {
			t.Errorf("%s: applySetting(%q) leu %q", key, entry.Def, got)
		}
	}
}
