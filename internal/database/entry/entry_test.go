package entry

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/jurgisjaska/binbogami/internal/api"
	"github.com/jurgisjaska/binbogami/internal/api/models"
	"github.com/jurgisjaska/binbogami/internal/database/book"
	"github.com/jurgisjaska/binbogami/internal/database/category"
	"github.com/jurgisjaska/binbogami/internal/database/location"
	"github.com/jurgisjaska/binbogami/internal/database/user"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubConnector struct {
	conn *stubConn
}

func (c *stubConnector) Connect(context.Context) (driver.Conn, error) { return c.conn, nil }
func (c *stubConnector) Driver() driver.Driver                        { return nil }

type stubQueryResponse struct {
	columns []string
	rows    [][]driver.Value
	err     error
}

type stubConn struct {
	lastQuery  string
	lastArgs   []driver.NamedValue
	queries    []string
	queryArgs  [][]driver.NamedValue
	execErr    error
	queryResps []stubQueryResponse
	queryIdx   int
}

func (c *stubConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("not implemented") }
func (c *stubConn) Close() error                        { return nil }
func (c *stubConn) Begin() (driver.Tx, error)           { return nil, errors.New("not implemented") }
func (c *stubConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	c.lastQuery = query
	c.lastArgs = args
	if c.execErr != nil {
		return nil, c.execErr
	}
	return driver.RowsAffected(1), nil
}

func (c *stubConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.queries = append(c.queries, query)
	c.queryArgs = append(c.queryArgs, args)
	if c.queryIdx >= len(c.queryResps) {
		return nil, errors.New("unexpected query")
	}
	resp := c.queryResps[c.queryIdx]
	c.queryIdx++
	if resp.err != nil {
		return nil, resp.err
	}
	return &stubRows{columns: resp.columns, rows: resp.rows}, nil
}

type stubRows struct {
	columns []string
	rows    [][]driver.Value
	idx     int
}

func (r *stubRows) Columns() []string { return r.columns }
func (r *stubRows) Close() error      { return nil }
func (r *stubRows) Next(dest []driver.Value) error {
	if r.idx >= len(r.rows) {
		return io.EOF
	}
	copy(dest, r.rows[r.idx])
	r.idx++
	return nil
}

var entryColumns = []string{
	"id",
	"amount",
	"description",
	"book_id",
	"category_id",
	"location_id",
	"created_by",
	"created_at",
	"updated_at",
	"deleted_at",
	"book.id",
	"book.name",
	"book.description",
	"book.created_at",
	"book.updated_at",
	"book.closed_at",
	"category.id",
	"category.name",
	"category.description",
	"category.color",
	"category.icon",
	"category.created_at",
	"category.updated_at",
	"location.id",
	"location.name",
	"location.description",
	"location.address",
	"location.created_at",
	"location.updated_at",
	"created_by_user.id",
	"created_by_user.email",
	"created_by_user.name",
	"created_by_user.surname",
	"created_by_user.position",
	"created_by_user.role",
	"created_by_user.created_at",
	"created_by_user.updated_at",
}

func TestEntryStruct(t *testing.T) {
	id := uuid.New()
	bookID := uuid.MustParse("7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b")
	catID := uuid.MustParse("f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697")
	locID := uuid.MustParse("e0000000-0000-4000-8000-000000000002")
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Now().UTC().Truncate(time.Second)
	desc := "P90 5.7x28mm ammunition crates for SG-1 expedition"
	bookDesc := "The book for year of 2026"
	catDesc := "Tools and resources for archaeological analysis"
	catColor := "#2196F3"
	catIcon := "microscope"
	locDesc := "Stargate Operation Room"
	locAddr := "Sub-Level 28, Cheyenne Mountain Complex, CO, USA"
	position := "Major"

	bk := &book.Book{
		Id:          bookID,
		Name:        "Year 2026",
		Description: &bookDesc,
		CreatedAt:   now,
	}
	cat := &category.Category{
		Id:          catID,
		Name:        "Artifact Research",
		Description: &catDesc,
		Color:       &catColor,
		Icon:        &catIcon,
		CreatedAt:   now,
	}
	loc := &location.Location{
		Id:          locID,
		Name:        "Gate Room (Sub-Level 28)",
		Description: &locDesc,
		Address:     &locAddr,
		CreatedAt:   now,
	}
	creator := &user.User{
		Id:        carterID,
		Email:     "samantha.carter@sgc.example.com",
		Name:      "Samantha",
		Surname:   "Carter",
		Position:  &position,
		Salt:      "secret-salt",
		Password:  "secret-password",
		Role:      user.RoleAdmin,
		CreatedAt: now,
	}

	tests := []struct {
		name  string
		entry *Entry
	}{
		{
			name: "Entry with description and hydrated book, category, location, and creator",
			entry: &Entry{
				Id:          id,
				Amount:      9600.42,
				Description: &desc,
				BookId:      bookID,
				Book:        bk,
				CategoryId:  catID,
				Category:    cat,
				LocationId:  locID,
				Location:    loc,
				CreatedByID: &carterID,
				CreatedBy:   creator,
				CreatedAt:   now,
				UpdatedAt:   nil,
				DeletedAt:   nil,
			},
		},
		{
			name: "Entry without optional description",
			entry: &Entry{
				Id:          id,
				Amount:      -3128.02,
				Description: nil,
				BookId:      bookID,
				Book:        bk,
				CategoryId:  catID,
				Category:    cat,
				LocationId:  locID,
				Location:    loc,
				CreatedByID: &carterID,
				CreatedBy:   creator,
				CreatedAt:   now,
				UpdatedAt:   nil,
				DeletedAt:   nil,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.NotNil(t, tt.entry.Id)
			assert.Equal(t, bookID, tt.entry.BookId)
			assert.Equal(t, bk, tt.entry.Book)
			assert.Equal(t, catID, tt.entry.CategoryId)
			assert.Equal(t, cat, tt.entry.Category)
			assert.Equal(t, locID, tt.entry.LocationId)
			assert.Equal(t, loc, tt.entry.Location)
			assert.Equal(t, &carterID, tt.entry.CreatedByID)
			assert.Equal(t, creator, tt.entry.CreatedBy)
			if tt.entry.Description != nil {
				assert.Equal(t, desc, *tt.entry.Description)
			}

			raw, err := json.Marshal(tt.entry)
			require.NoError(t, err)

			var payload map[string]any
			require.NoError(t, json.Unmarshal(raw, &payload))

			assert.NotContains(t, payload, "book_id")
			assert.NotContains(t, payload, "category_id")
			assert.NotContains(t, payload, "location_id")

			bookObj, ok := payload["book"].(map[string]any)
			require.True(t, ok, "book should serialize as a book object")
			assert.Equal(t, bookID.String(), bookObj["id"])
			assert.Equal(t, "Year 2026", bookObj["name"])
			assert.Equal(t, bookDesc, bookObj["description"])
			assert.NotContains(t, bookObj, "created_by")
			assert.NotContains(t, bookObj, "deleted_at")

			catObj, ok := payload["category"].(map[string]any)
			require.True(t, ok, "category should serialize as a category object")
			assert.Equal(t, catID.String(), catObj["id"])
			assert.Equal(t, "Artifact Research", catObj["name"])
			assert.Equal(t, "#2196F3", catObj["color"])
			assert.Equal(t, "microscope", catObj["icon"])
			assert.NotContains(t, catObj, "created_by")
			assert.NotContains(t, catObj, "deleted_at")

			locObj, ok := payload["location"].(map[string]any)
			require.True(t, ok, "location should serialize as a location object")
			assert.Equal(t, locID.String(), locObj["id"])
			assert.Equal(t, "Gate Room (Sub-Level 28)", locObj["name"])
			assert.Equal(t, locAddr, locObj["address"])
			assert.NotContains(t, locObj, "created_by")
			assert.NotContains(t, locObj, "deleted_at")

			createdByObj, ok := payload["created_by"].(map[string]any)
			require.True(t, ok, "created_by should serialize as a user object")
			assert.Equal(t, carterID.String(), createdByObj["id"])
			assert.Equal(t, "samantha.carter@sgc.example.com", createdByObj["email"])
			assert.Equal(t, "Samantha", createdByObj["name"])
			assert.Equal(t, "Carter", createdByObj["surname"])
			assert.Equal(t, "Major", createdByObj["position"])
			assert.NotContains(t, createdByObj, "salt")
			assert.NotContains(t, createdByObj, "password")
			assert.NotContains(t, createdByObj, "confirmed_at")
			assert.NotContains(t, createdByObj, "deleted_at")
		})
	}
}

func TestSortable(t *testing.T) {
	expectedFields := []string{"amount", "description", "created_at"}
	for _, field := range expectedFields {
		t.Run("Field_"+field+"_is_sortable", func(t *testing.T) {
			assert.True(t, sortable[field])
		})
	}

	unexpectedFields := []string{"id", "book_id", "category_id", "location_id", "created_by", "deleted_at", "updated_at", "invalid"}
	for _, field := range unexpectedFields {
		t.Run("Field_"+field+"_is_not_sortable", func(t *testing.T) {
			assert.False(t, sortable[field])
		})
	}
}

func TestRepositoryFind(t *testing.T) {
	entryID := uuid.MustParse("10000000-0000-4000-8000-000000000001")
	bookID := uuid.MustParse("7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b")
	catID := uuid.MustParse("f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697")
	locID := uuid.MustParse("e0000000-0000-4000-8000-000000000002")
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)

	conn := &stubConn{
		queryResps: []stubQueryResponse{
			{
				columns: entryColumns,
				rows: [][]driver.Value{
					{
						entryID.String(), 9600.42, "P90 5.7x28mm ammunition crates (5000 rounds)",
						bookID.String(), catID.String(), locID.String(), carterID.String(), now, nil, nil,
						bookID.String(), "Year 2026", "The book for year of 2026", now, nil, nil,
						catID.String(), "Artifact Research", "Tools and resources for archaeological analysis", "#2196F3", "microscope", now, nil,
						locID.String(), "Gate Room (Sub-Level 28)", "Stargate Operation Room", "Sub-Level 28, Cheyenne Mountain Complex, CO, USA", now, nil,
						carterID.String(), "samantha.carter@sgc.example.com", "Samantha", "Carter", "Major", int64(user.RoleAdmin),
						now, nil,
					},
				},
			},
		},
	}
	db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
	t.Cleanup(func() { _ = db.Close() })

	repo := CreateEntry(db)
	entity, err := repo.Find(entryID)

	require.NoError(t, err)
	require.NotNil(t, entity)
	assert.Equal(t, entryID, entity.Id)
	assert.Equal(t, 9600.42, entity.Amount)
	assert.Equal(t, bookID, entity.BookId)
	require.NotNil(t, entity.Book)
	assert.Equal(t, bookID, entity.Book.Id)
	assert.Equal(t, "Year 2026", entity.Book.Name)
	assert.Nil(t, entity.Book.CreatedBy)
	assert.Equal(t, catID, entity.CategoryId)
	require.NotNil(t, entity.Category)
	assert.Equal(t, catID, entity.Category.Id)
	assert.Equal(t, "Artifact Research", entity.Category.Name)
	require.NotNil(t, entity.Category.Color)
	assert.Equal(t, "#2196F3", *entity.Category.Color)
	assert.Nil(t, entity.Category.CreatedBy)
	assert.Equal(t, locID, entity.LocationId)
	require.NotNil(t, entity.Location)
	assert.Equal(t, locID, entity.Location.Id)
	assert.Equal(t, "Gate Room (Sub-Level 28)", entity.Location.Name)
	require.NotNil(t, entity.Location.Address)
	assert.Equal(t, "Sub-Level 28, Cheyenne Mountain Complex, CO, USA", *entity.Location.Address)
	assert.Nil(t, entity.Location.CreatedBy)
	require.NotNil(t, entity.CreatedByID)
	assert.Equal(t, carterID, *entity.CreatedByID)
	require.NotNil(t, entity.CreatedBy)
	assert.Equal(t, carterID, entity.CreatedBy.Id)
	assert.Equal(t, "samantha.carter@sgc.example.com", entity.CreatedBy.Email)
	assert.Equal(t, "Samantha", entity.CreatedBy.Name)
	assert.Equal(t, "Carter", entity.CreatedBy.Surname)
	require.NotNil(t, entity.CreatedBy.Position)
	assert.Equal(t, "Major", *entity.CreatedBy.Position)
	assert.Equal(t, user.RoleAdmin, entity.CreatedBy.Role)
	require.Len(t, conn.queries, 1)
	assert.Contains(t, conn.queries[0], "JOIN books AS b ON b.id = e.book_id")
	assert.Contains(t, conn.queries[0], "JOIN categories AS c ON c.id = e.category_id")
	assert.Contains(t, conn.queries[0], "JOIN locations AS l ON l.id = e.location_id")
	assert.Contains(t, conn.queries[0], "JOIN users AS u ON u.id = e.created_by")
	assert.Contains(t, conn.queries[0], "WHERE e.id = ? AND e.deleted_at IS NULL")
}

func TestRepositoryFindMany(t *testing.T) {
	entry1ID := uuid.MustParse("10000000-0000-4000-8000-000000000001")
	entry2ID := uuid.MustParse("10000000-0000-4000-8000-000000000002")
	bookID := uuid.MustParse("7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b")
	cat1ID := uuid.MustParse("f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697")
	cat2ID := uuid.MustParse("01234567-89ab-4cde-a012-34567890abcd")
	loc1ID := uuid.MustParse("e0000000-0000-4000-8000-000000000002")
	loc2ID := uuid.MustParse("e0000000-0000-4000-8000-000000000004")
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	tealcID := uuid.MustParse("aff84550-b21f-11ee-8ac0-5ab75f0c1cab")
	now := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)

	conn := &stubConn{
		queryResps: []stubQueryResponse{
			{
				columns: entryColumns,
				rows: [][]driver.Value{
					{
						entry1ID.String(), 9600.42, "P90 5.7x28mm ammunition crates (5000 rounds)",
						bookID.String(), cat1ID.String(), loc1ID.String(), carterID.String(), now, nil, nil,
						bookID.String(), "Year 2026", "The book for year of 2026", now, nil, nil,
						cat1ID.String(), "Artifact Research", "Tools and resources for archaeological analysis", "#2196F3", "microscope", now, nil,
						loc1ID.String(), "Gate Room (Sub-Level 28)", "Stargate Operation Room", "Sub-Level 28, Cheyenne Mountain Complex, CO, USA", now, nil,
						carterID.String(), "samantha.carter@sgc.example.com", "Samantha", "Carter", "Major", int64(user.RoleAdmin),
						now, nil,
					},
					{
						entry2ID.String(), 399.54, "C4 plastic explosives block for off-world gate destruction",
						bookID.String(), cat2ID.String(), loc2ID.String(), tealcID.String(), now, nil, nil,
						bookID.String(), "Year 2026", "The book for year of 2026", now, nil, nil,
						cat2ID.String(), "Mess Hall Provisions", "Candles and Jaffa cakes", "#FF9800", "utensils", now, nil,
						loc2ID.String(), "Beta Site", "Secondary backup off-world facility", "P4X-639 Sector 4", now, nil,
						tealcID.String(), "tealc.of.chulak@sgc.example.com", "Teal'c", "Chulak", nil, int64(user.RoleDefault),
						now, nil,
					},
				},
			},
			{
				columns: []string{"COUNT(e.id)"},
				rows:    [][]driver.Value{{int64(2)}},
			},
		},
	}
	db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
	t.Cleanup(func() { _ = db.Close() })

	repo := CreateEntry(db)
	entities, count, err := repo.FindMany(&api.Request{
		Page:   1,
		Limit:  25,
		Search: "gate",
		Sort:   "amount",
		Order:  "desc",
	}, nil)

	require.NoError(t, err)
	assert.Equal(t, 2, count)
	require.NotNil(t, entities)
	require.Len(t, *entities, 2)

	first := (*entities)[0]
	second := (*entities)[1]
	require.NotNil(t, first.Book)
	require.NotNil(t, first.Category)
	require.NotNil(t, first.Location)
	require.NotNil(t, first.CreatedBy)
	assert.Equal(t, "Year 2026", first.Book.Name)
	assert.Equal(t, "Artifact Research", first.Category.Name)
	assert.Equal(t, "Gate Room (Sub-Level 28)", first.Location.Name)
	assert.Equal(t, carterID, first.CreatedBy.Id)
	assert.Equal(t, "Samantha", first.CreatedBy.Name)

	require.NotNil(t, second.Book)
	require.NotNil(t, second.Category)
	require.NotNil(t, second.Location)
	require.NotNil(t, second.CreatedBy)
	assert.Equal(t, "Year 2026", second.Book.Name)
	assert.Equal(t, "Mess Hall Provisions", second.Category.Name)
	assert.Equal(t, "Beta Site", second.Location.Name)
	assert.Equal(t, tealcID, second.CreatedBy.Id)
	assert.Equal(t, "Teal'c", second.CreatedBy.Name)
	assert.Nil(t, second.CreatedBy.Position)

	require.Len(t, conn.queries, 2)
	assert.Contains(t, conn.queries[0], "JOIN books AS b ON b.id = e.book_id")
	assert.Contains(t, conn.queries[0], "JOIN categories AS c ON c.id = e.category_id")
	assert.Contains(t, conn.queries[0], "JOIN locations AS l ON l.id = e.location_id")
	assert.Contains(t, conn.queries[0], "JOIN users AS u ON u.id = e.created_by")
	assert.Contains(t, conn.queries[0], "e.deleted_at IS NULL")
	assert.Contains(t, conn.queries[0], "e.description LIKE ?")
	assert.Contains(t, conn.queries[0], "ORDER BY e.amount desc")
	assert.Contains(t, conn.queries[1], "SELECT COUNT(e.id) FROM entries AS e")
	assert.NotContains(t, conn.queries[1], "ORDER BY")
}

func TestRepositoryFindManyByRelation(t *testing.T) {
	entryID := uuid.MustParse("10000000-0000-4000-8000-000000000001")
	bookID := uuid.MustParse("7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b")
	catID := uuid.MustParse("f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697")
	locID := uuid.MustParse("e0000000-0000-4000-8000-000000000002")
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		name           string
		invoke         func(repo *Repository, req *api.Request) (*Entries, int, error)
		expectedFilter string
	}{
		{
			name: "FindManyByBook filters on e.book_id",
			invoke: func(repo *Repository, req *api.Request) (*Entries, int, error) {
				return repo.FindManyByBook(bookID, req)
			},
			expectedFilter: "e.book_id = '" + bookID.String() + "'",
		},
		{
			name: "FindManyByCategory filters on e.category_id",
			invoke: func(repo *Repository, req *api.Request) (*Entries, int, error) {
				return repo.FindManyByCategory(catID, req)
			},
			expectedFilter: "e.category_id = '" + catID.String() + "'",
		},
		{
			name: "FindManyByLocation filters on e.location_id",
			invoke: func(repo *Repository, req *api.Request) (*Entries, int, error) {
				return repo.FindManyByLocation(locID, req)
			},
			expectedFilter: "e.location_id = '" + locID.String() + "'",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := &stubConn{
				queryResps: []stubQueryResponse{
					{
						columns: entryColumns,
						rows: [][]driver.Value{
							{
								entryID.String(), 9600.42, "P90 5.7x28mm ammunition crates (5000 rounds)",
								bookID.String(), catID.String(), locID.String(), carterID.String(), now, nil, nil,
								bookID.String(), "Year 2026", "The book for year of 2026", now, nil, nil,
								catID.String(), "Artifact Research", "Tools and resources for archaeological analysis", "#2196F3", "microscope", now, nil,
								locID.String(), "Gate Room (Sub-Level 28)", "Stargate Operation Room", "Sub-Level 28, Cheyenne Mountain Complex, CO, USA", now, nil,
								carterID.String(), "samantha.carter@sgc.example.com", "Samantha", "Carter", "Major", int64(user.RoleAdmin),
								now, nil,
							},
						},
					},
					{
						columns: []string{"COUNT(e.id)"},
						rows:    [][]driver.Value{{int64(1)}},
					},
				},
			}
			db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
			t.Cleanup(func() { _ = db.Close() })

			repo := CreateEntry(db)
			entities, count, err := tt.invoke(repo, &api.Request{Page: 1, Limit: 25})

			require.NoError(t, err)
			assert.Equal(t, 1, count)
			require.NotNil(t, entities)
			require.Len(t, *entities, 1)
			require.NotNil(t, (*entities)[0].Book)
			require.NotNil(t, (*entities)[0].Category)
			require.NotNil(t, (*entities)[0].Location)
			require.Len(t, conn.queries, 2)
			assert.Contains(t, conn.queries[0], tt.expectedFilter)
			assert.Contains(t, conn.queries[1], tt.expectedFilter)
		})
	}
}

func TestRepositoryCreate(t *testing.T) {
	bookID := uuid.MustParse("7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b")
	catID := uuid.MustParse("f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697")
	locID := uuid.MustParse("e0000000-0000-4000-8000-000000000002")
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)
	desc := "Naquadah generator Mark II core refit"

	tests := []struct {
		name       string
		model      *models.Entry
		execErr    error
		findErr    error
		expectErr  bool
		expectDesc any
	}{
		{
			name: "Persists entry with all fields and hydrates category, location, and creator",
			model: &models.Entry{
				BookId:      bookID,
				CategoryId:  catID,
				LocationId:  locID,
				Amount:      4143.56,
				Description: &desc,
				CreatedBy:   &carterID,
			},
			expectDesc: desc,
		},
		{
			name: "Persists entry with negative amount and nil description",
			model: &models.Entry{
				BookId:     bookID,
				CategoryId: catID,
				LocationId: locID,
				Amount:     -735.99,
				CreatedBy:  &carterID,
			},
			expectDesc: nil,
		},
		{
			name: "Returns database error on insert failure",
			model: &models.Entry{
				BookId:     bookID,
				CategoryId: catID,
				LocationId: locID,
				Amount:     150.00,
				CreatedBy:  &carterID,
			},
			execErr:   errors.New("foreign key constraint fails"),
			expectErr: true,
		},
		{
			name: "Returns database error when reload after insert fails",
			model: &models.Entry{
				BookId:     bookID,
				CategoryId: catID,
				LocationId: locID,
				Amount:     150.00,
				CreatedBy:  &carterID,
			},
			findErr:   errors.New("failed to reload entry"),
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hydratedID := uuid.MustParse("10000000-0000-4000-8000-000000000003")
			conn := &stubConn{
				execErr: tt.execErr,
				queryResps: []stubQueryResponse{
					{
						columns: entryColumns,
						rows: [][]driver.Value{
							{
								hydratedID.String(), tt.model.Amount, tt.expectDesc,
								tt.model.BookId.String(), tt.model.CategoryId.String(), tt.model.LocationId.String(),
								carterID.String(), now, nil, nil,
								tt.model.BookId.String(), "Year 2026", "The book for year of 2026", now, nil, nil,
								tt.model.CategoryId.String(), "Artifact Research", "Tools and resources for archaeological analysis", "#2196F3", "microscope", now, nil,
								tt.model.LocationId.String(), "Gate Room (Sub-Level 28)", "Stargate Operation Room", "Sub-Level 28, Cheyenne Mountain Complex, CO, USA", now, nil,
								carterID.String(), "samantha.carter@sgc.example.com", "Samantha", "Carter", "Major", int64(user.RoleAdmin),
								now, nil,
							},
						},
						err: tt.findErr,
					},
				},
			}
			db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
			t.Cleanup(func() { _ = db.Close() })

			repo := CreateEntry(db)
			entity, err := repo.Create(tt.model)

			if tt.expectErr {
				require.Error(t, err)
				assert.Nil(t, entity)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, entity)
			assert.NotEqual(t, uuid.Nil, entity.Id)
			assert.Equal(t, tt.model.Amount, entity.Amount)
			assert.Equal(t, tt.model.BookId, entity.BookId)
			require.NotNil(t, entity.Book)
			assert.Equal(t, "Year 2026", entity.Book.Name)
			assert.Equal(t, tt.model.CategoryId, entity.CategoryId)
			require.NotNil(t, entity.Category)
			assert.Equal(t, "Artifact Research", entity.Category.Name)
			assert.Equal(t, tt.model.LocationId, entity.LocationId)
			require.NotNil(t, entity.Location)
			assert.Equal(t, "Gate Room (Sub-Level 28)", entity.Location.Name)
			require.NotNil(t, entity.CreatedByID)
			assert.Equal(t, carterID, *entity.CreatedByID)
			require.NotNil(t, entity.CreatedBy)
			assert.Equal(t, carterID, entity.CreatedBy.Id)
			assert.Equal(t, "samantha.carter@sgc.example.com", entity.CreatedBy.Email)
			assert.Contains(t, conn.lastQuery, "INSERT INTO entries (id, amount, description, book_id, category_id, location_id, created_by, created_at)")
			require.Len(t, conn.lastArgs, 8)
			assert.Equal(t, tt.model.Amount, conn.lastArgs[1].Value)
			assert.Equal(t, tt.expectDesc, conn.lastArgs[2].Value)
			assert.Equal(t, tt.model.BookId.String(), conn.lastArgs[3].Value)
			assert.Equal(t, tt.model.CategoryId.String(), conn.lastArgs[4].Value)
			assert.Equal(t, tt.model.LocationId.String(), conn.lastArgs[5].Value)
			assert.Equal(t, carterID.String(), conn.lastArgs[6].Value)
			require.Len(t, conn.queries, 1)
			assert.Contains(t, conn.queries[0], "JOIN books AS b ON b.id = e.book_id")
			assert.Contains(t, conn.queries[0], "JOIN categories AS c ON c.id = e.category_id")
			assert.Contains(t, conn.queries[0], "JOIN locations AS l ON l.id = e.location_id")
			assert.Contains(t, conn.queries[0], "JOIN users AS u ON u.id = e.created_by")
		})
	}
}

func TestRepositoryUpdate(t *testing.T) {
	entryID := uuid.MustParse("10000000-0000-4000-8000-000000000001")
	bookID := uuid.MustParse("7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b")
	catID := uuid.MustParse("f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697")
	locID := uuid.MustParse("e0000000-0000-4000-8000-000000000002")
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)
	desc := "Updated P90 ammunition invoice"

	tests := []struct {
		name      string
		entry     *Entry
		execErr   error
		expectErr bool
	}{
		{
			name: "Updates entry fields with hydrated book, category, location, and creator",
			entry: &Entry{
				Id:          entryID,
				Amount:      10250.75,
				Description: &desc,
				BookId:      bookID,
				Book: &book.Book{
					Id:   bookID,
					Name: "Year 2026",
				},
				CategoryId: catID,
				Category: &category.Category{
					Id:   catID,
					Name: "Artifact Research",
				},
				LocationId: locID,
				Location: &location.Location{
					Id:   locID,
					Name: "Gate Room (Sub-Level 28)",
				},
				CreatedByID: &carterID,
				CreatedBy: &user.User{
					Id:      carterID,
					Email:   "samantha.carter@sgc.example.com",
					Name:    "Samantha",
					Surname: "Carter",
				},
				UpdatedAt: &now,
			},
		},
		{
			name: "Soft-deletes entry via deleted_at",
			entry: &Entry{
				Id:         entryID,
				Amount:     9600.42,
				BookId:     bookID,
				CategoryId: catID,
				LocationId: locID,
				DeletedAt:  &now,
			},
		},
		{
			name: "Returns database error on update failure",
			entry: &Entry{
				Id:         entryID,
				Amount:     9600.42,
				BookId:     bookID,
				CategoryId: catID,
				LocationId: locID,
			},
			execErr:   errors.New("database write error"),
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := &stubConn{execErr: tt.execErr}
			db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
			t.Cleanup(func() { _ = db.Close() })

			repo := CreateEntry(db)
			err := repo.Update(tt.entry)

			if tt.expectErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Contains(t, conn.lastQuery, "UPDATE entries")
			assert.Contains(t, conn.lastQuery, "WHERE id = ? AND deleted_at IS NULL")
			require.Len(t, conn.lastArgs, 8)
			assert.Equal(t, tt.entry.Amount, conn.lastArgs[0].Value)
			assert.Equal(t, tt.entry.BookId.String(), conn.lastArgs[2].Value)
			assert.Equal(t, tt.entry.CategoryId.String(), conn.lastArgs[3].Value)
			assert.Equal(t, tt.entry.LocationId.String(), conn.lastArgs[4].Value)
			assert.Equal(t, entryID.String(), conn.lastArgs[7].Value)
		})
	}
}
