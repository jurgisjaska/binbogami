package log

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jurgisjaska/binbogami/internal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func createTestLoki(rt http.RoundTripper, fallback *bytes.Buffer) *Loki {
	return &Loki{
		endpoint: "http://loki:3100/loki/api/v1/push",
		client:   &http.Client{Transport: rt, Timeout: time.Second},
		fallback: fallback,
	}
}

func TestLokiHandle(t *testing.T) {
	tests := []struct {
		name            string
		status          int
		responseBody    string
		expectErr       bool
		expectFallback  bool
		expectedErrPart string
	}{
		{
			name:   "Accepted push returns no error and writes no fallback",
			status: http.StatusNoContent,
		},
		{
			name:            "Rejected push with 400 returns error and writes fallback",
			status:          http.StatusBadRequest,
			responseBody:    "entry for stream has timestamp too old",
			expectErr:       true,
			expectFallback:  true,
			expectedErrPart: "status 400: entry for stream has timestamp too old",
		},
		{
			name:            "Rate limited push with 429 returns error and writes fallback",
			status:          http.StatusTooManyRequests,
			responseBody:    "ingestion rate limit exceeded",
			expectErr:       true,
			expectFallback:  true,
			expectedErrPart: "status 429",
		},
		{
			name:            "Server error push with 500 returns error and writes fallback",
			status:          http.StatusInternalServerError,
			expectErr:       true,
			expectFallback:  true,
			expectedErrPart: "status 500",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var received lokiPush
			transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
				body, _ := io.ReadAll(r.Body)
				_ = json.Unmarshal(body, &received)
				return &http.Response{
					StatusCode: tt.status,
					Body:       io.NopCloser(strings.NewReader(tt.responseBody)),
					Header:     make(http.Header),
				}, nil
			})

			var fallback bytes.Buffer
			handler := createTestLoki(transport, &fallback).
				WithAttrs([]slog.Attr{slog.String("service", "finance")}).
				WithGroup(GroupAudit)
			logger := slog.New(handler)

			record := slog.NewRecord(time.Now(), slog.LevelWarn, "entry create error: book is closed", 0)
			record.AddAttrs(slog.String("book_id", "5e6f7a8b-9c0d-4e1f-b2a3-4b5c6d7e8f9a"))
			err := logger.Handler().Handle(t.Context(), record)

			require.Len(t, received.Streams, 1)
			assert.Equal(t, "WARN", received.Streams[0].Stream["level"])
			assert.Equal(t, "finance", received.Streams[0].Stream["service"])
			assert.Equal(t, GroupAudit, received.Streams[0].Stream["group"])
			require.Len(t, received.Streams[0].Values, 1)
			assert.Contains(t, received.Streams[0].Values[0][1], "entry create error: book is closed")
			assert.Contains(t, received.Streams[0].Values[0][1], "audit.book_id")

			if tt.expectErr {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.expectedErrPart)
			} else {
				require.NoError(t, err)
			}

			if tt.expectFallback {
				out := fallback.String()
				assert.Contains(t, out, "loki push failed")
				assert.Contains(t, out, "level=WARN")
				assert.Contains(t, out, "service=finance")
				assert.Contains(t, out, "group=audit")
				assert.Contains(t, out, "entry create error: book is closed")
			} else {
				assert.Empty(t, fallback.String())
			}
		})
	}
}

func TestLokiHandleUnreachable(t *testing.T) {
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return nil, errors.New("dial tcp: connection refused")
	})

	var fallback bytes.Buffer
	logger := slog.New(createTestLoki(transport, &fallback).WithGroup(GroupAudit))

	record := slog.NewRecord(time.Now(), slog.LevelError, "entry create error: failed to create entry", 0)
	record.AddAttrs(slog.Int("status", http.StatusInternalServerError))
	err := logger.Handler().Handle(t.Context(), record)

	require.Error(t, err)
	assert.Contains(t, fallback.String(), "loki push failed")
	assert.Contains(t, fallback.String(), "level=ERROR")
	assert.Contains(t, fallback.String(), "group=audit")
	assert.Contains(t, fallback.String(), "entry create error: failed to create entry")
}

func TestLokiHandleNilFallback(t *testing.T) {
	transport := roundTripFunc(func(r *http.Request) (*http.Response, error) {
		return &http.Response{
			StatusCode: http.StatusBadRequest,
			Body:       io.NopCloser(strings.NewReader("bad request")),
			Header:     make(http.Header),
		}, nil
	})

	handler := &Loki{
		endpoint: "http://loki:3100/loki/api/v1/push",
		client:   &http.Client{Transport: transport, Timeout: time.Second},
	}
	record := slog.NewRecord(time.Now(), slog.LevelInfo, "chevron seven locked", 0)

	assert.Error(t, handler.Handle(t.Context(), record))
}

func TestCreateLokiDefaults(t *testing.T) {
	h := CreateLoki(&internal.Connection{Hostname: "loki", Port: 3100})
	assert.Equal(t, "http://loki:3100/loki/api/v1/push", h.endpoint)
	assert.Equal(t, os.Stderr, h.fallback)
}
