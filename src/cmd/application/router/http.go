package router

import (
	"io"
	"net/http"
	"os"
	"strings"

	"github.com/labstack/echo/v4"
	echoMiddleware "github.com/labstack/echo/v4/middleware"
	"github.com/oktopriima/phoenix/pkg/config"
	"github.com/oktopriima/phoenix/pkg/encryption"
	"github.com/oktopriima/phoenix/pkg/health"
	"github.com/oktopriima/phoenix/pkg/logger"
	"github.com/oktopriima/phoenix/src/app/modules/middleware"
	"github.com/oktopriima/thor/jwt"
)

// NewHttpRouter registers the global middleware, the health endpoints, and the API routes.
func NewHttpRouter(e *echo.Echo, cfg config.AppConfig, h *health.Registry, d RegisteredDomain, token jwt.AccessToken, enc *encryption.Encryptor) error {
	// the writer stays open for the lifetime of the process
	httpLog, err := logger.NewDailyWriter(cfg.Log.Directory, cfg.Log.Http)
	if err != nil {
		return err
	}
	out := io.MultiWriter(os.Stdout, httpLog)
	e.Logger.SetOutput(out)

	e.Use(echoMiddleware.Recover())
	e.Use(echoMiddleware.RequestID())
	// Access log, one JSON line per request. Bodies are never logged: they hold passwords and tokens.
	// Health probes are skipped: Kubernetes calls them every few seconds.
	e.Use(echoMiddleware.LoggerWithConfig(echoMiddleware.LoggerConfig{
		Skipper: isHealthRequest,
		Output:  out,
	}))
	e.Use(echoMiddleware.BodyLimit(cfg.HTTP.BodyLimit))
	e.Use(echoMiddleware.CORSWithConfig(echoMiddleware.CORSConfig{
		AllowOrigins: corsOrigins(cfg.HTTP.CorsOrigins),
	}))

	e.GET("/health", func(c echo.Context) error {
		return writeHealth(c, h.Readiness(c.Request().Context()))
	})
	e.GET("/health/live", func(c echo.Context) error {
		return writeHealth(c, h.Liveness())
	})

	v1 := e.Group("/api/v1")
	// Pass requireAuth to each protected route. Don't use v1.Group("", requireAuth) or v1.Use(requireAuth):
	// Echo then adds a catch-all route for the group, so unknown URLs answer 401 instead of 404.
	requireAuth := middleware.Auth(token, enc)

	// public
	v1.POST("/auth/login", d.Auth.Login)

	// authenticated
	v1.GET("/users/me", d.User.Me, requireAuth)

	return nil
}

func writeHealth(c echo.Context, report health.Report) error {
	status := http.StatusOK
	if !report.Healthy() {
		status = http.StatusServiceUnavailable
	}
	return c.JSON(status, report)
}

func isHealthRequest(c echo.Context) bool {
	return strings.HasPrefix(c.Request().URL.Path, "/health")
}

// corsOrigins splits HTTP_CORS_ORIGINS; empty means every origin.
func corsOrigins(raw string) []string {
	var origins []string
	for _, o := range strings.Split(raw, ",") {
		if o = strings.TrimSpace(o); o != "" {
			origins = append(origins, o)
		}
	}
	if len(origins) == 0 {
		return []string{"*"}
	}
	return origins
}
