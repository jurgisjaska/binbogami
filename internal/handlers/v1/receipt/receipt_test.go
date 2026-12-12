package receipt

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jurgisjaska/binbogami/internal/api"
	receiptdb "github.com/jurgisjaska/binbogami/internal/database/receipt"
	"github.com/jurgisjaska/binbogami/internal/database/user"
	v1 "github.com/jurgisjaska/binbogami/internal/handlers/v1"
	"github.com/jurgisjaska/binbogami/internal/service/storage"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockReceiptRepository struct {
	receipts       map[uuid.UUID]*receiptdb.Receipt
	failOnFind     bool
	failOnFindMany bool
	failOnCreate   bool
	failOnUpdate   bool
	lastCreated    *receiptdb.Receipt
	lastUpdated    *receiptdb.Receipt
}

func (m *mockReceiptRepository) Find(id uuid.UUID) (*receiptdb.Receipt, error) {
	if m.failOnFind {
		return nil, errors.New("database error finding receipt")
	}
	r, ok := m.receipts[id]
	if !ok || r.DeletedAt != nil {
		return nil, errors.New("receipt not found")
	}
	return r, nil
}

func (m *mockReceiptRepository) FindMany(_ *api.Request) (*receiptdb.Receipts, int, error) {
	if m.failOnFindMany {
		return nil, 0, errors.New("database error finding receipts")
	}
	var res receiptdb.Receipts
	for _, r := range m.receipts {
		if r.DeletedAt != nil {
			continue
		}
		res = append(res, *r)
	}
	return &res, len(res), nil
}

func (m *mockReceiptRepository) Create(r *receiptdb.Receipt) error {
	if m.failOnCreate {
		return errors.New("database error creating receipt")
	}
	if m.receipts == nil {
		m.receipts = map[uuid.UUID]*receiptdb.Receipt{}
	}
	if r.CreatedBy == nil && r.CreatedByID != uuid.Nil {
		carterPos := "Major"
		r.CreatedBy = &user.User{
			ID:       r.CreatedByID,
			Email:    "samantha.carter@sgc.example.com",
			Name:     "Samantha",
			Surname:  "Carter",
			Position: &carterPos,
			Role:     user.RoleAdmin,
		}
	}
	copyEntity := *r
	m.receipts[r.ID] = &copyEntity
	m.lastCreated = &copyEntity
	return nil
}

func (m *mockReceiptRepository) Update(r *receiptdb.Receipt) error {
	if m.failOnUpdate {
		return errors.New("database error updating receipt")
	}
	if m.receipts == nil {
		m.receipts = map[uuid.UUID]*receiptdb.Receipt{}
	}
	copyEntity := *r
	m.receipts[r.ID] = &copyEntity
	m.lastUpdated = &copyEntity
	return nil
}

type mockStorage struct {
	uploadErr       error
	openErr         error
	deleteErr       error
	openBody        []byte
	openContentType string
	lastUploadKey   string
	lastOpenKey     string
	lastContentType string
	lastUploadBody  []byte
	deletedKeys     []string
}

func (m *mockStorage) Upload(_ context.Context, key string, body io.Reader, contentType string) (string, error) {
	m.lastUploadKey = key
	m.lastContentType = contentType
	if body != nil {
		b, _ := io.ReadAll(body)
		m.lastUploadBody = b
	}
	if m.uploadErr != nil {
		return "", m.uploadErr
	}
	return key, nil
}

func (m *mockStorage) Download(_ context.Context, _ string) ([]byte, error) {
	return m.lastUploadBody, nil
}

func (m *mockStorage) Open(_ context.Context, key string) (*storage.Object, error) {
	m.lastOpenKey = key
	if m.openErr != nil {
		return nil, m.openErr
	}
	body := m.openBody
	if body == nil {
		body = m.lastUploadBody
	}
	return &storage.Object{
		Body:          io.NopCloser(bytes.NewReader(body)),
		ContentType:   m.openContentType,
		ContentLength: int64(len(body)),
	}, nil
}

func (m *mockStorage) Delete(_ context.Context, key string) error {
	m.deletedKeys = append(m.deletedKeys, key)
	return m.deleteErr
}

type mockEnqueuer struct {
	enqueueErr    error
	lastReceiptID uuid.UUID
	enqueueCalls  int
	ocrCalls      int
	aiCalls       int
}

func (m *mockEnqueuer) EnqueueOCR(_ context.Context, receiptID uuid.UUID) error {
	m.enqueueCalls++
	m.ocrCalls++
	m.lastReceiptID = receiptID
	return m.enqueueErr
}

func (m *mockEnqueuer) EnqueueAI(_ context.Context, receiptID uuid.UUID) error {
	m.enqueueCalls++
	m.aiCalls++
	m.lastReceiptID = receiptID
	return m.enqueueErr
}

func (m *mockEnqueuer) Close() error { return nil }

func withReceiptAuthUser(userID uuid.UUID) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			v1.SetActiveUser(c, &user.User{ID: userID})
			return next(c)
		}
	}
}

func createReceiptTestFixtures() map[uuid.UUID]*receiptdb.Receipt {
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	tealcID := uuid.MustParse("aff84550-b21f-11ee-8ac0-5ab75f0c1cab")
	now := time.Now()
	carterPos := "Major"
	carter := &user.User{
		ID:        carterID,
		Email:     "samantha.carter@sgc.example.com",
		Name:      "Samantha",
		Surname:   "Carter",
		Position:  &carterPos,
		Role:      user.RoleAdmin,
		CreatedAt: now,
	}
	tealc := &user.User{
		ID:        tealcID,
		Email:     "tealc.of.chulak@sgc.example.com",
		Name:      "Teal'c",
		Surname:   "Chulak",
		Role:      user.RoleDefault,
		CreatedAt: now,
	}
	id1 := uuid.MustParse("a0000000-0000-4000-8000-000000000009")
	id2 := uuid.MustParse("a0000000-0000-4000-8000-00000000000a")
	deletedID := uuid.MustParse("a0000000-0000-4000-8000-00000000000f")

	return map[uuid.UUID]*receiptdb.Receipt{
		id1: {
			ID:          id1,
			FilePath:    "receipts/2026/03/kgg6_dialer_parts_invoice.png",
			FileName:    "kgg6_dialer_parts_invoice.png",
			MimeType:    "image/png",
			Processor:   receiptdb.ProcessorOCR,
			Status:      receiptdb.StatusPending,
			CreatedByID: carterID,
			CreatedBy:   carter,
			CreatedAt:   now,
		},
		id2: {
			ID:          id2,
			FilePath:    "receipts/2026/03/iris_blade_second_replacement.pdf",
			FileName:    "iris_blade_second_replacement.pdf",
			MimeType:    "application/pdf",
			Processor:   receiptdb.ProcessorAI,
			Status:      receiptdb.StatusProcessing,
			CreatedByID: tealcID,
			CreatedBy:   tealc,
			CreatedAt:   now,
		},
		deletedID: {
			ID:          deletedID,
			FilePath:    "receipts/2026/01/archived_nid_invoice.jpg",
			FileName:    "archived_nid_invoice.jpg",
			MimeType:    "image/jpeg",
			Processor:   receiptdb.ProcessorOCR,
			Status:      receiptdb.StatusDone,
			CreatedByID: carterID,
			CreatedBy:   carter,
			CreatedAt:   now,
			DeletedAt:   &now,
		},
	}
}

func buildMultipartRequest(t *testing.T, targetURL, fieldName, fileName string, content []byte, formFields map[string]string) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if fieldName != "" {
		part, err := writer.CreateFormFile(fieldName, fileName)
		require.NoError(t, err)
		_, err = part.Write(content)
		require.NoError(t, err)
	}
	for k, v := range formFields {
		require.NoError(t, writer.WriteField(k, v))
	}
	require.NoError(t, writer.Close())

	if targetURL == "" {
		targetURL = "/v1/receipts"
	}
	req := httptest.NewRequest(http.MethodPost, targetURL, &buf)
	req.Header.Set(echo.HeaderContentType, writer.FormDataContentType())
	return req
}

// minimal valid magic byte payloads recognized by http.DetectContentType
var (
	samplePNG  = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0x00, 0x00, 0x00, 0x0d}
	sampleJPEG = []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01}
	samplePDF  = []byte("%PDF-1.7\n1 0 obj\n<< /Type /Catalog >>\nendobj\n%%EOF\n")
)

func TestReceiptIndex(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)

	tests := []struct {
		name           string
		mockRepo       *mockReceiptRepository
		expectedStatus int
		expectInBody   []string
		notInBody      []string
	}{
		{
			name:           "Returns active receipts with hydrated creators",
			mockRepo:       &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody: []string{
				"kgg6_dialer_parts_invoice.png",
				"iris_blade_second_replacement.pdf",
				`"created_by":{"id":"1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab"`,
				`"email":"samantha.carter@sgc.example.com"`,
				`"email":"tealc.of.chulak@sgc.example.com"`,
			},
			notInBody: []string{"archived_nid_invoice.jpg"},
		},
		{
			name:           "Database error returns 500",
			mockRepo:       &mockReceiptRepository{failOnFindMany: true},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to find receipts"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			h := &Receipt{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			g.GET("/receipts", h.index)

			req := httptest.NewRequest(http.MethodGet, "/v1/receipts", nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			for _, exp := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), exp)
			}
			for _, notExp := range tt.notInBody {
				assert.NotContains(t, rec.Body.String(), notExp)
			}
		})
	}
}

func TestReceiptShow(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)

	tests := []struct {
		name           string
		targetURL      string
		mockRepo       *mockReceiptRepository
		expectedStatus int
		expectInBody   []string
	}{
		{
			name:           "Shows existing active receipt with hydrated creator",
			targetURL:      "/v1/receipts/a0000000-0000-4000-8000-000000000009",
			mockRepo:       &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody: []string{
				"a0000000-0000-4000-8000-000000000009",
				"kgg6_dialer_parts_invoice.png",
				`"created_by":{"id":"1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab"`,
				`"email":"samantha.carter@sgc.example.com"`,
			},
		},
		{
			name:           "Invalid UUID returns 400",
			targetURL:      "/v1/receipts/not-a-uuid",
			mockRepo:       &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect receipt"},
		},
		{
			name:           "Deleted receipt returns 404",
			targetURL:      "/v1/receipts/a0000000-0000-4000-8000-00000000000f",
			mockRepo:       &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"receipt not found"},
		},
		{
			name:           "Missing receipt returns 404",
			targetURL:      "/v1/receipts/00000000-0000-0000-0000-000000000000",
			mockRepo:       &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"receipt not found"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			h := &Receipt{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			g.GET("/receipts/:id", h.show)

			req := httptest.NewRequest(http.MethodGet, tt.targetURL, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			for _, exp := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), exp)
			}
		})
	}
}

func TestReceiptFile(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	pngID := "a0000000-0000-4000-8000-000000000009"
	pdfID := "a0000000-0000-4000-8000-00000000000a"
	deletedID := "a0000000-0000-4000-8000-00000000000f"

	tests := []struct {
		name               string
		targetURL          string
		mockRepo           *mockReceiptRepository
		mockStore          storage.Storage
		expectedStatus     int
		expectedBody       []byte
		expectedType       string
		expectedDispo      string
		expectedOpenKey    string
		expectErrorContain string
	}{
		{
			name:            "Streams PNG receipt inline with security and cache headers",
			targetURL:       "/v1/receipts/" + pngID + "/file",
			mockRepo:        &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			mockStore:       &mockStorage{openBody: samplePNG, openContentType: "image/png"},
			expectedStatus:  http.StatusOK,
			expectedBody:    samplePNG,
			expectedType:    "image/png",
			expectedDispo:   "inline; filename=kgg6_dialer_parts_invoice.png",
			expectedOpenKey: "receipts/2026/03/kgg6_dialer_parts_invoice.png",
		},
		{
			name:            "Streams PDF receipt as attachment when download=true",
			targetURL:       "/v1/receipts/" + pdfID + "/file?download=true",
			mockRepo:        &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			mockStore:       &mockStorage{openBody: samplePDF, openContentType: "application/pdf"},
			expectedStatus:  http.StatusOK,
			expectedBody:    samplePDF,
			expectedType:    "application/pdf",
			expectedDispo:   "attachment; filename=iris_blade_second_replacement.pdf",
			expectedOpenKey: "receipts/2026/03/iris_blade_second_replacement.pdf",
		},
		{
			name:            "Streams PDF receipt as attachment when download=1",
			targetURL:       "/v1/receipts/" + pdfID + "/file?download=1",
			mockRepo:        &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			mockStore:       &mockStorage{openBody: samplePDF},
			expectedStatus:  http.StatusOK,
			expectedBody:    samplePDF,
			expectedType:    "application/pdf",
			expectedDispo:   "attachment; filename=iris_blade_second_replacement.pdf",
			expectedOpenKey: "receipts/2026/03/iris_blade_second_replacement.pdf",
		},
		{
			name:               "Invalid UUID returns 400",
			targetURL:          "/v1/receipts/not-a-uuid/file",
			mockRepo:           &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			mockStore:          &mockStorage{},
			expectedStatus:     http.StatusBadRequest,
			expectErrorContain: "incorrect receipt",
		},
		{
			name:               "Deleted receipt returns 404",
			targetURL:          "/v1/receipts/" + deletedID + "/file",
			mockRepo:           &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			mockStore:          &mockStorage{},
			expectedStatus:     http.StatusNotFound,
			expectErrorContain: "receipt not found",
		},
		{
			name:               "Missing receipt returns 404",
			targetURL:          "/v1/receipts/00000000-0000-0000-0000-000000000000/file",
			mockRepo:           &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			mockStore:          &mockStorage{},
			expectedStatus:     http.StatusNotFound,
			expectErrorContain: "receipt not found",
		},
		{
			name:               "Missing object in storage returns 404",
			targetURL:          "/v1/receipts/" + pngID + "/file",
			mockRepo:           &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			mockStore:          &mockStorage{openErr: storage.ErrNotFound},
			expectedStatus:     http.StatusNotFound,
			expectErrorContain: "receipt file not found",
		},
		{
			name:               "Storage failure returns 500",
			targetURL:          "/v1/receipts/" + pngID + "/file",
			mockRepo:           &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			mockStore:          &mockStorage{openErr: errors.New("seaweedfs offline")},
			expectedStatus:     http.StatusInternalServerError,
			expectErrorContain: "failed to retrieve receipt file",
		},
		{
			name:               "Nil storage returns 500",
			targetURL:          "/v1/receipts/" + pngID + "/file",
			mockRepo:           &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			mockStore:          nil,
			expectedStatus:     http.StatusInternalServerError,
			expectErrorContain: "failed to retrieve receipt file",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			h := &Receipt{
				echo:       g,
				repository: tt.mockRepo,
				storage:    tt.mockStore,
				auditlog:   logger,
			}
			g.GET("/receipts/:id/file", h.file)

			req := httptest.NewRequest(http.MethodGet, tt.targetURL, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			if tt.expectErrorContain != "" {
				assert.Contains(t, rec.Body.String(), tt.expectErrorContain)
				return
			}

			assert.Equal(t, tt.expectedBody, rec.Body.Bytes())
			assert.Equal(t, tt.expectedType, rec.Header().Get(echo.HeaderContentType))
			assert.Equal(t, tt.expectedDispo, rec.Header().Get(echo.HeaderContentDisposition))
			assert.Equal(t, "nosniff", rec.Header().Get(echo.HeaderXContentTypeOptions))
			assert.Equal(t, "private, max-age=3600", rec.Header().Get(echo.HeaderCacheControl))
			assert.Equal(t, len(tt.expectedBody), rec.Body.Len())
			if ms, ok := tt.mockStore.(*mockStorage); ok {
				assert.Equal(t, tt.expectedOpenKey, ms.lastOpenKey)
			}
		})
	}
}

func TestReceiptCreate(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")

	tests := []struct {
		name           string
		authUserID     *uuid.UUID
		targetURL      string
		fieldName      string
		fileName       string
		content        []byte
		formFields     map[string]string
		maxBytes       int64
		mockRepo       *mockReceiptRepository
		mockStore      *mockStorage
		mockQueue      *mockEnqueuer
		expectedStatus int
		expectInBody   []string
		verify         func(t *testing.T, repo *mockReceiptRepository, store *mockStorage, q *mockEnqueuer)
	}{
		{
			name:           "Uploads PNG receipt image and enqueues OCR event by default",
			authUserID:     &carterID,
			fieldName:      "file",
			fileName:       "sg1_expense_report.png",
			content:        samplePNG,
			mockRepo:       &mockReceiptRepository{},
			mockStore:      &mockStorage{},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusOK,
			expectInBody: []string{
				"sg1_expense_report.png",
				"image/png",
				`"created_by":{"id":"` + carterID.String() + `"`,
				`"email":"samantha.carter@sgc.example.com"`,
			},
			verify: func(t *testing.T, repo *mockReceiptRepository, store *mockStorage, q *mockEnqueuer) {
				require.NotNil(t, repo.lastCreated)
				assert.Equal(t, carterID, repo.lastCreated.CreatedByID)
				require.NotNil(t, repo.lastCreated.CreatedBy)
				assert.Equal(t, carterID, repo.lastCreated.CreatedBy.ID)
				assert.Equal(t, receiptdb.ProcessorOCR, repo.lastCreated.Processor)
				assert.Equal(t, receiptdb.StatusPending, repo.lastCreated.Status)
				assert.Equal(t, "image/png", store.lastContentType)
				assert.True(t, strings.HasSuffix(store.lastUploadKey, ".png"))
				assert.Equal(t, 1, q.enqueueCalls)
				assert.Equal(t, 1, q.ocrCalls)
				assert.Equal(t, 0, q.aiCalls)
				assert.Equal(t, repo.lastCreated.ID, q.lastReceiptID)
			},
		},
		{
			name:           "Uploads PNG receipt image and enqueues AI event via form field",
			authUserID:     &carterID,
			fieldName:      "file",
			fileName:       "zpm_procurement_invoice.png",
			content:        samplePNG,
			formFields:     map[string]string{"processor": "ai"},
			mockRepo:       &mockReceiptRepository{},
			mockStore:      &mockStorage{},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"zpm_procurement_invoice.png", "image/png", `"processor":"ai"`, carterID.String()},
			verify: func(t *testing.T, repo *mockReceiptRepository, store *mockStorage, q *mockEnqueuer) {
				require.NotNil(t, repo.lastCreated)
				assert.Equal(t, receiptdb.ProcessorAI, repo.lastCreated.Processor)
				assert.Equal(t, receiptdb.StatusPending, repo.lastCreated.Status)
				assert.Equal(t, "image/png", store.lastContentType)
				assert.Equal(t, 1, q.enqueueCalls)
				assert.Equal(t, 0, q.ocrCalls)
				assert.Equal(t, 1, q.aiCalls)
				assert.Equal(t, repo.lastCreated.ID, q.lastReceiptID)
			},
		},
		{
			name:           "Uploads PDF receipt and enqueues AI event via query param",
			authUserID:     &carterID,
			targetURL:      "/v1/receipts?processor=AI",
			fieldName:      "file",
			fileName:       "atlantis_expedition_budget.pdf",
			content:        samplePDF,
			mockRepo:       &mockReceiptRepository{},
			mockStore:      &mockStorage{},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"atlantis_expedition_budget.pdf", "application/pdf"},
			verify: func(t *testing.T, repo *mockReceiptRepository, store *mockStorage, q *mockEnqueuer) {
				require.NotNil(t, repo.lastCreated)
				assert.Equal(t, "application/pdf", store.lastContentType)
				assert.Equal(t, 1, q.enqueueCalls)
				assert.Equal(t, 0, q.ocrCalls)
				assert.Equal(t, 1, q.aiCalls)
				assert.Equal(t, repo.lastCreated.ID, q.lastReceiptID)
			},
		},
		{
			name:           "Form field processor takes precedence over query parameter",
			authUserID:     &carterID,
			targetURL:      "/v1/receipts?processor=ocr",
			fieldName:      "file",
			fileName:       "prometheus_refit_receipt.jpg",
			content:        sampleJPEG,
			formFields:     map[string]string{"processor": " ai "},
			mockRepo:       &mockReceiptRepository{},
			mockStore:      &mockStorage{},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"prometheus_refit_receipt.jpg", "image/jpeg"},
			verify: func(t *testing.T, repo *mockReceiptRepository, _ *mockStorage, q *mockEnqueuer) {
				require.NotNil(t, repo.lastCreated)
				assert.Equal(t, 1, q.enqueueCalls)
				assert.Equal(t, 0, q.ocrCalls)
				assert.Equal(t, 1, q.aiCalls)
			},
		},
		{
			name:           "Explicit ocr processor enqueues OCR event",
			authUserID:     &carterID,
			fieldName:      "file",
			fileName:       "daedalus_requisition.png",
			content:        samplePNG,
			formFields:     map[string]string{"processor": "ocr"},
			mockRepo:       &mockReceiptRepository{},
			mockStore:      &mockStorage{},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"daedalus_requisition.png", "image/png"},
			verify: func(t *testing.T, repo *mockReceiptRepository, _ *mockStorage, q *mockEnqueuer) {
				require.NotNil(t, repo.lastCreated)
				assert.Equal(t, 1, q.enqueueCalls)
				assert.Equal(t, 1, q.ocrCalls)
				assert.Equal(t, 0, q.aiCalls)
			},
		},
		{
			name:           "Unsupported processor returns 422 without uploading or enqueuing",
			authUserID:     &carterID,
			fieldName:      "file",
			fileName:       "sg1_expense_report.png",
			content:        samplePNG,
			formFields:     map[string]string{"processor": "goauld"},
			mockRepo:       &mockReceiptRepository{},
			mockStore:      &mockStorage{},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"unsupported receipt processor"},
			verify: func(t *testing.T, repo *mockReceiptRepository, store *mockStorage, q *mockEnqueuer) {
				assert.Nil(t, repo.lastCreated)
				assert.Empty(t, store.lastUploadKey)
				assert.Equal(t, 0, q.enqueueCalls)
			},
		},
		{
			name:           "Uploads JPEG receipt image and enqueues OCR event",
			authUserID:     &carterID,
			fieldName:      "file",
			fileName:       "chulak_supply_receipt.jpg",
			content:        sampleJPEG,
			mockRepo:       &mockReceiptRepository{},
			mockStore:      &mockStorage{},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"chulak_supply_receipt.jpg", "image/jpeg"},
			verify: func(t *testing.T, repo *mockReceiptRepository, store *mockStorage, q *mockEnqueuer) {
				require.NotNil(t, repo.lastCreated)
				assert.Equal(t, "image/jpeg", store.lastContentType)
				assert.True(t, strings.HasSuffix(store.lastUploadKey, ".jpg"))
				assert.Equal(t, 1, q.enqueueCalls)
			},
		},
		{
			name:           "Uploads PDF receipt and enqueues OCR event",
			authUserID:     &carterID,
			fieldName:      "file",
			fileName:       "sg1_mission_report.pdf",
			content:        samplePDF,
			mockRepo:       &mockReceiptRepository{},
			mockStore:      &mockStorage{},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusOK,
			expectInBody:   []string{"sg1_mission_report.pdf", "application/pdf"},
			verify: func(t *testing.T, repo *mockReceiptRepository, store *mockStorage, q *mockEnqueuer) {
				require.NotNil(t, repo.lastCreated)
				assert.Equal(t, "application/pdf", store.lastContentType)
				assert.True(t, strings.HasSuffix(store.lastUploadKey, ".pdf"))
				assert.Equal(t, 1, q.enqueueCalls)
				assert.Equal(t, repo.lastCreated.ID, q.lastReceiptID)
			},
		},
		{
			name:           "Missing auth user returns 401",
			authUserID:     nil,
			fieldName:      "file",
			fileName:       "sg1_expense_report.png",
			content:        samplePNG,
			mockRepo:       &mockReceiptRepository{},
			mockStore:      &mockStorage{},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusUnauthorized,
			expectInBody:   []string{"invalid authentication token"},
		},
		{
			name:           "Missing file field returns 400",
			authUserID:     &carterID,
			fieldName:      "",
			mockRepo:       &mockReceiptRepository{},
			mockStore:      &mockStorage{},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"receipt file is required"},
		},
		{
			name:           "Empty file returns 422",
			authUserID:     &carterID,
			fieldName:      "file",
			fileName:       "empty.png",
			content:        []byte{},
			mockRepo:       &mockReceiptRepository{},
			mockStore:      &mockStorage{},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"receipt file is empty"},
		},
		{
			name:           "Unsupported file type returns 422",
			authUserID:     &carterID,
			fieldName:      "file",
			fileName:       "malicious.txt",
			content:        []byte("plain text not an image or pdf"),
			mockRepo:       &mockReceiptRepository{},
			mockStore:      &mockStorage{},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"unsupported receipt file type"},
			verify: func(t *testing.T, _ *mockReceiptRepository, store *mockStorage, q *mockEnqueuer) {
				assert.Empty(t, store.lastUploadKey)
				assert.Equal(t, 0, q.enqueueCalls)
			},
		},
		{
			name:           "Oversized file returns 413",
			authUserID:     &carterID,
			fieldName:      "file",
			fileName:       "huge_scan.pdf",
			content:        samplePDF,
			maxBytes:       8,
			mockRepo:       &mockReceiptRepository{},
			mockStore:      &mockStorage{},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusRequestEntityTooLarge,
			expectInBody:   []string{"exceeds maximum allowed size"},
		},
		{
			name:           "Storage upload failure returns 500 without creating DB record or enqueuing",
			authUserID:     &carterID,
			fieldName:      "file",
			fileName:       "sg1_expense_report.png",
			content:        samplePNG,
			mockRepo:       &mockReceiptRepository{},
			mockStore:      &mockStorage{uploadErr: errors.New("seaweedfs offline")},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to store receipt file"},
			verify: func(t *testing.T, repo *mockReceiptRepository, _ *mockStorage, q *mockEnqueuer) {
				assert.Nil(t, repo.lastCreated)
				assert.Equal(t, 0, q.enqueueCalls)
			},
		},
		{
			name:           "Database failure cleans up uploaded storage object and returns 500",
			authUserID:     &carterID,
			fieldName:      "file",
			fileName:       "sg1_expense_report.png",
			content:        samplePNG,
			mockRepo:       &mockReceiptRepository{failOnCreate: true},
			mockStore:      &mockStorage{},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to create receipt"},
			verify: func(t *testing.T, _ *mockReceiptRepository, store *mockStorage, q *mockEnqueuer) {
				require.Len(t, store.deletedKeys, 1)
				assert.Equal(t, store.lastUploadKey, store.deletedKeys[0])
				assert.Equal(t, 0, q.enqueueCalls)
			},
		},
		{
			name:           "Queue failure marks receipt failed and returns 500",
			authUserID:     &carterID,
			fieldName:      "file",
			fileName:       "sg1_mission_report.pdf",
			content:        samplePDF,
			mockRepo:       &mockReceiptRepository{},
			mockStore:      &mockStorage{},
			mockQueue:      &mockEnqueuer{enqueueErr: errors.New("redis unavailable")},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to enqueue receipt processing"},
			verify: func(t *testing.T, repo *mockReceiptRepository, _ *mockStorage, q *mockEnqueuer) {
				assert.Equal(t, 1, q.enqueueCalls)
				assert.Equal(t, 1, q.ocrCalls)
				assert.Equal(t, 0, q.aiCalls)
				require.NotNil(t, repo.lastUpdated)
				assert.Equal(t, receiptdb.StatusFailed, repo.lastUpdated.Status)
				require.NotNil(t, repo.lastUpdated.Error)
				assert.Equal(t, "redis unavailable", *repo.lastUpdated.Error)
				assert.NotNil(t, repo.lastUpdated.UpdatedAt)
			},
		},
		{
			name:           "AI queue failure marks receipt failed and returns 500",
			authUserID:     &carterID,
			fieldName:      "file",
			fileName:       "tokra_invoice.pdf",
			content:        samplePDF,
			formFields:     map[string]string{"processor": "ai"},
			mockRepo:       &mockReceiptRepository{},
			mockStore:      &mockStorage{},
			mockQueue:      &mockEnqueuer{enqueueErr: errors.New("redis unavailable")},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to enqueue receipt processing"},
			verify: func(t *testing.T, repo *mockReceiptRepository, _ *mockStorage, q *mockEnqueuer) {
				assert.Equal(t, 1, q.enqueueCalls)
				assert.Equal(t, 0, q.ocrCalls)
				assert.Equal(t, 1, q.aiCalls)
				require.NotNil(t, repo.lastUpdated)
				assert.Equal(t, receiptdb.ProcessorAI, repo.lastUpdated.Processor)
				assert.Equal(t, receiptdb.StatusFailed, repo.lastUpdated.Status)
				require.NotNil(t, repo.lastUpdated.Error)
				assert.Equal(t, "redis unavailable", *repo.lastUpdated.Error)
				assert.NotNil(t, repo.lastUpdated.UpdatedAt)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			if tt.authUserID != nil {
				g.Use(withReceiptAuthUser(*tt.authUserID))
			}

			h := &Receipt{
				echo:       g,
				repository: tt.mockRepo,
				storage:    tt.mockStore,
				enqueuer:   tt.mockQueue,
				auditlog:   logger,
				maxBytes:   tt.maxBytes,
			}
			g.POST("/receipts", h.create)

			req := buildMultipartRequest(t, tt.targetURL, tt.fieldName, tt.fileName, tt.content, tt.formFields)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			for _, exp := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), exp)
			}
			if tt.verify != nil {
				tt.verify(t, tt.mockRepo, tt.mockStore, tt.mockQueue)
			}
		})
	}
}

func TestReceiptRetry(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	pendingID := uuid.MustParse("a0000000-0000-4000-8000-000000000009")
	processingID := uuid.MustParse("a0000000-0000-4000-8000-00000000000a")
	deletedID := uuid.MustParse("a0000000-0000-4000-8000-00000000000f")
	failedOCRID := uuid.MustParse("a0000000-0000-4000-8000-000000000008")
	failedAIID := uuid.MustParse("a0000000-0000-4000-8000-00000000000b")
	doneID := uuid.MustParse("a0000000-0000-4000-8000-00000000000c")
	missingID := uuid.MustParse("99999999-9999-4999-8999-999999999999")

	fixturesWithStates := func() map[uuid.UUID]*receiptdb.Receipt {
		fixtures := createReceiptTestFixtures()
		carter := fixtures[pendingID].CreatedBy
		createdAt := time.Date(2026, 2, 17, 19, 50, 0, 0, time.UTC)
		processedAt := time.Date(2026, 2, 17, 19, 52, 0, 0, time.UTC)
		ocrErr := "tesseract failed to read blurred scan from P3X-888 field terminal"
		aiErr := "gemini rate limit exceeded"
		rawData := "TOTAL 42.00"

		fixtures[failedOCRID] = &receiptdb.Receipt{
			ID:          failedOCRID,
			FilePath:    "receipts/2026/02/gdo_battery_pack_receipt.jpg",
			FileName:    "gdo_battery_pack_receipt.jpg",
			MimeType:    "image/jpeg",
			Processor:   receiptdb.ProcessorOCR,
			Status:      receiptdb.StatusFailed,
			Error:       &ocrErr,
			ProcessedAt: &processedAt,
			CreatedByID: carterID,
			CreatedBy:   carter,
			CreatedAt:   createdAt,
		}
		fixtures[failedAIID] = &receiptdb.Receipt{
			ID:          failedAIID,
			FilePath:    "receipts/2026/02/naquadah_invoice.pdf",
			FileName:    "naquadah_invoice.pdf",
			MimeType:    "application/pdf",
			Processor:   receiptdb.ProcessorAI,
			Status:      receiptdb.StatusFailed,
			Error:       &aiErr,
			ProcessedAt: &processedAt,
			CreatedByID: carterID,
			CreatedBy:   carter,
			CreatedAt:   createdAt,
		}
		fixtures[doneID] = &receiptdb.Receipt{
			ID:          doneID,
			FilePath:    "receipts/2026/02/completed_requisition.png",
			FileName:    "completed_requisition.png",
			MimeType:    "image/png",
			Processor:   receiptdb.ProcessorOCR,
			RawData:     &rawData,
			Status:      receiptdb.StatusDone,
			ProcessedAt: &processedAt,
			CreatedByID: carterID,
			CreatedBy:   carter,
			CreatedAt:   createdAt,
		}
		return fixtures
	}

	tests := []struct {
		name           string
		targetURL      string
		mockRepo       *mockReceiptRepository
		mockQueue      *mockEnqueuer
		nilQueue       bool
		expectedStatus int
		expectInBody   []string
		verify         func(t *testing.T, repo *mockReceiptRepository, store *mockStorage, q *mockEnqueuer)
	}{
		{
			name:           "Retries failed OCR receipt keeping uploaded data intact",
			targetURL:      "/v1/receipts/" + failedOCRID.String() + "/retry",
			mockRepo:       &mockReceiptRepository{receipts: fixturesWithStates()},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusOK,
			expectInBody: []string{
				failedOCRID.String(),
				"gdo_battery_pack_receipt.jpg",
				`"file_path":"receipts/2026/02/gdo_battery_pack_receipt.jpg"`,
				`"mime_type":"image/jpeg"`,
				`"processor":"ocr"`,
				`"status":3`,
			},
			verify: func(t *testing.T, repo *mockReceiptRepository, store *mockStorage, q *mockEnqueuer) {
				assert.Nil(t, repo.lastUpdated)
				assert.Empty(t, store.lastUploadKey)
				assert.Empty(t, store.deletedKeys)
				assert.Equal(t, 1, q.enqueueCalls)
				assert.Equal(t, 1, q.ocrCalls)
				assert.Equal(t, 0, q.aiCalls)
				assert.Equal(t, failedOCRID, q.lastReceiptID)
			},
		},
		{
			name:           "Retries failed AI receipt with existing AI processor",
			targetURL:      "/v1/receipts/" + failedAIID.String() + "/retry",
			mockRepo:       &mockReceiptRepository{receipts: fixturesWithStates()},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusOK,
			expectInBody: []string{
				failedAIID.String(),
				`"processor":"ai"`,
			},
			verify: func(t *testing.T, repo *mockReceiptRepository, _ *mockStorage, q *mockEnqueuer) {
				assert.Nil(t, repo.lastUpdated)
				assert.Equal(t, 1, q.enqueueCalls)
				assert.Equal(t, 0, q.ocrCalls)
				assert.Equal(t, 1, q.aiCalls)
				assert.Equal(t, failedAIID, q.lastReceiptID)
			},
		},
		{
			name:           "Retries failed OCR receipt with AI processor query override",
			targetURL:      "/v1/receipts/" + failedOCRID.String() + "/retry?processor=AI",
			mockRepo:       &mockReceiptRepository{receipts: fixturesWithStates()},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusOK,
			expectInBody: []string{
				failedOCRID.String(),
				"gdo_battery_pack_receipt.jpg",
			},
			verify: func(t *testing.T, repo *mockReceiptRepository, _ *mockStorage, q *mockEnqueuer) {
				assert.Nil(t, repo.lastUpdated)
				assert.Equal(t, 1, q.enqueueCalls)
				assert.Equal(t, 0, q.ocrCalls)
				assert.Equal(t, 1, q.aiCalls)
				assert.Equal(t, failedOCRID, q.lastReceiptID)
			},
		},
		{
			name:           "Invalid UUID returns 400",
			targetURL:      "/v1/receipts/not-a-uuid/retry",
			mockRepo:       &mockReceiptRepository{receipts: fixturesWithStates()},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect receipt"},
			verify: func(t *testing.T, repo *mockReceiptRepository, _ *mockStorage, q *mockEnqueuer) {
				assert.Nil(t, repo.lastUpdated)
				assert.Equal(t, 0, q.enqueueCalls)
			},
		},
		{
			name:           "Missing receipt returns 404",
			targetURL:      "/v1/receipts/" + missingID.String() + "/retry",
			mockRepo:       &mockReceiptRepository{receipts: fixturesWithStates()},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"receipt not found"},
			verify: func(t *testing.T, _ *mockReceiptRepository, _ *mockStorage, q *mockEnqueuer) {
				assert.Equal(t, 0, q.enqueueCalls)
			},
		},
		{
			name:           "Soft-deleted receipt returns 404",
			targetURL:      "/v1/receipts/" + deletedID.String() + "/retry",
			mockRepo:       &mockReceiptRepository{receipts: fixturesWithStates()},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"receipt not found"},
			verify: func(t *testing.T, _ *mockReceiptRepository, _ *mockStorage, q *mockEnqueuer) {
				assert.Equal(t, 0, q.enqueueCalls)
			},
		},
		{
			name:           "Pending receipt cannot be retried",
			targetURL:      "/v1/receipts/" + pendingID.String() + "/retry",
			mockRepo:       &mockReceiptRepository{receipts: fixturesWithStates()},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"only failed receipts can be retried"},
			verify: func(t *testing.T, repo *mockReceiptRepository, _ *mockStorage, q *mockEnqueuer) {
				assert.Nil(t, repo.lastUpdated)
				assert.Equal(t, 0, q.enqueueCalls)
			},
		},
		{
			name:           "Processing receipt cannot be retried",
			targetURL:      "/v1/receipts/" + processingID.String() + "/retry",
			mockRepo:       &mockReceiptRepository{receipts: fixturesWithStates()},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"only failed receipts can be retried"},
			verify: func(t *testing.T, repo *mockReceiptRepository, _ *mockStorage, q *mockEnqueuer) {
				assert.Nil(t, repo.lastUpdated)
				assert.Equal(t, 0, q.enqueueCalls)
			},
		},
		{
			name:           "Completed receipt cannot be retried",
			targetURL:      "/v1/receipts/" + doneID.String() + "/retry",
			mockRepo:       &mockReceiptRepository{receipts: fixturesWithStates()},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"only failed receipts can be retried"},
			verify: func(t *testing.T, repo *mockReceiptRepository, _ *mockStorage, q *mockEnqueuer) {
				assert.Nil(t, repo.lastUpdated)
				assert.Equal(t, 0, q.enqueueCalls)
			},
		},
		{
			name:           "Unsupported processor override returns 422",
			targetURL:      "/v1/receipts/" + failedOCRID.String() + "/retry?processor=goauld",
			mockRepo:       &mockReceiptRepository{receipts: fixturesWithStates()},
			mockQueue:      &mockEnqueuer{},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"unsupported receipt processor"},
			verify: func(t *testing.T, repo *mockReceiptRepository, _ *mockStorage, q *mockEnqueuer) {
				assert.Nil(t, repo.lastUpdated)
				assert.Equal(t, 0, q.enqueueCalls)
			},
		},
		{
			name:           "Missing queue client returns 500 without updating receipt",
			targetURL:      "/v1/receipts/" + failedOCRID.String() + "/retry",
			mockRepo:       &mockReceiptRepository{receipts: fixturesWithStates()},
			nilQueue:       true,
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to enqueue receipt processing"},
			verify: func(t *testing.T, repo *mockReceiptRepository, _ *mockStorage, _ *mockEnqueuer) {
				assert.Nil(t, repo.lastUpdated)
			},
		},
		{
			name:           "Enqueue failure returns 500 without modifying receipt",
			targetURL:      "/v1/receipts/" + failedOCRID.String() + "/retry",
			mockRepo:       &mockReceiptRepository{receipts: fixturesWithStates()},
			mockQueue:      &mockEnqueuer{enqueueErr: errors.New("redis unavailable")},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to enqueue receipt processing"},
			verify: func(t *testing.T, repo *mockReceiptRepository, _ *mockStorage, q *mockEnqueuer) {
				assert.Equal(t, 1, q.enqueueCalls)
				assert.Nil(t, repo.lastUpdated)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			store := &mockStorage{}
			h := &Receipt{
				echo:       g,
				repository: tt.mockRepo,
				storage:    store,
				auditlog:   logger,
			}
			if !tt.nilQueue {
				h.enqueuer = tt.mockQueue
			}
			g.POST("/receipts/:id/retry", h.retry)

			req := httptest.NewRequest(http.MethodPost, tt.targetURL, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			for _, exp := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), exp)
			}
			if tt.verify != nil {
				tt.verify(t, tt.mockRepo, store, tt.mockQueue)
			}
		})
	}
}

func TestReceiptDestroy(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	activeID := "a0000000-0000-4000-8000-000000000009"
	deletedID := "a0000000-0000-4000-8000-00000000000f"

	tests := []struct {
		name           string
		targetURL      string
		mockRepo       *mockReceiptRepository
		expectedStatus int
		expectInBody   []string
		verifyDeleted  func(t *testing.T, repo *mockReceiptRepository)
	}{
		{
			name:           "Soft-deletes existing active receipt",
			targetURL:      "/v1/receipts/" + activeID,
			mockRepo:       &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			expectedStatus: http.StatusOK,
			expectInBody: []string{
				activeID,
				"kgg6_dialer_parts_invoice.png",
				`"created_by":{"id":"1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab"`,
			},
			verifyDeleted: func(t *testing.T, repo *mockReceiptRepository) {
				require.NotNil(t, repo.lastUpdated)
				assert.NotNil(t, repo.lastUpdated.DeletedAt)
			},
		},
		{
			name:           "Invalid UUID returns 400",
			targetURL:      "/v1/receipts/not-a-uuid",
			mockRepo:       &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect receipt"},
		},
		{
			name:           "Already deleted receipt returns 404",
			targetURL:      "/v1/receipts/" + deletedID,
			mockRepo:       &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"receipt not found"},
		},
		{
			name:           "Database update failure returns 500",
			targetURL:      "/v1/receipts/" + activeID,
			mockRepo:       &mockReceiptRepository{receipts: createReceiptTestFixtures(), failOnUpdate: true},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to delete receipt"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			g := e.Group("/v1")
			h := &Receipt{
				echo:       g,
				repository: tt.mockRepo,
				auditlog:   logger,
			}
			g.DELETE("/receipts/:id", h.destroy)

			req := httptest.NewRequest(http.MethodDelete, tt.targetURL, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			for _, exp := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), exp)
			}
			if tt.verifyDeleted != nil {
				tt.verifyDeleted(t, tt.mockRepo)
			}
		})
	}
}

func TestSanitizeFileName(t *testing.T) {
	tests := []struct {
		name     string
		raw      string
		fallback string
		expected string
	}{
		{
			name:     "regular filename",
			raw:      "sg1_expense_report.png",
			fallback: "fallback.png",
			expected: "sg1_expense_report.png",
		},
		{
			name:     "strips unix path traversal",
			raw:      "../../etc/passwd.pdf",
			fallback: "fallback.pdf",
			expected: "passwd.pdf",
		},
		{
			name:     "strips windows path separators",
			raw:      `C:\Users\Carter\Documents\receipt.jpg`,
			fallback: "fallback.jpg",
			expected: "receipt.jpg",
		},
		{
			name:     "empty falls back",
			raw:      "   ",
			fallback: "fallback.png",
			expected: "fallback.png",
		},
		{
			name:     "truncates overly long filename preserving extension",
			raw:      strings.Repeat("a", 300) + ".pdf",
			fallback: "fallback.pdf",
			expected: strings.Repeat("a", 251) + ".pdf",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, sanitizeFileName(tt.raw, tt.fallback))
		})
	}
}
