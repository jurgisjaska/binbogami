package receipt

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/jurgisjaska/binbogami/internal/api"
	receiptdb "github.com/jurgisjaska/binbogami/internal/database/receipt"
	v1 "github.com/jurgisjaska/binbogami/internal/handlers/v1"
	"github.com/jurgisjaska/binbogami/internal/queue"
	"github.com/jurgisjaska/binbogami/internal/service/storage"
	"github.com/labstack/echo/v5"
)

const (
	formFieldFile      = "file"
	formFieldProcessor = "processor"
	maxUploadBytes     = 20 << 20 // 20 MiB
	maxFileNameLen     = 255
)

var allowedMimeTypes = map[string]string{
	"image/jpeg":      ".jpg",
	"image/png":       ".png",
	"image/webp":      ".webp",
	"image/gif":       ".gif",
	"image/bmp":       ".bmp",
	"application/pdf": ".pdf",
}

type Receipt struct {
	echo       *echo.Group
	database   *sqlx.DB
	repository receiptdb.ReceiptRepository
	storage    storage.Storage
	enqueuer   queue.Enqueuer
	auditlog   *slog.Logger
	maxBytes   int64
}

func (h *Receipt) initialize() *Receipt {
	if h.repository == nil {
		h.repository = receiptdb.CreateReceipt(h.database)
	}
	if h.maxBytes <= 0 {
		h.maxBytes = maxUploadBytes
	}

	h.echo.GET("/receipts", h.index)
	h.echo.GET("/receipts/:id", h.show)
	h.echo.GET("/receipts/:id/file", h.file)
	h.echo.POST("/receipts", h.create)
	h.echo.POST("/receipts/:id/retry", h.retry)
	h.echo.DELETE("/receipts/:id", h.destroy)

	return h
}

func (h *Receipt) index(c *echo.Context) error {
	request := api.CreateRequest(c)

	receipts, total, err := h.repository.FindMany(request)
	if err != nil {
		h.auditlog.Warn("receipt index error: failed to find receipts", "error", err.Error())
		return c.JSON(http.StatusInternalServerError, api.Error("failed to find receipts"))
	}

	return c.JSON(http.StatusOK, api.Success(receipts, request, total))
}

func (h *Receipt) show(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("receipt show error: incorrect receipt", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect receipt"))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("receipt show error: receipt not found", "error", err.Error(), "receipt_id", id)
		return c.JSON(http.StatusNotFound, api.Error("receipt not found"))
	}

	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

// file streams the stored receipt image or PDF directly from object storage.
// Pass ?download=true (or ?download=1) to return Content-Disposition: attachment instead of inline.
func (h *Receipt) file(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("receipt file error: incorrect receipt", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect receipt"))
	}

	if h.storage == nil {
		h.auditlog.Error("receipt file error: storage not configured", "receipt_id", id)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to retrieve receipt file"))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("receipt file error: receipt not found", "error", err.Error(), "receipt_id", id)
		return c.JSON(http.StatusNotFound, api.Error("receipt not found"))
	}

	obj, err := h.storage.Open(c.Request().Context(), entity.FilePath)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			h.auditlog.Warn("receipt file error: stored object not found", "receipt_id", id, "file_path", entity.FilePath)
			return c.JSON(http.StatusNotFound, api.Error("receipt file not found"))
		}
		h.auditlog.Error("receipt file error: failed to open stored object", "error", err.Error(), "receipt_id", id, "file_path", entity.FilePath)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to retrieve receipt file"))
	}
	defer func() { _ = obj.Body.Close() }()

	contentType := entity.MimeType
	if contentType == "" {
		contentType = obj.ContentType
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	disposition := "inline"
	if isDownloadRequested(c.QueryParam("download")) {
		disposition = "attachment"
	}

	fileName := sanitizeFileName(entity.FileName, entity.ID.String())
	header := c.Response().Header()
	header.Set(echo.HeaderContentDisposition, mime.FormatMediaType(disposition, map[string]string{"filename": fileName}))
	header.Set(echo.HeaderXContentTypeOptions, "nosniff")
	header.Set(echo.HeaderCacheControl, "private, max-age=3600")
	if obj.ContentLength > 0 {
		header.Set(echo.HeaderContentLength, strconv.FormatInt(obj.ContentLength, 10))
	}

	return c.Stream(http.StatusOK, contentType, obj.Body)
}

func isDownloadRequested(raw string) bool {
	val := strings.ToLower(strings.TrimSpace(raw))
	return val == "true" || val == "1"
}

// create accepts a multipart receipt image or PDF upload, stores it in S3-compatible storage,
// records metadata in the database, and enqueues an OCR or AI processing task for the worker.
func (h *Receipt) create(c *echo.Context) error {
	userID, err := v1.UserID(c)
	if err != nil {
		h.auditlog.Warn("receipt create error: invalid authentication token")
		return c.JSON(http.StatusUnauthorized, api.Error(v1.ErrorToken))
	}

	processor, err := resolveProcessor(c)
	if err != nil {
		h.auditlog.Warn("receipt create error: unsupported processor", "error", err.Error(), "user_id", userID)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("unsupported receipt processor"))
	}

	fileHeader, err := c.FormFile(formFieldFile)
	if err != nil {
		h.auditlog.Warn("receipt create error: missing file", "error", err.Error(), "user_id", userID)
		return c.JSON(http.StatusBadRequest, api.Error("receipt file is required"))
	}

	limit := h.maxBytes
	if limit <= 0 {
		limit = maxUploadBytes
	}

	if fileHeader.Size > limit {
		h.auditlog.Warn("receipt create error: file too large", "size", fileHeader.Size, "limit", limit, "user_id", userID)
		return c.JSON(http.StatusRequestEntityTooLarge, api.Error("receipt file exceeds maximum allowed size"))
	}

	src, err := fileHeader.Open()
	if err != nil {
		h.auditlog.Warn("receipt create error: failed to open uploaded file", "error", err.Error(), "user_id", userID)
		return c.JSON(http.StatusBadRequest, api.Error("failed to read receipt file"))
	}
	defer func() { _ = src.Close() }()

	data, err := io.ReadAll(io.LimitReader(src, limit+1))
	if err != nil {
		h.auditlog.Warn("receipt create error: failed to read uploaded file", "error", err.Error(), "user_id", userID)
		return c.JSON(http.StatusBadRequest, api.Error("failed to read receipt file"))
	}

	if int64(len(data)) > limit {
		h.auditlog.Warn("receipt create error: file too large", "size", len(data), "limit", limit, "user_id", userID)
		return c.JSON(http.StatusRequestEntityTooLarge, api.Error("receipt file exceeds maximum allowed size"))
	}

	if len(data) == 0 {
		h.auditlog.Warn("receipt create error: empty file", "user_id", userID)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("receipt file is empty"))
	}

	mimeType := http.DetectContentType(data)
	ext, ok := allowedMimeTypes[mimeType]
	if !ok {
		h.auditlog.Warn("receipt create error: unsupported file type", "mime_type", mimeType, "user_id", userID)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("unsupported receipt file type"))
	}

	id := uuid.New()
	now := time.Now()
	fileName := sanitizeFileName(fileHeader.Filename, id.String()+ext)
	objectKey := fmt.Sprintf("receipts/%04d/%02d/%s%s", now.Year(), now.Month(), id.String(), ext)

	ctx := c.Request().Context()
	storedPath, err := h.storage.Upload(ctx, objectKey, bytes.NewReader(data), mimeType)
	if err != nil {
		h.auditlog.Error("receipt create error: failed to upload receipt to storage", "error", err.Error(), "receipt_id", id, "user_id", userID)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to store receipt file"))
	}

	entity := &receiptdb.Receipt{
		ID:          id,
		FilePath:    storedPath,
		FileName:    fileName,
		MimeType:    mimeType,
		Processor:   processor,
		Status:      receiptdb.StatusPending,
		CreatedByID: userID,
		CreatedAt:   now,
	}

	if err := h.repository.Create(entity); err != nil {
		h.auditlog.Error("receipt create error: failed to persist receipt", "error", err.Error(), "receipt_id", id, "user_id", userID)
		if delErr := h.storage.Delete(ctx, storedPath); delErr != nil {
			h.auditlog.Warn("receipt create cleanup error: failed to delete orphaned file", "error", delErr.Error(), "key", storedPath)
		}
		return c.JSON(http.StatusInternalServerError, api.Error("failed to create receipt"))
	}

	if enqueueErr := h.enqueueProcessing(ctx, processor, entity.ID); enqueueErr != nil {
		h.auditlog.Error("receipt create error: failed to enqueue processing task", "processor", processor, "error", enqueueErr.Error(), "receipt_id", entity.ID, "user_id", userID)
		entity.Status = receiptdb.StatusFailed
		entity.Error = new(enqueueErr.Error())
		entity.UpdatedAt = new(time.Now())
		if updateErr := h.repository.Update(entity); updateErr != nil {
			h.auditlog.Warn("receipt create cleanup error: failed to mark receipt as failed", "error", updateErr.Error(), "receipt_id", entity.ID)
		}
		return c.JSON(http.StatusInternalServerError, api.Error("failed to enqueue receipt processing"))
	}

	h.auditlog.Info("receipt uploaded", "receipt_id", entity.ID, "file_path", entity.FilePath, "mime_type", entity.MimeType, "processor", processor, "user_id", userID)
	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

// retry enqueues a new processing task for a failed receipt without modifying
// the originally uploaded file or database record.
func (h *Receipt) retry(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("receipt retry error: incorrect receipt", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect receipt"))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("receipt retry error: receipt not found", "error", err.Error(), "receipt_id", id)
		return c.JSON(http.StatusNotFound, api.Error("receipt not found"))
	}

	if entity.Status != receiptdb.StatusFailed {
		h.auditlog.Warn("receipt retry error: receipt is not failed", "receipt_id", id, "status", entity.Status)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("only failed receipts can be retried"))
	}

	processor, err := resolveRetryProcessor(c, entity.Processor)
	if err != nil {
		h.auditlog.Warn("receipt retry error: unsupported processor", "error", err.Error(), "receipt_id", id)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("unsupported receipt processor"))
	}

	if enqueueErr := h.enqueueProcessing(c.Request().Context(), processor, entity.ID); enqueueErr != nil {
		h.auditlog.Error("receipt retry error: failed to enqueue processing task", "processor", processor, "error", enqueueErr.Error(), "receipt_id", entity.ID)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to enqueue receipt processing"))
	}

	h.auditlog.Info("receipt retry enqueued", "receipt_id", entity.ID, "file_path", entity.FilePath, "processor", processor)
	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

func (h *Receipt) enqueueProcessing(ctx context.Context, processor string, receiptID uuid.UUID) error {
	if h.enqueuer == nil {
		return errors.New("queue client is not configured")
	}

	switch processor {
	case queue.TypeAI:
		return h.enqueuer.EnqueueAI(ctx, receiptID)
	default:
		return h.enqueuer.EnqueueOCR(ctx, receiptID)
	}
}

// destroy soft-deletes a receipt by ID.
func (h *Receipt) destroy(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("receipt destroy error: incorrect receipt", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect receipt"))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("receipt destroy error: receipt not found", "error", err.Error(), "receipt_id", id)
		return c.JSON(http.StatusNotFound, api.Error("receipt not found"))
	}

	entity.DeletedAt = new(time.Now())
	if err := h.repository.Update(entity); err != nil {
		h.auditlog.Error("receipt destroy error: failed to delete receipt", "error", err.Error(), "receipt_id", id)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to delete receipt"))
	}

	h.auditlog.Info("receipt deleted", "receipt_id", entity.ID)
	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

func resolveProcessor(c *echo.Context) (string, error) {
	var raw string
	if form, err := c.MultipartForm(); err == nil && form != nil {
		if vals := form.Value[formFieldProcessor]; len(vals) > 0 {
			raw = vals[0]
		}
	}
	if strings.TrimSpace(raw) == "" {
		raw = c.QueryParam(formFieldProcessor)
	}

	raw = strings.TrimSpace(raw)
	if raw == "" {
		return queue.TypeOCR, nil
	}

	return parseProcessor(raw)
}

func resolveRetryProcessor(c *echo.Context, current string) (string, error) {
	raw := strings.TrimSpace(c.QueryParam(formFieldProcessor))
	if raw == "" {
		raw = strings.TrimSpace(current)
	}
	if raw == "" {
		return queue.TypeOCR, nil
	}

	return parseProcessor(raw)
}

func parseProcessor(raw string) (string, error) {
	processor := strings.ToLower(strings.TrimSpace(raw))
	switch processor {
	case queue.TypeOCR, queue.TypeAI:
		return processor, nil
	default:
		return "", fmt.Errorf("unsupported receipt processor: %s", raw)
	}
}

func sanitizeFileName(raw, fallback string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fallback
	}

	// Normalize Windows path separators as well before extracting the base filename.
	normalized := strings.ReplaceAll(trimmed, "\\", "/")
	name := filepath.Base(normalized)
	if name == "" || name == "." || name == "/" {
		return fallback
	}

	if len(name) > maxFileNameLen {
		ext := filepath.Ext(name)
		if len(ext) < maxFileNameLen {
			name = name[:maxFileNameLen-len(ext)] + ext
		} else {
			name = name[:maxFileNameLen]
		}
	}

	return name
}

// CreateReceipt initializes the Receipt handler, its repository dependencies, and HTTP routes.
func CreateReceipt(g *echo.Group, d *sqlx.DB, s storage.Storage, q queue.Enqueuer, l *slog.Logger) *Receipt {
	return (&Receipt{
		echo:     g,
		database: d,
		storage:  s,
		enqueuer: q,
		auditlog: l,
	}).initialize()
}
