package user

import (
	"net/http"

	"github.com/jmoiron/sqlx"
	"github.com/jurgisjaska/binbogami/internal/api"
	um "github.com/jurgisjaska/binbogami/internal/api/models/user"
	ud "github.com/jurgisjaska/binbogami/internal/database/user/configuration"
	v1 "github.com/jurgisjaska/binbogami/internal/handlers/v1"
	"github.com/labstack/echo/v5"
)

type Configuration struct {
	echo       *echo.Group
	database   *sqlx.DB
	repository ud.UserConfigurationRepository
}

func (h *Configuration) initialize() *Configuration {
	if h.repository == nil {
		h.repository = ud.CreateConfiguration(h.database)
	}

	h.echo.PUT("/users/configurations", h.set)

	return h
}

func (h *Configuration) set(c *echo.Context) error {
	request := &um.SetConfigurationRequest{}
	if err := c.Bind(request); err != nil {
		return c.JSON(http.StatusBadRequest, api.Errors("incorrect user configuration data", err.Error()))
	}

	if err := c.Validate(request); err != nil {
		return c.JSON(http.StatusBadRequest, api.Errors("incorrect user configuration data", err.Error()))
	}

	userID, err := v1.UserID(c)
	if err != nil {
		return c.JSON(http.StatusUnauthorized, api.Error(v1.ErrorToken))
	}
	request.UserID = userID

	entity, err := h.repository.Upsert(request)
	if err != nil {
		return c.JSON(http.StatusBadRequest, api.Error(err.Error()))
	}

	response := &um.ConfigurationResponse{Configuration: entity}
	return c.JSON(http.StatusOK, api.Success(response, api.CreateRequest(c)))
}

func CreateConfiguration(g *echo.Group, d *sqlx.DB) *Configuration {
	return (&Configuration{echo: g, database: d}).initialize()
}
