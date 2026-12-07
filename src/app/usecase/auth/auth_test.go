package auth

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/oktopriima/thor/jwt"
	"gitlab.com/parknparcel/phoenix/src/app/entity/models"
	"gitlab.com/parknparcel/phoenix/src/app/helper"
	"gitlab.com/parknparcel/phoenix/src/app/modules/base/apperror"
	"gitlab.com/parknparcel/phoenix/src/app/modules/base/repo"
	"gitlab.com/parknparcel/phoenix/src/app/usecase/auth/dto"
)

type fakeUsers struct {
	byEmail map[string]*models.User
	err     error
}

func (f *fakeUsers) FindByID(context.Context, int64) (*models.User, error) {
	return nil, repo.ErrNotFound
}

func (f *fakeUsers) FindByEmail(_ context.Context, email string) (*models.User, error) {
	if f.err != nil {
		return nil, f.err
	}
	if u, ok := f.byEmail[email]; ok {
		return u, nil
	}
	return nil, repo.ErrNotFound
}

func newUsecase(users *fakeUsers) (Usecase, jwt.AccessToken) {
	token := jwt.NewAccessToken(jwt.Request{SignatureKey: "test-signature-key", Issuer: "phoenix"}, 60)
	return NewUsecase(users, token), token
}

func TestLogin(t *testing.T) {
	users := &fakeUsers{byEmail: map[string]*models.User{
		"jane@example.com": {ID: 42, Email: "jane@example.com", Password: helper.GeneratePassword("s3cret")},
	}}
	uc, token := newUsecase(users)

	t.Run("valid credentials return a token for the user", func(t *testing.T) {
		resp, err := uc.Login(context.Background(), dto.LoginRequest{Email: "jane@example.com", Password: "s3cret"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !token.Validate(resp.AccessToken) {
			t.Fatal("access token does not validate")
		}
		claims, err := jwt.Extract(resp.AccessToken, token.GetSignatureKey())
		if err != nil || claims.Id != "42" {
			t.Fatalf("token subject: got %+v, %v", claims, err)
		}
		if resp.TokenType != "Bearer" || resp.RefreshToken == "" || resp.ExpiredAt.IsZero() {
			t.Fatalf("incomplete response: %+v", resp)
		}
	})

	for name, req := range map[string]dto.LoginRequest{
		"wrong password": {Email: "jane@example.com", Password: "wrong"},
		"unknown email":  {Email: "nobody@example.com", Password: "s3cret"},
	} {
		t.Run(name+" is 401 with the same message", func(t *testing.T) {
			_, err := uc.Login(context.Background(), req)
			appErr, ok := apperror.As(err)
			if !ok || appErr.Code != http.StatusUnauthorized || appErr.Message != "invalid email or password" {
				t.Fatalf("got %v", err)
			}
		})
	}

	t.Run("database error is not an apperror", func(t *testing.T) {
		uc, _ := newUsecase(&fakeUsers{err: errors.New("connection refused")})
		_, err := uc.Login(context.Background(), dto.LoginRequest{Email: "jane@example.com", Password: "s3cret"})
		if err == nil {
			t.Fatal("expected error")
		}
		if _, ok := apperror.As(err); ok {
			t.Fatalf("a database failure must surface as a 500, got apperror %v", err)
		}
	})
}
