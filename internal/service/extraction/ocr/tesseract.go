package ocr

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/otiai10/gosseract/v2"
)

type Tesseract struct {
	mu       sync.Mutex
	client   *gosseract.Client
	pdf      pdfRenderer
	auditlog *slog.Logger
}

// Extract extracts text from raw image or PDF bytes using Tesseract.
// PDF documents are rasterized page-by-page before running OCR.
func (t *Tesseract) Extract(ctx context.Context, data []byte, mimeType string) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if len(data) == 0 {
		return "", errors.New("image data is empty")
	}

	detectedMime := http.DetectContentType(data)
	effectiveMime := strings.TrimSpace(mimeType)
	if effectiveMime == "" {
		effectiveMime = detectedMime
	}

	t.auditlog.Info("extracting text from receipt", "engine", "tesseract", "mime_type", effectiveMime, "bytes", len(data))

	if isPDF(effectiveMime, detectedMime) {
		return t.extractPDF(ctx, data, effectiveMime)
	}

	if err := validateImageBytes(data, detectedMime); err != nil {
		return "", err
	}

	text, err := t.recognizeImageBytes(data)
	if err != nil {
		return "", err
	}

	t.auditlog.Info("text extracted from receipt", "engine", "tesseract", "mime_type", effectiveMime, "chars", len(text))

	return text, nil
}

func (t *Tesseract) extractPDF(ctx context.Context, data []byte, mimeType string) (string, error) {
	if t.pdf == nil {
		return "", errors.New("pdf renderer is not configured")
	}

	pages, err := t.pdf.RenderPages(ctx, data)
	if err != nil {
		return "", err
	}
	if len(pages) == 0 {
		return "", errors.New("pdf document has no pages")
	}

	extractedPages := make([]string, 0, len(pages))
	for i, pagePNG := range pages {
		if err := ctx.Err(); err != nil {
			return "", err
		}

		pageText, err := t.recognizeImageBytes(pagePNG)
		if err != nil {
			return "", fmt.Errorf("failed to extract text from pdf page %d: %w", i+1, err)
		}

		if trimmed := strings.TrimSpace(pageText); trimmed != "" {
			extractedPages = append(extractedPages, trimmed)
		}
	}

	text := strings.Join(extractedPages, "\n\n")
	t.auditlog.Info("text extracted from receipt", "engine", "tesseract", "mime_type", mimeType, "pages", len(pages), "chars", len(text))

	return text, nil
}

func (t *Tesseract) recognizeImageBytes(data []byte) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if t.client == nil {
		return "", errors.New("tesseract client is closed")
	}

	if err := t.client.SetImageFromBytes(data); err != nil {
		return "", err
	}

	return t.client.Text()
}

func isPDF(mimeType, detectedMime string) bool {
	return strings.EqualFold(strings.TrimSpace(mimeType), pdfMimeType) || detectedMime == pdfMimeType
}

// validateImageBytes rejects non-image payloads and malformed headers before
// handing bytes to gosseract, whose SetImageFromBytes silently ignores NULL
// Leptonica decode results.
func validateImageBytes(data []byte, detectedMime string) error {
	if !strings.HasPrefix(detectedMime, "image/") {
		return fmt.Errorf("unsupported image format: %s", detectedMime)
	}

	switch detectedMime {
	case "image/png", "image/jpeg", "image/gif":
		if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil {
			return fmt.Errorf("invalid %s image data: %w", detectedMime, err)
		}
	}

	return nil
}

func (t *Tesseract) Close() error {
	t.mu.Lock()
	defer t.mu.Unlock()

	var errs []error
	if t.client != nil {
		if err := t.client.Close(); err != nil {
			errs = append(errs, err)
		}
		t.client = nil
	}
	if t.pdf != nil {
		if err := t.pdf.Close(); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

// CreateTesseract initializes a Tesseract OCR engine with specified logging and default configurations.
func CreateTesseract(auditlog *slog.Logger) *Tesseract {
	if auditlog == nil {
		auditlog = slog.Default()
	}

	client := gosseract.NewClient()
	_ = client.SetLanguage("lit", "eng")
	// Set tessedit_pageseg_mode via SetVariable because gosseract applies
	// SetPageSegMode before TessBaseAPI::Init(), which resets PSM to its default.
	_ = client.SetVariable("tessedit_pageseg_mode", strconv.Itoa(int(gosseract.PSM_SINGLE_COLUMN)))
	_ = client.SetVariable("preserve_interword_spaces", "1")
	_ = client.SetVariable("user_defined_dpi", "300")

	return &Tesseract{
		client:   client,
		pdf:      createPDFRenderer(),
		auditlog: auditlog,
	}
}
