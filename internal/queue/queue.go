package queue

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

const (
	TypeOCR string = "ocr"
	TypeAI  string = "ai"
)

type (
	// ReceiptProcessor handles receipt extraction for a given processor type (e.g. "ocr", "ai").
	ReceiptProcessor interface {
		Process(ctx context.Context, receiptID uuid.UUID, processor string) error
	}

	Queue struct {
		mux       *asynq.ServeMux
		processor ReceiptProcessor
		auditlog  *slog.Logger
	}
)

func (q *Queue) initialize() *Queue {
	if q.auditlog == nil {
		q.auditlog = slog.Default()
	}

	q.mux.HandleFunc(TypeOCR, q.ocr)
	q.mux.HandleFunc(TypeAI, q.ai)

	return q
}

func (q *Queue) handle(ctx context.Context, receiptID uuid.UUID, processor string) error {
	if receiptID == uuid.Nil {
		err := errors.New("receipt id is required")
		q.auditlog.Error("queue handle error: missing receipt id", "processor", processor)
		return fmt.Errorf("%w: %v", asynq.SkipRetry, err)
	}
	if q.processor == nil {
		err := errors.New("receipt processor is not configured")
		q.auditlog.Error("queue handle error: processor missing", "processor", processor, "receipt_id", receiptID)
		return err
	}

	return q.processor.Process(ctx, receiptID, processor)
}

// CreateQueue initializes a Queue instance and registers task handlers for OCR and AI processing tasks.
func CreateQueue(m *asynq.ServeMux, p ReceiptProcessor, auditlog *slog.Logger) *Queue {
	return (&Queue{
		mux:       m,
		processor: p,
		auditlog:  auditlog,
	}).initialize()
}
