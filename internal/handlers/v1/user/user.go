package user

import (
	"log/slog"
	"net/http"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/jurgisjaska/binbogami/internal/api"
	userdb "github.com/jurgisjaska/binbogami/internal/database/user"
	v1 "github.com/jurgisjaska/binbogami/internal/handlers/v1"
	"github.com/labstack/echo/v5"
)

type User struct {
	echo       *echo.Group
	database   *sqlx.DB
	repository userdb.UserRepository
	auditlog   *slog.Logger
}

// initialize sets up routes and dependencies for the User handler and returns the initialized handler instance.
func (h *User) initialize() *User {
	if h.repository == nil {
		h.repository = userdb.CreateUser(h.database)
	}

	h.echo.GET("/users", h.index)
	h.echo.GET("/users/me", h.me)
	h.echo.GET("/users/:id", h.show)

	return h
}

// index retrieves a paginated list of non-deleted users with optional search and sorting.
func (h *User) index(c *echo.Context) error {
	request := api.CreateRequest(c)

	users, total, err := h.repository.FindMany(request)
	if err != nil {
		h.auditlog.Warn("user index error: failed to find users", "error", err.Error())
		return c.JSON(http.StatusInternalServerError, api.Error("failed to find users"))
	}

	return c.JSON(http.StatusOK, api.Success(users, request, total))
}

// me retrieves the profile of the currently authenticated user.
func (h *User) me(c *echo.Context) error {
	entity, err := v1.CurrentUser(h.repository, c)
	if err != nil || entity == nil {
		var errMsg string
		if err != nil {
			errMsg = err.Error()
		}
		h.auditlog.Warn("user profile error: invalid authentication token", "error", errMsg)
		return c.JSON(http.StatusUnauthorized, api.Error(v1.ErrorToken))
	}

	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

// show retrieves a user profile by ID and returns a JSON response.
func (h *User) show(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("user show error: incorrect user", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect user"))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("user show error: user not found", "error", err.Error(), "user_id", id)
		return c.JSON(http.StatusNotFound, api.Error("user not found"))
	}

	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

// CreateUser initializes the User resource, sets up its repository dependencies, and maps HTTP endpoints.
func CreateUser(g *echo.Group, d *sqlx.DB, l *slog.Logger) *User {
	return (&User{echo: g, database: d, auditlog: l}).initialize()
}
