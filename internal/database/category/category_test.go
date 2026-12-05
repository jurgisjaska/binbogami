package category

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

func TestCategoryStruct(t *testing.T) {
	id := uuid.New()
	createdBy := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Now()
	desc := "P90 ammo, C4, and standard issue gear"
	color := "#4CAF50"
	icon := "boxes-stacked"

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
				CreatedBy:   &createdBy,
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
				CreatedBy:   &createdBy,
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
			assert.Equal(t, &createdBy, tt.category.CreatedBy)
			if tt.category.Description != nil {
				assert.Equal(t, desc, *tt.category.Description)
			}
			if tt.category.Color != nil {
				assert.Equal(t, color, *tt.category.Color)
			}
			if tt.category.Icon != nil {
				assert.Equal(t, icon, *tt.category.Icon)
			}
		})
	}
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

func TestRepositoryCreate(t *testing.T) {
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	desc := "P90 ammo, C4, and standard issue gear"
	color := "#4CAF50"
	icon := "boxes-stacked"

	tests := []struct {
		name        string
		model       *models.Category
		execErr     error
		expectErr   bool
		expectDesc  any
		expectColor any
		expectIcon  any
	}{
		{
			name: "Persists category with all fields",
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
			name: "Persists category with optional fields nil",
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
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := &stubConn{execErr: tt.execErr}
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
			assert.Equal(t, tt.model.CreatedBy, entity.CreatedBy)
			assert.Contains(t, conn.lastQuery, "INSERT INTO categories (id, name, description, color, icon, created_by, created_at)")
			require.Len(t, conn.lastArgs, 7)
			assert.Equal(t, tt.model.Name, conn.lastArgs[1].Value)
			assert.Equal(t, tt.expectDesc, conn.lastArgs[2].Value)
			assert.Equal(t, tt.expectColor, conn.lastArgs[3].Value)
			assert.Equal(t, tt.expectIcon, conn.lastArgs[4].Value)
			assert.Equal(t, jackID.String(), conn.lastArgs[5].Value)
		})
	}
}

func TestRepositoryUpdate(t *testing.T) {
	catID := uuid.MustParse("d4c3b2a1-0e9f-48d7-b6c5-a4b3c2d1e0f9")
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
			name: "Updates category fields",
			category: &Category{
				Id:          catID,
				Name:        "Tactical Gear",
				Description: &desc,
				Color:       &color,
				Icon:        &icon,
				UpdatedAt:   &now,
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
