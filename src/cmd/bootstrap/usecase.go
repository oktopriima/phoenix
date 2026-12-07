package bootstrap

import (
	"github.com/oktopriima/phoenix/src/app/usecase/auth"
	"github.com/oktopriima/phoenix/src/app/usecase/user"
	"go.uber.org/dig"
)

func NewUsecase(container *dig.Container) *dig.Container {
	return ProvideAll(container,
		auth.NewUsecase,
		user.NewUsecase,
	)
}
