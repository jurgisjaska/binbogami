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
	"github.com/jurgisjaska/binbogami/internal/database/category"
	"github.com/jurgisjaska/binbogami/internal/database/user"
	v1 "github.com/jurgisjaska/binbogami/internal/handlers/v1"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockCategoryRepository struct {
	categories       map[uuid.UUID]*category.Category
	statistics       *database.Statistics
	failOnFind       bool
	failOnFindMany   bool
	failOnStatistics bool
	failOnCreate     bool
	failOnUpdate     bool
	lastCreated      *category.Category
	lastUpdated      *category.Category
}

func (m *mockCategoryRepository) Find(id uuid.UUID) (*category.Category, error) {
	if m.failOnFind {
		return nil, errors.New("database error finding category")
	}
	c, ok := m.categories[id]
	if !ok || c.DeletedAt != nil {
		return nil, errors.New("category not found")
	}
	return c, nil
}

func (m *mockCategoryRepository) FindByName(name string) (*category.Category, error) {
	for _, c := range m.categories {
		if c.Name == name {
			return c, nil
		}
	}
	return nil, errors.New("category not found")
}

func (m *mockCategoryRepository) FindMany(request *api.Request) (*category.Categories, int, error) {
	if m.failOnFindMany {
		return nil, 0, errors.New("database error finding categories")
	}
	var res category.Categories
	for _, c := range m.categories {
		if c.DeletedAt != nil {
			continue
		}
		res = append(res, *c)
	}
	return &res, len(res), nil
}

func (m *mockCategoryRepository) Statistics(now time.Time) (*database.Statistics, error) {
	if m.failOnStatistics {
		return nil, errors.New("database error loading category statistics")
	}
	if m.statistics != nil {
		return m.statistics, nil
	}
	zero := 0.0
	return &database.Statistics{ChangePercentage: &zero}, nil
}

func (m *mockCategoryRepository) ByBook(b *book.Book, id *uuid.UUID) (*category.Category, error) {
	return nil, nil
}

func (m *mockCategoryRepository) ManyByBook(b *book.Book) (*category.Categories, error) {
	return nil, nil
}

func (m *mockCategoryRepository) Create(c *models.Category) (*category.Category, error) {
	if m.failOnCreate {
		return nil, errors.New("database error creating category")
	}
	var createdBy *user.User
	if c.CreatedBy != nil {
		createdBy = &user.User{
			Id:      *c.CreatedBy,
			Email:   "jack.oneil@sgc.example.com",
			Name:    "Jack",
			Surname: "O'Neill",
			Role:    user.RoleOwner,
		}
	}
	entity := &category.Category{
		Id:          uuid.New(),
		Name:        c.Name,
		Description: c.Description,
		Color:       c.Color,
		Icon:        c.Icon,
		CreatedByID: c.CreatedBy,
		CreatedBy:   createdBy,
		CreatedAt:   time.Now(),
	}
	if m.categories == nil {
		m.categories = map[uuid.UUID]*category.Category{}
	}
	m.categories[entity.Id] = entity
	m.lastCreated = entity
	return entity, nil
}

func (m *mockCategoryRepository) Update(c *category.Category) error {
	if m.failOnUpdate {
		return errors.New("database error updating category")
	}
	if m.categories == nil {
		m.categories = map[uuid.UUID]*category.Category{}
	}
	m.categories[c.Id] = c
	m.lastUpdated = c
	return nil
}

func withCategoryAuthUser(userID uuid.UUID) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			v1.SetActiveUser(c, &user.User{Id: userID})
			return next(c)
		}
	}
}

func createCategoryTestFixtures() map[uuid.UUID]*category.Category {
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	danielID := uuid.MustParse("2b63b228-b21c-11ee-9a7a-5ab75f0c1cab")

	now := time.Now()
	jackPos := "Colonel"
	danielPos := "Archaeologist"
	jack := &user.User{
		Id:        jackID,
		Email:     "jack.oneil@sgc.example.com",
		Name:      "Jack",
		Surname:   "O'Neill",
		Position:  &jackPos,
		Role:      user.RoleOwner,
		CreatedAt: now,
	}
	daniel := &user.User{
		Id:        danielID,
		Email:     "daniel.jackson@sgc.example.com",
		Name:      "Daniel",
		Surname:   "Jackson",
		Position:  &danielPos,
		Role:      user.RoleDefault,
		CreatedAt: now,
	}

	desc1 := "P90 ammo, C4, and standard issue gear"
	desc2 := "Tools and resources for archaeological analysis"
	desc3 := "Off-book acquisitions (Unauthorized)"

	color1 := "#4CAF50"
	color2 := "#2196F3"
	color3 := "#000000"

	icon1 := "boxes-stacked"
	icon2 := "microscope"
	icon3 := "user-secret"

	cat1ID := uuid.MustParse("d4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9")
	cat2ID := uuid.MustParse("f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697")
	catDeletedID := uuid.MustParse("fedcba98-7654-4321-8fed-cba987654321")

	return map[uuid.UUID]*category.Category{
		cat1ID: {
			Id:          cat1ID,
			Name:        "Mission Supplies",
			Description: &desc1,
			Color:       &color1,
			Icon:        &icon1,
			CreatedByID: &jackID,
			CreatedBy:   jack,
			CreatedAt:   now,
		},
		cat2ID: {
			Id:          cat2ID,
			Name:        "Artifact Research",
			Description: &desc2,
			Color:       &color2,
			Icon:        &icon2,
			CreatedByID: &danielID,
			CreatedBy:   daniel,
			CreatedAt:   now,
		},
		catDeletedID: {
			Id:          catDeletedID,
			Name:        "NID Black Budget",
			Description: &desc3,
			Color:       &color3,
			Icon:        &icon3,
			CreatedByID: &jackID,
			CreatedBy:   jack,
			CreatedAt:   now,
			DeletedAt:   &now,
		},
	}
}

func TestCategoryIndex(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)

	tests := []struct {
		name           string
		targetURL      string
		mockRepo       *mockCategoryRepository
		expectedStatus int
		expectInBody   []string
	}{
		{
			name:           "Default index returns active categories from fixtures",
			targetURL:      "/v1/categories",
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"Mission Supplies", "Artifact Research", "boxes-stacked", "microscope", `"created_by":{"id":`, "jack.oneil@sgc.example.com", "daniel.jackson@sgc.example.com"},
		},
		{
			name:           "Database error on FindMany",
			targetURL:      "/v1/categories",
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures(), failOnFindMany: true},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"database error finding categories"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			h := &Category{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			g.GET("/categories", h.index)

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

func TestCategoryShow(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)

	tests := []struct {
		name           string
		targetURL      string
		mockRepo       *mockCategoryRepository
		expectedStatus int
		expectInBody   []string
	}{
		{
			name:           "Show existing active category fixture",
			targetURL:      "/v1/categories/d4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9",
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"d4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9", "Mission Supplies", "boxes-stacked", `"created_by":{"id":`, "jack.oneil@sgc.example.com"},
		},
		{
			name:           "Show non-existent category UUID",
			targetURL:      "/v1/categories/00000000-0000-0000-0000-000000000000",
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"category not found"},
		},
		{
			name:           "Show deleted category fixture",
			targetURL:      "/v1/categories/fedcba98-7654-4321-8fed-cba987654321",
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"category not found"},
		},
		{
			name:           "Show with invalid UUID format",
			targetURL:      "/v1/categories/not-a-uuid",
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect category"},
		},
		{
			name:           "Database error on Find",
			targetURL:      "/v1/categories/d4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9",
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures(), failOnFind: true},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"category not found"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			h := &Category{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			g.GET("/categories/:id", h.show)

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

func TestCategoryCreate(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	spoofedID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")

	tests := []struct {
		name           string
		payload        string
		authUserID     *uuid.UUID
		mockRepo       *mockCategoryRepository
		expectedStatus int
		expectInBody   []string
		verifyCreated  func(t *testing.T, repo *mockCategoryRepository)
	}{
		{
			name:           "Create category with all valid fields",
			payload:        `{"name":"Gate Maintenance","description":"Naquadah capacitors and iris repairs","color":"#FF5722","icon":"wrench"}`,
			authUserID:     &jackID,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"Gate Maintenance", "#FF5722", "wrench", `"created_by":{"id":"` + jackID.String() + `"`, "jack.oneil@sgc.example.com"},
			verifyCreated: func(t *testing.T, repo *mockCategoryRepository) {
				require.NotNil(t, repo.lastCreated)
				require.NotNil(t, repo.lastCreated.CreatedByID)
				assert.Equal(t, jackID, *repo.lastCreated.CreatedByID)
				require.NotNil(t, repo.lastCreated.CreatedBy)
				assert.Equal(t, jackID, repo.lastCreated.CreatedBy.Id)
			},
		},
		{
			name:           "Create category with only required name",
			payload:        `{"name":"Off-World Recon"}`,
			authUserID:     &jackID,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"Off-World Recon", `"created_by":{"id":"` + jackID.String() + `"`},
			verifyCreated: func(t *testing.T, repo *mockCategoryRepository) {
				require.NotNil(t, repo.lastCreated)
				assert.Nil(t, repo.lastCreated.Description)
				assert.Nil(t, repo.lastCreated.Color)
				assert.Nil(t, repo.lastCreated.Icon)
				require.NotNil(t, repo.lastCreated.CreatedByID)
				assert.Equal(t, jackID, *repo.lastCreated.CreatedByID)
				require.NotNil(t, repo.lastCreated.CreatedBy)
				assert.Equal(t, jackID, repo.lastCreated.CreatedBy.Id)
			},
		},
		{
			name:           "Create ignores client-supplied CreatedBy and uses JWT user",
			payload:        `{"name":"Asgard Logistics","CreatedBy":"` + spoofedID.String() + `"}`,
			authUserID:     &jackID,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"Asgard Logistics", `"created_by":{"id":"` + jackID.String() + `"`},
			verifyCreated: func(t *testing.T, repo *mockCategoryRepository) {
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
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect category data"},
		},
		{
			name:           "Missing name returns 422",
			payload:        `{"description":"Missing name field"}`,
			authUserID:     &jackID,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect category data"},
		},
		{
			name:           "Short name returns 422",
			payload:        `{"name":"SG"}`,
			authUserID:     &jackID,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect category data"},
		},
		{
			name:           "Invalid hex color returns 422",
			payload:        `{"name":"Dialing Computer","color":"not-a-hex"}`,
			authUserID:     &jackID,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect category data"},
		},
		{
			name:           "8-digit hex color exceeding VARCHAR(7) returns 422",
			payload:        `{"name":"Dialing Computer","color":"#11223344"}`,
			authUserID:     &jackID,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect category data"},
		},
		{
			name:           "Icon exceeding VARCHAR(64) returns 422",
			payload:        `{"name":"Dialing Computer","icon":"` + strings.Repeat("a", 65) + `"}`,
			authUserID:     &jackID,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect category data"},
		},
		{
			name:           "Missing JWT token returns 401",
			payload:        `{"name":"Gate Maintenance"}`,
			authUserID:     nil,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusUnauthorized,
			expectInBody:   []string{"invalid authentication token"},
		},
		{
			name:           "Duplicate active category name returns 422",
			payload:        `{"name":"Mission Supplies"}`,
			authUserID:     &jackID,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"category already exists"},
		},
		{
			name:           "Duplicate soft-deleted category name returns 422",
			payload:        `{"name":"NID Black Budget"}`,
			authUserID:     &jackID,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"category already exists"},
		},
		{
			name:           "Database error on Create returns 500",
			payload:        `{"name":"Gate Maintenance"}`,
			authUserID:     &jackID,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures(), failOnCreate: true},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to create category"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			e.Validator = &api.Validator{Validator: validator.New()}
			g := e.Group("/v1")
			if tt.authUserID != nil {
				g.Use(withCategoryAuthUser(*tt.authUserID))
			}

			h := &Category{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			g.POST("/categories", h.create)

			req := httptest.NewRequest(http.MethodPost, "/v1/categories", strings.NewReader(tt.payload))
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

func TestCategoryUpdate(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	cat1ID := "d4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9"
	catDeletedID := "fedcba98-7654-4321-8fed-cba987654321"

	tests := []struct {
		name           string
		targetURL      string
		payload        string
		mockRepo       *mockCategoryRepository
		expectedStatus int
		expectInBody   []string
		verifyUpdated  func(t *testing.T, repo *mockCategoryRepository)
	}{
		{
			name:           "Update existing category with all fields",
			targetURL:      "/v1/categories/" + cat1ID,
			payload:        `{"name":"SG-1 Mission Gear","description":"Updated standard issue gear","color":"#009688","icon":"shield"}`,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{cat1ID, "SG-1 Mission Gear", "Updated standard issue gear", "#009688", "shield", `"created_by":{"id":`, "jack.oneil@sgc.example.com"},
			verifyUpdated: func(t *testing.T, repo *mockCategoryRepository) {
				require.NotNil(t, repo.lastUpdated)
				assert.Equal(t, "SG-1 Mission Gear", repo.lastUpdated.Name)
				assert.NotNil(t, repo.lastUpdated.UpdatedAt)
			},
		},
		{
			name:           "Update existing category keeping its own name",
			targetURL:      "/v1/categories/" + cat1ID,
			payload:        `{"name":"Mission Supplies","description":"Refined description","color":"#4CAF50","icon":"boxes-stacked"}`,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{cat1ID, "Mission Supplies", "Refined description"},
		},
		{
			name:           "Update with invalid UUID format returns 400",
			targetURL:      "/v1/categories/not-a-uuid",
			payload:        `{"name":"SG-1 Mission Gear"}`,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect category"},
		},
		{
			name:           "Update with invalid JSON returns 400",
			targetURL:      "/v1/categories/" + cat1ID,
			payload:        `{"name":`,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect category data"},
		},
		{
			name:           "Update with validation error returns 422",
			targetURL:      "/v1/categories/" + cat1ID,
			payload:        `{"name":"No","color":"invalid"}`,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect category data"},
		},
		{
			name:           "Update non-existent category returns 404",
			targetURL:      "/v1/categories/00000000-0000-0000-0000-000000000000",
			payload:        `{"name":"SG-1 Mission Gear"}`,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"category not found"},
		},
		{
			name:           "Update deleted category returns 404",
			targetURL:      "/v1/categories/" + catDeletedID,
			payload:        `{"name":"SG-1 Mission Gear"}`,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"category not found"},
		},
		{
			name:           "Update to duplicate name of another active category returns 422",
			targetURL:      "/v1/categories/" + cat1ID,
			payload:        `{"name":"Artifact Research"}`,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"category already exists"},
		},
		{
			name:           "Update to duplicate name of soft-deleted category returns 422",
			targetURL:      "/v1/categories/" + cat1ID,
			payload:        `{"name":"NID Black Budget"}`,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"category already exists"},
		},
		{
			name:           "Database error on Find returns 404",
			targetURL:      "/v1/categories/" + cat1ID,
			payload:        `{"name":"SG-1 Mission Gear"}`,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures(), failOnFind: true},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"category not found"},
		},
		{
			name:           "Database error on Update returns 500",
			targetURL:      "/v1/categories/" + cat1ID,
			payload:        `{"name":"SG-1 Mission Gear"}`,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures(), failOnUpdate: true},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to update category"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			e.Validator = &api.Validator{Validator: validator.New()}
			g := e.Group("/v1")
			h := &Category{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			g.PUT("/categories/:id", h.update)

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

func TestCategoryDestroy(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	cat1ID := "d4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9"
	catDeletedID := "fedcba98-7654-4321-8fed-cba987654321"

	tests := []struct {
		name           string
		targetURL      string
		mockRepo       *mockCategoryRepository
		expectedStatus int
		expectInBody   []string
		verifyDeleted  func(t *testing.T, repo *mockCategoryRepository)
	}{
		{
			name:           "Soft-delete existing active category",
			targetURL:      "/v1/categories/" + cat1ID,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{cat1ID, "Mission Supplies", `"created_by":{"id":`, "jack.oneil@sgc.example.com"},
			verifyDeleted: func(t *testing.T, repo *mockCategoryRepository) {
				require.NotNil(t, repo.lastUpdated)
				assert.NotNil(t, repo.lastUpdated.DeletedAt)
			},
		},
		{
			name:           "Destroy with invalid UUID format returns 400",
			targetURL:      "/v1/categories/not-a-uuid",
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect category"},
		},
		{
			name:           "Destroy non-existent category returns 404",
			targetURL:      "/v1/categories/00000000-0000-0000-0000-000000000000",
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"category not found"},
		},
		{
			name:           "Destroy already deleted category returns 404",
			targetURL:      "/v1/categories/" + catDeletedID,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"category not found"},
		},
		{
			name:           "Database error on Find returns 404",
			targetURL:      "/v1/categories/" + cat1ID,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures(), failOnFind: true},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"category not found"},
		},
		{
			name:           "Database error on Update returns 500",
			targetURL:      "/v1/categories/" + cat1ID,
			mockRepo:       &mockCategoryRepository{categories: createCategoryTestFixtures(), failOnUpdate: true},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to delete category"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			h := &Category{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			g.DELETE("/categories/:id", h.destroy)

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

func TestCategoryStatistics(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	pct := 50.0

	tests := []struct {
		name            string
		mockRepo        *mockCategoryRepository
		expectedStatus  int
		expectInBody    []string
		notExpectInBody []string
	}{
		{
			name: "Returns category count summary with month comparison",
			mockRepo: &mockCategoryRepository{
				statistics: &database.Statistics{
					Total:            12,
					CurrentMonth:     3,
					PreviousMonth:    2,
					Change:           1,
					ChangePercentage: &pct,
				},
			},
			expectedStatus: http.StatusOK,
			expectInBody: []string{
				`"status":"success"`,
				`"data":{"total":12,"current_month":3,"previous_month":2,"change":1,"change_percentage":50}`,
			},
			notExpectInBody: []string{
				`"category_id"`,
				`"category":`,
			},
		},
		{
			name: "Returns zero baseline with nil change percentage",
			mockRepo: &mockCategoryRepository{
				statistics: &database.Statistics{
					Total:            4,
					CurrentMonth:     2,
					PreviousMonth:    0,
					Change:           2,
					ChangePercentage: nil,
				},
			},
			expectedStatus: http.StatusOK,
			expectInBody: []string{
				`"status":"success"`,
				`"data":{"total":4,"current_month":2,"previous_month":0,"change":2,"change_percentage":null}`,
			},
		},
		{
			name:           "Returns 500 on repository failure",
			mockRepo:       &mockCategoryRepository{failOnStatistics: true},
			expectedStatus: http.StatusInternalServerError,
			expectInBody: []string{
				`"status":"error"`,
				`"failed to load category statistics"`,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			h := &Category{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			g.GET("/categories/statistics", h.statistics)
			g.GET("/categories/:id", h.show)

			req := httptest.NewRequest(http.MethodGet, "/v1/categories/statistics", nil)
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
