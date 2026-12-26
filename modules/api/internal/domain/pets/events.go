package pets

import (
	"context"
	"time"

	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/cqrs"
	"github.com/giomartinsdev/nds-minecraft-server/modules/api/internal/shared/ui"
)

// DeliverCommand confirms the FMM grant after a charged pet purchase.
type DeliverCommand struct {
	PurchaseID string
}

// RefundCommand reverses a pending pet purchase when the grant failed.
type RefundCommand struct {
	PurchaseID string
}

// PurchaseRefunded is published after a refund commits so the wallet cache is
// dropped like on every other money movement.
type PurchaseRefunded struct {
	PurchaseID string
	PlayerUUID string
	Amount     int64
	At         time.Time
}

func (PurchaseRefunded) Name() string            { return "pets.purchase_refunded" }
func (e PurchaseRefunded) OccurredAt() time.Time { return e.At }

// PurchaseCharged is published after the wallet debit commits so the balance
// cache is dropped like on every other money movement.
type PurchaseCharged struct {
	PurchaseID string
	PlayerUUID string
	Amount     int64
	At         time.Time
}

func (PurchaseCharged) Name() string            { return "pets.purchase_charged" }
func (e PurchaseCharged) OccurredAt() time.Time { return e.At }

// Deliver confirms delivery. Idempotent: replaying the call answers ok.
func (m *Module) Deliver(ctx context.Context, command DeliverCommand) (cqrs.Outcome, error) {
	purchase, changed, err := m.repo.MarkDelivered(ctx, command.PurchaseID)
	if err == ErrPurchaseNotFound {
		return cqrs.Outcome{Result: ui.Result{
			OK: false, Message: "&cCompra de pet não encontrada.",
		}}, nil
	}
	if err != nil {
		return cqrs.Outcome{}, err
	}
	_ = purchase
	_ = changed
	return cqrs.Outcome{Result: ui.Result{OK: true}}, nil
}

// Refund credits the wallet back for a pending purchase. Idempotent.
func (m *Module) Refund(ctx context.Context, command RefundCommand) (cqrs.Outcome, error) {
	purchase, changed, err := m.repo.Refund(ctx, command.PurchaseID)
	if err == ErrPurchaseNotFound {
		return cqrs.Outcome{Result: ui.Result{
			OK: false, Message: "&cCompra de pet não encontrada.",
		}}, nil
	}
	if err != nil {
		return cqrs.Outcome{}, err
	}
	var events []cqrs.Event
	if changed {
		events = append(events, PurchaseRefunded{
			PurchaseID: purchase.ID,
			PlayerUUID: purchase.PlayerUUID,
			Amount:     purchase.Price,
			At:         time.Now(),
		})
	}
	return cqrs.Outcome{
		Result: ui.Result{
			OK:      true,
			Message: "&cCompra estornada: o valor voltou para a carteira.",
		},
		Events: events,
	}, nil
}
