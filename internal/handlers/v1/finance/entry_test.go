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
	"github.com/jurgisjaska/binbogami/internal/database/entry"
	"github.com/jurgisjaska/binbogami/internal/database/location"
	"github.com/jurgisjaska/binbogami/internal/database/user"
	v1 "github.com/jurgisjaska/binbogami/internal/handlers/v1"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockEntryRepository struct {
	entries        map[uuid.UUID]*entry.Entry
	failOnFind     bool
	failOnFindMany bool
	failOnCreate   bool
	failOnUpdate   bool
	lastCreated    *entry.Entry
	lastUpdated    *entry.Entry
}

func (m *mockEntryRepository) Find(id uuid.UUID) (*entry.Entry, error) {
	if m.failOnFind {
		return nil, errors.New("database error finding entry")
	}
	e, ok := m.entries[id]
	if !ok || e.DeletedAt != nil {
		return nil, errors.New("entry not found")
	}
	return e, nil
}

func (m *mockEntryRepository) FindMany(request *api.Request, filter *database.Filter) (*entry.Entries, int, error) {
	if m.failOnFindMany {
		return nil, 0, errors.New("database error finding entries")
	}
	var res entry.Entries
	for _, e := range m.entries {
		if e.DeletedAt != nil {
			continue
		}
		res = append(res, *e)
	}
	return &res, len(res), nil
}

func (m *mockEntryRepository) FindManyByBook(id uuid.UUID, request *api.Request) (*entry.Entries, int, error) {
	if m.failOnFindMany {
		return nil, 0, errors.New("database error finding entries")
	}
	var res entry.Entries
	for _, e := range m.entries {
		if e.DeletedAt != nil || e.BookId != id {
			continue
		}
		res = append(res, *e)
	}
	return &res, len(res), nil
}

func (m *mockEntryRepository) FindManyByCategory(id uuid.UUID, request *api.Request) (*entry.Entries, int, error) {
	if m.failOnFindMany {
		return nil, 0, errors.New("database error finding entries")
	}
	var res entry.Entries
	for _, e := range m.entries {
		if e.DeletedAt != nil || e.CategoryId != id {
			continue
		}
		res = append(res, *e)
	}
	return &res, len(res), nil
}

func (m *mockEntryRepository) FindManyByLocation(id uuid.UUID, request *api.Request) (*entry.Entries, int, error) {
	if m.failOnFindMany {
		return nil, 0, errors.New("database error finding entries")
	}
	var res entry.Entries
	for _, e := range m.entries {
		if e.DeletedAt != nil || e.LocationId != id {
			continue
		}
		res = append(res, *e)
	}
	return &res, len(res), nil
}

func (m *mockEntryRepository) Create(e *models.Entry) (*entry.Entry, error) {
	if m.failOnCreate {
		return nil, errors.New("database error creating entry")
	}
	var createdBy *user.User
	if e.CreatedBy != nil {
		createdBy = &user.User{
			Id:      *e.CreatedBy,
			Email:   "samantha.carter@sgc.example.com",
			Name:    "Samantha",
			Surname: "Carter",
			Role:    user.RoleAdmin,
		}
	}
	entity := &entry.Entry{
		Id:          uuid.New(),
		Amount:      e.Amount,
		Description: e.Description,
		BookId:      e.BookId,
		Book: &book.Book{
			Id:        e.BookId,
			Name:      "Year 2026",
			CreatedAt: time.Now(),
		},
		CategoryId: e.CategoryId,
		Category: &category.Category{
			Id:        e.CategoryId,
			Name:      "Mission Supplies",
			CreatedAt: time.Now(),
		},
		LocationId: e.LocationId,
		Location: &location.Location{
			Id:        e.LocationId,
			Name:      "Cheyenne Mountain Complex",
			CreatedAt: time.Now(),
		},
		CreatedByID: e.CreatedBy,
		CreatedBy:   createdBy,
		CreatedAt:   time.Now(),
	}
	if m.entries == nil {
		m.entries = map[uuid.UUID]*entry.Entry{}
	}
	m.entries[entity.Id] = entity
	m.lastCreated = entity
	return entity, nil
}

func (m *mockEntryRepository) Update(e *entry.Entry) error {
	if m.failOnUpdate {
		return errors.New("database error updating entry")
	}
	if m.entries == nil {
		m.entries = map[uuid.UUID]*entry.Entry{}
	}
	m.entries[e.Id] = e
	m.lastUpdated = e
	return nil
}

func withEntryAuthUser(userID uuid.UUID) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			v1.SetActiveUser(c, &user.User{Id: userID})
			return next(c)
		}
	}
}

func createEntryTestFixtures() map[uuid.UUID]*entry.Entry {
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	tealcID := uuid.MustParse("aff84550-b21f-11ee-8ac0-5ab75f0c1cab")

	bookID := uuid.MustParse("7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b")
	cat1ID := uuid.MustParse("f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697")
	cat2ID := uuid.MustParse("01234567-89ab-4cde-a012-34567890abcd")
	loc1ID := uuid.MustParse("e0000000-0000-4000-8000-000000000002")
	loc2ID := uuid.MustParse("e0000000-0000-4000-8000-000000000004")

	now := time.Now()
	carterPos := "Major"
	carter := &user.User{
		Id:        carterID,
		Email:     "samantha.carter@sgc.example.com",
		Name:      "Samantha",
		Surname:   "Carter",
		Position:  &carterPos,
		Role:      user.RoleAdmin,
		CreatedAt: now,
	}
	tealc := &user.User{
		Id:        tealcID,
		Email:     "tealc.of.chulak@sgc.example.com",
		Name:      "Teal'c",
		Surname:   "Chulak",
		Role:      user.RoleDefault,
		CreatedAt: now,
	}

	bk := &book.Book{
		Id:        bookID,
		Name:      "Year 2026",
		CreatedAt: now,
	}
	cat1 := &category.Category{
		Id:        cat1ID,
		Name:      "Artifact Research",
		CreatedAt: now,
	}
	cat2 := &category.Category{
		Id:        cat2ID,
		Name:      "Mess Hall Provisions",
		CreatedAt: now,
	}
	loc1 := &location.Location{
		Id:        loc1ID,
		Name:      "Gate Room (Sub-Level 28)",
		CreatedAt: now,
	}
	loc2 := &location.Location{
		Id:        loc2ID,
		Name:      "Beta Site",
		CreatedAt: now,
	}

	desc1 := "P90 5.7x28mm ammunition crates (5000 rounds)"
	desc2 := "C4 plastic explosives block for off-world gate destruction"
	descDeleted := "SGC Infirmary emergency trauma surgical kits"

	entry1ID := uuid.MustParse("10000000-0000-4000-8000-000000000001")
	entry2ID := uuid.MustParse("10000000-0000-4000-8000-000000000002")
	entryDeletedID := uuid.MustParse("10000000-0000-4000-8000-000000000018")

	return map[uuid.UUID]*entry.Entry{
		entry1ID: {
			Id:          entry1ID,
			Amount:      9600.42,
			Description: &desc1,
			BookId:      bookID,
			Book:        bk,
			CategoryId:  cat1ID,
			Category:    cat1,
			LocationId:  loc1ID,
			Location:    loc1,
			CreatedByID: &carterID,
			CreatedBy:   carter,
			CreatedAt:   now,
		},
		entry2ID: {
			Id:          entry2ID,
			Amount:      399.54,
			Description: &desc2,
			BookId:      bookID,
			Book:        bk,
			CategoryId:  cat2ID,
			Category:    cat2,
			LocationId:  loc2ID,
			Location:    loc2,
			CreatedByID: &tealcID,
			CreatedBy:   tealc,
			CreatedAt:   now,
		},
		entryDeletedID: {
			Id:          entryDeletedID,
			Amount:      2353.31,
			Description: &descDeleted,
			BookId:      bookID,
			Book:        bk,
			CategoryId:  cat1ID,
			Category:    cat1,
			LocationId:  loc1ID,
			Location:    loc1,
			CreatedByID: &carterID,
			CreatedBy:   carter,
			CreatedAt:   now,
			DeletedAt:   &now,
		},
	}
}

func createEntryFixturesWithClosedAndDeletedBooks() map[uuid.UUID]*entry.Entry {
	fixtures := createEntryTestFixtures()
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	closedBookID := uuid.MustParse("5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a")
	deletedBookID := uuid.MustParse("1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7")
	cat1ID := uuid.MustParse("f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697")
	loc1ID := uuid.MustParse("e0000000-0000-4000-8000-000000000002")
	now := time.Now()
	carter := &user.User{
		Id:        carterID,
		Email:     "samantha.carter@sgc.example.com",
		Name:      "Samantha",
		Surname:   "Carter",
		Role:      user.RoleAdmin,
		CreatedAt: now,
	}

	closedDesc := "Archived 2025 iris telemetry calibration"
	closedEntryID := uuid.MustParse("10000000-0000-4000-8000-000000000091")
	fixtures[closedEntryID] = &entry.Entry{
		Id:          closedEntryID,
		Amount:      1250.00,
		Description: &closedDesc,
		BookId:      closedBookID,
		CategoryId:  cat1ID,
		LocationId:  loc1ID,
		CreatedByID: &carterID,
		CreatedBy:   carter,
		CreatedAt:   now,
	}

	deletedBookDesc := "Entry in soft-deleted book"
	deletedBookEntryID := uuid.MustParse("10000000-0000-4000-8000-000000000092")
	fixtures[deletedBookEntryID] = &entry.Entry{
		Id:          deletedBookEntryID,
		Amount:      450.00,
		Description: &deletedBookDesc,
		BookId:      deletedBookID,
		CategoryId:  cat1ID,
		LocationId:  loc1ID,
		CreatedByID: &carterID,
		CreatedBy:   carter,
		CreatedAt:   now,
	}

	return fixtures
}

func TestEntryIndex(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)

	tests := []struct {
		name           string
		targetURL      string
		mockRepo       *mockEntryRepository
		expectedStatus int
		expectInBody   []string
	}{
		{
			name:           "Default index returns active entries from fixtures",
			targetURL:      "/v1/entries",
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"P90 5.7x28mm ammunition crates", "C4 plastic explosives block", `"book":{"id":`, "Year 2026", `"category":{"id":`, "Artifact Research", `"location":{"id":`, "Gate Room (Sub-Level 28)", `"created_by":{"id":`, "samantha.carter@sgc.example.com", "tealc.of.chulak@sgc.example.com"},
		},
		{
			name:           "Database error on FindMany",
			targetURL:      "/v1/entries",
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures(), failOnFindMany: true},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"database error finding entries"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			h := &Entry{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			g.GET("/entries", h.index)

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

func TestEntryShow(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)

	tests := []struct {
		name           string
		targetURL      string
		mockRepo       *mockEntryRepository
		expectedStatus int
		expectInBody   []string
	}{
		{
			name:           "Show existing active entry fixture",
			targetURL:      "/v1/entries/10000000-0000-4000-8000-000000000001",
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"10000000-0000-4000-8000-000000000001", "P90 5.7x28mm ammunition crates", `"book":{"id":`, "Year 2026", `"category":{"id":`, "Artifact Research", `"location":{"id":`, "Gate Room (Sub-Level 28)", `"created_by":{"id":`, "samantha.carter@sgc.example.com"},
		},
		{
			name:           "Show non-existent entry UUID",
			targetURL:      "/v1/entries/00000000-0000-0000-0000-000000000000",
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"entry not found"},
		},
		{
			name:           "Show deleted entry fixture",
			targetURL:      "/v1/entries/10000000-0000-4000-8000-000000000018",
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"entry not found"},
		},
		{
			name:           "Show with invalid UUID format",
			targetURL:      "/v1/entries/invalid-entry-uuid",
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect entry"},
		},
		{
			name:           "Database error on Find",
			targetURL:      "/v1/entries/10000000-0000-4000-8000-000000000001",
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures(), failOnFind: true},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"entry not found"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			h := &Entry{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			g.GET("/entries/:id", h.show)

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

func TestEntryCreate(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	spoofedID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")

	openBookID := "7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b"
	closedBookID := "5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a"
	deletedBookID := "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"

	activeCatID := "d4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9"
	deletedCatID := "fedcba98-7654-4321-8fed-cba987654321"

	activeLocID := "e0000000-0000-4000-8000-000000000001"
	deletedLocID := "e0000000-0000-4000-8000-000000000027"

	missingID := "11111111-1111-4111-8111-111111111111"

	tests := []struct {
		name           string
		payload        string
		authUserID     *uuid.UUID
		mockRepo       *mockEntryRepository
		mockBookRepo   *mockBookRepository
		mockCatRepo    *mockCategoryRepository
		mockLocRepo    *mockLocationRepository
		expectedStatus int
		expectInBody   []string
		verifyCreated  func(t *testing.T, repo *mockEntryRepository)
	}{
		{
			name:           "Create entry with all valid fields",
			payload:        `{"book_id":"` + openBookID + `","category_id":"` + activeCatID + `","location_id":"` + activeLocID + `","amount":4143.56,"description":"Naquadah generator Mark II refit"}`,
			authUserID:     &carterID,
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"Naquadah generator Mark II refit", "4143.56", `"book":{"id":"` + openBookID + `"`, `"category":{"id":"` + activeCatID + `"`, `"location":{"id":"` + activeLocID + `"`, `"created_by":{"id":"` + carterID.String() + `"`, "samantha.carter@sgc.example.com"},
			verifyCreated: func(t *testing.T, repo *mockEntryRepository) {
				require.NotNil(t, repo.lastCreated)
				assert.Equal(t, 4143.56, repo.lastCreated.Amount)
				require.NotNil(t, repo.lastCreated.Book)
				assert.Equal(t, uuid.MustParse(openBookID), repo.lastCreated.Book.Id)
				require.NotNil(t, repo.lastCreated.Category)
				assert.Equal(t, uuid.MustParse(activeCatID), repo.lastCreated.Category.Id)
				require.NotNil(t, repo.lastCreated.Location)
				assert.Equal(t, uuid.MustParse(activeLocID), repo.lastCreated.Location.Id)
				require.NotNil(t, repo.lastCreated.CreatedByID)
				assert.Equal(t, carterID, *repo.lastCreated.CreatedByID)
				require.NotNil(t, repo.lastCreated.CreatedBy)
				assert.Equal(t, carterID, repo.lastCreated.CreatedBy.Id)
			},
		},
		{
			name:           "Create entry with negative amount and without optional description",
			payload:        `{"book_id":"` + openBookID + `","category_id":"` + activeCatID + `","location_id":"` + activeLocID + `","amount":-735.99}`,
			authUserID:     &carterID,
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"-735.99", `"created_by":{"id":"` + carterID.String() + `"`},
			verifyCreated: func(t *testing.T, repo *mockEntryRepository) {
				require.NotNil(t, repo.lastCreated)
				assert.Nil(t, repo.lastCreated.Description)
				assert.Equal(t, -735.99, repo.lastCreated.Amount)
			},
		},
		{
			name:           "Create ignores client-supplied CreatedBy and uses authenticated user",
			payload:        `{"book_id":"` + openBookID + `","category_id":"` + activeCatID + `","location_id":"` + activeLocID + `","amount":250.00,"CreatedBy":"` + spoofedID.String() + `"}`,
			authUserID:     &carterID,
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{`"created_by":{"id":"` + carterID.String() + `"`},
			verifyCreated: func(t *testing.T, repo *mockEntryRepository) {
				require.NotNil(t, repo.lastCreated)
				require.NotNil(t, repo.lastCreated.CreatedByID)
				assert.Equal(t, carterID, *repo.lastCreated.CreatedByID)
				assert.NotEqual(t, spoofedID, *repo.lastCreated.CreatedByID)
			},
		},
		{
			name:           "Invalid JSON payload returns 400",
			payload:        `{"amount":`,
			authUserID:     &carterID,
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect entry data"},
		},
		{
			name:           "Invalid UUID in payload returns 400",
			payload:        `{"book_id":"not-a-uuid","category_id":"` + activeCatID + `","location_id":"` + activeLocID + `","amount":100}`,
			authUserID:     &carterID,
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect entry data"},
		},
		{
			name:           "Missing book_id returns 422",
			payload:        `{"category_id":"` + activeCatID + `","location_id":"` + activeLocID + `","amount":100}`,
			authUserID:     &carterID,
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect entry data"},
		},
		{
			name:           "Missing category_id returns 422",
			payload:        `{"book_id":"` + openBookID + `","location_id":"` + activeLocID + `","amount":100}`,
			authUserID:     &carterID,
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect entry data"},
		},
		{
			name:           "Missing location_id returns 422",
			payload:        `{"book_id":"` + openBookID + `","category_id":"` + activeCatID + `","amount":100}`,
			authUserID:     &carterID,
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect entry data"},
		},
		{
			name:           "Zero or missing amount returns 422",
			payload:        `{"book_id":"` + openBookID + `","category_id":"` + activeCatID + `","location_id":"` + activeLocID + `","amount":0}`,
			authUserID:     &carterID,
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect entry data"},
		},
		{
			name:           "Missing authentication token returns 401",
			payload:        `{"book_id":"` + openBookID + `","category_id":"` + activeCatID + `","location_id":"` + activeLocID + `","amount":100}`,
			authUserID:     nil,
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnauthorized,
			expectInBody:   []string{"invalid authentication token"},
		},
		{
			name:           "Non-existent book returns 422",
			payload:        `{"book_id":"` + missingID + `","category_id":"` + activeCatID + `","location_id":"` + activeLocID + `","amount":100}`,
			authUserID:     &carterID,
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"book not found"},
		},
		{
			name:           "Deleted book returns 422",
			payload:        `{"book_id":"` + deletedBookID + `","category_id":"` + activeCatID + `","location_id":"` + activeLocID + `","amount":100}`,
			authUserID:     &carterID,
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"book not found"},
		},
		{
			name:           "Closed book returns 422",
			payload:        `{"book_id":"` + closedBookID + `","category_id":"` + activeCatID + `","location_id":"` + activeLocID + `","amount":100}`,
			authUserID:     &carterID,
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"book is closed"},
		},
		{
			name:           "Non-existent category returns 422",
			payload:        `{"book_id":"` + openBookID + `","category_id":"` + missingID + `","location_id":"` + activeLocID + `","amount":100}`,
			authUserID:     &carterID,
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"category not found"},
		},
		{
			name:           "Deleted category returns 422",
			payload:        `{"book_id":"` + openBookID + `","category_id":"` + deletedCatID + `","location_id":"` + activeLocID + `","amount":100}`,
			authUserID:     &carterID,
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"category not found"},
		},
		{
			name:           "Non-existent location returns 422",
			payload:        `{"book_id":"` + openBookID + `","category_id":"` + activeCatID + `","location_id":"` + missingID + `","amount":100}`,
			authUserID:     &carterID,
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"location not found"},
		},
		{
			name:           "Deleted location returns 422",
			payload:        `{"book_id":"` + openBookID + `","category_id":"` + activeCatID + `","location_id":"` + deletedLocID + `","amount":100}`,
			authUserID:     &carterID,
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"location not found"},
		},
		{
			name:           "Database error on Create returns 500",
			payload:        `{"book_id":"` + openBookID + `","category_id":"` + activeCatID + `","location_id":"` + activeLocID + `","amount":100}`,
			authUserID:     &carterID,
			mockRepo:       &mockEntryRepository{entries: createEntryTestFixtures(), failOnCreate: true},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to create entry"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			e.Validator = &api.Validator{Validator: validator.New()}
			g := e.Group("/v1")
			if tt.authUserID != nil {
				g.Use(withEntryAuthUser(*tt.authUserID))
			}

			h := &Entry{
				echo:               g,
				repository:         tt.mockRepo,
				bookRepository:     tt.mockBookRepo,
				categoryRepository: tt.mockCatRepo,
				locationRepository: tt.mockLocRepo,
				auditlog:           logger,
			}
			g.POST("/entries", h.create)

			req := httptest.NewRequest(http.MethodPost, "/v1/entries", strings.NewReader(tt.payload))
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

func TestEntryUpdate(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	entry1ID := "10000000-0000-4000-8000-000000000001"
	entryDeletedID := "10000000-0000-4000-8000-000000000018"
	entryInClosedBookID := "10000000-0000-4000-8000-000000000091"
	entryInDeletedBookID := "10000000-0000-4000-8000-000000000092"

	openBookID := "7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b"
	otherOpenBookID := "9c8d7e6f-5a4b-4c2d-9e0f-9a8b7c6d5e4f"
	closedBookID := "5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a"
	deletedBookID := "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"

	activeCatID := "d4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9"
	deletedCatID := "fedcba98-7654-4321-8fed-cba987654321"

	activeLocID := "e0000000-0000-4000-8000-000000000001"
	deletedLocID := "e0000000-0000-4000-8000-000000000027"

	missingID := "11111111-1111-4111-8111-111111111111"

	tests := []struct {
		name           string
		targetURL      string
		payload        string
		mockRepo       *mockEntryRepository
		mockBookRepo   *mockBookRepository
		mockCatRepo    *mockCategoryRepository
		mockLocRepo    *mockLocationRepository
		expectedStatus int
		expectInBody   []string
		verifyUpdated  func(t *testing.T, repo *mockEntryRepository)
	}{
		{
			name:           "Update existing entry in same open book",
			targetURL:      "/v1/entries/" + entry1ID,
			payload:        `{"book_id":"` + openBookID + `","category_id":"` + activeCatID + `","location_id":"` + activeLocID + `","amount":10250.75,"description":"Updated P90 ammunition order"}`,
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{entry1ID, "10250.75", "Updated P90 ammunition order", `"book":{"id":"` + openBookID + `"`, "Year 2026", `"category":{"id":"` + activeCatID + `"`, "Mission Supplies", `"location":{"id":"` + activeLocID + `"`, "Cheyenne Mountain Complex", `"created_by":{"id":`, "samantha.carter@sgc.example.com"},
			verifyUpdated: func(t *testing.T, repo *mockEntryRepository) {
				require.NotNil(t, repo.lastUpdated)
				assert.Equal(t, 10250.75, repo.lastUpdated.Amount)
				require.NotNil(t, repo.lastUpdated.Book)
				assert.Equal(t, "Year 2026", repo.lastUpdated.Book.Name)
				assert.Nil(t, repo.lastUpdated.Book.CreatedBy)
				assert.Equal(t, uuid.MustParse(activeCatID), repo.lastUpdated.CategoryId)
				require.NotNil(t, repo.lastUpdated.Category)
				assert.Equal(t, "Mission Supplies", repo.lastUpdated.Category.Name)
				assert.Nil(t, repo.lastUpdated.Category.CreatedBy)
				assert.Equal(t, uuid.MustParse(activeLocID), repo.lastUpdated.LocationId)
				require.NotNil(t, repo.lastUpdated.Location)
				assert.Equal(t, "Cheyenne Mountain Complex", repo.lastUpdated.Location.Name)
				assert.Nil(t, repo.lastUpdated.Location.CreatedBy)
				assert.NotNil(t, repo.lastUpdated.UpdatedAt)
			},
		},
		{
			name:           "Update existing entry moving it to another open book",
			targetURL:      "/v1/entries/" + entry1ID,
			payload:        `{"book_id":"` + otherOpenBookID + `","category_id":"` + activeCatID + `","location_id":"` + activeLocID + `","amount":-512.25}`,
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{entry1ID, `"book":{"id":"` + otherOpenBookID + `"`, "Year 2026 - Off-World Trade", "-512.25"},
			verifyUpdated: func(t *testing.T, repo *mockEntryRepository) {
				require.NotNil(t, repo.lastUpdated)
				assert.Equal(t, uuid.MustParse(otherOpenBookID), repo.lastUpdated.BookId)
				require.NotNil(t, repo.lastUpdated.Book)
				assert.Equal(t, "Year 2026 - Off-World Trade & Barter", repo.lastUpdated.Book.Name)
				assert.Nil(t, repo.lastUpdated.Book.CreatedBy)
				assert.Nil(t, repo.lastUpdated.Description)
				assert.NotNil(t, repo.lastUpdated.UpdatedAt)
			},
		},
		{
			name:           "Update with invalid UUID format returns 400",
			targetURL:      "/v1/entries/not-a-uuid",
			payload:        `{"book_id":"` + openBookID + `","category_id":"` + activeCatID + `","location_id":"` + activeLocID + `","amount":100}`,
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect entry"},
		},
		{
			name:           "Update with invalid JSON returns 400",
			targetURL:      "/v1/entries/" + entry1ID,
			payload:        `{"amount":`,
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect entry data"},
		},
		{
			name:           "Update with validation error returns 422",
			targetURL:      "/v1/entries/" + entry1ID,
			payload:        `{"book_id":"` + openBookID + `","amount":0}`,
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect entry data"},
		},
		{
			name:           "Update non-existent entry returns 404",
			targetURL:      "/v1/entries/00000000-0000-0000-0000-000000000000",
			payload:        `{"book_id":"` + openBookID + `","category_id":"` + activeCatID + `","location_id":"` + activeLocID + `","amount":100}`,
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"entry not found"},
		},
		{
			name:           "Update deleted entry returns 404",
			targetURL:      "/v1/entries/" + entryDeletedID,
			payload:        `{"book_id":"` + openBookID + `","category_id":"` + activeCatID + `","location_id":"` + activeLocID + `","amount":100}`,
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"entry not found"},
		},
		{
			name:           "Update entry belonging to closed book returns 422",
			targetURL:      "/v1/entries/" + entryInClosedBookID,
			payload:        `{"book_id":"` + openBookID + `","category_id":"` + activeCatID + `","location_id":"` + activeLocID + `","amount":100}`,
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"book is closed"},
		},
		{
			name:           "Update entry belonging to deleted book returns 422",
			targetURL:      "/v1/entries/" + entryInDeletedBookID,
			payload:        `{"book_id":"` + openBookID + `","category_id":"` + activeCatID + `","location_id":"` + activeLocID + `","amount":100}`,
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"book not found"},
		},
		{
			name:           "Update moving entry to closed target book returns 422",
			targetURL:      "/v1/entries/" + entry1ID,
			payload:        `{"book_id":"` + closedBookID + `","category_id":"` + activeCatID + `","location_id":"` + activeLocID + `","amount":100}`,
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"book is closed"},
		},
		{
			name:           "Update moving entry to non-existent target book returns 422",
			targetURL:      "/v1/entries/" + entry1ID,
			payload:        `{"book_id":"` + missingID + `","category_id":"` + activeCatID + `","location_id":"` + activeLocID + `","amount":100}`,
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"book not found"},
		},
		{
			name:           "Update moving entry to deleted target book returns 422",
			targetURL:      "/v1/entries/" + entry1ID,
			payload:        `{"book_id":"` + deletedBookID + `","category_id":"` + activeCatID + `","location_id":"` + activeLocID + `","amount":100}`,
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"book not found"},
		},
		{
			name:           "Update with deleted category returns 422",
			targetURL:      "/v1/entries/" + entry1ID,
			payload:        `{"book_id":"` + openBookID + `","category_id":"` + deletedCatID + `","location_id":"` + activeLocID + `","amount":100}`,
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"category not found"},
		},
		{
			name:           "Update with deleted location returns 422",
			targetURL:      "/v1/entries/" + entry1ID,
			payload:        `{"book_id":"` + openBookID + `","category_id":"` + activeCatID + `","location_id":"` + deletedLocID + `","amount":100}`,
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"location not found"},
		},
		{
			name:           "Database error on Find returns 404",
			targetURL:      "/v1/entries/" + entry1ID,
			payload:        `{"book_id":"` + openBookID + `","category_id":"` + activeCatID + `","location_id":"` + activeLocID + `","amount":100}`,
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks(), failOnFind: true},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"entry not found"},
		},
		{
			name:           "Database error on Update returns 500",
			targetURL:      "/v1/entries/" + entry1ID,
			payload:        `{"book_id":"` + openBookID + `","category_id":"` + activeCatID + `","location_id":"` + activeLocID + `","amount":100}`,
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks(), failOnUpdate: true},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			mockCatRepo:    &mockCategoryRepository{categories: createCategoryTestFixtures()},
			mockLocRepo:    &mockLocationRepository{locations: createLocationTestFixtures()},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to update entry"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			e.Validator = &api.Validator{Validator: validator.New()}
			g := e.Group("/v1")
			h := &Entry{
				echo:               g,
				repository:         tt.mockRepo,
				bookRepository:     tt.mockBookRepo,
				categoryRepository: tt.mockCatRepo,
				locationRepository: tt.mockLocRepo,
				auditlog:           logger,
			}
			g.PUT("/entries/:id", h.update)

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

func TestEntryDestroy(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	entry1ID := "10000000-0000-4000-8000-000000000001"
	entryDeletedID := "10000000-0000-4000-8000-000000000018"
	entryInClosedBookID := "10000000-0000-4000-8000-000000000091"
	entryInDeletedBookID := "10000000-0000-4000-8000-000000000092"

	tests := []struct {
		name           string
		targetURL      string
		mockRepo       *mockEntryRepository
		mockBookRepo   *mockBookRepository
		expectedStatus int
		expectInBody   []string
		verifyDeleted  func(t *testing.T, repo *mockEntryRepository)
	}{
		{
			name:           "Soft-delete existing active entry in open book",
			targetURL:      "/v1/entries/" + entry1ID,
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{entry1ID, "P90 5.7x28mm ammunition crates", `"created_by":{"id":`, "samantha.carter@sgc.example.com"},
			verifyDeleted: func(t *testing.T, repo *mockEntryRepository) {
				require.NotNil(t, repo.lastUpdated)
				assert.NotNil(t, repo.lastUpdated.DeletedAt)
			},
		},
		{
			name:           "Destroy with invalid UUID format returns 400",
			targetURL:      "/v1/entries/not-a-uuid",
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect entry"},
		},
		{
			name:           "Destroy non-existent entry returns 404",
			targetURL:      "/v1/entries/00000000-0000-0000-0000-000000000000",
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"entry not found"},
		},
		{
			name:           "Destroy already deleted entry returns 404",
			targetURL:      "/v1/entries/" + entryDeletedID,
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"entry not found"},
		},
		{
			name:           "Destroy entry belonging to closed book returns 422",
			targetURL:      "/v1/entries/" + entryInClosedBookID,
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"book is closed"},
		},
		{
			name:           "Destroy entry belonging to deleted book returns 422",
			targetURL:      "/v1/entries/" + entryInDeletedBookID,
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks()},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"book not found"},
		},
		{
			name:           "Database error on Find returns 404",
			targetURL:      "/v1/entries/" + entry1ID,
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks(), failOnFind: true},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"entry not found"},
		},
		{
			name:           "Database error on Update returns 500",
			targetURL:      "/v1/entries/" + entry1ID,
			mockRepo:       &mockEntryRepository{entries: createEntryFixturesWithClosedAndDeletedBooks(), failOnUpdate: true},
			mockBookRepo:   &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to delete entry"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			h := &Entry{
				echo:           g,
				repository:     tt.mockRepo,
				bookRepository: tt.mockBookRepo,
				auditlog:       logger,
			}
			g.DELETE("/entries/:id", h.destroy)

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
