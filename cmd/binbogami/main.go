package main

import (
	"fmt"
	"log"

	"github.com/go-playground/validator/v10"
	"github.com/jurgisjaska/binbogami/internal"
	"github.com/jurgisjaska/binbogami/internal/api"
	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
)

// Deprecated: Binbogami combined service is deprecated in favor of smaller microservices
// (auth, user, finance, receipt, worker).

func main() {
	config, err := internal.CreateConfig()
	if err != nil {
		log.Fatalln("configuration failure")
	}

	e := echo.New()
	e.Use(middleware.RequestLogger())
	// @todo if this ever goes to production it needs to have proper values!
	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins: []string{"*"},
		AllowHeaders: []string{"*"},
	}))
	e.HTTPErrorHandler = api.CustomHTTPErrorHandler
	e.Validator = &api.Validator{Validator: validator.New()}

	if err := e.Start(fmt.Sprintf(":%d", config.App.Port)); err != nil {
		e.Logger.Error("failed to start server", "error", err)
	}
}
