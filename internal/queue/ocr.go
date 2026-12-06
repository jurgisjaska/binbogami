package queue

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

type (
	OCR struct {
		ReceiptID uuid.UUID `json:"receipt_id"`
	}
)

// CreateOCR builds an Asynq OCR task for the given receipt UUID.
func CreateOCR(receiptID uuid.UUID) (*asynq.Task, error) {
	payload, err := json.Marshal(OCR{ReceiptID: receiptID})
	if err != nil {
		return nil, err
	}

	return asynq.NewTask(TypeOCR, payload), nil
}

func (q *Queue) ocr(c context.Context, t *asynq.Task) error {
	q.auditlog.Info("handling OCR task")

	var p OCR
	if err := json.Unmarshal(t.Payload(), &p); err != nil {
		q.auditlog.Error("queue ocr error: json unmarshal failed", "error", err.Error())
		return err
	}

	return q.handle(c, p.ReceiptID, TypeOCR)
}
