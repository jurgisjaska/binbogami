package queue

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
)

type (
	AI struct {
		ReceiptID uuid.UUID `json:"receipt_id"`
	}
)

// CreateAI builds an Asynq AI task for the given receipt UUID.
func CreateAI(receiptID uuid.UUID) (*asynq.Task, error) {
	payload, err := json.Marshal(AI{ReceiptID: receiptID})
	if err != nil {
		return nil, err
	}

	return asynq.NewTask(TypeAI, payload), nil
}

func (q *Queue) ai(c context.Context, t *asynq.Task) error {
	q.auditlog.Info("handling AI task")

	var p AI
	if err := json.Unmarshal(t.Payload(), &p); err != nil {
		q.auditlog.Error("queue ai error: json unmarshal failed", "error", err.Error())
		return err
	}

	return q.handle(c, p.ReceiptID, TypeAI)
}
