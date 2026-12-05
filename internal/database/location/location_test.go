package location

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/jurgisjaska/binbogami/internal/api/models"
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

func TestLocationStruct(t *testing.T) {
	id := uuid.New()
	createdBy := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Now()
	desc := "SGC Headquarters Base"
	addr := "1 Norad Rd, Colorado Springs, CO 80906, USA"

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
				CreatedBy:   &createdBy,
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
				CreatedBy:   &createdBy,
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
			assert.Equal(t, &createdBy, tt.location.CreatedBy)
			if tt.location.Description != nil {
				assert.Equal(t, desc, *tt.location.Description)
			}
			if tt.location.Address != nil {
				assert.Equal(t, addr, *tt.location.Address)
			}
		})
	}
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

func TestRepositoryCreate(t *testing.T) {
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	desc := "SGC Headquarters Base"
	addr := "1 Norad Rd, Colorado Springs, CO 80906, USA"

	tests := []struct {
		name       string
		model      *models.Location
		execErr    error
		expectErr  bool
		expectDesc any
		expectAddr any
	}{
		{
			name: "Persists location with all fields",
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
			name: "Persists location with optional fields nil",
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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := &stubConn{execErr: tt.execErr}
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
			assert.Equal(t, tt.model.CreatedBy, entity.CreatedBy)
			assert.Contains(t, conn.lastQuery, "INSERT INTO locations (id, name, description, address, created_by, created_at)")
			require.Len(t, conn.lastArgs, 6)
			assert.Equal(t, tt.model.Name, conn.lastArgs[1].Value)
			assert.Equal(t, tt.expectDesc, conn.lastArgs[2].Value)
			assert.Equal(t, tt.expectAddr, conn.lastArgs[3].Value)
			assert.Equal(t, jackID.String(), conn.lastArgs[4].Value)
		})
	}
}

func TestRepositoryUpdate(t *testing.T) {
	locID := uuid.MustParse("e0000000-0000-4000-8000-000000000001")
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
			name: "Updates location fields",
			location: &Location{
				Id:          locID,
				Name:        "Stargate Command",
				Description: &desc,
				Address:     &addr,
				UpdatedAt:   &now,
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
