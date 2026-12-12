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
	userdb "github.com/jurgisjaska/binbogami/internal/database/user"
	"github.com/jurgisjaska/binbogami/internal/handlers/v1/user"
	audithandler "github.com/jurgisjaska/binbogami/internal/service/log"
	"github.com/jurgisjaska/binbogami/internal/service/mail"
	"github.com/jurgisjaska/binbogami/internal/service/storage"
	echojwt "github.com/labstack/echo-jwt/v5"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

// User service provides user management functionality,
// including listing and creating user accounts, managing invitations,
// showing and editing user profiles, managing profile pictures,
// and managing user configuration.

func main() {
	log.Println("starting user service")

	config, err := internal.CreateConfig()
	if err != nil {
		log.Fatalln("configuration load failure")
	}

	logger := slog.New(audithandler.CreateLoki(config.Loki))
	logger = logger.With("service", "_").WithGroup(audithandler.GroupSystem)
	slog.SetDefault(logger)
	slog.Info("starting user service")
	defer slog.Warn("stopping user service")

	auditlog := slog.New(audithandler.CreateLoki(config.Loki))
	auditlog = auditlog.With("service", "user").WithGroup(audithandler.GroupAudit)

	database, err := internal.ConnectDatabase(config.Database)
	if err != nil {
		slog.Error("database connection failure", "error", err, "group", "system")
		log.Fatalln("database connection failure")
	}
	defer func() { _ = database.Close() }()

	s3Storage := storage.CreateS3(config.Storage.WithBucket(config.Storage.UserBucket), auditlog)
	bucketCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := s3Storage.EnsureBucket(bucketCtx); err != nil {
		slog.Error("storage bucket initialization failure", "error", err, "bucket", config.Storage.UserBucket)
	}
	cancel()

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

	r := userdb.CreateUser(database)
	g.Use(mw.UserActive(r))

	mailer := mail.CreateMailer(config)
	user.CreateUser(g, database, s3Storage, mailer, config.Secret, auditlog)
	user.CreateInvitation(g, database, mailer, auditlog)
	user.CreateConfiguration(g, database)

	if err := openapi.Register(e, openapi.User); err != nil {
		slog.Error("openapi registration failure", "error", err, "group", "system")
		log.Fatalln("openapi registration failure")
	}

	if err := e.Start(fmt.Sprintf(":%d", config.User.Port)); err != nil {
		e.Logger.Error("failed to start server", "error", err)
	}
}
