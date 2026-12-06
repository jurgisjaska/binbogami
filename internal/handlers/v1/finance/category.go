package finance

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/jurgisjaska/binbogami/internal/api"
	"github.com/jurgisjaska/binbogami/internal/api/models"
	"github.com/jurgisjaska/binbogami/internal/database/category"
	"github.com/jurgisjaska/binbogami/internal/database/entry"
	v1 "github.com/jurgisjaska/binbogami/internal/handlers/v1"
	"github.com/labstack/echo/v5"
)

type Category struct {
	echo            *echo.Group
	database        *sqlx.DB
	repository      category.CategoryRepository
	entryRepository entry.EntryRepository
	auditlog        *slog.Logger
}

// initialize sets up routes and dependencies for the Category handler and returns the initialized handler instance.
func (h *Category) initialize() *Category {
	h.repository = category.CreateCategory(h.database)
	h.entryRepository = entry.CreateEntry(h.database)

	h.echo.GET("/categories", h.index)
	h.echo.GET("/categories/statistics", h.statistics)
	h.echo.GET("/categories/:id", h.show)

	h.echo.POST("/categories", h.create)
	h.echo.PUT("/categories/:id", h.update)

	h.echo.DELETE("/categories/:id", h.destroy)

	h.echo.GET("/categories/:id/entries", h.entries)

	return h
}

func (h *Category) index(c *echo.Context) error {
	request := api.CreateRequest(c)

	var categories *category.Categories
	var t int
	var err error

	categories, t, err = h.repository.FindMany(request)
	if err != nil {
		h.auditlog.Warn("category index error: failed to find categories", "error", err.Error())
		return c.JSON(http.StatusNotFound, api.Error(err.Error()))
	}

	return c.JSON(http.StatusOK, api.Success(categories, request, t))
}

// statistics retrieves active category count statistics comparing the current and previous month.
func (h *Category) statistics(c *echo.Context) error {
	stats, err := h.repository.Statistics(time.Now())
	if err != nil {
		h.auditlog.Error("category statistics error: failed to load category statistics", "error", err.Error())
		return c.JSON(http.StatusInternalServerError, api.Error("failed to load category statistics"))
	}

	return c.JSON(http.StatusOK, api.Success(stats, api.CreateRequest(c)))
}

// show retrieves a category by ID, fetches the category from the database, and returns a JSON response.
func (h *Category) show(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("category show error: incorrect category", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect category"))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("category show error: category not found", "error", err.Error(), "category_id", id)
		return c.JSON(http.StatusNotFound, api.Error("category not found"))
	}

	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

func (h *Category) entries(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("category entries error: incorrect category", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect category"))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("category entries error: category not found", "error", err.Error(), "category_id", id)
		return c.JSON(http.StatusNotFound, api.Error("category not found"))
	}

	request := api.CreateRequest(c)

	var entries *entry.Entries
	var t int

	entries, t, err = h.entryRepository.FindManyByCategory(entity.Id, request)
	if err != nil {
		h.auditlog.Warn("category entries error: failed to find entries", "error", err.Error())
		return c.JSON(http.StatusNotFound, api.Error(err.Error()))
	}

	return c.JSON(http.StatusOK, api.Success(entries, request, t))
}

// create validates the request payload, assigns the authenticated user as creator, and persists a new category.
func (h *Category) create(c *echo.Context) error {
	request := &models.Category{}
	if err := c.Bind(request); err != nil {
		h.auditlog.Warn("category create error: incorrect category data", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect category data"))
	}

	if err := c.Validate(request); err != nil {
		h.auditlog.Warn("category create error: validation error", "error", err.Error())
		return c.JSON(http.StatusUnprocessableEntity, api.Errors("incorrect category data", err.Error()))
	}

	userID, err := v1.UserID(c)
	if err != nil {
		h.auditlog.Warn("category create error: invalid authentication token")
		return c.JSON(http.StatusUnauthorized, api.Error(v1.ErrorToken))
	}
	request.CreatedBy = &userID

	if existing, _ := h.repository.FindByName(request.Name); existing != nil {
		h.auditlog.Warn("category create error: category already exists", "name", request.Name)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("category already exists"))
	}

	entity, err := h.repository.Create(request)
	if err != nil {
		h.auditlog.Error("category create error: failed to create category", "error", err.Error(), "user_id", userID)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to create category"))
	}

	h.auditlog.Info("category created", "category_id", entity.Id, "user_id", userID)
	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

// update validates the payload and updates an existing category by ID.
func (h *Category) update(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("category update error: incorrect category", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect category"))
	}

	request := &models.Category{}
	if err := c.Bind(request); err != nil {
		h.auditlog.Warn("category update error: incorrect category data", "error", err.Error(), "category_id", id)
		return c.JSON(http.StatusBadRequest, api.Error("incorrect category data"))
	}

	if err := c.Validate(request); err != nil {
		h.auditlog.Warn("category update error: validation error", "error", err.Error(), "category_id", id)
		return c.JSON(http.StatusUnprocessableEntity, api.Errors("incorrect category data", err.Error()))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("category update error: category not found", "error", err.Error(), "category_id", id)
		return c.JSON(http.StatusNotFound, api.Error("category not found"))
	}

	if existing, _ := h.repository.FindByName(request.Name); existing != nil && existing.Id != entity.Id {
		h.auditlog.Warn("category update error: category already exists", "name", request.Name, "category_id", id)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("category already exists"))
	}

	entity.Name = request.Name
	entity.Description = request.Description
	entity.Color = request.Color
	entity.Icon = request.Icon
	entity.UpdatedAt = new(time.Now())

	if err := h.repository.Update(entity); err != nil {
		h.auditlog.Error("category update error: failed to update category", "error", err.Error(), "category_id", id)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to update category"))
	}

	h.auditlog.Info("category updated", "category_id", entity.Id)
	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

// destroy soft-deletes a category by ID.
func (h *Category) destroy(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("category destroy error: incorrect category", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect category"))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("category destroy error: category not found", "error", err.Error(), "category_id", id)
		return c.JSON(http.StatusNotFound, api.Error("category not found"))
	}

	entity.DeletedAt = new(time.Now())
	if err := h.repository.Update(entity); err != nil {
		h.auditlog.Error("category destroy error: failed to delete category", "error", err.Error(), "category_id", id)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to delete category"))
	}

	h.auditlog.Info("category deleted", "category_id", entity.Id)
	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

// CreateCategory initializes the Category resource, sets up its repository dependencies, and maps HTTP endpoints.
func CreateCategory(g *echo.Group, d *sqlx.DB, l *slog.Logger) *Category {
	return (&Category{echo: g, database: d, auditlog: l}).initialize()
}
