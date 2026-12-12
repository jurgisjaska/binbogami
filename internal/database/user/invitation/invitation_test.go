package invitation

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

var invitationColumns = []string{
	"id",
	"email",
	"role",
	"created_by",
	"user_id",
	"created_at",
	"opened_at",
	"deleted_at",
	"expired_at",
}

func TestInvitationStruct(t *testing.T) {
	id := uuid.New()
	createdBy := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab") // Jack O'Neill
	userID := uuid.MustParse("7c8f9a0b-1234-4567-8901-abcdef123456")    // Janet Fraiser
	role := 4
	now := time.Now()
	expired := time.Date(2028, 1, 1, 1, 1, 1, 0, time.UTC)

	tests := []struct {
		name       string
		invitation *Invitation
	}{
		{
			name: "Pending Invitation with null role and user",
			invitation: &Invitation{
				ID:        &id,
				Email:     "george.hammond@sgc.example.com",
				Role:      nil,
				CreatedBy: &createdBy,
				UserID:    nil,
				CreatedAt: now,
				OpenedAt:  nil,
				DeletedAt: nil,
				ExpiredAt: expired,
			},
		},
		{
			name: "Accepted Invitation with role and accepted user ID",
			invitation: &Invitation{
				ID:        &id,
				Email:     "janet.fraiser@sgc.example.com",
				Role:      &role,
				CreatedBy: &createdBy,
				UserID:    &userID,
				CreatedAt: now,
				OpenedAt:  &now,
				DeletedAt: &now,
				ExpiredAt: expired,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.NotNil(t, tt.invitation.ID)
			assert.NotEmpty(t, tt.invitation.Email)
			assert.Equal(t, &createdBy, tt.invitation.CreatedBy)
			assert.True(t, tt.invitation.ExpiredAt.Year() >= 2028)
		})
	}
}

func TestRepositoryCreate(t *testing.T) {
	invID := uuid.MustParse("a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11")
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 2, 5, 13, 12, 16, 0, time.UTC)
	expires := now.Add(DefaultInvitationDuration * time.Hour)
	roleBilling := 3

	tests := []struct {
		name      string
		inv       *Invitation
		execErr   error
		expectErr bool
	}{
		{
			name: "Persists invitation with role",
			inv: &Invitation{
				ID:        &invID,
				Email:     "walter.harriman@sgc.example.com",
				Role:      &roleBilling,
				CreatedBy: &jackID,
				CreatedAt: now,
				ExpiredAt: expires,
			},
		},
		{
			name: "Returns database error",
			inv: &Invitation{
				ID:        &invID,
				Email:     "george.hammond@sgc.example.com",
				CreatedBy: &jackID,
				CreatedAt: now,
				ExpiredAt: expires,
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

			repo := CreateInvitation(db)
			err := repo.Create(tt.inv)

			if tt.expectErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			assert.Contains(t, conn.lastQuery, "INSERT INTO invitations (id, email, role, created_by, created_at, expired_at)")
			require.Len(t, conn.lastArgs, 6)
			assert.Equal(t, tt.inv.Email, conn.lastArgs[1].Value)
		})
	}
}

func TestRepositoryFindActiveByEmail(t *testing.T) {
	invID := uuid.MustParse("a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11")
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 2, 5, 13, 12, 16, 0, time.UTC)
	expires := now.Add(24 * time.Hour)

	tests := []struct {
		name      string
		queryResp stubQueryResponse
		expectErr bool
	}{
		{
			name: "Finds active invitation by email",
			queryResp: stubQueryResponse{
				columns: invitationColumns,
				rows: [][]driver.Value{
					{
						invID.String(), "george.hammond@sgc.example.com", int64(2), jackID.String(), nil,
						now, nil, nil, expires,
					},
				},
			},
		},
		{
			name: "Returns error when no active invitation exists",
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

			repo := CreateInvitation(db)
			entity, err := repo.FindActiveByEmail("george.hammond@sgc.example.com")

			if tt.expectErr {
				require.Error(t, err)
				assert.Nil(t, entity)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, entity)
			assert.Equal(t, "george.hammond@sgc.example.com", entity.Email)
			require.NotNil(t, entity.Role)
			assert.Equal(t, 2, *entity.Role)
			require.Len(t, conn.queries, 1)
			assert.Contains(t, conn.queries[0], "deleted_at IS NULL AND user_id IS NULL AND expired_at > CURRENT_TIMESTAMP()")
		})
	}
}

func TestRepositoryFindMany(t *testing.T) {
	invID := uuid.MustParse("a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11")
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	now := time.Date(2026, 2, 5, 13, 12, 16, 0, time.UTC)
	expires := now.Add(24 * time.Hour)

	tests := []struct {
		name           string
		request        *api.Request
		status         string
		queryResps     []stubQueryResponse
		expectErr      bool
		expectedCount  int
		expectedLen    int
		expectQueryHas []string
		expectQueryNot []string
		expectArgsLen  int
	}{
		{
			name: "Default status lists all invitations ordered by created_at desc",
			request: &api.Request{
				Page:  1,
				Limit: 25,
				Order: "asc",
			},
			status: "",
			queryResps: []stubQueryResponse{
				{
					columns: invitationColumns,
					rows: [][]driver.Value{
						{invID.String(), "george.hammond@sgc.example.com", int64(1), jackID.String(), nil, now, nil, nil, expires},
					},
				},
				{
					columns: []string{"COUNT(id)"},
					rows:    [][]driver.Value{{int64(1)}},
				},
			},
			expectedCount:  1,
			expectedLen:    1,
			expectQueryHas: []string{"SELECT * FROM invitations ORDER BY created_at desc LIMIT 25 OFFSET 0"},
			expectQueryNot: []string{"WHERE"},
			expectArgsLen:  0,
		},
		{
			name: "Pending status with email search and sort",
			request: &api.Request{
				Page:   2,
				Limit:  10,
				Search: "hammond",
				Sort:   "email",
				Order:  "asc",
			},
			status: StatusPending,
			queryResps: []stubQueryResponse{
				{
					columns: invitationColumns,
					rows: [][]driver.Value{
						{invID.String(), "george.hammond@sgc.example.com", int64(2), jackID.String(), nil, now, nil, nil, expires},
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
				"deleted_at IS NULL AND user_id IS NULL AND expired_at > CURRENT_TIMESTAMP()",
				"email LIKE ?",
				"ORDER BY email asc",
				"LIMIT 10 OFFSET 10",
			},
			expectArgsLen: 1,
		},
		{
			name: "Accepted status filters by non-null user_id",
			request: &api.Request{
				Page:  1,
				Limit: 25,
				Order: "asc",
			},
			status: StatusAccepted,
			queryResps: []stubQueryResponse{
				{columns: invitationColumns, rows: [][]driver.Value{}},
				{columns: []string{"COUNT(id)"}, rows: [][]driver.Value{{int64(0)}}},
			},
			expectedCount:  0,
			expectedLen:    0,
			expectQueryHas: []string{"user_id IS NOT NULL"},
		},
		{
			name: "Expired status filters by expired_at",
			request: &api.Request{
				Page:  1,
				Limit: 25,
				Order: "asc",
			},
			status: StatusExpired,
			queryResps: []stubQueryResponse{
				{columns: invitationColumns, rows: [][]driver.Value{}},
				{columns: []string{"COUNT(id)"}, rows: [][]driver.Value{{int64(0)}}},
			},
			expectedCount:  0,
			expectedLen:    0,
			expectQueryHas: []string{"deleted_at IS NULL AND user_id IS NULL AND expired_at <= CURRENT_TIMESTAMP()"},
		},
		{
			name: "Revoked status filters by deleted_at not null and user_id null",
			request: &api.Request{
				Page:  1,
				Limit: 25,
				Order: "asc",
			},
			status: StatusRevoked,
			queryResps: []stubQueryResponse{
				{columns: invitationColumns, rows: [][]driver.Value{}},
				{columns: []string{"COUNT(id)"}, rows: [][]driver.Value{{int64(0)}}},
			},
			expectedCount:  0,
			expectedLen:    0,
			expectQueryHas: []string{"deleted_at IS NOT NULL AND user_id IS NULL"},
		},
		{
			name: "Disallowed sort column falls back to created_at desc",
			request: &api.Request{
				Page:  1,
				Limit: 25,
				Sort:  "deleted_at",
				Order: "asc",
			},
			status: StatusAny,
			queryResps: []stubQueryResponse{
				{columns: invitationColumns, rows: [][]driver.Value{}},
				{columns: []string{"COUNT(id)"}, rows: [][]driver.Value{{int64(0)}}},
			},
			expectedCount:  0,
			expectedLen:    0,
			expectQueryHas: []string{"ORDER BY created_at desc"},
		},
		{
			name: "Returns error when select fails",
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
			name: "Returns error when count fails",
			request: &api.Request{
				Page:  1,
				Limit: 25,
				Order: "asc",
			},
			queryResps: []stubQueryResponse{
				{columns: invitationColumns, rows: [][]driver.Value{}},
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

			repo := CreateInvitation(db)
			entities, count, err := repo.FindMany(tt.request, tt.status)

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
			assert.Contains(t, conn.queries[1], "SELECT COUNT(id) FROM invitations")
		})
	}
}
