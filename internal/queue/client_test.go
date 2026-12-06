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

type mockAsynqClient struct {
	lastTask   *asynq.Task
	enqueueErr error
	closed     bool
	closeErr   error
}

func (m *mockAsynqClient) EnqueueContext(_ context.Context, task *asynq.Task, _ ...asynq.Option) (*asynq.TaskInfo, error) {
	m.lastTask = task
	if m.enqueueErr != nil {
		return nil, m.enqueueErr
	}
	return &asynq.TaskInfo{ID: "sg1-task-001", Type: task.Type()}, nil
}

func (m *mockAsynqClient) Close() error {
	m.closed = true
	return m.closeErr
}

func TestClientEnqueueOCR(t *testing.T) {
	receiptID := uuid.MustParse("a0000000-0000-4000-8000-00000000000a")

	tests := []struct {
		name       string
		enqueueErr error
		expectErr  bool
	}{
		{
			name:      "enqueues OCR task successfully",
			expectErr: false,
		},
		{
			name:       "returns error when Redis enqueue fails",
			enqueueErr: errors.New("redis connection refused"),
			expectErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockAsynqClient{enqueueErr: tt.enqueueErr}
			client := &Client{
				client:   mock,
				auditlog: slog.New(slog.DiscardHandler),
			}

			err := client.EnqueueOCR(t.Context(), receiptID)
			if tt.expectErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, mock.lastTask)
			assert.Equal(t, TypeOCR, mock.lastTask.Type())

			var payload OCR
			require.NoError(t, json.Unmarshal(mock.lastTask.Payload(), &payload))
			assert.Equal(t, receiptID, payload.ReceiptID)

			require.NoError(t, client.Close())
			assert.True(t, mock.closed)
		})
	}
}

func TestClientEnqueueAI(t *testing.T) {
	receiptID := uuid.MustParse("a0000000-0000-4000-8000-00000000000c")

	tests := []struct {
		name       string
		enqueueErr error
		expectErr  bool
	}{
		{
			name:      "enqueues AI task successfully",
			expectErr: false,
		},
		{
			name:       "returns error when Redis enqueue fails",
			enqueueErr: errors.New("redis connection refused"),
			expectErr:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mock := &mockAsynqClient{enqueueErr: tt.enqueueErr}
			client := &Client{
				client:   mock,
				auditlog: slog.New(slog.DiscardHandler),
			}

			err := client.EnqueueAI(t.Context(), receiptID)
			if tt.expectErr {
				require.Error(t, err)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, mock.lastTask)
			assert.Equal(t, TypeAI, mock.lastTask.Type())

			var payload AI
			require.NoError(t, json.Unmarshal(mock.lastTask.Payload(), &payload))
			assert.Equal(t, receiptID, payload.ReceiptID)

			require.NoError(t, client.Close())
			assert.True(t, mock.closed)
		})
	}
}
