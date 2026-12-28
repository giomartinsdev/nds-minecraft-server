package dimensions

import (
	"regexp"
	"strings"
	"testing"
)

// The production contract is 9999 NDSCoins for each pass, 30 minutes, with
// spawns left to the plugin's local config until an admin calls setspawn.
func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	for _, dim := range []string{DimNether, DimEnd} {
		if got := cfg.Prices[dim]; got != 9999 {
			t.Errorf("preço default de %s = %d, quer 9999", dim, got)
		}
		if got := cfg.Durations[dim]; got != 1800 {
			t.Errorf("duração default de %s = %d, quer 1800", dim, got)
		}
		if cfg.Spawns[dim].World != "" {
			t.Errorf("spawn default de %s deveria ser vazio, veio %q",
				dim, cfg.Spawns[dim].World)
		}
	}
	if cfg.Messages["no_access"] == "" || cfg.Messages["unavailable"] == "" ||
		cfg.GuiTitle == "" {
		t.Error("mensagem/título default vazio")
	}
	if got := cfg.Messages["enter_warning"]; !strings.Contains(got, "itens") ||
		!strings.Contains(got, "XP") || !strings.Contains(got, "baú de morte") {
		t.Errorf("enter_warning precisa avisar perda de itens/XP sem baú de morte: %q", got)
	}
	if got := cfg.Messages["gui_death_warning"]; !strings.Contains(got, "itens") {
		t.Errorf("gui_death_warning precisa avisar perda de itens: %q", got)
	}
	// DefaultConfig returns fresh maps: mutating one resolved config must not
	// leak into the next request.
	cfg.Prices[DimNether] = 1
	cfg.Messages["no_access"] = "x"
	fresh := DefaultConfig()
	if fresh.Prices[DimNether] != 9999 || fresh.Messages["no_access"] == "x" {
		t.Error("DefaultConfig compartilhou mapas mutáveis")
	}
}

func TestApplySetting(t *testing.T) {
	cfg := DefaultConfig()
	applySetting(&cfg, "price.nether", "1234")
	applySetting(&cfg, "price.end", "abc")
	applySetting(&cfg, "price.end", "-1")
	applySetting(&cfg, "duration-seconds.nether", "600")
	applySetting(&cfg, "duration-seconds.end", "0")
	applySetting(&cfg, "gui.title", "&8Teste")
	applySetting(&cfg, "messages.no_access", "&cSem acesso ao %dimension%")
	applySetting(&cfg, "messages.nao_existe", "ignora")
	applySetting(&cfg, "spawn.nether.world", "world_nether")
	applySetting(&cfg, "spawn.nether.x", "-10.5")
	applySetting(&cfg, "spawn.nether.y", "70,5")
	applySetting(&cfg, "spawn.nether.z", "20")
	applySetting(&cfg, "spawn.nether.yaw", "90")
	applySetting(&cfg, "spawn.nether.pitch", "5")
	applySetting(&cfg, "spawn.lunar.world", "moon")

	if cfg.Prices[DimNether] != 1234 {
		t.Errorf("price.nether = %d, quer 1234", cfg.Prices[DimNether])
	}
	if cfg.Prices[DimEnd] != 9999 {
		t.Errorf("price.end inválido deveria manter default, veio %d", cfg.Prices[DimEnd])
	}
	if cfg.Durations[DimNether] != 600 {
		t.Errorf("duration-seconds.nether = %d, quer 600", cfg.Durations[DimNether])
	}
	if cfg.Durations[DimEnd] != 1800 {
		t.Errorf("duration-seconds.end inválido deveria manter default, veio %d", cfg.Durations[DimEnd])
	}
	if cfg.GuiTitle != "&8Teste" {
		t.Errorf("gui.title = %q", cfg.GuiTitle)
	}
	if cfg.Messages["no_access"] != "&cSem acesso ao %dimension%" {
		t.Errorf("messages.no_access = %q", cfg.Messages["no_access"])
	}
	if _, ok := cfg.Messages["nao_existe"]; ok {
		t.Error("chave de mensagem desconhecida foi criada")
	}
	spawn := cfg.Spawns[DimNether]
	if spawn.World != "world_nether" || spawn.X != -10.5 || spawn.Y != 70.5 ||
		spawn.Z != 20 || spawn.Yaw != 90 || spawn.Pitch != 5 {
		t.Errorf("spawn nether = %+v", spawn)
	}
	if _, ok := cfg.Spawns["lunar"]; ok {
		t.Error("spawn de dimensão desconhecida foi criado")
	}
}

func TestApplySettingIgnoresUnknownAndKeepsKnownEmptyMessage(t *testing.T) {
	cfg := DefaultConfig()
	before := cfg.Messages["no_access"]
	applySetting(&cfg, "messages.no_access", "   ")
	if cfg.Messages["no_access"] != before {
		t.Errorf("mensagem vazia sobrescreveu default: %q", cfg.Messages["no_access"])
	}
	applySetting(&cfg, "outra.coisa", "1")
	applySetting(&cfg, "spawn.nether", "sem.ponto")
	applySetting(&cfg, "spawn.nether.x", "NaN")
}

func TestFormatFloatPreservesFraction(t *testing.T) {
	cases := map[float64]string{
		-2.5:   "-2.5",
		64:     "64",
		343.25: "343.25",
		0:      "0",
	}
	for in, want := range cases {
		if got := formatFloat(in); got != want {
			t.Errorf("formatFloat(%v) = %q, quer %q", in, got, want)
		}
	}
}

func TestNewSessionIDIsUUIDv4(t *testing.T) {
	pattern := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)
	first := newSessionID()
	second := newSessionID()
	if !pattern.MatchString(first) {
		t.Errorf("session id fora do formato UUID v4: %q", first)
	}
	if first == second {
		t.Error("dois session ids iguais")
	}
}
