package bootstrap

import (
	"gitlab.com/parknparcel/phoenix/src/app/usecase/auth"
	"gitlab.com/parknparcel/phoenix/src/app/usecase/user"
	"go.uber.org/dig"
)

func NewUsecase(container *dig.Container) *dig.Container {
	return ProvideAll(container,
		auth.NewUsecase,
		user.NewUsecase,
	)
}
