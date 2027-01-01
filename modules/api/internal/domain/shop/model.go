package shop

import (
	"fmt"
	"math"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// MaxStack is what fits one listing: three full stacks of 64. Anything larger
// is a typo (the player meant a price) and is refused before it reaches the
// database.
const MaxStack = 192

// Wallet is one player's money.
type Wallet struct {
	PlayerUUID string
	PlayerName string
	Balance    int64
}

// PricingMode is how an announcement charges: per unit, or once for the whole
// batch it holds.
//
// ## Why it is stored and not derived
//
// The seller types ONE number either way. 100 on a 64-unit row means "100 each"
// (6,400 in total) or "100 for everything" — the number alone cannot tell. It
// has to be written down at the moment the seller confirms, or the buyer's
// keypad would charge one of the two readings at random.
//
// ## Why `unit_price` holds both
//
// A second money column would be two truths to keep in sync. The mode says how
// to READ the price: `unit_price` is the price of one unit, or the price of the
// lot. Wholesale listings are only ever sold whole, so the lot price is also
// what one sale costs.
type PricingMode string

const (
	// PriceUnit is the default: the buyer chooses how many units.
	PriceUnit PricingMode = "unit"
	// PriceWholesale is one price for the entire batch: the buyer takes it all.
	PriceWholesale PricingMode = "wholesale"
)

// modeOf reads the column, defaulting to per-unit for anything unknown. A row
// written by an older version has no mode, and per-unit is the only reading that
// cannot oversell.
func modeOf(mode string) PricingMode {
	if PricingMode(mode) == PriceWholesale {
		return PriceWholesale
	}
	return PriceUnit
}

// Listing is one item for sale in custody.
type Listing struct {
	ID       string
	SellerID string
	Seller   string
	Material string
	ItemName string
	// ItemData is the opaque payload of ONE unit. The API never parses it.
	ItemData string
	Qty      int
	// UnitPrice is the price of one unit, or the price of the whole batch when
	// PriceMode is PriceWholesale. Read it through PriceFor, never raw.
	UnitPrice int64
	PriceMode PricingMode
	// HeartKind is the heart this listing represents, empty for an item.
	//
	// A heart is not an item and does not become one: the seller advertises the
	// POSSESSION, the buyer becomes the owner at the moment of the purchase (the
	// jar applies the transfer), and there is no voucher in between. When it is
	// set, `ItemData` carries the sprite the menu draws and `Qty` is always 1.
	HeartKind string
}

// IsHeart says whether the listing is a heart (possession) instead of an item
// (custody). The two flows differ in delivery and in refund, so callers ask the
// listing, never the screen.
func (l Listing) IsHeart() bool { return l.HeartKind != "" }

// SortMode is the order of a market list. A whitelist, because it travels in the
// screen id: the request says WHICH of these, never a SQL fragment.
type SortMode string

const (
	// SortNew is the entry order: what was announced last is on top.
	SortNew SortMode = "new"
	// SortCheap is the unit price, cheapest first.
	SortCheap SortMode = "cheap"
	// SortStock is the offer with the most units first.
	SortStock SortMode = "stock"
)

// sortOf reads the slug segment, defaulting to the newest-first order for
// anything unknown. An old menu, or a hand-typed id, cannot pick an arbitrary
// ORDER BY.
func sortOf(s string) SortMode {
	switch SortMode(s) {
	case SortCheap:
		return SortCheap
	case SortStock:
		return SortStock
	}
	return SortNew
}

// Group is one ITEM in the market, with every offer of it folded together.
//
// The identity is (Material, ItemName, ItemData), never the material alone: an
// enchanted STICK and a plain STICK are the same material and different items,
// and folding them would let a buyer compare a Sharpness V with a twig.
type Group struct {
	// ListingID is the NEWEST listing of the group. It is the drill-down key:
	// the group screen needs one row to resolve the identity, and a listing id
	// already is one — no hashing, no second index.
	ListingID string
	Material  string
	ItemName  string
	ItemData  string
	// HeartKind is set when this group is a heart. A heart has exactly one
	// offer, so the market can take the buyer straight to it instead of a
	// one-row list of offers.
	HeartKind string
	// Offers is how many sellers announced this item.
	Offers int
	// Units is the sum of every offer's quantity.
	Units int
	// MinPrice is the cheapest price per unit on the market for this item.
	MinPrice int64
}

// BenchRow is one live row of a seller's own bench. It is what "Minha loja"
// draws: the items waiting for a price next to the ones already for sale.
//
// The row id is the click key (`shelf.item.<id>`), resolved by the shelf module —
// shop only DRAWS the item, the shelf owns what the click does.
type BenchRow struct {
	ID       string
	Material string
	ItemName string
	// ItemData is the opaque payload of ONE unit, so the slot can draw the item
	// the seller actually deposited instead of just its material.
	ItemData string
	Qty      int
	// UnitPrice is nil while the row is not priced.
	UnitPrice *int64
	// PriceMode says how to read UnitPrice: per unit or for the whole row.
	PriceMode PricingMode
}

// Total is the price of the whole row, saturated at math.MaxInt64. Display only.
func (b BenchRow) Total() int64 {
	if b.UnitPrice == nil {
		return 0
	}
	if b.PriceMode == PriceWholesale {
		return *b.UnitPrice
	}
	if *b.UnitPrice > 0 && int64(b.Qty) > math.MaxInt64 / *b.UnitPrice {
		return math.MaxInt64
	}
	return int64(b.Qty) * *b.UnitPrice
}

// Seller is one row of the OLD market view: somebody with at least one listing.
type Seller struct {
	UUID     string
	Name     string
	Listings int
	Units    int
}

// Sale is a completed purchase.
type Sale struct {
	ID        string
	ListingID string
	SellerID  string
	Seller    string
	BuyerID   string
	Buyer     string
	Material  string
	ItemName  string
	ItemData  string
	Qty       int
	UnitPrice int64
	// PriceMode says how to read UnitPrice: per unit or for the whole batch.
	// The refund path needs it to put the item back into custody the way it was
	// announced.
	PriceMode PricingMode
	// Total is the PRICE OF THE LISTING (qty * unit_price), which is what the
	// buyer pays. The seller receives `Total - Tax`.
	Total int64
	// Tax is the share of the sale burned by the rate in force (5% by default,
	// adjustable by the admin). It leaves circulation: it is neither credited
	// to the seller nor stored anywhere as spendable money.
	Tax int64
	// HeartKind is the heart sold, empty for an item. A refund of a heart sale
	// gives the money back but does NOT put an item in custody: the heart never
	// left the seller.
	HeartKind string
}

// SaleTaxPercent is the tax in force on a fresh database: 5% of every sale
// leaves circulation. It is only the DEFAULT now — the admin can change it in
// game (`shop.tax_percent` in `ops.server_settings`), and a stored row wins. Each sale
// writes the tax it paid in `shop.sales.tax`, so changing this never rewrites a past
// sale's statement.
const SaleTaxPercent int64 = 5

// MaxSaleTaxPercent is the ceiling the admin panel accepts. 100% burns the
// whole sale (the seller gets nothing, which is legal but loud); more than that
// would charge the seller for selling.
const MaxSaleTaxPercent int64 = 100

// TaxOf is the tax of one sale at the given rate, rounded down. A 1 NDSC sale
// pays no tax: the floor keeps the rule from charging more than the sale on tiny
// amounts.
//
// The division happens FIRST so a total near math.MaxInt64 cannot overflow
// `total * percent`; `(total/100)*p + (total%100)*p/100` is the same floor
// without the intermediate product.
func TaxOf(total, percent int64) int64 {
	if total <= 0 || percent <= 0 {
		return 0
	}
	if percent > MaxSaleTaxPercent {
		percent = MaxSaleTaxPercent
	}
	return total/100*percent + total%100*percent/100
}

// BuyerPaid is what really left the buyer's wallet.
func (s Sale) BuyerPaid() int64 { return s.Total }

// IsHeart says whether the sale moved a possession instead of an item.
func (s Sale) IsHeart() bool { return s.HeartKind != "" }

// SellerGot is what really entered the seller's wallet.
func (s Sale) SellerGot() int64 { return s.Total - s.Tax }

// Total is the price of a whole listing, saturated at math.MaxInt64.
//
// A wholesale listing has ONE price for everything it holds: the seller typed
// the amount they want for the batch, so multiplying it by the quantity would
// charge 64 times what was asked.
func (l Listing) Total() int64 {
	if l.PriceMode == PriceWholesale {
		return l.UnitPrice
	}
	if l.UnitPrice > 0 && int64(l.Qty) > math.MaxInt64/l.UnitPrice {
		return math.MaxInt64
	}
	return int64(l.Qty) * l.UnitPrice
}

// PriceFor is what `qty` units of this listing cost. A wholesale listing is sold
// whole, so the answer is the lot price no matter what the caller asked for.
//
// It is the single place the mode is read for money: the service shows the
// number and the repository charges it, and two readers would drift.
func (l Listing) PriceFor(qty int) int64 {
	if l.PriceMode == PriceWholesale {
		return l.UnitPrice
	}
	if l.UnitPrice > 0 && int64(qty) > math.MaxInt64/l.UnitPrice {
		return math.MaxInt64
	}
	return int64(qty) * l.UnitPrice
}

// PriceLore is the price lines of a row in the lore, used by BOTH modules: the
// shelf draws the chest and the shop draws "Minha loja". It lives here because
// the shelf already imports shop for MaxStack/MaxUnitPrice, and the reverse
// import would be a cycle.
//
// A wholesale price is never written with "cada": that word is the whole
// difference between selling a batch for 100 and selling each unit for 100.
func PriceLore(price int64, mode PricingMode, qty int) []string {
	if mode == PriceWholesale {
		return []string{
			fmt.Sprintf("&7Preço: &f%s NDSC&7 pelo &festoque inteiro", ui.AddThousands(int(price))),
			fmt.Sprintf("&7Leva as &f%d&7 unidades de uma vez.", qty),
			"",
		}
	}
	total := int64(qty) * price
	if price > 0 && int64(qty) > math.MaxInt64/price {
		total = math.MaxInt64
	}
	return []string{
		fmt.Sprintf("&7Preço: &f%s NDSC&7 cada", ui.AddThousands(int(price))),
		fmt.Sprintf("&7Total: &f%s NDSC", ui.AddThousands(int(total))),
		"",
	}
}

// MaxUnitPrice is the ceiling of a unit price, in NDSCoins.
//
// It exists for a concrete failure, not for taste: the price is read as an
// int64, and `total = qty * price` overflows to a NEGATIVE number when the
// product does not fit. A negative total makes `balance >= total` true for every
// wallet, so a guarded debit would pass and mint coins. The database CHECK
// happened to refuse it; the API must refuse it first, before multiplying.
//
// One billion is far above anything a survival player trades and caps a 192-unit
// listing at 1.92e11, comfortably inside int64.
const MaxUnitPrice int64 = 1_000_000_000
