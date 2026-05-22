package ports

import (
	"context"

	"github.com/hmshwt/mockrex/examples/mockapp/internal/entity"
)

// UserRepo defines the interface for user repository operations.
// All types are exported, so this will use universal mock mode.
type UserRepo interface {
	GetUser(ctx context.Context, id string) (*entity.User, error)
	SaveUser(ctx context.Context, u *entity.User) error
	ListUsers(ctx context.Context) ([]*entity.User, error)
}
