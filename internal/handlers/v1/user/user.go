package user

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/jurgisjaska/binbogami/internal/api"
	um "github.com/jurgisjaska/binbogami/internal/api/models/user"
	userdb "github.com/jurgisjaska/binbogami/internal/database/user"
	v1 "github.com/jurgisjaska/binbogami/internal/handlers/v1"
	"github.com/jurgisjaska/binbogami/internal/service/storage"
	"github.com/labstack/echo/v5"
)

type User struct {
	echo            *echo.Group
	database        *sqlx.DB
	repository      userdb.UserRepository
	storage         storage.Storage
	auditlog        *slog.Logger
	maxPictureBytes int64
}

// initialize sets up routes and dependencies for the User handler and returns the initialized handler instance.
func (h *User) initialize() *User {
	if h.repository == nil {
		h.repository = userdb.CreateUser(h.database)
	}
	if h.maxPictureBytes <= 0 {
		h.maxPictureBytes = maxPictureUploadBytes
	}

	h.echo.GET("/users", h.index)
	h.echo.GET("/users/me", h.me)
	h.echo.PUT("/users/me", h.update)
	h.echo.GET("/users/me/picture", h.myPicture)
	h.echo.POST("/users/me/picture", h.uploadPicture)
	h.echo.DELETE("/users/me/picture", h.deletePicture)
	h.echo.GET("/users/:id", h.show)
	h.echo.GET("/users/:id/picture", h.picture)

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

// update validates the payload and edits the currently authenticated user's profile.
func (h *User) update(c *echo.Context) error {
	entity, err := v1.CurrentUser(h.repository, c)
	if err != nil || entity == nil {
		var errMsg string
		if err != nil {
			errMsg = err.Error()
		}
		h.auditlog.Warn("user update error: invalid authentication token", "error", errMsg)
		return c.JSON(http.StatusUnauthorized, api.Error(v1.ErrorToken))
	}

	request := &um.UpdateProfileRequest{}
	if err := c.Bind(request); err != nil {
		h.auditlog.Warn("user update error: incorrect user data", "error", err.Error(), "user_id", entity.ID)
		return c.JSON(http.StatusBadRequest, api.Error("incorrect user data"))
	}

	request.Name = strings.TrimSpace(request.Name)
	request.Surname = strings.TrimSpace(request.Surname)
	if request.Position != nil {
		trimmed := strings.TrimSpace(*request.Position)
		if trimmed == "" {
			request.Position = nil
		} else {
			request.Position = &trimmed
		}
	}

	if err := c.Validate(request); err != nil {
		h.auditlog.Warn("user update error: validation error", "error", err.Error(), "user_id", entity.ID)
		return c.JSON(http.StatusUnprocessableEntity, api.Errors("incorrect user data", err.Error()))
	}

	updated := *entity
	updated.Name = request.Name
	updated.Surname = request.Surname
	updated.Position = request.Position
	updated.UpdatedAt = new(time.Now())

	if err := h.repository.Update(&updated); err != nil {
		h.auditlog.Error("user update error: failed to update user", "error", err.Error(), "user_id", entity.ID)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to update user"))
	}

	v1.SetActiveUser(c, &updated)
	h.auditlog.Info("user profile updated", "user_id", updated.ID)
	return c.JSON(http.StatusOK, api.Success(&updated, api.CreateRequest(c)))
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

// CreateUser initializes the User resource, sets up its repository and storage dependencies, and maps HTTP endpoints.
func CreateUser(g *echo.Group, d *sqlx.DB, s storage.Storage, l *slog.Logger) *User {
	return (&User{echo: g, database: d, storage: s, auditlog: l}).initialize()
}
