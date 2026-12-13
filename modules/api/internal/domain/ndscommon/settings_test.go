package ndscommon

import (
	"math"
	"strconv"
	"testing"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
)

// The catalogue is the contract between the screen, the API and the Java
// plugin. These tests cover the two ways it can silently drift: a default
// outside its own bounds, and two rows with the same key (the second would
// never be reachable through `catalogByKey`).
func TestCatalogIsCoherent(t *testing.T) {
	seen := make(map[string]bool, len(catalog))
	for _, entry := range catalog {
		if seen[entry.Key] {
			t.Errorf("chave duplicada no catálogo: %s", entry.Key)
		}
		seen[entry.Key] = true

		value, err := strconv.ParseFloat(entry.Def, 64)
		if err != nil {
			t.Errorf("%s: default %q não é número", entry.Key, entry.Def)
			continue
		}
		if math.IsNaN(value) || value < entry.Min || value > entry.Max {
			t.Errorf("%s: default %q fora da faixa [%v, %v]",
				entry.Key, entry.Def, entry.Min, entry.Max)
		}
		if entry.Integer && value != math.Trunc(value) {
			t.Errorf("%s: default %q é inteiro mas tem casas", entry.Key, entry.Def)
		}
		if entry.Material == "" {
			t.Errorf("%s: sem material de ícone", entry.Key)
		}
	}
}

// The table the owner wrote. If someone edits a default in the code, this is
// the test that says the table in the docs and the screen no longer match.
func TestTamingTableMatchesTheDesign(t *testing.T) {
	base := map[string]string{
		"horse": "2.0", "chicken": "1.0", "cow": "1.5", "wolf": "1.5",
		"bee": "1.0", "turtle": "1.5", "phantom": "0.8",
	}
	golden := map[string]string{
		"horse": "7.0", "chicken": "6.0", "cow": "6.5", "wolf": "6.5",
		"bee": "6.0", "turtle": "6.5", "phantom": "5.8",
	}
	for id, def := range base {
		if got := catalogByKey["taming."+id+".base"].Def; got != def {
			t.Errorf("taming.%s.base = %s, quer %s", id, got, def)
		}
		if got := catalogByKey["taming."+id+".golden"].Def; got != golden[id] {
			t.Errorf("taming.%s.golden = %s, quer %s", id, got, golden[id])
		}
	}
}

// The saddle ladder: vanilla nerfed, gold the reference, diamond +125% over
// the gold (2.25x). A change here is a balance change, not a refactor.
func TestSaddleLadder(t *testing.T) {
	want := map[string][3]string{
		"normal":  {"0.75", "0.75", "0"},
		"gold":    {"1.00", "1.00", "1"},
		"diamond": {"2.25", "2.25", "2"},
	}
	for id, values := range want {
		if got := catalogByKey["saddle."+id+".speed"].Def; got != values[0] {
			t.Errorf("saddle.%s.speed = %s, quer %s", id, got, values[0])
		}
		if got := catalogByKey["saddle."+id+".jump"].Def; got != values[1] {
			t.Errorf("saddle.%s.jump = %s, quer %s", id, got, values[1])
		}
		if got := catalogByKey["saddle."+id+".ability-level"].Def; got != values[2] {
			t.Errorf("saddle.%s.ability-level = %s, quer %s", id, got, values[2])
		}
	}
}

func TestParseAcceptsOnlyNumbersInRange(t *testing.T) {
	percent := catalogByKey["taming.horse.base"]
	cases := []struct {
		raw  string
		want string
		ok   bool
	}{
		{"2", "2", true},
		{" 2,5 ", "2.5", true}, // vírgula decimal é o que o admin digita
		{"0", "0", true},
		{"100", "100", true},
		{"", "", false},
		{"abc", "", false},
		{"-1", "", false},
		{"100.1", "", false},
		{"NaN", "", false},
	}
	for _, c := range cases {
		got, ok := parse(percent, c.raw)
		if ok != c.ok || got != c.want {
			t.Errorf("parse(%q) = (%q, %v), quer (%q, %v)",
				c.raw, got, ok, c.want, c.ok)
		}
	}
}

func TestIntegerSettingRounds(t *testing.T) {
	level := catalogByKey["saddle.gold.ability-level"]
	got, ok := parse(level, "1.6")
	if !ok || got != "2" {
		t.Fatalf("parse(1.6) em nivel inteiro = (%q, %v), quer (\"2\", true)", got, ok)
	}
	if got, ok := parse(level, "9"); ok || got != "" {
		t.Fatalf("parse(9) acima do máximo = (%q, %v), quer (\"\", false)", got, ok)
	}
}

func TestResolveFallsBackToDefault(t *testing.T) {
	entry := catalogByKey["taming.horse.golden"]
	if got := resolve(entry, "fora da faixa"); got != entry.Def {
		t.Errorf("resolve(lixo) = %s, quer o default %s", got, entry.Def)
	}
	if got := resolve(entry, "3.50"); got != "3.5" {
		t.Errorf("resolve(3.50) = %s, quer 3.5", got)
	}
}

// The panel sends the row key as `ndscommon.set.<key>` and the pager as
// `admin_mounts.page.prev|next`. A rename that leaves one side behind would
// make the row a noop; this is the guard.
func TestResolveKeyUnderstandsRowsAndPager(t *testing.T) {
	module := &Module{}
	req := menu.Request{}
	for _, key := range []string{
		"ndscommon.set.taming.horse.base",
		"ndscommon.set.saddle.gold.speed",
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
}

// The screen must stay reachable through the admin gate: the row is useless if
// `ParseScreenID` drops the slug and `IsAdminScreen` refuses it.
func TestScreenIDs(t *testing.T) {
	if Screen != "admin_mounts" {
		t.Fatalf("Screen = %s", Screen)
	}
	if got := screenID(0); got != Screen {
		t.Errorf("screenID(0) = %s, quer %s", got, Screen)
	}
	if got := screenID(2); got != "admin_mounts:2" {
		t.Errorf("screenID(2) = %s", got)
	}
}
