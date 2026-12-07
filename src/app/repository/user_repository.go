package repository

import (
	"context"

	"github.com/oktopriima/phoenix/src/app/entity/models"
	"github.com/oktopriima/phoenix/src/app/modules/base/repo"
	"github.com/oktopriima/phoenix/src/app/repository/contract"
	"gorm.io/gorm"
)

type userRepository struct {
	repo.Base
}

func NewUserRepository(db *gorm.DB) contract.UserContract {
	return &userRepository{Base: repo.NewBase(db)}
}

func (r *userRepository) FindByID(ctx context.Context, id int64) (*models.User, error) {
	var user models.User
	if err := r.DB(ctx).Where("id = ?", id).Take(&user).Error; err != nil {
		return nil, repo.Translate(err)
	}
	return &user, nil
}

func (r *userRepository) FindByEmail(ctx context.Context, email string) (*models.User, error) {
	var user models.User
	if err := r.DB(ctx).Where("email = ?", email).Take(&user).Error; err != nil {
		return nil, repo.Translate(err)
	}
	return &user, nil
}
