package queue

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/google/uuid"
	"github.com/hibiken/asynq"
	"github.com/jurgisjaska/binbogami/internal"
)

type (
	// Enqueuer publishes background processing tasks to the worker queue.
	Enqueuer interface {
		EnqueueOCR(ctx context.Context, receiptID uuid.UUID) error
		EnqueueAI(ctx context.Context, receiptID uuid.UUID) error
		Close() error
	}

	asynqEnqueuer interface {
		EnqueueContext(ctx context.Context, task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error)
		Close() error
	}

	// Client wraps an Asynq Redis client for enqueuing tasks.
	Client struct {
		client   asynqEnqueuer
		auditlog *slog.Logger
	}
)

// EnqueueOCR creates and enqueues an OCR task for the uploaded receipt.
func (c *Client) EnqueueOCR(ctx context.Context, receiptID uuid.UUID) error {
	task, err := CreateOCR(receiptID)
	if err != nil {
		c.auditlog.Error("queue enqueue ocr error: task creation failed", "receipt_id", receiptID, "error", err.Error())
		return err
	}

	return c.enqueue(ctx, TypeOCR, task, receiptID)
}

// EnqueueAI creates and enqueues an AI task for the uploaded receipt.
func (c *Client) EnqueueAI(ctx context.Context, receiptID uuid.UUID) error {
	task, err := CreateAI(receiptID)
	if err != nil {
		c.auditlog.Error("queue enqueue ai error: task creation failed", "receipt_id", receiptID, "error", err.Error())
		return err
	}

	return c.enqueue(ctx, TypeAI, task, receiptID)
}

func (c *Client) enqueue(ctx context.Context, taskType string, task *asynq.Task, receiptID uuid.UUID) error {
	info, err := c.client.EnqueueContext(ctx, task)
	if err != nil {
		c.auditlog.Error(fmt.Sprintf("queue enqueue %s error: enqueue failed", taskType), "receipt_id", receiptID, "error", err.Error())
		return err
	}

	var taskID string
	if info != nil {
		taskID = info.ID
	}

	c.auditlog.Info(fmt.Sprintf("%s task enqueued", taskType), "task_id", taskID, "receipt_id", receiptID)
	return nil
}

// Close closes the underlying Asynq client connection.
func (c *Client) Close() error {
	return c.client.Close()
}

// CreateClient initializes an Asynq queue Client backed by Redis.
func CreateClient(cfg *internal.Redis, auditlog *slog.Logger) *Client {
	if auditlog == nil {
		auditlog = slog.Default()
	}

	opt := asynq.RedisClientOpt{}
	if cfg != nil && cfg.Connection != nil {
		opt.Addr = fmt.Sprintf("%s:%d", cfg.Connection.Hostname, cfg.Connection.Port)
		opt.Username = cfg.Connection.Username
		opt.Password = cfg.Connection.Password
	}

	return &Client{
		client:   asynq.NewClient(opt),
		auditlog: auditlog,
	}
}
