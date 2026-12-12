package user

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/jurgisjaska/binbogami/internal/api"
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

var userColumns = []string{
	"id",
	"email",
	"name",
	"surname",
	"position",
	"picture",
	"salt",
	"password",
	"role",
	"created_at",
	"updated_at",
	"confirmed_at",
	"deleted_at",
}

func TestRepositoryCreate(t *testing.T) {
	now := time.Date(2026, 2, 5, 13, 12, 16, 0, time.UTC)
	position := "Major General"

	tests := []struct {
		name             string
		user             *User
		execErr          error
		expectedPosition any
		expectErr        bool
	}{
		{
			name: "Persists user with position set",
			user: &User{
				ID:          uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab"),
				Email:       "george.hammond@sgc.example.com",
				Name:        "George",
				Surname:     "Hammond",
				Position:    &position,
				Salt:        "bUcdCORadqkbqHa1",
				Password:    "hashed-password",
				Role:        RoleOwner,
				CreatedAt:   now,
				ConfirmedAt: &now,
			},
			expectedPosition: position,
		},
		{
			name: "Persists user with nil position",
			user: &User{
				ID:        uuid.MustParse("2b63b228-b21c-11ee-9a7a-5ab75f0c1cab"),
				Email:     "daniel.jackson@sgc.example.com",
				Name:      "Daniel",
				Surname:   "Jackson",
				Position:  nil,
				Salt:      "bUcdCORadqkbqHa1",
				Password:  "hashed-password",
				Role:      RoleDefault,
				CreatedAt: now,
			},
			expectedPosition: nil,
		},
		{
			name: "Returns database error",
			user: &User{
				ID:        uuid.MustParse("aff84550-b21f-11ee-8ac0-5ab75f0c1cab"),
				Email:     "tealc.of.chulak@sgc.example.com",
				Name:      "Teal'c",
				Surname:   "Chulak",
				Salt:      "bUcdCORadqkbqHa1",
				Password:  "hashed-password",
				Role:      RoleDefault,
				CreatedAt: now,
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

			repo := CreateUser(db)
			err := repo.Create(tt.user)

			if tt.expectErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Contains(t, conn.lastQuery, "INSERT INTO users (id, email, name, surname, position, salt, role, password, created_at, confirmed_at)")
			require.Len(t, conn.lastArgs, 10)
			assert.Equal(t, tt.user.Email, conn.lastArgs[1].Value)
			assert.Equal(t, tt.user.Name, conn.lastArgs[2].Value)
			assert.Equal(t, tt.user.Surname, conn.lastArgs[3].Value)
			assert.Equal(t, tt.expectedPosition, conn.lastArgs[4].Value)
		})
	}
}

func TestSelectColumns(t *testing.T) {
	columns := SelectColumns("u", "created_by_user")

	expected := []string{
		"u.id AS `created_by_user.id`",
		"u.email AS `created_by_user.email`",
		"u.name AS `created_by_user.name`",
		"u.surname AS `created_by_user.surname`",
		"u.position AS `created_by_user.position`",
		"u.picture AS `created_by_user.picture`",
		"u.role AS `created_by_user.role`",
		"u.created_at AS `created_by_user.created_at`",
		"u.updated_at AS `created_by_user.updated_at`",
	}

	assert.Equal(t, expected, columns)
	for _, col := range columns {
		assert.NotContains(t, col, "salt")
		assert.NotContains(t, col, "password")
		assert.NotContains(t, col, "confirmed_at")
		assert.NotContains(t, col, "deleted_at")
	}
}

func TestRepositoryFind(t *testing.T) {
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 2, 5, 13, 12, 16, 0, time.UTC)

	tests := []struct {
		name      string
		queryResp stubQueryResponse
		expectErr bool
	}{
		{
			name: "Finds non-deleted user by ID",
			queryResp: stubQueryResponse{
				columns: userColumns,
				rows: [][]driver.Value{
					{
						jackID.String(), "jack.oneil@sgc.example.com", "Jack", "O'Neil", "Colonel", "pictures/05e7257a-b21c-11ee-9a7a-5ab75f0c1cab/avatar.png",
						"bUcdCORadqkbqHa1", "hashed", int64(RoleOwner), now, now, now, nil,
					},
				},
			},
		},
		{
			name: "Returns error when user not found",
			queryResp: stubQueryResponse{
				err: sql.ErrNoRows,
			},
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := &stubConn{queryResps: []stubQueryResponse{tt.queryResp}}
			db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
			t.Cleanup(func() { _ = db.Close() })

			repo := CreateUser(db)
			entity, err := repo.Find(jackID)

			if tt.expectErr {
				require.Error(t, err)
				assert.Nil(t, entity)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, entity)
			assert.Equal(t, jackID, entity.ID)
			assert.Equal(t, "jack.oneil@sgc.example.com", entity.Email)
			assert.Equal(t, "Jack", entity.Name)
			require.NotNil(t, entity.Position)
			assert.Equal(t, "Colonel", *entity.Position)
			require.NotNil(t, entity.Picture)
			assert.Equal(t, "pictures/05e7257a-b21c-11ee-9a7a-5ab75f0c1cab/avatar.png", *entity.Picture)
			require.Len(t, conn.queries, 1)
			assert.Contains(t, conn.queries[0], "WHERE id = ? AND deleted_at IS NULL")
		})
	}
}

func TestRepositoryFindMany(t *testing.T) {
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	cameronID := uuid.MustParse("c0f8c245-1b3d-4d5f-9234-8c7d6e5f4a3b")
	now := time.Date(2026, 2, 5, 13, 12, 16, 0, time.UTC)

	tests := []struct {
		name           string
		request        *api.Request
		queryResps     []stubQueryResponse
		expectErr      bool
		expectedCount  int
		expectedLen    int
		expectQueryHas []string
		expectQueryNot []string
		expectArgsLen  int
	}{
		{
			name: "Default pagination returns non-deleted users including unconfirmed",
			request: &api.Request{
				Page:  1,
				Limit: 25,
				Order: "asc",
			},
			queryResps: []stubQueryResponse{
				{
					columns: userColumns,
					rows: [][]driver.Value{
						{
							jackID.String(), "jack.oneil@sgc.example.com", "Jack", "O'Neil", "Colonel", nil,
							"bUcdCORadqkbqHa1", "hashed", int64(RoleOwner), now, now, now, nil,
						},
						{
							cameronID.String(), "cameron.mitchell@sgc.example.com", "Cameron", "Mitchell", "Colonel", nil,
							"bUcdCORadqkbqHa1", "hashed", int64(RoleDefault), now, nil, nil, nil,
						},
					},
				},
				{
					columns: []string{"COUNT(id)"},
					rows:    [][]driver.Value{{int64(2)}},
				},
			},
			expectedCount:  2,
			expectedLen:    2,
			expectQueryHas: []string{"SELECT * FROM users WHERE deleted_at IS NULL LIMIT 25 OFFSET 0"},
			expectQueryNot: []string{"ORDER BY", "LIKE"},
			expectArgsLen:  0,
		},
		{
			name: "Search, sorting, and pagination apply to query and count",
			request: &api.Request{
				Page:   2,
				Limit:  10,
				Search: "carter",
				Sort:   "name",
				Order:  "desc",
			},
			queryResps: []stubQueryResponse{
				{
					columns: userColumns,
					rows: [][]driver.Value{
						{
							carterID.String(), "samantha.carter@sgc.example.com", "Samantha", "Carter", "Major", nil,
							"bUcdCORadqkbqHa1", "hashed", int64(RoleAdmin), now, now, now, nil,
						},
					},
				},
				{
					columns: []string{"COUNT(id)"},
					rows:    [][]driver.Value{{int64(11)}},
				},
			},
			expectedCount: 11,
			expectedLen:   1,
			expectQueryHas: []string{
				"deleted_at IS NULL",
				"email LIKE ?",
				"CONCAT(name, ' ', surname) LIKE ?",
				"position LIKE ?",
				"ORDER BY name desc",
				"LIMIT 10 OFFSET 10",
			},
			expectArgsLen: 3,
		},
		{
			name: "Disallowed sort column is ignored",
			request: &api.Request{
				Page:  1,
				Limit: 25,
				Sort:  "password",
				Order: "asc",
			},
			queryResps: []stubQueryResponse{
				{
					columns: userColumns,
					rows:    [][]driver.Value{},
				},
				{
					columns: []string{"COUNT(id)"},
					rows:    [][]driver.Value{{int64(0)}},
				},
			},
			expectedCount:  0,
			expectedLen:    0,
			expectQueryHas: []string{"deleted_at IS NULL"},
			expectQueryNot: []string{"ORDER BY"},
			expectArgsLen:  0,
		},
		{
			name: "Returns error when select query fails",
			request: &api.Request{
				Page:  1,
				Limit: 25,
				Order: "asc",
			},
			queryResps: []stubQueryResponse{
				{err: errors.New("select failure")},
			},
			expectErr: true,
		},
		{
			name: "Returns error when count query fails",
			request: &api.Request{
				Page:  1,
				Limit: 25,
				Order: "asc",
			},
			queryResps: []stubQueryResponse{
				{columns: userColumns, rows: [][]driver.Value{}},
				{err: errors.New("count failure")},
			},
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := &stubConn{queryResps: tt.queryResps}
			db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
			t.Cleanup(func() { _ = db.Close() })

			repo := CreateUser(db)
			entities, count, err := repo.FindMany(tt.request)

			if tt.expectErr {
				require.Error(t, err)
				assert.Nil(t, entities)
				assert.Equal(t, 0, count)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, entities)
			assert.Equal(t, tt.expectedCount, count)
			assert.Len(t, *entities, tt.expectedLen)
			require.Len(t, conn.queries, 2)

			for _, substr := range tt.expectQueryHas {
				assert.Contains(t, conn.queries[0], substr)
			}
			for _, substr := range tt.expectQueryNot {
				assert.NotContains(t, conn.queries[0], substr)
			}
			assert.Len(t, conn.queryArgs[0], tt.expectArgsLen)
			assert.Contains(t, conn.queries[1], "SELECT COUNT(id) FROM users")
			assert.NotContains(t, conn.queries[1], "ORDER BY")
		})
	}
}

func TestRepositoryUpdate(t *testing.T) {
	now := time.Date(2026, 2, 5, 13, 12, 16, 0, time.UTC)
	position := "Brigadier General"
	picture := "pictures/05e7257a-b21c-11ee-9a7a-5ab75f0c1cab/avatar.png"

	tests := []struct {
		name             string
		user             *User
		execErr          error
		expectedPosition any
		expectedPicture  any
		expectErr        bool
	}{
		{
			name: "Updates user profile fields including position and picture",
			user: &User{
				ID:        uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab"),
				Name:      "Jack",
				Surname:   "O'Neill",
				Position:  &position,
				Picture:   &picture,
				UpdatedAt: &now,
			},
			expectedPosition: position,
			expectedPicture:  picture,
		},
		{
			name: "Clears nullable position and picture",
			user: &User{
				ID:        uuid.MustParse("2b63b228-b21c-11ee-9a7a-5ab75f0c1cab"),
				Name:      "Daniel",
				Surname:   "Jackson",
				Position:  nil,
				Picture:   nil,
				UpdatedAt: &now,
			},
			expectedPosition: nil,
			expectedPicture:  nil,
		},
		{
			name: "Returns database error",
			user: &User{
				ID:        uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab"),
				Name:      "Samantha",
				Surname:   "Carter",
				UpdatedAt: &now,
			},
			execErr:   errors.New("database update error"),
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := &stubConn{execErr: tt.execErr}
			db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
			t.Cleanup(func() { _ = db.Close() })

			repo := CreateUser(db)
			err := repo.Update(tt.user)

			if tt.expectErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Contains(t, conn.lastQuery, "UPDATE users")
			assert.Contains(t, conn.lastQuery, "WHERE id = ? AND deleted_at IS NULL")
			assert.NotContains(t, conn.lastQuery, "email =")
			assert.NotContains(t, conn.lastQuery, "role =")
			assert.NotContains(t, conn.lastQuery, "password =")
			require.Len(t, conn.lastArgs, 6)
			assert.Equal(t, tt.user.Name, conn.lastArgs[0].Value)
			assert.Equal(t, tt.user.Surname, conn.lastArgs[1].Value)
			assert.Equal(t, tt.expectedPosition, conn.lastArgs[2].Value)
			assert.Equal(t, tt.expectedPicture, conn.lastArgs[3].Value)
			assert.Equal(t, now, conn.lastArgs[4].Value)
			assert.Equal(t, tt.user.ID.String(), conn.lastArgs[5].Value)
		})
	}
}

func TestRepositoryDelete(t *testing.T) {
	now := time.Date(2026, 2, 5, 13, 12, 16, 0, time.UTC)

	tests := []struct {
		name      string
		user      *User
		execErr   error
		expectErr bool
	}{
		{
			name: "Soft-deletes non-deleted user by setting deleted_at",
			user: &User{
				ID:        uuid.MustParse("2b63b228-b21c-11ee-9a7a-5ab75f0c1cab"),
				DeletedAt: &now,
			},
		},
		{
			name: "Returns database error",
			user: &User{
				ID:        uuid.MustParse("2b63b228-b21c-11ee-9a7a-5ab75f0c1cab"),
				DeletedAt: &now,
			},
			execErr:   errors.New("database delete error"),
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := &stubConn{execErr: tt.execErr}
			db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
			t.Cleanup(func() { _ = db.Close() })

			repo := CreateUser(db)
			err := repo.Delete(tt.user)

			if tt.expectErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Contains(t, conn.lastQuery, "UPDATE users")
			assert.Contains(t, conn.lastQuery, "SET deleted_at = ?")
			assert.Contains(t, conn.lastQuery, "WHERE id = ? AND deleted_at IS NULL")
			require.Len(t, conn.lastArgs, 2)
			assert.Equal(t, now, conn.lastArgs[0].Value)
			assert.Equal(t, tt.user.ID.String(), conn.lastArgs[1].Value)
		})
	}
}
