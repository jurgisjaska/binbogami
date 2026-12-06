package receipt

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

func TestSortable(t *testing.T) {
	expectedFields := []string{"file_name", "mime_type", "processor", "status", "processed_at", "created_at"}
	for _, field := range expectedFields {
		t.Run("Field_"+field+"_is_sortable", func(t *testing.T) {
			assert.True(t, sortable[field])
		})
	}

	unexpectedFields := []string{"id", "file_path", "raw_data", "error", "created_by", "deleted_at", "invalid"}
	for _, field := range unexpectedFields {
		t.Run("Field_"+field+"_is_not_sortable", func(t *testing.T) {
			assert.False(t, sortable[field])
		})
	}
}

func TestRepositoryCreate(t *testing.T) {
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	presetID := uuid.MustParse("a0000000-0000-4000-8000-000000000009")

	tests := []struct {
		name              string
		entity            *Receipt
		expectedProcessor string
		execErr           error
		expectErr         bool
	}{
		{
			name: "Persists receipt with pre-assigned UUID and AI processor",
			entity: &Receipt{
				Id:        presetID,
				FilePath:  "receipts/2026/03/a0000000-0000-4000-8000-000000000009.png",
				FileName:  "kgg6_dialer_parts_invoice.png",
				MimeType:  "image/png",
				Processor: ProcessorAI,
				Status:    StatusPending,
				CreatedBy: carterID,
			},
			expectedProcessor: ProcessorAI,
		},
		{
			name: "Generates UUID, CreatedAt, and defaults processor to OCR when unset",
			entity: &Receipt{
				FilePath:  "receipts/2026/03/iris_blade_replacement.pdf",
				FileName:  "iris_blade_replacement.pdf",
				MimeType:  "application/pdf",
				Status:    StatusPending,
				CreatedBy: carterID,
			},
			expectedProcessor: ProcessorOCR,
		},
		{
			name: "Returns database error on insert failure",
			entity: &Receipt{
				Id:        presetID,
				FilePath:  "receipts/2026/03/failed.jpg",
				FileName:  "failed.jpg",
				MimeType:  "image/jpeg",
				Processor: ProcessorOCR,
				Status:    StatusPending,
				CreatedBy: carterID,
			},
			expectedProcessor: ProcessorOCR,
			execErr:           errors.New("database insert error"),
			expectErr:         true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := &stubConn{execErr: tt.execErr}
			db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
			t.Cleanup(func() { _ = db.Close() })

			repo := CreateReceipt(db)
			err := repo.Create(tt.entity)

			if tt.expectErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.NotEqual(t, uuid.Nil, tt.entity.Id)
			assert.False(t, tt.entity.CreatedAt.IsZero())
			assert.Equal(t, tt.expectedProcessor, tt.entity.Processor)
			assert.Contains(t, conn.lastQuery, "INSERT INTO receipts (id, file_path, file_name, mime_type, processor, raw_data, status, error, processed_at, created_by, created_at)")
			require.Len(t, conn.lastArgs, 11)
			assert.Equal(t, tt.entity.Id.String(), conn.lastArgs[0].Value)
			assert.Equal(t, tt.entity.FilePath, conn.lastArgs[1].Value)
			assert.Equal(t, tt.entity.FileName, conn.lastArgs[2].Value)
			assert.Equal(t, tt.entity.MimeType, conn.lastArgs[3].Value)
			assert.Equal(t, tt.expectedProcessor, conn.lastArgs[4].Value)
			assert.Equal(t, carterID.String(), conn.lastArgs[9].Value)
		})
	}
}

func TestRepositoryUpdate(t *testing.T) {
	receiptID := uuid.MustParse("a0000000-0000-4000-8000-000000000009")
	now := time.Date(2026, 12, 5, 18, 0, 0, 0, time.UTC)
	extracted := "SGC Supply Depot - Naquadah Capacitors - 4143.56"
	errMsg := "gemini quota exhausted during off-world mission"

	tests := []struct {
		name      string
		entity    *Receipt
		execErr   error
		expectErr bool
	}{
		{
			name: "Updates receipt status, raw_data, and processed_at",
			entity: &Receipt{
				Id:          receiptID,
				FilePath:    "receipts/2026/03/kgg6_dialer_parts_invoice.png",
				FileName:    "kgg6_dialer_parts_invoice.png",
				MimeType:    "image/png",
				Processor:   ProcessorAI,
				RawData:     &extracted,
				Status:      StatusDone,
				ProcessedAt: &now,
				UpdatedAt:   &now,
			},
		},
		{
			name: "Records failure status and error message",
			entity: &Receipt{
				Id:          receiptID,
				FilePath:    "receipts/2026/03/kgg6_dialer_parts_invoice.png",
				FileName:    "kgg6_dialer_parts_invoice.png",
				MimeType:    "image/png",
				Processor:   ProcessorAI,
				Status:      StatusFailed,
				Error:       &errMsg,
				ProcessedAt: &now,
				UpdatedAt:   &now,
			},
		},
		{
			name: "Soft-deletes receipt via deleted_at",
			entity: &Receipt{
				Id:        receiptID,
				FilePath:  "receipts/2026/03/kgg6_dialer_parts_invoice.png",
				FileName:  "kgg6_dialer_parts_invoice.png",
				MimeType:  "image/png",
				Processor: ProcessorOCR,
				Status:    StatusPending,
				DeletedAt: &now,
			},
		},
		{
			name: "Returns database error on update failure",
			entity: &Receipt{
				Id:        receiptID,
				FilePath:  "receipts/2026/03/kgg6_dialer_parts_invoice.png",
				FileName:  "kgg6_dialer_parts_invoice.png",
				MimeType:  "image/png",
				Processor: ProcessorOCR,
				Status:    StatusFailed,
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

			repo := CreateReceipt(db)
			err := repo.Update(tt.entity)

			if tt.expectErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Contains(t, conn.lastQuery, "UPDATE receipts")
			assert.Contains(t, conn.lastQuery, "WHERE id = ? AND deleted_at IS NULL")
			require.Len(t, conn.lastArgs, 11)
			assert.Equal(t, tt.entity.FilePath, conn.lastArgs[0].Value)
			assert.Equal(t, tt.entity.Processor, conn.lastArgs[3].Value)
			assert.Equal(t, receiptID.String(), conn.lastArgs[10].Value)
		})
	}
}
