package contract

import (
	"context"

	"gitlab.com/parknparcel/phoenix/src/app/entity/models"
)

// UserContract returns repo.ErrNotFound when no user matches.
type UserContract interface {
	FindByID(ctx context.Context, id int64) (*models.User, error)
	FindByEmail(ctx context.Context, email string) (*models.User, error)
}
