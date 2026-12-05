package v1

import (
	"errors"

	"github.com/google/uuid"
	"github.com/jurgisjaska/binbogami/internal/api/middleware"
	"github.com/jurgisjaska/binbogami/internal/api/token"
	u "github.com/jurgisjaska/binbogami/internal/database/user"
	"github.com/labstack/echo/v5"
)

const (
	ErrorToken string = "invalid authentication token"
)

// Claims returns the JWT claims from the Echo context, or an error if missing or invalid.
func Claims(c *echo.Context) (*token.Claims, error) {
	claims := token.FromContext(c)
	if claims == nil || claims.Id == nil {
		return nil, errors.New(ErrorToken)
	}

	return claims, nil
}

// UserID returns the authenticated user's UUID from the request context.
// It prefers the active user cached by UserActive middleware and falls back to JWT claims.
func UserID(c *echo.Context) (uuid.UUID, error) {
	if active := middleware.ActiveUserFromContext(c); active != nil {
		return active.Id, nil
	}

	claims, err := Claims(c)
	if err != nil {
		return uuid.Nil, err
	}

	return *claims.Id, nil
}

// CurrentUser returns the authenticated active user.
// It uses the user cached by UserActive middleware when available, falling back to a repository lookup.
func CurrentUser(r u.UserRepository, c *echo.Context) (*u.User, error) {
	if active := middleware.ActiveUserFromContext(c); active != nil {
		return active, nil
	}

	claims, err := Claims(c)
	if err != nil {
		return nil, err
	}

	if r == nil {
		return nil, errors.New(ErrorToken)
	}

	return r.FindActive(*claims.Id)
}

// SetActiveUser stores an authenticated user on the Echo context.
func SetActiveUser(c *echo.Context, active *u.User) {
	c.Set(middleware.ContextKeyActiveUser, active)
}
