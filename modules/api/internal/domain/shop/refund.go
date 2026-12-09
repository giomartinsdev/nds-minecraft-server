package shop

import (
	"context"
	"errors"
	"fmt"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/errs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// Refund is the command handler that reverses a sale whose delivery failed.
//
// It is the only path that touches money outside a click: the plugin reports it
// after the player is already gone. Every refusal is a sentence the plugin can
// log — a refund that cannot be paid is an operational fact ("the seller already
// spent the coins"), not a transport error.
func (m *Module) Refund(ctx context.Context, command RefundCommand) (cqrs.Outcome, error) {
	sale, refunded, err := m.repo.RefundSale(ctx, command.SaleID)
	switch {
	case errors.Is(err, errs.ErrNotFound):
		return cqrs.Outcome{Result: refused("&cEssa venda não existe.")}, nil
	case errors.Is(err, ErrInsufficientFunds):
		// The seller already spent the money. Nothing was undone: undoing half
		// would mint coins for the buyer and lose them for nobody.
		return cqrs.Outcome{Result: refused(fmt.Sprintf(
			"&cNão foi possível estornar: &f%s&c já não tem &f%s NDSC&c para devolver.",
			ui.StripColors(sale.Seller), ui.AddThousands(int(sale.SellerGot()))))}, nil
	case err != nil:
		return cqrs.Outcome{}, err
	}

	if !refunded {
		return cqrs.Outcome{Result: ui.Result{
			OK:      true,
			Message: "&7Essa venda já havia sido estornada.",
		}}, nil
	}

	return cqrs.Outcome{
		Result: ui.Result{
			OK: true,
			Message: fmt.Sprintf("&aVenda estornada: &f%s NDSC&a voltaram para &f%s&a e &f%dx %s&a voltaram para a loja.",
				ui.AddThousands(int(sale.BuyerPaid())), ui.StripColors(sale.Buyer),
				sale.Qty, ui.StripColors(sale.ItemName)),
		},
		Events: []cqrs.Event{SaleRefunded{
			SaleID:   sale.ID,
			BuyerID:  sale.BuyerID,
			Buyer:    sale.Buyer,
			SellerID: sale.SellerID,
			Seller:   sale.Seller,
			ItemName: sale.ItemName,
			Qty:      sale.Qty,
			Total:    sale.Total,
			Tax:      sale.Tax,
			At:       m.now(),
		}},
	}, nil
}

// Restore is the compensation of a removal whose delivery failed.
//
// The flow it belongs to: the owner clicked their own listing, the API took it
// out of custody and handed the payload to the plugin, and the plugin could not
// put it in the inventory. Money was never involved, so undoing it is one
// column — but it must be undone, because the item is the seller's and the
// plugin has nowhere to put it.
//
// Idempotent: a retried call finds the listing already back in custody and says
// so without changing anything.
func (m *Module) Restore(ctx context.Context, command RestoreCommand) (cqrs.Outcome, error) {
	listing, err := m.repo.RestoreListing(ctx, command.ListingID, command.CallerUUID)
	switch {
	case errors.Is(err, errs.ErrNotFound):
		return cqrs.Outcome{Result: refused("&cEsse anúncio não existe mais.")}, nil
	case errors.Is(err, ErrNotOwner):
		// The caller is not the seller. Put nothing back: a restore of somebody
		// else's listing would take an item out of one player's hands and hand
		// the listing to another.
		return cqrs.Outcome{Result: refused("&cEsse anúncio não é seu.")}, nil
	case err != nil:
		return cqrs.Outcome{}, err
	}
	return cqrs.Outcome{Result: ui.Result{
		OK: true,
		Message: fmt.Sprintf(
			"&eA mochila não tinha espaço: &f%dx %s&e voltaram para o seu anúncio.",
			listing.Qty, ui.StripColors(listing.ItemName)),
	}}, nil
}

// CancelListing trims a listing down to what the seller really handed over.
//
// The flow it belongs to: the price prompt created the listing from the payload
// the plugin sent, and then the plugin failed to remove the stack from the
// inventory — the player dropped it, stored it in a chest, or died during the
// round trip. Without this compensation the seller would keep the item AND the
// listing.
//
// `Taken` is what the plugin really removed, so the answer never destroys units
// that left the inventory and never invents units that stayed. Zero taken means
// the listing is removed.
func (m *Module) CancelListing(ctx context.Context, command CancelListingCommand) (cqrs.Outcome, error) {
	listing, err := m.repo.CancelListing(ctx, command.ListingID, command.CallerUUID, command.Taken)
	switch {
	case errors.Is(err, errs.ErrNotFound):
		return cqrs.Outcome{Result: refused("&cEsse anúncio não existe mais.")}, nil
	case errors.Is(err, ErrNotOwner):
		// The caller is not the seller. A cancel shrinks or deletes a listing,
		// so accepting it would let anyone destroy somebody else's item.
		return cqrs.Outcome{Result: refused("&cEsse anúncio não é seu.")}, nil
	case errors.Is(err, ErrTooManyUnits):
		// The report claims more units than the listing ever had. Refusing keeps
		// custody honest; the plugin's log carries the discrepancy for an
		// operator, and nothing was changed.
		return cqrs.Outcome{Result: refused(
			"&cO anúncio não pode ter mais unidades do que foi anunciado.")}, nil
	case errors.Is(err, ErrAlreadySold):
		// A buyer is holding units the seller never handed over. Cancelling
		// cannot fix that without taking an item from the buyer, so it refuses
		// and leaves a sentence an operator can act on.
		return cqrs.Outcome{Result: refused(
			"&cEsse anúncio já vendeu unidades que o vendedor não entregou. " +
				"Um administrador precisa resolver.")}, nil
	case err != nil:
		return cqrs.Outcome{}, err
	}

	if listing.Qty <= 0 {
		return cqrs.Outcome{Result: ui.Result{
			OK: true,
			Message: fmt.Sprintf(
				"&eO item não estava mais na mochila: o anúncio de &f%s&e foi cancelado.",
				ui.StripColors(listing.ItemName)),
		}}, nil
	}
	// `listing.Qty` is what is in custody NOW, after the trim — not what was in
	// the inventory when the plugin looked. Saying "só N estavam na mochila"
	// would state the wrong number whenever part of the listing had already
	// sold.
	return cqrs.Outcome{Result: ui.Result{
		OK: true,
		Message: fmt.Sprintf(
			"&eO anúncio foi ajustado: &f%dx %s&e %s na loja.",
			listing.Qty, ui.StripColors(listing.ItemName),
			plural(listing.Qty, "está", "estão")),
	}}, nil
}

// plural picks the singular or the plural form, so a one-unit listing does not
// read "1 unidades estão".
func plural(n int, singular, form string) string {
	if n == 1 {
		return singular
	}
	return form
}
