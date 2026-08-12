package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	httpapi "github.com/drdofx/voca-ewallet/internal/adapters/http"
	mysqladapter "github.com/drdofx/voca-ewallet/internal/adapters/mysql"
	application "github.com/drdofx/voca-ewallet/internal/application/wallet"
	"github.com/drdofx/voca-ewallet/internal/platform/config"
	"github.com/drdofx/voca-ewallet/internal/platform/logging"
	"github.com/drdofx/voca-ewallet/internal/platform/server"
	"github.com/gofiber/fiber/v3"
	"github.com/google/uuid"
	"go.uber.org/zap"
)

func main() {
	configuration, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "configuration error: %v\n", err)
		os.Exit(1)
	}

	logger, err := logging.New(configuration.Environment, configuration.LogLevel)
	if err != nil {
		fmt.Fprintf(os.Stderr, "logger error: %v\n", err)
		os.Exit(1)
	}
	defer func() {
		_ = logger.Sync()
	}()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := mysqladapter.NewDB(ctx, configuration)
	if err != nil {
		logger.Fatal("open database", zap.Error(err))
	}
	defer db.Close()

	repositories := mysqladapter.NewRepositorySet(db)
	transactor := mysqladapter.NewTransactor(db, 3, configuration.TransactionTimeout, logger)
	newID := uuid.NewString
	now := time.Now
	executor := application.NewMutationExecutor(transactor, newID, now)
	services := application.NewServices(
		application.NewCreateWallet(executor, newID, now),
		application.NewTopUp(executor, newID, now),
		application.NewPay(executor, newID, now),
		application.NewTransfer(executor, newID, now),
		application.NewSuspendWallet(executor, now),
		application.NewUnsuspendWallet(executor, now),
		application.NewGetWallet(repositories.Wallets()),
		application.NewListLedger(repositories.Wallets(), repositories.Ledger()),
	)

	app := fiber.New(server.FiberConfig(configuration))
	app.Use(httpapi.RequestID(), httpapi.AccessLog(logger), httpapi.Recovery(logger))
	httpapi.RegisterHealth(app, db, configuration.TransactionTimeout)
	httpapi.RegisterRoutes(app, httpapi.NewHandlers(services))
	logger.Info("starting HTTP server", zap.String("address", configuration.HTTPAddress))
	if err := server.Run(ctx, app, configuration, logger); err != nil {
		logger.Fatal("HTTP server stopped", zap.Error(err))
	}
}
