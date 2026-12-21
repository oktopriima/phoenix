package auth

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/oktopriima/phoenix/pkg/encryption"
	"github.com/oktopriima/phoenix/src/app/helper"
	"github.com/oktopriima/phoenix/src/app/modules/base/apperror"
	"github.com/oktopriima/phoenix/src/app/modules/base/repo"
	"github.com/oktopriima/phoenix/src/app/repository/contract"
	"github.com/oktopriima/phoenix/src/app/usecase/auth/dto"
	"github.com/oktopriima/thor/jwt"
)

type Usecase interface {
	Login(ctx context.Context, req dto.LoginRequest) (dto.LoginResponse, error)
}

type usecase struct {
	users contract.UserContract
	token jwt.AccessToken
	enc   *encryption.Encryptor
}

func NewUsecase(
	users contract.UserContract,
	token jwt.AccessToken,
	enc *encryption.Encryptor,
) Usecase {
	return &usecase{
		users: users,
		token: token,
		enc:   enc,
	}
}

// errInvalidCredentials is the same for an unknown email and a wrong password,
// so the response doesn't reveal which emails are registered.
func errInvalidCredentials() error {
	return apperror.Unauthorized("invalid email or password")
}

func (u *usecase) Login(ctx context.Context, req dto.LoginRequest) (dto.LoginResponse, error) {
	user, err := u.users.FindByEmail(ctx, req.Email)
	if errors.Is(err, repo.ErrNotFound) {
		return nil, errInvalidCredentials()
	}

	if err != nil {
		return nil, fmt.Errorf("find user by email: %w", err)
	}

	if !helper.CheckPassword(req.Password, user.Password) {
		return nil, errInvalidCredentials()
	}

	encID, err := u.enc.Encrypt(strconv.FormatInt(user.ID, 10))
	if err != nil {
		return nil, fmt.Errorf("encrypt user id: %w", err)
	}

	token, err := u.token.GenerateToken(
		ctx,
		jwt.Params{
			ID: strconv.FormatInt(user.ID, 10),
			Obj: map[string]string{
				"uid": encID,
			},
		},
	)

	if err != nil {
		return nil, fmt.Errorf("generate token: %w", err)
	}

	return dto.NewLoginResponse(
		token.GetStringToken(),
		token.GetStringRefreshToken(),
		token.GetTimeExpiredAt(),
	), nil
}
