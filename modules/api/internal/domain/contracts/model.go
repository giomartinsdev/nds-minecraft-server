// Package contracts owns the daily NPC contracts: three rotating jobs offered
// by the villager, paid in NDSCoins. A player may accept and complete all three
// of the day if they can.
//
// ## Why three rotating contracts
//
// Like the NDSCoin daily missions, a fixed list becomes a chore. The three
// contracts of a day are drawn deterministically from the pool of item
// deliveries using a hash of the server's day, so every replica draws the same
// three without storing the choice.
//
// ## Why one row per accepted contract
//
// The player chooses WHICH of the day's contracts to take, in any order. The
// primary key (player_uuid, claim_date, contract_id) in `contract_accepts`
// makes each acceptance and claim a database rule, not a check that two
// simultaneous clicks can race past.
package contracts

import (
	"time"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// Name is the module id on the switchboard and in `module_flags`.
const Name = "contracts"

// ContractPrefix begins a contract row's key; the contract id travels in the rest.
const ContractPrefix = "contracts.contract."

// ActionSelect accepts a contract or claims the active one.
const ActionSelect = "contracts_select"

// ContractChestScreen is the base screen id the temporary delivery chest sends
// back on confirm/cancel; the contract id travels as the slug.
const ContractChestScreen = "contracts_chest"

// ContractChestConfirmKey and ContractChestCancelKey are the two control keys
// of the delivery chest.
const (
	ContractChestConfirmKey = "contracts_chest.confirm"
	ContractChestCancelKey  = "contracts_chest.cancel"
)

// ActionChestConfirm and ActionChestCancel handle the temporary chest controls.
const (
	ActionChestConfirm = "contracts_chest_confirm"
	ActionChestCancel  = "contracts_chest_cancel"
)

// Kind is what completing a contract requires.
type Kind string

// The two kinds of contract.
const (
	// KindStat measures a Paper statistic since the day's baseline.
	KindStat Kind = "stat"
	// KindDelivery asks for items deposited in a temporary chest.
	KindDelivery Kind = "delivery"
)

// Metric is the statistic a stat contract measures.
type Metric string

// The metrics the plugin exposes and the API receives.
const (
	MetricMobs     Metric = "mobs_killed"
	MetricBlocks   Metric = "blocks_mined"
	MetricDistance Metric = "distance_cm"
	MetricPlay     Metric = "play_seconds"
	MetricFish     Metric = "fish_caught"
)

// Contract is one entry of the pool (or of the day's rotation).
type Contract struct {
	ID       string
	Title    string
	Material string
	Kind     Kind
	// Metric and Target are used by KindStat.
	Metric Metric
	Target int64
	// ItemMaterial, ItemName and Quantity are used by KindDelivery.
	ItemMaterial string
	ItemName     string
	Quantity     int
	// Reward is the NDSCoins paid on completion (30 to 120 by difficulty).
	Reward int64
}

// Pool is the live table. Adding a contract is enough to put it in rotation;
// the day decides when. Rewards follow difficulty and stay inside 30..120
// (doubled on 2026-12-29 to inject coins into the economy).
var Pool = []Contract{
	// ------------------------------------------------------ delivery contracts
	{ID: "entregar_trigo", Title: "Entregar 64 trigo", Material: "WHEAT",
		Kind: KindDelivery, ItemMaterial: "WHEAT", ItemName: "Trigo", Quantity: 64, Reward: 30},
	{ID: "entregar_batata", Title: "Entregar 64 batata", Material: "POTATO",
		Kind: KindDelivery, ItemMaterial: "POTATO", ItemName: "Batata", Quantity: 64, Reward: 32},
	{ID: "entregar_cenoura", Title: "Entregar 64 cenoura", Material: "CARROT",
		Kind: KindDelivery, ItemMaterial: "CARROT", ItemName: "Cenoura", Quantity: 64, Reward: 34},
	{ID: "entregar_beterraba", Title: "Entregar 64 beterraba", Material: "BEETROOT",
		Kind: KindDelivery, ItemMaterial: "BEETROOT", ItemName: "Beterraba", Quantity: 64, Reward: 34},
	{ID: "entregar_cana_acucar", Title: "Entregar 64 cana-de-açúcar", Material: "SUGAR_CANE",
		Kind: KindDelivery, ItemMaterial: "SUGAR_CANE", ItemName: "Cana-de-açúcar", Quantity: 64, Reward: 36},
	{ID: "entregar_pedregulho", Title: "Entregar 128 pedregulho", Material: "COBBLESTONE",
		Kind: KindDelivery, ItemMaterial: "COBBLESTONE", ItemName: "Pedregulho", Quantity: 128, Reward: 30},
	{ID: "entregar_pedra", Title: "Entregar 96 pedra", Material: "STONE",
		Kind: KindDelivery, ItemMaterial: "STONE", ItemName: "Pedra", Quantity: 96, Reward: 32},
	{ID: "entregar_terra", Title: "Entregar 128 terra", Material: "DIRT",
		Kind: KindDelivery, ItemMaterial: "DIRT", ItemName: "Terra", Quantity: 128, Reward: 30},
	{ID: "entregar_areia", Title: "Entregar 96 areia", Material: "SAND",
		Kind: KindDelivery, ItemMaterial: "SAND", ItemName: "Areia", Quantity: 96, Reward: 32},
	{ID: "entregar_cascalho", Title: "Entregar 96 cascalho", Material: "GRAVEL",
		Kind: KindDelivery, ItemMaterial: "GRAVEL", ItemName: "Cascalho", Quantity: 96, Reward: 34},
	{ID: "entregar_tronco_carvalho", Title: "Entregar 64 tronco de carvalho", Material: "OAK_LOG",
		Kind: KindDelivery, ItemMaterial: "OAK_LOG", ItemName: "Tronco de carvalho", Quantity: 64, Reward: 36},
	{ID: "entregar_tronco_pinheiro", Title: "Entregar 64 tronco de pinheiro", Material: "SPRUCE_LOG",
		Kind: KindDelivery, ItemMaterial: "SPRUCE_LOG", ItemName: "Tronco de pinheiro", Quantity: 64, Reward: 36},
	{ID: "entregar_tronco_betula", Title: "Entregar 64 tronco de bétula", Material: "BIRCH_LOG",
		Kind: KindDelivery, ItemMaterial: "BIRCH_LOG", ItemName: "Tronco de bétula", Quantity: 64, Reward: 36},
	{ID: "entregar_carvao", Title: "Entregar 32 carvão", Material: "COAL",
		Kind: KindDelivery, ItemMaterial: "COAL", ItemName: "Carvão", Quantity: 32, Reward: 38},
	{ID: "entregar_carvao_vegetal", Title: "Entregar 32 carvão vegetal", Material: "CHARCOAL",
		Kind: KindDelivery, ItemMaterial: "CHARCOAL", ItemName: "Carvão vegetal", Quantity: 32, Reward: 38},
	{ID: "entregar_ferro_bruto", Title: "Entregar 32 ferro bruto", Material: "RAW_IRON",
		Kind: KindDelivery, ItemMaterial: "RAW_IRON", ItemName: "Ferro bruto", Quantity: 32, Reward: 40},
	{ID: "entregar_ferro", Title: "Entregar 16 barra de ferro", Material: "IRON_INGOT",
		Kind: KindDelivery, ItemMaterial: "IRON_INGOT", ItemName: "Barra de ferro", Quantity: 16, Reward: 44},
	{ID: "entregar_cobre_bruto", Title: "Entregar 48 cobre bruto", Material: "RAW_COPPER",
		Kind: KindDelivery, ItemMaterial: "RAW_COPPER", ItemName: "Cobre bruto", Quantity: 48, Reward: 40},
	{ID: "entregar_cobre", Title: "Entregar 32 barra de cobre", Material: "COPPER_INGOT",
		Kind: KindDelivery, ItemMaterial: "COPPER_INGOT", ItemName: "Barra de cobre", Quantity: 32, Reward: 46},
	{ID: "entregar_ouro_bruto", Title: "Entregar 16 ouro bruto", Material: "RAW_GOLD",
		Kind: KindDelivery, ItemMaterial: "RAW_GOLD", ItemName: "Ouro bruto", Quantity: 16, Reward: 52},
	{ID: "entregar_ouro", Title: "Entregar 24 barra de ouro", Material: "GOLD_INGOT",
		Kind: KindDelivery, ItemMaterial: "GOLD_INGOT", ItemName: "Barra de ouro", Quantity: 24, Reward: 60},
	{ID: "entregar_redstone", Title: "Entregar 32 redstone", Material: "REDSTONE",
		Kind: KindDelivery, ItemMaterial: "REDSTONE", ItemName: "Redstone", Quantity: 32, Reward: 48},
	{ID: "entregar_lapis", Title: "Entregar 24 lápis-lazúli", Material: "LAPIS_LAZULI",
		Kind: KindDelivery, ItemMaterial: "LAPIS_LAZULI", ItemName: "Lápis-lazúli", Quantity: 24, Reward: 50},
	{ID: "entregar_quartzo", Title: "Entregar 24 quartzo do nether", Material: "QUARTZ",
		Kind: KindDelivery, ItemMaterial: "QUARTZ", ItemName: "Quartzo do Nether", Quantity: 24, Reward: 54},
	{ID: "entregar_po_brilho", Title: "Entregar 32 pó de brilho", Material: "GLOWSTONE_DUST",
		Kind: KindDelivery, ItemMaterial: "GLOWSTONE_DUST", ItemName: "Pó de brilho", Quantity: 32, Reward: 48},
	{ID: "entregar_silex", Title: "Entregar 32 sílex", Material: "FLINT",
		Kind: KindDelivery, ItemMaterial: "FLINT", ItemName: "Sílex", Quantity: 32, Reward: 42},
	{ID: "entregar_couro", Title: "Entregar 16 couro", Material: "LEATHER",
		Kind: KindDelivery, ItemMaterial: "LEATHER", ItemName: "Couro", Quantity: 16, Reward: 44},
	{ID: "entregar_pena", Title: "Entregar 32 pena", Material: "FEATHER",
		Kind: KindDelivery, ItemMaterial: "FEATHER", ItemName: "Pena", Quantity: 32, Reward: 42},
	{ID: "entregar_linha", Title: "Entregar 32 linha", Material: "STRING",
		Kind: KindDelivery, ItemMaterial: "STRING", ItemName: "Linha", Quantity: 32, Reward: 40},
	{ID: "entregar_osso", Title: "Entregar 32 osso", Material: "BONE",
		Kind: KindDelivery, ItemMaterial: "BONE", ItemName: "Osso", Quantity: 32, Reward: 42},
	{ID: "entregar_carne_podre", Title: "Entregar 64 carne podre", Material: "ROTTEN_FLESH",
		Kind: KindDelivery, ItemMaterial: "ROTTEN_FLESH", ItemName: "Carne podre", Quantity: 64, Reward: 30},
	{ID: "entregar_polvora", Title: "Entregar 16 pólvora", Material: "GUNPOWDER",
		Kind: KindDelivery, ItemMaterial: "GUNPOWDER", ItemName: "Pólvora", Quantity: 16, Reward: 52},
	{ID: "entregar_gosma", Title: "Entregar 16 gosma", Material: "SLIME_BALL",
		Kind: KindDelivery, ItemMaterial: "SLIME_BALL", ItemName: "Gosma", Quantity: 16, Reward: 56},
	{ID: "entregar_perola_ender", Title: "Entregar 4 pérola do end", Material: "ENDER_PEARL",
		Kind: KindDelivery, ItemMaterial: "ENDER_PEARL", ItemName: "Pérola do End", Quantity: 4, Reward: 70},
	{ID: "entregar_vara_blaze", Title: "Entregar 4 vara de blaze", Material: "BLAZE_ROD",
		Kind: KindDelivery, ItemMaterial: "BLAZE_ROD", ItemName: "Vara de blaze", Quantity: 4, Reward: 76},
	{ID: "entregar_creme_magma", Title: "Entregar 8 creme de magma", Material: "MAGMA_CREAM",
		Kind: KindDelivery, ItemMaterial: "MAGMA_CREAM", ItemName: "Creme de magma", Quantity: 8, Reward: 68},
	{ID: "entregar_logica", Title: "Entregar 2 lágrima de ghast", Material: "GHAST_TEAR",
		Kind: KindDelivery, ItemMaterial: "GHAST_TEAR", ItemName: "Lágrima de ghast", Quantity: 2, Reward: 90},
	{ID: "entregar_membrana", Title: "Entregar 8 membrana de phantom", Material: "PHANTOM_MEMBRANE",
		Kind: KindDelivery, ItemMaterial: "PHANTOM_MEMBRANE", ItemName: "Membrana de phantom", Quantity: 8, Reward: 64},
	{ID: "entregar_olho_aranha", Title: "Entregar 16 olho de aranha", Material: "SPIDER_EYE",
		Kind: KindDelivery, ItemMaterial: "SPIDER_EYE", ItemName: "Olho de aranha", Quantity: 16, Reward: 44},
	{ID: "entregar_olho_fermentado", Title: "Entregar 8 olho de aranha fermentado", Material: "FERMENTED_SPIDER_EYE",
		Kind: KindDelivery, ItemMaterial: "FERMENTED_SPIDER_EYE", ItemName: "Olho de aranha fermentado", Quantity: 8, Reward: 50},
	{ID: "entregar_mel", Title: "Entregar 16 frasco de mel", Material: "HONEY_BOTTLE",
		Kind: KindDelivery, ItemMaterial: "HONEY_BOTTLE", ItemName: "Frasco de mel", Quantity: 16, Reward: 48},
	{ID: "entregar_favo", Title: "Entregar 16 favo de mel", Material: "HONEYCOMB",
		Kind: KindDelivery, ItemMaterial: "HONEYCOMB", ItemName: "Favo de mel", Quantity: 16, Reward: 48},
	{ID: "entregar_ovo", Title: "Entregar 32 ovo", Material: "EGG",
		Kind: KindDelivery, ItemMaterial: "EGG", ItemName: "Ovo", Quantity: 32, Reward: 36},
	{ID: "entregar_leite", Title: "Entregar 4 balde de leite", Material: "MILK_BUCKET",
		Kind: KindDelivery, ItemMaterial: "MILK_BUCKET", ItemName: "Balde de leite", Quantity: 4, Reward: 56},
	{ID: "entregar_la", Title: "Entregar 64 lã branca", Material: "WHITE_WOOL",
		Kind: KindDelivery, ItemMaterial: "WHITE_WOOL", ItemName: "Lã branca", Quantity: 64, Reward: 40},
	{ID: "entregar_esmeralda", Title: "Entregar 16 esmeralda", Material: "EMERALD",
		Kind: KindDelivery, ItemMaterial: "EMERALD", ItemName: "Esmeralda", Quantity: 16, Reward: 64},
	{ID: "entregar_esmeralda_32", Title: "Entregar 32 esmeralda", Material: "EMERALD",
		Kind: KindDelivery, ItemMaterial: "EMERALD", ItemName: "Esmeralda", Quantity: 32, Reward: 110},
	{ID: "entregar_diamante", Title: "Entregar 2 diamante", Material: "DIAMOND",
		Kind: KindDelivery, ItemMaterial: "DIAMOND", ItemName: "Diamante", Quantity: 2, Reward: 80},
	{ID: "entregar_diamante_4", Title: "Entregar 4 diamante", Material: "DIAMOND",
		Kind: KindDelivery, ItemMaterial: "DIAMOND", ItemName: "Diamante", Quantity: 4, Reward: 104},
	{ID: "entregar_diamante_8", Title: "Entregar 8 diamante", Material: "DIAMOND",
		Kind: KindDelivery, ItemMaterial: "DIAMOND", ItemName: "Diamante", Quantity: 8, Reward: 120},
	{ID: "entregar_obsidiana_32", Title: "Entregar 32 obsidiana", Material: "OBSIDIAN",
		Kind: KindDelivery, ItemMaterial: "OBSIDIAN", ItemName: "Obsidiana", Quantity: 32, Reward: 100},
	{ID: "entregar_obsidiana_16", Title: "Entregar 16 obsidiana", Material: "OBSIDIAN",
		Kind: KindDelivery, ItemMaterial: "OBSIDIAN", ItemName: "Obsidiana", Quantity: 16, Reward: 72},
	{ID: "entregar_obsidiana_chorando", Title: "Entregar 4 obsidiana chorando", Material: "CRYING_OBSIDIAN",
		Kind: KindDelivery, ItemMaterial: "CRYING_OBSIDIAN", ItemName: "Obsidiana chorando", Quantity: 4, Reward: 76},
	{ID: "entregar_detritos_antigos", Title: "Entregar 1 detritos antigos", Material: "ANCIENT_DEBRIS",
		Kind: KindDelivery, ItemMaterial: "ANCIENT_DEBRIS", ItemName: "Detritos antigos", Quantity: 1, Reward: 100},
	{ID: "entregar_fragmento_netherite", Title: "Entregar 2 fragmento de netherite", Material: "NETHERITE_SCRAP",
		Kind: KindDelivery, ItemMaterial: "NETHERITE_SCRAP", ItemName: "Fragmento de netherite", Quantity: 2, Reward: 110},
	{ID: "entregar_fragmento_ametista", Title: "Entregar 32 fragmento de ametista", Material: "AMETHYST_SHARD",
		Kind: KindDelivery, ItemMaterial: "AMETHYST_SHARD", ItemName: "Fragmento de ametista", Quantity: 32, Reward: 60},
	{ID: "entregar_fragmento_prismarinho", Title: "Entregar 16 fragmento de prismarinho", Material: "PRISMARINE_SHARD",
		Kind: KindDelivery, ItemMaterial: "PRISMARINE_SHARD", ItemName: "Fragmento de prismarinho", Quantity: 16, Reward: 64},
	{ID: "entregar_cristal_prismarinho", Title: "Entregar 8 cristal de prismarinho", Material: "PRISMARINE_CRYSTALS",
		Kind: KindDelivery, ItemMaterial: "PRISMARINE_CRYSTALS", ItemName: "Cristal de prismarinho", Quantity: 8, Reward: 68},
	{ID: "entregar_concha_nautilus", Title: "Entregar 4 concha de náutilo", Material: "NAUTILUS_SHELL",
		Kind: KindDelivery, ItemMaterial: "NAUTILUS_SHELL", ItemName: "Concha de náutilo", Quantity: 4, Reward: 84},
	{ID: "entregar_coracao_mar", Title: "Entregar 1 coração do mar", Material: "HEART_OF_THE_SEA",
		Kind: KindDelivery, ItemMaterial: "HEART_OF_THE_SEA", ItemName: "Coração do mar", Quantity: 1, Reward: 120},
	{ID: "entregar_casco_tartaruga", Title: "Entregar 8 casco de tartaruga", Material: "TURTLE_SCUTE",
		Kind: KindDelivery, ItemMaterial: "TURTLE_SCUTE", ItemName: "Casco de tartaruga", Quantity: 8, Reward: 72},
	{ID: "entregar_pele_coelho", Title: "Entregar 16 pele de coelho", Material: "RABBIT_HIDE",
		Kind: KindDelivery, ItemMaterial: "RABBIT_HIDE", ItemName: "Pele de coelho", Quantity: 16, Reward: 48},
	{ID: "entregar_pe_coelho", Title: "Entregar 4 pé de coelho", Material: "RABBIT_FOOT",
		Kind: KindDelivery, ItemMaterial: "RABBIT_FOOT", ItemName: "Pé de coelho", Quantity: 4, Reward: 56},
	{ID: "entregar_cacau", Title: "Entregar 32 grãos de cacau", Material: "COCOA_BEANS",
		Kind: KindDelivery, ItemMaterial: "COCOA_BEANS", ItemName: "Grãos de cacau", Quantity: 32, Reward: 40},
	{ID: "entregar_nether_wart", Title: "Entregar 32 nether wart", Material: "NETHER_WART",
		Kind: KindDelivery, ItemMaterial: "NETHER_WART", ItemName: "Nether wart", Quantity: 32, Reward: 44},
	{ID: "entregar_abobora", Title: "Entregar 64 abóbora", Material: "PUMPKIN",
		Kind: KindDelivery, ItemMaterial: "PUMPKIN", ItemName: "Abóbora", Quantity: 64, Reward: 34},
	{ID: "entregar_fatia_melancia", Title: "Entregar 64 fatia de melancia", Material: "MELON_SLICE",
		Kind: KindDelivery, ItemMaterial: "MELON_SLICE", ItemName: "Fatia de melancia", Quantity: 64, Reward: 34},
	{ID: "entregar_frutos_vermelhos", Title: "Entregar 64 frutos vermelhos", Material: "SWEET_BERRIES",
		Kind: KindDelivery, ItemMaterial: "SWEET_BERRIES", ItemName: "Frutos vermelhos", Quantity: 64, Reward: 32},
	{ID: "entregar_frutos_brilhantes", Title: "Entregar 32 frutos brilhantes", Material: "GLOW_BERRIES",
		Kind: KindDelivery, ItemMaterial: "GLOW_BERRIES", ItemName: "Frutos brilhantes", Quantity: 32, Reward: 40},
	{ID: "entregar_bambu", Title: "Entregar 64 bambu", Material: "BAMBOO",
		Kind: KindDelivery, ItemMaterial: "BAMBOO", ItemName: "Bambu", Quantity: 64, Reward: 30},
}

// DailyContracts is how many the village offers per day.
const DailyContracts = 3

// ContractsFor returns the day's three delivery contracts, in display order.
//
// The hash decides which entries of the delivery pool are drawn and in what
// order. The result is stable for every replica and every request of the day.
func ContractsFor(now time.Time) []Contract {
	day := Day(now)
	ranked := make([]Contract, len(Pool))
	copy(ranked, Pool)
	score := make(map[string]uint64, len(ranked))
	for _, contract := range ranked {
		score[contract.ID] = hash(day + ":" + contract.ID)
	}
	sortContracts(ranked, score)

	picked := make([]Contract, 0, DailyContracts)
	for _, contract := range ranked {
		if contract.Kind != KindDelivery {
			continue
		}
		picked = append(picked, contract)
		if len(picked) == DailyContracts {
			break
		}
	}
	return picked
}

// Day is the server's contract day for an instant (Brazil midnight).
func Day(now time.Time) string {
	return now.In(ui.Brazil).Format("2006-01-02")
}

// ContractByID finds a contract in the pool, whether or not it is today's. The
// caller decides availability with ContractForDay.
func ContractByID(id string) (Contract, bool) {
	for _, contract := range Pool {
		if contract.ID == id {
			return contract, true
		}
	}
	return Contract{}, false
}

// ContractForDay returns the contract with this id if it belongs to the day's
// rotation. A stale click for yesterday's contract must not be accepted today.
func ContractForDay(now time.Time, id string) (Contract, bool) {
	for _, contract := range ContractsFor(now) {
		if contract.ID == id {
			return contract, true
		}
	}
	return Contract{}, false
}

// Objective is the player-facing line describing what completes the contract.
func (c Contract) Objective() string {
	if c.Kind == KindDelivery {
		return "Entregar " + formatThousands(int64(c.Quantity)) + "x " + c.ItemName
	}
	switch c.Metric {
	case MetricMobs:
		return "Matar " + formatThousands(c.Target) + " mobs"
	case MetricBlocks:
		return "Minerar " + formatThousands(c.Target) + " blocos"
	case MetricDistance:
		return "Andar " + formatDistance(c.Target)
	case MetricPlay:
		return "Jogar " + formatMinutes(c.Target)
	case MetricFish:
		return "Pescar " + formatThousands(c.Target) + " peixes"
	}
	return c.Title
}

// hash is FNV-1a over the day and the contract id. The value only orders a
// public list, so a cryptographic hash would buy nothing.
func hash(value string) uint64 {
	const offset = 14695981039346656037
	const prime = 1099511628211
	sum := uint64(offset)
	for i := 0; i < len(value); i++ {
		sum ^= uint64(value[i])
		sum *= prime
	}
	return sum
}

// sortContracts orders by hash, then by id, so equal hashes still have one
// deterministic answer.
func sortContracts(list []Contract, score map[string]uint64) {
	for i := 1; i < len(list); i++ {
		current := list[i]
		j := i - 1
		for j >= 0 && less(score, current, list[j]) {
			list[j+1] = list[j]
			j--
		}
		list[j+1] = current
	}
}

func less(score map[string]uint64, a, b Contract) bool {
	if score[a.ID] != score[b.ID] {
		return score[a.ID] < score[b.ID]
	}
	return a.ID < b.ID
}

func formatThousands(value int64) string {
	return ui.AddThousands(int(value))
}

func formatDistance(cm int64) string {
	if cm >= 100_000 && cm%100_000 == 0 {
		return formatThousands(cm/100_000) + " km"
	}
	return formatThousands(cm/100) + " m"
}

func formatMinutes(seconds int64) string {
	if seconds%3600 == 0 {
		hours := seconds / 3600
		if hours == 1 {
			return "1 hora"
		}
		return formatThousands(hours) + " horas"
	}
	return formatThousands(seconds/60) + " minutos"
}
