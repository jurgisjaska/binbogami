package ocr

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/otiai10/gosseract/v2"
)

type Tesseract struct {
	mu       sync.Mutex
	client   *gosseract.Client
	auditlog *slog.Logger
}

// Extract extracts text from raw image bytes using Tesseract.
func (t *Tesseract) Extract(ctx context.Context, data []byte, mimeType string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if len(data) == 0 {
		return "", errors.New("image data is empty")
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	t.auditlog.Info("extracting text from receipt", "engine", "tesseract", "mime_type", mimeType, "bytes", len(data))

	if err := t.client.SetImageFromBytes(data); err != nil {
		return "", err
	}

	text, err := t.client.Text()
	if err != nil {
		return "", err
	}

	t.auditlog.Info("text extracted from receipt", "engine", "tesseract", "mime_type", mimeType, "chars", len(text))

	return text, nil
}

func (t *Tesseract) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()

	return t.client.Close()
}

// CreateTesseract initializes a Tesseract OCR engine with specified logging and default configurations.
func CreateTesseract(auditlog *slog.Logger) *Tesseract {
	client := gosseract.NewClient()
	_ = client.SetLanguage("lit", "eng")
	_ = client.SetPageSegMode(gosseract.PSM_SINGLE_COLUMN)
	_ = client.SetVariable("preserve_interword_spaces", "1")

	return &Tesseract{client: client, auditlog: auditlog}
}
