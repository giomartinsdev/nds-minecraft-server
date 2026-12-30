package tests

import (
	"encoding/json"
	"fmt"
	"net/url"

	"github.com/cucumber/godog"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// The professions come from the PLUGIN, never from the database: XP, level and
// the catalog live in the NDSProfessions jar, which reads the world and owns the
// curve. The API draws what arrived in the request — the same route the profile
// statistics take.
//
// The proof here is that the API (a) draws the portrait it received, (b) never
// invents a catalog when the plugin sent none, and (c) turns a choice into the
// COMMAND the plugin executes — because the API cannot write XP, so a click that
// does not produce a command changed nothing.

// professionState is the viewer's own line, as NDSProfessions sends it.
type professionState struct {
	uuid           string
	name           string
	mainID         string
	mainLevel      int
	mainXP         int
	mainXPRequired int
	// cap is the server-wide level ceiling this portrait reports (0 = off).
	cap int
}

// professionEntry is one row of the catalog. The icon is a GAME material: only
// the plugin has `Material` at hand. The trail is the four nodes a level opens —
// it travels with the PROFESSION and not with the player, because everyone at
// level 30 of the minerador has the same one.
type professionEntry struct {
	id    string
	name  string
	desc  string
	icon  string
	trail []ui.Trait
	// rates is the profession's XP table — one line per activity, each with the
	// XP it pays. xp and label are the FIRST line, for an older API that only
	// knows the single-rate shape.
	rates []ui.XpRate
	xp    int
	label string
}

// catalogOf is the plugin's catalog after the owner's rewrite: fifteen
// professions, three nodes each (levels 10, 15 and 25) and a rate per activity. The
// numbers and names mirror the jar, so a scenario that reads a level's reward is
// reading the same table the plugin prints.
func catalogOf() []professionEntry {
	return []professionEntry{
		{"lenhador", "Lenhador", "Extracao de madeira e recursos de arvores.", "IRON_AXE", []ui.Trait{
			{ID: "corte_rapido", Level: 10, Name: "Corte Rápido", Description: "15% mais rápido quebrando madeira com machado.", Icon: "IRON_AXE"},
			{ID: "derrubada", Level: 15, Name: "Derrubada", Description: "50% de chance de derrubar a árvore inteira com machado e agachado.", Icon: "OAK_LOG"},
			{ID: "viveiro_diamante", Level: 25, Name: "Viveiro de Diamante", Description: "Planta e aduba mudas num raio de 8 automaticamente. Só Lenhador nível 25 crafta, usa e quebra.", Icon: "OAK_SAPLING"},
		}, []ui.XpRate{{Activity: "por tronco", XP: 2}}, 2, "por tronco"},
		{"minerador", "Minerador", "Mineracao e extracao de minerios.", "IRON_PICKAXE", []ui.Trait{
			{ID: "mineracao_rapida", Level: 10, Name: "Mineração Rápida", Description: "15% mais rápido minerando minérios com picareta.", Icon: "GOLDEN_PICKAXE"},
			{ID: "veio_mine", Level: 15, Name: "Veio Mine", Description: "50% de chance de abrir o veio inteiro com picareta e agachado.", Icon: "DIAMOND_ORE"},
			{ID: "visao_minerio", Level: 25, Name: "Visão de Minério", Description: "Qualquer capacete faz minérios até 3 blocos brilharem através das paredes só para você. Só Minerador nível 25 tem.", Icon: "DIAMOND_HELMET"},
		}, []ui.XpRate{{Activity: "por pedra ou deepslate", XP: 2}, {Activity: "por carvão ou cobre", XP: 3}, {Activity: "por ferro, ouro, redstone, lápis ou quartzo", XP: 4}, {Activity: "por diamante ou esmeralda", XP: 5}, {Activity: "por detrito ancestral", XP: 10}}, 2, "por pedra ou deepslate"},
		{"agricultor", "Agricultor", "Cultivo e colheita de plantacoes e alimentos.", "WHEAT", []ui.Trait{
			{ID: "colheita_farta", Level: 10, Name: "Colheita Farta", Description: "15% de chance de recurso extra ao colher plantação madura.", Icon: "WHEAT"},
			{ID: "replantio", Level: 15, Name: "Replantio", Description: "50% de chance de replantar a plantação ao quebrá-la.", Icon: "IRON_HOE"},
			{ID: "estufa_diamante", Level: 25, Name: "Estufa de Diamante", Description: "Plantações num raio de 8 crescem 2x mais rápido; menu liga/desliga. Só Agricultor nível 25 crafta, usa e quebra.", Icon: "COMPOSTER"},
		}, []ui.XpRate{{Activity: "por colheita", XP: 2}}, 2, "por colheita"},
		{"pescador", "Pescador", "Pesca de peixes e tesouros aquaticos.", "FISHING_ROD", []ui.Trait{
			{ID: "anzol_rapido", Level: 10, Name: "Anzol Rápido", Description: "25% mais rápido para fisgar.", Icon: "FISHING_ROD"},
			{ID: "aguas_raras", Level: 15, Name: "Águas Raras", Description: "5% de chance de um tesouro extra na pesca.", Icon: "NAUTILUS_SHELL"},
			{ID: "armadilha_mare", Level: 25, Name: "Armadilha de Maré", Description: "Na água, acumula até 3 capturas com o tempo; só Pescador nível 25 coleta, crafta e quebra.", Icon: "BARREL"},
		}, []ui.XpRate{{Activity: "por peixe", XP: 2}, {Activity: "por tesouro", XP: 3}, {Activity: "por lixo", XP: 1}}, 2, "por peixe"},
		{"acougueiro", "Açougueiro", "Abate de animais e obtencao de carnes.", "BEEF", []ui.Trait{
			{ID: "abate_limpo", Level: 10, Name: "Abate Limpo", Description: "15% de chance de recurso extra ao abater animais.", Icon: "PORKCHOP"},
			{ID: "dobro_de_carne", Level: 15, Name: "Dobro de Carne", Description: "25% de chance de dobrar os recursos do abate.", Icon: "COOKED_BEEF"},
			{ID: "faca_corte_nobre", Level: 25, Name: "Faca de Corte Nobre", Description: "Abate com a faca: drops cozidos direto no inventário, com chance de corte nobre extra. Só Açougueiro nível 25 crafta e usa.", Icon: "IRON_SWORD"},
		}, []ui.XpRate{{Activity: "por galinha ou porco", XP: 5}, {Activity: "por ovelha ou vaca", XP: 10}}, 5, "por galinha ou porco"},
		{"florista", "Florista", "Coleta de flores e recursos florais.", "POPPY", []ui.Trait{
			{ID: "buque", Level: 10, Name: "Buquê", Description: "15% de chance de flor extra ao coletar.", Icon: "DANDELION"},
			{ID: "ima_floral", Level: 15, Name: "Ímã Floral", Description: "50% mais alcance para coletar itens no chão.", Icon: "ALLIUM"},
			{ID: "comer_flores", Level: 25, Name: "Comer Flores", Description: "Come qualquer flor normal sem efeito: recupera 4 de fome e 4 de saturação. Só Florista nível 25 pode.", Icon: "POPPY"},
		}, []ui.XpRate{{Activity: "por flor", XP: 5}}, 5, "por flor"},
		{"pastor", "Pastor", "Criacao e recursos de animais vivos: la, leite e ovos.", "SHEARS", []ui.Trait{
			{ID: "la_extra", Level: 10, Name: "Lã Extra", Description: "15% de chance de lã extra ao tosquiar ovelhas.", Icon: "WHITE_WOOL"},
			{ID: "tosa_dupla", Level: 15, Name: "Tosa Dupla", Description: "25% de chance de dobrar a lã tosquiada.", Icon: "SHEEP_SPAWN_EGG"},
			{ID: "estabulo_diamante", Level: 25, Name: "Estábulo de Diamante", Description: "Solta lã/ovos, ordenha vacas e coleta mel usando trigo, sementes, baldes e garrafas; guarda em 27 slots. Só Pastor nível 25 crafta, usa e quebra.", Icon: "HAY_BLOCK"},
		}, []ui.XpRate{{Activity: "por lã tosquiada", XP: 2}}, 2, "por lã tosquiada"},
		{"cacador", "Caçador", "Combate e caca de criaturas hostis.", "IRON_SWORD", []ui.Trait{
			{ID: "golpe_selvagem", Level: 10, Name: "Golpe Selvagem", Description: "25% de dano contra criaturas hostis corpo a corpo.", Icon: "IRON_SWORD"},
			{ID: "trofeu", Level: 15, Name: "Troféu", Description: "25% de chance de recursos extras ao matar hostis corpo a corpo.", Icon: "BONE"},
			{ID: "altar_caca", Level: 25, Name: "Altar de Caça", Description: "Drops de hostis mortos num raio de 12 são sugados para o altar (27 slots), sem espalhar no chão. Só Caçador nível 25 crafta, usa e quebra.", Icon: "BONE_BLOCK"},
		}, []ui.XpRate{{Activity: "por monstro do Overworld", XP: 5}, {Activity: "por monstro do Nether", XP: 10}, {Activity: "por monstro do End", XP: 15}}, 5, "por monstro do Overworld"},
		{"flecheiro", "Flecheiro", "Combate com arcos e bestas.", "BOW", []ui.Trait{
			{ID: "tiro_certeiro", Level: 10, Name: "Tiro Certeiro", Description: "25% de dano contra hostis com arco ou besta.", Icon: "ARROW"},
			{ID: "cacada_distancia", Level: 15, Name: "Caçada à Distância", Description: "25% de chance de recursos extras ao matar hostis à distância.", Icon: "SPECTRAL_ARROW"},
			{ID: "torre_vigia", Level: 25, Name: "Torre de Vigia", Description: "Carrega até 64 flechas, liga/desliga e atira em hostis no raio de 12; opção de atirar em jogadores. Só Flecheiro nível 25 crafta, usa e quebra.", Icon: "TARGET"},
		}, []ui.XpRate{{Activity: "por monstro do Overworld", XP: 5}, {Activity: "por monstro do Nether", XP: 10}, {Activity: "por monstro do End", XP: 15}}, 5, "por monstro do Overworld"},
		{"armeiro", "Armeiro", "Fabricacao de armaduras e equipamentos de protecao.", "IRON_CHESTPLATE", []ui.Trait{
			{ID: "economia_couro", Level: 10, Name: "Economia de Couro", Description: "25% de chance de não consumir material ao fabricar armadura.", Icon: "LEATHER_CHESTPLATE"},
			{ID: "armadura_reforcada", Level: 15, Name: "Armadura Reforçada", Description: "Toda armadura craftada sai com +20% de durabilidade e defesa.", Icon: "DIAMOND_CHESTPLATE"},
			{ID: "mesa_blindagem", Level: 25, Name: "Mesa de Blindagem", Description: "Armadura + 1 diamante aplica Blindagem de Diamante uma vez por peça: +1 armadura e +10% durabilidade. Só Armeiro nível 25 crafta, usa e quebra.", Icon: "SMITHING_TABLE"},
		}, []ui.XpRate{{Activity: "por armadura de couro", XP: 10}, {Activity: "por armadura de ferro", XP: 20}, {Activity: "por armadura de ouro", XP: 50}, {Activity: "por armadura de diamante", XP: 100}, {Activity: "por armadura de netherite", XP: 200}}, 10, "por armadura de couro"},
		{"ferreiro", "Ferreiro", "Fabricacao de armas para combate.", "NETHERITE_SWORD", []ui.Trait{
			{ID: "economia_arma", Level: 10, Name: "Economia de Arma", Description: "25% de chance de não consumir material ao fabricar arma.", Icon: "DIAMOND_SWORD"},
			{ID: "arma_reforcada", Level: 15, Name: "Arma Reforçada", Description: "Toda arma craftada sai com +20% de durabilidade e dano.", Icon: "DIAMOND_SWORD"},
			{ID: "mesa_forja", Level: 25, Name: "Mesa de Forja", Description: "Arma + 1 diamante restaura a durabilidade e aplica Têmpera uma vez: +1 dano corpo a corpo. Só Ferreiro nível 25 crafta, usa e quebra.", Icon: "ANVIL"},
		}, []ui.XpRate{{Activity: "por arma de madeira", XP: 10}, {Activity: "por arma, escudo ou flecha", XP: 20}, {Activity: "por arma de ouro", XP: 50}, {Activity: "por arma de diamante", XP: 100}, {Activity: "por arma de netherite", XP: 200}, {Activity: "por abate com arma no Overworld", XP: 3}, {Activity: "por abate com arma no Nether", XP: 6}, {Activity: "por abate com arma no End", XP: 9}}, 10, "por arma de madeira"},
		{"ferramenteiro", "Ferramenteiro", "Fabricacao de ferramentas de mineracao, construcao e coleta.", "SMITHING_TABLE", []ui.Trait{
			{ID: "economia_ferramenta", Level: 10, Name: "Economia de Ferramenta", Description: "25% de chance de não consumir material ao fabricar ferramenta.", Icon: "IRON_PICKAXE"},
			{ID: "ferramenta_reforcada", Level: 15, Name: "Ferramenta Reforçada", Description: "Toda ferramenta craftada sai com +20% de durabilidade e eficiência.", Icon: "DIAMOND_PICKAXE"},
			{ID: "bancada_ferramentas", Level: 25, Name: "Bancada de Ferramentas", Description: "Ferramenta + 1 diamante aplica Ponta de Diamante uma vez: +10% velocidade de quebra e +25% durabilidade. Só Ferramenteiro nível 25 crafta, usa e quebra.", Icon: "GRINDSTONE"},
		}, []ui.XpRate{{Activity: "por ferramenta de madeira", XP: 10}, {Activity: "por ferramenta de ferro", XP: 20}, {Activity: "por ferramenta de ouro", XP: 50}, {Activity: "por ferramenta de diamante", XP: 100}, {Activity: "por ferramenta de netherite", XP: 200}}, 10, "por ferramenta de madeira"},
		{"cozinheiro", "Cozinheiro", "Preparacao de alimentos e refeicoes.", "COOKED_BEEF", []ui.Trait{
			{ID: "porcao_extra", Level: 10, Name: "Porção Extra", Description: "25% de chance de produzir uma unidade extra de comida.", Icon: "BREAD"},
			{ID: "tempero", Level: 15, Name: "Tempero", Description: "25% de chance de produzir comida com mais fome e saturação.", Icon: "CAKE"},
			{ID: "forno_diamante", Level: 25, Name: "Forno de Diamante", Description: "Funde e cozinha 4x mais rápido (200 → 50 ticks). Só Cozinheiro nível 25 crafta, usa e quebra.", Icon: "FURNACE"},
		}, []ui.XpRate{{Activity: "por comida feita no craft", XP: 2}, {Activity: "por comida assada", XP: 5}}, 2, "por comida feita no craft"},
		{"alquimista", "Alquimista", "Preparacao de pocoes e misturas alquimicas.", "BREWING_STAND", []ui.Trait{
			{ID: "ingrediente_economico", Level: 10, Name: "Ingrediente Econômico", Description: "25% de chance de não consumir o ingrediente ao preparar poções.", Icon: "NETHER_WART"},
			{ID: "pocao_potente", Level: 15, Name: "Poção Potente", Description: "40% de chance de +1 nível na poção, até o teto vanilla.", Icon: "GLOWSTONE_DUST"},
			{ID: "caldeirao_mistura", Level: 25, Name: "Caldeirão de Mistura", Description: "Combina duas poções em uma só com os dois efeitos, duração normal e sem debuff. Só Alquimista nível 25 crafta, usa e quebra.", Icon: "CAULDRON"},
		}, []ui.XpRate{{Activity: "por fungo do Nether", XP: 50}, {Activity: "por cana-de-açúcar", XP: 5}}, 50, "por fungo do Nether"},
		{"encantador", "Encantador", "Encantamento de equipamentos e livros.", "ENCHANTING_TABLE", []ui.Trait{
			{ID: "encantamento_economico", Level: 10, Name: "Encantamento Econômico", Description: "25% de chance de gastar menos lápis-lazúli e XP ao encantar.", Icon: "LAPIS_LAZULI"},
			{ID: "encantamento_superior", Level: 15, Name: "Encantamento Superior", Description: "25% de chance de obter encantamentos com +1 nível.", Icon: "ENCHANTED_BOOK"},
			{ID: "altar_extracao", Level: 25, Name: "Altar de Extração", Description: "Transfere 1 encantamento (1 nível abaixo) para um livro vazio por 10 níveis de XP; nível I não sai. Só Encantador nível 25 crafta, usa e quebra.", Icon: "ENCHANTING_TABLE"},
		}, []ui.XpRate{{Activity: "por encantamento na mesa", XP: 10}, {Activity: "por fusão na bigorna", XP: 20}}, 10, "por encantamento na mesa"},
	}
}

// minerador12 is a player mid-game: the numbers are chosen so the progress bar
// has a visible fill (1500/4472 ≈ 33%) — a bar of zeros would pass with any
// implementation, including one that draws nothing. Level 12 is the level that
// separates the FIRST node (10, open) from the second (15, the next).
func minerador12(name string) professionState {
	return professionState{
		uuid: uuidOf(name), name: name,
		mainID: "minerador", mainLevel: 12, mainXP: 1500, mainXPRequired: 4472,
	}
}

func mineradorAt(name string, level int) professionState {
	return professionState{
		uuid: uuidOf(name), name: name,
		mainID: "minerador", mainLevel: level, mainXP: 100, mainXPRequired: 227000,
	}
}

// payload is the whole professions object the plugin sends in ONE query key.
func (p professionState) payload(catalog []professionEntry, ranking []professionState) ui.Professions {
	out := ui.Professions{
		Cap: p.cap,
		Self: ui.ProfessionState{
			UUID: p.uuid, Name: p.name,
			MainID: p.mainID, MainLevel: p.mainLevel,
			MainXP: p.mainXP, MainXPRequired: p.mainXPRequired,
		},
	}
	for _, entry := range catalog {
		out.Catalog = append(out.Catalog, ui.Profession{
			ID: entry.id, Name: entry.name, Description: entry.desc,
			Icon: entry.icon, Trail: entry.trail, Rates: entry.rates,
			XP: entry.xp, XPActivity: entry.label,
		})
	}
	for _, row := range ranking {
		out.Ranking = append(out.Ranking, ui.ProfessionState{
			UUID: row.uuid, Name: row.name,
			MainID: row.mainID, MainLevel: row.mainLevel,
			MainXP: row.mainXP, MainXPRequired: row.mainXPRequired,
		})
	}
	return out
}

// rankingOf is three players with professions of different levels, so the order
// has something to prove (12 > 6 > 5) — and two of them share a level, so the XP
// tie-break is what puts TaldoJovis ahead of UkesleyJ.
func rankingOf() []professionState {
	return []professionState{
		{uuid: uuidOf("Alex"), name: "Alex", mainID: "minerador", mainLevel: 12,
			mainXP: 1500, mainXPRequired: 4472},
		{uuid: "55555555-5555-5555-5555-555555555555", name: "TaldoJovis",
			mainID: "agricultor", mainLevel: 6, mainXP: 999, mainXPRequired: 1470},
		{uuid: "66666666-6666-6666-6666-666666666666", name: "UkesleyJ",
			mainID: "agricultor", mainLevel: 5, mainXP: 100, mainXPRequired: 1118},
	}
}

// openProfessions opens a screen exactly as the plugin does: with the portrait in
// the query. A nil `professions` is the plugin-less server: no catalog at all.
func (w *world) openProfessions(screen, player string, self professionState, catalog []professionEntry, ranking []professionState) error {
	w.professionsSelf = self
	w.professionsRanking = ranking
	admin := ""
	if isAdmin(player) {
		admin = "&admin=true"
	}
	extra := ""
	if catalog != nil {
		raw, err := json.Marshal(self.payload(catalog, ranking))
		if err != nil {
			return err
		}
		extra = "&professions=" + url.QueryEscape(string(raw))
	}
	return w.getScreenRaw(fmt.Sprintf("%s/v1/screens/%s?uuid=%s&name=%s%s%s",
		w.server.URL, url.PathEscape(screen), uuidOf(player), player, admin, extra))
}

// clickProfessions sends one click carrying the portrait.
func (w *world) clickProfessions(screen, key, player string, self professionState, catalog []professionEntry) error {
	payload := map[string]any{
		"screen":      screen,
		"key":         key,
		"player":      map[string]string{"uuid": uuidOf(player), "name": player},
		"professions": self.payload(catalog, w.professionsRanking),
	}
	if isAdmin(player) {
		payload["admin"] = true
	}
	return w.postClick(payload)
}

func registerProfessionsSteps(sc *godog.ScenarioContext, w *world) {
	sc.Step(`^the player "([^"]*)" opens the menu "([^"]*)" without a profession$`,
		func(player, screen string) error {
			return w.openProfessions(screen, player, professionState{uuid: uuidOf(player), name: player}, catalogOf(), nil)
		})

	sc.Step(`^the player "([^"]*)" opens the menu "([^"]*)" as minerador level (\d+)$`,
		func(player, screen string, level int) error {
			self := minerador12(player)
			if level >= 25 {
				self = mineradorAt(player, level)
			}
			return w.openProfessions(screen, player, self, catalogOf(), nil)
		})

	// A slug screen opened directly, the way a link or the trail button opens it.
	// The portrait is the CURRENT one, so a scenario can prove that reading
	// another trade's trail does not paint its nodes as unlocked.
	sc.Step(`^the player "([^"]*)" opens the trail "([^"]*)"$`,
		func(player, id string) error {
			return w.openProfessions("professions_trail:"+id, player,
				w.professionsSelf, catalogOf(), nil)
		})

	// ANOTHER player's trail by name: the ranking already carries level and charisma,
	// so the screen is the same — the difference is whose numbers they are.
	sc.Step(`^the player "([^"]*)" opens the trail of the player "([^"]*)"$`,
		func(player, name string) error {
			self := w.professionsSelf
			if self.name == "" {
				self = minerador12(player)
			}
			return w.openProfessions("professions_trail:"+name, player,
				self, catalogOf(), rankingOf())
		})

	sc.Step(`^the player "([^"]*)" opens the comparator of "([^"]*)" with "([^"]*)"$`,
		func(player, left, right string) error {
			return w.openProfessions("professions_compare:"+left+":"+right, player,
				minerador12(player), catalogOf(), rankingOf())
		})

	// The admin panel: an admin-only screen, and the cap is part of the
	// portrait the plugin sends (the API never invents a server setting).
	sc.Step(`^the admin "([^"]*)" opens the professions panel with cap (\d+)$`,
		func(player string, cap int) error {
			self := professionState{uuid: uuidOf(player), name: player, cap: cap}
			return w.openProfessions("admin_professions", player, self, catalogOf(), nil)
		})

	sc.Step(`^the admin "([^"]*)" clicks the item "([^"]*)" with the profession$`,
		func(player, name string) error {
			it, ok := w.itemNamed(name)
			if !ok {
				return fmt.Errorf("menu %q has no item %q", w.render.Screen, name)
			}
			return w.clickProfessions(w.render.Screen, it.Key, player, w.professionsSelf, catalogOf())
		})

	sc.Step(`^the admin "([^"]*)" answers the text "([^"]*)"$`,
		func(player, text string) error {
			if w.result.Prompt == nil {
				return fmt.Errorf("no prompt was asked before the answer")
			}
			return w.answer(w.render.Screen, player, w.result.Prompt.ID, text)
		})

	sc.Step(`^the player "([^"]*)" opens the menu "([^"]*)" without a catalog$`,
		func(player, screen string) error {
			return w.openProfessions(screen, player, professionState{uuid: uuidOf(player), name: player}, nil, nil)
		})

	sc.Step(`^the player "([^"]*)" opens the menu "([^"]*)" with three players$`,
		func(player, screen string) error {
			return w.openProfessions(screen, player, minerador12(player), catalogOf(), rankingOf())
		})

	// A click that carries the portrait, like the plugin's does: the answer may
	// open another professions screen (the confirmation, the sub list), and it
	// must be drawn with the numbers of this instant.
	sc.Step(`^the player "([^"]*)" clicks the item "([^"]*)" with the profession$`,
		func(player, name string) error {
			it, ok := w.itemNamed(name)
			if !ok {
				return fmt.Errorf("menu %q has no item %q", w.render.Screen, name)
			}
			return w.clickProfessions(w.render.Screen, it.Key, player, w.professionsSelf, catalogOf())
		})

	// --- the Placar XP axis ------------------------------------------------
	//
	// The button lives in Placar and the ranking travels in the CLICK body, exactly
	// like the old professions door: if the rows only traveled in the GET, the
	// list would arrive empty on the click that opens it.
	sc.Step(`^the player "([^"]*)" clicks the item "([^"]*)" with the professions ranking$`,
		func(player, name string) error {
			it, ok := w.itemNamed(name)
			if !ok {
				return fmt.Errorf("menu %q has no item %q", w.render.Screen, name)
			}
			return w.clickProfessions(w.render.Screen, it.Key, player, w.professionsSelf, catalogOf())
		})

	// A click with NO ranking: a server whose professions plugin sent none, or
	// a player who opened the screen straight from a link. The screen must say
	// "ninguém ainda" instead of drawing an empty grid.
	sc.Step(`^the player "([^"]*)" clicks the item "([^"]*)" without a professions ranking$`,
		func(player, name string) error {
			it, ok := w.itemNamed(name)
			if !ok {
				return fmt.Errorf("menu %q has no item %q", w.render.Screen, name)
			}
			w.professionsRanking = nil
			return w.clickProfessions(w.render.Screen, it.Key, player, w.professionsSelf, catalogOf())
		})

	// One line of the portrait the plugin sends. The guild profession board sums
	// the levels, so a scenario builds the ranking member by member — with the
	// SAME uuid the guild membership uses.
	sc.Step(`^the professions ranking has "([^"]*)" at level (\d+)$`,
		func(player string, level int) error {
			w.professionsSelf = professionState{uuid: uuidOf(player), name: player}
			w.professionsRanking = append(w.professionsRanking, professionState{
				uuid: uuidOf(player), name: player, mainID: "minerador",
				mainLevel: level, mainXP: 100, mainXPRequired: 500,
			})
			return nil
		})

	// The typed answer to the confirmation prompt. The prompt id is the one the
	// API just asked for: the scenario should not have to know it.
	sc.Step(`^the player "([^"]*)" answers the text "([^"]*)"$`,
		func(player, text string) error {
			if w.result.Prompt == nil {
				return fmt.Errorf("no prompt was asked before the answer")
			}
			return w.answer(w.render.Screen, player, w.result.Prompt.ID, text)
		})
}
