package user

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stubConnector struct {
	conn *stubConn
}

func (c *stubConnector) Connect(context.Context) (driver.Conn, error) { return c.conn, nil }
func (c *stubConnector) Driver() driver.Driver                        { return nil }

type stubConn struct {
	lastQuery string
	lastArgs  []driver.NamedValue
	execErr   error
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
				Id:          uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab"),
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
				Id:        uuid.MustParse("2b63b228-b21c-11ee-9a7a-5ab75f0c1cab"),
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
				Id:        uuid.MustParse("aff84550-b21f-11ee-8ac0-5ab75f0c1cab"),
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
		"u.role AS `created_by_user.role`",
		"u.created_at AS `created_by_user.created_at`",
		"u.updated_at AS `created_by_user.updated_at`",
		"u.confirmed_at AS `created_by_user.confirmed_at`",
		"u.deleted_at AS `created_by_user.deleted_at`",
	}

	assert.Equal(t, expected, columns)
	for _, col := range columns {
		assert.NotContains(t, col, "salt")
		assert.NotContains(t, col, "password")
	}
}
