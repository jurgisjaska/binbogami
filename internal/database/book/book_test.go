package book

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

var bookUserColumns = []string{
	"id",
	"name",
	"description",
	"created_by",
	"created_at",
	"updated_at",
	"deleted_at",
	"closed_at",
	"created_by_user.id",
	"created_by_user.email",
	"created_by_user.name",
	"created_by_user.surname",
	"created_by_user.position",
	"created_by_user.role",
	"created_by_user.created_at",
	"created_by_user.updated_at",
}

func TestBookStruct(t *testing.T) {
	id := uuid.New()
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Now().UTC().Truncate(time.Second)
	desc := "The primary financial ledger for Stargate Command operations"
	position := "Colonel"
	creator := &user.User{
		Id:        jackID,
		Email:     "jack.oneil@sgc.example.com",
		Name:      "Jack",
		Surname:   "O'Neill",
		Position:  &position,
		Salt:      "secret-salt",
		Password:  "secret-password",
		Role:      user.RoleOwner,
		CreatedAt: now,
	}

	tests := []struct {
		name string
		book *Book
	}{
		{
			name: "Active Book with description and creator",
			book: &Book{
				Id:          id,
				Name:        "Year 2026",
				Description: &desc,
				CreatedByID: &jackID,
				CreatedBy:   creator,
				CreatedAt:   now,
				UpdatedAt:   nil,
				DeletedAt:   nil,
				ClosedAt:    nil,
			},
		},
		{
			name: "Closed Book with closed timestamp",
			book: &Book{
				Id:          id,
				Name:        "Year 2025",
				Description: &desc,
				CreatedByID: &jackID,
				CreatedBy:   creator,
				CreatedAt:   now,
				UpdatedAt:   nil,
				DeletedAt:   nil,
				ClosedAt:    &now,
			},
		},
		{
			name: "Soft-deleted Book without optional description",
			book: &Book{
				Id:          id,
				Name:        "Year 2025 deleted",
				Description: nil,
				CreatedByID: &jackID,
				CreatedBy:   creator,
				CreatedAt:   now,
				UpdatedAt:   nil,
				DeletedAt:   &now,
				ClosedAt:    nil,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.NotEqual(t, uuid.Nil, tt.book.Id)
			assert.NotEmpty(t, tt.book.Name)
			assert.Equal(t, &jackID, tt.book.CreatedByID)
			assert.Equal(t, creator, tt.book.CreatedBy)
			if tt.book.Description != nil {
				assert.Equal(t, desc, *tt.book.Description)
			}
			if tt.book.ClosedAt != nil {
				assert.Equal(t, now, *tt.book.ClosedAt)
			}
			if tt.book.DeletedAt != nil {
				assert.Equal(t, now, *tt.book.DeletedAt)
			}

			raw, err := json.Marshal(tt.book)
			require.NoError(t, err)

			var payload map[string]any
			require.NoError(t, json.Unmarshal(raw, &payload))

			createdByObj, ok := payload["created_by"].(map[string]any)
			require.True(t, ok, "created_by should serialize as a user object")
			assert.Equal(t, jackID.String(), createdByObj["id"])
			assert.Equal(t, "jack.oneil@sgc.example.com", createdByObj["email"])
			assert.Equal(t, "Jack", createdByObj["name"])
			assert.Equal(t, "O'Neill", createdByObj["surname"])
			assert.Equal(t, "Colonel", createdByObj["position"])
			assert.NotContains(t, createdByObj, "salt")
			assert.NotContains(t, createdByObj, "password")
			assert.NotContains(t, createdByObj, "confirmed_at")
			assert.NotContains(t, createdByObj, "deleted_at")
		})
	}
}

func TestStatusQuery(t *testing.T) {
	repo := &Repository{}

	tests := []struct {
		name     string
		status   string
		expected string
	}{
		{
			name:     "Status active returns closed_at IS NULL condition",
			status:   statusActive,
			expected: " AND b.closed_at IS NULL ",
		},
		{
			name:     "Status closed returns closed_at IS NOT NULL condition",
			status:   statusClosed,
			expected: " AND b.closed_at IS NOT NULL ",
		},
		{
			name:     "Status any returns empty condition",
			status:   statusAny,
			expected: "",
		},
		{
			name:     "Unknown status defaults to active condition",
			status:   "unknown_status",
			expected: " AND b.closed_at IS NULL ",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := repo.statusQuery(tt.status)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestSelectColumns(t *testing.T) {
	columns := SelectColumns("b", "book")
	assert.Equal(t, []string{
		"b.id AS `book.id`",
		"b.name AS `book.name`",
		"b.description AS `book.description`",
		"b.created_at AS `book.created_at`",
		"b.updated_at AS `book.updated_at`",
		"b.closed_at AS `book.closed_at`",
	}, columns)
}

func TestSortable(t *testing.T) {
	expectedFields := []string{"name", "description", "created_at", "closed_at"}
	for _, field := range expectedFields {
		t.Run("Field_"+field+"_is_sortable", func(t *testing.T) {
			assert.True(t, sortable[field])
		})
	}

	unexpectedFields := []string{"id", "created_by", "deleted_at", "updated_at", "invalid"}
	for _, field := range unexpectedFields {
		t.Run("Field_"+field+"_is_not_sortable", func(t *testing.T) {
			assert.False(t, sortable[field])
		})
	}
}

func TestRepositoryFind(t *testing.T) {
	bookID := uuid.MustParse("7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b")
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)

	conn := &stubConn{
		queryResps: []stubQueryResponse{
			{
				columns: bookUserColumns,
				rows: [][]driver.Value{
					{
						bookID.String(), "Year 2026", "The book for year of 2026",
						jackID.String(), now, nil, nil, nil,
						jackID.String(), "jack.oneil@sgc.example.com", "Jack", "O'Neill", "Colonel", int64(user.RoleOwner),
						now, nil,
					},
				},
			},
		},
	}
	db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
	t.Cleanup(func() { _ = db.Close() })

	repo := CreateBook(db)
	entity, err := repo.Find(bookID)

	require.NoError(t, err)
	require.NotNil(t, entity)
	assert.Equal(t, bookID, entity.Id)
	assert.Equal(t, "Year 2026", entity.Name)
	require.NotNil(t, entity.CreatedByID)
	assert.Equal(t, jackID, *entity.CreatedByID)
	require.NotNil(t, entity.CreatedBy)
	assert.Equal(t, jackID, entity.CreatedBy.Id)
	assert.Equal(t, "jack.oneil@sgc.example.com", entity.CreatedBy.Email)
	assert.Equal(t, "Jack", entity.CreatedBy.Name)
	assert.Equal(t, "O'Neill", entity.CreatedBy.Surname)
	require.NotNil(t, entity.CreatedBy.Position)
	assert.Equal(t, "Colonel", *entity.CreatedBy.Position)
	assert.Equal(t, user.RoleOwner, entity.CreatedBy.Role)
	require.Len(t, conn.queries, 1)
	assert.Contains(t, conn.queries[0], "JOIN users AS u ON u.id = b.created_by")
}

func TestRepositoryFindByName(t *testing.T) {
	bookID := uuid.MustParse("9c8d7e6f-5a4b-4c2d-9e0f-9a8b7c6d5e4f")
	tealcID := uuid.MustParse("aff84550-b21f-11ee-8ac0-5ab75f0c1cab")
	now := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)

	conn := &stubConn{
		queryResps: []stubQueryResponse{
			{
				columns: bookUserColumns,
				rows: [][]driver.Value{
					{
						bookID.String(), "Year 2026 - Off-World Trade & Barter", nil,
						tealcID.String(), now, nil, nil, nil,
						tealcID.String(), "tealc.of.chulak@sgc.example.com", "Teal'c", "Chulak", nil, int64(user.RoleDefault),
						now, nil,
					},
				},
			},
		},
	}
	db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
	t.Cleanup(func() { _ = db.Close() })

	repo := CreateBook(db)
	entity, err := repo.FindByName("Year 2026 - Off-World Trade & Barter")

	require.NoError(t, err)
	require.NotNil(t, entity)
	require.NotNil(t, entity.CreatedBy)
	assert.Equal(t, tealcID, entity.CreatedBy.Id)
	assert.Equal(t, "Teal'c", entity.CreatedBy.Name)
	assert.Nil(t, entity.CreatedBy.Position)
	require.Len(t, conn.queries, 1)
	assert.Contains(t, conn.queries[0], "JOIN users AS u ON u.id = b.created_by")
	assert.Contains(t, conn.queries[0], "WHERE b.name = ?")
}

func TestRepositoryFindMany(t *testing.T) {
	book1ID := uuid.MustParse("7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b")
	book2ID := uuid.MustParse("9c8d7e6f-5a4b-4c2d-9e0f-9a8b7c6d5e4f")
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	tealcID := uuid.MustParse("aff84550-b21f-11ee-8ac0-5ab75f0c1cab")
	now := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)

	conn := &stubConn{
		queryResps: []stubQueryResponse{
			{
				columns: bookUserColumns,
				rows: [][]driver.Value{
					{
						book1ID.String(), "Year 2026", "The book for year of 2026",
						jackID.String(), now, nil, nil, nil,
						jackID.String(), "jack.oneil@sgc.example.com", "Jack", "O'Neill", "Colonel", int64(user.RoleOwner),
						now, nil,
					},
					{
						book2ID.String(), "Year 2026 - Off-World Trade & Barter", "Off-world ledger",
						tealcID.String(), now, nil, nil, nil,
						tealcID.String(), "tealc.of.chulak@sgc.example.com", "Teal'c", "Chulak", "First Prime", int64(user.RoleDefault),
						now, nil,
					},
				},
			},
			{
				columns: []string{"COUNT(b.id)"},
				rows:    [][]driver.Value{{int64(2)}},
			},
		},
	}
	db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
	t.Cleanup(func() { _ = db.Close() })

	repo := CreateBook(db)
	entities, count, err := repo.FindMany(&api.Request{
		Page:   1,
		Limit:  25,
		Search: "2026",
		Sort:   "name",
		Order:  "asc",
	}, statusActive)

	require.NoError(t, err)
	assert.Equal(t, 2, count)
	require.NotNil(t, entities)
	require.Len(t, *entities, 2)

	first := (*entities)[0]
	second := (*entities)[1]
	require.NotNil(t, first.CreatedBy)
	require.NotNil(t, second.CreatedBy)
	assert.Equal(t, jackID, first.CreatedBy.Id)
	assert.Equal(t, "Jack", first.CreatedBy.Name)
	assert.Equal(t, tealcID, second.CreatedBy.Id)
	assert.Equal(t, "Teal'c", second.CreatedBy.Name)

	require.Len(t, conn.queries, 2)
	assert.Contains(t, conn.queries[0], "JOIN users AS u ON u.id = b.created_by")
	assert.Contains(t, conn.queries[0], "b.deleted_at IS NULL")
	assert.Contains(t, conn.queries[0], "b.closed_at IS NULL")
	assert.Contains(t, conn.queries[0], "b.name LIKE ?")
	assert.Contains(t, conn.queries[0], "ORDER BY b.name asc")
	assert.Contains(t, conn.queries[1], "SELECT COUNT(b.id) FROM books AS b")
	assert.NotContains(t, conn.queries[1], "ORDER BY")
}

func TestRepositoryCreate(t *testing.T) {
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)
	desc := "Financial ledger for Pegasus expedition supplies"

	tests := []struct {
		name       string
		model      *models.Book
		execErr    error
		findErr    error
		expectErr  bool
		expectDesc any
	}{
		{
			name: "Persists book with all fields and hydrates creator",
			model: &models.Book{
				Name:        "Year 2027 - Atlantis",
				Description: &desc,
				CreatedBy:   &jackID,
			},
			expectDesc: desc,
		},
		{
			name: "Persists book with optional description nil and hydrates creator",
			model: &models.Book{
				Name:      "Year 2027",
				CreatedBy: &jackID,
			},
			expectDesc: nil,
		},
		{
			name: "Returns database error on insert failure",
			model: &models.Book{
				Name:      "Year 2026",
				CreatedBy: &jackID,
			},
			execErr:   errors.New("duplicate entry"),
			expectErr: true,
		},
		{
			name: "Returns database error when reload after insert fails",
			model: &models.Book{
				Name:      "Year 2027",
				CreatedBy: &jackID,
			},
			findErr:   errors.New("failed to reload book"),
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hydratedID := uuid.MustParse("7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b")
			conn := &stubConn{
				execErr: tt.execErr,
				queryResps: []stubQueryResponse{
					{
						columns: bookUserColumns,
						rows: [][]driver.Value{
							{
								hydratedID.String(), tt.model.Name, tt.expectDesc,
								jackID.String(), now, nil, nil, nil,
								jackID.String(), "jack.oneil@sgc.example.com", "Jack", "O'Neill", "Colonel", int64(user.RoleOwner),
								now, nil,
							},
						},
						err: tt.findErr,
					},
				},
			}
			db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
			t.Cleanup(func() { _ = db.Close() })

			repo := CreateBook(db)
			entity, err := repo.Create(tt.model)

			if tt.expectErr {
				require.Error(t, err)
				assert.Nil(t, entity)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, entity)
			assert.NotEqual(t, uuid.Nil, entity.Id)
			assert.Equal(t, tt.model.Name, entity.Name)
			require.NotNil(t, entity.CreatedByID)
			assert.Equal(t, jackID, *entity.CreatedByID)
			require.NotNil(t, entity.CreatedBy)
			assert.Equal(t, jackID, entity.CreatedBy.Id)
			assert.Equal(t, "jack.oneil@sgc.example.com", entity.CreatedBy.Email)
			assert.Contains(t, conn.lastQuery, "INSERT INTO books (id, name, description, created_by, created_at)")
			require.Len(t, conn.lastArgs, 5)
			assert.Equal(t, tt.model.Name, conn.lastArgs[1].Value)
			assert.Equal(t, tt.expectDesc, conn.lastArgs[2].Value)
			assert.Equal(t, jackID.String(), conn.lastArgs[3].Value)
			require.Len(t, conn.queries, 1)
			assert.Contains(t, conn.queries[0], "JOIN users AS u ON u.id = b.created_by")
		})
	}
}

func TestRepositoryUpdate(t *testing.T) {
	bookID := uuid.MustParse("7b3a1f90-2c4d-4e5f-8a1b-9c0d1e2f3a4b")
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)
	desc := "Updated SGC annual operating ledger"

	tests := []struct {
		name      string
		book      *Book
		execErr   error
		expectErr bool
	}{
		{
			name: "Updates book fields with hydrated creator",
			book: &Book{
				Id:          bookID,
				Name:        "Year 2026 - SGC",
				Description: &desc,
				CreatedByID: &jackID,
				CreatedBy: &user.User{
					Id:      jackID,
					Email:   "jack.oneil@sgc.example.com",
					Name:    "Jack",
					Surname: "O'Neill",
				},
				UpdatedAt: &now,
			},
		},
		{
			name: "Closes book via closed_at",
			book: &Book{
				Id:        bookID,
				Name:      "Year 2026",
				UpdatedAt: &now,
				ClosedAt:  &now,
			},
		},
		{
			name: "Soft-deletes book via deleted_at",
			book: &Book{
				Id:        bookID,
				Name:      "Year 2026",
				DeletedAt: &now,
			},
		},
		{
			name: "Returns database error on update failure",
			book: &Book{
				Id:   bookID,
				Name: "Year 2026",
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

			repo := CreateBook(db)
			err := repo.Update(tt.book)

			if tt.expectErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Contains(t, conn.lastQuery, "UPDATE books")
			assert.Contains(t, conn.lastQuery, "WHERE id = ? AND deleted_at IS NULL")
			require.Len(t, conn.lastArgs, 6)
			assert.Equal(t, tt.book.Name, conn.lastArgs[0].Value)
			assert.Equal(t, bookID.String(), conn.lastArgs[5].Value)
		})
	}
}
