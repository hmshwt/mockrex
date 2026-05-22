package ports

import (
	"context"

	"github.com/hmshwt/mockrex/examples/mockapp/internal/entity"
)

// orderID is an unexported type that forces typed mock mode.
type orderID struct {
	val string
}

// OrderRepo defines the interface for order repository operations.
// This uses an unexported type (orderID), so this will use typed mock mode.
type OrderRepo interface {
	GetOrder(ctx context.Context, id orderID) (*entity.Order, error)
	CreateOrder(ctx context.Context, o *entity.Order) (orderID, error)
}
