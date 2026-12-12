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
	"github.com/jurgisjaska/binbogami/internal/database/user/password"
	v1 "github.com/jurgisjaska/binbogami/internal/handlers/v1"
	"github.com/jurgisjaska/binbogami/internal/service/storage"
	"github.com/labstack/echo/v5"
)

type (
	userMailer interface {
		SendResetPassword(u *userdb.User, pr *password.Reset) error
	}

	User struct {
		echo            *echo.Group
		database        *sqlx.DB
		repository      userdb.UserRepository
		passwordReset   password.PasswordResetRepository
		mailer          userMailer
		secret          string
		storage         storage.Storage
		auditlog        *slog.Logger
		maxPictureBytes int64
	}
)

// initialize sets up routes and dependencies for the User handler and returns the initialized handler instance.
func (h *User) initialize() *User {
	if h.repository == nil {
		h.repository = userdb.CreateUser(h.database)
	}
	if h.passwordReset == nil && h.database != nil {
		h.passwordReset = password.CreatePasswordReset(h.database)
	}
	if h.maxPictureBytes <= 0 {
		h.maxPictureBytes = maxPictureUploadBytes
	}

	h.echo.GET("/users", h.index)
	h.echo.POST("/users", h.create)
	h.echo.GET("/users/me", h.me)
	h.echo.PUT("/users/me", h.update)
	h.echo.GET("/users/me/picture", h.myPicture)
	h.echo.POST("/users/me/picture", h.uploadPicture)
	h.echo.DELETE("/users/me/picture", h.deletePicture)
	h.echo.GET("/users/:id", h.show)
	h.echo.DELETE("/users/:id", h.destroy)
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

// create allows administrators (and higher roles) to directly create a new confirmed user account
// with a generated temporary password and emails a password-reset link so the user can set their own password.
func (h *User) create(c *echo.Context) error {
	actor, err := v1.CurrentUser(h.repository, c)
	if err != nil || actor == nil {
		var errMsg string
		if err != nil {
			errMsg = err.Error()
		}
		h.auditlog.Warn("user create error: invalid authentication token", "error", errMsg)
		return c.JSON(http.StatusUnauthorized, api.Error(v1.ErrorToken))
	}

	if !actor.HasMinRole(userdb.RoleAdmin) {
		h.auditlog.Warn("user create error: insufficient permissions", "actor_id", actor.ID, "actor_role", actor.Role)
		return c.JSON(http.StatusForbidden, api.Error("insufficient permissions"))
	}

	request := &um.CreateUserRequest{}
	if err := c.Bind(request); err != nil {
		h.auditlog.Warn("user create error: incorrect user data", "error", err.Error(), "actor_id", actor.ID)
		return c.JSON(http.StatusBadRequest, api.Error("incorrect user data"))
	}

	request.Email = strings.ToLower(strings.TrimSpace(request.Email))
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
		h.auditlog.Warn("user create error: validation error", "error", err.Error(), "actor_id", actor.ID)
		return c.JSON(http.StatusUnprocessableEntity, api.Errors("incorrect user data", err.Error()))
	}

	targetRole := userdb.RoleDefault
	if request.Role != nil {
		targetRole = *request.Role
	}

	if !actor.CanAssignRole(targetRole) {
		h.auditlog.Warn("user create error: forbidden role assignment", "actor_id", actor.ID, "actor_role", actor.Role, "target_role", targetRole)
		return c.JSON(http.StatusForbidden, api.Error("cannot assign requested role"))
	}

	if existing, _ := h.repository.FindByEmail(request.Email); existing != nil {
		h.auditlog.Warn("user create error: email address already in use", "email", request.Email, "actor_id", actor.ID)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("email address already in use"))
	}

	if h.passwordReset == nil || h.mailer == nil {
		h.auditlog.Error("user create error: password reset or mailer not configured", "actor_id", actor.ID)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to create user"))
	}

	now := time.Now()
	salt := password.GenerateSalt()
	tempPassword := password.GenerateTemporary()
	hashedPassword, err := password.Hash(tempPassword, salt, h.secret)
	if err != nil {
		h.auditlog.Error("user create error: password hashing failure", "email", request.Email, "actor_id", actor.ID, "error", err.Error())
		return c.JSON(http.StatusInternalServerError, api.Error("failed to create user"))
	}

	entity := &userdb.User{
		ID:          uuid.New(),
		Email:       request.Email,
		Name:        request.Name,
		Surname:     request.Surname,
		Position:    request.Position,
		Salt:        salt,
		Password:    hashedPassword,
		Role:        targetRole,
		CreatedAt:   now,
		ConfirmedAt: &now,
	}

	if err := h.repository.Create(entity); err != nil {
		h.auditlog.Error("user create error: failed to create user", "email", request.Email, "actor_id", actor.ID, "error", err.Error())
		return c.JSON(http.StatusInternalServerError, api.Error("failed to create user"))
	}

	reset := &password.Reset{
		ID:        uuid.New(),
		UserID:    entity.ID,
		Ip:        c.RealIP(),
		UserAgent: c.Request().UserAgent(),
		CreatedAt: now,
		ExpireAt:  now.Add(time.Hour * password.DefaultOnboardingResetDuration),
	}

	if err := h.passwordReset.Create(reset); err != nil {
		h.auditlog.Error("user create error: failed to create password reset token", "user_id", entity.ID, "actor_id", actor.ID, "error", err.Error())
		return c.JSON(http.StatusInternalServerError, api.Error("failed to create password reset token"))
	}

	if err := h.mailer.SendResetPassword(entity, reset); err != nil {
		h.auditlog.Error("user create error: failed to send password reset email", "user_id", entity.ID, "email", entity.Email, "actor_id", actor.ID, "error", err.Error())
		return c.JSON(http.StatusInternalServerError, api.Error("failed to send password reset email"))
	}

	h.auditlog.Info("user created", "user_id", entity.ID, "actor_id", actor.ID, "role", entity.Role)
	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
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

// destroy soft-deletes a non-deleted user account by ID.
// Requires administrator privileges (or higher), prevents self-deletion,
// and enforces role hierarchy rules (non-owners may only delete strictly lower roles; owners may delete any other user).
func (h *User) destroy(c *echo.Context) error {
	actor, err := v1.CurrentUser(h.repository, c)
	if err != nil || actor == nil {
		var errMsg string
		if err != nil {
			errMsg = err.Error()
		}
		h.auditlog.Warn("user destroy error: invalid authentication token", "error", errMsg)
		return c.JSON(http.StatusUnauthorized, api.Error(v1.ErrorToken))
	}

	if !actor.HasMinRole(userdb.RoleAdmin) {
		h.auditlog.Warn("user destroy error: insufficient permissions", "actor_id", actor.ID, "actor_role", actor.Role)
		return c.JSON(http.StatusForbidden, api.Error("insufficient permissions"))
	}

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("user destroy error: incorrect user", "error", err.Error(), "actor_id", actor.ID)
		return c.JSON(http.StatusBadRequest, api.Error("incorrect user"))
	}

	if actor.ID == id {
		h.auditlog.Warn("user destroy error: self deletion forbidden", "actor_id", actor.ID)
		return c.JSON(http.StatusForbidden, api.Error("cannot delete own account"))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("user destroy error: user not found", "error", err.Error(), "user_id", id, "actor_id", actor.ID)
		return c.JSON(http.StatusNotFound, api.Error("user not found"))
	}

	if !actor.CanAssignRole(entity.Role) {
		h.auditlog.Warn("user destroy error: forbidden role deletion", "actor_id", actor.ID, "actor_role", actor.Role, "user_id", id, "target_role", entity.Role)
		return c.JSON(http.StatusForbidden, api.Error("cannot delete user with requested role"))
	}

	updated := *entity
	updated.DeletedAt = new(time.Now())

	if err := h.repository.Delete(&updated); err != nil {
		h.auditlog.Error("user destroy error: failed to delete user", "error", err.Error(), "user_id", id, "actor_id", actor.ID)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to delete user"))
	}

	h.auditlog.Info("user deleted", "user_id", updated.ID, "actor_id", actor.ID)
	return c.JSON(http.StatusOK, api.Success(&updated, api.CreateRequest(c)))
}

// CreateUser initializes the User resource, sets up its repository, storage, and mail dependencies, and maps HTTP endpoints.
func CreateUser(g *echo.Group, d *sqlx.DB, s storage.Storage, m userMailer, secret string, l *slog.Logger) *User {
	return (&User{
		echo:     g,
		database: d,
		storage:  s,
		mailer:   m,
		secret:   secret,
		auditlog: l,
	}).initialize()
}
