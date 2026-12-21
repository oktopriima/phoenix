package auth

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/oktopriima/phoenix/pkg/encryption"
	"github.com/oktopriima/phoenix/src/app/entity/models"
	"github.com/oktopriima/phoenix/src/app/helper"
	"github.com/oktopriima/phoenix/src/app/modules/base/apperror"
	"github.com/oktopriima/phoenix/src/app/modules/base/repo"
	"github.com/oktopriima/phoenix/src/app/usecase/auth/dto"
	"github.com/oktopriima/thor/jwt"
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

func newUsecase(t *testing.T, users *fakeUsers) (Usecase, jwt.AccessToken, *encryption.Encryptor) {
	t.Helper()
	token, err := jwt.NewAccessToken(jwt.Request{
		SignatureKey: strings.Repeat("k", jwt.MinSignatureKeyLength),
		Issuer:       "phoenix",
		Audience:     "phoenix",
	})
	if err != nil {
		t.Fatal(err)
	}
	enc, err := encryption.New(strings.Repeat("e", encryption.MinKeyLength))
	if err != nil {
		t.Fatal(err)
	}
	return NewUsecase(users, token, enc), token, enc
}

func TestLogin(t *testing.T) {
	users := &fakeUsers{byEmail: map[string]*models.User{
		"jane@example.com": {ID: 42, Email: "jane@example.com", Password: helper.GeneratePassword("s3cret")},
	}}
	uc, token, enc := newUsecase(t, users)

	t.Run("valid credentials return a token for the user", func(t *testing.T) {
		got, err := uc.Login(context.Background(), dto.LoginRequest{Email: "jane@example.com", Password: "s3cret"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		resp := got.GetObject()
		claims, err := token.Validate(resp.AccessToken)
		if err != nil {
			t.Fatalf("access token does not validate: %v", err)
		}
		if claims.Subject != "42" {
			t.Fatalf("token subject: got %q", claims.Subject)
		}
		var obj map[string]string
		if err := claims.DecodeObj(&obj); err != nil {
			t.Fatal(err)
		}
		if uid, err := enc.Decrypt(obj["uid"]); err != nil || uid != "42" {
			t.Fatalf("uid claim: got %q, %v", uid, err)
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
		uc, _, _ := newUsecase(t, &fakeUsers{err: errors.New("connection refused")})
		_, err := uc.Login(context.Background(), dto.LoginRequest{Email: "jane@example.com", Password: "s3cret"})
		if err == nil {
			t.Fatal("expected error")
		}
		if _, ok := apperror.As(err); ok {
			t.Fatalf("a database failure must surface as a 500, got apperror %v", err)
		}
	})
}
