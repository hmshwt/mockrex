package ports

import (
	"context"
	"fmt"
	"github.com/hmshwt/mockrex/examples/mockapp/internal/entity"
)

type PlaceOrderUseCase struct {
	repo OrderRepo
}

func NewPlaceOrderUseCase(repo OrderRepo) *PlaceOrderUseCase {
	return &PlaceOrderUseCase{repo: repo}
}

type PlaceOrderInput struct {
	OrderID string `json:"order_id"`
	Amount  int64  `json:"amount"`
}

func (u *PlaceOrderUseCase) Execute(ctx context.Context, input PlaceOrderInput) (*entity.Order, error) {
	// Simple logic: create an order based on input
	order := &entity.Order{
		ID:     input.OrderID,
		Amount: input.Amount,
		Status: "pending",
	}

	_, err := u.repo.CreateOrder(ctx, order)
	if err != nil {
		return nil, fmt.Errorf("failed to create order: %w", err)
	}

	return order, nil
}
