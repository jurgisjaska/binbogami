package queue

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockReceiptProcessor struct {
	called        bool
	lastReceiptID uuid.UUID
	lastProcessor string
	err           error
}

func (m *mockReceiptProcessor) Process(_ context.Context, receiptID uuid.UUID, processor string) error {
	m.called = true
	m.lastReceiptID = receiptID
	m.lastProcessor = processor
	return m.err
}

func TestCreateOCR(t *testing.T) {
	tests := []struct {
		name      string
		receiptID uuid.UUID
	}{
		{
			name:      "kgg6 dialer parts invoice",
			receiptID: uuid.MustParse("a0000000-0000-4000-8000-000000000009"),
		},
		{
			name:      "gate room hvac receipt",
			receiptID: uuid.MustParse("a0000000-0000-4000-8000-000000000006"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task, err := CreateOCR(tt.receiptID)
			require.NoError(t, err)
			require.NotNil(t, task)
			assert.Equal(t, TypeOCR, task.Type())

			var payload OCR
			require.NoError(t, json.Unmarshal(task.Payload(), &payload))
			assert.Equal(t, tt.receiptID, payload.ReceiptID)
			assert.NotContains(t, string(task.Payload()), "resource")
		})
	}
}

func TestHandleOCR(t *testing.T) {
	receiptID := uuid.MustParse("a0000000-0000-4000-8000-000000000009")

	tests := []struct {
		name            string
		receiptID       uuid.UUID
		processor       *mockReceiptProcessor
		nilProcessor    bool
		expectErr       bool
		expectSkipRetry bool
	}{
		{
			name:      "handles OCR task via receipt processor",
			receiptID: receiptID,
			processor: &mockReceiptProcessor{},
		},
		{
			name:            "nil receipt ID returns SkipRetry error",
			receiptID:       uuid.Nil,
			processor:       &mockReceiptProcessor{},
			expectErr:       true,
			expectSkipRetry: true,
		},
		{
			name:         "missing processor returns error",
			receiptID:    receiptID,
			nilProcessor: true,
			expectErr:    true,
		},
		{
			name:      "propagates processor error",
			receiptID: receiptID,
			processor: &mockReceiptProcessor{err: errors.New("extraction failed")},
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task, err := CreateOCR(tt.receiptID)
			require.NoError(t, err)

			var proc ReceiptProcessor
			if !tt.nilProcessor {
				proc = tt.processor
			}

			q := &Queue{
				processor: proc,
				auditlog:  slog.New(slog.DiscardHandler),
			}

			err = q.ocr(t.Context(), task)
			if tt.expectErr {
				require.Error(t, err)
				if tt.expectSkipRetry {
					assert.ErrorIs(t, err, asynq.SkipRetry)
				}
				return
			}

			require.NoError(t, err)
			assert.True(t, tt.processor.called)
			assert.Equal(t, receiptID, tt.processor.lastReceiptID)
			assert.Equal(t, TypeOCR, tt.processor.lastProcessor)
		})
	}
}
