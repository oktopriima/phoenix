package bootstrap

import (
	"github.com/oktopriima/phoenix/pkg/cache"
	"github.com/oktopriima/phoenix/pkg/database"
	"go.uber.org/dig"
)

// NewDatabase provides *gorm.DB and *redis.Client. The Redis client is nil when REDIS_ADDRESS is empty.
func NewDatabase(container *dig.Container) *dig.Container {
	return ProvideAll(container,
		database.Open,
		cache.Open,
	)
}
