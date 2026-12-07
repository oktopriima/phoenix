package bootstrap

import (
	"errors"

	"github.com/oktopriima/thor/jwt"
	"gitlab.com/parknparcel/phoenix/pkg/config"
	"go.uber.org/dig"
)

func NewJWT(container *dig.Container) *dig.Container {
	return ProvideAll(container, func(cfg config.AppConfig) (jwt.AccessToken, error) {
		if cfg.Jwt.Key == "" {
			return nil, errors.New("JWT_KEY is empty")
		}
		return jwt.NewAccessToken(jwt.Request{
			SignatureKey: cfg.Jwt.Key,
			Issuer:       cfg.Jwt.Issuer,
			Audience:     cfg.Jwt.Audience,
		}, cfg.Jwt.Duration), nil
	})
}
