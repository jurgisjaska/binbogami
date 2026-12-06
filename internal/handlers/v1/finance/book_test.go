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
	"github.com/jurgisjaska/binbogami/internal/database/book"
	"github.com/jurgisjaska/binbogami/internal/database/user"
	v1 "github.com/jurgisjaska/binbogami/internal/handlers/v1"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockBookRepository struct {
	books          map[uuid.UUID]*book.Book
	failOnFind     bool
	failOnFindMany bool
	failOnCreate   bool
	failOnUpdate   bool
	lastCreated    *book.Book
	lastUpdated    *book.Book
}

func (m *mockBookRepository) Find(id uuid.UUID) (*book.Book, error) {
	if m.failOnFind {
		return nil, errors.New("database error finding book")
	}
	b, ok := m.books[id]
	if !ok || b.DeletedAt != nil {
		return nil, errors.New("book not found")
	}
	return b, nil
}

func (m *mockBookRepository) FindByName(name string) (*book.Book, error) {
	for _, b := range m.books {
		if b.Name == name {
			return b, nil
		}
	}
	return nil, errors.New("book not found")
}

func (m *mockBookRepository) FindMany(request *api.Request, status string) (*book.Books, int, error) {
	if m.failOnFindMany {
		return nil, 0, errors.New("database error finding books")
	}
	var res book.Books
	for _, b := range m.books {
		if b.DeletedAt != nil {
			continue
		}
		if status == "closed" && b.ClosedAt == nil {
			continue
		}
		if (status == "" || status == "active") && b.ClosedAt != nil {
			continue
		}
		if request != nil && request.Search != "" && !strings.Contains(strings.ToLower(b.Name), strings.ToLower(request.Search)) {
			continue
		}
		res = append(res, *b)
	}
	return &res, len(res), nil
}

func (m *mockBookRepository) Create(b *models.Book) (*book.Book, error) {
	if m.failOnCreate {
		return nil, errors.New("database error creating book")
	}
	var createdBy *user.User
	if b.CreatedBy != nil {
		createdBy = &user.User{
			Id:      *b.CreatedBy,
			Email:   "jack.oneil@sgc.example.com",
			Name:    "Jack",
			Surname: "O'Neill",
			Role:    user.RoleOwner,
		}
	}
	entity := &book.Book{
		Id:          uuid.New(),
		Name:        b.Name,
		Description: b.Description,
		CreatedByID: b.CreatedBy,
		CreatedBy:   createdBy,
		CreatedAt:   time.Now(),
	}
	if m.books == nil {
		m.books = map[uuid.UUID]*book.Book{}
	}
	m.books[entity.Id] = entity
	m.lastCreated = entity
	return entity, nil
}

func (m *mockBookRepository) Update(b *book.Book) error {
	if m.failOnUpdate {
		return errors.New("database error updating book")
	}
	if m.books == nil {
		m.books = map[uuid.UUID]*book.Book{}
	}
	m.books[b.Id] = b
	m.lastUpdated = b
	return nil
}

func withBookAuthUser(userID uuid.UUID) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			v1.SetActiveUser(c, &user.User{Id: userID})
			return next(c)
		}
	}
}

func createBookTestFixtures() map[uuid.UUID]*book.Book {
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	tealcID := uuid.MustParse("aff84550-b21f-11ee-8ac0-5ab75f0c1cab")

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
	tealc := &user.User{
		Id:        tealcID,
		Email:     "tealc.of.chulak@sgc.example.com",
		Name:      "Teal'c",
		Surname:   "Chulak",
		Role:      user.RoleDefault,
		CreatedAt: now,
	}

	desc2025 := "The book for year of 2025"
	desc2026 := "The book for year of 2026"
	descOffWorld := "Financial ledger for off-world trading, naquadah exchanges, and planetary bartering"
	descDeleted := "Book that was created incorrect and deleted"

	book2026ID := uuid.MustParse("7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b")
	book2025ID := uuid.MustParse("5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a")
	bookOffWorldID := uuid.MustParse("9c8d7e6f-5a4b-4c2d-9e0f-9a8b7c6d5e4f")
	bookDeletedID := uuid.MustParse("1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7")

	return map[uuid.UUID]*book.Book{
		book2026ID: {
			Id:          book2026ID,
			Name:        "Year 2026",
			Description: &desc2026,
			CreatedByID: &jackID,
			CreatedBy:   jack,
			CreatedAt:   now,
		},
		book2025ID: {
			Id:          book2025ID,
			Name:        "Year 2025",
			Description: &desc2025,
			CreatedByID: &jackID,
			CreatedBy:   jack,
			CreatedAt:   now,
			ClosedAt:    &now,
		},
		bookOffWorldID: {
			Id:          bookOffWorldID,
			Name:        "Year 2026 - Off-World Trade & Barter",
			Description: &descOffWorld,
			CreatedByID: &tealcID,
			CreatedBy:   tealc,
			CreatedAt:   now,
		},
		bookDeletedID: {
			Id:          bookDeletedID,
			Name:        "Year 2025 deleted",
			Description: &descDeleted,
			CreatedByID: &carterID,
			CreatedBy:   carter,
			CreatedAt:   now,
			DeletedAt:   &now,
		},
	}
}

func TestBookIndex(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)

	tests := []struct {
		name           string
		targetURL      string
		mockRepo       *mockBookRepository
		expectedStatus int
		expectInBody   []string
		notInBody      []string
	}{
		{
			name:           "Default index returns active books from fixtures",
			targetURL:      "/v1/books",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"Year 2026", "Off-World", `"created_by":{"id":`, "jack.oneil@sgc.example.com", "tealc.of.chulak@sgc.example.com"},
			notInBody:      []string{"Year 2025"},
		},
		{
			name:           "Filter index by status closed",
			targetURL:      "/v1/books?status=closed",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"Year 2025", `"created_by":{"id":`, "jack.oneil@sgc.example.com"},
			notInBody:      []string{"Year 2026"},
		},
		{
			name:           "Filter index by status any",
			targetURL:      "/v1/books?status=any",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"Year 2026", "Year 2025", "Off-World"},
			notInBody:      []string{"Year 2025 deleted"},
		},
		{
			name:           "Search index by search parameter",
			targetURL:      "/v1/books?search=Off-World",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"Off-World"},
			notInBody:      []string{`"name":"Year 2026"`},
		},
		{
			name:           "Database error on FindMany",
			targetURL:      "/v1/books",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures(), failOnFindMany: true},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"database error finding books"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			h := &Book{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			g.GET("/books", h.index)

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

func TestBookShow(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)

	tests := []struct {
		name           string
		targetURL      string
		mockRepo       *mockBookRepository
		expectedStatus int
		expectInBody   []string
	}{
		{
			name:           "Show existing active book fixture",
			targetURL:      "/v1/books/7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b", "Year 2026", `"created_by":{"id":`, "jack.oneil@sgc.example.com"},
		},
		{
			name:           "Show non-existent book UUID",
			targetURL:      "/v1/books/00000000-0000-0000-0000-000000000000",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"book not found"},
		},
		{
			name:           "Show deleted book fixture",
			targetURL:      "/v1/books/1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"book not found"},
		},
		{
			name:           "Show with invalid UUID format",
			targetURL:      "/v1/books/invalid-uuid-format",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect book"},
		},
		{
			name:           "Database error on Find",
			targetURL:      "/v1/books/7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures(), failOnFind: true},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"book not found"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			h := &Book{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			g.GET("/books/:id", h.show)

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

func TestBookEntries(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	book2026ID := "7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b"
	bookDeletedID := "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"

	tests := []struct {
		name           string
		targetURL      string
		mockRepo       *mockBookRepository
		mockEntryRepo  *mockEntryRepository
		expectedStatus int
		expectInBody   []string
		notInBody      []string
	}{
		{
			name:           "Returns active entries for existing book",
			targetURL:      "/v1/books/" + book2026ID + "/entries",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			mockEntryRepo:  &mockEntryRepository{entries: createEntryTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"P90 5.7x28mm ammunition crates", "C4 plastic explosives block"},
			notInBody:      []string{"SGC Infirmary"},
		},
		{
			name:           "Invalid book UUID returns 400",
			targetURL:      "/v1/books/not-a-uuid/entries",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			mockEntryRepo:  &mockEntryRepository{entries: createEntryTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect book"},
		},
		{
			name:           "Non-existent book returns 404",
			targetURL:      "/v1/books/00000000-0000-0000-0000-000000000000/entries",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			mockEntryRepo:  &mockEntryRepository{entries: createEntryTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"book not found"},
		},
		{
			name:           "Deleted book returns 404",
			targetURL:      "/v1/books/" + bookDeletedID + "/entries",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			mockEntryRepo:  &mockEntryRepository{entries: createEntryTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"book not found"},
		},
		{
			name:           "Database error on FindManyByBook returns 404",
			targetURL:      "/v1/books/" + book2026ID + "/entries",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			mockEntryRepo:  &mockEntryRepository{entries: createEntryTestFixtures(), failOnFindMany: true},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"database error finding entries"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			h := &Book{
				echo:            g,
				repository:      tt.mockRepo,
				entryRepository: tt.mockEntryRepo,
				auditlog:        logger,
			}
			g.GET("/books/:id/entries", h.entries)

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

func TestBookCreate(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	spoofedID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")

	tests := []struct {
		name           string
		payload        string
		authUserID     *uuid.UUID
		mockRepo       *mockBookRepository
		expectedStatus int
		expectInBody   []string
		verifyCreated  func(t *testing.T, repo *mockBookRepository)
	}{
		{
			name:           "Create book with all valid fields",
			payload:        `{"name":"Year 2027 - Atlantis","description":"Pegasus galaxy supply and ZPM accounting"}`,
			authUserID:     &jackID,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"Year 2027 - Atlantis", "Pegasus galaxy supply", `"created_by":{"id":"` + jackID.String() + `"`, "jack.oneil@sgc.example.com"},
			verifyCreated: func(t *testing.T, repo *mockBookRepository) {
				require.NotNil(t, repo.lastCreated)
				require.NotNil(t, repo.lastCreated.CreatedByID)
				assert.Equal(t, jackID, *repo.lastCreated.CreatedByID)
				require.NotNil(t, repo.lastCreated.CreatedBy)
				assert.Equal(t, jackID, repo.lastCreated.CreatedBy.Id)
			},
		},
		{
			name:           "Create book with only required name",
			payload:        `{"name":"Year 2027"}`,
			authUserID:     &jackID,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"Year 2027", `"created_by":{"id":"` + jackID.String() + `"`},
			verifyCreated: func(t *testing.T, repo *mockBookRepository) {
				require.NotNil(t, repo.lastCreated)
				assert.Nil(t, repo.lastCreated.Description)
				require.NotNil(t, repo.lastCreated.CreatedByID)
				assert.Equal(t, jackID, *repo.lastCreated.CreatedByID)
				require.NotNil(t, repo.lastCreated.CreatedBy)
				assert.Equal(t, jackID, repo.lastCreated.CreatedBy.Id)
			},
		},
		{
			name:           "Create ignores client-supplied CreatedBy and uses JWT user",
			payload:        `{"name":"Daedalus Fleet Budget","CreatedBy":"` + spoofedID.String() + `"}`,
			authUserID:     &jackID,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"Daedalus Fleet Budget", `"created_by":{"id":"` + jackID.String() + `"`},
			verifyCreated: func(t *testing.T, repo *mockBookRepository) {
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
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect book data"},
		},
		{
			name:           "Missing name returns 422",
			payload:        `{"description":"Missing name field"}`,
			authUserID:     &jackID,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect book data"},
		},
		{
			name:           "Short name returns 422",
			payload:        `{"name":"SG"}`,
			authUserID:     &jackID,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect book data"},
		},
		{
			name:           "Name exceeding VARCHAR(128) returns 422",
			payload:        `{"name":"` + strings.Repeat("a", 129) + `"}`,
			authUserID:     &jackID,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect book data"},
		},
		{
			name:           "Missing JWT token returns 401",
			payload:        `{"name":"Year 2027"}`,
			authUserID:     nil,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusUnauthorized,
			expectInBody:   []string{"invalid authentication token"},
		},
		{
			name:           "Duplicate active book name returns 422",
			payload:        `{"name":"Year 2026"}`,
			authUserID:     &jackID,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"book already exists"},
		},
		{
			name:           "Duplicate soft-deleted book name returns 422",
			payload:        `{"name":"Year 2025 deleted"}`,
			authUserID:     &jackID,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"book already exists"},
		},
		{
			name:           "Database error on Create returns 500",
			payload:        `{"name":"Year 2027"}`,
			authUserID:     &jackID,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures(), failOnCreate: true},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to create book"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			e.Validator = &api.Validator{Validator: validator.New()}
			g := e.Group("/v1")
			if tt.authUserID != nil {
				g.Use(withBookAuthUser(*tt.authUserID))
			}

			h := &Book{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			g.POST("/books", h.create)

			req := httptest.NewRequest(http.MethodPost, "/v1/books", strings.NewReader(tt.payload))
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

func TestBookUpdate(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	book2026ID := "7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b"
	bookDeletedID := "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"

	tests := []struct {
		name           string
		targetURL      string
		payload        string
		mockRepo       *mockBookRepository
		expectedStatus int
		expectInBody   []string
		verifyUpdated  func(t *testing.T, repo *mockBookRepository)
	}{
		{
			name:           "Update existing book with all fields",
			targetURL:      "/v1/books/" + book2026ID,
			payload:        `{"name":"Year 2026 - SGC Operations","description":"Updated primary SGC ledger"}`,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{book2026ID, "Year 2026 - SGC Operations", "Updated primary SGC ledger", `"created_by":{"id":`, "jack.oneil@sgc.example.com"},
			verifyUpdated: func(t *testing.T, repo *mockBookRepository) {
				require.NotNil(t, repo.lastUpdated)
				assert.Equal(t, "Year 2026 - SGC Operations", repo.lastUpdated.Name)
				assert.NotNil(t, repo.lastUpdated.UpdatedAt)
			},
		},
		{
			name:           "Update existing book keeping its own name",
			targetURL:      "/v1/books/" + book2026ID,
			payload:        `{"name":"Year 2026","description":"Refined annual ledger description"}`,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{book2026ID, "Year 2026", "Refined annual ledger description"},
		},
		{
			name:           "Update with invalid UUID format returns 400",
			targetURL:      "/v1/books/not-a-uuid",
			payload:        `{"name":"Year 2026 - SGC"}`,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect book"},
		},
		{
			name:           "Update with invalid JSON returns 400",
			targetURL:      "/v1/books/" + book2026ID,
			payload:        `{"name":`,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect book data"},
		},
		{
			name:           "Update with validation error returns 422",
			targetURL:      "/v1/books/" + book2026ID,
			payload:        `{"name":"No"}`,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"incorrect book data"},
		},
		{
			name:           "Update non-existent book returns 404",
			targetURL:      "/v1/books/00000000-0000-0000-0000-000000000000",
			payload:        `{"name":"Year 2026 - SGC"}`,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"book not found"},
		},
		{
			name:           "Update deleted book returns 404",
			targetURL:      "/v1/books/" + bookDeletedID,
			payload:        `{"name":"Year 2026 - SGC"}`,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"book not found"},
		},
		{
			name:           "Update to duplicate name of another active book returns 422",
			targetURL:      "/v1/books/" + book2026ID,
			payload:        `{"name":"Year 2026 - Off-World Trade & Barter"}`,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"book already exists"},
		},
		{
			name:           "Update to duplicate name of soft-deleted book returns 422",
			targetURL:      "/v1/books/" + book2026ID,
			payload:        `{"name":"Year 2025 deleted"}`,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"book already exists"},
		},
		{
			name:           "Database error on Find returns 404",
			targetURL:      "/v1/books/" + book2026ID,
			payload:        `{"name":"Year 2026 - SGC"}`,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures(), failOnFind: true},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"book not found"},
		},
		{
			name:           "Database error on Update returns 500",
			targetURL:      "/v1/books/" + book2026ID,
			payload:        `{"name":"Year 2026 - SGC"}`,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures(), failOnUpdate: true},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to update book"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			e.Validator = &api.Validator{Validator: validator.New()}
			g := e.Group("/v1")
			h := &Book{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			g.PUT("/books/:id", h.update)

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

func TestBookClose(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	book2026ID := "7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b"
	book2025ID := "5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a"
	bookDeletedID := "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"

	tests := []struct {
		name           string
		targetURL      string
		mockRepo       *mockBookRepository
		expectedStatus int
		expectInBody   []string
		verifyClosed   func(t *testing.T, repo *mockBookRepository)
	}{
		{
			name:           "Close existing active book",
			targetURL:      "/v1/books/" + book2026ID + "/close",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{book2026ID, "Year 2026", `"created_by":{"id":`, "jack.oneil@sgc.example.com"},
			verifyClosed: func(t *testing.T, repo *mockBookRepository) {
				require.NotNil(t, repo.lastUpdated)
				assert.NotNil(t, repo.lastUpdated.ClosedAt)
				assert.NotNil(t, repo.lastUpdated.UpdatedAt)
				assert.Nil(t, repo.lastUpdated.DeletedAt)
			},
		},
		{
			name:           "Close already closed book returns 422",
			targetURL:      "/v1/books/" + book2025ID + "/close",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"book already closed"},
		},
		{
			name:           "Close with invalid UUID format returns 400",
			targetURL:      "/v1/books/not-a-uuid/close",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect book"},
		},
		{
			name:           "Close non-existent book returns 404",
			targetURL:      "/v1/books/00000000-0000-0000-0000-000000000000/close",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"book not found"},
		},
		{
			name:           "Close deleted book returns 404",
			targetURL:      "/v1/books/" + bookDeletedID + "/close",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"book not found"},
		},
		{
			name:           "Database error on Find returns 404",
			targetURL:      "/v1/books/" + book2026ID + "/close",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures(), failOnFind: true},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"book not found"},
		},
		{
			name:           "Database error on Update returns 500",
			targetURL:      "/v1/books/" + book2026ID + "/close",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures(), failOnUpdate: true},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to close book"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			h := &Book{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			g.POST("/books/:id/close", h.close)

			req := httptest.NewRequest(http.MethodPost, tt.targetURL, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			for _, exp := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), exp)
			}
			if tt.verifyClosed != nil {
				tt.verifyClosed(t, tt.mockRepo)
			}
		})
	}
}

func TestBookDestroy(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	book2026ID := "7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b"
	bookDeletedID := "1a2b3c4d-5e6f-4789-a0b1-c2d3e4f5a6b7"

	tests := []struct {
		name           string
		targetURL      string
		mockRepo       *mockBookRepository
		expectedStatus int
		expectInBody   []string
		verifyDeleted  func(t *testing.T, repo *mockBookRepository)
	}{
		{
			name:           "Soft-delete existing active book",
			targetURL:      "/v1/books/" + book2026ID,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{book2026ID, "Year 2026", `"created_by":{"id":`, "jack.oneil@sgc.example.com"},
			verifyDeleted: func(t *testing.T, repo *mockBookRepository) {
				require.NotNil(t, repo.lastUpdated)
				assert.NotNil(t, repo.lastUpdated.DeletedAt)
				assert.Nil(t, repo.lastUpdated.ClosedAt)
			},
		},
		{
			name:           "Destroy with invalid UUID format returns 400",
			targetURL:      "/v1/books/not-a-uuid",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect book"},
		},
		{
			name:           "Destroy non-existent book returns 404",
			targetURL:      "/v1/books/00000000-0000-0000-0000-000000000000",
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"book not found"},
		},
		{
			name:           "Destroy already deleted book returns 404",
			targetURL:      "/v1/books/" + bookDeletedID,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"book not found"},
		},
		{
			name:           "Database error on Find returns 404",
			targetURL:      "/v1/books/" + book2026ID,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures(), failOnFind: true},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"book not found"},
		},
		{
			name:           "Database error on Update returns 500",
			targetURL:      "/v1/books/" + book2026ID,
			mockRepo:       &mockBookRepository{books: createBookTestFixtures(), failOnUpdate: true},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to delete book"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			h := &Book{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			g.DELETE("/books/:id", h.destroy)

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
