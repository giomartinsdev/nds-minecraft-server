package ui

// HeartModel maps the jar's kind id to the sprite the resource pack ships.
//
// The list is explicit and NOT derived from the kind: the artist named some
// files after the mob and others after the lore (`iron` is `golem_de_ferro`,
// `anchor` is `retorno`), and a guessed name would draw the missing-texture
// cube. A heart that is not here keeps its vanilla material.
//
// It lives in the shared ui package because both the collection screen (hearts)
// and the market (shop) draw a heart, and the shop must not import the hearts
// domain just to name a texture.
var heartModels = map[string]string{
	"creeper":    "icons/coracao_creeper",
	"iron":       "icons/coracao_golem_de_ferro",
	"wither":     "icons/coracao_wither",
	"dragon":     "icons/coracao_ender_dragon",
	"guardian":   "icons/coracao_guardian",
	"warden":     "icons/coracao_warden",
	"fire":       "icons/coracao_fogo",
	"strider":    "icons/coracao_strider",
	"rabbit":     "icons/coracao_coelho",
	"spider":     "icons/coracao_aranha",
	"zombie":     "icons/coracao_zumbi",
	"skeleton":   "icons/coracao_esqueleto",
	"enderman":   "icons/coracao_enderman",
	"ghast":      "icons/coracao_ghast",
	"turtle":     "icons/coracao_tartaruga",
	"slime":      "icons/coracao_slime",
	"endermite":  "icons/coracao_endermite",
	"allay":      "icons/coracao_allay",
	"squid":      "icons/coracao_lula",
	"witch":      "icons/coracao_bruxa",
	"fox":        "icons/coracao_raposa",
	"traveler":   "icons/coracao_viajante",
	"anchor":     "icons/coracao_retorno",
	"gardener":   "icons/coracao_jardineiro",
	"librarian":  "icons/coracao_bibliotecario",
	"engineer":   "icons/coracao_engenheiro",
	"prospector": "icons/coracao_garimpeiro",
	"harpooner":  "icons/coracao_arpao",
}

// HeartModel is the sprite of one heart kind, or "" when the pack has none.
func HeartModel(kind string) string {
	return heartModels[kind]
}
