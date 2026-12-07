package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/labstack/echo/v4"
	"gitlab.com/parknparcel/phoenix/pkg/config"
	"gitlab.com/parknparcel/phoenix/src/app/modules/base/response"
)

const shutdownTimeout = 10 * time.Second

type EchoInstance struct {
	Router *echo.Echo
	Config config.AppConfig
}

// NewEcho builds the Echo instance: JSON errors in the response package's shape,
// struct validation through c.Validate, and server timeouts.
func NewEcho() *echo.Echo {
	e := echo.New()
	e.HideBanner = true
	e.HidePort = true
	e.Validator = NewValidator()
	e.HTTPErrorHandler = func(err error, c echo.Context) {
		if c.Response().Committed {
			return
		}
		_ = response.Error(c, err)
	}

	e.Server.ReadHeaderTimeout = 10 * time.Second
	e.Server.ReadTimeout = 30 * time.Second
	e.Server.WriteTimeout = 30 * time.Second
	e.Server.IdleTimeout = 120 * time.Second

	return e
}

func NewEchoInstance(e *echo.Echo, cfg config.AppConfig) *EchoInstance {
	return &EchoInstance{Router: e, Config: cfg}
}

// Run serves HTTP until ctx is cancelled, then gives in-flight requests up to
// shutdownTimeout to finish. It returns an error if the server cannot start
// (e.g. the port is taken) or does not shut down cleanly.
func (s *EchoInstance) Run(ctx context.Context) error {
	errCh := make(chan error, 1)
	go func() {
		errCh <- s.Router.Start(":" + s.Config.App.Port)
	}()

	select {
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := s.Router.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown http server: %w", err)
	}
	return nil
}

type CustomValidator struct {
	validator *validator.Validate
}

// NewValidator returns a validator that names fields by their json tag,
// so a 422 response says "email", not "Email".
func NewValidator() *CustomValidator {
	v := validator.New(validator.WithRequiredStructEnabled())
	v.RegisterTagNameFunc(func(f reflect.StructField) string {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if name == "-" {
			return ""
		}
		if name == "" {
			return f.Name
		}
		return name
	})
	return &CustomValidator{validator: v}
}

func (c *CustomValidator) Validate(i any) error {
	return c.validator.Struct(i)
}
