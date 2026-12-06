package category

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

var categoryUserColumns = []string{
	"id",
	"name",
	"description",
	"color",
	"icon",
	"created_by",
	"created_at",
	"updated_at",
	"deleted_at",
	"created_by_user.id",
	"created_by_user.email",
	"created_by_user.name",
	"created_by_user.surname",
	"created_by_user.position",
	"created_by_user.role",
	"created_by_user.created_at",
	"created_by_user.updated_at",
}

func TestCategoryStruct(t *testing.T) {
	id := uuid.New()
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Now().UTC().Truncate(time.Second)
	desc := "P90 ammo, C4, and standard issue gear"
	color := "#4CAF50"
	icon := "boxes-stacked"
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
		name     string
		category *Category
	}{
		{
			name: "Category with description, color, and icon",
			category: &Category{
				Id:          id,
				Name:        "Mission Supplies",
				Description: &desc,
				Color:       &color,
				Icon:        &icon,
				CreatedByID: &jackID,
				CreatedBy:   creator,
				CreatedAt:   now,
				UpdatedAt:   nil,
				DeletedAt:   nil,
			},
		},
		{
			name: "Category without optional description, color, and icon",
			category: &Category{
				Id:          id,
				Name:        "Off-World Recon",
				Description: nil,
				Color:       nil,
				Icon:        nil,
				CreatedByID: &jackID,
				CreatedBy:   creator,
				CreatedAt:   now,
				UpdatedAt:   nil,
				DeletedAt:   nil,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.NotNil(t, tt.category.Id)
			assert.NotEmpty(t, tt.category.Name)
			assert.Equal(t, &jackID, tt.category.CreatedByID)
			assert.Equal(t, creator, tt.category.CreatedBy)
			if tt.category.Description != nil {
				assert.Equal(t, desc, *tt.category.Description)
			}
			if tt.category.Color != nil {
				assert.Equal(t, color, *tt.category.Color)
			}
			if tt.category.Icon != nil {
				assert.Equal(t, icon, *tt.category.Icon)
			}

			raw, err := json.Marshal(tt.category)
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

func TestSelectColumns(t *testing.T) {
	columns := SelectColumns("c", "category")
	assert.Equal(t, []string{
		"c.id AS `category.id`",
		"c.name AS `category.name`",
		"c.description AS `category.description`",
		"c.color AS `category.color`",
		"c.icon AS `category.icon`",
		"c.created_at AS `category.created_at`",
		"c.updated_at AS `category.updated_at`",
	}, columns)
}

func TestSortable(t *testing.T) {
	expectedFields := []string{"name", "description", "created_at"}
	for _, field := range expectedFields {
		t.Run("Field_"+field+"_is_sortable", func(t *testing.T) {
			assert.True(t, sortable[field])
		})
	}

	unexpectedFields := []string{"id", "color", "icon", "created_by", "deleted_at", "updated_at", "invalid"}
	for _, field := range unexpectedFields {
		t.Run("Field_"+field+"_is_not_sortable", func(t *testing.T) {
			assert.False(t, sortable[field])
		})
	}
}

func TestRepositoryFind(t *testing.T) {
	catID := uuid.MustParse("d4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9")
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)

	conn := &stubConn{
		queryResps: []stubQueryResponse{
			{
				columns: categoryUserColumns,
				rows: [][]driver.Value{
					{
						catID.String(), "Mission Supplies", "P90 ammo and C4", "#4CAF50", "boxes-stacked",
						jackID.String(), now, nil, nil,
						jackID.String(), "jack.oneil@sgc.example.com", "Jack", "O'Neill", "Colonel", int64(user.RoleOwner),
						now, nil,
					},
				},
			},
		},
	}
	db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
	t.Cleanup(func() { _ = db.Close() })

	repo := CreateCategory(db)
	entity, err := repo.Find(catID)

	require.NoError(t, err)
	require.NotNil(t, entity)
	assert.Equal(t, catID, entity.Id)
	assert.Equal(t, "Mission Supplies", entity.Name)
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
	assert.Contains(t, conn.queries[0], "JOIN users AS u ON u.id = c.created_by")
}

func TestRepositoryFindByName(t *testing.T) {
	catID := uuid.MustParse("d4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9")
	danielID := uuid.MustParse("2b63b228-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)

	conn := &stubConn{
		queryResps: []stubQueryResponse{
			{
				columns: categoryUserColumns,
				rows: [][]driver.Value{
					{
						catID.String(), "Artifact Research", nil, nil, nil,
						danielID.String(), now, nil, nil,
						danielID.String(), "daniel.jackson@sgc.example.com", "Daniel", "Jackson", nil, int64(user.RoleDefault),
						now, nil,
					},
				},
			},
		},
	}
	db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
	t.Cleanup(func() { _ = db.Close() })

	repo := CreateCategory(db)
	entity, err := repo.FindByName("Artifact Research")

	require.NoError(t, err)
	require.NotNil(t, entity)
	require.NotNil(t, entity.CreatedBy)
	assert.Equal(t, danielID, entity.CreatedBy.Id)
	assert.Equal(t, "Daniel", entity.CreatedBy.Name)
	assert.Nil(t, entity.CreatedBy.Position)
	require.Len(t, conn.queries, 1)
	assert.Contains(t, conn.queries[0], "JOIN users AS u ON u.id = c.created_by")
	assert.Contains(t, conn.queries[0], "WHERE c.name = ?")
}

func TestRepositoryFindMany(t *testing.T) {
	cat1ID := uuid.MustParse("d4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9")
	cat2ID := uuid.MustParse("f9e8d7c6-b5a4-4321-80f1-e2d3c4b5a697")
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	danielID := uuid.MustParse("2b63b228-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)

	conn := &stubConn{
		queryResps: []stubQueryResponse{
			{
				columns: categoryUserColumns,
				rows: [][]driver.Value{
					{
						cat1ID.String(), "Mission Supplies", "P90 ammo", "#4CAF50", "boxes-stacked",
						jackID.String(), now, nil, nil,
						jackID.String(), "jack.oneil@sgc.example.com", "Jack", "O'Neill", "Colonel", int64(user.RoleOwner),
						now, nil,
					},
					{
						cat2ID.String(), "Artifact Research", "Translation tools", "#2196F3", "microscope",
						danielID.String(), now, nil, nil,
						danielID.String(), "daniel.jackson@sgc.example.com", "Daniel", "Jackson", "Archaeologist", int64(user.RoleDefault),
						now, nil,
					},
				},
			},
			{
				columns: []string{"COUNT(c.id)"},
				rows:    [][]driver.Value{{int64(2)}},
			},
		},
	}
	db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
	t.Cleanup(func() { _ = db.Close() })

	repo := CreateCategory(db)
	entities, count, err := repo.FindMany(&api.Request{
		Page:   1,
		Limit:  25,
		Search: "mission",
		Sort:   "name",
		Order:  "asc",
	})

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
	assert.Equal(t, danielID, second.CreatedBy.Id)
	assert.Equal(t, "Daniel", second.CreatedBy.Name)

	require.Len(t, conn.queries, 2)
	assert.Contains(t, conn.queries[0], "JOIN users AS u ON u.id = c.created_by")
	assert.Contains(t, conn.queries[0], "c.deleted_at IS NULL")
	assert.Contains(t, conn.queries[0], "c.name LIKE ?")
	assert.Contains(t, conn.queries[0], "ORDER BY c.name asc")
	assert.Contains(t, conn.queries[1], "SELECT COUNT(c.id) FROM categories AS c")
	assert.NotContains(t, conn.queries[1], "ORDER BY")
}

func TestRepositoryByBook(t *testing.T) {
	bookID := uuid.MustParse("a1b2c3d4-e5f6-4789-9012-3456789abcde")
	catID := uuid.MustParse("d4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9")
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)

	conn := &stubConn{
		queryResps: []stubQueryResponse{
			{
				columns: categoryUserColumns,
				rows: [][]driver.Value{
					{
						catID.String(), "Naquadah Lab", nil, nil, nil,
						carterID.String(), now, nil, nil,
						carterID.String(), "samantha.carter@sgc.example.com", "Samantha", "Carter", "Major", int64(user.RoleAdmin),
						now, nil,
					},
				},
			},
		},
	}
	db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
	t.Cleanup(func() { _ = db.Close() })

	repo := CreateCategory(db)
	entity, err := repo.ByBook(&book.Book{Id: bookID}, &catID)

	require.NoError(t, err)
	require.NotNil(t, entity)
	require.NotNil(t, entity.CreatedBy)
	assert.Equal(t, carterID, entity.CreatedBy.Id)
	assert.Equal(t, "Samantha", entity.CreatedBy.Name)
	require.Len(t, conn.queries, 1)
	assert.Contains(t, conn.queries[0], "JOIN users AS u ON u.id = c.created_by")
	assert.Contains(t, conn.queries[0], "JOIN books_categories AS bc ON bc.category_id = c.id")
}

func TestRepositoryCreate(t *testing.T) {
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)
	desc := "P90 ammo, C4, and standard issue gear"
	color := "#4CAF50"
	icon := "boxes-stacked"

	tests := []struct {
		name        string
		model       *models.Category
		execErr     error
		findErr     error
		expectErr   bool
		expectDesc  any
		expectColor any
		expectIcon  any
	}{
		{
			name: "Persists category with all fields and hydrates creator",
			model: &models.Category{
				Name:        "Mission Supplies",
				Description: &desc,
				Color:       &color,
				Icon:        &icon,
				CreatedBy:   &jackID,
			},
			expectDesc:  desc,
			expectColor: color,
			expectIcon:  icon,
		},
		{
			name: "Persists category with optional fields nil and hydrates creator",
			model: &models.Category{
				Name:      "Off-World Recon",
				CreatedBy: &jackID,
			},
			expectDesc:  nil,
			expectColor: nil,
			expectIcon:  nil,
		},
		{
			name: "Returns database error on insert failure",
			model: &models.Category{
				Name:      "Mission Supplies",
				CreatedBy: &jackID,
			},
			execErr:   errors.New("duplicate entry"),
			expectErr: true,
		},
		{
			name: "Returns database error when reload after insert fails",
			model: &models.Category{
				Name:      "Mission Supplies",
				CreatedBy: &jackID,
			},
			findErr:   errors.New("failed to reload category"),
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hydratedID := uuid.MustParse("d4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9")
			conn := &stubConn{
				execErr: tt.execErr,
				queryResps: []stubQueryResponse{
					{
						columns: categoryUserColumns,
						rows: [][]driver.Value{
							{
								hydratedID.String(), tt.model.Name, tt.expectDesc, tt.expectColor, tt.expectIcon,
								jackID.String(), now, nil, nil,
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

			repo := CreateCategory(db)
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
			assert.Contains(t, conn.lastQuery, "INSERT INTO categories (id, name, description, color, icon, created_by, created_at)")
			require.Len(t, conn.lastArgs, 7)
			assert.Equal(t, tt.model.Name, conn.lastArgs[1].Value)
			assert.Equal(t, tt.expectDesc, conn.lastArgs[2].Value)
			assert.Equal(t, tt.expectColor, conn.lastArgs[3].Value)
			assert.Equal(t, tt.expectIcon, conn.lastArgs[4].Value)
			assert.Equal(t, jackID.String(), conn.lastArgs[5].Value)
			require.Len(t, conn.queries, 1)
			assert.Contains(t, conn.queries[0], "JOIN users AS u ON u.id = c.created_by")
		})
	}
}

func TestRepositoryUpdate(t *testing.T) {
	catID := uuid.MustParse("d4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9")
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)
	desc := "Updated SG-1 tactical gear"
	color := "#2196F3"
	icon := "shield"

	tests := []struct {
		name      string
		category  *Category
		execErr   error
		expectErr bool
	}{
		{
			name: "Updates category fields with hydrated creator",
			category: &Category{
				Id:          catID,
				Name:        "Tactical Gear",
				Description: &desc,
				Color:       &color,
				Icon:        &icon,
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
			name: "Soft-deletes category via deleted_at",
			category: &Category{
				Id:        catID,
				Name:      "Mission Supplies",
				DeletedAt: &now,
			},
		},
		{
			name: "Returns database error on update failure",
			category: &Category{
				Id:   catID,
				Name: "Mission Supplies",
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

			repo := CreateCategory(db)
			err := repo.Update(tt.category)

			if tt.expectErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Contains(t, conn.lastQuery, "UPDATE categories")
			assert.Contains(t, conn.lastQuery, "WHERE id = ? AND deleted_at IS NULL")
			require.Len(t, conn.lastArgs, 7)
			assert.Equal(t, tt.category.Name, conn.lastArgs[0].Value)
			assert.Equal(t, catID.String(), conn.lastArgs[6].Value)
		})
	}
}

var categoryStatisticsColumns = []string{
	"total",
	"current_month",
	"previous_month",
}

func TestRepositoryStatistics(t *testing.T) {
	now := time.Date(2026, 1, 18, 12, 0, 0, 0, time.UTC)

	expectedPrevStart := time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC)
	expectedCurrStart := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	expectedNextStart := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)

	t.Run("Returns active category count summary with month comparison", func(t *testing.T) {
		conn := &stubConn{
			queryResps: []stubQueryResponse{
				{
					columns: categoryStatisticsColumns,
					rows: [][]driver.Value{
						{int64(12), int64(3), int64(2)},
					},
				},
			},
		}
		db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
		t.Cleanup(func() { _ = db.Close() })

		repo := CreateCategory(db)
		stats, err := repo.Statistics(now)

		require.NoError(t, err)
		require.NotNil(t, stats)
		assert.Equal(t, 12, stats.Total)
		assert.Equal(t, 3, stats.CurrentMonth)
		assert.Equal(t, 2, stats.PreviousMonth)
		assert.Equal(t, 1, stats.Change)
		require.NotNil(t, stats.ChangePercentage)
		assert.Equal(t, 50.0, *stats.ChangePercentage)

		raw, err := json.Marshal(stats)
		require.NoError(t, err)
		var payload map[string]any
		require.NoError(t, json.Unmarshal(raw, &payload))
		assert.Len(t, payload, 5)
		assert.Equal(t, float64(12), payload["total"])
		assert.Equal(t, float64(3), payload["current_month"])
		assert.Equal(t, float64(2), payload["previous_month"])
		assert.Equal(t, float64(1), payload["change"])
		assert.Equal(t, 50.0, payload["change_percentage"])

		require.Len(t, conn.queries, 1)
		assert.Contains(t, conn.queries[0], "FROM categories")
		assert.Contains(t, conn.queries[0], "WHERE deleted_at IS NULL")
		assert.NotContains(t, conn.queries[0], "JOIN")
		assert.NotContains(t, conn.queries[0], "GROUP BY")

		require.Len(t, conn.queryArgs, 1)
		require.Len(t, conn.queryArgs[0], 4)
		assert.Equal(t, expectedCurrStart, conn.queryArgs[0][0].Value)
		assert.Equal(t, expectedNextStart, conn.queryArgs[0][1].Value)
		assert.Equal(t, expectedPrevStart, conn.queryArgs[0][2].Value)
		assert.Equal(t, expectedCurrStart, conn.queryArgs[0][3].Value)
	})

	t.Run("Handles zero previous month with nil change percentage", func(t *testing.T) {
		conn := &stubConn{
			queryResps: []stubQueryResponse{
				{
					columns: categoryStatisticsColumns,
					rows: [][]driver.Value{
						{int64(4), int64(2), int64(0)},
					},
				},
			},
		}
		db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
		t.Cleanup(func() { _ = db.Close() })

		repo := CreateCategory(db)
		stats, err := repo.Statistics(now)

		require.NoError(t, err)
		require.NotNil(t, stats)
		assert.Equal(t, 4, stats.Total)
		assert.Equal(t, 2, stats.CurrentMonth)
		assert.Equal(t, 0, stats.PreviousMonth)
		assert.Equal(t, 2, stats.Change)
		assert.Nil(t, stats.ChangePercentage)
	})

	t.Run("Returns error when query fails", func(t *testing.T) {
		conn := &stubConn{
			queryResps: []stubQueryResponse{
				{err: errors.New("database query failed")},
			},
		}
		db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
		t.Cleanup(func() { _ = db.Close() })

		repo := CreateCategory(db)
		stats, err := repo.Statistics(now)

		require.Error(t, err)
		assert.Nil(t, stats)
	})
}
