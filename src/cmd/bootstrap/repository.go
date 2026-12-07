package bootstrap

import (
	"gitlab.com/parknparcel/phoenix/src/app/repository"
	"go.uber.org/dig"
)

func NewRepository(container *dig.Container) *dig.Container {
	return ProvideAll(container,
		repository.NewUserRepository,
	)
}
