package router

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
	"github.com/oktopriima/phoenix/pkg/config"
	"github.com/oktopriima/phoenix/pkg/encryption"
	"github.com/oktopriima/phoenix/pkg/health"
	authHandler "github.com/oktopriima/phoenix/src/app/domain/http/auth"
	userHandler "github.com/oktopriima/phoenix/src/app/domain/http/user"
	"github.com/oktopriima/phoenix/src/app/entity/models"
	"github.com/oktopriima/phoenix/src/app/helper"
	"github.com/oktopriima/phoenix/src/app/modules/base/repo"
	"github.com/oktopriima/phoenix/src/app/usecase/auth"
	"github.com/oktopriima/phoenix/src/app/usecase/user"
	"github.com/oktopriima/phoenix/src/cmd/application/server"
	"github.com/oktopriima/thor/jwt"
)

type fakeUsers struct {
	users map[int64]*models.User
	err   error
}

func (f *fakeUsers) FindByID(_ context.Context, id int64) (*models.User, error) {
	if f.err != nil {
		return nil, f.err
	}
	if u, ok := f.users[id]; ok {
		return u, nil
	}
	return nil, repo.ErrNotFound
}

func (f *fakeUsers) FindByEmail(_ context.Context, email string) (*models.User, error) {
	if f.err != nil {
		return nil, f.err
	}
	for _, u := range f.users {
		if u.Email == email {
			return u, nil
		}
	}
	return nil, repo.ErrNotFound
}

var testSignatureKey = strings.Repeat("k", jwt.MinSignatureKeyLength)

func newToken(t *testing.T, key, audience string, opts ...jwt.Option) jwt.AccessToken {
	t.Helper()
	token, err := jwt.NewAccessToken(jwt.Request{SignatureKey: key, Issuer: "phoenix", Audience: audience}, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

type testServer struct {
	e     *echo.Echo
	users *fakeUsers
	token jwt.AccessToken
}

func newTestServer(t *testing.T) *testServer {
	t.Helper()

	var cfg config.AppConfig
	cfg.Log.Directory = t.TempDir()
	cfg.Log.Http = "http.log"
	cfg.HTTP.BodyLimit = "1M"

	users := &fakeUsers{users: map[int64]*models.User{
		7: {
			ID:       7,
			Name:     "Jane Doe",
			Email:    "jane@example.com",
			Password: helper.GeneratePassword("s3cret"),
		},
	}}
	token := newToken(t, testSignatureKey, "phoenix")
	enc, err := encryption.New(strings.Repeat("e", encryption.MinKeyLength))
	if err != nil {
		t.Fatal(err)
	}
	domain := RegisteredDomain{
		Auth: authHandler.NewHandler(auth.NewUsecase(users, token, enc)),
		User: userHandler.NewHandler(user.NewUsecase(users)),
	}

	e := server.NewEcho()
	if err := NewHttpRouter(e, cfg, health.New(time.Second), domain, token, enc); err != nil {
		t.Fatal(err)
	}
	return &testServer{e: e, users: users, token: token}
}

func (s *testServer) do(t *testing.T, method, path, body, bearer string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	if bearer != "" {
		req.Header.Set(echo.HeaderAuthorization, "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	s.e.ServeHTTP(rec, req)

	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s %s: invalid JSON %q", method, path, rec.Body.String())
	}
	return rec.Code, out
}

func (s *testServer) login(t *testing.T) string {
	t.Helper()
	code, body := s.do(t, http.MethodPost, "/api/v1/auth/login", `{"email":"jane@example.com","password":"s3cret"}`, "")
	if code != http.StatusOK {
		t.Fatalf("login: got %d %v", code, body)
	}
	return body["data"].(map[string]any)["access_token"].(string)
}

func TestLoginAndMe(t *testing.T) {
	s := newTestServer(t)
	token := s.login(t)

	code, body := s.do(t, http.MethodGet, "/api/v1/users/me", "", token)
	if code != http.StatusOK {
		t.Fatalf("me: got %d %v", code, body)
	}
	data := body["data"].(map[string]any)
	if data["email"] != "jane@example.com" || data["id"] != float64(7) {
		t.Fatalf("unexpected user: %v", data)
	}
	if _, leaked := data["password"]; leaked {
		t.Fatal("password hash must not be in the response")
	}
}

func TestLoginErrors(t *testing.T) {
	s := newTestServer(t)

	tests := []struct {
		name, body string
		code       int
		check      func(map[string]any) bool
	}{
		{"malformed JSON", `{"email":`, http.StatusBadRequest, nil},
		{"missing fields", `{}`, http.StatusUnprocessableEntity, func(b map[string]any) bool {
			errs, _ := b["errors"].(map[string]any)
			return errs["email"] == "required" && errs["password"] == "required"
		}},
		{"invalid email", `{"email":"nope","password":"x"}`, http.StatusUnprocessableEntity, func(b map[string]any) bool {
			errs, _ := b["errors"].(map[string]any)
			return errs["email"] == "email"
		}},
		{"wrong password", `{"email":"jane@example.com","password":"wrong"}`, http.StatusUnauthorized, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			code, body := s.do(t, http.MethodPost, "/api/v1/auth/login", tt.body, "")
			if code != tt.code || body["code"] != float64(tt.code) {
				t.Fatalf("got %d %v, want %d", code, body, tt.code)
			}
			if tt.check != nil && !tt.check(body) {
				t.Fatalf("unexpected body: %v", body)
			}
		})
	}
}

func TestLoginDatabaseFailureIsGeneric500(t *testing.T) {
	s := newTestServer(t)
	s.users.err = errors.New("dial tcp 10.0.0.1:3306: connection refused")
	code, body := s.do(t, http.MethodPost, "/api/v1/auth/login", `{"email":"jane@example.com","password":"s3cret"}`, "")
	if code != http.StatusInternalServerError || body["message"] != "internal server error" {
		t.Fatalf("got %d %v", code, body)
	}
}

func TestAuthMiddleware(t *testing.T) {
	s := newTestServer(t)

	ctx := context.Background()
	other := newToken(t, strings.Repeat("x", jwt.MinSignatureKeyLength), "phoenix")
	foreign, err := other.GenerateToken(ctx, jwt.Params{ID: "7"})
	if err != nil {
		t.Fatal(err)
	}
	wrongAud := newToken(t, testSignatureKey, "another-service")
	misaimed, err := wrongAud.GenerateToken(ctx, jwt.Params{ID: "7"})
	if err != nil {
		t.Fatal(err)
	}
	past := func() time.Time { return time.Now().Add(-2 * jwt.DefaultAccessDuration) }
	expired := newToken(t, testSignatureKey, "phoenix", jwt.WithClock(past))
	old, err := expired.GenerateToken(ctx, jwt.Params{ID: "7"})
	if err != nil {
		t.Fatal(err)
	}

	for name, bearer := range map[string]string{
		"no token":       "",
		"garbage token":  "not-a-jwt",
		"other signer":   foreign.GetStringToken(),
		"other audience": misaimed.GetStringToken(),
		"expired token":  old.GetStringToken(),
		"no uid claim":   s.mustToken(t, jwt.Params{ID: "7"}),
	} {
		t.Run(name, func(t *testing.T) {
			if code, body := s.do(t, http.MethodGet, "/api/v1/users/me", "", bearer); code != http.StatusUnauthorized {
				t.Fatalf("got %d %v, want 401", code, body)
			}
		})
	}
}

// mustToken signs a token with the server's own key, so only the claims decide the outcome.
func (s *testServer) mustToken(t *testing.T, p jwt.Params) string {
	t.Helper()
	resp, err := s.token.GenerateToken(context.Background(), p)
	if err != nil {
		t.Fatal(err)
	}
	return resp.GetStringToken()
}

func TestMeErrors(t *testing.T) {
	s := newTestServer(t)
	token := s.login(t)

	t.Run("user deleted after login is 404", func(t *testing.T) {
		delete(s.users.users, 7)
		if code, body := s.do(t, http.MethodGet, "/api/v1/users/me", "", token); code != http.StatusNotFound {
			t.Fatalf("got %d %v", code, body)
		}
	})

	t.Run("database failure is a generic 500", func(t *testing.T) {
		s.users.err = errors.New("dial tcp 10.0.0.1:3306: connection refused")
		code, body := s.do(t, http.MethodGet, "/api/v1/users/me", "", token)
		if code != http.StatusInternalServerError || body["message"] != "internal server error" {
			t.Fatalf("got %d %v", code, body)
		}
	})
}

func TestUnknownRouteIsJSON404(t *testing.T) {
	s := newTestServer(t)
	if code, body := s.do(t, http.MethodGet, "/api/v1/nope", "", ""); code != http.StatusNotFound || body["code"] != float64(404) {
		t.Fatalf("got %d %v", code, body)
	}
}

func TestHealth(t *testing.T) {
	s := newTestServer(t)
	for _, path := range []string{"/health", "/health/live"} {
		if code, body := s.do(t, http.MethodGet, path, "", ""); code != http.StatusOK || body["status"] != "ok" {
			t.Fatalf("%s: got %d %v", path, code, body)
		}
	}
}
