package ui

// abilityModels maps a third-ability id to the sprite the resource pack
// ships. The plugin sends the ability's game Material as the icon; this table
// paints the pack art over the node item without changing the material, which
// stays as the fallback for a client without the pack.
//
// The list is explicit, like heartModels: the file names are the artist's
// (`hab_ore_vision`), not the ability ids (`visao_minerio`), and a guessed name
// would draw the missing-texture cube. Only the fifteen third-ability nodes have art
// today; a node not listed here keeps its vanilla material.
var abilityModels = map[string]string{
	"viveiro_diamante":    "icons/hab_diamond_nursery",
	"visao_minerio":       "icons/hab_ore_vision",
	"estufa_diamante":     "icons/hab_diamond_greenhouse",
	"armadilha_mare":      "icons/hab_tide_trap",
	"faca_corte_nobre":    "icons/hab_knife",
	"comer_flores":        "icons/hab_eat_flower",
	"estabulo_diamante":   "icons/hab_diamond_stable",
	"altar_caca":          "icons/hab_hunt_altar",
	"torre_vigia":         "icons/hab_watch_tower",
	"mesa_blindagem":      "icons/hab_plating_table",
	"bancada_ferramentas": "icons/hab_tool_bench",
	"mesa_forja":          "icons/hab_forge_table",
	"forno_diamante":      "icons/hab_diamond_furnace",
	"caldeirao_mistura":   "icons/hab_mix_cauldron",
	"altar_extracao":      "icons/hab_extraction_altar",
}

// TraitModel is the sprite of one ability node, or "" when the pack has none.
func TraitModel(id string) string {
	return abilityModels[id]
}
