package receipt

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

var receiptUserColumns = []string{
	"id",
	"file_path",
	"file_name",
	"mime_type",
	"processor",
	"raw_data",
	"status",
	"error",
	"processed_at",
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

func TestReceiptStruct(t *testing.T) {
	id := uuid.MustParse("a0000000-0000-4000-8000-000000000009")
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 12, 5, 18, 0, 0, 0, time.UTC)
	position := "Major"
	creator := &user.User{
		ID:        carterID,
		Email:     "samantha.carter@sgc.example.com",
		Name:      "Samantha",
		Surname:   "Carter",
		Position:  &position,
		Salt:      "secret-salt",
		Password:  "secret-password",
		Role:      user.RoleAdmin,
		CreatedAt: now,
	}

	entity := &Receipt{
		ID:          id,
		FilePath:    "receipts/2026/03/kgg6_dialer_parts_invoice.png",
		FileName:    "kgg6_dialer_parts_invoice.png",
		MimeType:    "image/png",
		Processor:   ProcessorAI,
		Status:      StatusPending,
		CreatedByID: carterID,
		CreatedBy:   creator,
		CreatedAt:   now,
	}

	raw, err := json.Marshal(entity)
	require.NoError(t, err)

	var payload map[string]any
	require.NoError(t, json.Unmarshal(raw, &payload))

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

func TestRepositoryFind(t *testing.T) {
	receiptID := uuid.MustParse("a0000000-0000-4000-8000-000000000009")
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 12, 5, 18, 0, 0, 0, time.UTC)

	conn := &stubConn{
		queryResps: []stubQueryResponse{
			{
				columns: receiptUserColumns,
				rows: [][]driver.Value{
					{
						receiptID.String(), "receipts/2026/03/kgg6_dialer_parts_invoice.png",
						"kgg6_dialer_parts_invoice.png", "image/png", ProcessorAI,
						nil, int64(StatusPending), nil, nil,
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

	repo := CreateReceipt(db)
	entity, err := repo.Find(receiptID)

	require.NoError(t, err)
	require.NotNil(t, entity)
	assert.Equal(t, receiptID, entity.ID)
	assert.Equal(t, "kgg6_dialer_parts_invoice.png", entity.FileName)
	assert.Equal(t, carterID, entity.CreatedByID)
	require.NotNil(t, entity.CreatedBy)
	assert.Equal(t, carterID, entity.CreatedBy.ID)
	assert.Equal(t, "samantha.carter@sgc.example.com", entity.CreatedBy.Email)
	assert.Equal(t, "Samantha", entity.CreatedBy.Name)
	assert.Equal(t, "Carter", entity.CreatedBy.Surname)
	require.NotNil(t, entity.CreatedBy.Position)
	assert.Equal(t, "Major", *entity.CreatedBy.Position)
	assert.Equal(t, user.RoleAdmin, entity.CreatedBy.Role)
	require.Len(t, conn.queries, 1)
	assert.Contains(t, conn.queries[0], "JOIN users AS u ON u.id = r.created_by")
	assert.Contains(t, conn.queries[0], "WHERE r.id = ? AND r.deleted_at IS NULL")
}

func TestRepositoryFindMany(t *testing.T) {
	receipt1ID := uuid.MustParse("a0000000-0000-4000-8000-000000000009")
	receipt2ID := uuid.MustParse("a0000000-0000-4000-8000-00000000000a")
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	tealcID := uuid.MustParse("aff84550-b21f-11ee-8ac0-5ab75f0c1cab")
	now := time.Date(2026, 12, 5, 18, 0, 0, 0, time.UTC)

	tests := []struct {
		name          string
		request       *api.Request
		expectedOrder string
		expectSearch  bool
	}{
		{
			name: "Filters by search, sorts by requested field, and hydrates creators",
			request: &api.Request{
				Page:   1,
				Limit:  25,
				Search: "invoice",
				Sort:   "file_name",
				Order:  "asc",
			},
			expectedOrder: "ORDER BY r.file_name asc",
			expectSearch:  true,
		},
		{
			name: "Defaults sort to r.created_at desc when sort is unset",
			request: &api.Request{
				Page:  1,
				Limit: 25,
			},
			expectedOrder: "ORDER BY r.created_at desc",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			conn := &stubConn{
				queryResps: []stubQueryResponse{
					{
						columns: receiptUserColumns,
						rows: [][]driver.Value{
							{
								receipt1ID.String(), "receipts/2026/03/kgg6_dialer_parts_invoice.png",
								"kgg6_dialer_parts_invoice.png", "image/png", ProcessorOCR,
								nil, int64(StatusPending), nil, nil,
								carterID.String(), now, nil, nil,
								carterID.String(), "samantha.carter@sgc.example.com", "Samantha", "Carter", "Major", int64(user.RoleAdmin),
								now, nil,
							},
							{
								receipt2ID.String(), "receipts/2026/03/iris_blade_second_replacement.pdf",
								"iris_blade_second_replacement.pdf", "application/pdf", ProcessorAI,
								nil, int64(StatusProcessing), nil, nil,
								tealcID.String(), now, nil, nil,
								tealcID.String(), "tealc.of.chulak@sgc.example.com", "Teal'c", "Chulak", "First Prime", int64(user.RoleDefault),
								now, nil,
							},
						},
					},
					{
						columns: []string{"COUNT(r.id)"},
						rows:    [][]driver.Value{{int64(2)}},
					},
				},
			}
			db := sqlx.NewDb(sql.OpenDB(&stubConnector{conn: conn}), "mysql")
			t.Cleanup(func() { _ = db.Close() })

			repo := CreateReceipt(db)
			entities, count, err := repo.FindMany(tt.request)

			require.NoError(t, err)
			assert.Equal(t, 2, count)
			require.NotNil(t, entities)
			require.Len(t, *entities, 2)

			first := (*entities)[0]
			second := (*entities)[1]
			require.NotNil(t, first.CreatedBy)
			require.NotNil(t, second.CreatedBy)
			assert.Equal(t, carterID, first.CreatedBy.ID)
			assert.Equal(t, "Samantha", first.CreatedBy.Name)
			assert.Equal(t, tealcID, second.CreatedBy.ID)
			assert.Equal(t, "Teal'c", second.CreatedBy.Name)

			require.Len(t, conn.queries, 2)
			assert.Contains(t, conn.queries[0], "JOIN users AS u ON u.id = r.created_by")
			assert.Contains(t, conn.queries[0], "r.deleted_at IS NULL")
			assert.Contains(t, conn.queries[0], tt.expectedOrder)
			if tt.expectSearch {
				assert.Contains(t, conn.queries[0], "r.file_name LIKE ?")
			}
			assert.Contains(t, conn.queries[1], "SELECT COUNT(r.id) FROM receipts AS r")
			assert.NotContains(t, conn.queries[1], "ORDER BY")
		})
	}
}

func TestRepositoryCreate(t *testing.T) {
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	presetID := uuid.MustParse("a0000000-0000-4000-8000-000000000009")
	now := time.Date(2026, 12, 5, 18, 0, 0, 0, time.UTC)

	tests := []struct {
		name              string
		entity            *Receipt
		expectedProcessor string
		execErr           error
		findErr           error
		expectErr         bool
	}{
		{
			name: "Persists receipt with pre-assigned UUID, AI processor, and hydrates creator",
			entity: &Receipt{
				ID:          presetID,
				FilePath:    "receipts/2026/03/a0000000-0000-4000-8000-000000000009.png",
				FileName:    "kgg6_dialer_parts_invoice.png",
				MimeType:    "image/png",
				Processor:   ProcessorAI,
				Status:      StatusPending,
				CreatedByID: carterID,
			},
			expectedProcessor: ProcessorAI,
		},
		{
			name: "Generates UUID, CreatedAt, defaults processor to OCR, and hydrates creator",
			entity: &Receipt{
				FilePath:    "receipts/2026/03/iris_blade_replacement.pdf",
				FileName:    "iris_blade_replacement.pdf",
				MimeType:    "application/pdf",
				Status:      StatusPending,
				CreatedByID: carterID,
			},
			expectedProcessor: ProcessorOCR,
		},
		{
			name: "Returns database error on insert failure",
			entity: &Receipt{
				ID:          presetID,
				FilePath:    "receipts/2026/03/failed.jpg",
				FileName:    "failed.jpg",
				MimeType:    "image/jpeg",
				Processor:   ProcessorOCR,
				Status:      StatusPending,
				CreatedByID: carterID,
			},
			expectedProcessor: ProcessorOCR,
			execErr:           errors.New("database insert error"),
			expectErr:         true,
		},
		{
			name: "Returns database error when reload after insert fails",
			entity: &Receipt{
				ID:          presetID,
				FilePath:    "receipts/2026/03/reload_failed.jpg",
				FileName:    "reload_failed.jpg",
				MimeType:    "image/jpeg",
				Processor:   ProcessorOCR,
				Status:      StatusPending,
				CreatedByID: carterID,
			},
			expectedProcessor: ProcessorOCR,
			findErr:           errors.New("failed to reload receipt"),
			expectErr:         true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hydratedID := tt.entity.ID
			if hydratedID == uuid.Nil {
				hydratedID = presetID
			}
			conn := &stubConn{
				execErr: tt.execErr,
				queryResps: []stubQueryResponse{
					{
						columns: receiptUserColumns,
						rows: [][]driver.Value{
							{
								hydratedID.String(), tt.entity.FilePath, tt.entity.FileName,
								tt.entity.MimeType, tt.expectedProcessor, nil, int64(tt.entity.Status),
								nil, nil, carterID.String(), now, nil, nil,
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

			repo := CreateReceipt(db)
			err := repo.Create(tt.entity)

			if tt.expectErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.NotEqual(t, uuid.Nil, tt.entity.ID)
			assert.False(t, tt.entity.CreatedAt.IsZero())
			assert.Equal(t, tt.expectedProcessor, tt.entity.Processor)
			assert.Equal(t, carterID, tt.entity.CreatedByID)
			require.NotNil(t, tt.entity.CreatedBy)
			assert.Equal(t, carterID, tt.entity.CreatedBy.ID)
			assert.Equal(t, "samantha.carter@sgc.example.com", tt.entity.CreatedBy.Email)
			assert.Contains(t, conn.lastQuery, "INSERT INTO receipts (id, file_path, file_name, mime_type, processor, raw_data, status, error, processed_at, created_by, created_at)")
			require.Len(t, conn.lastArgs, 11)
			assert.Equal(t, tt.entity.FilePath, conn.lastArgs[1].Value)
			assert.Equal(t, tt.entity.FileName, conn.lastArgs[2].Value)
			assert.Equal(t, tt.entity.MimeType, conn.lastArgs[3].Value)
			assert.Equal(t, tt.expectedProcessor, conn.lastArgs[4].Value)
			assert.Equal(t, carterID.String(), conn.lastArgs[9].Value)
			require.Len(t, conn.queries, 1)
			assert.Contains(t, conn.queries[0], "JOIN users AS u ON u.id = r.created_by")
		})
	}
}

func TestRepositoryUpdate(t *testing.T) {
	receiptID := uuid.MustParse("a0000000-0000-4000-8000-000000000009")
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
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
			name: "Updates receipt status, raw_data, and processed_at with hydrated creator",
			entity: &Receipt{
				ID:          receiptID,
				FilePath:    "receipts/2026/03/kgg6_dialer_parts_invoice.png",
				FileName:    "kgg6_dialer_parts_invoice.png",
				MimeType:    "image/png",
				Processor:   ProcessorAI,
				RawData:     &extracted,
				Status:      StatusDone,
				ProcessedAt: &now,
				CreatedByID: carterID,
				CreatedBy: &user.User{
					ID:      carterID,
					Email:   "samantha.carter@sgc.example.com",
					Name:    "Samantha",
					Surname: "Carter",
				},
				UpdatedAt: &now,
			},
		},
		{
			name: "Records failure status and error message",
			entity: &Receipt{
				ID:          receiptID,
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
				ID:        receiptID,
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
				ID:        receiptID,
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
