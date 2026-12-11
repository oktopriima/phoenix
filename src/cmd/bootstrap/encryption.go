package bootstrap

import (
	"errors"

	"github.com/oktopriima/phoenix/pkg/config"
	"github.com/oktopriima/phoenix/pkg/encryption"
	"go.uber.org/dig"
)

// NewEncryption provides *encryption.Encryptor. dig builds it only when a constructor asks for it,
// so ENCRYPTION_KEY is only required by services that use encryption.
func NewEncryption(container *dig.Container) *dig.Container {
	return ProvideAll(container, func(cfg config.AppConfig) (*encryption.Encryptor, error) {
		if cfg.Encryption.Key == "" {
			return nil, errors.New("ENCRYPTION_KEY is empty")
		}
		return encryption.New(cfg.Encryption.Key)
	})
}
