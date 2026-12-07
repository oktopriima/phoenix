package router

import (
	"gitlab.com/parknparcel/phoenix/src/app/domain/http/auth"
	"gitlab.com/parknparcel/phoenix/src/app/domain/http/user"
	"go.uber.org/dig"
)

// RegisteredDomain is filled by dig: every exported field is resolved from the container.
// To add a handler, add a field here and register its constructor in src/cmd/bootstrap/domain.go.
type RegisteredDomain struct {
	dig.In

	Auth auth.Handler
	User user.Handler
}
