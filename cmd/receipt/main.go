package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/jurgisjaska/binbogami/internal"
	"github.com/jurgisjaska/binbogami/internal/api"
	mw "github.com/jurgisjaska/binbogami/internal/api/middleware"
	"github.com/jurgisjaska/binbogami/internal/api/openapi"
	"github.com/jurgisjaska/binbogami/internal/api/token"
	"github.com/jurgisjaska/binbogami/internal/database/user"
	"github.com/jurgisjaska/binbogami/internal/handlers/v1/receipt"
	"github.com/jurgisjaska/binbogami/internal/queue"
	audithandler "github.com/jurgisjaska/binbogami/internal/service/log"
	"github.com/jurgisjaska/binbogami/internal/service/storage"
	echojwt "github.com/labstack/echo-jwt/v5"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

// Receipt service handles receipt image and PDF uploads,
// stores files in S3-compatible storage, and enqueues worker tasks.

func main() {
	log.Println("starting receipt service")

	config, err := internal.CreateConfig()
	if err != nil {
		log.Fatalln("configuration load failure")
	}

	logger := slog.New(audithandler.CreateLoki(config.Loki))
	logger = logger.With("service", "_").WithGroup(audithandler.GroupSystem)
	slog.SetDefault(logger)
	slog.Info("starting receipt service")
	defer slog.Warn("stopping receipt service")

	auditlog := slog.New(audithandler.CreateLoki(config.Loki))
	auditlog = auditlog.With("service", "receipt").WithGroup(audithandler.GroupAudit)

	database, err := internal.ConnectDatabase(config.Database)
	if err != nil {
		slog.Error("database connection failure", "error", err, "group", "system")
		log.Fatalln("database connection failure")
	}
	defer func() { _ = database.Close() }()

	s3Storage := storage.CreateS3(config.Storage, auditlog)
	bucketCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := s3Storage.EnsureBucket(bucketCtx); err != nil {
		slog.Error("storage bucket initialization failure", "error", err, "bucket", config.Storage.Bucket)
	}
	cancel()

	queueClient := queue.CreateClient(config.Redis, auditlog)
	defer func() { _ = queueClient.Close() }()

	e := echo.New()
	e.Use(middleware.RequestLogger())
	e.Use(middleware.RateLimiter(middleware.NewRateLimiterMemoryStore(20)))
	e.HTTPErrorHandler = api.CustomHTTPErrorHandler
	e.Validator = &api.Validator{Validator: validator.New()}

	// @todo if this ever goes to production it needs to have proper values!
	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins:  []string{"*"},
		AllowHeaders:  []string{"*"},
		ExposeHeaders: []string{echo.HeaderContentDisposition, echo.HeaderContentLength},
	}))

	g := e.Group("/v1")
	g.Use(echojwt.WithConfig(token.CreateJWTConfig(config.Secret)))

	r := user.CreateUser(database)
	g.Use(mw.UserActive(r))

	receipt.CreateReceipt(g, database, s3Storage, queueClient, auditlog)

	if err := openapi.Register(e, openapi.Receipt); err != nil {
		slog.Error("openapi registration failure", "error", err, "group", "system")
		log.Fatalln("openapi registration failure")
	}

	if err := e.Start(fmt.Sprintf(":%d", config.Receipt.Port)); err != nil {
		e.Logger.Error("failed to start server", "error", err)
	}
}
