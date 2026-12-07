package bootstrap

import (
	"github.com/oktopriima/phoenix/pkg/config"
	"github.com/oktopriima/phoenix/src/cmd/application/server"
	"go.uber.org/dig"
)

func NewConfig(container *dig.Container) *dig.Container {
	return ProvideAll(container,
		config.NewAppConfig,
		server.NewEcho,
		server.NewEchoInstance,
	)
}
