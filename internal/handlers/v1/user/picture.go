package user

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jurgisjaska/binbogami/internal/api"
	userdb "github.com/jurgisjaska/binbogami/internal/database/user"
	v1 "github.com/jurgisjaska/binbogami/internal/handlers/v1"
	"github.com/jurgisjaska/binbogami/internal/service/storage"
	"github.com/labstack/echo/v5"
)

const (
	formFieldPicture      = "file"
	maxPictureUploadBytes = 5 << 20 // 5 MiB
)

var allowedPictureMimeTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
	"image/gif":  ".gif",
}

// uploadPicture accepts a multipart image upload for the authenticated user,
// stores it in object storage, updates the user's picture key, and cleans up any previous picture.
func (h *User) uploadPicture(c *echo.Context) error {
	entity, err := v1.CurrentUser(h.repository, c)
	if err != nil || entity == nil {
		var errMsg string
		if err != nil {
			errMsg = err.Error()
		}
		h.auditlog.Warn("user picture upload error: invalid authentication token", "error", errMsg)
		return c.JSON(http.StatusUnauthorized, api.Error(v1.ErrorToken))
	}

	if h.storage == nil {
		h.auditlog.Error("user picture upload error: storage not configured", "user_id", entity.ID)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to store user picture"))
	}

	fileHeader, err := c.FormFile(formFieldPicture)
	if err != nil {
		h.auditlog.Warn("user picture upload error: missing file", "error", err.Error(), "user_id", entity.ID)
		return c.JSON(http.StatusBadRequest, api.Error("user picture file is required"))
	}

	limit := h.maxPictureBytes
	if limit <= 0 {
		limit = maxPictureUploadBytes
	}

	if fileHeader.Size > limit {
		h.auditlog.Warn("user picture upload error: file too large", "size", fileHeader.Size, "limit", limit, "user_id", entity.ID)
		return c.JSON(http.StatusRequestEntityTooLarge, api.Error("user picture exceeds maximum allowed size"))
	}

	src, err := fileHeader.Open()
	if err != nil {
		h.auditlog.Warn("user picture upload error: failed to open uploaded file", "error", err.Error(), "user_id", entity.ID)
		return c.JSON(http.StatusBadRequest, api.Error("failed to read user picture"))
	}
	defer func() { _ = src.Close() }()

	data, err := io.ReadAll(io.LimitReader(src, limit+1))
	if err != nil {
		h.auditlog.Warn("user picture upload error: failed to read uploaded file", "error", err.Error(), "user_id", entity.ID)
		return c.JSON(http.StatusBadRequest, api.Error("failed to read user picture"))
	}

	if int64(len(data)) > limit {
		h.auditlog.Warn("user picture upload error: file too large", "size", len(data), "limit", limit, "user_id", entity.ID)
		return c.JSON(http.StatusRequestEntityTooLarge, api.Error("user picture exceeds maximum allowed size"))
	}

	if len(data) == 0 {
		h.auditlog.Warn("user picture upload error: empty file", "user_id", entity.ID)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("user picture file is empty"))
	}

	mimeType := http.DetectContentType(data)
	ext, ok := allowedPictureMimeTypes[mimeType]
	if !ok {
		h.auditlog.Warn("user picture upload error: unsupported file type", "mime_type", mimeType, "user_id", entity.ID)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("unsupported user picture file type"))
	}

	objectKey := fmt.Sprintf("pictures/%s/%s%s", entity.ID.String(), uuid.New().String(), ext)

	ctx := c.Request().Context()
	storedPath, err := h.storage.Upload(ctx, objectKey, bytes.NewReader(data), mimeType)
	if err != nil {
		h.auditlog.Error("user picture upload error: failed to upload picture to storage", "error", err.Error(), "user_id", entity.ID)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to store user picture"))
	}

	var oldPicture string
	if entity.Picture != nil {
		oldPicture = *entity.Picture
	}

	updated := *entity
	updated.Picture = &storedPath
	updated.UpdatedAt = new(time.Now())

	if err := h.repository.Update(&updated); err != nil {
		h.auditlog.Error("user picture upload error: failed to update user", "error", err.Error(), "user_id", entity.ID)
		if delErr := h.storage.Delete(ctx, storedPath); delErr != nil {
			h.auditlog.Warn("user picture upload cleanup error: failed to delete orphaned file", "error", delErr.Error(), "key", storedPath, "user_id", entity.ID)
		}
		return c.JSON(http.StatusInternalServerError, api.Error("failed to update user picture"))
	}

	if oldPicture != "" && oldPicture != storedPath {
		if delErr := h.storage.Delete(ctx, oldPicture); delErr != nil {
			h.auditlog.Warn("user picture upload cleanup error: failed to delete previous picture", "error", delErr.Error(), "key", oldPicture, "user_id", entity.ID)
		}
	}

	v1.SetActiveUser(c, &updated)
	h.auditlog.Info("user picture uploaded", "user_id", updated.ID, "picture", storedPath, "mime_type", mimeType)
	return c.JSON(http.StatusOK, api.Success(&updated, api.CreateRequest(c)))
}

// myPicture streams the profile picture of the currently authenticated user.
func (h *User) myPicture(c *echo.Context) error {
	entity, err := v1.CurrentUser(h.repository, c)
	if err != nil || entity == nil {
		var errMsg string
		if err != nil {
			errMsg = err.Error()
		}
		h.auditlog.Warn("user picture error: invalid authentication token", "error", errMsg)
		return c.JSON(http.StatusUnauthorized, api.Error(v1.ErrorToken))
	}

	return h.streamPicture(c, entity)
}

// picture streams the profile picture of a user identified by ID.
func (h *User) picture(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("user picture error: incorrect user", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect user"))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("user picture error: user not found", "error", err.Error(), "user_id", id)
		return c.JSON(http.StatusNotFound, api.Error("user not found"))
	}

	return h.streamPicture(c, entity)
}

// streamPicture streams a user's stored profile picture directly from object storage.
// Pass ?download=true (or ?download=1) to return Content-Disposition: attachment instead of inline.
func (h *User) streamPicture(c *echo.Context, entity *userdb.User) error {
	if h.storage == nil {
		h.auditlog.Error("user picture error: storage not configured", "user_id", entity.ID)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to retrieve user picture"))
	}

	if entity.Picture == nil || strings.TrimSpace(*entity.Picture) == "" {
		h.auditlog.Warn("user picture error: user picture not set", "user_id", entity.ID)
		return c.JSON(http.StatusNotFound, api.Error("user picture not found"))
	}

	key := *entity.Picture
	obj, err := h.storage.Open(c.Request().Context(), key)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			h.auditlog.Warn("user picture error: stored object not found", "user_id", entity.ID, "picture", key)
			return c.JSON(http.StatusNotFound, api.Error("user picture not found"))
		}
		h.auditlog.Error("user picture error: failed to open stored object", "error", err.Error(), "user_id", entity.ID, "picture", key)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to retrieve user picture"))
	}
	defer func() { _ = obj.Body.Close() }()

	contentType := obj.ContentType
	if contentType == "" {
		contentType = mime.TypeByExtension(filepath.Ext(key))
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}

	disposition := "inline"
	if isDownloadRequested(c.QueryParam("download")) {
		disposition = "attachment"
	}

	fileName := entity.ID.String() + filepath.Ext(key)
	header := c.Response().Header()
	header.Set(echo.HeaderContentDisposition, mime.FormatMediaType(disposition, map[string]string{"filename": fileName}))
	header.Set(echo.HeaderXContentTypeOptions, "nosniff")
	header.Set(echo.HeaderCacheControl, "private, no-cache")
	if obj.ContentLength > 0 {
		header.Set(echo.HeaderContentLength, strconv.FormatInt(obj.ContentLength, 10))
	}

	return c.Stream(http.StatusOK, contentType, obj.Body)
}

// deletePicture removes the profile picture of the currently authenticated user.
func (h *User) deletePicture(c *echo.Context) error {
	entity, err := v1.CurrentUser(h.repository, c)
	if err != nil || entity == nil {
		var errMsg string
		if err != nil {
			errMsg = err.Error()
		}
		h.auditlog.Warn("user picture delete error: invalid authentication token", "error", errMsg)
		return c.JSON(http.StatusUnauthorized, api.Error(v1.ErrorToken))
	}

	if h.storage == nil {
		h.auditlog.Error("user picture delete error: storage not configured", "user_id", entity.ID)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to delete user picture"))
	}

	if entity.Picture == nil || strings.TrimSpace(*entity.Picture) == "" {
		h.auditlog.Warn("user picture delete error: user picture not set", "user_id", entity.ID)
		return c.JSON(http.StatusNotFound, api.Error("user picture not found"))
	}

	oldPicture := *entity.Picture
	updated := *entity
	updated.Picture = nil
	updated.UpdatedAt = new(time.Now())

	if err := h.repository.Update(&updated); err != nil {
		h.auditlog.Error("user picture delete error: failed to update user", "error", err.Error(), "user_id", entity.ID)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to delete user picture"))
	}

	if delErr := h.storage.Delete(c.Request().Context(), oldPicture); delErr != nil {
		h.auditlog.Warn("user picture delete cleanup error: failed to delete stored object", "error", delErr.Error(), "key", oldPicture, "user_id", entity.ID)
	}

	v1.SetActiveUser(c, &updated)
	h.auditlog.Info("user picture deleted", "user_id", updated.ID, "picture", oldPicture)
	return c.JSON(http.StatusOK, api.Success(&updated, api.CreateRequest(c)))
}

func isDownloadRequested(raw string) bool {
	val := strings.ToLower(strings.TrimSpace(raw))
	return val == "true" || val == "1"
}
