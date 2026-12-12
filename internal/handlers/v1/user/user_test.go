package user

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jurgisjaska/binbogami/internal/api"
	"github.com/jurgisjaska/binbogami/internal/api/token"
	userdb "github.com/jurgisjaska/binbogami/internal/database/user"
	"github.com/jurgisjaska/binbogami/internal/database/user/password"
	v1 "github.com/jurgisjaska/binbogami/internal/handlers/v1"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockUserRepository struct {
	users          map[uuid.UUID]*userdb.User
	failOnFind     bool
	failOnFindMany bool
	failOnCreate   bool
	failOnUpdate   bool
	failOnDelete   bool
	lastRequest    *api.Request
	lastCreated    *userdb.User
	lastUpdated    *userdb.User
	lastDeleted    *userdb.User
}

func (m *mockUserRepository) Find(id uuid.UUID) (*userdb.User, error) {
	if m.failOnFind {
		return nil, errors.New("database error finding user")
	}
	u, ok := m.users[id]
	if !ok || u.DeletedAt != nil {
		return nil, errors.New("user not found")
	}
	return u, nil
}

func (m *mockUserRepository) FindActive(id uuid.UUID) (*userdb.User, error) {
	if m.failOnFind {
		return nil, errors.New("database error finding active user")
	}
	u, ok := m.users[id]
	if !ok || u.DeletedAt != nil || u.ConfirmedAt == nil {
		return nil, errors.New("user not active")
	}
	return u, nil
}

func (m *mockUserRepository) FindActiveByEmail(e string) (*userdb.User, error)     { return nil, nil }
func (m *mockUserRepository) FindNotDeletedByEmail(e string) (*userdb.User, error) { return nil, nil }
func (m *mockUserRepository) FindByEmail(e string) (*userdb.User, error) {
	for _, u := range m.users {
		if strings.EqualFold(u.Email, e) {
			return u, nil
		}
	}
	return nil, errors.New("user not found")
}
func (m *mockUserRepository) Create(u *userdb.User) error {
	if m.failOnCreate {
		return errors.New("database error creating user")
	}
	if m.users == nil {
		m.users = map[uuid.UUID]*userdb.User{}
	}
	copyEntity := *u
	m.users[u.ID] = &copyEntity
	m.lastCreated = &copyEntity
	return nil
}
func (m *mockUserRepository) Update(u *userdb.User) error {
	if m.failOnUpdate {
		return errors.New("database error updating user")
	}
	if m.users == nil {
		m.users = map[uuid.UUID]*userdb.User{}
	}
	copyEntity := *u
	m.users[u.ID] = &copyEntity
	m.lastUpdated = &copyEntity
	return nil
}
func (m *mockUserRepository) UpdatePassword(u *userdb.User) error { return nil }
func (m *mockUserRepository) Delete(u *userdb.User) error {
	if m.failOnDelete {
		return errors.New("database error deleting user")
	}
	if m.users == nil {
		m.users = map[uuid.UUID]*userdb.User{}
	}
	copyEntity := *u
	m.users[u.ID] = &copyEntity
	m.lastDeleted = &copyEntity
	return nil
}

func (m *mockUserRepository) FindMany(request *api.Request) (*userdb.Users, int, error) {
	m.lastRequest = request
	if m.failOnFindMany {
		return nil, 0, errors.New("database error finding users")
	}

	matched := make(userdb.Users, 0)
	for _, u := range m.users {
		if u.DeletedAt != nil {
			continue
		}
		if request != nil && request.Search != "" {
			search := strings.ToLower(request.Search)
			fullName := strings.ToLower(u.Name + " " + u.Surname)
			email := strings.ToLower(u.Email)
			position := ""
			if u.Position != nil {
				position = strings.ToLower(*u.Position)
			}
			if !strings.Contains(email, search) && !strings.Contains(fullName, search) && !strings.Contains(position, search) {
				continue
			}
		}
		matched = append(matched, *u)
	}

	sort.Slice(matched, func(i, j int) bool {
		if request != nil && request.Sort == "name" && request.Order == "desc" {
			return matched[i].Name > matched[j].Name
		}
		return matched[i].Name < matched[j].Name
	})

	total := len(matched)
	if request != nil && request.Limit > 0 {
		start := request.Offset()
		if start >= len(matched) {
			empty := userdb.Users{}
			return &empty, total, nil
		}
		end := start + request.Limit
		if end > len(matched) {
			end = len(matched)
		}
		page := matched[start:end]
		return &page, total, nil
	}

	return &matched, total, nil
}

func createUserTestFixtures() map[uuid.UUID]*userdb.User {
	now := time.Date(2026, 2, 5, 13, 12, 16, 0, time.UTC)
	colonel := "Colonel"
	major := "Major"

	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	danielID := uuid.MustParse("2b63b228-b21c-11ee-9a7a-5ab75f0c1cab")
	cameronID := uuid.MustParse("c0f8c245-1b3d-4d5f-9234-8c7d6e5f4a3b")
	jonasID := uuid.MustParse("68b329da-9893-4d34-9d6b-549302554020")

	return map[uuid.UUID]*userdb.User{
		jackID: {
			ID:          jackID,
			Email:       "jack.oneil@sgc.example.com",
			Name:        "Jack",
			Surname:     "O'Neil",
			Position:    &colonel,
			Salt:        "secret-salt-value",
			Password:    "secret-password-hash",
			Role:        userdb.RoleOwner,
			CreatedAt:   now,
			UpdatedAt:   &now,
			ConfirmedAt: &now,
		},
		carterID: {
			ID:          carterID,
			Email:       "samantha.carter@sgc.example.com",
			Name:        "Samantha",
			Surname:     "Carter",
			Position:    &major,
			Salt:        "secret-salt-value",
			Password:    "secret-password-hash",
			Role:        userdb.RoleAdmin,
			CreatedAt:   now,
			ConfirmedAt: &now,
		},
		danielID: {
			ID:          danielID,
			Email:       "daniel.jackson@sgc.example.com",
			Name:        "Daniel",
			Surname:     "Jackson",
			Salt:        "secret-salt-value",
			Password:    "secret-password-hash",
			Role:        userdb.RoleDefault,
			CreatedAt:   now,
			ConfirmedAt: &now,
		},
		cameronID: {
			ID:        cameronID,
			Email:     "cameron.mitchell@sgc.example.com",
			Name:      "Cameron",
			Surname:   "Mitchell",
			Position:  &colonel,
			Salt:      "secret-salt-value",
			Password:  "secret-password-hash",
			Role:      userdb.RoleDefault,
			CreatedAt: now,
		},
		jonasID: {
			ID:          jonasID,
			Email:       "jonas.quinn@sgc.example.com",
			Name:        "Jonas",
			Surname:     "Quinn",
			Salt:        "secret-salt-value",
			Password:    "secret-password-hash",
			Role:        userdb.RoleDefault,
			CreatedAt:   now,
			ConfirmedAt: &now,
			DeletedAt:   &now,
		},
	}
}

func TestUserIndex(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)

	tests := []struct {
		name           string
		targetURL      string
		mockRepo       *mockUserRepository
		expectedStatus int
		expectInBody   []string
		notInBody      []string
		verify         func(t *testing.T, repo *mockUserRepository, body []byte)
	}{
		{
			name:           "Default index returns all non-deleted users without secrets",
			targetURL:      "/v1/users",
			mockRepo:       &mockUserRepository{users: createUserTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody: []string{
				"jack.oneil@sgc.example.com",
				"samantha.carter@sgc.example.com",
				"daniel.jackson@sgc.example.com",
				"cameron.mitchell@sgc.example.com",
			},
			notInBody: []string{
				"jonas.quinn@sgc.example.com",
				"secret-salt-value",
				"secret-password-hash",
			},
			verify: func(t *testing.T, repo *mockUserRepository, body []byte) {
				var resp struct {
					Status   string               `json:"status"`
					Data     []userdb.User        `json:"data"`
					Metadata api.ResponseMetadata `json:"metadata"`
				}
				require.NoError(t, json.Unmarshal(body, &resp))
				assert.Equal(t, "success", resp.Status)
				assert.Len(t, resp.Data, 4)
				assert.Equal(t, 4, resp.Metadata.Total)
				assert.Equal(t, 1, resp.Metadata.Page)
				assert.Equal(t, 25, resp.Metadata.Limit)
			},
		},
		{
			name:           "Search filters users by name, email, or position",
			targetURL:      "/v1/users?search=colonel",
			mockRepo:       &mockUserRepository{users: createUserTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody: []string{
				"jack.oneil@sgc.example.com",
				"cameron.mitchell@sgc.example.com",
			},
			notInBody: []string{
				"samantha.carter@sgc.example.com",
				"daniel.jackson@sgc.example.com",
			},
		},
		{
			name:           "Pagination and sorting parameters are forwarded",
			targetURL:      "/v1/users?page=2&limit=2&sort=name&order=desc",
			mockRepo:       &mockUserRepository{users: createUserTestFixtures()},
			expectedStatus: http.StatusOK,
			verify: func(t *testing.T, repo *mockUserRepository, body []byte) {
				require.NotNil(t, repo.lastRequest)
				assert.Equal(t, 2, repo.lastRequest.Page)
				assert.Equal(t, 2, repo.lastRequest.Limit)
				assert.Equal(t, "name", repo.lastRequest.Sort)
				assert.Equal(t, "desc", repo.lastRequest.Order)

				var resp struct {
					Data     []userdb.User        `json:"data"`
					Metadata api.ResponseMetadata `json:"metadata"`
				}
				require.NoError(t, json.Unmarshal(body, &resp))
				assert.Len(t, resp.Data, 2)
				assert.Equal(t, 4, resp.Metadata.Total)
				assert.Equal(t, 2, resp.Metadata.Page)
				assert.Equal(t, 2, resp.Metadata.Limit)
				assert.Equal(t, float64(2), resp.Metadata.Pages)
			},
		},
		{
			name:           "Empty user list returns 200 with zero total",
			targetURL:      "/v1/users?search=apophis",
			mockRepo:       &mockUserRepository{users: createUserTestFixtures()},
			expectedStatus: http.StatusOK,
			verify: func(t *testing.T, repo *mockUserRepository, body []byte) {
				var resp struct {
					Status   string               `json:"status"`
					Data     []userdb.User        `json:"data"`
					Metadata api.ResponseMetadata `json:"metadata"`
				}
				require.NoError(t, json.Unmarshal(body, &resp))
				assert.Equal(t, "success", resp.Status)
				assert.Empty(t, resp.Data)
				assert.Equal(t, 0, resp.Metadata.Total)
			},
		},
		{
			name:           "Database error on FindMany returns 500",
			targetURL:      "/v1/users",
			mockRepo:       &mockUserRepository{users: createUserTestFixtures(), failOnFindMany: true},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to find users"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			h := &User{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			h.initialize()

			req := httptest.NewRequest(http.MethodGet, tt.targetURL, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			for _, exp := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), exp)
			}
			for _, notExp := range tt.notInBody {
				assert.NotContains(t, rec.Body.String(), notExp)
			}
			if tt.verify != nil {
				tt.verify(t, tt.mockRepo, rec.Body.Bytes())
			}
		})
	}
}

func TestUserMe(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	fixtures := createUserTestFixtures()
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	cameronID := uuid.MustParse("c0f8c245-1b3d-4d5f-9234-8c7d6e5f4a3b")

	tests := []struct {
		name           string
		setupAuth      func(c *echo.Context)
		mockRepo       *mockUserRepository
		expectedStatus int
		expectInBody   []string
		notInBody      []string
	}{
		{
			name: "Returns cached active user profile from middleware context",
			setupAuth: func(c *echo.Context) {
				v1.SetActiveUser(c, fixtures[jackID])
			},
			mockRepo:       &mockUserRepository{users: fixtures, failOnFind: true},
			expectedStatus: http.StatusOK,
			expectInBody: []string{
				jackID.String(),
				"jack.oneil@sgc.example.com",
				"Jack",
				"O'Neil",
				"Colonel",
			},
			notInBody: []string{
				"secret-salt-value",
				"secret-password-hash",
				"deleted_at",
			},
		},
		{
			name: "Falls back to JWT claims and repository FindActive",
			setupAuth: func(c *echo.Context) {
				c.Set("user", jwt.NewWithClaims(jwt.SigningMethodHS256, &token.Claims{ID: &jackID}))
			},
			mockRepo:       &mockUserRepository{users: fixtures},
			expectedStatus: http.StatusOK,
			expectInBody: []string{
				jackID.String(),
				"jack.oneil@sgc.example.com",
				"Jack",
			},
			notInBody: []string{
				"secret-salt-value",
				"secret-password-hash",
			},
		},
		{
			name:           "Missing auth context returns 401",
			setupAuth:      nil,
			mockRepo:       &mockUserRepository{users: fixtures},
			expectedStatus: http.StatusUnauthorized,
			expectInBody:   []string{v1.ErrorToken},
		},
		{
			name: "Inactive user on JWT fallback returns 401",
			setupAuth: func(c *echo.Context) {
				c.Set("user", jwt.NewWithClaims(jwt.SigningMethodHS256, &token.Claims{ID: &cameronID}))
			},
			mockRepo:       &mockUserRepository{users: fixtures},
			expectedStatus: http.StatusUnauthorized,
			expectInBody:   []string{v1.ErrorToken},
		},
		{
			name: "Database error on JWT fallback returns 401",
			setupAuth: func(c *echo.Context) {
				c.Set("user", jwt.NewWithClaims(jwt.SigningMethodHS256, &token.Claims{ID: &jackID}))
			},
			mockRepo:       &mockUserRepository{users: fixtures, failOnFind: true},
			expectedStatus: http.StatusUnauthorized,
			expectInBody:   []string{v1.ErrorToken},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			if tt.setupAuth != nil {
				g.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
					return func(c *echo.Context) error {
						tt.setupAuth(c)
						return next(c)
					}
				})
			}

			h := &User{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			h.initialize()

			req := httptest.NewRequest(http.MethodGet, "/v1/users/me", nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			for _, exp := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), exp)
			}
			for _, notExp := range tt.notInBody {
				assert.NotContains(t, rec.Body.String(), notExp)
			}
		})
	}
}

func TestUserShow(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	jackID := "05e7257a-b21c-11ee-9a7a-5ab75f0c1cab"
	cameronID := "c0f8c245-1b3d-4d5f-9234-8c7d6e5f4a3b"
	jonasID := "68b329da-9893-4d34-9d6b-549302554020"

	tests := []struct {
		name           string
		targetURL      string
		mockRepo       *mockUserRepository
		expectedStatus int
		expectInBody   []string
		notInBody      []string
	}{
		{
			name:           "Show existing active user profile",
			targetURL:      "/v1/users/" + jackID,
			mockRepo:       &mockUserRepository{users: createUserTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody: []string{
				jackID,
				"jack.oneil@sgc.example.com",
				"Jack",
				"O'Neil",
				"Colonel",
				"confirmed_at",
			},
			notInBody: []string{
				"secret-salt-value",
				"secret-password-hash",
				"deleted_at",
			},
		},
		{
			name:           "Show existing unconfirmed non-deleted user profile",
			targetURL:      "/v1/users/" + cameronID,
			mockRepo:       &mockUserRepository{users: createUserTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody: []string{
				cameronID,
				"cameron.mitchell@sgc.example.com",
				"Cameron",
				"Mitchell",
			},
			notInBody: []string{
				"confirmed_at",
				"deleted_at",
				"secret-salt-value",
				"secret-password-hash",
			},
		},
		{
			name:           "Show deleted user returns 404",
			targetURL:      "/v1/users/" + jonasID,
			mockRepo:       &mockUserRepository{users: createUserTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"user not found"},
		},
		{
			name:           "Show non-existent user UUID returns 404",
			targetURL:      "/v1/users/00000000-0000-0000-0000-000000000000",
			mockRepo:       &mockUserRepository{users: createUserTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"user not found"},
		},
		{
			name:           "Show with invalid UUID format returns 400",
			targetURL:      "/v1/users/invalid-uuid-format",
			mockRepo:       &mockUserRepository{users: createUserTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect user"},
		},
		{
			name:           "Database error on Find returns 404",
			targetURL:      "/v1/users/" + jackID,
			mockRepo:       &mockUserRepository{users: createUserTestFixtures(), failOnFind: true},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"user not found"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			h := &User{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			h.initialize()

			req := httptest.NewRequest(http.MethodGet, tt.targetURL, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			for _, exp := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), exp)
			}
			for _, notExp := range tt.notInBody {
				assert.NotContains(t, rec.Body.String(), notExp)
			}
		})
	}
}

func TestUserUpdate(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	cameronID := uuid.MustParse("c0f8c245-1b3d-4d5f-9234-8c7d6e5f4a3b")

	tests := []struct {
		name           string
		payload        string
		setupAuth      func(c *echo.Context, fixtures map[uuid.UUID]*userdb.User)
		failOnFind     bool
		failOnUpdate   bool
		expectedStatus int
		expectInBody   []string
		notInBody      []string
		verify         func(t *testing.T, repo *mockUserRepository, original *userdb.User, body []byte)
	}{
		{
			name:    "Updates own profile name, surname, and position with trimming",
			payload: `{"name":"  Jonathan  ","surname":"  O'Neill  ","position":"  Brigadier General  "}`,
			setupAuth: func(c *echo.Context, fixtures map[uuid.UUID]*userdb.User) {
				v1.SetActiveUser(c, fixtures[jackID])
			},
			expectedStatus: http.StatusOK,
			expectInBody: []string{
				jackID.String(),
				"jack.oneil@sgc.example.com",
				"Jonathan",
				"O'Neill",
				"Brigadier General",
			},
			notInBody: []string{
				"secret-salt-value",
				"secret-password-hash",
			},
			verify: func(t *testing.T, repo *mockUserRepository, _ *userdb.User, body []byte) {
				require.NotNil(t, repo.lastUpdated)
				assert.Equal(t, jackID, repo.lastUpdated.ID)
				assert.Equal(t, "Jonathan", repo.lastUpdated.Name)
				assert.Equal(t, "O'Neill", repo.lastUpdated.Surname)
				require.NotNil(t, repo.lastUpdated.Position)
				assert.Equal(t, "Brigadier General", *repo.lastUpdated.Position)
				assert.Equal(t, "jack.oneil@sgc.example.com", repo.lastUpdated.Email)
				assert.Equal(t, userdb.RoleOwner, repo.lastUpdated.Role)
				require.NotNil(t, repo.lastUpdated.UpdatedAt)

				var resp struct {
					Status string      `json:"status"`
					Data   userdb.User `json:"data"`
				}
				require.NoError(t, json.Unmarshal(body, &resp))
				assert.Equal(t, "success", resp.Status)
				assert.Equal(t, "Jonathan", resp.Data.Name)
				assert.Equal(t, "O'Neill", resp.Data.Surname)
				require.NotNil(t, resp.Data.Position)
				assert.Equal(t, "Brigadier General", *resp.Data.Position)
			},
		},
		{
			name:    "Clears position when null",
			payload: `{"name":"Jack","surname":"O'Neill","position":null}`,
			setupAuth: func(c *echo.Context, fixtures map[uuid.UUID]*userdb.User) {
				v1.SetActiveUser(c, fixtures[jackID])
			},
			expectedStatus: http.StatusOK,
			verify: func(t *testing.T, repo *mockUserRepository, _ *userdb.User, _ []byte) {
				require.NotNil(t, repo.lastUpdated)
				assert.Nil(t, repo.lastUpdated.Position)
			},
		},
		{
			name:    "Clears position when blank string",
			payload: `{"name":"Jack","surname":"O'Neill","position":"   "}`,
			setupAuth: func(c *echo.Context, fixtures map[uuid.UUID]*userdb.User) {
				v1.SetActiveUser(c, fixtures[jackID])
			},
			expectedStatus: http.StatusOK,
			verify: func(t *testing.T, repo *mockUserRepository, _ *userdb.User, _ []byte) {
				require.NotNil(t, repo.lastUpdated)
				assert.Nil(t, repo.lastUpdated.Position)
			},
		},
		{
			name:    "Ignores read-only fields such as email and role",
			payload: `{"name":"Jack","surname":"O'Neill","email":"apophis@goauld.example.com","role":1}`,
			setupAuth: func(c *echo.Context, fixtures map[uuid.UUID]*userdb.User) {
				v1.SetActiveUser(c, fixtures[jackID])
			},
			expectedStatus: http.StatusOK,
			verify: func(t *testing.T, repo *mockUserRepository, _ *userdb.User, _ []byte) {
				require.NotNil(t, repo.lastUpdated)
				assert.Equal(t, "jack.oneil@sgc.example.com", repo.lastUpdated.Email)
				assert.Equal(t, userdb.RoleOwner, repo.lastUpdated.Role)
			},
		},
		{
			name:    "Works with JWT fallback lookup",
			payload: `{"name":"Jack","surname":"O'Neill","position":"General"}`,
			setupAuth: func(c *echo.Context, _ map[uuid.UUID]*userdb.User) {
				c.Set("user", jwt.NewWithClaims(jwt.SigningMethodHS256, &token.Claims{ID: &jackID}))
			},
			expectedStatus: http.StatusOK,
			verify: func(t *testing.T, repo *mockUserRepository, _ *userdb.User, _ []byte) {
				require.NotNil(t, repo.lastUpdated)
				assert.Equal(t, "O'Neill", repo.lastUpdated.Surname)
				require.NotNil(t, repo.lastUpdated.Position)
				assert.Equal(t, "General", *repo.lastUpdated.Position)
			},
		},
		{
			name:           "Missing auth context returns 401",
			payload:        `{"name":"Jack","surname":"O'Neill"}`,
			setupAuth:      nil,
			expectedStatus: http.StatusUnauthorized,
			expectInBody:   []string{v1.ErrorToken},
		},
		{
			name:    "Inactive user on JWT fallback returns 401",
			payload: `{"name":"Cameron","surname":"Mitchell"}`,
			setupAuth: func(c *echo.Context, _ map[uuid.UUID]*userdb.User) {
				c.Set("user", jwt.NewWithClaims(jwt.SigningMethodHS256, &token.Claims{ID: &cameronID}))
			},
			expectedStatus: http.StatusUnauthorized,
			expectInBody:   []string{v1.ErrorToken},
		},
		{
			name:    "Invalid JSON payload returns 400",
			payload: `{"name":"Jack"`,
			setupAuth: func(c *echo.Context, fixtures map[uuid.UUID]*userdb.User) {
				v1.SetActiveUser(c, fixtures[jackID])
			},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect user data"},
		},
		{
			name:    "Short name returns 422",
			payload: `{"name":"Jo","surname":"O'Neill"}`,
			setupAuth: func(c *echo.Context, fixtures map[uuid.UUID]*userdb.User) {
				v1.SetActiveUser(c, fixtures[jackID])
			},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect user data"},
		},
		{
			name:    "Whitespace-only surname returns 422",
			payload: `{"name":"Jack","surname":"   "}`,
			setupAuth: func(c *echo.Context, fixtures map[uuid.UUID]*userdb.User) {
				v1.SetActiveUser(c, fixtures[jackID])
			},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect user data"},
		},
		{
			name:    "Too short position returns 422",
			payload: `{"name":"Jack","surname":"O'Neill","position":"SG"}`,
			setupAuth: func(c *echo.Context, fixtures map[uuid.UUID]*userdb.User) {
				v1.SetActiveUser(c, fixtures[jackID])
			},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect user data"},
		},
		{
			name:    "Too long name returns 422",
			payload: `{"name":"` + strings.Repeat("A", 64) + `","surname":"O'Neill"}`,
			setupAuth: func(c *echo.Context, fixtures map[uuid.UUID]*userdb.User) {
				v1.SetActiveUser(c, fixtures[jackID])
			},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect user data"},
		},
		{
			name:    "Database error on Update returns 500 without mutating original user",
			payload: `{"name":"Jonathan","surname":"O'Neill","position":"General"}`,
			setupAuth: func(c *echo.Context, fixtures map[uuid.UUID]*userdb.User) {
				v1.SetActiveUser(c, fixtures[jackID])
			},
			failOnUpdate:   true,
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to update user"},
			verify: func(t *testing.T, repo *mockUserRepository, original *userdb.User, _ []byte) {
				assert.Nil(t, repo.lastUpdated)
				assert.Equal(t, "Jack", original.Name)
				assert.Equal(t, "O'Neil", original.Surname)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixtures := createUserTestFixtures()
			repo := &mockUserRepository{
				users:        fixtures,
				failOnFind:   tt.failOnFind,
				failOnUpdate: tt.failOnUpdate,
			}

			e := echo.New()
			e.Validator = &api.Validator{Validator: validator.New()}
			g := e.Group("/v1")
			if tt.setupAuth != nil {
				g.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
					return func(c *echo.Context) error {
						tt.setupAuth(c, fixtures)
						return next(c)
					}
				})
			}

			h := &User{
				echo:       g,
				repository: repo,
				auditlog:   logger,
			}
			h.initialize()

			req := httptest.NewRequest(http.MethodPut, "/v1/users/me", strings.NewReader(tt.payload))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			for _, exp := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), exp)
			}
			for _, notExp := range tt.notInBody {
				assert.NotContains(t, rec.Body.String(), notExp)
			}
			if tt.verify != nil {
				tt.verify(t, repo, fixtures[jackID], rec.Body.Bytes())
			}
		})
	}
}

type mockPasswordResetRepository struct {
	failOnCreate bool
	lastCreated  *password.Reset
}

func (m *mockPasswordResetRepository) Create(pr *password.Reset) error {
	if m.failOnCreate {
		return errors.New("database error creating password reset")
	}
	copyReset := *pr
	m.lastCreated = &copyReset
	return nil
}

func (m *mockPasswordResetRepository) Find(id uuid.UUID) (*password.Reset, error) {
	return nil, errors.New("not found")
}

func (m *mockPasswordResetRepository) FindManyByUser(u *userdb.User, limit int) (*password.Resets, error) {
	empty := password.Resets{}
	return &empty, nil
}

func (m *mockPasswordResetRepository) Update(pr *password.Reset) error {
	return nil
}

type mockUserMailer struct {
	failOnSend bool
	sentUser   *userdb.User
	sentReset  *password.Reset
}

func (m *mockUserMailer) SendResetPassword(u *userdb.User, pr *password.Reset) error {
	if m.failOnSend {
		return errors.New("smtp connection failed")
	}
	uCopy := *u
	prCopy := *pr
	m.sentUser = &uCopy
	m.sentReset = &prCopy
	return nil
}

func TestUserCreate(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	now := time.Date(2026, 2, 5, 13, 12, 16, 0, time.UTC)

	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")   // RoleOwner (6)
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab") // RoleAdmin (4)
	danielID := uuid.MustParse("2b63b228-b21c-11ee-9a7a-5ab75f0c1cab") // RoleDefault (1)
	landryID := uuid.MustParse("3c74c339-c32d-11ee-9a7a-5ab75f0c1cab") // RoleManager (5)
	billingID := uuid.MustParse("4d85d440-d43e-11ee-9a7a-5ab75f0c1cab")

	managerUser := &userdb.User{
		ID:          landryID,
		Email:       "hank.landry@sgc.example.com",
		Name:        "Hank",
		Surname:     "Landry",
		Role:        userdb.RoleManager,
		CreatedAt:   now,
		ConfirmedAt: &now,
	}
	billingUser := &userdb.User{
		ID:          billingID,
		Email:       "walter.harriman@sgc.example.com",
		Name:        "Walter",
		Surname:     "Harriman",
		Role:        userdb.RoleBilling,
		CreatedAt:   now,
		ConfirmedAt: &now,
	}

	tests := []struct {
		name           string
		payload        string
		actor          func(fixtures map[uuid.UUID]*userdb.User) *userdb.User
		failOnCreate   bool
		failOnReset    bool
		failOnMail     bool
		expectedStatus int
		expectInBody   []string
		notInBody      []string
		verify         func(t *testing.T, repo *mockUserRepository, resetRepo *mockPasswordResetRepository, mailer *mockUserMailer, body []byte)
	}{
		{
			name:           "Owner creates default user with trimmed fields and onboarding password reset email",
			payload:        `{"email":"  George.Hammond@sgc.example.com  ","name":"  George  ","surname":"  Hammond  ","position":"  Major General  "}`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[jackID] },
			expectedStatus: http.StatusOK,
			expectInBody: []string{
				"george.hammond@sgc.example.com",
				"George",
				"Hammond",
				"Major General",
				"confirmed_at",
			},
			notInBody: []string{"password", "salt"},
			verify: func(t *testing.T, repo *mockUserRepository, resetRepo *mockPasswordResetRepository, mailer *mockUserMailer, body []byte) {
				require.NotNil(t, repo.lastCreated)
				assert.Equal(t, "george.hammond@sgc.example.com", repo.lastCreated.Email)
				assert.Equal(t, "George", repo.lastCreated.Name)
				assert.Equal(t, "Hammond", repo.lastCreated.Surname)
				require.NotNil(t, repo.lastCreated.Position)
				assert.Equal(t, "Major General", *repo.lastCreated.Position)
				assert.Equal(t, userdb.RoleDefault, repo.lastCreated.Role)
				assert.Len(t, repo.lastCreated.Salt, 16)
				assert.NotEmpty(t, repo.lastCreated.Password)
				assert.NotNil(t, repo.lastCreated.ConfirmedAt)

				require.NotNil(t, resetRepo.lastCreated)
				assert.Equal(t, repo.lastCreated.ID, resetRepo.lastCreated.UserID)
				assert.True(t, resetRepo.lastCreated.ExpireAt.After(resetRepo.lastCreated.CreatedAt.Add(23*time.Hour)))

				require.NotNil(t, mailer.sentUser)
				require.NotNil(t, mailer.sentReset)
				assert.Equal(t, repo.lastCreated.ID, mailer.sentUser.ID)
				assert.Equal(t, resetRepo.lastCreated.ID, mailer.sentReset.ID)

				var resp struct {
					Status string      `json:"status"`
					Data   userdb.User `json:"data"`
				}
				require.NoError(t, json.Unmarshal(body, &resp))
				assert.Equal(t, "success", resp.Status)
				assert.Equal(t, repo.lastCreated.ID, resp.Data.ID)
				assert.Equal(t, userdb.RoleDefault, resp.Data.Role)
			},
		},
		{
			name:           "Owner can assign RoleOwner",
			payload:        `{"email":"thor.asgard@sgc.example.com","name":"Thor","surname":"Asgard","role":6}`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[jackID] },
			expectedStatus: http.StatusOK,
			verify: func(t *testing.T, repo *mockUserRepository, _ *mockPasswordResetRepository, _ *mockUserMailer, _ []byte) {
				require.NotNil(t, repo.lastCreated)
				assert.Equal(t, userdb.RoleOwner, repo.lastCreated.Role)
			},
		},
		{
			name:           "Manager can assign RoleAdmin",
			payload:        `{"email":"elizabeth.weir@sgc.example.com","name":"Elizabeth","surname":"Weir","role":4}`,
			actor:          func(_ map[uuid.UUID]*userdb.User) *userdb.User { return managerUser },
			expectedStatus: http.StatusOK,
			verify: func(t *testing.T, repo *mockUserRepository, _ *mockPasswordResetRepository, _ *mockUserMailer, _ []byte) {
				require.NotNil(t, repo.lastCreated)
				assert.Equal(t, userdb.RoleAdmin, repo.lastCreated.Role)
			},
		},
		{
			name:           "Manager cannot assign RoleManager",
			payload:        `{"email":"elizabeth.weir@sgc.example.com","name":"Elizabeth","surname":"Weir","role":5}`,
			actor:          func(_ map[uuid.UUID]*userdb.User) *userdb.User { return managerUser },
			expectedStatus: http.StatusForbidden,
			expectInBody:   []string{"cannot assign requested role"},
		},
		{
			name:           "Manager cannot assign RoleOwner",
			payload:        `{"email":"elizabeth.weir@sgc.example.com","name":"Elizabeth","surname":"Weir","role":6}`,
			actor:          func(_ map[uuid.UUID]*userdb.User) *userdb.User { return managerUser },
			expectedStatus: http.StatusForbidden,
			expectInBody:   []string{"cannot assign requested role"},
		},
		{
			name:           "Admin can assign RoleBilling",
			payload:        `{"email":"rodney.mckay@sgc.example.com","name":"Rodney","surname":"McKay","position":"   ","role":3}`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[carterID] },
			expectedStatus: http.StatusOK,
			verify: func(t *testing.T, repo *mockUserRepository, _ *mockPasswordResetRepository, _ *mockUserMailer, _ []byte) {
				require.NotNil(t, repo.lastCreated)
				assert.Equal(t, userdb.RoleBilling, repo.lastCreated.Role)
				assert.Nil(t, repo.lastCreated.Position)
			},
		},
		{
			name:           "Admin cannot assign RoleAdmin",
			payload:        `{"email":"rodney.mckay@sgc.example.com","name":"Rodney","surname":"McKay","role":4}`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[carterID] },
			expectedStatus: http.StatusForbidden,
			expectInBody:   []string{"cannot assign requested role"},
		},
		{
			name:           "Admin cannot assign RoleManager",
			payload:        `{"email":"rodney.mckay@sgc.example.com","name":"Rodney","surname":"McKay","role":5}`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[carterID] },
			expectedStatus: http.StatusForbidden,
			expectInBody:   []string{"cannot assign requested role"},
		},
		{
			name:           "Default user is forbidden",
			payload:        `{"email":"george.hammond@sgc.example.com","name":"George","surname":"Hammond"}`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[danielID] },
			expectedStatus: http.StatusForbidden,
			expectInBody:   []string{"insufficient permissions"},
		},
		{
			name:           "Billing user is forbidden",
			payload:        `{"email":"george.hammond@sgc.example.com","name":"George","surname":"Hammond"}`,
			actor:          func(_ map[uuid.UUID]*userdb.User) *userdb.User { return billingUser },
			expectedStatus: http.StatusForbidden,
			expectInBody:   []string{"insufficient permissions"},
		},
		{
			name:           "Unauthenticated request returns 401",
			payload:        `{"email":"george.hammond@sgc.example.com","name":"George","surname":"Hammond"}`,
			actor:          nil,
			expectedStatus: http.StatusUnauthorized,
			expectInBody:   []string{v1.ErrorToken},
		},
		{
			name:           "Malformed JSON returns 400",
			payload:        `{"email":"george.hammond@sgc.example.com"`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[jackID] },
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect user data"},
		},
		{
			name:           "Invalid email returns 422",
			payload:        `{"email":"not-an-email","name":"George","surname":"Hammond"}`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[jackID] },
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect user data"},
		},
		{
			name:           "Invalid role out of range returns 422",
			payload:        `{"email":"george.hammond@sgc.example.com","name":"George","surname":"Hammond","role":9}`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[jackID] },
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect user data"},
		},
		{
			name:           "Duplicate email returns 422",
			payload:        `{"email":"samantha.carter@sgc.example.com","name":"Samantha","surname":"Carter"}`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[jackID] },
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"email address already in use"},
		},
		{
			name:           "Database error creating user returns 500",
			payload:        `{"email":"george.hammond@sgc.example.com","name":"George","surname":"Hammond"}`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[jackID] },
			failOnCreate:   true,
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to create user"},
		},
		{
			name:           "Database error creating password reset returns 500",
			payload:        `{"email":"george.hammond@sgc.example.com","name":"George","surname":"Hammond"}`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[jackID] },
			failOnReset:    true,
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to create password reset token"},
		},
		{
			name:           "Mailer failure returns 500",
			payload:        `{"email":"george.hammond@sgc.example.com","name":"George","surname":"Hammond"}`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[jackID] },
			failOnMail:     true,
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to send password reset email"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixtures := createUserTestFixtures()
			repo := &mockUserRepository{
				users:        fixtures,
				failOnCreate: tt.failOnCreate,
			}
			resetRepo := &mockPasswordResetRepository{failOnCreate: tt.failOnReset}
			mailer := &mockUserMailer{failOnSend: tt.failOnMail}

			e := echo.New()
			e.Validator = &api.Validator{Validator: validator.New()}
			g := e.Group("/v1")
			if tt.actor != nil {
				actor := tt.actor(fixtures)
				g.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
					return func(c *echo.Context) error {
						v1.SetActiveUser(c, actor)
						return next(c)
					}
				})
			}

			h := &User{
				echo:          g,
				repository:    repo,
				passwordReset: resetRepo,
				mailer:        mailer,
				secret:        "sgc-test-secret",
				auditlog:      logger,
			}
			h.initialize()

			req := httptest.NewRequest(http.MethodPost, "/v1/users", strings.NewReader(tt.payload))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			req.Header.Set("User-Agent", "SGC-Terminal/1.0")
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			for _, exp := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), exp)
			}
			for _, notExp := range tt.notInBody {
				assert.NotContains(t, rec.Body.String(), notExp)
			}
			if tt.verify != nil {
				tt.verify(t, repo, resetRepo, mailer, rec.Body.Bytes())
			}
		})
	}
}

func TestUserDestroy(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	now := time.Date(2026, 2, 5, 13, 12, 16, 0, time.UTC)

	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")    // RoleOwner (6)
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")  // RoleAdmin (4)
	danielID := uuid.MustParse("2b63b228-b21c-11ee-9a7a-5ab75f0c1cab")  // RoleDefault (1)
	jonasID := uuid.MustParse("68b329da-9893-4d34-9d6b-549302554020")   // Deleted
	landryID := uuid.MustParse("3c74c339-c32d-11ee-9a7a-5ab75f0c1cab")  // RoleManager (5)
	thorID := uuid.MustParse("5e96e551-e54f-11ee-9a7a-5ab75f0c1cab")    // RoleOwner (6)
	fraiserID := uuid.MustParse("7c8f9a0b-1234-4567-8901-abcdef123456") // RoleAdmin (4)

	buildFixtures := func() map[uuid.UUID]*userdb.User {
		f := createUserTestFixtures()
		f[landryID] = &userdb.User{
			ID:          landryID,
			Email:       "hank.landry@sgc.example.com",
			Name:        "Hank",
			Surname:     "Landry",
			Role:        userdb.RoleManager,
			CreatedAt:   now,
			ConfirmedAt: &now,
		}
		f[thorID] = &userdb.User{
			ID:          thorID,
			Email:       "thor.asgard@sgc.example.com",
			Name:        "Thor",
			Surname:     "Asgard",
			Role:        userdb.RoleOwner,
			CreatedAt:   now,
			ConfirmedAt: &now,
		}
		f[fraiserID] = &userdb.User{
			ID:          fraiserID,
			Email:       "janet.fraiser@sgc.example.com",
			Name:        "Janet",
			Surname:     "Fraiser",
			Role:        userdb.RoleAdmin,
			CreatedAt:   now,
			ConfirmedAt: &now,
		}
		return f
	}

	tests := []struct {
		name           string
		paramID        string
		actorID        *uuid.UUID
		failOnDelete   bool
		expectedStatus int
		expectInBody   []string
		verify         func(t *testing.T, repo *mockUserRepository, body []byte)
	}{
		{
			name:           "Admin deletes lower-role user",
			paramID:        danielID.String(),
			actorID:        &carterID,
			expectedStatus: http.StatusOK,
			expectInBody:   []string{danielID.String(), "daniel.jackson@sgc.example.com", "deleted_at"},
			verify: func(t *testing.T, repo *mockUserRepository, body []byte) {
				require.NotNil(t, repo.lastDeleted)
				assert.Equal(t, danielID, repo.lastDeleted.ID)
				assert.NotNil(t, repo.lastDeleted.DeletedAt)
			},
		},
		{
			name:           "Admin cannot delete another Admin",
			paramID:        fraiserID.String(),
			actorID:        &carterID,
			expectedStatus: http.StatusForbidden,
			expectInBody:   []string{"cannot delete user with requested role"},
		},
		{
			name:           "Admin cannot delete Manager",
			paramID:        landryID.String(),
			actorID:        &carterID,
			expectedStatus: http.StatusForbidden,
			expectInBody:   []string{"cannot delete user with requested role"},
		},
		{
			name:           "Manager deletes Admin",
			paramID:        carterID.String(),
			actorID:        &landryID,
			expectedStatus: http.StatusOK,
			verify: func(t *testing.T, repo *mockUserRepository, _ []byte) {
				require.NotNil(t, repo.lastDeleted)
				assert.Equal(t, carterID, repo.lastDeleted.ID)
				assert.NotNil(t, repo.lastDeleted.DeletedAt)
			},
		},
		{
			name:           "Manager cannot delete Owner",
			paramID:        jackID.String(),
			actorID:        &landryID,
			expectedStatus: http.StatusForbidden,
			expectInBody:   []string{"cannot delete user with requested role"},
		},
		{
			name:           "Owner deletes another Owner",
			paramID:        thorID.String(),
			actorID:        &jackID,
			expectedStatus: http.StatusOK,
			verify: func(t *testing.T, repo *mockUserRepository, _ []byte) {
				require.NotNil(t, repo.lastDeleted)
				assert.Equal(t, thorID, repo.lastDeleted.ID)
				assert.NotNil(t, repo.lastDeleted.DeletedAt)
			},
		},
		{
			name:           "Owner cannot delete own account",
			paramID:        jackID.String(),
			actorID:        &jackID,
			expectedStatus: http.StatusForbidden,
			expectInBody:   []string{"cannot delete own account"},
		},
		{
			name:           "Admin cannot delete own account",
			paramID:        carterID.String(),
			actorID:        &carterID,
			expectedStatus: http.StatusForbidden,
			expectInBody:   []string{"cannot delete own account"},
		},
		{
			name:           "Default user is forbidden",
			paramID:        carterID.String(),
			actorID:        &danielID,
			expectedStatus: http.StatusForbidden,
			expectInBody:   []string{"insufficient permissions"},
		},
		{
			name:           "Unauthenticated request returns 401",
			paramID:        danielID.String(),
			actorID:        nil,
			expectedStatus: http.StatusUnauthorized,
			expectInBody:   []string{v1.ErrorToken},
		},
		{
			name:           "Invalid UUID returns 400",
			paramID:        "not-a-uuid",
			actorID:        &jackID,
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect user"},
		},
		{
			name:           "Already deleted user returns 404",
			paramID:        jonasID.String(),
			actorID:        &jackID,
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"user not found"},
		},
		{
			name:           "Non-existent user returns 404",
			paramID:        "99999999-9999-4999-8999-999999999999",
			actorID:        &jackID,
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"user not found"},
		},
		{
			name:           "Database error returns 500",
			paramID:        danielID.String(),
			actorID:        &jackID,
			failOnDelete:   true,
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to delete user"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixtures := buildFixtures()
			repo := &mockUserRepository{
				users:        fixtures,
				failOnDelete: tt.failOnDelete,
			}

			e := echo.New()
			g := e.Group("/v1")
			if tt.actorID != nil {
				actor := fixtures[*tt.actorID]
				g.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
					return func(c *echo.Context) error {
						v1.SetActiveUser(c, actor)
						return next(c)
					}
				})
			}

			h := &User{
				echo:       g,
				repository: repo,
				auditlog:   logger,
			}
			h.initialize()

			req := httptest.NewRequest(http.MethodDelete, "/v1/users/"+tt.paramID, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			for _, exp := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), exp)
			}
			if tt.verify != nil {
				tt.verify(t, repo, rec.Body.Bytes())
			}
		})
	}
}
