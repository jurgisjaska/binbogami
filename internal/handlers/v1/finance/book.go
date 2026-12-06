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
	"github.com/jurgisjaska/binbogami/internal/database/entry"
	v1 "github.com/jurgisjaska/binbogami/internal/handlers/v1"
	"github.com/labstack/echo/v5"
)

type Book struct {
	echo            *echo.Group
	database        *sqlx.DB
	repository      book.BookRepository
	entryRepository entry.EntryRepository
	auditlog        *slog.Logger
}

// initialize sets up routes and dependencies for the Book handler and returns the initialized handler instance.
func (h *Book) initialize() *Book {
	h.repository = book.CreateBook(h.database)
	h.entryRepository = entry.CreateEntry(h.database)

	h.echo.GET("/books", h.index)
	h.echo.GET("/books/:id", h.show)

	h.echo.POST("/books", h.create)
	h.echo.PUT("/books/:id", h.update)
	h.echo.POST("/books/:id/close", h.close)

	h.echo.DELETE("/books/:id", h.destroy)

	h.echo.GET("/books/:id/entries", h.entries)

	return h
}

func (h *Book) index(c *echo.Context) error {
	request := api.CreateRequest(c)
	status := c.QueryParam("status")

	var books *book.Books
	var t int
	var err error

	books, t, err = h.repository.FindMany(request, status)
	if err != nil {
		h.auditlog.Warn("book index error: failed to find books", "error", err.Error())
		return c.JSON(http.StatusNotFound, api.Error(err.Error()))
	}

	return c.JSON(http.StatusOK, api.Success(books, request, t))
}

// show retrieves a book by ID, fetches the book from the database, and returns a JSON response.
func (h *Book) show(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("book show error: incorrect book", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect book"))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("book show error: book not found", "error", err.Error(), "book_id", id)
		return c.JSON(http.StatusNotFound, api.Error("book not found"))
	}

	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

func (h *Book) entries(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("book entries error: incorrect book", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect book"))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("book entries error: book not found", "error", err.Error(), "book_id", id)
		return c.JSON(http.StatusNotFound, api.Error("book not found"))
	}

	request := api.CreateRequest(c)

	var entries *entry.Entries
	var t int

	entries, t, err = h.entryRepository.FindManyByBook(entity.Id, request)
	if err != nil {
		h.auditlog.Warn("book entries error: failed to find entries", "error", err.Error())
		return c.JSON(http.StatusNotFound, api.Error(err.Error()))
	}

	return c.JSON(http.StatusOK, api.Success(entries, request, t))
}

// create validates the request payload, assigns the authenticated user as creator, and persists a new book.
func (h *Book) create(c *echo.Context) error {
	request := &models.Book{}
	if err := c.Bind(request); err != nil {
		h.auditlog.Warn("book create error: incorrect book data", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect book data"))
	}

	if err := c.Validate(request); err != nil {
		h.auditlog.Warn("book create error: validation error", "error", err.Error())
		return c.JSON(http.StatusUnprocessableEntity, api.Errors("incorrect book data", err.Error()))
	}

	userID, err := v1.UserID(c)
	if err != nil {
		h.auditlog.Warn("book create error: invalid authentication token")
		return c.JSON(http.StatusUnauthorized, api.Error(v1.ErrorToken))
	}
	request.CreatedBy = &userID

	if existing, _ := h.repository.FindByName(request.Name); existing != nil {
		h.auditlog.Warn("book create error: book already exists", "name", request.Name)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("book already exists"))
	}

	entity, err := h.repository.Create(request)
	if err != nil {
		h.auditlog.Error("book create error: failed to create book", "error", err.Error(), "user_id", userID)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to create book"))
	}

	h.auditlog.Info("book created", "book_id", entity.Id, "user_id", userID)
	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

// update validates the payload and updates an existing book by ID.
func (h *Book) update(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("book update error: incorrect book", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect book"))
	}

	request := &models.Book{}
	if err := c.Bind(request); err != nil {
		h.auditlog.Warn("book update error: incorrect book data", "error", err.Error(), "book_id", id)
		return c.JSON(http.StatusBadRequest, api.Error("incorrect book data"))
	}

	if err := c.Validate(request); err != nil {
		h.auditlog.Warn("book update error: validation error", "error", err.Error(), "book_id", id)
		return c.JSON(http.StatusUnprocessableEntity, api.Errors("incorrect book data", err.Error()))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("book update error: book not found", "error", err.Error(), "book_id", id)
		return c.JSON(http.StatusNotFound, api.Error("book not found"))
	}

	if existing, _ := h.repository.FindByName(request.Name); existing != nil && existing.Id != entity.Id {
		h.auditlog.Warn("book update error: book already exists", "name", request.Name, "book_id", id)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("book already exists"))
	}

	entity.Name = request.Name
	entity.Description = request.Description
	entity.UpdatedAt = new(time.Now())

	if err := h.repository.Update(entity); err != nil {
		h.auditlog.Error("book update error: failed to update book", "error", err.Error(), "book_id", id)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to update book"))
	}

	h.auditlog.Info("book updated", "book_id", entity.Id)
	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

// close marks an active book as closed by setting its ClosedAt timestamp.
func (h *Book) close(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("book close error: incorrect book", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect book"))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("book close error: book not found", "error", err.Error(), "book_id", id)
		return c.JSON(http.StatusNotFound, api.Error("book not found"))
	}

	if entity.ClosedAt != nil {
		h.auditlog.Warn("book close error: book already closed", "book_id", id)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("book already closed"))
	}

	now := time.Now()
	entity.ClosedAt = &now
	entity.UpdatedAt = &now

	if err := h.repository.Update(entity); err != nil {
		h.auditlog.Error("book close error: failed to close book", "error", err.Error(), "book_id", id)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to close book"))
	}

	h.auditlog.Info("book closed", "book_id", entity.Id)
	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

// destroy soft-deletes a book by ID.
func (h *Book) destroy(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("book destroy error: incorrect book", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect book"))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("book destroy error: book not found", "error", err.Error(), "book_id", id)
		return c.JSON(http.StatusNotFound, api.Error("book not found"))
	}

	entity.DeletedAt = new(time.Now())
	if err := h.repository.Update(entity); err != nil {
		h.auditlog.Error("book destroy error: failed to delete book", "error", err.Error(), "book_id", id)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to delete book"))
	}

	h.auditlog.Info("book deleted", "book_id", entity.Id)
	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

// CreateBook initializes the Book resource, sets up its repository dependencies, and maps HTTP endpoints.
func CreateBook(g *echo.Group, d *sqlx.DB, l *slog.Logger) *Book {
	return (&Book{echo: g, database: d, auditlog: l}).initialize()
}
