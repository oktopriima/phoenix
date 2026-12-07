package auth

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/oktopriima/thor/jwt"
	"gitlab.com/parknparcel/phoenix/src/app/helper"
	"gitlab.com/parknparcel/phoenix/src/app/modules/base/apperror"
	"gitlab.com/parknparcel/phoenix/src/app/modules/base/repo"
	"gitlab.com/parknparcel/phoenix/src/app/repository/contract"
	"gitlab.com/parknparcel/phoenix/src/app/usecase/auth/dto"
)

type Usecase interface {
	Login(ctx context.Context, req dto.LoginRequest) (dto.LoginResponse, error)
}

type usecase struct {
	users contract.UserContract
	token jwt.AccessToken
}

func NewUsecase(users contract.UserContract, token jwt.AccessToken) Usecase {
	return &usecase{users: users, token: token}
}

// errInvalidCredentials is the same for an unknown email and a wrong password,
// so the response doesn't reveal which emails are registered.
func errInvalidCredentials() error {
	return apperror.Unauthorized("invalid email or password")
}

func (u *usecase) Login(ctx context.Context, req dto.LoginRequest) (dto.LoginResponse, error) {
	user, err := u.users.FindByEmail(ctx, req.Email)
	if errors.Is(err, repo.ErrNotFound) {
		return dto.LoginResponse{}, errInvalidCredentials()
	}
	if err != nil {
		return dto.LoginResponse{}, fmt.Errorf("find user by email: %w", err)
	}

	if !helper.CheckPassword(req.Password, user.Password) {
		return dto.LoginResponse{}, errInvalidCredentials()
	}

	token, err := u.token.GenerateToken(jwt.Params{ID: strconv.FormatInt(user.ID, 10)})
	if err != nil {
		return dto.LoginResponse{}, fmt.Errorf("generate token: %w", err)
	}

	return dto.LoginResponse{
		AccessToken:  token.GetStringToken(),
		RefreshToken: token.GetStringRefreshToken(),
		TokenType:    "Bearer",
		ExpiredAt:    token.GetTimeExpiredAt(),
	}, nil
}
