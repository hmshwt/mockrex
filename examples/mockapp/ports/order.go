package ports


//go:generate mockrex
import (
	"context"

	"github.com/hmshwt/mockrex/examples/mockapp/entity"
)

// orderID is an unexported type that forces typed mock mode.
type orderID struct {
	Val string
}

// OrderRepo defines the interface for order repository operations.
type OrderRepo interface {
	GetOrder(ctx context.Context, id orderID) (*entity.Order, error)
	CreateOrder(ctx context.Context, o *entity.Order) (orderID, error)
}
