package auth

import (
	"bytes"
	"context"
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
	"github.com/jurgisjaska/binbogami/internal"
	"github.com/jurgisjaska/binbogami/internal/api"
	"github.com/jurgisjaska/binbogami/internal/api/openapi"
	"github.com/jurgisjaska/binbogami/internal/database/user"
	"github.com/jurgisjaska/binbogami/internal/database/user/invitation"
	"github.com/jurgisjaska/binbogami/internal/database/user/password"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

var echoParamPattern = regexp.MustCompile(`:([A-Za-z0-9_]+)`)

func loadAuthOpenAPISpec(t *testing.T) *openapi3.T {
	t.Helper()

	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = true
	loader.ReadFromURIFunc = func(_ *openapi3.Loader, uri *url.URL) ([]byte, error) {
		clean := strings.TrimPrefix(path.Clean(uri.Path), "/")
		return openapi.Files.ReadFile(clean)
	}

	data, err := openapi.Files.ReadFile(string(openapi.Auth))
	require.NoError(t, err)

	doc, err := loader.LoadFromDataWithPath(data, &url.URL{Path: "/" + string(openapi.Auth)})
	require.NoError(t, err)
	require.NoError(t, doc.Validate(context.Background()))

	return doc
}

func echoPathToOpenAPI(p string) string {
	return echoParamPattern.ReplaceAllString(p, `{$1}`)
}

func TestAuthOpenAPIRouteParity(t *testing.T) {
	doc := loadAuthOpenAPISpec(t)

	e := echo.New()
	CreateAuth(e, &sqlx.DB{}, &internal.Config{Secret: "test-secret"}, &mockMailer{}, slog.New(slog.DiscardHandler))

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

	assert.Equal(t, specRoutes, echoRoutes, "registered Echo routes must match internal/api/openapi/auth.yaml")
}

type contractUserRepository struct {
	*mockUserRepository
	existingByEmail map[string]*user.User
}

func (r *contractUserRepository) FindByEmail(email string) (*user.User, error) {
	if u, ok := r.existingByEmail[email]; ok {
		return u, nil
	}
	return nil, nil
}

func TestAuthOpenAPIContract(t *testing.T) {
	doc := loadAuthOpenAPISpec(t)
	router, err := gorillamux.NewRouter(doc)
	require.NoError(t, err)

	const (
		baseURL       = "http://localhost:8102"
		secret        = "test-secret-key-32-chars-long-12345"
		salt          = "bUcdCORadqkbqHa1"
		plainPassword = "sholva123"
	)

	combined := plainPassword + salt + secret
	if len(combined) > 71 {
		combined = combined[:71]
	}
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(combined), bcrypt.DefaultCost)
	require.NoError(t, err)

	now := time.Now().UTC()
	tealcID := uuid.MustParse("aff84550-b21f-11ee-8ac0-5ab75f0c1cab")
	cameronID := uuid.MustParse("c0f8c245-1b3d-4d5f-9234-8c7d6e5f4a3b")
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	validInvID := uuid.MustParse("a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11")
	openInvID := uuid.MustParse("b1fec990-1111-4ef8-bb6d-6bb9bd380a22")
	unopenedResetID := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")
	openedResetID := uuid.MustParse("660e8400-e29b-41d4-a716-446655440001")
	missingID := uuid.MustParse("99999999-9999-4999-8999-999999999999")
	roleAdmin := user.RoleAdmin
	positionMajor := "Major"

	tealc := &user.User{
		ID:          tealcID,
		Email:       "tealc.of.chulak@sgc.example.com",
		Name:        "Teal'c",
		Surname:     "Chulak",
		Position:    &positionMajor,
		Salt:        salt,
		Password:    string(hashedPassword),
		Role:        user.RoleDefault,
		CreatedAt:   now,
		ConfirmedAt: &now,
	}

	cameron := &user.User{
		ID:          cameronID,
		Email:       "cameron.mitchell@sgc.example.com",
		Name:        "Cameron",
		Surname:     "Mitchell",
		Salt:        salt,
		Password:    string(hashedPassword),
		Role:        user.RoleDefault,
		CreatedAt:   now,
		ConfirmedAt: nil,
	}

	e := echo.New()
	e.HTTPErrorHandler = api.CustomHTTPErrorHandler
	e.Validator = &api.Validator{Validator: validator.New()}

	h := &Auth{
		echo:          e,
		configuration: &internal.Config{Secret: secret},
		mailer:        &mockMailer{},
		auditlog:      slog.New(slog.DiscardHandler),
		invitation: &mockInvitationRepository{
			invitationsByID: map[uuid.UUID]*invitation.Invitation{
				validInvID: {
					ID:        &validInvID,
					Email:     "samantha.carter@sgc.example.com",
					Role:      &roleAdmin,
					CreatedBy: &jackID,
					CreatedAt: now,
					ExpiredAt: now.Add(24 * time.Hour),
				},
				openInvID: {
					ID:        &openInvID,
					Email:     "george.hammond@sgc.example.com",
					Role:      nil,
					CreatedBy: &jackID,
					CreatedAt: now,
					ExpiredAt: now.Add(24 * time.Hour),
				},
			},
		},
		user: &userRepositories{
			repository: &contractUserRepository{
				mockUserRepository: &mockUserRepository{
					activeUsers: map[string]*user.User{
						tealc.Email: tealc,
					},
					notDeletedUsers: map[string]*user.User{
						tealc.Email:   tealc,
						cameron.Email: cameron,
					},
					usersByID: map[uuid.UUID]*user.User{
						tealc.ID: tealc,
					},
				},
				existingByEmail: map[string]*user.User{
					tealc.Email: tealc,
				},
			},
			passwordReset: &mockPasswordResetRepository{
				resetsByID: map[uuid.UUID]*password.Reset{
					unopenedResetID: {
						ID:        unopenedResetID,
						UserID:    tealc.ID,
						CreatedAt: now,
						ExpireAt:  now.Add(2 * time.Hour),
					},
					openedResetID: {
						ID:        openedResetID,
						UserID:    tealc.ID,
						CreatedAt: now,
						OpenedAt:  &now,
						ExpireAt:  now.Add(2 * time.Hour),
					},
				},
			},
		},
	}

	e.PUT("/auth/signin", h.signin)
	e.POST("/auth/signup", h.signup)
	e.POST("/auth/forgot-password", h.forgot)
	e.GET("/auth/reset-password/:id", h.openReset)
	e.POST("/auth/reset-password", h.reset)
	e.GET("/auth/invitation/:id", h.openInvitation)

	tests := []struct {
		name            string
		method          string
		path            string
		body            string
		wantStatus      int
		validateRequest bool
	}{
		{
			name:            "PUT /auth/signin 200 success",
			method:          http.MethodPut,
			path:            "/auth/signin",
			body:            `{"email":"tealc.of.chulak@sgc.example.com","password":"sholva123"}`,
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name:            "PUT /auth/signin 400 malformed JSON",
			method:          http.MethodPut,
			path:            "/auth/signin",
			body:            `{"email":`,
			wantStatus:      http.StatusBadRequest,
			validateRequest: false,
		},
		{
			name:            "PUT /auth/signin 401 unconfirmed user returns user in data",
			method:          http.MethodPut,
			path:            "/auth/signin",
			body:            `{"email":"cameron.mitchell@sgc.example.com","password":"sholva123"}`,
			wantStatus:      http.StatusUnauthorized,
			validateRequest: true,
		},
		{
			name:            "PUT /auth/signin 401 wrong password",
			method:          http.MethodPut,
			path:            "/auth/signin",
			body:            `{"email":"tealc.of.chulak@sgc.example.com","password":"wrongpassword"}`,
			wantStatus:      http.StatusUnauthorized,
			validateRequest: true,
		},
		{
			name:            "PUT /auth/signin 422 validation error",
			method:          http.MethodPut,
			path:            "/auth/signin",
			body:            `{"email":"not-an-email","password":""}`,
			wantStatus:      http.StatusUnprocessableEntity,
			validateRequest: false,
		},
		{
			name:            "POST /auth/signup 200 without invitation",
			method:          http.MethodPost,
			path:            "/auth/signup",
			body:            `{"email":"daniel.jackson@sgc.example.com","password":"wormhole123","repeated_password":"wormhole123","name":"Daniel","surname":"Jackson"}`,
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name:            "POST /auth/signup 200 with valid invitation",
			method:          http.MethodPost,
			path:            "/auth/signup",
			body:            fmt.Sprintf(`{"email":"samantha.carter@sgc.example.com","password":"wormhole123","repeated_password":"wormhole123","name":"Samantha","surname":"Carter","position":"Major","invitation_id":"%s"}`, validInvID),
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name:            "POST /auth/signup 422 duplicate email",
			method:          http.MethodPost,
			path:            "/auth/signup",
			body:            `{"email":"tealc.of.chulak@sgc.example.com","password":"wormhole123","repeated_password":"wormhole123","name":"Tealc","surname":"Chulak"}`,
			wantStatus:      http.StatusUnprocessableEntity,
			validateRequest: true,
		},
		{
			name:            "POST /auth/forgot-password 200 success",
			method:          http.MethodPost,
			path:            "/auth/forgot-password",
			body:            `{"email":"tealc.of.chulak@sgc.example.com"}`,
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name:            "POST /auth/forgot-password 404 user not found",
			method:          http.MethodPost,
			path:            "/auth/forgot-password",
			body:            `{"email":"apophis@goauld.example.com"}`,
			wantStatus:      http.StatusNotFound,
			validateRequest: true,
		},
		{
			name:            "POST /auth/forgot-password 422 validation error",
			method:          http.MethodPost,
			path:            "/auth/forgot-password",
			body:            `{"email":"invalid"}`,
			wantStatus:      http.StatusUnprocessableEntity,
			validateRequest: false,
		},
		{
			name:            "POST /auth/reset-password 401 unopened token",
			method:          http.MethodPost,
			path:            "/auth/reset-password",
			body:            fmt.Sprintf(`{"password":"newpassword123","repeated_password":"newpassword123","token":"%s"}`, unopenedResetID),
			wantStatus:      http.StatusUnauthorized,
			validateRequest: true,
		},
		{
			name:            "GET /auth/reset-password/{id} 200 opens token",
			method:          http.MethodGet,
			path:            "/auth/reset-password/" + unopenedResetID.String(),
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name:            "GET /auth/reset-password/{id} 400 invalid UUID",
			method:          http.MethodGet,
			path:            "/auth/reset-password/not-a-uuid",
			wantStatus:      http.StatusBadRequest,
			validateRequest: false,
		},
		{
			name:            "GET /auth/reset-password/{id} 404 token not found",
			method:          http.MethodGet,
			path:            "/auth/reset-password/" + missingID.String(),
			wantStatus:      http.StatusNotFound,
			validateRequest: true,
		},
		{
			name:            "POST /auth/reset-password 200 resets password",
			method:          http.MethodPost,
			path:            "/auth/reset-password",
			body:            fmt.Sprintf(`{"password":"newpassword123","repeated_password":"newpassword123","token":"%s"}`, openedResetID),
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name:            "POST /auth/reset-password 404 token not found",
			method:          http.MethodPost,
			path:            "/auth/reset-password",
			body:            fmt.Sprintf(`{"password":"newpassword123","repeated_password":"newpassword123","token":"%s"}`, missingID),
			wantStatus:      http.StatusNotFound,
			validateRequest: true,
		},
		{
			name:            "POST /auth/reset-password 422 validation error",
			method:          http.MethodPost,
			path:            "/auth/reset-password",
			body:            fmt.Sprintf(`{"password":"short","repeated_password":"different","token":"%s"}`, openedResetID),
			wantStatus:      http.StatusUnprocessableEntity,
			validateRequest: false,
		},
		{
			name:            "GET /auth/invitation/{id} 200 opens invitation",
			method:          http.MethodGet,
			path:            "/auth/invitation/" + openInvID.String(),
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name:            "GET /auth/invitation/{id} 400 invalid UUID",
			method:          http.MethodGet,
			path:            "/auth/invitation/not-a-uuid",
			wantStatus:      http.StatusBadRequest,
			validateRequest: false,
		},
		{
			name:            "GET /auth/invitation/{id} 404 not found",
			method:          http.MethodGet,
			path:            "/auth/invitation/" + missingID.String(),
			wantStatus:      http.StatusNotFound,
			validateRequest: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reqBytes := []byte(tt.body)
			req := httptest.NewRequest(tt.method, baseURL+tt.path, bytes.NewReader(reqBytes))
			if tt.body != "" {
				req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			}

			route, pathParams, err := router.FindRoute(req)
			require.NoError(t, err, "request must match an operation in internal/api/openapi/auth.yaml")

			reqValidationInput := &openapi3filter.RequestValidationInput{
				Request:    req,
				PathParams: pathParams,
				Route:      route,
			}

			if tt.validateRequest {
				err = openapi3filter.ValidateRequest(context.Background(), reqValidationInput)
				require.NoError(t, err, "request must satisfy internal/api/openapi/auth.yaml")
				req.Body = io.NopCloser(bytes.NewReader(reqBytes))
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
			require.NoError(t, err, "response body %s must satisfy internal/api/openapi/auth.yaml", rec.Body.String())
		})
	}
}
