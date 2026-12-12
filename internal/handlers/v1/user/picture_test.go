package user

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	userdb "github.com/jurgisjaska/binbogami/internal/database/user"
	v1 "github.com/jurgisjaska/binbogami/internal/handlers/v1"
	"github.com/jurgisjaska/binbogami/internal/service/storage"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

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

// Minimal valid magic headers recognized by http.DetectContentType.
var (
	samplePNG  = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01")
	sampleJPEG = []byte("\xff\xd8\xff\xe0\x00\x10JFIF\x00\x01\x01\x00\x00\x01\x00\x01\x00\x00")
	sampleWEBP = []byte("RIFF\x18\x00\x00\x00WEBPVP8 \x0c\x00\x00\x00\x00\x00\x00\x00")
	sampleGIF  = []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00;")
	samplePDF  = []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n%%EOF\n")
)

func buildPictureMultipartRequest(t *testing.T, targetURL, fieldName, fileName string, content []byte) *http.Request {
	t.Helper()
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if fieldName != "" {
		part, err := writer.CreateFormFile(fieldName, fileName)
		require.NoError(t, err)
		_, err = part.Write(content)
		require.NoError(t, err)
	}
	require.NoError(t, writer.Close())

	req := httptest.NewRequest(http.MethodPost, targetURL, &buf)
	req.Header.Set(echo.HeaderContentType, writer.FormDataContentType())
	return req
}

func TestUserUploadPicture(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	oldPicture := "pictures/05e7257a-b21c-11ee-9a7a-5ab75f0c1cab/old-avatar.jpg"

	tests := []struct {
		name           string
		existingPic    *string
		fieldName      string
		fileName       string
		content        []byte
		authenticated  bool
		nilStorage     bool
		maxBytes       int64
		mockStorage    *mockStorage
		failOnUpdate   bool
		expectedStatus int
		expectInBody   []string
		verify         func(t *testing.T, repo *mockUserRepository, store *mockStorage, body []byte)
	}{
		{
			name:           "Uploads PNG profile picture successfully",
			fieldName:      "file",
			fileName:       "jack_oneill.png",
			content:        samplePNG,
			authenticated:  true,
			mockStorage:    &mockStorage{},
			expectedStatus: http.StatusOK,
			verify: func(t *testing.T, repo *mockUserRepository, store *mockStorage, body []byte) {
				require.NotNil(t, repo.lastUpdated)
				require.NotNil(t, repo.lastUpdated.Picture)
				assert.True(t, strings.HasPrefix(*repo.lastUpdated.Picture, "pictures/"+jackID.String()+"/"))
				assert.True(t, strings.HasSuffix(*repo.lastUpdated.Picture, ".png"))
				assert.Equal(t, *repo.lastUpdated.Picture, store.lastUploadKey)
				assert.Equal(t, "image/png", store.lastContentType)
				assert.Equal(t, samplePNG, store.lastUploadBody)
				assert.Empty(t, store.deletedKeys)

				var resp struct {
					Status string      `json:"status"`
					Data   userdb.User `json:"data"`
				}
				require.NoError(t, json.Unmarshal(body, &resp))
				assert.Equal(t, "success", resp.Status)
				require.NotNil(t, resp.Data.Picture)
				assert.Equal(t, *repo.lastUpdated.Picture, *resp.Data.Picture)
			},
		},
		{
			name:           "Uploads JPEG and deletes previous picture",
			existingPic:    &oldPicture,
			fieldName:      "file",
			fileName:       "jack_new.jpg",
			content:        sampleJPEG,
			authenticated:  true,
			mockStorage:    &mockStorage{},
			expectedStatus: http.StatusOK,
			verify: func(t *testing.T, repo *mockUserRepository, store *mockStorage, _ []byte) {
				require.NotNil(t, repo.lastUpdated)
				require.NotNil(t, repo.lastUpdated.Picture)
				assert.True(t, strings.HasSuffix(*repo.lastUpdated.Picture, ".jpg"))
				assert.Equal(t, "image/jpeg", store.lastContentType)
				assert.Equal(t, []string{oldPicture}, store.deletedKeys)
			},
		},
		{
			name:           "Uploads WebP profile picture successfully",
			fieldName:      "file",
			fileName:       "jack.webp",
			content:        sampleWEBP,
			authenticated:  true,
			mockStorage:    &mockStorage{},
			expectedStatus: http.StatusOK,
			verify: func(t *testing.T, repo *mockUserRepository, store *mockStorage, _ []byte) {
				require.NotNil(t, repo.lastUpdated)
				require.NotNil(t, repo.lastUpdated.Picture)
				assert.True(t, strings.HasSuffix(*repo.lastUpdated.Picture, ".webp"))
				assert.Equal(t, "image/webp", store.lastContentType)
			},
		},
		{
			name:           "Uploads GIF profile picture successfully",
			fieldName:      "file",
			fileName:       "jack.gif",
			content:        sampleGIF,
			authenticated:  true,
			mockStorage:    &mockStorage{},
			expectedStatus: http.StatusOK,
			verify: func(t *testing.T, repo *mockUserRepository, store *mockStorage, _ []byte) {
				require.NotNil(t, repo.lastUpdated)
				require.NotNil(t, repo.lastUpdated.Picture)
				assert.True(t, strings.HasSuffix(*repo.lastUpdated.Picture, ".gif"))
				assert.Equal(t, "image/gif", store.lastContentType)
			},
		},
		{
			name:           "Succeeds even if deleting previous picture fails",
			existingPic:    &oldPicture,
			fieldName:      "file",
			fileName:       "jack_new.png",
			content:        samplePNG,
			authenticated:  true,
			mockStorage:    &mockStorage{deleteErr: errors.New("seaweedfs delete warning")},
			expectedStatus: http.StatusOK,
			verify: func(t *testing.T, repo *mockUserRepository, store *mockStorage, _ []byte) {
				require.NotNil(t, repo.lastUpdated)
				assert.Equal(t, []string{oldPicture}, store.deletedKeys)
			},
		},
		{
			name:           "Missing auth returns 401",
			fieldName:      "file",
			fileName:       "jack.png",
			content:        samplePNG,
			authenticated:  false,
			mockStorage:    &mockStorage{},
			expectedStatus: http.StatusUnauthorized,
			expectInBody:   []string{v1.ErrorToken},
		},
		{
			name:           "Nil storage returns 500",
			fieldName:      "file",
			fileName:       "jack.png",
			content:        samplePNG,
			authenticated:  true,
			nilStorage:     true,
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to store user picture"},
		},
		{
			name:           "Missing file form field returns 400",
			fieldName:      "",
			authenticated:  true,
			mockStorage:    &mockStorage{},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"user picture file is required"},
		},
		{
			name:           "File exceeding max size returns 413",
			fieldName:      "file",
			fileName:       "jack.png",
			content:        samplePNG,
			authenticated:  true,
			maxBytes:       8,
			mockStorage:    &mockStorage{},
			expectedStatus: http.StatusRequestEntityTooLarge,
			expectInBody:   []string{"user picture exceeds maximum allowed size"},
		},
		{
			name:           "Empty file returns 422",
			fieldName:      "file",
			fileName:       "empty.png",
			content:        []byte{},
			authenticated:  true,
			mockStorage:    &mockStorage{},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"user picture file is empty"},
		},
		{
			name:           "Unsupported PDF file returns 422",
			fieldName:      "file",
			fileName:       "report.pdf",
			content:        samplePDF,
			authenticated:  true,
			mockStorage:    &mockStorage{},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"unsupported user picture file type"},
		},
		{
			name:           "Unsupported text file returns 422",
			fieldName:      "file",
			fileName:       "notes.txt",
			content:        []byte("stargate chevron coordinates"),
			authenticated:  true,
			mockStorage:    &mockStorage{},
			expectedStatus: http.StatusUnprocessableEntity,
			expectInBody:   []string{"unsupported user picture file type"},
		},
		{
			name:           "Storage upload failure returns 500",
			fieldName:      "file",
			fileName:       "jack.png",
			content:        samplePNG,
			authenticated:  true,
			mockStorage:    &mockStorage{uploadErr: errors.New("seaweedfs offline")},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to store user picture"},
		},
		{
			name:           "Repository update failure cleans up uploaded object and returns 500",
			existingPic:    &oldPicture,
			fieldName:      "file",
			fileName:       "jack.png",
			content:        samplePNG,
			authenticated:  true,
			mockStorage:    &mockStorage{},
			failOnUpdate:   true,
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to update user picture"},
			verify: func(t *testing.T, _ *mockUserRepository, store *mockStorage, _ []byte) {
				require.NotEmpty(t, store.lastUploadKey)
				assert.Equal(t, []string{store.lastUploadKey}, store.deletedKeys)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixtures := createUserTestFixtures()
			if tt.existingPic != nil {
				pic := *tt.existingPic
				fixtures[jackID].Picture = &pic
			}
			repo := &mockUserRepository{
				users:        fixtures,
				failOnUpdate: tt.failOnUpdate,
			}

			e := echo.New()
			g := e.Group("/v1")
			if tt.authenticated {
				g.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
					return func(c *echo.Context) error {
						v1.SetActiveUser(c, fixtures[jackID])
						return next(c)
					}
				})
			}

			var store storage.Storage
			if !tt.nilStorage {
				store = tt.mockStorage
			}

			h := &User{
				echo:            g,
				repository:      repo,
				storage:         store,
				auditlog:        logger,
				maxPictureBytes: tt.maxBytes,
			}
			h.initialize()

			req := buildPictureMultipartRequest(t, "/v1/users/me/picture", tt.fieldName, tt.fileName, tt.content)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			for _, exp := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), exp)
			}
			if tt.verify != nil {
				tt.verify(t, repo, tt.mockStorage, rec.Body.Bytes())
			}
		})
	}
}

func TestUserGetPicture(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	carterID := uuid.MustParse("1adcdaf6-b21c-11ee-9a7a-5ab75f0c1cab")
	jonasID := uuid.MustParse("68b329da-9893-4d34-9d6b-549302554020")
	jackPic := "pictures/05e7257a-b21c-11ee-9a7a-5ab75f0c1cab/avatar.png"

	tests := []struct {
		name               string
		targetURL          string
		authenticated      bool
		jackPicture        *string
		nilStorage         bool
		mockStorage        *mockStorage
		expectedStatus     int
		expectedBody       []byte
		expectedContentTyp string
		expectedDispPrefix string
		expectInBody       []string
	}{
		{
			name:               "GET /v1/users/me/picture streams inline image",
			targetURL:          "/v1/users/me/picture",
			authenticated:      true,
			jackPicture:        &jackPic,
			mockStorage:        &mockStorage{openBody: samplePNG, openContentType: "image/png"},
			expectedStatus:     http.StatusOK,
			expectedBody:       samplePNG,
			expectedContentTyp: "image/png",
			expectedDispPrefix: "inline; filename=" + jackID.String() + ".png",
		},
		{
			name:               "GET /v1/users/me/picture?download=true returns attachment disposition",
			targetURL:          "/v1/users/me/picture?download=true",
			authenticated:      true,
			jackPicture:        &jackPic,
			mockStorage:        &mockStorage{openBody: samplePNG, openContentType: "image/png"},
			expectedStatus:     http.StatusOK,
			expectedBody:       samplePNG,
			expectedContentTyp: "image/png",
			expectedDispPrefix: "attachment; filename=" + jackID.String() + ".png",
		},
		{
			name:               "GET /v1/users/me/picture infers MIME type from key extension when storage omits Content-Type",
			targetURL:          "/v1/users/me/picture",
			authenticated:      true,
			jackPicture:        &jackPic,
			mockStorage:        &mockStorage{openBody: samplePNG, openContentType: ""},
			expectedStatus:     http.StatusOK,
			expectedBody:       samplePNG,
			expectedContentTyp: "image/png",
			expectedDispPrefix: "inline; filename=" + jackID.String() + ".png",
		},
		{
			name:           "GET /v1/users/me/picture without auth returns 401",
			targetURL:      "/v1/users/me/picture",
			authenticated:  false,
			jackPicture:    &jackPic,
			mockStorage:    &mockStorage{openBody: samplePNG},
			expectedStatus: http.StatusUnauthorized,
			expectInBody:   []string{v1.ErrorToken},
		},
		{
			name:           "GET /v1/users/me/picture when user has no picture returns 404",
			targetURL:      "/v1/users/me/picture",
			authenticated:  true,
			jackPicture:    nil,
			mockStorage:    &mockStorage{},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"user picture not found"},
		},
		{
			name:               "GET /v1/users/:id/picture streams another user's picture",
			targetURL:          "/v1/users/" + jackID.String() + "/picture",
			authenticated:      true,
			jackPicture:        &jackPic,
			mockStorage:        &mockStorage{openBody: samplePNG, openContentType: "image/png"},
			expectedStatus:     http.StatusOK,
			expectedBody:       samplePNG,
			expectedContentTyp: "image/png",
			expectedDispPrefix: "inline; filename=" + jackID.String() + ".png",
		},
		{
			name:           "GET /v1/users/:id/picture with invalid UUID returns 400",
			targetURL:      "/v1/users/not-a-uuid/picture",
			authenticated:  true,
			mockStorage:    &mockStorage{},
			expectedStatus: http.StatusBadRequest,
			expectInBody:   []string{"incorrect user"},
		},
		{
			name:           "GET /v1/users/:id/picture for deleted user returns 404",
			targetURL:      "/v1/users/" + jonasID.String() + "/picture",
			authenticated:  true,
			mockStorage:    &mockStorage{},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"user not found"},
		},
		{
			name:           "GET /v1/users/:id/picture for user without picture returns 404",
			targetURL:      "/v1/users/" + carterID.String() + "/picture",
			authenticated:  true,
			mockStorage:    &mockStorage{},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"user picture not found"},
		},
		{
			name:           "GET /v1/users/:id/picture when object missing in storage returns 404",
			targetURL:      "/v1/users/" + jackID.String() + "/picture",
			authenticated:  true,
			jackPicture:    &jackPic,
			mockStorage:    &mockStorage{openErr: storage.ErrNotFound},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"user picture not found"},
		},
		{
			name:           "GET /v1/users/:id/picture on storage failure returns 500",
			targetURL:      "/v1/users/" + jackID.String() + "/picture",
			authenticated:  true,
			jackPicture:    &jackPic,
			mockStorage:    &mockStorage{openErr: errors.New("seaweedfs offline")},
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to retrieve user picture"},
		},
		{
			name:           "GET /v1/users/:id/picture with nil storage returns 500",
			targetURL:      "/v1/users/" + jackID.String() + "/picture",
			authenticated:  true,
			jackPicture:    &jackPic,
			nilStorage:     true,
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to retrieve user picture"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixtures := createUserTestFixtures()
			if tt.jackPicture != nil {
				pic := *tt.jackPicture
				fixtures[jackID].Picture = &pic
			}

			e := echo.New()
			g := e.Group("/v1")
			if tt.authenticated {
				g.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
					return func(c *echo.Context) error {
						v1.SetActiveUser(c, fixtures[jackID])
						return next(c)
					}
				})
			}

			var store storage.Storage
			if !tt.nilStorage {
				store = tt.mockStorage
			}

			h := &User{
				echo:       g,
				repository: &mockUserRepository{users: fixtures},
				storage:    store,
				auditlog:   logger,
			}
			h.initialize()

			req := httptest.NewRequest(http.MethodGet, tt.targetURL, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			if tt.expectedStatus == http.StatusOK {
				assert.Equal(t, tt.expectedBody, rec.Body.Bytes())
				assert.Equal(t, tt.expectedContentTyp, rec.Header().Get(echo.HeaderContentType))
				assert.Equal(t, tt.expectedDispPrefix, rec.Header().Get(echo.HeaderContentDisposition))
				assert.Equal(t, "nosniff", rec.Header().Get(echo.HeaderXContentTypeOptions))
				assert.Equal(t, "private, no-cache", rec.Header().Get(echo.HeaderCacheControl))
				assert.Equal(t, jackPic, tt.mockStorage.lastOpenKey)
			}
			for _, exp := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), exp)
			}
		})
	}
}

func TestUserDeletePicture(t *testing.T) {
	logger := slog.New(slog.DiscardHandler)
	jackID := uuid.MustParse("05e7257a-b21c-11ee-9a7a-5ab75f0c1cab")
	jackPic := "pictures/05e7257a-b21c-11ee-9a7a-5ab75f0c1cab/avatar.png"

	tests := []struct {
		name           string
		authenticated  bool
		existingPic    *string
		nilStorage     bool
		mockStorage    *mockStorage
		failOnUpdate   bool
		expectedStatus int
		expectInBody   []string
		verify         func(t *testing.T, repo *mockUserRepository, store *mockStorage, body []byte)
	}{
		{
			name:           "Deletes profile picture and removes object from storage",
			authenticated:  true,
			existingPic:    &jackPic,
			mockStorage:    &mockStorage{},
			expectedStatus: http.StatusOK,
			verify: func(t *testing.T, repo *mockUserRepository, store *mockStorage, body []byte) {
				require.NotNil(t, repo.lastUpdated)
				assert.Nil(t, repo.lastUpdated.Picture)
				assert.Equal(t, []string{jackPic}, store.deletedKeys)

				var resp struct {
					Status string      `json:"status"`
					Data   userdb.User `json:"data"`
				}
				require.NoError(t, json.Unmarshal(body, &resp))
				assert.Equal(t, "success", resp.Status)
				assert.Nil(t, resp.Data.Picture)
			},
		},
		{
			name:           "Succeeds even if storage delete fails after DB update",
			authenticated:  true,
			existingPic:    &jackPic,
			mockStorage:    &mockStorage{deleteErr: errors.New("seaweedfs warning")},
			expectedStatus: http.StatusOK,
			verify: func(t *testing.T, repo *mockUserRepository, store *mockStorage, _ []byte) {
				require.NotNil(t, repo.lastUpdated)
				assert.Nil(t, repo.lastUpdated.Picture)
				assert.Equal(t, []string{jackPic}, store.deletedKeys)
			},
		},
		{
			name:           "Missing auth returns 401",
			authenticated:  false,
			existingPic:    &jackPic,
			mockStorage:    &mockStorage{},
			expectedStatus: http.StatusUnauthorized,
			expectInBody:   []string{v1.ErrorToken},
		},
		{
			name:           "User without picture returns 404",
			authenticated:  true,
			existingPic:    nil,
			mockStorage:    &mockStorage{},
			expectedStatus: http.StatusNotFound,
			expectInBody:   []string{"user picture not found"},
		},
		{
			name:           "Nil storage returns 500",
			authenticated:  true,
			existingPic:    &jackPic,
			nilStorage:     true,
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to delete user picture"},
		},
		{
			name:           "Database update failure returns 500 and preserves storage object",
			authenticated:  true,
			existingPic:    &jackPic,
			mockStorage:    &mockStorage{},
			failOnUpdate:   true,
			expectedStatus: http.StatusInternalServerError,
			expectInBody:   []string{"failed to delete user picture"},
			verify: func(t *testing.T, repo *mockUserRepository, store *mockStorage, _ []byte) {
				assert.Nil(t, repo.lastUpdated)
				assert.Empty(t, store.deletedKeys)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fixtures := createUserTestFixtures()
			if tt.existingPic != nil {
				pic := *tt.existingPic
				fixtures[jackID].Picture = &pic
			}
			repo := &mockUserRepository{
				users:        fixtures,
				failOnUpdate: tt.failOnUpdate,
			}

			e := echo.New()
			g := e.Group("/v1")
			if tt.authenticated {
				g.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
					return func(c *echo.Context) error {
						v1.SetActiveUser(c, fixtures[jackID])
						return next(c)
					}
				})
			}

			var store storage.Storage
			if !tt.nilStorage {
				store = tt.mockStorage
			}

			h := &User{
				echo:       g,
				repository: repo,
				storage:    store,
				auditlog:   logger,
			}
			h.initialize()

			req := httptest.NewRequest(http.MethodDelete, "/v1/users/me/picture", nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedStatus, rec.Code)
			for _, exp := range tt.expectInBody {
				assert.Contains(t, rec.Body.String(), exp)
			}
			if tt.verify != nil {
				tt.verify(t, repo, tt.mockStorage, rec.Body.Bytes())
			}
		})
	}
}
