package bootstrap

import (
	"errors"
	"time"

	"github.com/oktopriima/phoenix/pkg/config"
	"github.com/oktopriima/thor/jwt"
	"go.uber.org/dig"
)

func NewJWT(container *dig.Container) *dig.Container {
	return ProvideAll(container, func(cfg config.AppConfig) (jwt.AccessToken, error) {
		if cfg.Jwt.Key == "" {
			return nil, errors.New("JWT_KEY is empty")
		}
		// Refresh tokens are kept in thor's in-memory store (the default), so they only
		// work on the instance that issued them.
		return jwt.NewAccessToken(jwt.Request{
			SignatureKey: cfg.Jwt.Key,
			Issuer:       cfg.Jwt.Issuer,
			Audience:     cfg.Jwt.Audience,
		}, jwt.WithAccessDuration(time.Duration(cfg.Jwt.Duration)*time.Second))
	})
}
