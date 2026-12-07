// Package cache opens the optional Redis connection.
package cache

import (
	"github.com/redis/go-redis/v9"
	"gitlab.com/parknparcel/phoenix/pkg/config"
)

// Open returns a Redis client, or nil when REDIS_ADDRESS is empty so the service can run without Redis.
// The connection is opened lazily on the first command; the readiness check pings it.
func Open(cfg config.AppConfig) *redis.Client {
	if cfg.Redis.Address == "" {
		return nil
	}

	return redis.NewClient(&redis.Options{
		Addr:     cfg.Redis.Address,
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.Database,
		PoolSize: cfg.Redis.PoolSize,
	})
}
