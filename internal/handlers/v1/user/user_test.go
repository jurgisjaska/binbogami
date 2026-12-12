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
	v1 "github.com/jurgisjaska/binbogami/internal/handlers/v1"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockUserRepository struct {
	users          map[uuid.UUID]*userdb.User
	failOnFind     bool
	failOnFindMany bool
	failOnUpdate   bool
	lastRequest    *api.Request
	lastUpdated    *userdb.User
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
func (m *mockUserRepository) FindByEmail(e string) (*userdb.User, error)           { return nil, nil }
func (m *mockUserRepository) Create(u *userdb.User) error                          { return nil }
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
