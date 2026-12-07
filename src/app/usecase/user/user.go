package user

import (
	"context"
	"errors"
	"fmt"

	"gitlab.com/parknparcel/phoenix/src/app/modules/base/apperror"
	"gitlab.com/parknparcel/phoenix/src/app/modules/base/repo"
	"gitlab.com/parknparcel/phoenix/src/app/repository/contract"
	"gitlab.com/parknparcel/phoenix/src/app/usecase/user/dto"
)

type Usecase interface {
	FindByID(ctx context.Context, id int64) (dto.UserResponse, error)
}

type usecase struct {
	users contract.UserContract
}

func NewUsecase(users contract.UserContract) Usecase {
	return &usecase{users: users}
}

func (u *usecase) FindByID(ctx context.Context, id int64) (dto.UserResponse, error) {
	user, err := u.users.FindByID(ctx, id)
	if errors.Is(err, repo.ErrNotFound) {
		return dto.UserResponse{}, apperror.NotFound("user not found")
	}
	if err != nil {
		return dto.UserResponse{}, fmt.Errorf("find user %d: %w", id, err)
	}
	return dto.NewUserResponse(user), nil
}
