// Package domainconfig owns the central catalogue of server-wide domain
// settings: economy, currency, heart rules, profession rules and lightweight
// server switches. The values live in `ops.server_settings`; the admin edits them
// from `admin_domain` and the game plugins read the resolved result from
// `GET /v1/nds-domain/config`.
//
// A free-form key/value editor would let an admin create keys nothing reads or
// enter numbers outside the range the game code accepts. The catalogue pins the
// full key (including its domain namespace), the type, the default and the
// bounds, so the panel, the API readers and the Java plugins agree.
package domainconfig

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Setting keys. The namespaces are shared with the code that consumes them:
// `shop.tax_percent` is the same row the shop reads on every sale, and the
// `hearts.*` / `professions.*` / plugin rows are delivered to the plugins as
// overrides.
const (
	KeyTaxPercent    = "shop.tax_percent"
	KeyWelcomeAmount = "ndscoin.welcome_amount"

	KeyShopEnabled = "shop.enabled"

	KeyIronGolemSpawnChance = "balance.iron_golem_spawn_chance"
	KeyIronGolemLimit       = "balance.iron_golem_limit"
	KeyIronGolemRadius      = "balance.iron_golem_radius"
	KeyAntiKickMinutes      = "anti_kick.minutes"
	KeyCraudeEnabled        = "craude.enabled"
	KeyCraudeCost           = "craude.cost"
	KeyCraudeCooldown       = "craude.cooldown_seconds"

	KeyHeartsMaxHearts         = "hearts.max_hearts"
	KeyHeartsNaturalLoss       = "hearts.natural_loss"
	KeyHeartsNaturalBase       = "hearts.natural_base_chance"
	KeyHeartsNaturalMax        = "hearts.natural_max_chance"
	KeyHeartsNaturalMin        = "hearts.natural_min_hearts"
	KeyHeartsGuardRadius       = "hearts.guard_radius"
	KeyHeartsGuardWindow       = "hearts.guard_window_seconds"
	KeyHeartsGraceSeconds      = "hearts.grace_seconds"
	KeyHeartsInactivityEnabled = "hearts.inactivity_enabled"
	KeyHeartsInactivityDays    = "hearts.inactivity_days"
	KeyHeartsPriceEnabled      = "hearts.price_enabled"
	KeyHeartsPriceStep         = "hearts.price_step"
	KeyHeartsPriceCap          = "hearts.price_cap"
	KeyHeartsPriceReset        = "hearts.price_reset_on_acquire"
	KeyHeartsBoardEnabled      = "hearts.board_enabled"
	KeyHeartsBoardInterval     = "hearts.board_interval_minutes"
	KeyHeartsSealEnabled       = "hearts.seal_enabled"
	KeyHeartsSealDays          = "hearts.seal_days"
	KeyHeartsShinyEnabled      = "hearts.shiny_enabled"
	KeyHeartsShinyChance       = "hearts.shiny_chance"

	KeyProfessionsXpCap        = "professions.xp_cap"
	KeyProfessionsProgress     = "professions.progress_enabled"
	KeyProfessionsProgressStep = "professions.progress_step"
	KeyProfessionsSaveSeconds  = "professions.save_seconds"
)

// Kind is how the value is parsed, validated and displayed.
type Kind string

const (
	KindInteger Kind = "integer"
	KindDecimal Kind = "decimal"
	KindBoolean Kind = "boolean"
)

// Setting is one editable domain row.
type Setting struct {
	Key      string
	Label    string
	Group    string
	Material string
	Unit     string
	Def      string
	Kind     Kind
	Min      float64
	Max      float64
}

var catalog = buildCatalog()

var catalogByKey = func() map[string]Setting {
	byKey := make(map[string]Setting, len(catalog))
	for _, entry := range catalog {
		byKey[entry.Key] = entry
	}
	return byKey
}()

func buildCatalog() []Setting {
	return []Setting{
		{
			Key: KeyTaxPercent, Label: "Taxa de imposto", Group: "Economia",
			Material: "FIRE_CHARGE", Unit: "%", Def: "5",
			Kind: KindInteger, Min: 0, Max: 100,
		},
		{
			Key: KeyWelcomeAmount, Label: "Bônus de boas-vindas", Group: "Moeda",
			Material: "GOLD_INGOT", Unit: " NDSCoins", Def: "100",
			Kind: KindInteger, Min: 0, Max: 1_000_000,
		},

		{
			Key: KeyHeartsMaxHearts, Label: "Limite de corações ativos", Group: "Corações",
			Material: "HEART_OF_THE_SEA", Unit: "", Def: "3",
			Kind: KindInteger, Min: 0, Max: 64,
		},
		{
			Key: KeyHeartsNaturalLoss, Label: "Perda por morte natural", Group: "Corações",
			Material: "TOTEM_OF_UNDYING", Def: "true", Kind: KindBoolean,
		},
		{
			Key: KeyHeartsNaturalBase, Label: "Chance base de perda natural", Group: "Corações",
			Material: "TOTEM_OF_UNDYING", Def: "0.1",
			Kind: KindDecimal, Min: 0, Max: 1,
		},
		{
			Key: KeyHeartsNaturalMax, Label: "Chance máxima de perda natural", Group: "Corações",
			Material: "TOTEM_OF_UNDYING", Def: "0.6",
			Kind: KindDecimal, Min: 0, Max: 1,
		},
		{
			Key: KeyHeartsNaturalMin, Label: "Corações mínimos protegidos", Group: "Corações",
			Material: "TOTEM_OF_UNDYING", Unit: "", Def: "1",
			Kind: KindInteger, Min: 0, Max: 64,
		},
		{
			Key: KeyHeartsGuardRadius, Label: "Raio da guarda de morte", Group: "Corações",
			Material: "SHIELD", Unit: " blocos", Def: "10",
			Kind: KindInteger, Min: 0, Max: 64,
		},
		{
			Key: KeyHeartsGuardWindow, Label: "Janela da guarda de morte", Group: "Corações",
			Material: "SHIELD", Unit: "s", Def: "15",
			Kind: KindInteger, Min: 0, Max: 300,
		},
		{
			Key: KeyHeartsGraceSeconds, Label: "Proteção após renascer", Group: "Corações",
			Material: "SHIELD", Unit: "s", Def: "10",
			Kind: KindInteger, Min: 0, Max: 300,
		},
		{
			Key: KeyHeartsInactivityEnabled, Label: "Liberar por inatividade", Group: "Corações",
			Material: "CLOCK", Def: "true", Kind: KindBoolean,
		},
		{
			Key: KeyHeartsInactivityDays, Label: "Dias de inatividade", Group: "Corações",
			Material: "CLOCK", Unit: " dias", Def: "3",
			Kind: KindInteger, Min: 0, Max: 365,
		},
		{
			Key: KeyHeartsPriceEnabled, Label: "Preço por retorno ao lago", Group: "Corações",
			Material: "EMERALD", Def: "true", Kind: KindBoolean,
		},
		{
			Key: KeyHeartsPriceStep, Label: "Aumento do preço por retorno", Group: "Corações",
			Material: "EMERALD", Unit: "x", Def: "0.2",
			Kind: KindDecimal, Min: 0, Max: 10,
		},
		{
			Key: KeyHeartsPriceCap, Label: "Teto do preço por retorno", Group: "Corações",
			Material: "EMERALD", Unit: "x", Def: "3",
			Kind: KindDecimal, Min: 1, Max: 100,
		},
		{
			Key: KeyHeartsPriceReset, Label: "Zerar preço ao reobter", Group: "Corações",
			Material: "EMERALD", Def: "true", Kind: KindBoolean,
		},
		{
			Key: KeyHeartsBoardEnabled, Label: "Mural de quem vai perder", Group: "Corações",
			Material: "OAK_SIGN", Def: "true", Kind: KindBoolean,
		},
		{
			Key: KeyHeartsBoardInterval, Label: "Intervalo do mural", Group: "Corações",
			Material: "OAK_SIGN", Unit: " min", Def: "60",
			Kind: KindInteger, Min: 0, Max: 1440,
		},
		{
			Key: KeyHeartsSealEnabled, Label: "Selar excesso de corações", Group: "Corações",
			Material: "BARREL", Def: "true", Kind: KindBoolean,
		},
		{
			Key: KeyHeartsSealDays, Label: "Prazo do selo", Group: "Corações",
			Material: "BARREL", Unit: " dias", Def: "3",
			Kind: KindInteger, Min: 1, Max: 365,
		},
		{
			Key: KeyHeartsShinyEnabled, Label: "Corações brilhantes", Group: "Corações",
			Material: "NETHER_STAR", Def: "true", Kind: KindBoolean,
		},
		{
			Key: KeyHeartsShinyChance, Label: "Chance de coração brilhante", Group: "Corações",
			Material: "NETHER_STAR", Unit: "", Def: "0.0625",
			Kind: KindDecimal, Min: 0, Max: 1,
		},

		{
			Key: KeyProfessionsXpCap, Label: "Limite de nível das profissões", Group: "Profissões",
			Material: "IRON_PICKAXE", Unit: "", Def: "0",
			Kind: KindInteger, Min: 0, Max: 30,
		},
		{
			Key: KeyProfessionsProgress, Label: "Barra de progresso das profissões", Group: "Profissões",
			Material: "EXPERIENCE_BOTTLE", Def: "true", Kind: KindBoolean,
		},
		{
			Key: KeyProfessionsProgressStep, Label: "Intervalo da barra de progresso", Group: "Profissões",
			Material: "EXPERIENCE_BOTTLE", Unit: "%", Def: "10",
			Kind: KindInteger, Min: 1, Max: 100,
		},
		{
			Key: KeyProfessionsSaveSeconds, Label: "Intervalo de salvamento das profissões", Group: "Profissões",
			Material: "CLOCK", Unit: "s", Def: "300",
			Kind: KindInteger, Min: 30, Max: 3600,
		},

		{
			Key: KeyShopEnabled, Label: "Loja aberta", Group: "Servidor",
			Material: "CHEST", Def: "false", Kind: KindBoolean,
		},
		{
			Key: KeyIronGolemSpawnChance, Label: "Chance de golem de vila", Group: "Servidor",
			Material: "IRON_BLOCK", Def: "1", Kind: KindDecimal, Min: 0, Max: 1,
		},
		{
			Key: KeyIronGolemLimit, Label: "Limite de golems de vila", Group: "Servidor",
			Material: "IRON_BLOCK", Unit: "", Def: "0",
			Kind: KindInteger, Min: 0, Max: 1000,
		},
		{
			Key: KeyIronGolemRadius, Label: "Raio do limite de golems", Group: "Servidor",
			Material: "IRON_BLOCK", Unit: " blocos", Def: "16",
			Kind: KindInteger, Min: 1, Max: 128,
		},
		{
			Key: KeyAntiKickMinutes, Label: "Intervalo anti-kick", Group: "Servidor",
			Material: "FEATHER", Unit: " min", Def: "5",
			Kind: KindInteger, Min: 0, Max: 1440,
		},
		{
			Key: KeyCraudeEnabled, Label: "Craude ativo", Group: "Servidor",
			Material: "BOOK", Def: "false", Kind: KindBoolean,
		},
		{
			Key: KeyCraudeCost, Label: "Custo do Craude", Group: "Servidor",
			Material: "GOLD_NUGGET", Unit: " NDSCoins", Def: "2",
			Kind: KindInteger, Min: 0, Max: 1_000_000,
		},
		{
			Key: KeyCraudeCooldown, Label: "Espera do Craude", Group: "Servidor",
			Material: "CLOCK", Unit: "s", Def: "12",
			Kind: KindInteger, Min: 0, Max: 3600,
		},
	}
}

// Catalog returns a copy of the ordered catalogue.
func Catalog() []Setting {
	out := make([]Setting, len(catalog))
	copy(out, catalog)
	return out
}

// canonical validates and canonicalizes raw according to entry.
func canonical(entry Setting, raw string) (string, bool) {
	text := strings.TrimSpace(raw)
	if text == "" {
		return "", false
	}
	switch entry.Kind {
	case KindBoolean:
		switch strings.ToLower(text) {
		case "true", "1", "sim", "on", "ligado":
			return "true", true
		case "false", "0", "nao", "não", "off", "desligado":
			return "false", true
		default:
			return "", false
		}
	case KindInteger:
		value, err := strconv.ParseInt(strings.ReplaceAll(text, ",", "."), 10, 64)
		if err != nil {
			return "", false
		}
		if float64(value) < entry.Min || float64(value) > entry.Max {
			return "", false
		}
		return strconv.FormatInt(value, 10), true
	case KindDecimal:
		value, err := strconv.ParseFloat(strings.ReplaceAll(text, ",", "."), 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			return "", false
		}
		if value < entry.Min || value > entry.Max {
			return "", false
		}
		if value == float64(int64(value)) {
			return strconv.FormatInt(int64(value), 10), true
		}
		return strconv.FormatFloat(value, 'f', -1, 64), true
	default:
		return "", false
	}
}

// resolve applies the same fallback rule on read: a missing or hand-edited
// invalid row becomes the default instead of taking a screen or plugin down.
func resolve(entry Setting, stored string) string {
	if value, ok := canonical(entry, stored); ok {
		return value
	}
	return entry.Def
}

// display is what the admin reads in the lore.
func display(entry Setting, value string) string {
	if entry.Kind == KindBoolean {
		if value == "true" {
			return "Ligado"
		}
		return "Desligado"
	}
	return value + entry.Unit
}

// boundsText is the range sentence used by the prompt and validation refusal.
func boundsText(entry Setting) string {
	if entry.Kind == KindBoolean {
		return "sim ou não"
	}
	return fmt.Sprintf("%s a %s", number(entry, entry.Min), number(entry, entry.Max))
}

func number(entry Setting, value float64) string {
	if entry.Kind == KindInteger {
		return strconv.FormatInt(int64(value), 10)
	}
	if value == float64(int64(value)) {
		return strconv.FormatInt(int64(value), 10)
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}
