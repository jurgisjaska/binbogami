package location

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

var locationUserColumns = []string{
	"id",
	"name",
	"description",
	"address",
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

func TestLocationStruct(t *testing.T) {
	id := uuid.New()
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Now().UTC().Truncate(time.Second)
	desc := "SGC Headquarters Base"
	addr := "1 Norad Rd, Colorado Springs, CO 80906, USA"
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
		location *Location
	}{
		{
			name: "Location with description and address",
			location: &Location{
				Id:          id,
				Name:        "Cheyenne Mountain Complex",
				Description: &desc,
				Address:     &addr,
				CreatedByID: &jackID,
				CreatedBy:   creator,
				CreatedAt:   now,
				UpdatedAt:   nil,
				DeletedAt:   nil,
			},
		},
		{
			name: "Location without optional description and address",
			location: &Location{
				Id:          id,
				Name:        "Alpha Site",
				Description: nil,
				Address:     nil,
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
			assert.NotEqual(t, uuid.Nil, tt.location.Id)
			assert.NotEmpty(t, tt.location.Name)
			assert.Equal(t, &jackID, tt.location.CreatedByID)
			assert.Equal(t, creator, tt.location.CreatedBy)
			if tt.location.Description != nil {
				assert.Equal(t, desc, *tt.location.Description)
			}
			if tt.location.Address != nil {
				assert.Equal(t, addr, *tt.location.Address)
			}

			raw, err := json.Marshal(tt.location)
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
	columns := SelectColumns("l", "location")
	assert.Equal(t, []string{
		"l.id AS `location.id`",
		"l.name AS `location.name`",
		"l.description AS `location.description`",
		"l.address AS `location.address`",
		"l.created_at AS `location.created_at`",
		"l.updated_at AS `location.updated_at`",
	}, columns)
}

func TestSortable(t *testing.T) {
	expectedFields := []string{"name", "description", "address", "created_at"}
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
	locID := uuid.MustParse("e0000000-0000-4000-8000-000000000001")
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)

	conn := &stubConn{
		queryResps: []stubQueryResponse{
			{
				columns: locationUserColumns,
				rows: [][]driver.Value{
					{
						locID.String(), "Cheyenne Mountain Complex", "SGC Headquarters Base", "1 Norad Rd, Colorado Springs, CO 80906, USA",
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

	repo := CreateLocation(db)
	entity, err := repo.Find(locID)

	require.NoError(t, err)
	require.NotNil(t, entity)
	assert.Equal(t, locID, entity.Id)
	assert.Equal(t, "Cheyenne Mountain Complex", entity.Name)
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
	assert.Contains(t, conn.queries[0], "JOIN users AS u ON u.id = l.created_by")
}

func TestRepositoryFindByName(t *testing.T) {
	locID := uuid.MustParse("e0000000-0000-4000-8000-000000000002")
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)

	conn := &stubConn{
		queryResps: []stubQueryResponse{
			{
				columns: locationUserColumns,
				rows: [][]driver.Value{
					{
						locID.String(), "Gate Room (Sub-Level 28)", nil, nil,
						carterID.String(), now, nil, nil,
						carterID.String(), "samantha.carter@sgc.example.com", "Samantha", "Carter", nil, int64(user.RoleAdmin),
						now, nil,
					},
				},
			},
		},
	}
	db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
	t.Cleanup(func() { _ = db.Close() })

	repo := CreateLocation(db)
	entity, err := repo.FindByName("Gate Room (Sub-Level 28)")

	require.NoError(t, err)
	require.NotNil(t, entity)
	require.NotNil(t, entity.CreatedBy)
	assert.Equal(t, carterID, entity.CreatedBy.Id)
	assert.Equal(t, "Samantha", entity.CreatedBy.Name)
	assert.Nil(t, entity.CreatedBy.Position)
	require.Len(t, conn.queries, 1)
	assert.Contains(t, conn.queries[0], "JOIN users AS u ON u.id = l.created_by")
	assert.Contains(t, conn.queries[0], "WHERE l.name = ?")
}

func TestRepositoryFindMany(t *testing.T) {
	loc1ID := uuid.MustParse("e0000000-0000-4000-8000-000000000001")
	loc2ID := uuid.MustParse("e0000000-0000-4000-8000-000000000002")
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)

	conn := &stubConn{
		queryResps: []stubQueryResponse{
			{
				columns: locationUserColumns,
				rows: [][]driver.Value{
					{
						loc1ID.String(), "Cheyenne Mountain Complex", "SGC Headquarters Base", "1 Norad Rd",
						jackID.String(), now, nil, nil,
						jackID.String(), "jack.oneil@sgc.example.com", "Jack", "O'Neill", "Colonel", int64(user.RoleOwner),
						now, nil,
					},
					{
						loc2ID.String(), "Gate Room (Sub-Level 28)", "Stargate Operation Room", "Sub-Level 28",
						carterID.String(), now, nil, nil,
						carterID.String(), "samantha.carter@sgc.example.com", "Samantha", "Carter", "Major", int64(user.RoleAdmin),
						now, nil,
					},
				},
			},
			{
				columns: []string{"COUNT(l.id)"},
				rows:    [][]driver.Value{{int64(2)}},
			},
		},
	}
	db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
	t.Cleanup(func() { _ = db.Close() })

	repo := CreateLocation(db)
	entities, count, err := repo.FindMany(&api.Request{
		Page:   1,
		Limit:  25,
		Search: "gate",
		Sort:   "address",
		Order:  "desc",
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
	assert.Equal(t, carterID, second.CreatedBy.Id)
	assert.Equal(t, "Samantha", second.CreatedBy.Name)

	require.Len(t, conn.queries, 2)
	assert.Contains(t, conn.queries[0], "JOIN users AS u ON u.id = l.created_by")
	assert.Contains(t, conn.queries[0], "l.deleted_at IS NULL")
	assert.Contains(t, conn.queries[0], "l.name LIKE ?")
	assert.Contains(t, conn.queries[0], "ORDER BY l.address desc")
	assert.Contains(t, conn.queries[1], "SELECT COUNT(l.id) FROM locations AS l")
	assert.NotContains(t, conn.queries[1], "ORDER BY")
}

func TestRepositoryByBook(t *testing.T) {
	bookID := uuid.MustParse("a1b2c3d4-e5f6-4789-9012-3456789abcde")
	locID := uuid.MustParse("e0000000-0000-4000-8000-000000000001")
	tealcID := uuid.MustParse("aff84550-b21f-11ee-8ac0-5ab75f0c1cab")
	now := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)

	conn := &stubConn{
		queryResps: []stubQueryResponse{
			{
				columns: locationUserColumns,
				rows: [][]driver.Value{
					{
						locID.String(), "Chulak Outpost", nil, nil,
						tealcID.String(), now, nil, nil,
						tealcID.String(), "tealc.of.chulak@sgc.example.com", "Teal'c", "Chulak", "First Prime", int64(user.RoleDefault),
						now, nil,
					},
				},
			},
		},
	}
	db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
	t.Cleanup(func() { _ = db.Close() })

	repo := CreateLocation(db)
	entity, err := repo.ByBook(&book.Book{Id: bookID}, &locID)

	require.NoError(t, err)
	require.NotNil(t, entity)
	require.NotNil(t, entity.CreatedBy)
	assert.Equal(t, tealcID, entity.CreatedBy.Id)
	assert.Equal(t, "Teal'c", entity.CreatedBy.Name)
	require.Len(t, conn.queries, 1)
	assert.Contains(t, conn.queries[0], "JOIN users AS u ON u.id = l.created_by")
	assert.Contains(t, conn.queries[0], "JOIN books_locations AS bl ON bl.location_id = l.id")
}

func TestRepositoryCreate(t *testing.T) {
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)
	desc := "SGC Headquarters Base"
	addr := "1 Norad Rd, Colorado Springs, CO 80906, USA"

	tests := []struct {
		name       string
		model      *models.Location
		execErr    error
		findErr    error
		expectErr  bool
		expectDesc any
		expectAddr any
	}{
		{
			name: "Persists location with all fields and hydrates creator",
			model: &models.Location{
				Name:        "Cheyenne Mountain Complex",
				Description: &desc,
				Address:     &addr,
				CreatedBy:   &jackID,
			},
			expectDesc: desc,
			expectAddr: addr,
		},
		{
			name: "Persists location with optional fields nil and hydrates creator",
			model: &models.Location{
				Name:      "Alpha Site",
				CreatedBy: &jackID,
			},
			expectDesc: nil,
			expectAddr: nil,
		},
		{
			name: "Returns database error on insert failure",
			model: &models.Location{
				Name:      "Cheyenne Mountain Complex",
				CreatedBy: &jackID,
			},
			execErr:   errors.New("duplicate entry"),
			expectErr: true,
		},
		{
			name: "Returns database error when reload after insert fails",
			model: &models.Location{
				Name:      "Cheyenne Mountain Complex",
				CreatedBy: &jackID,
			},
			findErr:   errors.New("failed to reload location"),
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hydratedID := uuid.MustParse("e0000000-0000-4000-8000-000000000001")
			conn := &stubConn{
				execErr: tt.execErr,
				queryResps: []stubQueryResponse{
					{
						columns: locationUserColumns,
						rows: [][]driver.Value{
							{
								hydratedID.String(), tt.model.Name, tt.expectDesc, tt.expectAddr,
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

			repo := CreateLocation(db)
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
			assert.Contains(t, conn.lastQuery, "INSERT INTO locations (id, name, description, address, created_by, created_at)")
			require.Len(t, conn.lastArgs, 6)
			assert.Equal(t, tt.model.Name, conn.lastArgs[1].Value)
			assert.Equal(t, tt.expectDesc, conn.lastArgs[2].Value)
			assert.Equal(t, tt.expectAddr, conn.lastArgs[3].Value)
			assert.Equal(t, jackID.String(), conn.lastArgs[4].Value)
			require.Len(t, conn.queries, 1)
			assert.Contains(t, conn.queries[0], "JOIN users AS u ON u.id = l.created_by")
		})
	}
}

func TestRepositoryUpdate(t *testing.T) {
	locID := uuid.MustParse("e0000000-0000-4000-8000-000000000001")
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 9, 18, 12, 0, 0, 0, time.UTC)
	desc := "Updated SGC Headquarters Base"
	addr := "Sub-Level 28, Cheyenne Mountain Complex, CO, USA"

	tests := []struct {
		name      string
		location  *Location
		execErr   error
		expectErr bool
	}{
		{
			name: "Updates location fields with hydrated creator",
			location: &Location{
				Id:          locID,
				Name:        "Stargate Command",
				Description: &desc,
				Address:     &addr,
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
			name: "Soft-deletes location via deleted_at",
			location: &Location{
				Id:        locID,
				Name:      "Cheyenne Mountain Complex",
				DeletedAt: &now,
			},
		},
		{
			name: "Returns database error on update failure",
			location: &Location{
				Id:   locID,
				Name: "Cheyenne Mountain Complex",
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

			repo := CreateLocation(db)
			err := repo.Update(tt.location)

			if tt.expectErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Contains(t, conn.lastQuery, "UPDATE locations")
			assert.Contains(t, conn.lastQuery, "WHERE id = ? AND deleted_at IS NULL")
			require.Len(t, conn.lastArgs, 6)
			assert.Equal(t, tt.location.Name, conn.lastArgs[0].Value)
			assert.Equal(t, locID.String(), conn.lastArgs[5].Value)
		})
	}
}

var locationStatisticsColumns = []string{
	"total",
	"current_month",
	"previous_month",
}

func TestRepositoryStatistics(t *testing.T) {
	now := time.Date(2026, 12, 6, 16, 49, 45, 0, time.UTC)

	expectedPrevStart := time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	expectedCurrStart := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	expectedNextStart := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)

	t.Run("Returns active location count summary with month comparison", func(t *testing.T) {
		conn := &stubConn{
			queryResps: []stubQueryResponse{
				{
					columns: locationStatisticsColumns,
					rows: [][]driver.Value{
						{int64(26), int64(2), int64(3)},
					},
				},
			},
		}
		db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
		t.Cleanup(func() { _ = db.Close() })

		repo := CreateLocation(db)
		stats, err := repo.Statistics(now)

		require.NoError(t, err)
		require.NotNil(t, stats)
		assert.Equal(t, 26, stats.Total)
		assert.Equal(t, 2, stats.CurrentMonth)
		assert.Equal(t, 3, stats.PreviousMonth)
		assert.Equal(t, -1, stats.Change)
		require.NotNil(t, stats.ChangePercentage)
		assert.Equal(t, -33.33, *stats.ChangePercentage)

		raw, err := json.Marshal(stats)
		require.NoError(t, err)
		var payload map[string]any
		require.NoError(t, json.Unmarshal(raw, &payload))
		assert.Len(t, payload, 5)
		assert.Equal(t, float64(26), payload["total"])
		assert.Equal(t, float64(2), payload["current_month"])
		assert.Equal(t, float64(3), payload["previous_month"])
		assert.Equal(t, float64(-1), payload["change"])
		assert.Equal(t, -33.33, payload["change_percentage"])

		require.Len(t, conn.queries, 1)
		assert.Contains(t, conn.queries[0], "FROM locations")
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

	t.Run("Handles zero counts cleanly", func(t *testing.T) {
		conn := &stubConn{
			queryResps: []stubQueryResponse{
				{
					columns: locationStatisticsColumns,
					rows: [][]driver.Value{
						{int64(0), int64(0), int64(0)},
					},
				},
			},
		}
		db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
		t.Cleanup(func() { _ = db.Close() })

		repo := CreateLocation(db)
		stats, err := repo.Statistics(now)

		require.NoError(t, err)
		require.NotNil(t, stats)
		assert.Equal(t, 0, stats.Total)
		assert.Equal(t, 0, stats.CurrentMonth)
		assert.Equal(t, 0, stats.PreviousMonth)
		assert.Equal(t, 0, stats.Change)
		require.NotNil(t, stats.ChangePercentage)
		assert.Equal(t, 0.0, *stats.ChangePercentage)
	})

	t.Run("Returns error when query fails", func(t *testing.T) {
		conn := &stubConn{
			queryResps: []stubQueryResponse{
				{err: errors.New("database query failed")},
			},
		}
		db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
		t.Cleanup(func() { _ = db.Close() })

		repo := CreateLocation(db)
		stats, err := repo.Statistics(now)

		require.Error(t, err)
		assert.Nil(t, stats)
	})
}
