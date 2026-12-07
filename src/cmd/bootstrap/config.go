package bootstrap

import (
	"gitlab.com/parknparcel/phoenix/pkg/config"
	"gitlab.com/parknparcel/phoenix/src/cmd/application/server"
	"go.uber.org/dig"
)

func NewConfig(container *dig.Container) *dig.Container {
	return ProvideAll(container,
		config.NewAppConfig,
		server.NewEcho,
		server.NewEchoInstance,
	)
}
