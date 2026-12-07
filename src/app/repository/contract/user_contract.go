package contract

import (
	"context"

	"github.com/oktopriima/phoenix/src/app/entity/models"
)

// UserContract returns repo.ErrNotFound when no user matches.
type UserContract interface {
	FindByID(ctx context.Context, id int64) (*models.User, error)
	FindByEmail(ctx context.Context, email string) (*models.User, error)
}
