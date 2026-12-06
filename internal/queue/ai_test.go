package queue

import (
	"encoding/json"
	"errors"
	"log/slog"
	"testing"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateAI(t *testing.T) {
	tests := []struct {
		name      string
		receiptID uuid.UUID
	}{
		{
			name:      "abydos cartouche tablet scan",
			receiptID: uuid.MustParse("a0000000-0000-4000-8000-000000000002"),
		},
		{
			name:      "iris blade second replacement pdf",
			receiptID: uuid.MustParse("a0000000-0000-4000-8000-00000000000a"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task, err := CreateAI(tt.receiptID)
			require.NoError(t, err)
			require.NotNil(t, task)
			assert.Equal(t, TypeAI, task.Type())

			var payload AI
			require.NoError(t, json.Unmarshal(task.Payload(), &payload))
			assert.Equal(t, tt.receiptID, payload.ReceiptID)
			assert.NotContains(t, string(task.Payload()), "resource")
		})
	}
}

func TestHandleAI(t *testing.T) {
	receiptID := uuid.MustParse("a0000000-0000-4000-8000-00000000000a")

	tests := []struct {
		name            string
		receiptID       uuid.UUID
		processor       *mockReceiptProcessor
		expectErr       bool
		expectSkipRetry bool
	}{
		{
			name:      "handles AI task via receipt processor",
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
			name:      "propagates processor error",
			receiptID: receiptID,
			processor: &mockReceiptProcessor{err: errors.New("gemini quota exceeded")},
			expectErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			task, err := CreateAI(tt.receiptID)
			require.NoError(t, err)

			q := CreateQueue(asynq.NewServeMux(), tt.processor, slog.New(slog.DiscardHandler))

			err = q.ai(t.Context(), task)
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
			assert.Equal(t, TypeAI, tt.processor.lastProcessor)
		})
	}
}
