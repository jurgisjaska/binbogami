package receipt

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"regexp"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers/gorillamux"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/jurgisjaska/binbogami/internal/api"
	"github.com/jurgisjaska/binbogami/internal/api/openapi"
	receiptdb "github.com/jurgisjaska/binbogami/internal/database/receipt"
	"github.com/jurgisjaska/binbogami/internal/service/storage"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var echoParamPattern = regexp.MustCompile(`:([A-Za-z0-9_]+)`)

func loadReceiptOpenAPISpec(t *testing.T) *openapi3.T {
	t.Helper()

	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = true
	loader.ReadFromURIFunc = func(_ *openapi3.Loader, uri *url.URL) ([]byte, error) {
		clean := strings.TrimPrefix(path.Clean(uri.Path), "/")
		return openapi.Files.ReadFile(clean)
	}

	data, err := openapi.Files.ReadFile(string(openapi.Receipt))
	require.NoError(t, err)

	doc, err := loader.LoadFromDataWithPath(data, &url.URL{Path: "/" + string(openapi.Receipt)})
	require.NoError(t, err)
	require.NoError(t, doc.Validate(context.Background()))

	return doc
}

func echoPathToOpenAPI(p string) string {
	return echoParamPattern.ReplaceAllString(p, `{$1}`)
}

func TestReceiptOpenAPIRouteParity(t *testing.T) {
	doc := loadReceiptOpenAPISpec(t)

	e := echo.New()
	g := e.Group("/v1")
	CreateReceipt(g, &sqlx.DB{}, &mockStorage{}, &mockEnqueuer{}, slog.New(slog.DiscardHandler))

	echoRoutes := make(map[string]struct{})
	for _, r := range e.Router().Routes() {
		key := fmt.Sprintf("%s %s", r.Method, echoPathToOpenAPI(r.Path))
		echoRoutes[key] = struct{}{}
	}

	specRoutes := make(map[string]struct{})
	for p, pathItem := range doc.Paths.Map() {
		for method := range pathItem.Operations() {
			key := fmt.Sprintf("%s %s", method, p)
			specRoutes[key] = struct{}{}
		}
	}

	assert.Equal(t, specRoutes, echoRoutes, "registered Echo routes must match internal/api/openapi/receipt.yaml")
}

func TestReceiptOpenAPIContract(t *testing.T) {
	doc := loadReceiptOpenAPISpec(t)
	router, err := gorillamux.NewRouter(doc)
	require.NoError(t, err)

	const baseURL = "http://localhost:8105"
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	pngID := "a0000000-0000-4000-8000-000000000009"
	pdfID := "a0000000-0000-4000-8000-00000000000a"
	failedID := "a0000000-0000-4000-8000-000000000008"
	missingID := "99999999-9999-4999-8999-999999999999"

	fixturesWithFailed := func() map[uuid.UUID]*receiptdb.Receipt {
		fixtures := createReceiptTestFixtures()
		fID := uuid.MustParse(failedID)
		base := fixtures[uuid.MustParse(pngID)]
		errMsg := "tesseract failed to read blurred scan"
		fixtures[fID] = &receiptdb.Receipt{
			ID:          fID,
			FilePath:    "receipts/2026/02/gdo_battery_pack_receipt.jpg",
			FileName:    "gdo_battery_pack_receipt.jpg",
			MimeType:    "image/jpeg",
			Processor:   receiptdb.ProcessorOCR,
			Status:      receiptdb.StatusFailed,
			Error:       &errMsg,
			CreatedByID: base.CreatedByID,
			CreatedBy:   base.CreatedBy,
			CreatedAt:   base.CreatedAt,
		}
		return fixtures
	}

	authValidator := func(_ context.Context, input *openapi3filter.AuthenticationInput) error {
		authHeader := input.RequestValidationInput.Request.Header.Get(echo.HeaderAuthorization)
		if !strings.HasPrefix(authHeader, "Bearer ") {
			return errors.New("missing bearer token")
		}
		return nil
	}

	tests := []struct {
		name            string
		buildReq        func(t *testing.T) (*http.Request, []byte)
		authUserID      *uuid.UUID
		mockRepo        *mockReceiptRepository
		mockStore       *mockStorage
		mockQueue       *mockEnqueuer
		maxBytes        int64
		wantStatus      int
		validateRequest bool
	}{
		{
			name: "GET /v1/receipts 200 paginated list",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/receipts?page=1&limit=25&sort=created_at&order=desc&search=invoice", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "GET /v1/receipts 200 empty list",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/receipts", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "GET /v1/receipts 500 database error",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/receipts", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{failOnFindMany: true},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusInternalServerError,
			validateRequest: true,
		},
		{
			name: "GET /v1/receipts/{id} 200 active receipt",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/receipts/"+pngID, nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "GET /v1/receipts/{id} 400 invalid UUID",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/receipts/not-a-uuid", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusBadRequest,
			validateRequest: false,
		},
		{
			name: "GET /v1/receipts/{id} 404 not found",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/receipts/"+missingID, nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusNotFound,
			validateRequest: true,
		},
		{
			name: "GET /v1/receipts/{id}/file 200 inline PNG stream",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/receipts/"+pngID+"/file", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			mockStore:       &mockStorage{openBody: samplePNG, openContentType: "image/png"},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "GET /v1/receipts/{id}/file 200 attachment PDF stream",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/receipts/"+pdfID+"/file?download=true", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			mockStore:       &mockStorage{openBody: samplePDF, openContentType: "application/pdf"},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "GET /v1/receipts/{id}/file 400 invalid UUID",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/receipts/not-a-uuid/file", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusBadRequest,
			validateRequest: false,
		},
		{
			name: "GET /v1/receipts/{id}/file 404 missing receipt",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/receipts/"+missingID+"/file", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusNotFound,
			validateRequest: true,
		},
		{
			name: "GET /v1/receipts/{id}/file 404 missing storage object",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/receipts/"+pngID+"/file", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			mockStore:       &mockStorage{openErr: storage.ErrNotFound},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusNotFound,
			validateRequest: true,
		},
		{
			name: "GET /v1/receipts/{id}/file 500 storage failure",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodGet, baseURL+"/v1/receipts/"+pngID+"/file", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			mockStore:       &mockStorage{openErr: errors.New("seaweedfs offline")},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusInternalServerError,
			validateRequest: true,
		},
		{
			name: "POST /v1/receipts 200 uploads PNG with default OCR processor",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := buildMultipartRequest(t, baseURL+"/v1/receipts", "file", "sg1_expense_report.png", samplePNG, nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				body, err := io.ReadAll(req.Body)
				require.NoError(t, err)
				req.Body = io.NopCloser(bytes.NewReader(body))
				return req, body
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "POST /v1/receipts 200 uploads PDF with AI processor form field",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := buildMultipartRequest(t, baseURL+"/v1/receipts", "file", "atlantis_budget.pdf", samplePDF, map[string]string{"processor": "ai"})
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				body, err := io.ReadAll(req.Body)
				require.NoError(t, err)
				req.Body = io.NopCloser(bytes.NewReader(body))
				return req, body
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "POST /v1/receipts 200 uploads PDF with AI processor query param",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := buildMultipartRequest(t, baseURL+"/v1/receipts?processor=ai", "file", "atlantis_budget.pdf", samplePDF, nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				body, err := io.ReadAll(req.Body)
				require.NoError(t, err)
				req.Body = io.NopCloser(bytes.NewReader(body))
				return req, body
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "POST /v1/receipts 400 missing file field",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := buildMultipartRequest(t, baseURL+"/v1/receipts", "", "", nil, nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				body, err := io.ReadAll(req.Body)
				require.NoError(t, err)
				req.Body = io.NopCloser(bytes.NewReader(body))
				return req, body
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusBadRequest,
			validateRequest: false,
		},
		{
			name: "POST /v1/receipts 401 unauthenticated",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := buildMultipartRequest(t, baseURL+"/v1/receipts", "file", "sg1_expense_report.png", samplePNG, nil)
				body, err := io.ReadAll(req.Body)
				require.NoError(t, err)
				req.Body = io.NopCloser(bytes.NewReader(body))
				return req, body
			},
			authUserID:      nil,
			mockRepo:        &mockReceiptRepository{},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusUnauthorized,
			validateRequest: false,
		},
		{
			name: "POST /v1/receipts 413 oversized file",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := buildMultipartRequest(t, baseURL+"/v1/receipts", "file", "huge_scan.pdf", samplePDF, nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				body, err := io.ReadAll(req.Body)
				require.NoError(t, err)
				req.Body = io.NopCloser(bytes.NewReader(body))
				return req, body
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			maxBytes:        8,
			wantStatus:      http.StatusRequestEntityTooLarge,
			validateRequest: true,
		},
		{
			name: "POST /v1/receipts 422 unsupported file type",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := buildMultipartRequest(t, baseURL+"/v1/receipts", "file", "notes.txt", []byte("plain text receipt"), nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				body, err := io.ReadAll(req.Body)
				require.NoError(t, err)
				req.Body = io.NopCloser(bytes.NewReader(body))
				return req, body
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusUnprocessableEntity,
			validateRequest: true,
		},
		{
			name: "POST /v1/receipts 422 unsupported processor",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := buildMultipartRequest(t, baseURL+"/v1/receipts", "file", "sg1_expense_report.png", samplePNG, map[string]string{"processor": "goauld"})
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				body, err := io.ReadAll(req.Body)
				require.NoError(t, err)
				req.Body = io.NopCloser(bytes.NewReader(body))
				return req, body
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusUnprocessableEntity,
			validateRequest: false,
		},
		{
			name: "POST /v1/receipts 500 storage upload failure",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := buildMultipartRequest(t, baseURL+"/v1/receipts", "file", "sg1_expense_report.png", samplePNG, nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				body, err := io.ReadAll(req.Body)
				require.NoError(t, err)
				req.Body = io.NopCloser(bytes.NewReader(body))
				return req, body
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{},
			mockStore:       &mockStorage{uploadErr: errors.New("seaweedfs offline")},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusInternalServerError,
			validateRequest: true,
		},
		{
			name: "POST /v1/receipts/{id}/retry 200 retries failed receipt",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodPost, baseURL+"/v1/receipts/"+failedID+"/retry", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{receipts: fixturesWithFailed()},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "POST /v1/receipts/{id}/retry 200 retries failed receipt with processor override",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodPost, baseURL+"/v1/receipts/"+failedID+"/retry?processor=ai", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{receipts: fixturesWithFailed()},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "POST /v1/receipts/{id}/retry 400 invalid UUID",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodPost, baseURL+"/v1/receipts/not-a-uuid/retry", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{receipts: fixturesWithFailed()},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusBadRequest,
			validateRequest: false,
		},
		{
			name: "POST /v1/receipts/{id}/retry 404 not found",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodPost, baseURL+"/v1/receipts/"+missingID+"/retry", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{receipts: fixturesWithFailed()},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusNotFound,
			validateRequest: true,
		},
		{
			name: "POST /v1/receipts/{id}/retry 422 non-failed receipt",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodPost, baseURL+"/v1/receipts/"+pngID+"/retry", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{receipts: fixturesWithFailed()},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusUnprocessableEntity,
			validateRequest: true,
		},
		{
			name: "POST /v1/receipts/{id}/retry 422 unsupported processor",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodPost, baseURL+"/v1/receipts/"+failedID+"/retry?processor=goauld", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{receipts: fixturesWithFailed()},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusUnprocessableEntity,
			validateRequest: false,
		},
		{
			name: "POST /v1/receipts/{id}/retry 500 enqueue failure",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodPost, baseURL+"/v1/receipts/"+failedID+"/retry", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{receipts: fixturesWithFailed()},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{enqueueErr: errors.New("redis offline")},
			wantStatus:      http.StatusInternalServerError,
			validateRequest: true,
		},
		{
			name: "DELETE /v1/receipts/{id} 200 soft-deletes receipt",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodDelete, baseURL+"/v1/receipts/"+pngID, nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusOK,
			validateRequest: true,
		},
		{
			name: "DELETE /v1/receipts/{id} 400 invalid UUID",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodDelete, baseURL+"/v1/receipts/not-a-uuid", nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusBadRequest,
			validateRequest: false,
		},
		{
			name: "DELETE /v1/receipts/{id} 404 not found",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodDelete, baseURL+"/v1/receipts/"+missingID, nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{receipts: createReceiptTestFixtures()},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusNotFound,
			validateRequest: true,
		},
		{
			name: "DELETE /v1/receipts/{id} 500 database failure",
			buildReq: func(t *testing.T) (*http.Request, []byte) {
				req := httptest.NewRequest(http.MethodDelete, baseURL+"/v1/receipts/"+pngID, nil)
				req.Header.Set(echo.HeaderAuthorization, "Bearer sg1-token")
				return req, nil
			},
			authUserID:      &carterID,
			mockRepo:        &mockReceiptRepository{receipts: createReceiptTestFixtures(), failOnUpdate: true},
			mockStore:       &mockStorage{},
			mockQueue:       &mockEnqueuer{},
			wantStatus:      http.StatusInternalServerError,
			validateRequest: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			e.HTTPErrorHandler = api.CustomHTTPErrorHandler
			g := e.Group("/v1")
			if tt.authUserID != nil {
				g.Use(withReceiptAuthUser(*tt.authUserID))
			}

			h := &Receipt{
				echo:       g,
				repository: tt.mockRepo,
				storage:    tt.mockStore,
				enqueuer:   tt.mockQueue,
				auditlog:   slog.New(slog.DiscardHandler),
				maxBytes:   tt.maxBytes,
			}
			h.initialize()

			req, reqBytes := tt.buildReq(t)

			route, pathParams, err := router.FindRoute(req)
			require.NoError(t, err, "request must match an operation in internal/api/openapi/receipt.yaml")

			reqValidationInput := &openapi3filter.RequestValidationInput{
				Request:    req,
				PathParams: pathParams,
				Route:      route,
				Options: &openapi3filter.Options{
					AuthenticationFunc: authValidator,
				},
			}

			if tt.validateRequest {
				err = openapi3filter.ValidateRequest(context.Background(), reqValidationInput)
				require.NoError(t, err, "request must satisfy internal/api/openapi/receipt.yaml")
				if reqBytes != nil {
					req.Body = io.NopCloser(bytes.NewReader(reqBytes))
				}
			}

			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)
			assert.Equal(t, tt.wantStatus, rec.Code)

			respValidationInput := &openapi3filter.ResponseValidationInput{
				RequestValidationInput: reqValidationInput,
				Status:                 rec.Code,
				Header:                 rec.Header(),
				Options: &openapi3filter.Options{
					IncludeResponseStatus: true,
				},
			}
			respValidationInput.SetBodyBytes(rec.Body.Bytes())

			err = openapi3filter.ValidateResponse(context.Background(), respValidationInput)
			require.NoError(t, err, "response must satisfy internal/api/openapi/receipt.yaml")
		})
	}
}
