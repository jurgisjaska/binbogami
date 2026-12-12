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
	invitationdb "github.com/jurgisjaska/binbogami/internal/database/user/invitation"
	v1 "github.com/jurgisjaska/binbogami/internal/handlers/v1"
	"github.com/labstack/echo/v5"
)

type (
	invitationMailer interface {
		SendInvitation(sender *userdb.User, i *invitationdb.Invitation) error
	}

	Invitation struct {
		echo           *echo.Group
		database       *sqlx.DB
		repository     invitationdb.InvitationRepository
		userRepository userdb.UserRepository
		mailer         invitationMailer
		auditlog       *slog.Logger
	}
)

// initialize sets up routes and dependencies for the Invitation handler and returns the initialized handler instance.
func (h *Invitation) initialize() *Invitation {
	if h.repository == nil {
		h.repository = invitationdb.CreateInvitation(h.database)
	}
	if h.userRepository == nil {
		h.userRepository = userdb.CreateUser(h.database)
	}

	h.echo.GET("/users/invitations", h.index)
	h.echo.POST("/users/invitations", h.create)
	h.echo.DELETE("/users/invitations/:id", h.destroy)

	return h
}

// index retrieves a paginated list of platform invitations with optional status filtering, email search, and sorting.
func (h *Invitation) index(c *echo.Context) error {
	actor, err := v1.CurrentUser(h.userRepository, c)
	if err != nil || actor == nil {
		var errMsg string
		if err != nil {
			errMsg = err.Error()
		}
		h.auditlog.Warn("invitation index error: invalid authentication token", "error", errMsg)
		return c.JSON(http.StatusUnauthorized, api.Error(v1.ErrorToken))
	}

	if !actor.HasMinRole(userdb.RoleAdmin) {
		h.auditlog.Warn("invitation index error: insufficient permissions", "actor_id", actor.ID, "actor_role", actor.Role)
		return c.JSON(http.StatusForbidden, api.Error("insufficient permissions"))
	}

	request := api.CreateRequest(c)
	status := c.QueryParam("status")

	invitations, total, err := h.repository.FindMany(request, status)
	if err != nil {
		h.auditlog.Warn("invitation index error: failed to find invitations", "error", err.Error(), "actor_id", actor.ID)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to find invitations"))
	}

	return c.JSON(http.StatusOK, api.Success(invitations, request, total))
}

// create validates the request payload, enforces role hierarchy rules, persists a new invitation, and emails the invite link.
func (h *Invitation) create(c *echo.Context) error {
	actor, err := v1.CurrentUser(h.userRepository, c)
	if err != nil || actor == nil {
		var errMsg string
		if err != nil {
			errMsg = err.Error()
		}
		h.auditlog.Warn("invitation create error: invalid authentication token", "error", errMsg)
		return c.JSON(http.StatusUnauthorized, api.Error(v1.ErrorToken))
	}

	if !actor.HasMinRole(userdb.RoleAdmin) {
		h.auditlog.Warn("invitation create error: insufficient permissions", "actor_id", actor.ID, "actor_role", actor.Role)
		return c.JSON(http.StatusForbidden, api.Error("insufficient permissions"))
	}

	request := &um.CreateInvitationRequest{}
	if err := c.Bind(request); err != nil {
		h.auditlog.Warn("invitation create error: incorrect invitation data", "error", err.Error(), "actor_id", actor.ID)
		return c.JSON(http.StatusBadRequest, api.Error("incorrect invitation data"))
	}

	request.Email = strings.ToLower(strings.TrimSpace(request.Email))

	if err := c.Validate(request); err != nil {
		h.auditlog.Warn("invitation create error: validation error", "error", err.Error(), "actor_id", actor.ID)
		return c.JSON(http.StatusUnprocessableEntity, api.Errors("incorrect invitation data", err.Error()))
	}

	targetRole := userdb.RoleDefault
	if request.Role != nil {
		targetRole = *request.Role
	}

	if !actor.CanAssignRole(targetRole) {
		h.auditlog.Warn("invitation create error: forbidden role assignment", "actor_id", actor.ID, "actor_role", actor.Role, "target_role", targetRole)
		return c.JSON(http.StatusForbidden, api.Error("cannot assign requested role"))
	}

	if existingUser, _ := h.userRepository.FindByEmail(request.Email); existingUser != nil {
		h.auditlog.Warn("invitation create error: email address already in use", "email", request.Email, "actor_id", actor.ID)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("email address already in use"))
	}

	if existingInv, _ := h.repository.FindActiveByEmail(request.Email); existingInv != nil {
		h.auditlog.Warn("invitation create error: active invitation already exists", "email", request.Email, "actor_id", actor.ID)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("active invitation already exists"))
	}

	if h.mailer == nil {
		h.auditlog.Error("invitation create error: mailer not configured", "actor_id", actor.ID)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to send invitation email"))
	}

	now := time.Now()
	id := uuid.New()
	createdBy := actor.ID
	role := targetRole

	entity := &invitationdb.Invitation{
		ID:        &id,
		Email:     request.Email,
		Role:      &role,
		CreatedBy: &createdBy,
		CreatedAt: now,
		ExpiredAt: now.Add(time.Hour * invitationdb.DefaultInvitationDuration),
	}

	if err := h.repository.Create(entity); err != nil {
		h.auditlog.Error("invitation create error: failed to create invitation", "email", request.Email, "actor_id", actor.ID, "error", err.Error())
		return c.JSON(http.StatusInternalServerError, api.Error("failed to create invitation"))
	}

	if err := h.mailer.SendInvitation(actor, entity); err != nil {
		h.auditlog.Error("invitation create error: failed to send invitation email", "invitation_id", id, "email", request.Email, "actor_id", actor.ID, "error", err.Error())
		return c.JSON(http.StatusInternalServerError, api.Error("failed to send invitation email"))
	}

	h.auditlog.Info("invitation created", "invitation_id", id, "email", entity.Email, "actor_id", actor.ID, "role", role)
	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

// destroy revokes an active invitation by soft-deleting it.
func (h *Invitation) destroy(c *echo.Context) error {
	actor, err := v1.CurrentUser(h.userRepository, c)
	if err != nil || actor == nil {
		var errMsg string
		if err != nil {
			errMsg = err.Error()
		}
		h.auditlog.Warn("invitation destroy error: invalid authentication token", "error", errMsg)
		return c.JSON(http.StatusUnauthorized, api.Error(v1.ErrorToken))
	}

	if !actor.HasMinRole(userdb.RoleAdmin) {
		h.auditlog.Warn("invitation destroy error: insufficient permissions", "actor_id", actor.ID, "actor_role", actor.Role)
		return c.JSON(http.StatusForbidden, api.Error("insufficient permissions"))
	}

	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("invitation destroy error: incorrect invitation", "error", err.Error(), "actor_id", actor.ID)
		return c.JSON(http.StatusBadRequest, api.Error("incorrect invitation"))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("invitation destroy error: invitation not found", "error", err.Error(), "invitation_id", id, "actor_id", actor.ID)
		return c.JSON(http.StatusNotFound, api.Error("invitation not found"))
	}

	invRole := userdb.RoleDefault
	if entity.Role != nil {
		invRole = *entity.Role
	}
	if !actor.CanAssignRole(invRole) {
		h.auditlog.Warn("invitation destroy error: forbidden role management", "actor_id", actor.ID, "actor_role", actor.Role, "invitation_id", id, "invitation_role", invRole)
		return c.JSON(http.StatusForbidden, api.Error("cannot manage invitation for requested role"))
	}

	updated := *entity
	updated.DeletedAt = new(time.Now())

	if err := h.repository.Update(&updated); err != nil {
		h.auditlog.Error("invitation destroy error: failed to revoke invitation", "error", err.Error(), "invitation_id", id, "actor_id", actor.ID)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to revoke invitation"))
	}

	h.auditlog.Info("invitation revoked", "invitation_id", id, "actor_id", actor.ID)
	return c.JSON(http.StatusOK, api.Success(&updated, api.CreateRequest(c)))
}

// CreateInvitation initializes the Invitation resource, sets up its repository and mail dependencies, and maps HTTP endpoints.
func CreateInvitation(g *echo.Group, d *sqlx.DB, m invitationMailer, l *slog.Logger) *Invitation {
	return (&Invitation{
		echo:     g,
		database: d,
		mailer:   m,
		auditlog: l,
	}).initialize()
}
