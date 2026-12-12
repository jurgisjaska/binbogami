package v1

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jurgisjaska/binbogami/internal/api"
	"github.com/jurgisjaska/binbogami/internal/api/token"
	u "github.com/jurgisjaska/binbogami/internal/database/user"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubUserRepository struct {
	user       *u.User
	err        error
	findCalled bool
}

func (s *stubUserRepository) Find(id uuid.UUID) (*u.User, error)              { return s.user, s.err }
func (s *stubUserRepository) FindActiveByEmail(e string) (*u.User, error)     { return nil, nil }
func (s *stubUserRepository) FindNotDeletedByEmail(e string) (*u.User, error) { return nil, nil }
func (s *stubUserRepository) FindByEmail(e string) (*u.User, error)           { return nil, nil }
func (s *stubUserRepository) FindMany(request *api.Request) (*u.Users, int, error) {
	return nil, 0, nil
}
func (s *stubUserRepository) Create(user *u.User) error         { return nil }
func (s *stubUserRepository) Update(user *u.User) error         { return nil }
func (s *stubUserRepository) UpdatePassword(user *u.User) error { return nil }
func (s *stubUserRepository) Delete(user *u.User) error         { return nil }
func (s *stubUserRepository) FindActive(id uuid.UUID) (*u.User, error) {
	s.findCalled = true
	if s.err != nil {
		return nil, s.err
	}
	return s.user, nil
}

func newTestContext() *echo.Context {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	return e.NewContext(req, rec)
}

func TestClaims(t *testing.T) {
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")

	tests := []struct {
		name      string
		setup     func(c *echo.Context)
		expectID  *uuid.UUID
		expectErr bool
	}{
		{
			name: "Returns claims from valid JWT token",
			setup: func(c *echo.Context) {
				c.Set("user", &jwt.Token{Claims: &token.Claims{ID: &jackID}})
			},
			expectID: &jackID,
		},
		{
			name:      "Returns error when token is missing",
			setup:     func(c *echo.Context) {},
			expectErr: true,
		},
		{
			name: "Returns error when claim ID is nil",
			setup: func(c *echo.Context) {
				c.Set("user", &jwt.Token{Claims: &token.Claims{ID: nil}})
			},
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newTestContext()
			tt.setup(c)

			claims, err := Claims(c)
			if tt.expectErr {
				require.Error(t, err)
				assert.EqualError(t, err, ErrorToken)
				assert.Nil(t, claims)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, claims)
			assert.Equal(t, tt.expectID, claims.ID)
		})
	}
}

func TestUserID(t *testing.T) {
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")

	tests := []struct {
		name      string
		setup     func(c *echo.Context)
		expectID  uuid.UUID
		expectErr bool
	}{
		{
			name: "Prefers active user cached in context",
			setup: func(c *echo.Context) {
				SetActiveUser(c, &u.User{ID: jackID})
				c.Set("user", &jwt.Token{Claims: &token.Claims{ID: &carterID}})
			},
			expectID: jackID,
		},
		{
			name: "Falls back to JWT claims when active user is not cached",
			setup: func(c *echo.Context) {
				c.Set("user", &jwt.Token{Claims: &token.Claims{ID: &carterID}})
			},
			expectID: carterID,
		},
		{
			name:      "Returns error when neither active user nor claims exist",
			setup:     func(c *echo.Context) {},
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newTestContext()
			tt.setup(c)

			id, err := UserID(c)
			if tt.expectErr {
				require.Error(t, err)
				assert.Equal(t, uuid.Nil, id)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.expectID, id)
		})
	}
}

func TestCurrentUser(t *testing.T) {
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	jack := &u.User{ID: jackID, Email: "jack.oneil@sgc.example.com", Name: "Jack"}

	tests := []struct {
		name             string
		setup            func(c *echo.Context)
		repo             *stubUserRepository
		nilRepo          bool
		expectUser       *u.User
		expectRepoCalled bool
		expectErr        bool
	}{
		{
			name: "Returns cached active user without querying repository",
			setup: func(c *echo.Context) {
				SetActiveUser(c, jack)
			},
			repo:             &stubUserRepository{err: errors.New("should not be called")},
			expectUser:       jack,
			expectRepoCalled: false,
		},
		{
			name: "Falls back to repository lookup using JWT claims",
			setup: func(c *echo.Context) {
				c.Set("user", &jwt.Token{Claims: &token.Claims{ID: &jackID}})
			},
			repo:             &stubUserRepository{user: jack},
			expectUser:       jack,
			expectRepoCalled: true,
		},
		{
			name: "Returns error when repository is nil and active user is not cached",
			setup: func(c *echo.Context) {
				c.Set("user", &jwt.Token{Claims: &token.Claims{ID: &jackID}})
			},
			nilRepo:   true,
			expectErr: true,
		},
		{
			name:      "Returns error when no auth context is present",
			setup:     func(c *echo.Context) {},
			repo:      &stubUserRepository{user: jack},
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := newTestContext()
			tt.setup(c)

			var repo u.UserRepository
			if !tt.nilRepo {
				repo = tt.repo
			}

			got, err := CurrentUser(repo, c)
			if tt.expectErr {
				require.Error(t, err)
				assert.Nil(t, got)
				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.expectUser, got)
			if tt.repo != nil {
				assert.Equal(t, tt.expectRepoCalled, tt.repo.findCalled)
			}
		})
	}
}
