package bootstrap

import (
	"errors"
	"strings"
	"testing"

	"github.com/oktopriima/thor/jwt"

	"github.com/oktopriima/phoenix/pkg/encryption"
	"github.com/oktopriima/phoenix/pkg/health"
	"github.com/oktopriima/phoenix/src/cmd/application/router"
	"github.com/redis/go-redis/v9"
	"go.uber.org/dig"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// TestEveryDependencyIsRegistered builds the whole router through dig, so a constructor
// that is missing from bootstrap fails here instead of at startup in Kubernetes.
func TestEveryDependencyIsRegistered(t *testing.T) {
	t.Setenv("CONFIG_PATH", t.TempDir()) // no .env file
	t.Setenv("JWT_KEY", strings.Repeat("k", jwt.MinSignatureKeyLength))
	t.Setenv("JWT_ISSUER", "phoenix")
	t.Setenv("JWT_AUDIENCE", "phoenix")
	t.Setenv("ENCRYPTION_KEY", strings.Repeat("e", encryption.MinKeyLength))
	t.Setenv("LOG_DIRECTORY", t.TempDir())
	t.Setenv("REDIS_ADDRESS", "") // Redis is optional

	c := build(func(c *dig.Container) *dig.Container {
		return ProvideAll(c,
			// a MySQL handle that never connects
			func() (*gorm.DB, error) {
				return gorm.Open(mysql.New(mysql.Config{DSN: "u:p@tcp(127.0.0.1:1)/db", SkipInitializeWithVersion: true}),
					&gorm.Config{DisableAutomaticPing: true})
			},
			func() *redis.Client { return nil },
		)
	})

	if err := c.Invoke(router.NewHttpRouter); err != nil {
		t.Fatalf("router could not be built: %v", dig.RootCause(err))
	}

	if err := c.Invoke(func(h *health.Registry) {
		r := h.Liveness()
		if !r.Healthy() {
			t.Fatalf("liveness: %+v", r)
		}
	}); err != nil {
		t.Fatal(err)
	}
}

func TestJWTKeyIsRequired(t *testing.T) {
	t.Setenv("CONFIG_PATH", t.TempDir())
	t.Setenv("JWT_KEY", "")

	c := NewJWT(NewConfig(dig.New()))
	err := c.Invoke(func(jwt.AccessToken) {})
	if err == nil || !strings.Contains(dig.RootCause(err).Error(), "JWT_KEY is empty") {
		t.Fatalf("expected a JWT_KEY error, got %v", err)
	}
}

func TestEncryptionKeyIsOnlyRequiredWhenUsed(t *testing.T) {
	t.Setenv("CONFIG_PATH", t.TempDir())
	t.Setenv("ENCRYPTION_KEY", "")

	c := NewEncryption(NewConfig(dig.New()))
	err := c.Invoke(func(*encryption.Encryptor) {})
	if err == nil || !strings.Contains(dig.RootCause(err).Error(), "ENCRYPTION_KEY is empty") {
		t.Fatalf("expected an ENCRYPTION_KEY error, got %v", err)
	}

	t.Setenv("ENCRYPTION_KEY", "short")
	err = NewEncryption(NewConfig(dig.New())).Invoke(func(*encryption.Encryptor) {})
	if !errors.Is(dig.RootCause(err), encryption.ErrKeyTooShort) {
		t.Fatalf("expected ErrKeyTooShort, got %v", err)
	}

	t.Setenv("ENCRYPTION_KEY", strings.Repeat("k", encryption.MinKeyLength))
	if err := NewEncryption(NewConfig(dig.New())).Invoke(func(e *encryption.Encryptor) {
		v, _ := e.Encrypt("hello")
		if got, err := e.Decrypt(v); err != nil || got != "hello" {
			t.Fatalf("round trip: %q, %v", got, err)
		}
	}); err != nil {
		t.Fatal(err)
	}
}
