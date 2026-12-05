package main

import (
	"fmt"
	"log"
	"log/slog"

	"github.com/go-playground/validator/v10"
	"github.com/jurgisjaska/binbogami/internal"
	"github.com/jurgisjaska/binbogami/internal/api"
	"github.com/jurgisjaska/binbogami/internal/api/token"
	"github.com/jurgisjaska/binbogami/internal/handlers/v1/finance"
	"github.com/jurgisjaska/binbogami/internal/handlers/v1/user"
	echojwt "github.com/labstack/echo-jwt/v5"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

// Binbogami service serves the combined v1 HTTP API,
// exposing finance and user configuration endpoints.

func main() {
	config, err := internal.CreateConfig()
	if err != nil {
		log.Fatalln("configuration failure")
	}

	database, err := internal.ConnectDatabase(config.Database)
	if err != nil {
		log.Fatalln("database failure")
	}
	defer func() { _ = database.Close() }()

	e := echo.New()
	e.Use(middleware.RequestLogger())
	// @todo if this ever goes to production it needs to have proper values!
	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins: []string{"*"},
		AllowHeaders: []string{"*"},
	}))
	e.HTTPErrorHandler = api.CustomHTTPErrorHandler
	e.Validator = &api.Validator{Validator: validator.New()}

	// main API
	g := e.Group("/v1")
	g.Use(echojwt.WithConfig(token.CreateJWTConfig(config.Secret)))

	// user.CreateUser(g, database)
	user.CreateConfiguration(g, database)

	finance.CreateBook(g, database, slog.Default())
	finance.CreateCategory(g, database, slog.Default())
	finance.CreateLocation(g, database, slog.Default())

	finance.CreateEntry(g, database, slog.Default())

	if err := e.Start(fmt.Sprintf(":%d", config.App.Port)); err != nil {
		e.Logger.Error("failed to start server", "error", err)
	}
}
