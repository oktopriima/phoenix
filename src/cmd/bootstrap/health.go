package bootstrap

import (
	"context"
	"time"

	"github.com/redis/go-redis/v9"
	"gitlab.com/parknparcel/phoenix/pkg/config"
	"gitlab.com/parknparcel/phoenix/pkg/health"
	"go.uber.org/dig"
	"gorm.io/gorm"
)

// healthCheckTimeout bounds each dependency check so a hanging dependency
// cannot make the health endpoint itself time out.
const healthCheckTimeout = 2 * time.Second

func NewHealth(container *dig.Container) *dig.Container {
	return ProvideAll(container, func(cfg config.AppConfig, db *gorm.DB, rds *redis.Client) *health.Registry {
		h := health.New(healthCheckTimeout)

		h.AddCheck(cfg.Database.Server, func(ctx context.Context) error {
			sqlDB, err := db.DB()
			if err != nil {
				return err
			}
			return sqlDB.PingContext(ctx)
		})
		if rds != nil {
			h.AddCheck("redis", func(ctx context.Context) error {
				return rds.Ping(ctx).Err()
			})
		}

		return h
	})
}
