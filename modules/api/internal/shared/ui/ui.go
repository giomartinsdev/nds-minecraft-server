// Package ui is the vocabulary of the menu service: screens, items, actions
// and the bodies exchanged with the Minecraft plugin.
//
// Nothing here knows about HTTP or Postgres. The plugin is a dumb renderer: it
// asks for a menu, draws the slots and returns the click. Every render that
// opens a menu carries the WHOLE menu, never an id, which is what keeps the
// plugin stateless — a restart leaves nobody stuck on a stale screen and a
// database edit applies to the next click of every player.
package ui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	ControlBackMaterial    = "BLACK_BANNER"
	ControlCloseMaterial   = "BLACK_BANNER"
	ControlDigitMaterial   = "BLACK_BANNER"
	ControlConfirmMaterial = "LIME_BANNER"
	ControlDeleteMaterial  = "RED_BANNER"
)

// Screen is a menu template as stored in the database.
type Screen struct {
	ID       string
	Title    string
	Size     int
	Renderer string
	// ListSlots are the slots a list renderer fills, in drawing order.
	ListSlots []int
	// HeadSlot is where the profile draws the viewer's own head.
	HeadSlot int
}

// Item is one rendered slot.
type Item struct {
	Slot     int      `json:"slot"`
	Key      string   `json:"key"`
	Material string   `json:"material"`
	Name     string   `json:"name"`
	Lore     []string `json:"lore"`
	Amount   int      `json:"amount"`
	Glow     bool     `json:"glow"`
	// Icon is the icon id the runtime overlay resolves FIRST, before the key.
	// It exists because some derived items have dynamic keys while the icon is
	// the stable part.
	Icon string `json:"icon,omitempty"`
	// ItemData is the opaque payload of the item this slot represents, when the
	// slot represents a PLAYER ITEM (a listing, a bench row, a chest slot).
	//
	// ## Why the render carries bytes
	//
	// `Material` + `Name` cannot tell an enchanted book from a plain one: all of
	// Sharpness V, Unbreaking III and Silk Touch are `ENCHANTED_BOOK` with the
	// same name. The difference lives inside the payload the plugin serialized
	// from the player's hand, so the plugin is the only side that can draw the
	// real tooltip — and this field is the bytes going back to it.
	//
	// Empty on controls (buttons, glass, fillers): the plugin draws those from
	// the material as before. An old plugin ignores the field, which is why this
	// is additive and needs no version negotiation.
	ItemData       string          `json:"item_data,omitempty"`
	BannerPatterns []BannerPattern `json:"banner_patterns,omitempty"`
	Head           *Head           `json:"head,omitempty"`
	// Model is the item-model id the server resource pack draws for this slot
	// (`icons/coracao_zumbi`). It is a LOOK, not a behaviour: the material keeps
	// the item's semantics (a head is still a head, a button is still a button)
	// and an old plugin that ignores the field draws the material as before.
	//
	// The namespace is fixed at `nascerdosol` on the plugin side, so the API
	// stores only the path; an empty value means "use the vanilla material".
	Model string `json:"model,omitempty"`
}

// IconOverride is what an admin set for one icon id: the material and the
// banner layers of the item they held when they clicked. The plugin renders an
// unknown material as BARRIER, so no validation is needed here — a typo cannot
// take a menu down.
type IconOverride struct {
	Material       string
	BannerPatterns []BannerPattern
}

// BannerPattern is one Minecraft banner layer. Names use the vanilla
// identifier without the minecraft: prefix and colors use DyeColor names.
type BannerPattern struct {
	Pattern string `json:"pattern"`
	Color   string `json:"color"`
}

func ControlBannerPatterns(kind string) []BannerPattern {
	switch kind {
	case "back", "pager.prev":
		return []BannerPattern{
			{Pattern: "rhombus", Color: "white"},
			{Pattern: "half_vertical_right", Color: "black"},
			{Pattern: "border", Color: "black"},
		}
	case "pager.next":
		// The mirror of the back arrow: the white rhombus cut on the left
		// half points right, the same way the back arrow points left.
		return []BannerPattern{
			{Pattern: "rhombus", Color: "white"},
			{Pattern: "half_vertical_left", Color: "black"},
			{Pattern: "border", Color: "black"},
		}
	case "close":
		return []BannerPattern{
			{Pattern: "cross", Color: "red"},
			{Pattern: "border", Color: "black"},
		}
	case "confirm":
		return []BannerPattern{{Pattern: "border", Color: "black"}}
	case "delete":
		return []BannerPattern{{Pattern: "border", Color: "black"}}
	default:
		return nil
	}
}

func DigitBannerPatterns(digit string) []BannerPattern {
	patterns := map[string][]BannerPattern{
		"0": {
			{Pattern: "stripe_bottom", Color: "white"},
			{Pattern: "stripe_left", Color: "white"},
			{Pattern: "stripe_top", Color: "white"},
			{Pattern: "stripe_right", Color: "white"},
			{Pattern: "border", Color: "black"},
		},
		"1": {
			{Pattern: "stripe_center", Color: "white"},
			{Pattern: "square_top_left", Color: "white"},
			{Pattern: "curly_border", Color: "black"},
			{Pattern: "stripe_bottom", Color: "white"},
			{Pattern: "border", Color: "black"},
		},
		"2": {
			{Pattern: "stripe_top", Color: "white"},
			{Pattern: "rhombus", Color: "black"},
			{Pattern: "stripe_downleft", Color: "white"},
			{Pattern: "stripe_bottom", Color: "white"},
			{Pattern: "border", Color: "black"},
		},
		"3": {
			{Pattern: "stripe_bottom", Color: "white"},
			{Pattern: "stripe_middle", Color: "white"},
			{Pattern: "stripe_top", Color: "white"},
			{Pattern: "curly_border", Color: "black"},
			{Pattern: "stripe_right", Color: "white"},
			{Pattern: "border", Color: "black"},
		},
		"4": {
			{Pattern: "stripe_left", Color: "white"},
			{Pattern: "half_horizontal_bottom", Color: "black"},
			{Pattern: "stripe_right", Color: "white"},
			{Pattern: "stripe_middle", Color: "white"},
			{Pattern: "border", Color: "black"},
		},
		"5": {
			{Pattern: "stripe_bottom", Color: "white"},
			{Pattern: "rhombus", Color: "black"},
			{Pattern: "stripe_downright", Color: "white"},
			{Pattern: "stripe_top", Color: "white"},
			{Pattern: "border", Color: "black"},
		},
		"6": {
			{Pattern: "stripe_bottom", Color: "white"},
			{Pattern: "stripe_right", Color: "white"},
			{Pattern: "half_horizontal", Color: "black"},
			{Pattern: "stripe_middle", Color: "white"},
			{Pattern: "stripe_top", Color: "white"},
			{Pattern: "stripe_left", Color: "white"},
			{Pattern: "border", Color: "black"},
		},
		"7": {
			{Pattern: "stripe_downleft", Color: "white"},
			{Pattern: "stripe_top", Color: "white"},
			{Pattern: "border", Color: "black"},
		},
		"8": {
			{Pattern: "stripe_top", Color: "white"},
			{Pattern: "stripe_left", Color: "white"},
			{Pattern: "stripe_middle", Color: "white"},
			{Pattern: "stripe_bottom", Color: "white"},
			{Pattern: "stripe_right", Color: "white"},
			{Pattern: "border", Color: "black"},
		},
		"9": {
			{Pattern: "stripe_left", Color: "white"},
			{Pattern: "half_horizontal_bottom", Color: "black"},
			{Pattern: "stripe_middle", Color: "white"},
			{Pattern: "stripe_top", Color: "white"},
			{Pattern: "stripe_right", Color: "white"},
			{Pattern: "stripe_bottom", Color: "white"},
			{Pattern: "border", Color: "black"},
		},
	}
	return append([]BannerPattern(nil), patterns[digit]...)
}

// Head is a player skin. In offline mode the name is the visible identity.
type Head struct {
	Name string `json:"name"`
	UUID string `json:"uuid"`
}

// Render is a whole menu, ready to draw.
type Render struct {
	Screen string `json:"screen"`
	Title  string `json:"title"`
	Size   int    `json:"size"`
	Items  []Item `json:"items"`
}

// Action is what a click on an item does. It is stored as JSON in the database
// so a menu is data, not code.
type Action struct {
	Type   string `json:"type"`
	Screen string `json:"screen,omitempty"`
	Text   string `json:"text,omitempty"`
	// Ref is the generic row id an action or a prompt points at. A prompt id
	// cannot carry per-row state in the database (the prompt is asked while
	// nothing is stored), so it travels as `shop_buy:<listing id>` and the
	// kernel splits it into Type + Ref.
	Ref string `json:"ref,omitempty"`
}

// HeldItem is the item the player is offering: the plugin serializes the
// ItemStack and sends it with the click. The API never parses Data — it stores
// and hands it back untouched, so an enchantment, a custom name or durability
// cannot be lost in translation.
type HeldItem struct {
	Material string `json:"material"`
	Name     string `json:"name"`
	// Data is an opaque, plugin-produced serialization of one unit.
	Data string `json:"data"`
	// BannerPatterns are the banner layers of the held item, extracted by the
	// plugin. The API cannot parse Data (opaque by contract), so the layers it
	// needs for the icon editor travel as structured fields.
	BannerPatterns []BannerPattern `json:"banner_patterns,omitempty"`
	Amount         int             `json:"amount"`
}

// ChestItem is one stack the player deposited in a temporary native chest.
// Like HeldItem, Data is an opaque plugin-produced serialization of ONE unit;
// Amount is how many units the stack carries.
type ChestItem struct {
	Slot     int    `json:"slot"`
	Material string `json:"material"`
	Name     string `json:"name"`
	Data     string `json:"data"`
	Amount   int    `json:"amount"`
}

// Chest asks the plugin to open a temporary native chest (empty content slots)
// with confirm/cancel controls. The player deposits items, and the confirm
// click sends them back in ClickCommand.Chest.
type Chest struct {
	// Screen is the screen id the plugin sends back in ClickRequest.Screen on
	// confirm/cancel. The slug may carry the order id.
	Screen string `json:"screen"`
	Title  string `json:"title"`
	// ConfirmKey and CancelKey are the click keys the plugin sends.
	ConfirmKey string `json:"confirm_key"`
	CancelKey  string `json:"cancel_key"`
	// Slots is how many content slots the chest offers (0 means 36).
	Slots int `json:"slots,omitempty"`
}

// DeliveredItem is what the player must receive: the same opaque payload the
// seller deposited, plus how many units. The plugin puts it in the inventory;
// only it knows whether there is room.
//
// ## Two ways to say the same thing: Data OR Spec
//
// A player market item is bytes: `Data` is the base64 payload the seller's hand
// was serialized into, and the API never parses it. An item bought from the CITY
// has no seller and no bytes — only the recipe — so it travels as `Enchants` and
// `Lore` and the plugin builds the ItemStack with the Paper API. A base64 payload
// generated outside the game would break on the next server upgrade and would not
// exist on Bedrock at all.
type DeliveredItem struct {
	Material string `json:"material"`
	Name     string `json:"name"`
	Data     string `json:"data,omitempty"`
	Amount   int    `json:"amount"`
	// Enchants is the recipe of a city item. Empty on a player item, whose
	// payload already carries them.
	Enchants []Enchant `json:"enchants,omitempty"`
	// Lore is the description the city item carries. Empty on a player item.
	Lore []string `json:"lore,omitempty"`
}

// Enchant is one enchantment of a city item, applied by the plugin.
//
// `ID` is the vanilla key without the `minecraft:` prefix ("efficiency"), and
// `Level` may EXCEED the vanilla maximum on purpose: Eficiência VI is the reward
// for reaching level 25, and the paper API lets the plugin set it — the client
// draws whatever it is told.
type Enchant struct {
	ID    string `json:"id"`
	Level int    `json:"level"`
}

// Result is what a click produced.
type Result struct {
	OK      bool    `json:"ok"`
	Message string  `json:"message,omitempty"`
	Close   bool    `json:"close"`
	Open    *Render `json:"open,omitempty"`
	Prompt  *Prompt `json:"prompt,omitempty"`
	// Chest, when set, asks the plugin to open a temporary native chest (flat
	// content slots + confirm/cancel controls). Confirm sends the deposited
	// items back through ClickCommand.Chest.
	Chest *Chest `json:"chest,omitempty"`
	// Command is a server line the PLUGIN runs as the player, without the
	// slash. The API does not talk to Minecraft: it knows the menu, not the
	// world. Whoever validates a voice password or picks a free bot is the
	// server side, so those rules are not duplicated here.
	Command string `json:"command,omitempty"`
	// Announce is a line for EVERY player on the server, not just the clicker.
	// A sale is public news; the plugin broadcasts it. It travels after the
	// transaction committed, so a message about a purchase that rolled back
	// cannot exist.
	Announce string `json:"announce,omitempty"`
	// Item is an item the player must receive from custody. It is only set
	// after the payload already left the listing in the SAME transaction, so
	// a failed delivery is a compensable sale — never a lost item with no
	// record.
	Item *DeliveredItem `json:"item,omitempty"`
	// SaleID is the purchase this result delivered, and the key the plugin
	// sends back to `POST /v1/sales/{id}/refund` when the delivery fails.
	//
	// It travels WITH the item on purpose: a sale whose item cannot be delivered
	// is exactly the case where the plugin needs to name the sale, and making it
	// search for "my last purchase" would be plugin state that breaks after a
	// restart. Empty on every other result.
	SaleID string `json:"sale_id,omitempty"`
	// ListingID is the listing whose removal handed the item back, and the key
	// the plugin sends back to `POST /v1/listings/{id}/restore` when that
	// delivery fails.
	//
	// Same reasoning as SaleID: the removal happens here, the DELIVERY happens
	// in the plugin, and only it knows whether the inventory has room. Without
	// the id, a full inventory would destroy the item with nothing to put it
	// back into.
	ListingID string `json:"listing_id,omitempty"`
	// OrderFulfillmentID is the order fulfillment this result recorded. When the
	// plugin removes fewer units than requested (the provider split the stack,
	// died or dropped it during the round trip), it reports the real amount to
	// `POST /v1/orders/fulfillments/{id}/trim`, which reverses the missing part
	// (escrow, provider payment and pending claim) atomically.
	OrderFulfillmentID string `json:"order_fulfillment_id,omitempty"`
	// OrderClaimID is the pending order claim a claim click redeemed. The item
	// rides in Item; if the inventory has no room, the plugin puts the claim
	// back with `POST /v1/orders/claims/{id}/restore`.
	OrderClaimID string `json:"order_claim_id,omitempty"`
	// StorageID is the chest row a withdrawal took out, and the key the plugin
	// sends back to `POST /v1/storage/{id}/restore` when the delivery fails.
	//
	// Same reasoning as SaleID and ListingID: the withdrawal happens here, the
	// DELIVERY happens in the plugin, and only it knows whether the inventory
	// has room. Without the id, a full inventory would destroy the item with
	// nothing to put it back into.
	StorageID string `json:"storage_id,omitempty"`
	// ShelfID is the bench row a withdrawal took off, and the key the plugin
	// sends back to `POST /v1/shelf/{id}/restore` when the delivery fails.
	ShelfID string `json:"shelf_id,omitempty"`
	// PetPurchaseID is the pet purchase this result charged. The plugin grants
	// the pet through FMM and confirms delivery, or reports a failure to
	// `POST /v1/pets/purchases/{id}/refund` so the wallet gets the coins back.
	PetPurchaseID string `json:"pet_purchase_id,omitempty"`
	// Guide is the name of a how-it-works book the player asked to read.
	//
	// The TEXT lives in the plugin, not here: a book is a client-side item with
	// pages, and sending pages through the API would make the plugin rebuild an
	// ItemStack from JSON — the same reason the API never parses an item payload.
	// The API only says WHICH guide to open.
	Guide string `json:"guide,omitempty"`
	// TakeHeld tells the plugin to REMOVE the item from the player's hand.
	//
	// A created listing is custody: once the row exists, the item belongs to the
	// shop, and the seller keeping a copy in their hand would be an item created
	// from nothing. The API cannot take it (it does not touch the world), so it
	// asks, and the plugin removes exactly the stack it serialized.
	//
	// It is set only after the listing is committed, and it carries the quantity
	// so the plugin removes the same amount it sent.
	TakeHeld bool `json:"take_held,omitempty"`
	// TakeHeldAmount is how many units the plugin must remove from the stack it
	// serialized. Zero means "the whole stack" (the historical listing/bench
	// behavior). Order fulfillment sets it to the ordered quantity, which may be
	// smaller than the stack the provider is holding.
	TakeHeldAmount int `json:"take_held_amount,omitempty"`
	// Sound is a vanilla sound key the plugin plays at the clicker ("entity.
	// player.levelup"). The API knows WHEN a moment deserves an ear mark — an
	// icon applied, a reset — and the plugin owns the speakers. Empty on every
	// quiet result; never a file path, only a vanilla registry key.
	Sound string `json:"sound,omitempty"`
}

// Prompt asks the player for one line of text. A chest has no text field.
type Prompt struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	// Title is the short label of WHAT the field expects ("Preço em NDSC",
	// "Nome do item", "Quantidade"). The Java client paints every anvil with
	// the fixed title "Repair & Name"; the plugin replaces that with this
	// label so the screen says what to type instead of the vanilla caption.
	// It also names the empty field, so "Digite aqui" is only the last resort.
	Title string `json:"title,omitempty"`
	// Value is the answer this prompt expects, when there is exactly one. The
	// dialog's field is PRE-FILLED with it, so confirming is taking the item
	// instead of typing over a placeholder that cancels on a typo. Empty means
	// free text — a poll title, a password, an amount.
	Value string `json:"value,omitempty"`
}

// The vanilla sound keys a successful Result can ask the plugin to play. One
// shared vocabulary on purpose: the same KIND of moment always sounds the
// same, across every feature — the ear learns the server's language once.
//
// Restrained by design: sounds mark moments that involve a CHANGE the player
// caused (money moved, a vote registered, an item custody changed) — never
// navigation, which would be noise within the first minute.
const (
	// SoundApply is a custom look applied (the icon editor).
	SoundApply = "entity.player.levelup"
	// SoundReset is something undone back to a previous state (icon reset,
	// reset-all).
	SoundReset = "entity.item.break"
	// SoundVote is a vote registered in a poll.
	SoundVote = "entity.arrow.hit_player"
	// SoundCreate is something new the player brought into existence (a poll,
	// a listing on sale).
	SoundCreate = "block.note_block.chime"
	// SoundBuy is a purchase completed: the buyer receives the goods.
	SoundBuy = "entity.experience_orb.pickup"
	// SoundCoin is money credited to the balance (the daily reward).
	SoundCoin = "block.note_block.bell"
	// SoundSell is custody accepted: an item left the hand into the shop's
	// custody (a deposit on the bench).
	SoundSell = "block.anvil.use"
	// SoundTake is custody released: an item came back from the shop or the
	// chest into the player's hand.
	SoundTake = "entity.item.pickup"
)

// SplitPromptID separates the prompt handler name from the row id it carries.
//
// A prompt asked about a ROW (`shop_buy:<listing id>`) needs the id when the
// answer arrives, and the API stores nothing between the question and the
// answer — that would be plugin state under another name. So the id travels in
// the prompt itself:
//
//	"shop_buy:list_ab12" → ("shop_buy", "list_ab12")
//	"shelf_price:shelf_1:unit" → ("shelf_price", "shelf_1:unit")
//	"shop_order_search"  → ("shop_order_search", "")
//
// Everything after the FIRST colon is the ref, so a ref may contain colons.
func SplitPromptID(id string) (name, ref string) {
	name, ref, found := strings.Cut(id, ":")
	if !found {
		return id, ""
	}
	return name, ref
}

// Player is who is looking at the menu. The UUID is the identity; the name is
// display only.
type Player struct {
	UUID string
	Name string
}

// Material is one entry of the item catalog the plugin sends for the Orders
// name search. Like the professions catalog, it lives in the plugin because
// Material only exists inside Paper: a copy here would age with every game
// version.
type Material struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// StatLine is one row of a player's ranking. The icon is a game material sent
// by the plugin: only Paper can map a mob name to a material.
type StatLine struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
	Icon  string `json:"icon"`
}

// Profession is one entry of the profession catalog the plugin sends.
//
// It travels from the plugin because the catalog's ICON is a Material and its XP
// sources are materials too — a copy here would age with every game version, and
// the plugin already owns that list.
type Profession struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
	// Rates is the profession's XP table: every activity and what it pays. The
	// miner earns 2 for stone and 5 for diamond, so one "base XP" number can no
	// longer describe a trade. The plugin resolves each value (default or the
	// admin's override) and sends the whole table.
	Rates []XpRate `json:"xp_rates"`
	// XP and XPActivity are the FIRST rate and its words. They stay for an older
	// API that only knows the single-rate shape; the renderer prefers Rates.
	XP         int    `json:"xp"`
	XPActivity string `json:"xp_activity"`
	// Trail is the two nodes a level unlocks, in level order. It travels with
	// the catalog and not with the player's state because a node is a RULE of
	// the profession: everyone at level 25 has the same one.
	Trail []Trait `json:"trail"`
}

// XpRate is one line of a profession's XP table: the activity in the player's
// words ("por carvão ou cobre") and the XP it pays.
type XpRate struct {
	Activity string `json:"activity"`
	XP       int    `json:"xp"`
}

// Trait is one node of a profession's trail: a level and what it unlocks.
//
// The description is a MECHANIC ("5% de chance de dobrar o minério"), not an
// abstract bonus: the old catalog's "chance de minério adicional" was a number
// nobody could feel, and with the city shop gone there is nowhere to cash it.
type Trait struct {
	ID          string `json:"id"`
	Level       int    `json:"level"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Icon        string `json:"icon"`
}

// ProfessionState is one player's progress: one profession and one trail.
//
// Empty ids mean "never chose": the API never invents a default, because
// choosing is a gesture and a default would charge a reset to change one's mind.
type ProfessionState struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`

	MainID         string `json:"main_id"`
	MainLevel      int    `json:"main_level"`
	MainXP         int    `json:"main_xp"`
	MainXPRequired int    `json:"main_xp_required"`
}

// Professions is the whole professions payload of one request: who is looking,
// what can be chosen, and (on the ranking screen) everybody else.
//
// One object and one query key, the same shape the voice snapshot uses: three
// flat keys would let a half-arrived payload claim a catalog it does not have.
type Professions struct {
	Self    ProfessionState   `json:"self"`
	Catalog []Profession      `json:"catalog"`
	Ranking []ProfessionState `json:"ranking"`
	// Cap is the server-wide level ceiling the admin set (0 = off). It rides
	// the same portrait because it is the plugin that owns the switch, and the
	// admin panel must show the CURRENT value, not a remembered one.
	Cap int `json:"cap"`
}

// Heart is one entry of the heart catalog the plugin sends.
//
// Like the profession catalog, it travels from the plugin because the icon is a
// Material and the effect description is generated from the SAME Heart record
// the engine executes — a copy here would describe an effect that no longer
// exists the first time the YAML changes.
//
// The strings arrive PLAIN (no color codes): the plugin strips the server's
// MiniMessage gradients so the menu can paint them with its own palette. The
// colors are the menu's language, not the config's.
type Heart struct {
	Kind   string   `json:"kind"`
	Name   string   `json:"name"`
	Icon   string   `json:"icon"`
	Hearts int      `json:"hearts"`
	Lore   []string `json:"lore"`
	// Passives are the "always on" lines; Cast is the single button; Actives are
	// the combat triggers. Three blocks, always in this order — the same order
	// the native collection used, so a player who knew it recognises the card.
	Passives []string `json:"passives"`
	Cast     []string `json:"cast"`
	Actives  []string `json:"actives"`
	// Acquire is how the heart is conquered ("Matar 3 golens de ferro"). It is
	// what makes a locked row useful instead of just grey.
	Acquire string `json:"acquire"`
	// Owner is who holds the heart right now ("" = it is in the world, waiting
	// to be found). The plugin is the only side that can read this: the API
	// never guesses ownership from the roster, which lists only online players.
	Owner     string `json:"owner,omitempty"`
	OwnerName string `json:"owner_name,omitempty"`
	// Chance is the drop fraction for an encounter (0,0005 = 1 in 2.000), 0 for
	// hearts obtained by craft or item. The census paints it as a percentage.
	Chance float64 `json:"chance,omitempty"`
}

// HeartOwner is one player on the online roster: who they are and what they
// carry. The roster is the only way the API can list players — it cannot read
// the world.
type HeartOwner struct {
	UUID    string   `json:"uuid"`
	Name    string   `json:"name"`
	Owned   []string `json:"owned"`
	BonusHP int      `json:"bonus_hp"`
	// Active and Sealed split Owned: only Active grants HP and effects. The
	// split travels from the plugin because the cap (and the seal deadline) is
	// the plugin's rule; the API only paints it.
	Active []string `json:"active"`
	Sealed []string `json:"sealed"`
}

// Hearts is the whole hearts payload of one request: the catalog, what the
// viewer owns, and the online roster the donation/admin screens list.
type Hearts struct {
	Catalog []Heart      `json:"catalog"`
	Owned   []string     `json:"owned"`
	BonusHP int          `json:"bonus_hp"`
	Roster  []HeartOwner `json:"roster"`
	// Active is what the viewer's cap lets them use; Sealed is the excess held
	// with a deadline. Cap is the player's active cap (0 = no cap).
	Active    []string `json:"active"`
	Sealed    []string `json:"sealed"`
	Cap       int      `json:"cap"`
	SealUntil string   `json:"seal_until"`
	// Transfers is how many owner changes each heart the viewer owns has
	// already gone through. The API paints "Trocas: 2/5" and refuses the sixth
	// here, before any command is emitted; the jar enforces the same limit.
	Transfers map[string]int `json:"transfers,omitempty"`
	// TradeMax is the limit the jar applies (0 = the jar is old and does not
	// know trades, so the API must not draw the market door).
	TradeMax int `json:"trade_max,omitempty"`
	// Trade is the handshake for selling a heart ON THE MARKET (no voucher):
	// only a jar that knows `hearts vender` sets it.
	Trade bool `json:"trade,omitempty"`
	// Release is the handshake for "abrir mão" (give the heart back to the
	// world). Separate from Trade because the two land in different jars.
	Release bool `json:"release,omitempty"`
}

// Pet is one pet in a player's collection, as reported by the FMM bridge.
// The API never owns the pet records: FMM stores them on the player and the
// plugin sends the portrait with every pets click.
type Pet struct {
	ID          string `json:"id"`
	Species     string `json:"species"`
	Model       string `json:"model"`
	Name        string `json:"name"`
	DisplayName string `json:"display_name"`
	Baby        bool   `json:"baby"`
	Equipped    bool   `json:"equipped"`
}

// PetSpecies is one species the FMM plugin knows how to spawn. Its name, model
// and icon come from the plugin; the price and availability live in Postgres.
type PetSpecies struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Model string `json:"model"`
	Icon  string `json:"icon"`
}

// PetOwner is one online player and the pets they carry, used by the admin
// screens to give or release pets.
type PetOwner struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
	Pets []Pet  `json:"pets"`
}

// Pets is the whole pets portrait of a request: whether the FMM bridge answered,
// what the viewer owns, which species exist and the online roster.
type Pets struct {
	Available bool         `json:"available"`
	Owned     []Pet        `json:"owned"`
	Catalog   []PetSpecies `json:"catalog"`
	Roster    []PetOwner   `json:"roster"`
}

// Stats is the player profile data, read from Paper by the plugin. It is never
// persisted: every request carries the numbers from that instant.
type Stats struct {
	PlaySeconds   int        `json:"play_seconds"`
	MobsKilled    int        `json:"mobs_killed"`
	BlocksMined   int        `json:"blocks_mined"`
	ItemsUsed     int        `json:"items_used"`
	Deaths        int        `json:"deaths"`
	DistanceCm    int        `json:"distance_cm"`
	PlayersKilled int        `json:"players_killed"`
	FishCaught    int        `json:"fish_caught"`
	TopMob        string     `json:"top_mob"`
	TopMobCount   int        `json:"top_mob_count"`
	TopBlock      string     `json:"top_block"`
	TopBlockCount int        `json:"top_block_count"`
	TopMobs       []StatLine `json:"mobs"`
	TopBlocks     []StatLine `json:"blocks"`
	TopItems      []StatLine `json:"items"`
}

// VoiceMember is one player inside a voice group.
type VoiceMember struct {
	Name string `json:"name"`
	UUID string `json:"uuid"`
}

// VoiceGroup is a group of the voice chat and who is in it.
//
// DVCID is the FRIENDLY integer id that the Discord bridge (`/dvc group
// list`) prints and `/dvc group join` accepts. Simple Voice Chat's own
// `/voicechat join` refuses any client without the mod (it checks
// `isCompatible`), so a Bedrock/DVC player can only join through the bridge —
// and the bridge only knows the friendly id. Zero means the DVC has no id for
// this group (or is absent): the API refuses instead of returning a command
// that cannot work.
type VoiceGroup struct {
	ID       string        `json:"id"`
	Name     string        `json:"name"`
	Type     string        `json:"type"`
	Password bool          `json:"password"`
	DVCID    int           `json:"dvcId"`
	Members  []VoiceMember `json:"members"`
}

// VoiceState is one player's voice snapshot. It lives in the voice plugin's
// memory, so it travels with each request and is never stored.
//
// Mod and Connected describe the PLAYER'S OWN CLIENT, read straight from Simple
// Voice Chat: `isInstalled()` is the mod being in the client, `isConnected()` is
// that mod having handshook with the voice server. They are what lets the screen
// recognise a player who already has audio, instead of offering a Discord bridge
// they do not need.
type VoiceState struct {
	Available bool         `json:"available"`
	DVC       bool         `json:"dvc"`
	Session   bool         `json:"session"`
	Mod       bool         `json:"mod"`
	Connected bool         `json:"connected"`
	Group     string       `json:"group"`
	Groups    []VoiceGroup `json:"groups"`
}

// GroupByID finds a group in the snapshot.
func (v VoiceState) GroupByID(id string) (VoiceGroup, bool) {
	for _, group := range v.Groups {
		if group.ID == id {
			return group, true
		}
	}
	return VoiceGroup{}, false
}

// MergeBySlot joins database items with derived ones; the DERIVED item wins the
// same slot, and the result is sorted by slot.
//
// The database stores the SLOT of a control, but its material, name and action
// depend on state (hide vs show, close vs reopen). The derived item is the
// correct version of that slot; without the swap the render would carry two
// items in one slot and the client would pick one at random — which is how
// "Reopen" once showed up on an open poll.
func MergeBySlot(base, extra []Item) []Item {
	bySlot := make(map[int]Item, len(base)+len(extra))
	for _, item := range base {
		bySlot[item.Slot] = item
	}
	for _, item := range extra {
		bySlot[item.Slot] = item
	}
	out := make([]Item, 0, len(bySlot))
	for _, item := range bySlot {
		out = append(out, item)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slot < out[j].Slot })
	return out
}

// ListColumns is how many columns of a chest row a list fills.
//
// Seven, and not nine: nine items touch both edges of the row, and a list whose
// last row has fewer leaves the glass on ONE side only — the row reads as
// shifted, which is exactly what "my profile looks crooked" was. Keeping two
// glass cells free (one at each edge) is what makes the block centred whatever
// its length.
const ListColumns = 7

// ListRows is how many content rows a chest of this size has: everything between
// the header row and the button row.
func ListRows(size int) int {
	if size < 27 {
		size = 27
	}
	rows := (size - 18) / 9
	if rows < 1 {
		rows = 1
	}
	return rows
}

// ListCapacity is the most items one page holds: the whole band.
func ListCapacity(size int) int { return ListRows(size) * ListColumns }

// ListSlots is where n items draw, in drawing order.
//
// The items are spread over as few rows as possible AND as evenly as possible:
// eight items become 4+4, not 7+1. Each row is centred on its own row, so the
// block never hugs an edge — a list that ends with one lonely item on the left
// is what read as "crooked" in the first place.
func ListSlots(size, n int) []int {
	capacity := ListCapacity(size)
	if n > capacity {
		n = capacity
	}
	if n < 1 {
		return nil
	}
	cols := ListColumns
	rows := (n + cols - 1) / cols
	perRow := make([]int, rows)
	base, extra := n/rows, n%rows
	for i := range perRow {
		perRow[i] = base
		if i < extra {
			perRow[i]++
		}
	}
	out := make([]int, 0, n)
	row := 0
	for _, count := range perRow {
		start := 9 + row*9
		for _, col := range spreadColumns(count) {
			out = append(out, start+col)
		}
		row++
	}
	return out
}

// spreadColumns is where count items sit inside one row, as column indexes.
//
// One glass at each edge and the rest SPREAD between them: four items land on
// columns 1, 3, 5 and 7, not packed into 2..5. Packing them left a wide glass
// margin on both sides and the block read as cramped in the middle; spreading
// keeps the promise "one free cell at each end" while the items breathe.
//
// A single item is the exception: it goes on the middle column, because a lone
// item pinned to one edge is not "spread", it is off-centre.
func spreadColumns(count int) []int {
	if count < 1 {
		return nil
	}
	if count == 1 {
		return []int{4}
	}
	if count > ListColumns {
		count = ListColumns
	}
	// First item on column 1, last on column 7, the rest evenly between them.
	span := ListColumns - 1
	out := make([]int, count)
	for i := 0; i < count; i++ {
		out[i] = 1 + (i*span*2+count-1)/(2*(count-1))
	}
	return out
}

// ListBand is the whole list band, in drawing order, ignoring how many items
// there are — for a screen that fills the band with glass and draws over it.
func ListBand(size int) []int {
	return ListSlots(size, ListCapacity(size))
}

// DefaultListSlots is the middle of a chest when the screen config does not say
// where to list.
func DefaultListSlots(size int) []int { return ListBand(size) }

// PageBounds slices n items into pages of perPage items and CLAMPS page into
// [1, pages]. The clamp is deliberate: a stale screen id ("shop:99" after
// the page shrank) must show the last real page, not an empty one —
// an empty page looks like the list vanished, which no player deserves to think.
func PageBounds(n, perPage, page int) (start, end, pages int) {
	if perPage < 1 {
		perPage = 1
	}
	pages = (n + perPage - 1) / perPage
	if pages < 1 {
		pages = 1
	}
	if page < 1 {
		page = 1
	}
	if page > pages {
		page = pages
	}
	start = (page - 1) * perPage
	end = start + perPage
	if end > n {
		end = n
	}
	return start, end, pages
}

// PageBand slices n items into pages and returns the slots each item of THIS
// page draws in, so the last row of a partial page is centred on its own row.
//
// `custom` is the screen's own band, honoured when the admin configured one;
// otherwise the centred default band of `size` is used.
func PageBand(custom []int, size, n, page int) (start, end, pages int, slots []int) {
	if len(custom) > 0 {
		start, end, pages = PageBounds(n, len(custom), page)
		return start, end, pages, custom[:end-start]
	}
	start, end, pages = PageBounds(n, ListCapacity(size), page)
	return start, end, pages, ListSlots(size, end-start)
}

// PageOf reads the page number a screen id carries in its slug. "3" is page 3;
// anything that is not a number (an empty slug, a uuid) is page 1 — the first
// page has no reason to write its own number.
func PageOf(slug string) int {
	n, err := strconv.Atoi(strings.TrimSpace(slug))
	if err != nil || n < 1 {
		return 1
	}
	return n
}

// The two pager slots, the same on every list screen: ‹ at 51 and › at 52. The
// seed draws glass there; the arrows are derived items drawn over it, so a list
// that fits in one page leaves glass instead of a dead button.
const (
	PagerPrevSlot = 51
	PagerNextSlot = 52
)

// Pager draws the page arrows for a list of `pages` pages currently showing
// `page`. The base is the key prefix (`shop`, `forbes`, `shop_orders`): the click
// resolves with the CURRENT page from the screen id and builds the next id, the
// same way the navigation works — no state stored anywhere.
func Pager(page, pages int, base string) []Item {
	return PagerAt(page, pages, base, PagerPrevSlot, PagerNextSlot)
}

// PagerAt is Pager with the two arrows placed by the caller. The arrow is the
// same control banner as the back button (mirrored for the next page), so every
// list speaks the same navigation language. The keys are the same, so the click
// resolution does not change.
func PagerAt(page, pages int, base string, prevSlot, nextSlot int) []Item {
	if pages <= 1 {
		return nil
	}
	var out []Item
	if page > 1 {
		out = append(out, Item{
			Slot:           prevSlot,
			Key:            base + ".page.prev",
			Material:       ControlBackMaterial,
			BannerPatterns: ControlBannerPatterns("pager.prev"),
			Name:           "&e&lPágina anterior",
			Lore:           []string{fmt.Sprintf("&7Página &f%d &7de &f%d&7.", page-1, pages)},
			Amount:         1,
		})
	}
	if page < pages {
		out = append(out, Item{
			Slot:           nextSlot,
			Key:            base + ".page.next",
			Material:       ControlBackMaterial,
			BannerPatterns: ControlBannerPatterns("pager.next"),
			Name:           "&e&lPróxima página",
			Lore:           []string{fmt.Sprintf("&7Página &f%d &7de &f%d&7.", page+1, pages)},
			Amount:         1,
		})
	}
	return out
}

// AddThousands groups digits the way Portuguese readers expect (5.561).
func AddThousands(n int) string {
	negative := n < 0
	if negative {
		n = -n
	}
	digits := strconv.Itoa(n)
	var out strings.Builder
	for i, digit := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			out.WriteByte('.')
		}
		out.WriteRune(digit)
	}
	if negative {
		return "-" + out.String()
	}
	return out.String()
}

// FormatPlayTime renders seconds as "12h 34m", "5m" or "0m". Minutes are the
// smallest unit on purpose: seconds in a profile are noise.
func FormatPlayTime(seconds int) string {
	if seconds <= 0 {
		return "0m"
	}
	total := seconds / 60
	days := total / (24 * 60)
	hours := (total % (24 * 60)) / 60
	minutes := total % 60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh", days, hours)
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, minutes)
	default:
		return fmt.Sprintf("%dm", minutes)
	}
}

// FormatDistance converts centimetres (Minecraft's native unit) into "12.3 km"
// or "345 m". "1.234.567 cm" would be faithful and useless.
func FormatDistance(cm int) string {
	if cm <= 0 {
		return "0 m"
	}
	meters := cm / 100
	if meters >= 1000 {
		return fmt.Sprintf("%.1f km", float64(meters)/1000)
	}
	return fmt.Sprintf("%d m", meters)
}

// FormatCountdown renders a duration as "3d 4h", "2h 15m" or "17m". Seconds of
// precision in a menu are noise.
func FormatCountdown(d time.Duration) string {
	if d <= 0 {
		return "0m"
	}
	total := int(d.Minutes())
	days := total / (24 * 60)
	hours := (total % (24 * 60)) / 60
	minutes := total % 60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh", days, hours)
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, minutes)
	default:
		return fmt.Sprintf("%dm", minutes)
	}
}

// StripColors removes `&x` pairs from database text. Used only in messages to
// the player (the plugin draws colour from `&` itself).
func StripColors(s string) string {
	var out strings.Builder
	out.Grow(len(s))
	for i := 0; i < len(s); i++ {
		if s[i] == '&' && i+1 < len(s) {
			i++
			continue
		}
		out.WriteByte(s[i])
	}
	return out.String()
}

// Brazil is the timezone dates are shown in. It is loaded once: the binary
// embeds tzdata (see main.go) because the image has none.
var Brazil = loadBrazil()

func loadBrazil() *time.Location {
	if location, err := time.LoadLocation("America/Sao_Paulo"); err == nil {
		return location
	}
	return time.UTC
}
