package bootstrap

import (
	authHandler "github.com/oktopriima/phoenix/src/app/domain/http/auth"
	userHandler "github.com/oktopriima/phoenix/src/app/domain/http/user"
	"go.uber.org/dig"
)

func NewDomain(container *dig.Container) *dig.Container {
	return ProvideAll(container,
		authHandler.NewHandler,
		userHandler.NewHandler,
	)
}
