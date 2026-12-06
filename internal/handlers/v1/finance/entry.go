package finance

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/jurgisjaska/binbogami/internal/api"
	"github.com/jurgisjaska/binbogami/internal/api/models"
	"github.com/jurgisjaska/binbogami/internal/database/book"
	"github.com/jurgisjaska/binbogami/internal/database/category"
	"github.com/jurgisjaska/binbogami/internal/database/entry"
	"github.com/jurgisjaska/binbogami/internal/database/location"
	v1 "github.com/jurgisjaska/binbogami/internal/handlers/v1"
	"github.com/labstack/echo/v5"
)

type Entry struct {
	echo               *echo.Group
	database           *sqlx.DB
	repository         entry.EntryRepository
	bookRepository     book.BookRepository
	categoryRepository category.CategoryRepository
	locationRepository location.LocationRepository
	auditlog           *slog.Logger
}

// initialize sets up routes and dependencies for the Entry handler and returns the initialized handler instance.
func (h *Entry) initialize() *Entry {
	h.repository = entry.CreateEntry(h.database)
	h.bookRepository = book.CreateBook(h.database)
	h.categoryRepository = category.CreateCategory(h.database)
	h.locationRepository = location.CreateLocation(h.database)

	h.echo.GET("/entries", h.index)
	h.echo.GET("/entries/:id", h.show)

	h.echo.POST("/entries", h.create)
	h.echo.PUT("/entries/:id", h.update)

	h.echo.DELETE("/entries/:id", h.destroy)

	return h
}

func (h *Entry) index(c *echo.Context) error {
	request := api.CreateRequest(c)

	var entries *entry.Entries
	var t int
	var err error

	entries, t, err = h.repository.FindMany(request, nil)
	if err != nil {
		h.auditlog.Warn("entry index error: failed to find entries", "error", err.Error())
		return c.JSON(http.StatusInternalServerError, api.Error(err.Error()))
	}

	return c.JSON(http.StatusOK, api.Success(entries, request, t))
}

// show retrieves an entry by ID, fetches the entry from the database, and returns a JSON response.
func (h *Entry) show(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("entry show error: incorrect entry", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect entry"))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("entry show error: entry not found", "error", err.Error(), "entry_id", id)
		return c.JSON(http.StatusNotFound, api.Error("entry not found"))
	}

	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

// create validates the request payload and related entities, assigns the authenticated user as creator, and persists a new entry.
func (h *Entry) create(c *echo.Context) error {
	request := &models.Entry{}
	if err := c.Bind(request); err != nil {
		h.auditlog.Warn("entry create error: incorrect entry data", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect entry data"))
	}

	if err := c.Validate(request); err != nil {
		h.auditlog.Warn("entry create error: validation error", "error", err.Error())
		return c.JSON(http.StatusUnprocessableEntity, api.Errors("incorrect entry data", err.Error()))
	}

	userID, err := v1.UserID(c)
	if err != nil {
		h.auditlog.Warn("entry create error: invalid authentication token")
		return c.JSON(http.StatusUnauthorized, api.Error(v1.ErrorToken))
	}
	request.CreatedBy = &userID

	bookEntity, err := h.bookRepository.Find(request.BookId)
	if err != nil {
		h.auditlog.Warn("entry create error: book not found", "error", err.Error(), "book_id", request.BookId)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("book not found"))
	}
	if bookEntity.ClosedAt != nil {
		h.auditlog.Warn("entry create error: book is closed", "book_id", request.BookId)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("book is closed"))
	}

	if _, err := h.categoryRepository.Find(request.CategoryId); err != nil {
		h.auditlog.Warn("entry create error: category not found", "error", err.Error(), "category_id", request.CategoryId)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("category not found"))
	}

	if _, err := h.locationRepository.Find(request.LocationId); err != nil {
		h.auditlog.Warn("entry create error: location not found", "error", err.Error(), "location_id", request.LocationId)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("location not found"))
	}

	entity, err := h.repository.Create(request)
	if err != nil {
		h.auditlog.Error("entry create error: failed to create entry", "error", err.Error(), "user_id", userID)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to create entry"))
	}

	h.auditlog.Info("entry created", "entry_id", entity.Id, "user_id", userID)
	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

// update validates the payload and related entities, ensures the book is open, and updates an existing entry by ID.
func (h *Entry) update(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("entry update error: incorrect entry", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect entry"))
	}

	request := &models.Entry{}
	if err := c.Bind(request); err != nil {
		h.auditlog.Warn("entry update error: incorrect entry data", "error", err.Error(), "entry_id", id)
		return c.JSON(http.StatusBadRequest, api.Error("incorrect entry data"))
	}

	if err := c.Validate(request); err != nil {
		h.auditlog.Warn("entry update error: validation error", "error", err.Error(), "entry_id", id)
		return c.JSON(http.StatusUnprocessableEntity, api.Errors("incorrect entry data", err.Error()))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("entry update error: entry not found", "error", err.Error(), "entry_id", id)
		return c.JSON(http.StatusNotFound, api.Error("entry not found"))
	}

	currentBook, err := h.bookRepository.Find(entity.BookId)
	if err != nil {
		h.auditlog.Warn("entry update error: book not found", "error", err.Error(), "entry_id", id, "book_id", entity.BookId)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("book not found"))
	}
	if currentBook.ClosedAt != nil {
		h.auditlog.Warn("entry update error: book is closed", "entry_id", id, "book_id", entity.BookId)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("book is closed"))
	}

	bookEntity := currentBook
	if request.BookId != entity.BookId {
		targetBook, err := h.bookRepository.Find(request.BookId)
		if err != nil {
			h.auditlog.Warn("entry update error: target book not found", "error", err.Error(), "entry_id", id, "book_id", request.BookId)
			return c.JSON(http.StatusUnprocessableEntity, api.Error("book not found"))
		}
		if targetBook.ClosedAt != nil {
			h.auditlog.Warn("entry update error: target book is closed", "entry_id", id, "book_id", request.BookId)
			return c.JSON(http.StatusUnprocessableEntity, api.Error("book is closed"))
		}
		bookEntity = targetBook
	}

	categoryEntity, err := h.categoryRepository.Find(request.CategoryId)
	if err != nil {
		h.auditlog.Warn("entry update error: category not found", "error", err.Error(), "entry_id", id, "category_id", request.CategoryId)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("category not found"))
	}

	locationEntity, err := h.locationRepository.Find(request.LocationId)
	if err != nil {
		h.auditlog.Warn("entry update error: location not found", "error", err.Error(), "entry_id", id, "location_id", request.LocationId)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("location not found"))
	}

	entity.Amount = request.Amount
	entity.Description = request.Description
	entity.BookId = request.BookId
	entity.Book = &book.Book{
		Id:          bookEntity.Id,
		Name:        bookEntity.Name,
		Description: bookEntity.Description,
		CreatedAt:   bookEntity.CreatedAt,
		UpdatedAt:   bookEntity.UpdatedAt,
		ClosedAt:    bookEntity.ClosedAt,
	}
	entity.CategoryId = request.CategoryId
	entity.Category = &category.Category{
		Id:          categoryEntity.Id,
		Name:        categoryEntity.Name,
		Description: categoryEntity.Description,
		Color:       categoryEntity.Color,
		Icon:        categoryEntity.Icon,
		CreatedAt:   categoryEntity.CreatedAt,
		UpdatedAt:   categoryEntity.UpdatedAt,
	}
	entity.LocationId = request.LocationId
	entity.Location = &location.Location{
		Id:          locationEntity.Id,
		Name:        locationEntity.Name,
		Description: locationEntity.Description,
		Address:     locationEntity.Address,
		CreatedAt:   locationEntity.CreatedAt,
		UpdatedAt:   locationEntity.UpdatedAt,
	}
	entity.UpdatedAt = new(time.Now())

	if err := h.repository.Update(entity); err != nil {
		h.auditlog.Error("entry update error: failed to update entry", "error", err.Error(), "entry_id", id)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to update entry"))
	}

	h.auditlog.Info("entry updated", "entry_id", entity.Id)
	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

// destroy soft-deletes an entry by ID after ensuring its book is open.
func (h *Entry) destroy(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("entry destroy error: incorrect entry", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect entry"))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("entry destroy error: entry not found", "error", err.Error(), "entry_id", id)
		return c.JSON(http.StatusNotFound, api.Error("entry not found"))
	}

	bookEntity, err := h.bookRepository.Find(entity.BookId)
	if err != nil {
		h.auditlog.Warn("entry destroy error: book not found", "error", err.Error(), "entry_id", id, "book_id", entity.BookId)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("book not found"))
	}
	if bookEntity.ClosedAt != nil {
		h.auditlog.Warn("entry destroy error: book is closed", "entry_id", id, "book_id", entity.BookId)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("book is closed"))
	}

	entity.DeletedAt = new(time.Now())
	if err := h.repository.Update(entity); err != nil {
		h.auditlog.Error("entry destroy error: failed to delete entry", "error", err.Error(), "entry_id", id)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to delete entry"))
	}

	h.auditlog.Info("entry deleted", "entry_id", entity.Id)
	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

// CreateEntry initializes the Entry resource, sets up its repository dependencies, and maps HTTP endpoints.
func CreateEntry(g *echo.Group, d *sqlx.DB, l *slog.Logger) *Entry {
	return (&Entry{echo: g, database: d, auditlog: l}).initialize()
}
