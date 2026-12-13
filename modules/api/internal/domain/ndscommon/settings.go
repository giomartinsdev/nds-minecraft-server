// Package ndscommon is the admin side of the mount plugin: the catalogue of
// gameplay numbers that live in `server_settings` and the screen that edits
// them.
//
// ## Why the catalogue is CODE, not a table
//
// Every row here is a number the PLUGIN interprets: `taming.horse.base` is a
// percent only because the Java side multiplies by 100, and
// `saddle.diamond.speed` is a multiplier only because the Java side applies it
// to the base attribute. A free-form key/value editor would let an admin create
// `taming.dragon.base` that nothing reads, or break the range with a number
// that turns taming into one click. The catalogue pins the name, the unit, the
// default and the bounds, so the screen and the plugin agree — and an unknown
// row in the database is ignored instead of silently winning.
//
// ## What the plugin receives
//
// `GET /v1/ndscommon/config` returns the whole catalogue already resolved
// (default included) under the `ndscommon.` prefix. The plugin applies the map
// as overrides over its local defaults, which is why a fresh database and a
// tuned one are the same code path.
package ndscommon

// Prefix is the namespace of the rows in `server_settings`. The API writes and
// the plugin reads with the same prefix; nothing else uses it.
const Prefix = "ndscommon."

// Setting is one editable number. The fields are the contract with the Java
// plugin: same key, same bounds, same default.
type Setting struct {
	// Key is the name WITHOUT the prefix (`taming.horse.base`).
	Key string
	// Label is what the admin reads. The key itself is an implementation
	// detail and would make every row look like a config file dumped in a chest.
	Label string
	// Material is the icon. A missing/invalid material degrades to a barrier in
	// the plugin, never takes the screen down.
	Material string
	// Unit is appended to the value (`%`, `x`, `ms`, `s`). Empty means plain.
	Unit string
	// Def is the value a database without the row uses. It MUST equal the
	// plugin's `Settings` default; a drift here means "reset" shows a number
	// the server does not use.
	Def string
	// Min and Max are inclusive. The panel refuses outside, and the plugin
	// clamps a hand-edited row to the same range.
	Min float64
	Max float64
	// Integer rounds the answer (ability levels, amplifiers).
	Integer bool
}

// catalog is built once at boot. The order is the order of the screen, grouped
// the way an admin thinks: taming first, then the saddles, then the per-mount
// tuning.
var catalog = buildCatalog()

var catalogByKey = func() map[string]Setting {
	byKey := make(map[string]Setting, len(catalog))
	for _, entry := range catalog {
		byKey[entry.Key] = entry
	}
	return byKey
}()

func buildCatalog() []Setting {
	out := []Setting{
		{
			Key:      "taming.cooldown-ms",
			Label:    "Cooldown da doma",
			Material: "CLOCK",
			Unit:     "ms",
			Def:      "900",
			Min:      0,
			Max:      60000,
			Integer:  true,
		},
	}

	// The seven mounts: the vanilla item and the golden one. The order is the
	// table the owner wrote, so the screen reads like the design document.
	mounts := []struct {
		id       string
		name     string
		material string
	}{
		{"horse", "Cavalo", "SADDLE"},
		{"chicken", "Galinha", "FEATHER"},
		{"cow", "Vaca", "MILK_BUCKET"},
		{"wolf", "Lobo", "BONE"},
		{"bee", "Abelha", "HONEYCOMB"},
		{"turtle", "Tartaruga", "TURTLE_HELMET"},
		{"phantom", "Phantom", "PHANTOM_MEMBRANE"},
	}
	for _, mount := range mounts {
		out = append(out,
			Setting{
				Key:      "taming." + mount.id + ".base",
				Label:    "Doma " + mount.name + " - item comum",
				Material: mount.material,
				Unit:     "%",
				Def:      chanceBase[mount.id],
				Min:      0,
				Max:      100,
			},
			Setting{
				Key:      "taming." + mount.id + ".golden",
				Label:    "Doma " + mount.name + " - item dourado",
				Material: "GOLD_INGOT",
				Unit:     "%",
				Def:      chanceGolden[mount.id],
				Min:      0,
				Max:      100,
			},
		)
	}

	// The saddles. `normal` is the NERFED vanilla: 75% of the base attributes.
	// The gold is the 100% reference and the diamond is +125% over the gold
	// (2.25x), exactly like the Java defaults.
	saddles := []struct {
		id       string
		name     string
		material string
		speed    string
		jump     string
		ability  string
	}{
		{"normal", "Sela normal (vanilla)", "SADDLE", "0.75", "0.75", "0"},
		{"gold", "Sela de Ouro", "GOLD_INGOT", "1.00", "1.00", "1"},
		{"diamond", "Sela de Diamante", "DIAMOND", "2.25", "2.25", "2"},
	}
	for _, saddle := range saddles {
		out = append(out,
			Setting{
				Key:      "saddle." + saddle.id + ".speed",
				Label:    saddle.name + " - velocidade",
				Material: saddle.material,
				Unit:     "x",
				Def:      saddle.speed,
				Min:      0,
				Max:      10,
			},
			Setting{
				Key:      "saddle." + saddle.id + ".jump",
				Label:    saddle.name + " - pulo",
				Material: saddle.material,
				Unit:     "x",
				Def:      saddle.jump,
				Min:      0,
				Max:      10,
			},
			Setting{
				Key:      "saddle." + saddle.id + ".ability-level",
				Label:    saddle.name + " - nivel da habilidade",
				Material: "EXPERIENCE_BOTTLE",
				Unit:     "",
				Def:      saddle.ability,
				Min:      0,
				Max:      3,
				Integer:  true,
			},
		)
	}

	out = append(out,
		Setting{"movement.chicken-ground", "Galinha - velocidade no chao", "FEATHER", "", "0.28", 0, 10, false},
		Setting{"movement.chicken-glide", "Galinha - planeio", "FEATHER", "", "0.26", 0, 10, false},
		Setting{"movement.cow-ground", "Vaca - velocidade no chao", "MILK_BUCKET", "", "0.26", 0, 10, false},
		Setting{"movement.wolf-ground", "Lobo - velocidade no chao", "BONE", "", "0.34", 0, 10, false},
		Setting{"movement.bee-flight", "Abelha - velocidade de voo", "HONEYCOMB", "", "0.30", 0, 10, false},
		Setting{"movement.turtle-water", "Tartaruga - velocidade na agua", "TURTLE_HELMET", "", "0.38", 0, 10, false},
		Setting{"movement.turtle-land", "Tartaruga - velocidade em terra", "TURTLE_HELMET", "", "0.12", 0, 10, false},
		Setting{"movement.phantom-flight", "Phantom - velocidade de voo", "PHANTOM_MEMBRANE", "", "0.42", 0, 10, false},

		Setting{"stamina.bee-max", "Abelha - folego maximo", "HONEYCOMB", "", "120", 1, 10000, false},
		Setting{"stamina.phantom-max", "Phantom - folego maximo", "PHANTOM_MEMBRANE", "", "160", 1, 10000, false},
		Setting{"stamina.gold-multiplier", "Sela de Ouro - multiplicador de folego", "GOLD_INGOT", "x", "1.4", 0.1, 10, false},
		Setting{"stamina.diamond-multiplier", "Sela de Diamante - multiplicador de folego", "DIAMOND", "x", "2.0", 0.1, 10, false},
		Setting{"stamina.drain-idle", "Folego - gasto parado", "CLOCK", "/s", "0.10", 0, 100, false},
		Setting{"stamina.drain-moving", "Folego - gasto em movimento", "CLOCK", "/s", "0.35", 0, 100, false},
		Setting{"stamina.drain-ascend", "Folego - gasto subindo", "CLOCK", "/s", "0.45", 0, 100, false},
		Setting{"stamina.regen-ground", "Folego - recuperacao no chao", "CLOCK", "/s", "2.0", 0, 100, false},
		Setting{"stamina.regen-threshold", "Folego - limiar para destravar", "CLOCK", "", "0.40", 0, 1, false},

		Setting{"passives.horse.atropelo-damage-gold", "Cavalo - dano do atropelo (ouro)", "SADDLE", "", "2.0", 0, 100, false},
		Setting{"passives.horse.atropelo-damage-diamond", "Cavalo - dano do atropelo (diamante)", "DIAMOND", "", "4.0", 0, 100, false},
		Setting{"passives.horse.atropelo-radius-gold", "Cavalo - raio do atropelo (ouro)", "SADDLE", "", "1.4", 0, 64, false},
		Setting{"passives.horse.atropelo-radius-diamond", "Cavalo - raio do atropelo (diamante)", "DIAMOND", "", "2.0", 0, 64, false},
		Setting{"passives.cow.hunger-chance-gold", "Vaca - chance da aura (ouro)", "MILK_BUCKET", "", "0.25", 0, 1, false},
		Setting{"passives.cow.hunger-chance-diamond", "Vaca - chance da aura (diamante)", "MILK_BUCKET", "", "0.50", 0, 1, false},
		Setting{"passives.wolf.strength-amplifier-gold", "Lobo - forca (ouro)", "BONE", "", "0", 0, 10, true},
		Setting{"passives.wolf.strength-amplifier-diamond", "Lobo - forca (diamante)", "BONE", "", "1", 0, 10, true},
		Setting{"passives.wolf.glow-radius-gold", "Lobo - raio do brilho (ouro)", "BONE", "", "18", 0, 64, false},
		Setting{"passives.wolf.glow-radius-diamond", "Lobo - raio do brilho (diamante)", "BONE", "", "28", 0, 64, false},
		Setting{"passives.phantom.sun-damage", "Phantom - dano do sol", "PHANTOM_MEMBRANE", "", "2.0", 0, 100, false},
	)
	return out
}

// The chance table, kept beside the mounts above so a change to one is a
// change to the other in the same hunk.
var (
	chanceBase = map[string]string{
		"horse":   "2.0",
		"chicken": "1.0",
		"cow":     "1.5",
		"wolf":    "1.5",
		"bee":     "1.0",
		"turtle":  "1.5",
		"phantom": "0.8",
	}
	chanceGolden = map[string]string{
		"horse":   "7.0",
		"chicken": "6.0",
		"cow":     "6.5",
		"wolf":    "6.5",
		"bee":     "6.0",
		"turtle":  "6.5",
		"phantom": "5.8",
	}
)
