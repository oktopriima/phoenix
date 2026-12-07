package bootstrap

import (
	authHandler "gitlab.com/parknparcel/phoenix/src/app/domain/http/auth"
	userHandler "gitlab.com/parknparcel/phoenix/src/app/domain/http/user"
	"go.uber.org/dig"
)

func NewDomain(container *dig.Container) *dig.Container {
	return ProvideAll(container,
		authHandler.NewHandler,
		userHandler.NewHandler,
	)
}
