package extraction

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	receiptdb "github.com/jurgisjaska/binbogami/internal/database/receipt"
	"github.com/jurgisjaska/binbogami/internal/service/storage"
)

type (
	// Extractor extracts raw text from receipt file bytes.
	Extractor interface {
		Extract(ctx context.Context, data []byte, mimeType string) (string, error)
	}

	// Processor orchestrates end-to-end text extraction for a stored receipt.
	Processor interface {
		Process(ctx context.Context, receiptID uuid.UUID, processor string) error
	}

	// Service coordinates receipt lookups, object storage downloads, extraction engines,
	// and database status/result updates.
	Service struct {
		receipts   receiptdb.ReceiptRepository
		storage    storage.Storage
		extractors map[string]Extractor
		auditlog   *slog.Logger
	}
)

// Process loads the receipt record, downloads its file from storage,
// runs the requested extraction engine, and persists the resulting raw text or error.
func (s *Service) Process(ctx context.Context, receiptID uuid.UUID, processor string) error {
	if receiptID == uuid.Nil {
		s.auditlog.Error("extraction error: missing receipt id", "processor", processor)
		return errors.New("receipt id is required")
	}
	if s.receipts == nil {
		s.auditlog.Error("extraction error: repository missing", "processor", processor, "receipt_id", receiptID)
		return errors.New("receipt repository is not configured")
	}
	if s.storage == nil {
		s.auditlog.Error("extraction error: storage missing", "processor", processor, "receipt_id", receiptID)
		return errors.New("storage client is not configured")
	}

	entity, err := s.receipts.Find(receiptID)
	if err != nil {
		s.auditlog.Error("extraction error: receipt not found", "processor", processor, "receipt_id", receiptID, "error", err.Error())
		return err
	}

	startedAt := time.Now()
	entity.Processor = processor
	entity.Status = receiptdb.StatusProcessing
	entity.Error = nil
	entity.UpdatedAt = &startedAt
	if err := s.receipts.Update(entity); err != nil {
		s.auditlog.Error("extraction error: failed to mark receipt processing", "processor", processor, "receipt_id", receiptID, "error", err.Error())
		return err
	}

	extractor := s.extractors[processor]
	if extractor == nil {
		err := fmt.Errorf("%s extractor is not configured", processor)
		s.auditlog.Error("extraction error: extractor not configured", "processor", processor, "receipt_id", receiptID)
		s.failReceipt(entity, processor, err)
		return err
	}

	data, err := s.storage.Download(ctx, entity.FilePath)
	if err != nil {
		s.auditlog.Error("extraction error: failed to download receipt file", "processor", processor, "receipt_id", receiptID, "file_path", entity.FilePath, "error", err.Error())
		s.failReceipt(entity, processor, err)
		return err
	}

	extracted, err := extractor.Extract(ctx, data, entity.MimeType)
	if err != nil {
		s.auditlog.Error("extraction error: text extraction failed", "processor", processor, "receipt_id", receiptID, "file_path", entity.FilePath, "error", err.Error())
		s.failReceipt(entity, processor, err)
		return err
	}

	completedAt := time.Now()
	entity.RawData = &extracted
	entity.Status = receiptdb.StatusDone
	entity.Error = nil
	entity.ProcessedAt = &completedAt
	entity.UpdatedAt = &completedAt
	if err := s.receipts.Update(entity); err != nil {
		s.auditlog.Error("extraction error: failed to persist extracted text", "processor", processor, "receipt_id", receiptID, "error", err.Error())
		return err
	}

	s.auditlog.Info("receipt processed", "processor", processor, "receipt_id", receiptID, "file_path", entity.FilePath, "chars", len(extracted))
	return nil
}

func (s *Service) failReceipt(entity *receiptdb.Receipt, processor string, cause error) {
	failedAt := time.Now()
	errMsg := cause.Error()
	entity.Status = receiptdb.StatusFailed
	entity.Error = &errMsg
	entity.ProcessedAt = &failedAt
	entity.UpdatedAt = &failedAt
	if updateErr := s.receipts.Update(entity); updateErr != nil {
		s.auditlog.Warn("extraction error: failed to mark receipt failed", "processor", processor, "receipt_id", entity.Id, "error", updateErr.Error())
	}
}

// CreateService initializes an extraction Service backed by the receipt repository,
// object storage client, and a map of named extraction engines (e.g. "ocr", "ai").
func CreateService(db *sqlx.DB, store storage.Storage, auditlog *slog.Logger, extractors map[string]Extractor) *Service {
	if auditlog == nil {
		auditlog = slog.Default()
	}

	var repo receiptdb.ReceiptRepository
	if db != nil {
		repo = receiptdb.CreateReceipt(db)
	}

	registered := make(map[string]Extractor, len(extractors))
	for name, ext := range extractors {
		if ext != nil {
			registered[name] = ext
		}
	}

	return &Service{
		receipts:   repo,
		storage:    store,
		extractors: registered,
		auditlog:   auditlog,
	}
}
