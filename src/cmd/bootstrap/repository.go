package bootstrap

import (
	"github.com/oktopriima/phoenix/src/app/repository"
	"go.uber.org/dig"
)

func NewRepository(container *dig.Container) *dig.Container {
	return ProvideAll(container,
		repository.NewUserRepository,
	)
}
