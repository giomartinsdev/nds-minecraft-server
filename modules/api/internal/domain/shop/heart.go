package shop

import (
	"context"
	"errors"
	"fmt"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/heartstore"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/domain/menu"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/errs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// A heart is advertised like an item and delivered like nothing at all: the
// seller keeps the possession until somebody buys it, and the purchase emits the
// line the hearts jar applies (`hearts vender <kind> <seller>`).
//
// ## Why the possession stays with the seller
//
// The alternative was an escrow (a market owner) and it costs more than it
// solves: the jar would need a fake owner, the admin grid would show it, and a
// release would have to distinguish "free" from "on sale". Instead the advert is
// a promise the API checks at purchase time: the seller must still be the owner
// and the heart must still have trades left.
//
// ## Why the listing carries the icon and the name
//
// The market screen must draw a heart even when the viewer's request carries no
// catalog (a click from another screen). The seller's draw the icon material and
// the plain name at listing time; the sprite comes from ui.HeartModel(kind), so
// the market and the collection always agree.

// HeartForSale is one possession the seller wants to advertise.
type HeartForSale struct {
	Kind       string
	Name       string
	Material   string
	Sprite     string
	SellerID   string
	SellerName string
	Price      int64
}

// ListHeart advertises a heart the seller still holds.
//
// Refusals are business answers: a heart already on sale, a heart that is no
// longer the seller's, a heart that spent its trades, or a price outside the
// ceiling. The caller turns the error into a sentence.
func (m *Module) ListHeart(ctx context.Context, heart HeartForSale) (Listing, error) {
	if heart.Price <= 0 || heart.Price > MaxUnitPrice {
		return Listing{}, ErrPriceOutOfRange
	}
	if heart.Kind == "" || heart.SellerID == "" {
		return Listing{}, errs.ErrNotFound
	}
	if _, live, err := m.repo.HeartListingOf(ctx, heart.SellerID, heart.Kind); err != nil {
		return Listing{}, err
	} else if live {
		return Listing{}, ErrAlreadyListed
	}
	// The durable mirror is the only side the API can read. A missing row is not
	// a refusal: the jar writes asynchronously, and a heart just conquered would
	// otherwise be unsellable for a few seconds. A shop with no mirror wired
	// (tests, a slim deploy) skips the check; the purchase still re-validates
	// inside its transaction.
	if m.hearts != nil {
		owner, found, err := m.hearts.OwnerOf(ctx, heart.Kind)
		if err != nil {
			return Listing{}, err
		}
		if found {
			if owner.Owner != heart.SellerID {
				return Listing{}, ErrHeartUnavailable
			}
			if owner.Transfers >= heartstore.MaxTransfers {
				return Listing{}, ErrHeartRetired
			}
		}
	}
	return m.repo.CreateListing(ctx, Listing{
		SellerID:  heart.SellerID,
		Seller:    heart.SellerName,
		Material:  materialOr(heart.Material),
		ItemName:  heart.Name,
		ItemData:  heart.Sprite,
		Qty:       1,
		UnitPrice: heart.Price,
		PriceMode: PriceUnit,
		HeartKind: heart.Kind,
	})
}

// HeartListingOf answers whether the seller already has this heart on sale.
// The donation flow uses it: a heart promised to the market must not be given
// away in the same breath.
func (m *Module) HeartListingOf(ctx context.Context, sellerUUID, kind string) (Listing, bool, error) {
	return m.repo.HeartListingOf(ctx, sellerUUID, kind)
}

// ErrPriceOutOfRange is a price the market refuses: zero would give the heart
// away and above the ceiling would overflow the sale arithmetic.
var ErrPriceOutOfRange = errors.New("price out of range")

// ErrAlreadyListed means the heart is already on sale by the same owner.
var ErrAlreadyListed = errors.New("heart already listed")

// HeartRefusal turns a ListHeart error into the sentence the player reads.
func HeartRefusal(err error) (string, bool) {
	switch {
	case errors.Is(err, ErrPriceOutOfRange):
		return fmt.Sprintf("&cPreço inválido. Digite de &f1&c a &f%s&c NDSC.",
			ui.AddThousands(int(MaxUnitPrice))), true
	case errors.Is(err, ErrHeartUnavailable):
		return "&cEsse coração não está mais com você.", true
	case errors.Is(err, ErrHeartRetired):
		return fmt.Sprintf("&cEsse coração já trocou de dono &f%d&c vezes: "+
			"agora só resta abrir mão dele. &7Ao voltar ao pool, o contador zera.",
			heartstore.MaxTransfers), true
	case errors.Is(err, ErrAlreadyListed):
		return "&cEsse coração já está anunciado na loja.", true
	}
	return "", false
}

/* ------------------------------------------------------------ price prompt */

// openHeartPricePrompt answers the click on "Vender na loja" with a prompt for
// the price. The heart kind travels in the prompt id (`hearts_price:<kind>`);
// the typed answer is handled by answerHeartPrice.
func (m *Module) openHeartPricePrompt(_ context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	kind := action.Ref
	if kind == "" {
		return refused("&cEsse coração não está mais no catálogo. Nada foi anunciado."), nil, nil
	}
	name := kind
	if heart, found := heartOf(req.Hearts.Catalog, kind); found {
		name = heart.Name
	}
	return ui.Result{
		OK: true,
		Prompt: &ui.Prompt{
			ID:    PromptHeartPrice + ":" + kind,
			Title: "Preço em NDSC",
			Text: fmt.Sprintf(
				"&dDigite o preço em NDSC para anunciar %s (1 a %s).",
				ui.StripColors(name), ui.AddThousands(int(MaxUnitPrice))),
		},
	}, nil, nil
}

// answerHeartPrice creates the heart advert from the price typed in the prompt.
func (m *Module) answerHeartPrice(ctx context.Context, req menu.Request, action ui.Action) (ui.Result, []cqrs.Event, error) {
	kind := action.Ref
	if kind == "" {
		return refused("&cEsse coração saiu do catálogo. Nada foi anunciado."), nil, nil
	}
	price, ok := parseQuantity(action.Text)
	if !ok {
		return refused(fmt.Sprintf(
			"&cDigite um preço válido em NDSC (1 a %s).",
			ui.AddThousands(int(MaxUnitPrice)))), nil, nil
	}
	heart, found := heartOf(req.Hearts.Catalog, kind)
	if !found {
		return refused("&cEsse coração saiu do catálogo. Nada foi anunciado."), nil, nil
	}
	// The portrait is the plugin's word: it says the viewer owns this heart and
	// how many trades it already went through. Check both HERE so a stale prompt
	// does not create an advert the jar would have to refuse at purchase time.
	if !contains(req.Hearts.Owned, kind) {
		return refused("&cEsse coração não está mais com você."), nil, nil
	}
	if max := req.Hearts.TradeMax; max > 0 && req.Hearts.Transfers[kind] >= max {
		return refused(fmt.Sprintf("&cEsse coração já trocou de dono &f%d&c vezes: "+
				"agora só resta abrir mão dele. &7Ao voltar ao pool, o contador zera.", max)),
			nil, nil
	}
	listing, err := m.ListHeart(ctx, HeartForSale{
		Kind:       kind,
		Name:       heart.Name,
		Material:   heart.Icon,
		Sprite:     ui.HeartModel(kind),
		SellerID:   req.Player.UUID,
		SellerName: req.Player.Name,
		Price:      int64(price),
	})
	if msg, business := HeartRefusal(err); business {
		return refused(msg), nil, nil
	}
	if err != nil {
		return ui.Result{}, nil, err
	}
	rendered, err := req.Render(ctx, "hearts_transfer:"+kind)
	if err != nil {
		return ui.Result{}, nil, err
	}
	return ui.Result{
		OK: true,
		Message: fmt.Sprintf("&aAnúncio criado: &f%s&a na loja por &f%s NDSC&a.",
			ui.StripColors(listing.ItemName), ui.AddThousands(int(listing.UnitPrice))),
		Sound: ui.SoundCreate,
		Open:  &rendered,
	}, []cqrs.Event{ListingCreated{
		ListingID: listing.ID,
		SellerID:  listing.SellerID,
		Seller:    listing.Seller,
		ItemName:  listing.ItemName,
		Qty:       listing.Qty,
		UnitPrice: listing.UnitPrice,
		At:        m.now(),
	}}, nil
}

// heartOf finds one heart in the catalog the request carried.
func heartOf(catalog []ui.Heart, kind string) (ui.Heart, bool) {
	for _, heart := range catalog {
		if heart.Kind == kind {
			return heart, true
		}
	}
	return ui.Heart{}, false
}

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}
