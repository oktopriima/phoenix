// Package repo is the base every repository embeds.
package repo

import (
	"context"
	"errors"

	"gorm.io/gorm"
)

// ErrNotFound is returned by repositories when no row matches, so usecases
// don't depend on GORM's error values.
var ErrNotFound = errors.New("record not found")

type Base struct {
	db *gorm.DB
}

func NewBase(db *gorm.DB) Base {
	return Base{db: db}
}

// DB returns the connection bound to ctx, so a cancelled request also cancels its queries.
func (b Base) DB(ctx context.Context) *gorm.DB {
	return b.db.WithContext(ctx)
}

// Translate turns gorm.ErrRecordNotFound into ErrNotFound and leaves other errors as they are.
func Translate(err error) error {
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return ErrNotFound
	}
	return err
}
