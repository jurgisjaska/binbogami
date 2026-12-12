package auth

import (
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/jurgisjaska/binbogami/internal"
	"github.com/jurgisjaska/binbogami/internal/api"
	"github.com/jurgisjaska/binbogami/internal/database/user"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

type mockUserRepository struct {
	activeUsers          map[string]*user.User
	notDeletedUsers      map[string]*user.User
	usersByID            map[uuid.UUID]*user.User
	failOnUpdatePassword bool
}

func (m *mockUserRepository) FindActiveByEmail(email string) (*user.User, error) {
	u, ok := m.activeUsers[email]
	if !ok {
		return nil, errors.New("user not found or inactive")
	}
	return u, nil
}

func (m *mockUserRepository) FindNotDeletedByEmail(email string) (*user.User, error) {
	if m.notDeletedUsers != nil {
		if u, ok := m.notDeletedUsers[email]; ok {
			return u, nil
		}
	}
	u, ok := m.activeUsers[email]
	if !ok {
		return nil, errors.New("user not found or deleted")
	}
	return u, nil
}

func (m *mockUserRepository) Create(u *user.User) error { return nil }
func (m *mockUserRepository) Update(u *user.User) error { return nil }
func (m *mockUserRepository) Find(id uuid.UUID) (*user.User, error) {
	if m.usersByID != nil {
		if u, ok := m.usersByID[id]; ok {
			return u, nil
		}
	}
	return nil, errors.New("user not found")
}
func (m *mockUserRepository) FindByEmail(e string) (*user.User, error) {
	return nil, nil
}
func (m *mockUserRepository) FindActive(id uuid.UUID) (*user.User, error) {
	return nil, nil
}
func (m *mockUserRepository) FindMany(request *api.Request) (*user.Users, int, error) {
	return nil, 0, nil
}
func (m *mockUserRepository) UpdatePassword(u *user.User) error {
	if m.failOnUpdatePassword {
		return errors.New("database error updating password")
	}
	return nil
}
func (m *mockUserRepository) Delete(u *user.User) error { return nil }

func TestSignin(t *testing.T) {
	e := echo.New()
	e.Validator = &api.Validator{Validator: validator.New()}

	logger := slog.New(slog.DiscardHandler)
	secret := "test-secret-key-32-chars-long-12345"
	config := &internal.Config{
		Secret: secret,
	}

	salt := "bUcdCORadqkbqHa1"
	plainPassword := "sholva123"

	// Construct combined password hash matching Auth.buildPassword logic
	combined := plainPassword + salt + secret
	if len(combined) > 71 {
		combined = combined[:71]
	}
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(combined), bcrypt.DefaultCost)
	require.NoError(t, err)

	now := time.Now()
	// Fixtures matching database/fixtures.sql
	activeUserTealc := &user.User{
		ID:          uuid.MustParse("aff84550-b21f-11ee-8ac0-5ab75f0c1cab"),
		Email:       "tealc.of.chulak@sgc.example.com",
		Name:        "Teal'c",
		Surname:     "Chulak",
		Salt:        salt,
		Password:    string(hashedPassword),
		Role:        1,
		ConfirmedAt: &now,
	}

	unconfirmedUserCameron := &user.User{
		ID:          uuid.MustParse("c0f8c245-1b3d-4d5f-9234-8c7d6e5f4a3b"),
		Email:       "cameron.mitchell@sgc.example.com",
		Name:        "Cameron",
		Surname:     "Mitchell",
		Salt:        salt,
		Password:    string(hashedPassword),
		Role:        1,
		ConfirmedAt: nil,
	}

	mockRepo := &mockUserRepository{
		activeUsers: map[string]*user.User{
			"tealc.of.chulak@sgc.example.com": activeUserTealc,
			// jonas.quinn@sgc.example.com is deleted in fixtures -> omitted from activeUsers map
			// cameron.mitchell@sgc.example.com is unconfirmed in fixtures -> omitted from activeUsers map
		},
		notDeletedUsers: map[string]*user.User{
			"tealc.of.chulak@sgc.example.com":  activeUserTealc,
			"cameron.mitchell@sgc.example.com": unconfirmedUserCameron,
		},
	}

	h := &Auth{
		echo:          e,
		configuration: config,
		auditlog:      logger,
		user: &userRepositories{
			repository: mockRepo,
		},
	}

	tests := []struct {
		name           string
		contentType    string
		payload        string
		expectedStatus int
		expectInBody   []string
	}{
		{
			name:           "Invalid JSON payload",
			contentType:    echo.MIMEApplicationJSON,
			payload:        `{invalid json`,
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{credentialError},
		},
		{
			name:           "Empty request body",
			contentType:    echo.MIMEApplicationJSON,
			payload:        `{}`,
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{credentialError},
		},
		{
			name:           "Missing password",
			contentType:    echo.MIMEApplicationJSON,
			payload:        `{"email":"tealc.of.chulak@sgc.example.com"}`,
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{credentialError},
		},
		{
			name:           "Invalid email format",
			contentType:    echo.MIMEApplicationJSON,
			payload:        `{"email":"not-an-email","password":"sholva123"}`,
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{credentialError},
		},
		{
			name:           "Non-existent user",
			contentType:    echo.MIMEApplicationJSON,
			payload:        `{"email":"unknown@sgc.example.com","password":"sholva123"}`,
			expectedStatus: http.StatusUnauthorized,
			expectInBody:   []string{credentialError},
		},
		{
			name:           "Deleted user fixture (jonas.quinn)",
			contentType:    echo.MIMEApplicationJSON,
			payload:        `{"email":"jonas.quinn@sgc.example.com","password":"sholva123"}`,
			expectedStatus: http.StatusUnauthorized,
			expectInBody:   []string{credentialError},
		},
		{
			name:           "Unconfirmed user fixture (cameron.mitchell)",
			contentType:    echo.MIMEApplicationJSON,
			payload:        `{"email":"cameron.mitchell@sgc.example.com","password":"sholva123"}`,
			expectedStatus: http.StatusUnauthorized,
			expectInBody:   []string{"user not confirmed", "cameron.mitchell@sgc.example.com"},
		},
		{
			name:           "Wrong password for active user fixture",
			contentType:    echo.MIMEApplicationJSON,
			payload:        `{"email":"tealc.of.chulak@sgc.example.com","password":"wrongpassword"}`,
			expectedStatus: http.StatusUnauthorized,
			expectInBody:   []string{"hashedpassword"},
		},
		{
			name:           "Valid credentials for active user fixture (tealc.of.chulak)",
			contentType:    echo.MIMEApplicationJSON,
			payload:        `{"email":"tealc.of.chulak@sgc.example.com","password":"sholva123"}`,
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"token", "tealc.of.chulak@sgc.example.com"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPut, "/auth/signin", strings.NewReader(tt.payload))
			if tt.contentType != "" {
				req.Header.Set(echo.HeaderContentType, tt.contentType)
			}
			rec := httptest.NewRecorder()

			c := e.NewContext(req, rec)

			err := h.signin(c)
			require.NoError(t, err)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			for _, expectedStr := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), expectedStr)
			}
		})
	}
}
