package bootstrap

import (
	"strings"
	"testing"

	"github.com/oktopriima/thor/jwt"

	"github.com/redis/go-redis/v9"
	"gitlab.com/parknparcel/phoenix/pkg/health"
	"gitlab.com/parknparcel/phoenix/src/cmd/application/router"
	"go.uber.org/dig"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

// TestEveryDependencyIsRegistered builds the whole router through dig, so a constructor
// that is missing from bootstrap fails here instead of at startup in Kubernetes.
func TestEveryDependencyIsRegistered(t *testing.T) {
	t.Setenv("CONFIG_PATH", t.TempDir()) // no .env file
	t.Setenv("JWT_KEY", "test-key")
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
