package finance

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
	"github.com/jurgisjaska/binbogami/internal/api"
	"github.com/jurgisjaska/binbogami/internal/api/models"
	"github.com/jurgisjaska/binbogami/internal/database"
	"github.com/jurgisjaska/binbogami/internal/database/book"
	"github.com/jurgisjaska/binbogami/internal/database/location"
	"github.com/jurgisjaska/binbogami/internal/database/user"
	v1 "github.com/jurgisjaska/binbogami/internal/handlers/v1"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockLocationRepository struct {
	locations        map[uuid.UUID]*location.Location
	statistics       *database.Statistics
	failOnFind       bool
	failOnFindMany   bool
	failOnStatistics bool
	failOnCreate     bool
	failOnUpdate     bool
	lastCreated      *location.Location
	lastUpdated      *location.Location
}

func (m *mockLocationRepository) Find(id uuid.UUID) (*location.Location, error) {
	if m.failOnFind {
		return nil, errors.New("database error finding location")
	}
	l, ok := m.locations[id]
	if !ok || l.DeletedAt != nil {
		return nil, errors.New("location not found")
	}
	return l, nil
}

func (m *mockLocationRepository) FindByName(name string) (*location.Location, error) {
	for _, l := range m.locations {
		if l.Name == name {
			return l, nil
		}
	}
	return nil, errors.New("location not found")
}

func (m *mockLocationRepository) FindMany(request *api.Request) (*location.Locations, int, error) {
	if m.failOnFindMany {
		return nil, 0, errors.New("database error finding locations")
	}
	var res location.Locations
	for _, l := range m.locations {
		if l.DeletedAt != nil {
			continue
		}
		res = append(res, *l)
	}
	return &res, len(res), nil
}

func (m *mockLocationRepository) Statistics(now time.Time) (*database.Statistics, error) {
	if m.failOnStatistics {
		return nil, errors.New("database error loading location statistics")
	}
	if m.statistics != nil {
		return m.statistics, nil
	}
	zero := 0.0
	return &database.Statistics{ChangePercentage: &zero}, nil
}

func (m *mockLocationRepository) ByBook(b *book.Book, id *uuid.UUID) (*location.Location, error) {
	return nil, nil
}

func (m *mockLocationRepository) ManyByBook(b *book.Book) (*location.Locations, error) {
	return nil, nil
}

func (m *mockLocationRepository) Create(l *models.Location) (*location.Location, error) {
	if m.failOnCreate {
		return nil, errors.New("database error creating location")
	}
	var createdBy *user.User
	if l.CreatedBy != nil {
		createdBy = &user.User{
			Id:      *l.CreatedBy,
			Email:   "jack.oneil@sgc.example.com",
			Name:    "Jack",
			Surname: "O'Neill",
			Role:    user.RoleOwner,
		}
	}
	entity := &location.Location{
		Id:          uuid.New(),
		Name:        l.Name,
		Description: l.Description,
		Address:     l.Address,
		CreatedByID: l.CreatedBy,
		CreatedBy:   createdBy,
		CreatedAt:   time.Now(),
	}
	if m.locations == nil {
		m.locations = map[uuid.UUID]*location.Location{}
	}
	m.locations[entity.Id] = entity
	m.lastCreated = entity
	return entity, nil
}

func (m *mockLocationRepository) Update(l *location.Location) error {
	if m.failOnUpdate {
		return errors.New("database error updating location")
	}
	if m.locations == nil {
		m.locations = map[uuid.UUID]*location.Location{}
	}
	m.locations[l.Id] = l
	m.lastUpdated = l
	return nil
}

func withLocationAuthUser(userID uuid.UUID) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			v1.SetActiveUser(c, &user.User{Id: userID})
			return next(c)
		}
	}
}

func createLocationTestFixtures() map[uuid.UUID]*location.Location {
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")

	now := time.Now()
	jackPos := "Colonel"
	carterPos := "Major"
	jack := &user.User{
		Id:        jackID,
		Email:     "jack.oneil@sgc.example.com",
		Name:      "Jack",
		Surname:   "O'Neill",
		Position:  &jackPos,
		Role:      user.RoleOwner,
		CreatedAt: now,
	}
	carter := &user.User{
		Id:        carterID,
		Email:     "samantha.carter@sgc.example.com",
		Name:      "Samantha",
		Surname:   "Carter",
		Position:  &carterPos,
		Role:      user.RoleAdmin,
		CreatedAt: now,
	}

	desc1 := "SGC Headquarters Base"
	desc2 := "Stargate Operation Room"
	desc3 := "Compromised by Anubis forces and abandoned"

	addr1 := "1 Norad Rd, Colorado Springs, CO 80906, USA"
	addr2 := "Sub-Level 28, Cheyenne Mountain Complex, CO, USA"
	addr3 := "P3X-984 Sector 2"

	loc1ID := uuid.MustParse("e0000000-0000-4000-8000-000000000001")
	loc2ID := uuid.MustParse("e0000000-0000-4000-8000-000000000002")
	locDeletedID := uuid.MustParse("e0000000-0000-4000-8000-000000000027")

	return map[uuid.UUID]*location.Location{
		loc1ID: {
			Id:          loc1ID,
			Name:        "Cheyenne Mountain Complex",
			Description: &desc1,
			Address:     &addr1,
			CreatedByID: &jackID,
			CreatedBy:   jack,
			CreatedAt:   now,
		},
		loc2ID: {
			Id:          loc2ID,
			Name:        "Gate Room (Sub-Level 28)",
			Description: &desc2,
			Address:     &addr2,
			CreatedByID: &carterID,
			CreatedBy:   carter,
			CreatedAt:   now,
		},
		locDeletedID: {
			Id:          locDeletedID,
			Name:        "Decommissioned Alpha Site 1",
			Description: &desc3,
			Address:     &addr3,
			CreatedByID: &jackID,
			CreatedBy:   jack,
			CreatedAt:   now,
			DeletedAt:   &now,
		},
	}
}

func TestLocationIndex(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)

	tests := []struct {
		name           string
		targetURL      string
		mockRepo       *mockLocationRepository
		expectedStatus int
		expectInBody   []string
	}{
		{
			name:           "Default index returns active locations from fixtures",
			targetURL:      "/v1/locations",
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"Cheyenne Mountain Complex", "Gate Room (Sub-Level 28)", `"created_by":{"id":`, "jack.oneil@sgc.example.com", "samantha.carter@sgc.example.com"},
		},
		{
			name:           "Database error on FindMany",
			targetURL:      "/v1/locations",
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures(), failOnFindMany: true},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"database error finding locations"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			h := &Location{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			g.GET("/locations", h.index)

			req := httptest.NewRequest(http.MethodGet, tt.targetURL, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			for _, exp := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), exp)
			}
		})
	}
}

func TestLocationShow(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)

	tests := []struct {
		name           string
		targetURL      string
		mockRepo       *mockLocationRepository
		expectedStatus int
		expectInBody   []string
	}{
		{
			name:           "Show existing active location fixture",
			targetURL:      "/v1/locations/e0000000-0000-4000-8000-000000000001",
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"e0000000-0000-4000-8000-000000000001", "Cheyenne Mountain Complex", `"created_by":{"id":`, "jack.oneil@sgc.example.com"},
		},
		{
			name:           "Show non-existent location UUID",
			targetURL:      "/v1/locations/00000000-0000-0000-0000-000000000000",
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"location not found"},
		},
		{
			name:           "Show deleted location fixture",
			targetURL:      "/v1/locations/e0000000-0000-4000-8000-000000000027",
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"location not found"},
		},
		{
			name:           "Show with invalid UUID format",
			targetURL:      "/v1/locations/invalid-location-uuid",
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect location"},
		},
		{
			name:           "Database error on Find",
			targetURL:      "/v1/locations/e0000000-0000-4000-8000-000000000001",
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures(), failOnFind: true},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"location not found"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			h := &Location{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			g.GET("/locations/:id", h.show)

			req := httptest.NewRequest(http.MethodGet, tt.targetURL, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			for _, exp := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), exp)
			}
		})
	}
}

func TestLocationEntries(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	loc2ID := "e0000000-0000-4000-8000-000000000002"
	locDeletedID := "e0000000-0000-4000-8000-000000000027"

	tests := []struct {
		name           string
		targetURL      string
		mockRepo       *mockLocationRepository
		mockEntryRepo  *mockEntryRepository
		expectedStatus int
		expectInBody   []string
		notInBody      []string
	}{
		{
			name:           "Returns active entries for existing location",
			targetURL:      "/v1/locations/" + loc2ID + "/entries",
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			mockEntryRepo:  &mockEntryRepository{entries: createEntryTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"P90 5.7x28mm ammunition crates"},
			notInBody:      []string{"C4 plastic explosives block", "SGC Infirmary"},
		},
		{
			name:           "Invalid location UUID returns 400",
			targetURL:      "/v1/locations/not-a-uuid/entries",
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			mockEntryRepo:  &mockEntryRepository{entries: createEntryTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect location"},
		},
		{
			name:           "Non-existent location returns 404",
			targetURL:      "/v1/locations/00000000-0000-0000-0000-000000000000/entries",
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			mockEntryRepo:  &mockEntryRepository{entries: createEntryTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"location not found"},
		},
		{
			name:           "Deleted location returns 404",
			targetURL:      "/v1/locations/" + locDeletedID + "/entries",
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			mockEntryRepo:  &mockEntryRepository{entries: createEntryTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"location not found"},
		},
		{
			name:           "Database error on FindManyByLocation returns 404",
			targetURL:      "/v1/locations/" + loc2ID + "/entries",
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			mockEntryRepo:  &mockEntryRepository{entries: createEntryTestFixtures(), failOnFindMany: true},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"database error finding entries"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			h := &Location{
				echo:            g,
				repository:      tt.mockRepo,
				entryRepository: tt.mockEntryRepo,
				auditlog:        logger,
			}
			g.GET("/locations/:id/entries", h.entries)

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

func TestLocationCreate(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	spoofedID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")

	tests := []struct {
		name           string
		payload        string
		authUserID     *uuid.UUID
		mockRepo       *mockLocationRepository
		expectedStatus int
		expectInBody   []string
		verifyCreated  func(t *testing.T, repo *mockLocationRepository)
	}{
		{
			name:           "Create location with all valid fields",
			payload:        `{"name":"Icarus Base","description":"Off-world research outpost","address":"P4X-351, Milky Way Galaxy"}`,
			authUserID:     &jackID,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"Icarus Base", "Off-world research outpost", "P4X-351, Milky Way Galaxy", `"created_by":{"id":"` + jackID.String() + `"`, "jack.oneil@sgc.example.com"},
			verifyCreated: func(t *testing.T, repo *mockLocationRepository) {
				require.NotNil(t, repo.lastCreated)
				require.NotNil(t, repo.lastCreated.CreatedByID)
				assert.Equal(t, jackID, *repo.lastCreated.CreatedByID)
				require.NotNil(t, repo.lastCreated.CreatedBy)
				assert.Equal(t, jackID, repo.lastCreated.CreatedBy.Id)
			},
		},
		{
			name:           "Create location with only required name",
			payload:        `{"name":"Area 51"}`,
			authUserID:     &jackID,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"Area 51", `"created_by":{"id":"` + jackID.String() + `"`},
			verifyCreated: func(t *testing.T, repo *mockLocationRepository) {
				require.NotNil(t, repo.lastCreated)
				assert.Nil(t, repo.lastCreated.Description)
				assert.Nil(t, repo.lastCreated.Address)
				require.NotNil(t, repo.lastCreated.CreatedByID)
				assert.Equal(t, jackID, *repo.lastCreated.CreatedByID)
				require.NotNil(t, repo.lastCreated.CreatedBy)
				assert.Equal(t, jackID, repo.lastCreated.CreatedBy.Id)
			},
		},
		{
			name:           "Create ignores client-supplied CreatedBy and uses JWT user",
			payload:        `{"name":"Atlantis Outpost","CreatedBy":"` + spoofedID.String() + `"}`,
			authUserID:     &jackID,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"Atlantis Outpost", `"created_by":{"id":"` + jackID.String() + `"`},
			verifyCreated: func(t *testing.T, repo *mockLocationRepository) {
				require.NotNil(t, repo.lastCreated)
				require.NotNil(t, repo.lastCreated.CreatedByID)
				assert.Equal(t, jackID, *repo.lastCreated.CreatedByID)
				assert.NotEqual(t, spoofedID, *repo.lastCreated.CreatedByID)
				require.NotNil(t, repo.lastCreated.CreatedBy)
				assert.Equal(t, jackID, repo.lastCreated.CreatedBy.Id)
			},
		},
		{
			name:           "Invalid JSON payload returns 400",
			payload:        `{"name":`,
			authUserID:     &jackID,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect location data"},
		},
		{
			name:           "Missing name returns 422",
			payload:        `{"description":"Missing name field"}`,
			authUserID:     &jackID,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect location data"},
		},
		{
			name:           "Short name returns 422",
			payload:        `{"name":"SG"}`,
			authUserID:     &jackID,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect location data"},
		},
		{
			name:           "Name exceeding VARCHAR(128) returns 422",
			payload:        `{"name":"` + strings.Repeat("a", 129) + `"}`,
			authUserID:     &jackID,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect location data"},
		},
		{
			name:           "Missing JWT token returns 401",
			payload:        `{"name":"Icarus Base"}`,
			authUserID:     nil,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnauthorized,
			expectInBody:   []string{"invalid authentication token"},
		},
		{
			name:           "Duplicate active location name returns 422",
			payload:        `{"name":"Cheyenne Mountain Complex"}`,
			authUserID:     &jackID,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"location already exists"},
		},
		{
			name:           "Duplicate soft-deleted location name returns 422",
			payload:        `{"name":"Decommissioned Alpha Site 1"}`,
			authUserID:     &jackID,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"location already exists"},
		},
		{
			name:           "Database error on Create returns 500",
			payload:        `{"name":"Icarus Base"}`,
			authUserID:     &jackID,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures(), failOnCreate: true},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to create location"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			e.Validator = &api.Validator{Validator: validator.New()}
			g := e.Group("/v1")
			if tt.authUserID != nil {
				g.Use(withLocationAuthUser(*tt.authUserID))
			}

			h := &Location{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			g.POST("/locations", h.create)

			req := httptest.NewRequest(http.MethodPost, "/v1/locations", strings.NewReader(tt.payload))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			for _, exp := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), exp)
			}
			if tt.verifyCreated != nil {
				tt.verifyCreated(t, tt.mockRepo)
			}
		})
	}
}

func TestLocationUpdate(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	loc1ID := "e0000000-0000-4000-8000-000000000001"
	locDeletedID := "e0000000-0000-4000-8000-000000000027"

	tests := []struct {
		name           string
		targetURL      string
		payload        string
		mockRepo       *mockLocationRepository
		expectedStatus int
		expectInBody   []string
		verifyUpdated  func(t *testing.T, repo *mockLocationRepository)
	}{
		{
			name:           "Update existing location with all fields",
			targetURL:      "/v1/locations/" + loc1ID,
			payload:        `{"name":"Stargate Command HQ","description":"Primary Earth defense base","address":"1 Norad Rd, Suite 28, Colorado Springs, CO"}`,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{loc1ID, "Stargate Command HQ", "Primary Earth defense base", "Suite 28", `"created_by":{"id":`, "jack.oneil@sgc.example.com"},
			verifyUpdated: func(t *testing.T, repo *mockLocationRepository) {
				require.NotNil(t, repo.lastUpdated)
				assert.Equal(t, "Stargate Command HQ", repo.lastUpdated.Name)
				assert.NotNil(t, repo.lastUpdated.UpdatedAt)
			},
		},
		{
			name:           "Update existing location keeping its own name",
			targetURL:      "/v1/locations/" + loc1ID,
			payload:        `{"name":"Cheyenne Mountain Complex","description":"Refined HQ description","address":"1 Norad Rd, Colorado Springs, CO 80906, USA"}`,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{loc1ID, "Cheyenne Mountain Complex", "Refined HQ description"},
		},
		{
			name:           "Update with invalid UUID format returns 400",
			targetURL:      "/v1/locations/not-a-uuid",
			payload:        `{"name":"Stargate Command HQ"}`,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect location"},
		},
		{
			name:           "Update with invalid JSON returns 400",
			targetURL:      "/v1/locations/" + loc1ID,
			payload:        `{"name":`,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect location data"},
		},
		{
			name:           "Update with validation error returns 422",
			targetURL:      "/v1/locations/" + loc1ID,
			payload:        `{"name":"No"}`,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect location data"},
		},
		{
			name:           "Update non-existent location returns 404",
			targetURL:      "/v1/locations/00000000-0000-0000-0000-000000000000",
			payload:        `{"name":"Stargate Command HQ"}`,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"location not found"},
		},
		{
			name:           "Update deleted location returns 404",
			targetURL:      "/v1/locations/" + locDeletedID,
			payload:        `{"name":"Stargate Command HQ"}`,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"location not found"},
		},
		{
			name:           "Update to duplicate name of another active location returns 422",
			targetURL:      "/v1/locations/" + loc1ID,
			payload:        `{"name":"Gate Room (Sub-Level 28)"}`,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"location already exists"},
		},
		{
			name:           "Update to duplicate name of soft-deleted location returns 422",
			targetURL:      "/v1/locations/" + loc1ID,
			payload:        `{"name":"Decommissioned Alpha Site 1"}`,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"location already exists"},
		},
		{
			name:           "Database error on Find returns 404",
			targetURL:      "/v1/locations/" + loc1ID,
			payload:        `{"name":"Stargate Command HQ"}`,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures(), failOnFind: true},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"location not found"},
		},
		{
			name:           "Database error on Update returns 500",
			targetURL:      "/v1/locations/" + loc1ID,
			payload:        `{"name":"Stargate Command HQ"}`,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures(), failOnUpdate: true},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to update location"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			e.Validator = &api.Validator{Validator: validator.New()}
			g := e.Group("/v1")
			h := &Location{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			g.PUT("/locations/:id", h.update)

			req := httptest.NewRequest(http.MethodPut, tt.targetURL, strings.NewReader(tt.payload))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			for _, exp := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), exp)
			}
			if tt.verifyUpdated != nil {
				tt.verifyUpdated(t, tt.mockRepo)
			}
		})
	}
}

func TestLocationDestroy(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	loc1ID := "e0000000-0000-4000-8000-000000000001"
	locDeletedID := "e0000000-0000-4000-8000-000000000027"

	tests := []struct {
		name           string
		targetURL      string
		mockRepo       *mockLocationRepository
		expectedStatus int
		expectInBody   []string
		verifyDeleted  func(t *testing.T, repo *mockLocationRepository)
	}{
		{
			name:           "Soft-delete existing active location",
			targetURL:      "/v1/locations/" + loc1ID,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{loc1ID, "Cheyenne Mountain Complex", `"created_by":{"id":`, "jack.oneil@sgc.example.com"},
			verifyDeleted: func(t *testing.T, repo *mockLocationRepository) {
				require.NotNil(t, repo.lastUpdated)
				assert.NotNil(t, repo.lastUpdated.DeletedAt)
			},
		},
		{
			name:           "Destroy with invalid UUID format returns 400",
			targetURL:      "/v1/locations/not-a-uuid",
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect location"},
		},
		{
			name:           "Destroy non-existent location returns 404",
			targetURL:      "/v1/locations/00000000-0000-0000-0000-000000000000",
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"location not found"},
		},
		{
			name:           "Destroy already deleted location returns 404",
			targetURL:      "/v1/locations/" + locDeletedID,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"location not found"},
		},
		{
			name:           "Database error on Find returns 404",
			targetURL:      "/v1/locations/" + loc1ID,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures(), failOnFind: true},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"location not found"},
		},
		{
			name:           "Database error on Update returns 500",
			targetURL:      "/v1/locations/" + loc1ID,
			mockRepo:       &mockLocationRepository{locations: createLocationTestFixtures(), failOnUpdate: true},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to delete location"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			h := &Location{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			g.DELETE("/locations/:id", h.destroy)

			req := httptest.NewRequest(http.MethodDelete, tt.targetURL, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			for _, exp := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), exp)
			}
			if tt.verifyDeleted != nil {
				tt.verifyDeleted(t, tt.mockRepo)
			}
		})
	}
}

func TestLocationStatistics(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	pct := -33.33

	tests := []struct {
		name            string
		mockRepo        *mockLocationRepository
		expectedStatus  int
		expectInBody    []string
		notExpectInBody []string
	}{
		{
			name: "Returns location count summary with month comparison",
			mockRepo: &mockLocationRepository{
				statistics: &database.Statistics{
					Total:            26,
					CurrentMonth:     2,
					PreviousMonth:    3,
					Change:           -1,
					ChangePercentage: &pct,
				},
			},
			expectedStatus: http.StatusOK,
			expectInBody: []string{
				`"status":"success"`,
				`"data":{"total":26,"current_month":2,"previous_month":3,"change":-1,"change_percentage":-33.33}`,
			},
			notExpectInBody: []string{
				`"location_id"`,
				`"location":`,
			},
		},
		{
			name: "Returns zero baseline with nil change percentage",
			mockRepo: &mockLocationRepository{
				statistics: &database.Statistics{
					Total:            5,
					CurrentMonth:     5,
					PreviousMonth:    0,
					Change:           5,
					ChangePercentage: nil,
				},
			},
			expectedStatus: http.StatusOK,
			expectInBody: []string{
				`"status":"success"`,
				`"data":{"total":5,"current_month":5,"previous_month":0,"change":5,"change_percentage":null}`,
			},
		},
		{
			name:           "Returns 500 on repository failure",
			mockRepo:       &mockLocationRepository{failOnStatistics: true},
			expectedStatus: http.StatusInternalServerError,
			expectInBody: []string{
				`"status":"error"`,
				`"failed to load location statistics"`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			h := &Location{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			g.GET("/locations/statistics", h.statistics)
			g.GET("/locations/:id", h.show)

			req := httptest.NewRequest(http.MethodGet, "/v1/locations/statistics", nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			for _, exp := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), exp)
			}
			for _, notExp := range tt.notExpectInBody {
				assert.NotContains(t, rec.Body.String(), notExp)
			}
		})
	}
}
