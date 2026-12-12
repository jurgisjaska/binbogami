package user

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/jurgisjaska/binbogami/internal/api"
	um "github.com/jurgisjaska/binbogami/internal/api/models/user"
	"github.com/jurgisjaska/binbogami/internal/api/openapi"
	userdb "github.com/jurgisjaska/binbogami/internal/database/user"
	ud "github.com/jurgisjaska/binbogami/internal/database/user/configuration"
	v1 "github.com/jurgisjaska/binbogami/internal/handlers/v1"
	"github.com/jurgisjaska/binbogami/internal/service/storage"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var echoParamPattern = regexp.MustCompile(`:([A-Za-z0-9_]+)`)

type mockConfigurationRepository struct {
	failOnUpsert bool
}

func (m *mockConfigurationRepository) Upsert(model *um.SetConfigurationRequest) (*ud.Configuration, error) {
	if m.failOnUpsert {
		return nil, errors.New("database error upserting configuration")
	}

	id := uuid.MustParse("7c8f9a0b-1234-4567-8901-abcdef123456")
	return &ud.Configuration{
		ID:            &id,
		Configuration: model.Configuration,
		Value:         model.Value,
		UserID:        model.UserID,
		CreatedAt:     time.Date(2026, 2, 5, 13, 12, 16, 0, time.UTC),
	}, nil
}

func loadUserOpenAPISpec(t *testing.T) *openapi3.T {
	t.Helper()

	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = true
	loader.ReadFromURIFunc = func(_ *openapi3.Loader, uri *url.URL) ([]byte, error) {
		clean := strings.TrimPrefix(path.Clean(uri.Path), "/")
		return openapi.Files.ReadFile(clean)
	}

	data, err := openapi.Files.ReadFile(string(openapi.User))
	require.NoError(t, err)

	doc, err := loader.LoadFromDataWithPath(data, &url.URL{Path: "/" + string(openapi.User)})
	require.NoError(t, err)
	require.NoError(t, doc.Validate(context.Background()))

	return doc
}

func echoPathToOpenAPI(p string) string {
	return echoParamPattern.ReplaceAllString(p, `{$1}`)
}

func TestUserOpenAPIRouteParity(t *testing.T) {
	doc := loadUserOpenAPISpec(t)

	e := echo.New()
	g := e.Group("/v1")
	CreateUser(g, &sqlx.DB{}, &mockStorage{}, &mockUserMailer{}, "sgc-secret", slog.New(slog.DiscardHandler))
	CreateInvitation(g, &sqlx.DB{}, &mockInvitationMailer{}, slog.New(slog.DiscardHandler))
	CreateConfiguration(g, &sqlx.DB{})

	echoRoutes := make(map[string]struct{})
	for _, r := range e.Router().Routes() {
		key := fmt.Sprintf("%s %s", r.Method, echoPathToOpenAPI(r.Path))
		echoRoutes[key] = struct{}{}
	}

	specRoutes := make(map[string]struct{})
	for p, pathItem := range doc.Paths.Map() {
		for method := range pathItem.Operations() {
			key := fmt.Sprintf("%s %s", method, p)
			specRoutes[key] = struct{}{}
		}
	}

	assert.Equal(t, specRoutes, echoRoutes, "registered Echo routes must match internal/api/openapi/user.yaml")
}

func TestUserOpenAPIContract(t *testing.T) {
	doc := loadUserOpenAPISpec(t)
	router, err := gorillamux.NewRouter(doc)
	require.NoError(t, err)

	const baseURL = "http://localhost:8103"
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	danielID := uuid.MustParse("2b63b228-b21c-11ee-9a7a-5ab75f0c1cab")
	missingID := "99999999-9999-4999-8999-999999999999"
	pendingInvID := "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11"
	adminInvID := "0685f091-63c3-4d24-8765-e35680621101"
	jackPic := "pictures/05e7257a-b21c-11ee-9a7a-5ab75f0c1cab/avatar.png"

	fixturesWithPicture := func() map[uuid.UUID]*userdb.User {
		fixtures := createUserTestFixtures()
		pic := jackPic
		fixtures[jackID].Picture = &pic
		return fixtures
	}

	authValidator := func(_ context.Context, input *openapi3filter.AuthenticationInput) error {
		authHeader := input.RequestValidationInput.Request.Header.Get(echo.HeaderAuthorization)
		if !strings.HasPrefix(authHeader, "Bearer ") {
			return errors.New("missing bearer token")
		}
		return nil
	}

	tests := []struct {
		name            string
		buildReq        func(t *testing.T) (*http.Request, []byte)
		authUserID      *uuid.UUID
		mockRepo        *mockUserRepository
		mockResetRepo   *mockPasswordResetRepository
		mockUserMail    *mockUserMailer
		mockInvRepo     *mockInvitationRepository
		mockInvMail     *mockInvitationMailer
		mockStore       *mockStorage
		mockConfigRepo  *mockConfigurationRepository
		maxPictureBytes int64
		wantStatus      int
		validateRequest bool
	}{
		{
			name: "GET /v1/users 200 paginated list",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/users?page=1&limit=25&sort=name&order=asc&search=colonel", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "GET /v1/users 200 empty list",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/users?search=apophis", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "GET /v1/users 500 database error",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/users", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{failOnFindMany: true},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusInternalServerError,
			validateRequest: true,
		},
		{
			name: "POST /v1/users 200 owner creates user",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"email":"george.hammond@sgc.example.com","name":"George","surname":"Hammond","position":"Major General","role":4}`)
				req := httptest.NewRequest(http.MethodPost, baseURL+"/v1/users", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, body
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "POST /v1/users 200 owner creates user with null role defaulting to default",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"email":"hank.landry@sgc.example.com","name":"Hank","surname":"Landry","role":null}`)
				req := httptest.NewRequest(http.MethodPost, baseURL+"/v1/users", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, body
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "POST /v1/users 400 malformed JSON",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"email":"george.hammond@sgc.example.com"`)
				req := httptest.NewRequest(http.MethodPost, baseURL+"/v1/users", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, body
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusBadRequest,
			validateRequest: false,
		},
		{
			name: "POST /v1/users 401 unauthenticated",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"email":"george.hammond@sgc.example.com","name":"George","surname":"Hammond"}`)
				req := httptest.NewRequest(http.MethodPost, baseURL+"/v1/users", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				return req, body
			},
			authUserID:      nil,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusUnauthorized,
			validateRequest: false,
		},
		{
			name: "POST /v1/users 403 non-admin forbidden",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"email":"george.hammond@sgc.example.com","name":"George","surname":"Hammond"}`)
				req := httptest.NewRequest(http.MethodPost, baseURL+"/v1/users", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, body
			},
			authUserID:      &danielID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusForbidden,
			validateRequest: true,
		},
		{
			name: "POST /v1/users 403 admin cannot assign admin role",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"email":"george.hammond@sgc.example.com","name":"George","surname":"Hammond","role":4}`)
				req := httptest.NewRequest(http.MethodPost, baseURL+"/v1/users", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, body
			},
			authUserID:      &carterID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusForbidden,
			validateRequest: true,
		},
		{
			name: "POST /v1/users 422 duplicate email",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"email":"samantha.carter@sgc.example.com","name":"Samantha","surname":"Carter"}`)
				req := httptest.NewRequest(http.MethodPost, baseURL+"/v1/users", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, body
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusUnprocessableEntity,
			validateRequest: true,
		},
		{
			name: "POST /v1/users 500 mailer failure",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"email":"george.hammond@sgc.example.com","name":"George","surname":"Hammond"}`)
				req := httptest.NewRequest(http.MethodPost, baseURL+"/v1/users", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, body
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockUserMail:    &mockUserMailer{failOnSend: true},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusInternalServerError,
			validateRequest: true,
		},
		{
			name: "GET /v1/users/invitations 200 paginated list",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/users/invitations?status=pending&page=1&limit=25", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockInvRepo:     &mockInvitationRepository{invitations: createInvitationTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "GET /v1/users/invitations 401 unauthenticated",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				return httptest.NewRequest(http.MethodGet, baseURL+"/v1/users/invitations", nil), nil
			},
			authUserID:      nil,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockInvRepo:     &mockInvitationRepository{invitations: createInvitationTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusUnauthorized,
			validateRequest: false,
		},
		{
			name: "GET /v1/users/invitations 403 non-admin forbidden",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/users/invitations", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &danielID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockInvRepo:     &mockInvitationRepository{invitations: createInvitationTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusForbidden,
			validateRequest: true,
		},
		{
			name: "GET /v1/users/invitations 500 database error",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/users/invitations", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockInvRepo:     &mockInvitationRepository{failOnFindMany: true},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusInternalServerError,
			validateRequest: true,
		},
		{
			name: "POST /v1/users/invitations 200 creates invitation",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"email":"walter.harriman@sgc.example.com","role":3}`)
				req := httptest.NewRequest(http.MethodPost, baseURL+"/v1/users/invitations", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, body
			},
			authUserID:      &carterID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockInvRepo:     &mockInvitationRepository{invitations: createInvitationTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "POST /v1/users/invitations 400 malformed JSON",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"email":"walter.harriman@sgc.example.com"`)
				req := httptest.NewRequest(http.MethodPost, baseURL+"/v1/users/invitations", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, body
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockInvRepo:     &mockInvitationRepository{invitations: createInvitationTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusBadRequest,
			validateRequest: false,
		},
		{
			name: "POST /v1/users/invitations 401 unauthenticated",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"email":"walter.harriman@sgc.example.com","role":null}`)
				req := httptest.NewRequest(http.MethodPost, baseURL+"/v1/users/invitations", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				return req, body
			},
			authUserID:      nil,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockInvRepo:     &mockInvitationRepository{invitations: createInvitationTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusUnauthorized,
			validateRequest: false,
		},
		{
			name: "POST /v1/users/invitations 403 admin cannot assign admin role",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"email":"walter.harriman@sgc.example.com","role":4}`)
				req := httptest.NewRequest(http.MethodPost, baseURL+"/v1/users/invitations", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, body
			},
			authUserID:      &carterID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockInvRepo:     &mockInvitationRepository{invitations: createInvitationTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusForbidden,
			validateRequest: true,
		},
		{
			name: "POST /v1/users/invitations 422 active invitation exists",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"email":"george.hammond@sgc.example.com","role":2}`)
				req := httptest.NewRequest(http.MethodPost, baseURL+"/v1/users/invitations", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, body
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockInvRepo:     &mockInvitationRepository{invitations: createInvitationTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusUnprocessableEntity,
			validateRequest: true,
		},
		{
			name: "POST /v1/users/invitations 500 mailer failure",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"email":"walter.harriman@sgc.example.com"}`)
				req := httptest.NewRequest(http.MethodPost, baseURL+"/v1/users/invitations", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, body
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockInvRepo:     &mockInvitationRepository{invitations: createInvitationTestFixtures()},
			mockInvMail:     &mockInvitationMailer{failOnSend: true},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusInternalServerError,
			validateRequest: true,
		},
		{
			name: "DELETE /v1/users/invitations/{id} 200 revokes invitation",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodDelete, baseURL+"/v1/users/invitations/"+pendingInvID, nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockInvRepo:     &mockInvitationRepository{invitations: createInvitationTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "DELETE /v1/users/invitations/{id} 400 invalid UUID",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodDelete, baseURL+"/v1/users/invitations/not-a-uuid", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockInvRepo:     &mockInvitationRepository{invitations: createInvitationTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusBadRequest,
			validateRequest: false,
		},
		{
			name: "DELETE /v1/users/invitations/{id} 401 unauthenticated",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				return httptest.NewRequest(http.MethodDelete, baseURL+"/v1/users/invitations/"+pendingInvID, nil), nil
			},
			authUserID:      nil,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockInvRepo:     &mockInvitationRepository{invitations: createInvitationTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusUnauthorized,
			validateRequest: false,
		},
		{
			name: "DELETE /v1/users/invitations/{id} 403 admin cannot revoke admin invitation",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodDelete, baseURL+"/v1/users/invitations/"+adminInvID, nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockInvRepo:     &mockInvitationRepository{invitations: createInvitationTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusForbidden,
			validateRequest: true,
		},
		{
			name: "DELETE /v1/users/invitations/{id} 404 not found",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodDelete, baseURL+"/v1/users/invitations/"+missingID, nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockInvRepo:     &mockInvitationRepository{invitations: createInvitationTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusNotFound,
			validateRequest: true,
		},
		{
			name: "DELETE /v1/users/invitations/{id} 500 database error",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodDelete, baseURL+"/v1/users/invitations/"+pendingInvID, nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockInvRepo:     &mockInvitationRepository{invitations: createInvitationTestFixtures(), failOnUpdate: true},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusInternalServerError,
			validateRequest: true,
		},
		{
			name: "GET /v1/users/me 200 current user",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/users/me", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: fixturesWithPicture()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "GET /v1/users/me 401 unauthenticated",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				return httptest.NewRequest(http.MethodGet, baseURL+"/v1/users/me", nil), nil
			},
			authUserID:      nil,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusUnauthorized,
			validateRequest: false,
		},
		{
			name: "PUT /v1/users/me 200 updates profile",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"name":"Jonathan","surname":"O'Neill","position":"Brigadier General"}`)
				req := httptest.NewRequest(http.MethodPut, baseURL+"/v1/users/me", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, body
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "PUT /v1/users/me 200 clears position with null",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"name":"Jonathan","surname":"O'Neill","position":null}`)
				req := httptest.NewRequest(http.MethodPut, baseURL+"/v1/users/me", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, body
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "PUT /v1/users/me 400 malformed JSON",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"name":"Jonathan"`)
				req := httptest.NewRequest(http.MethodPut, baseURL+"/v1/users/me", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, body
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusBadRequest,
			validateRequest: false,
		},
		{
			name: "PUT /v1/users/me 401 unauthenticated",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"name":"Jonathan","surname":"O'Neill"}`)
				req := httptest.NewRequest(http.MethodPut, baseURL+"/v1/users/me", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				return req, body
			},
			authUserID:      nil,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusUnauthorized,
			validateRequest: false,
		},
		{
			name: "PUT /v1/users/me 422 validation error",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"name":"Jo","surname":"O'Neill"}`)
				req := httptest.NewRequest(http.MethodPut, baseURL+"/v1/users/me", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, body
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusUnprocessableEntity,
			validateRequest: false,
		},
		{
			name: "PUT /v1/users/me 500 database failure",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"name":"Jonathan","surname":"O'Neill"}`)
				req := httptest.NewRequest(http.MethodPut, baseURL+"/v1/users/me", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, body
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures(), failOnUpdate: true},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusInternalServerError,
			validateRequest: true,
		},
		{
			name: "GET /v1/users/me/picture 200 inline PNG stream",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/users/me/picture", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: fixturesWithPicture()},
			mockStore:       &mockStorage{openBody: samplePNG, openContentType: "image/png"},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "GET /v1/users/me/picture 200 attachment stream",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/users/me/picture?download=true", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: fixturesWithPicture()},
			mockStore:       &mockStorage{openBody: samplePNG, openContentType: "image/png"},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "GET /v1/users/me/picture 401 unauthenticated",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				return httptest.NewRequest(http.MethodGet, baseURL+"/v1/users/me/picture", nil), nil
			},
			authUserID:      nil,
			mockRepo:        &mockUserRepository{users: fixturesWithPicture()},
			mockStore:       &mockStorage{openBody: samplePNG, openContentType: "image/png"},
			wantStatus:      http.StatusUnauthorized,
			validateRequest: false,
		},
		{
			name: "GET /v1/users/me/picture 404 picture not set",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/users/me/picture", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusNotFound,
			validateRequest: true,
		},
		{
			name: "GET /v1/users/me/picture 500 storage failure",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/users/me/picture", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: fixturesWithPicture()},
			mockStore:       &mockStorage{openErr: errors.New("seaweedfs offline")},
			wantStatus:      http.StatusInternalServerError,
			validateRequest: true,
		},
		{
			name: "POST /v1/users/me/picture 200 uploads PNG",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := buildPictureMultipartRequest(t, baseURL+"/v1/users/me/picture", "file", "jack_oneill.png", samplePNG)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				body, err := io.ReadAll(req.Body)
				require.NoError(t, err)
				req.Body = io.NopCloser(bytes.NewReader(body))
				return req, body
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "POST /v1/users/me/picture 400 missing file field",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := buildPictureMultipartRequest(t, baseURL+"/v1/users/me/picture", "", "", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				body, err := io.ReadAll(req.Body)
				require.NoError(t, err)
				req.Body = io.NopCloser(bytes.NewReader(body))
				return req, body
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusBadRequest,
			validateRequest: false,
		},
		{
			name: "POST /v1/users/me/picture 401 unauthenticated",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := buildPictureMultipartRequest(t, baseURL+"/v1/users/me/picture", "file", "jack.png", samplePNG)
				body, err := io.ReadAll(req.Body)
				require.NoError(t, err)
				req.Body = io.NopCloser(bytes.NewReader(body))
				return req, body
			},
			authUserID:      nil,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusUnauthorized,
			validateRequest: false,
		},
		{
			name: "POST /v1/users/me/picture 413 oversized file",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := buildPictureMultipartRequest(t, baseURL+"/v1/users/me/picture", "file", "jack.png", samplePNG)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				body, err := io.ReadAll(req.Body)
				require.NoError(t, err)
				req.Body = io.NopCloser(bytes.NewReader(body))
				return req, body
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			maxPictureBytes: 8,
			wantStatus:      http.StatusRequestEntityTooLarge,
			validateRequest: true,
		},
		{
			name: "POST /v1/users/me/picture 422 unsupported file type",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := buildPictureMultipartRequest(t, baseURL+"/v1/users/me/picture", "file", "mission.pdf", samplePDF)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				body, err := io.ReadAll(req.Body)
				require.NoError(t, err)
				req.Body = io.NopCloser(bytes.NewReader(body))
				return req, body
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusUnprocessableEntity,
			validateRequest: true,
		},
		{
			name: "POST /v1/users/me/picture 500 storage upload failure",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := buildPictureMultipartRequest(t, baseURL+"/v1/users/me/picture", "file", "jack.png", samplePNG)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				body, err := io.ReadAll(req.Body)
				require.NoError(t, err)
				req.Body = io.NopCloser(bytes.NewReader(body))
				return req, body
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{uploadErr: errors.New("seaweedfs offline")},
			wantStatus:      http.StatusInternalServerError,
			validateRequest: true,
		},
		{
			name: "DELETE /v1/users/me/picture 200 deletes picture",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodDelete, baseURL+"/v1/users/me/picture", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: fixturesWithPicture()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "DELETE /v1/users/me/picture 401 unauthenticated",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				return httptest.NewRequest(http.MethodDelete, baseURL+"/v1/users/me/picture", nil), nil
			},
			authUserID:      nil,
			mockRepo:        &mockUserRepository{users: fixturesWithPicture()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusUnauthorized,
			validateRequest: false,
		},
		{
			name: "DELETE /v1/users/me/picture 404 picture not set",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodDelete, baseURL+"/v1/users/me/picture", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusNotFound,
			validateRequest: true,
		},
		{
			name: "DELETE /v1/users/me/picture 500 database failure",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodDelete, baseURL+"/v1/users/me/picture", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: fixturesWithPicture(), failOnUpdate: true},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusInternalServerError,
			validateRequest: true,
		},
		{
			name: "GET /v1/users/{id} 200 active user",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/users/"+jackID.String(), nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: fixturesWithPicture()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "GET /v1/users/{id} 400 invalid UUID",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/users/not-a-uuid", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusBadRequest,
			validateRequest: false,
		},
		{
			name: "GET /v1/users/{id} 404 not found",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/users/"+missingID, nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusNotFound,
			validateRequest: true,
		},
		{
			name: "DELETE /v1/users/{id} 200 deletes user",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodDelete, baseURL+"/v1/users/"+danielID.String(), nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "DELETE /v1/users/{id} 400 invalid UUID",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodDelete, baseURL+"/v1/users/not-a-uuid", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusBadRequest,
			validateRequest: false,
		},
		{
			name: "DELETE /v1/users/{id} 401 unauthenticated",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				return httptest.NewRequest(http.MethodDelete, baseURL+"/v1/users/"+danielID.String(), nil), nil
			},
			authUserID:      nil,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusUnauthorized,
			validateRequest: false,
		},
		{
			name: "DELETE /v1/users/{id} 403 self deletion forbidden",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodDelete, baseURL+"/v1/users/"+jackID.String(), nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusForbidden,
			validateRequest: true,
		},
		{
			name: "DELETE /v1/users/{id} 403 admin cannot delete owner",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodDelete, baseURL+"/v1/users/"+jackID.String(), nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusForbidden,
			validateRequest: true,
		},
		{
			name: "DELETE /v1/users/{id} 404 not found",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodDelete, baseURL+"/v1/users/"+missingID, nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusNotFound,
			validateRequest: true,
		},
		{
			name: "DELETE /v1/users/{id} 500 database failure",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodDelete, baseURL+"/v1/users/"+danielID.String(), nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures(), failOnDelete: true},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusInternalServerError,
			validateRequest: true,
		},
		{
			name: "GET /v1/users/{id}/picture 200 inline PNG stream",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/users/"+jackID.String()+"/picture", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockUserRepository{users: fixturesWithPicture()},
			mockStore:       &mockStorage{openBody: samplePNG, openContentType: "image/png"},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "GET /v1/users/{id}/picture 400 invalid UUID",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/users/not-a-uuid/picture", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockUserRepository{users: fixturesWithPicture()},
			mockStore:       &mockStorage{},
			wantStatus:      http.StatusBadRequest,
			validateRequest: false,
		},
		{
			name: "GET /v1/users/{id}/picture 404 missing storage object",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/users/"+jackID.String()+"/picture", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockUserRepository{users: fixturesWithPicture()},
			mockStore:       &mockStorage{openErr: storage.ErrNotFound},
			wantStatus:      http.StatusNotFound,
			validateRequest: true,
		},
		{
			name: "GET /v1/users/{id}/picture 500 storage failure",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/users/"+jackID.String()+"/picture", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockUserRepository{users: fixturesWithPicture()},
			mockStore:       &mockStorage{openErr: errors.New("seaweedfs offline")},
			wantStatus:      http.StatusInternalServerError,
			validateRequest: true,
		},
		{
			name: "PUT /v1/users/configurations 200 upserts configuration",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"configuration":1,"value":"dark"}`)
				req := httptest.NewRequest(http.MethodPut, baseURL+"/v1/users/configurations", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, body
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			mockConfigRepo:  &mockConfigurationRepository{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "PUT /v1/users/configurations 400 validation failure",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"configuration":0,"value":""}`)
				req := httptest.NewRequest(http.MethodPut, baseURL+"/v1/users/configurations", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, body
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			mockConfigRepo:  &mockConfigurationRepository{},
			wantStatus:      http.StatusBadRequest,
			validateRequest: false,
		},
		{
			name: "PUT /v1/users/configurations 400 repository failure",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"configuration":1,"value":"dark"}`)
				req := httptest.NewRequest(http.MethodPut, baseURL+"/v1/users/configurations", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, body
			},
			authUserID:      &jackID,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			mockConfigRepo:  &mockConfigurationRepository{failOnUpsert: true},
			wantStatus:      http.StatusBadRequest,
			validateRequest: true,
		},
		{
			name: "PUT /v1/users/configurations 401 unauthenticated",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				body := []byte(`{"configuration":1,"value":"dark"}`)
				req := httptest.NewRequest(http.MethodPut, baseURL+"/v1/users/configurations", bytes.NewReader(body))
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
				return req, body
			},
			authUserID:      nil,
			mockRepo:        &mockUserRepository{users: createUserTestFixtures()},
			mockStore:       &mockStorage{},
			mockConfigRepo:  &mockConfigurationRepository{},
			wantStatus:      http.StatusUnauthorized,
			validateRequest: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			e.HTTPErrorHandler = api.CustomHTTPErrorHandler
			e.Validator = &api.Validator{Validator: validator.New()}
			g := e.Group("/v1")
			if tt.authUserID != nil {
				g.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
					return func(c *echo.Context) error {
						if u, ok := tt.mockRepo.users[*tt.authUserID]; ok {
							v1.SetActiveUser(c, u)
						}
						return next(c)
					}
				})
			}

			resetRepo := tt.mockResetRepo
			if resetRepo == nil {
				resetRepo = &mockPasswordResetRepository{}
			}
			userMail := tt.mockUserMail
			if userMail == nil {
				userMail = &mockUserMailer{}
			}
			uh := &User{
				echo:            g,
				repository:      tt.mockRepo,
				passwordReset:   resetRepo,
				mailer:          userMail,
				secret:          "sgc-test-secret",
				storage:         tt.mockStore,
				auditlog:        slog.New(slog.DiscardHandler),
				maxPictureBytes: tt.maxPictureBytes,
			}
			uh.initialize()

			invRepo := tt.mockInvRepo
			if invRepo == nil {
				invRepo = &mockInvitationRepository{invitations: createInvitationTestFixtures()}
			}
			invMail := tt.mockInvMail
			if invMail == nil {
				invMail = &mockInvitationMailer{}
			}
			ih := &Invitation{
				echo:           g,
				repository:     invRepo,
				userRepository: tt.mockRepo,
				mailer:         invMail,
				auditlog:       slog.New(slog.DiscardHandler),
			}
			ih.initialize()

			cfgRepo := tt.mockConfigRepo
			if cfgRepo == nil {
				cfgRepo = &mockConfigurationRepository{}
			}
			ch := &Configuration{
				echo:       g,
				repository: cfgRepo,
			}
			ch.initialize()

			req, reqBytes := tt.buildReq(t)

			route, pathParams, err := router.FindRoute(req)
			require.NoError(t, err, "request must match an operation in internal/api/openapi/user.yaml")

			reqValidationInput := &openapi3filter.RequestValidationInput{
				Request:    req,
				PathParams: pathParams,
				Route:      route,
				Options: &openapi3filter.Options{
					AuthenticationFunc: authValidator,
				},
			}

			if tt.validateRequest {
				err = openapi3filter.ValidateRequest(context.Background(), reqValidationInput)
				require.NoError(t, err, "request must satisfy internal/api/openapi/user.yaml")
				if reqBytes != nil {
					req.Body = io.NopCloser(bytes.NewReader(reqBytes))
				}
			}

			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			assert.Equal(t, tt.wantStatus, rec.Code)

			respValidationInput := &openapi3filter.ResponseValidationInput{
				RequestValidationInput: reqValidationInput,
				Status:                 rec.Code,
				Header:                 rec.Header(),
				Options: &openapi3filter.Options{
					IncludeResponseStatus: true,
				},
			}
			respValidationInput.SetBodyBytes(rec.Body.Bytes())

			err = openapi3filter.ValidateResponse(context.Background(), respValidationInput)
			require.NoError(t, err, "response must satisfy internal/api/openapi/user.yaml")
		})
	}
}
