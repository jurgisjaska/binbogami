package openapi_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path"
	"strings"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/jurgisjaska/binbogami/internal/api/openapi"
	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func loadEmbeddedSpec(t *testing.T, name string) *openapi3.T {
	t.Helper()

	loader := openapi3.NewLoader()
	loader.IsExternalRefsAllowed = true
	loader.ReadFromURIFunc = func(_ *openapi3.Loader, uri *url.URL) ([]byte, error) {
		clean := strings.TrimPrefix(path.Clean(uri.Path), "/")
		return openapi.Files.ReadFile(clean)
	}

	data, err := openapi.Files.ReadFile(name)
	require.NoError(t, err)

	doc, err := loader.LoadFromDataWithPath(data, &url.URL{Path: "/" + name})
	require.NoError(t, err)

	err = doc.Validate(
		context.Background(),
		openapi3.EnableExamplesValidation(),
	)
	require.NoError(t, err)

	return doc
}

func TestEmbeddedSpecsValid(t *testing.T) {
	tests := []struct {
		name string
		file string
	}{
		{
			name: "common components spec is valid OpenAPI 3.0.3",
			file: openapi.CommonSpec,
		},
		{
			name: "auth service spec is valid OpenAPI 3.0.3",
			file: string(openapi.Auth),
		},
		{
			name: "receipt service spec is valid OpenAPI 3.0.3",
			file: string(openapi.Receipt),
		},
		{
			name: "user service spec is valid OpenAPI 3.0.3",
			file: string(openapi.User),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			doc := loadEmbeddedSpec(t, tt.file)
			assert.Equal(t, "3.0.3", doc.OpenAPI)
		})
	}
}

func TestRegister(t *testing.T) {
	specs := []struct {
		name string
		spec openapi.Spec
	}{
		{
			name: "auth service spec",
			spec: openapi.Auth,
		},
		{
			name: "receipt service spec",
			spec: openapi.Receipt,
		},
		{
			name: "user service spec",
			spec: openapi.User,
		},
	}

	for _, sc := range specs {
		t.Run("serves "+sc.name+" and common components spec", func(t *testing.T) {
			e := echo.New()
			require.NoError(t, openapi.Register(e, sc.spec))

			wantSpec, err := openapi.Files.ReadFile(string(sc.spec))
			require.NoError(t, err)
			wantCommon, err := openapi.Files.ReadFile(openapi.CommonSpec)
			require.NoError(t, err)

			tests := []struct {
				name     string
				path     string
				wantBody []byte
			}{
				{
					name:     "GET /openapi.yaml returns " + string(sc.spec),
					path:     "/openapi.yaml",
					wantBody: wantSpec,
				},
				{
					name:     "GET /common.yaml returns common.yaml",
					path:     "/common.yaml",
					wantBody: wantCommon,
				},
			}

			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					req := httptest.NewRequest(http.MethodGet, tt.path, nil)
					rec := httptest.NewRecorder()
					e.ServeHTTP(rec, req)

					assert.Equal(t, http.StatusOK, rec.Code)
					assert.Equal(t, openapi.ContentTypeYAML, rec.Header().Get(echo.HeaderContentType))
					assert.Equal(t, tt.wantBody, rec.Body.Bytes())
				})
			}
		})
	}

	t.Run("returns error for unknown spec", func(t *testing.T) {
		e := echo.New()
		err := openapi.Register(e, openapi.Spec("missing.yaml"))
		assert.Error(t, err)
	})
}
