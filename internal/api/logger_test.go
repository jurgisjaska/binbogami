package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRequestLevel(t *testing.T) {
	tests := []struct {
		name     string
		status   int
		expected slog.Level
	}{
		{name: "200 OK is info", status: http.StatusOK, expected: slog.LevelInfo},
		{name: "302 redirect is info", status: http.StatusFound, expected: slog.LevelInfo},
		{name: "400 bad request is warn", status: http.StatusBadRequest, expected: slog.LevelWarn},
		{name: "401 unauthorized is warn", status: http.StatusUnauthorized, expected: slog.LevelWarn},
		{name: "404 not found is warn", status: http.StatusNotFound, expected: slog.LevelWarn},
		{name: "422 unprocessable entity is warn", status: http.StatusUnprocessableEntity, expected: slog.LevelWarn},
		{name: "429 too many requests is warn", status: http.StatusTooManyRequests, expected: slog.LevelWarn},
		{name: "500 internal server error is error", status: http.StatusInternalServerError, expected: slog.LevelError},
		{name: "503 service unavailable is error", status: http.StatusServiceUnavailable, expected: slog.LevelError},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.expected, RequestLevel(tt.status))
		})
	}
}

func TestRequestLogger(t *testing.T) {
	tests := []struct {
		name          string
		method        string
		target        string
		route         string
		handler       echo.HandlerFunc
		expectedLevel string
		expectedCode  int
		expectedError string
	}{
		{
			name:   "Successful JSON response logs at info",
			method: http.MethodGet,
			target: "/v1/entries",
			route:  "/v1/entries",
			handler: func(c *echo.Context) error {
				return c.JSON(http.StatusOK, Success([]string{"Chevron seven locked"}, CreateRequest(c)))
			},
			expectedLevel: "INFO",
			expectedCode:  http.StatusOK,
		},
		{
			name:   "Handler responding with 422 JSON logs at warn",
			method: http.MethodPost,
			target: "/v1/entries",
			route:  "/v1/entries",
			handler: func(c *echo.Context) error {
				return c.JSON(http.StatusUnprocessableEntity, Error("book is closed"))
			},
			expectedLevel: "WARN",
			expectedCode:  http.StatusUnprocessableEntity,
		},
		{
			name:   "Handler responding with 500 JSON logs at error",
			method: http.MethodPut,
			target: "/v1/entries/10000000-0000-4000-8000-000000000001",
			route:  "/v1/entries/:id",
			handler: func(c *echo.Context) error {
				return c.JSON(http.StatusInternalServerError, Error("failed to update entry"))
			},
			expectedLevel: "ERROR",
			expectedCode:  http.StatusInternalServerError,
		},
		{
			name:   "Returned echo HTTP error logs status and error at warn",
			method: http.MethodGet,
			target: "/v1/entries",
			route:  "/v1/entries",
			handler: func(c *echo.Context) error {
				return echo.NewHTTPError(http.StatusUnauthorized, "missing or malformed jwt")
			},
			expectedLevel: "WARN",
			expectedCode:  http.StatusUnauthorized,
			expectedError: "missing or malformed jwt",
		},
		{
			name:   "Returned plain error logs at error with 500",
			method: http.MethodDelete,
			target: "/v1/entries/10000000-0000-4000-8000-000000000001",
			route:  "/v1/entries/:id",
			handler: func(c *echo.Context) error {
				return errors.New("goa'uld sabotage in the database layer")
			},
			expectedLevel: "ERROR",
			expectedCode:  http.StatusInternalServerError,
			expectedError: "goa'uld sabotage in the database layer",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var buf bytes.Buffer
			logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))

			e := echo.New()
			e.HTTPErrorHandler = CustomHTTPErrorHandler
			e.Use(RequestLogger(logger))
			e.Add(tt.method, tt.route, tt.handler)

			req := httptest.NewRequest(tt.method, tt.target, nil)
			rec := httptest.NewRecorder()
			e.ServeHTTP(rec, req)

			assert.Equal(t, tt.expectedCode, rec.Code)

			var record map[string]any
			require.NoError(t, json.Unmarshal(buf.Bytes(), &record), buf.String())
			assert.Equal(t, "http request", record["msg"])
			assert.Equal(t, tt.expectedLevel, record["level"])
			assert.Equal(t, tt.method, record["method"])
			assert.Equal(t, tt.target, record["uri"])
			assert.Equal(t, tt.route, record["route"])
			assert.Equal(t, float64(tt.expectedCode), record["status"])
			if tt.expectedError != "" {
				assert.Contains(t, record["error"], tt.expectedError)
			} else {
				assert.NotContains(t, record, "error")
			}
		})
	}
}

func TestRequestLoggerUnknownRoute(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))

	e := echo.New()
	e.HTTPErrorHandler = CustomHTTPErrorHandler
	e.Use(RequestLogger(logger))
	e.GET("/v1/entries", func(c *echo.Context) error { return c.NoContent(http.StatusOK) })

	req := httptest.NewRequest(http.MethodGet, "/v1/stargates", nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	assert.Equal(t, http.StatusNotFound, rec.Code)

	var record map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &record), buf.String())
	assert.Equal(t, "WARN", record["level"])
	assert.Equal(t, float64(http.StatusNotFound), record["status"])
	assert.Equal(t, "/v1/stargates", record["uri"])
}
