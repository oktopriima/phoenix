package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"

	"gitlab.com/parknparcel/phoenix/pkg/config"
	"gitlab.com/parknparcel/phoenix/pkg/database"
	"gitlab.com/parknparcel/phoenix/pkg/health"
	"gitlab.com/parknparcel/phoenix/pkg/logger"
	"gitlab.com/parknparcel/phoenix/src/cmd/application/router"
	"gitlab.com/parknparcel/phoenix/src/cmd/application/server"
	"gitlab.com/parknparcel/phoenix/src/cmd/bootstrap"
	"go.uber.org/dig"
	"gorm.io/gorm"
)

func main() {
	os.Exit(run())
}

// Run serves HTTP until SIGINT/SIGTERM arrives or the server fails, then shuts down gracefully.
// It returns the process exit code: 1 on failure, so Kubernetes restarts the pod.
func run() int {
	c := bootstrap.Bootstrap()

	var logFile *logger.DailyWriter
	if err := c.Invoke(func(cfg config.AppConfig) (err error) {
		logFile, err = logger.Setup(cfg.Log.Directory, cfg.Log.File)
		return err
	}); err != nil {
		log.Printf("startup failed: %v", dig.RootCause(err))
		return 1
	}

	defer func(logFile *logger.DailyWriter) {
		err := logFile.Close()
		if err != nil {
			log.Printf("failed to close log file: %v", err)
			return
		}
	}(logFile)

	// Building the router builds everything it depends on: database, JWT, repositories, usecases, handlers.
	if err := c.Invoke(router.NewHttpRouter); err != nil {
		log.Printf("startup failed: %v", dig.RootCause(err))
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	exitCode := 0
	err := c.Invoke(func(instance *server.EchoInstance, cfg config.AppConfig, h *health.Registry, db *gorm.DB) {
		go func() {
			<-ctx.Done()
			h.SetShuttingDown()
		}()

		log.Printf("%s listening on :%s (env=%s)", cfg.App.Name, cfg.App.Port, cfg.App.Env)
		if err := instance.Run(ctx); err != nil {
			log.Printf("http server failed: %v", err)
			exitCode = 1
		}

		if err := database.Close(db); err != nil {
			log.Printf("close database: %v", err)
		}
	})
	if err != nil {
		log.Printf("startup failed: %v", dig.RootCause(err))
		return 1
	}

	log.Println("Goodbye!")
	return exitCode
}
