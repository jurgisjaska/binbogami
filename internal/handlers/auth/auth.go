package auth

import (
	"log/slog"

	"github.com/jmoiron/sqlx"
	"github.com/jurgisjaska/binbogami/internal"
	"github.com/jurgisjaska/binbogami/internal/database/user"
	"github.com/jurgisjaska/binbogami/internal/database/user/configuration"
	"github.com/jurgisjaska/binbogami/internal/database/user/invitation"
	"github.com/jurgisjaska/binbogami/internal/database/user/password"
	"github.com/labstack/echo/v5"
)

const (
	credentialError string = "incorrect credentials"
	validationError string = "error encountered during data validation"
	requestError    string = "bad request"
	internalError   string = "internal server error"
)

type (
	Auth struct {
		echo          *echo.Echo
		database      *sqlx.DB
		invitation    invitation.InvitationRepository
		configuration *internal.Config
		mailer        mailer
		user          *userRepositories
		auditlog      *slog.Logger
	}

	mailer interface {
		SendResetPassword(u *user.User, pr *password.Reset) error
	}

	userRepositories struct {
		repository    user.UserRepository
		configuration *configuration.ConfigurationRepository
		passwordReset password.PasswordResetRepository
	}
)

func (h *Auth) initialize() *Auth {
	h.invitation = invitation.CreateInvitation(h.database)
	h.user = &userRepositories{
		repository:    user.CreateUser(h.database),
		configuration: configuration.CreateConfiguration(h.database),
		passwordReset: password.CreatePasswordReset(h.database),
	}

	h.echo.PUT("/auth/signin", h.signin)
	h.echo.POST("/auth/signup", h.signup)

	h.echo.POST("/auth/forgot-password", h.forgot)
	h.echo.GET("/auth/reset-password/:id", h.openReset)
	h.echo.POST("/auth/reset-password", h.reset)

	h.echo.GET("/auth/invitation/:id", h.openInvitation)

	return h
}

// hashPassword creates a new password hash using bcrypt.
func (h *Auth) hashPassword(plain string, salt string) (string, error) {
	return password.Hash(plain, salt, h.configuration.Secret)
}

func (h *Auth) buildPassword(plain string, salt string) string {
	return password.Build(plain, salt, h.configuration.Secret)
}

// CreateAuth creates a new instance of the Auth handlers and initializes it.
func CreateAuth(e *echo.Echo, d *sqlx.DB, c *internal.Config, m mailer, auditlog *slog.Logger) *Auth {
	return (&Auth{
		echo:          e,
		database:      d,
		configuration: c,
		mailer:        m,
		auditlog:      auditlog,
	}).initialize()
}
