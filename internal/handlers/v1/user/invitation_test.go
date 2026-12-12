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
	"github.com/google/uuid"
	"github.com/jurgisjaska/binbogami/internal/api"
	userdb "github.com/jurgisjaska/binbogami/internal/database/user"
	invitationdb "github.com/jurgisjaska/binbogami/internal/database/user/invitation"
	v1 "github.com/jurgisjaska/binbogami/internal/handlers/v1"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockInvitationRepository struct {
	invitations    map[uuid.UUID]*invitationdb.Invitation
	failOnFindMany bool
	failOnCreate   bool
	failOnUpdate   bool
	lastRequest    *api.Request
	lastStatus     string
	lastCreated    *invitationdb.Invitation
	lastUpdated    *invitationdb.Invitation
}

func (m *mockInvitationRepository) Find(id uuid.UUID) (*invitationdb.Invitation, error) {
	inv, ok := m.invitations[id]
	if !ok || inv.DeletedAt != nil || !inv.ExpiredAt.After(time.Now()) {
		return nil, errors.New("invitation not found")
	}
	return inv, nil
}

func (m *mockInvitationRepository) FindActiveByEmail(email string) (*invitationdb.Invitation, error) {
	now := time.Now()
	for _, inv := range m.invitations {
		if strings.EqualFold(inv.Email, email) && inv.DeletedAt == nil && inv.UserID == nil && inv.ExpiredAt.After(now) {
			return inv, nil
		}
	}
	return nil, errors.New("invitation not found")
}

func (m *mockInvitationRepository) FindMany(request *api.Request, status string) (*invitationdb.Invitations, int, error) {
	m.lastRequest = request
	m.lastStatus = status
	if m.failOnFindMany {
		return nil, 0, errors.New("database error finding invitations")
	}

	now := time.Now()
	matched := make(invitationdb.Invitations, 0)
	for _, inv := range m.invitations {
		switch strings.ToLower(strings.TrimSpace(status)) {
		case invitationdb.StatusPending:
			if inv.DeletedAt != nil || inv.UserID != nil || !inv.ExpiredAt.After(now) {
				continue
			}
		case invitationdb.StatusAccepted:
			if inv.UserID == nil {
				continue
			}
		case invitationdb.StatusExpired:
			if inv.DeletedAt != nil || inv.UserID != nil || inv.ExpiredAt.After(now) {
				continue
			}
		case invitationdb.StatusRevoked:
			if inv.DeletedAt == nil || inv.UserID != nil {
				continue
			}
		}

		if request != nil && request.Search != "" {
			if !strings.Contains(strings.ToLower(inv.Email), strings.ToLower(request.Search)) {
				continue
			}
		}

		copyInv := *inv
		matched = append(matched, &copyInv)
	}

	sort.Slice(matched, func(i, j int) bool {
		return matched[i].Email < matched[j].Email
	})

	total := len(matched)
	if request != nil && request.Limit > 0 {
		start := request.Offset()
		if start >= len(matched) {
			empty := make(invitationdb.Invitations, 0)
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

func (m *mockInvitationRepository) Create(i *invitationdb.Invitation) error {
	if m.failOnCreate {
		return errors.New("database error creating invitation")
	}
	if m.invitations == nil {
		m.invitations = map[uuid.UUID]*invitationdb.Invitation{}
	}
	copyInv := *i
	m.invitations[*i.ID] = &copyInv
	m.lastCreated = &copyInv
	return nil
}

func (m *mockInvitationRepository) Update(i *invitationdb.Invitation) error {
	if m.failOnUpdate {
		return errors.New("database error updating invitation")
	}
	if m.invitations == nil {
		m.invitations = map[uuid.UUID]*invitationdb.Invitation{}
	}
	copyInv := *i
	m.invitations[*i.ID] = &copyInv
	m.lastUpdated = &copyInv
	return nil
}

type mockInvitationMailer struct {
	failOnSend bool
	sentSender *userdb.User
	sentInv    *invitationdb.Invitation
}

func (m *mockInvitationMailer) SendInvitation(sender *userdb.User, i *invitationdb.Invitation) error {
	if m.failOnSend {
		return errors.New("smtp connection failed")
	}
	sCopy := *sender
	iCopy := *i
	m.sentSender = &sCopy
	m.sentInv = &iCopy
	return nil
}

func createInvitationTestFixtures() map[uuid.UUID]*invitationdb.Invitation {
	now := time.Now().UTC()
	future := now.Add(24 * time.Hour)
	past := now.Add(-24 * time.Hour)

	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	janetUserID := uuid.MustParse("7c8f9a0b-1234-4567-8901-abcdef123456")

	pendingID := uuid.MustParse("a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11")
	adminPendingID := uuid.MustParse("0685f091-63c3-4d24-8765-e35680621101")
	acceptedID := uuid.MustParse("c2afd001-2222-4ef8-bb6d-6bb9bd380a33")
	expiredID := uuid.MustParse("d3bae112-3333-4ef8-bb6d-6bb9bd380a44")
	revokedID := uuid.MustParse("e4cbf223-4444-4ef8-bb6d-6bb9bd380a55")

	roleReadonly := userdb.RoleReadonly
	roleAdmin := userdb.RoleAdmin
	roleDefault := userdb.RoleDefault

	return map[uuid.UUID]*invitationdb.Invitation{
		pendingID: {
			ID:        &pendingID,
			Email:     "george.hammond@sgc.example.com",
			Role:      &roleReadonly,
			CreatedBy: &jackID,
			CreatedAt: now,
			ExpiredAt: future,
		},
		adminPendingID: {
			ID:        &adminPendingID,
			Email:     "elizabeth.weir@sgc.example.com",
			Role:      &roleAdmin,
			CreatedBy: &jackID,
			CreatedAt: now,
			ExpiredAt: future,
		},
		acceptedID: {
			ID:        &acceptedID,
			Email:     "janet.fraiser@sgc.example.com",
			Role:      &roleAdmin,
			CreatedBy: &jackID,
			UserID:    &janetUserID,
			CreatedAt: past,
			OpenedAt:  &past,
			DeletedAt: &past,
			ExpiredAt: future,
		},
		expiredID: {
			ID:        &expiredID,
			Email:     "bratac@sgc.example.com",
			Role:      &roleDefault,
			CreatedBy: &jackID,
			CreatedAt: past,
			ExpiredAt: past,
		},
		revokedID: {
			ID:        &revokedID,
			Email:     "charles.kawalsky@sgc.example.com",
			Role:      &roleDefault,
			CreatedBy: &jackID,
			CreatedAt: past,
			DeletedAt: &now,
			ExpiredAt: future,
		},
	}
}

func TestInvitationIndex(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	danielID := uuid.MustParse("2b63b228-b21c-11ee-9a7a-5ab75f0c1cab")

	tests := []struct {
		name           string
		targetURL      string
		actor          func(f map[uuid.UUID]*userdb.User) *userdb.User
		failOnFindMany bool
		expectedStatus int
		expectInBody   []string
		notInBody      []string
		verify         func(t *testing.T, repo *mockInvitationRepository, body []byte)
	}{
		{
			name:           "Admin lists all invitations",
			targetURL:      "/v1/users/invitations",
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[carterID] },
			expectedStatus: http.StatusOK,
			expectInBody: []string{
				"george.hammond@sgc.example.com",
				"janet.fraiser@sgc.example.com",
				"bratac@sgc.example.com",
				"charles.kawalsky@sgc.example.com",
			},
			verify: func(t *testing.T, repo *mockInvitationRepository, body []byte) {
				var resp struct {
					Status   string                   `json:"status"`
					Data     invitationdb.Invitations `json:"data"`
					Metadata api.ResponseMetadata     `json:"metadata"`
				}
				require.NoError(t, json.Unmarshal(body, &resp))
				assert.Equal(t, "success", resp.Status)
				assert.Len(t, resp.Data, 5)
				assert.Equal(t, 5, resp.Metadata.Total)
			},
		},
		{
			name:           "Owner filters pending invitations with search",
			targetURL:      "/v1/users/invitations?status=pending&search=hammond&page=1&limit=10",
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[jackID] },
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"george.hammond@sgc.example.com"},
			notInBody:      []string{"elizabeth.weir@sgc.example.com", "janet.fraiser@sgc.example.com"},
			verify: func(t *testing.T, repo *mockInvitationRepository, body []byte) {
				assert.Equal(t, "pending", repo.lastStatus)
				require.NotNil(t, repo.lastRequest)
				assert.Equal(t, "hammond", repo.lastRequest.Search)
			},
		},
		{
			name:           "Default user is forbidden",
			targetURL:      "/v1/users/invitations",
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[danielID] },
			expectedStatus: http.StatusForbidden,
			expectInBody:   []string{"insufficient permissions"},
		},
		{
			name:           "Unauthenticated request returns 401",
			targetURL:      "/v1/users/invitations",
			actor:          nil,
			expectedStatus: http.StatusUnauthorized,
			expectInBody:   []string{v1.ErrorToken},
		},
		{
			name:           "Database error returns 500",
			targetURL:      "/v1/users/invitations",
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[jackID] },
			failOnFindMany: true,
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to find invitations"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			userFixtures := createUserTestFixtures()
			invRepo := &mockInvitationRepository{
				invitations:    createInvitationTestFixtures(),
				failOnFindMany: tt.failOnFindMany,
			}

			e := echo.New()
			g := e.Group("/v1")
			if tt.actor != nil {
				actor := tt.actor(userFixtures)
				g.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
					return func(c *echo.Context) error {
						v1.SetActiveUser(c, actor)
						return next(c)
					}
				})
			}

			h := &Invitation{
				echo:           g,
				repository:     invRepo,
				userRepository: &mockUserRepository{users: userFixtures},
				mailer:         &mockInvitationMailer{},
				auditlog:       logger,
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
				tt.verify(t, invRepo, rec.Body.Bytes())
			}
		})
	}
}

func TestInvitationCreate(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	now := time.Now().UTC()

	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	danielID := uuid.MustParse("2b63b228-b21c-11ee-9a7a-5ab75f0c1cab")
	managerUser := &userdb.User{
		ID:          uuid.MustParse("3c74c339-c32d-11ee-9a7a-5ab75f0c1cab"),
		Email:       "hank.landry@sgc.example.com",
		Name:        "Hank",
		Surname:     "Landry",
		Role:        userdb.RoleManager,
		CreatedAt:   now,
		ConfirmedAt: &now,
	}

	tests := []struct {
		name           string
		payload        string
		actor          func(f map[uuid.UUID]*userdb.User) *userdb.User
		failOnCreate   bool
		failOnMail     bool
		expectedStatus int
		expectInBody   []string
		verify         func(t *testing.T, repo *mockInvitationRepository, mailer *mockInvitationMailer, body []byte)
	}{
		{
			name:           "Admin invites new user with default role when role omitted",
			payload:        `{"email":"  Walter.Harriman@sgc.example.com  "}`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[carterID] },
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"walter.harriman@sgc.example.com"},
			verify: func(t *testing.T, repo *mockInvitationRepository, mailer *mockInvitationMailer, body []byte) {
				require.NotNil(t, repo.lastCreated)
				assert.Equal(t, "walter.harriman@sgc.example.com", repo.lastCreated.Email)
				require.NotNil(t, repo.lastCreated.Role)
				assert.Equal(t, userdb.RoleDefault, *repo.lastCreated.Role)
				require.NotNil(t, repo.lastCreated.CreatedBy)
				assert.Equal(t, carterID, *repo.lastCreated.CreatedBy)
				assert.True(t, repo.lastCreated.ExpiredAt.After(repo.lastCreated.CreatedAt.Add(23*time.Hour)))

				require.NotNil(t, mailer.sentSender)
				require.NotNil(t, mailer.sentInv)
				assert.Equal(t, carterID, mailer.sentSender.ID)
				assert.Equal(t, repo.lastCreated.Email, mailer.sentInv.Email)
			},
		},
		{
			name:           "Admin can invite RoleBilling",
			payload:        `{"email":"walter.harriman@sgc.example.com","role":3}`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[carterID] },
			expectedStatus: http.StatusOK,
			verify: func(t *testing.T, repo *mockInvitationRepository, _ *mockInvitationMailer, _ []byte) {
				require.NotNil(t, repo.lastCreated)
				require.NotNil(t, repo.lastCreated.Role)
				assert.Equal(t, userdb.RoleBilling, *repo.lastCreated.Role)
			},
		},
		{
			name:           "Admin cannot invite RoleAdmin",
			payload:        `{"email":"walter.harriman@sgc.example.com","role":4}`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[carterID] },
			expectedStatus: http.StatusForbidden,
			expectInBody:   []string{"cannot assign requested role"},
		},
		{
			name:           "Manager can invite RoleAdmin",
			payload:        `{"email":"walter.harriman@sgc.example.com","role":4}`,
			actor:          func(_ map[uuid.UUID]*userdb.User) *userdb.User { return managerUser },
			expectedStatus: http.StatusOK,
			verify: func(t *testing.T, repo *mockInvitationRepository, _ *mockInvitationMailer, _ []byte) {
				require.NotNil(t, repo.lastCreated)
				require.NotNil(t, repo.lastCreated.Role)
				assert.Equal(t, userdb.RoleAdmin, *repo.lastCreated.Role)
			},
		},
		{
			name:           "Manager cannot invite RoleManager",
			payload:        `{"email":"walter.harriman@sgc.example.com","role":5}`,
			actor:          func(_ map[uuid.UUID]*userdb.User) *userdb.User { return managerUser },
			expectedStatus: http.StatusForbidden,
			expectInBody:   []string{"cannot assign requested role"},
		},
		{
			name:           "Owner can invite RoleOwner",
			payload:        `{"email":"thor.asgard@sgc.example.com","role":6}`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[jackID] },
			expectedStatus: http.StatusOK,
			verify: func(t *testing.T, repo *mockInvitationRepository, _ *mockInvitationMailer, _ []byte) {
				require.NotNil(t, repo.lastCreated)
				require.NotNil(t, repo.lastCreated.Role)
				assert.Equal(t, userdb.RoleOwner, *repo.lastCreated.Role)
			},
		},
		{
			name:           "Can re-invite email whose previous invitation expired",
			payload:        `{"email":"bratac@sgc.example.com","role":1}`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[jackID] },
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"bratac@sgc.example.com"},
		},
		{
			name:           "Default user is forbidden",
			payload:        `{"email":"walter.harriman@sgc.example.com"}`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[danielID] },
			expectedStatus: http.StatusForbidden,
			expectInBody:   []string{"insufficient permissions"},
		},
		{
			name:           "Unauthenticated request returns 401",
			payload:        `{"email":"walter.harriman@sgc.example.com"}`,
			actor:          nil,
			expectedStatus: http.StatusUnauthorized,
			expectInBody:   []string{v1.ErrorToken},
		},
		{
			name:           "Malformed JSON returns 400",
			payload:        `{"email":"walter.harriman@sgc.example.com"`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[jackID] },
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect invitation data"},
		},
		{
			name:           "Invalid email returns 422",
			payload:        `{"email":"invalid-email"}`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[jackID] },
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect invitation data"},
		},
		{
			name:           "Email already registered to an existing user returns 422",
			payload:        `{"email":"daniel.jackson@sgc.example.com"}`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[jackID] },
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"email address already in use"},
		},
		{
			name:           "Active invitation already exists for email returns 422",
			payload:        `{"email":"george.hammond@sgc.example.com"}`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[jackID] },
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"active invitation already exists"},
		},
		{
			name:           "Database error creating invitation returns 500",
			payload:        `{"email":"walter.harriman@sgc.example.com"}`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[jackID] },
			failOnCreate:   true,
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to create invitation"},
		},
		{
			name:           "Mailer failure returns 500",
			payload:        `{"email":"walter.harriman@sgc.example.com"}`,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[jackID] },
			failOnMail:     true,
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to send invitation email"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			userFixtures := createUserTestFixtures()
			invRepo := &mockInvitationRepository{
				invitations:  createInvitationTestFixtures(),
				failOnCreate: tt.failOnCreate,
			}
			mailer := &mockInvitationMailer{failOnSend: tt.failOnMail}

			e := echo.New()
			e.Validator = &api.Validator{Validator: validator.New()}
			g := e.Group("/v1")
			if tt.actor != nil {
				actor := tt.actor(userFixtures)
				g.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
					return func(c *echo.Context) error {
						v1.SetActiveUser(c, actor)
						return next(c)
					}
				})
			}

			h := &Invitation{
				echo:           g,
				repository:     invRepo,
				userRepository: &mockUserRepository{users: userFixtures},
				mailer:         mailer,
				auditlog:       logger,
			}
			h.initialize()

			req := httptest.NewRequest(http.MethodPost, "/v1/users/invitations", strings.NewReader(tt.payload))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			for _, exp := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), exp)
			}
			if tt.verify != nil {
				tt.verify(t, invRepo, mailer, rec.Body.Bytes())
			}
		})
	}
}

func TestInvitationDestroy(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	danielID := uuid.MustParse("2b63b228-b21c-11ee-9a7a-5ab75f0c1cab")

	pendingID := "a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11"      // RoleReadonly (2)
	adminPendingID := "0685f091-63c3-4d24-8765-e35680621101" // RoleAdmin (4)
	revokedID := "e4cbf223-4444-4ef8-bb6d-6bb9bd380a55"

	tests := []struct {
		name           string
		paramID        string
		actor          func(f map[uuid.UUID]*userdb.User) *userdb.User
		failOnUpdate   bool
		expectedStatus int
		expectInBody   []string
		verify         func(t *testing.T, repo *mockInvitationRepository)
	}{
		{
			name:           "Admin revokes lower-role active invitation",
			paramID:        pendingID,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[carterID] },
			expectedStatus: http.StatusOK,
			expectInBody:   []string{pendingID, "george.hammond@sgc.example.com"},
			verify: func(t *testing.T, repo *mockInvitationRepository) {
				require.NotNil(t, repo.lastUpdated)
				assert.NotNil(t, repo.lastUpdated.DeletedAt)
			},
		},
		{
			name:           "Admin cannot revoke Admin-role invitation",
			paramID:        adminPendingID,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[carterID] },
			expectedStatus: http.StatusForbidden,
			expectInBody:   []string{"cannot manage invitation for requested role"},
		},
		{
			name:           "Owner can revoke Admin-role invitation",
			paramID:        adminPendingID,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[jackID] },
			expectedStatus: http.StatusOK,
			verify: func(t *testing.T, repo *mockInvitationRepository) {
				require.NotNil(t, repo.lastUpdated)
				assert.NotNil(t, repo.lastUpdated.DeletedAt)
			},
		},
		{
			name:           "Default user is forbidden",
			paramID:        pendingID,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[danielID] },
			expectedStatus: http.StatusForbidden,
			expectInBody:   []string{"insufficient permissions"},
		},
		{
			name:           "Unauthenticated request returns 401",
			paramID:        pendingID,
			actor:          nil,
			expectedStatus: http.StatusUnauthorized,
			expectInBody:   []string{v1.ErrorToken},
		},
		{
			name:           "Invalid UUID returns 400",
			paramID:        "not-a-uuid",
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[jackID] },
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect invitation"},
		},
		{
			name:           "Already revoked invitation returns 404",
			paramID:        revokedID,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[jackID] },
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"invitation not found"},
		},
		{
			name:           "Database error updating invitation returns 500",
			paramID:        pendingID,
			actor:          func(f map[uuid.UUID]*userdb.User) *userdb.User { return f[jackID] },
			failOnUpdate:   true,
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to revoke invitation"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			userFixtures := createUserTestFixtures()
			invRepo := &mockInvitationRepository{
				invitations:  createInvitationTestFixtures(),
				failOnUpdate: tt.failOnUpdate,
			}

			e := echo.New()
			g := e.Group("/v1")
			if tt.actor != nil {
				actor := tt.actor(userFixtures)
				g.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
					return func(c *echo.Context) error {
						v1.SetActiveUser(c, actor)
						return next(c)
					}
				})
			}

			h := &Invitation{
				echo:           g,
				repository:     invRepo,
				userRepository: &mockUserRepository{users: userFixtures},
				mailer:         &mockInvitationMailer{},
				auditlog:       logger,
			}
			h.initialize()

			req := httptest.NewRequest(http.MethodDelete, "/v1/users/invitations/"+tt.paramID, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			for _, exp := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), exp)
			}
			if tt.verify != nil {
				tt.verify(t, invRepo)
			}
		})
	}
}
