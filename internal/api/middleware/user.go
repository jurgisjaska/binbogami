package middleware

import (
	"net/http"

	"github.com/jurgisjaska/binbogami/internal/api"
	"github.com/jurgisjaska/binbogami/internal/api/token"
	"github.com/jurgisjaska/binbogami/internal/database/user"
	"github.com/labstack/echo/v5"
)

// ContextKeyActiveUser is the Echo context key where UserActive stores the validated user entity.
const ContextKeyActiveUser = "active_user"

// UserActive returns an Echo middleware that checks if the user from the JWT token is active
// (i.e., not deleted and confirmed). If the user is deleted or unconfirmed, the request is denied with 401 Unauthorized.
// On success, the loaded user is stored on the request context for downstream handlers.
func UserActive(repo user.UserRepository) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			claims := token.FromContext(c)
			if claims == nil || claims.Id == nil {
				return c.JSON(http.StatusUnauthorized, api.Error("unauthorized"))
			}

			u, err := repo.Find(*claims.Id)
			if err != nil || u == nil {
				return c.JSON(http.StatusUnauthorized, api.Error("user not found"))
			}

			if u.DeletedAt != nil {
				return c.JSON(http.StatusUnauthorized, api.Error("user deleted"))
			}

			if u.ConfirmedAt == nil {
				return c.JSON(http.StatusUnauthorized, api.Error("user not confirmed"))
			}

			c.Set(ContextKeyActiveUser, u)

			return next(c)
		}
	}
}

// ActiveUserFromContext retrieves the validated user stored by UserActive middleware, or nil if absent.
func ActiveUserFromContext(c *echo.Context) *user.User {
	u, ok := c.Get(ContextKeyActiveUser).(*user.User)
	if !ok {
		return nil
	}

	return u
}

// CreateUserActive creates a UserActive middleware for Echo.
func CreateUserActive(repo user.UserRepository) echo.MiddlewareFunc {
	return UserActive(repo)
}
