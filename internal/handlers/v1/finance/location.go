package finance

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/jurgisjaska/binbogami/internal/api"
	"github.com/jurgisjaska/binbogami/internal/api/models"
	"github.com/jurgisjaska/binbogami/internal/database/entry"
	"github.com/jurgisjaska/binbogami/internal/database/location"
	v1 "github.com/jurgisjaska/binbogami/internal/handlers/v1"
	"github.com/labstack/echo/v5"
)

type Location struct {
	echo            *echo.Group
	database        *sqlx.DB
	repository      location.LocationRepository
	entryRepository entry.EntryRepository
	auditlog        *slog.Logger
}

// initialize sets up routes and dependencies for the Location handler and returns the initialized handler instance.
func (h *Location) initialize() *Location {
	h.repository = location.CreateLocation(h.database)
	h.entryRepository = entry.CreateEntry(h.database)

	h.echo.GET("/locations", h.index)
	h.echo.GET("/locations/statistics", h.statistics)
	h.echo.GET("/locations/:id", h.show)

	h.echo.POST("/locations", h.create)
	h.echo.PUT("/locations/:id", h.update)

	h.echo.DELETE("/locations/:id", h.destroy)

	h.echo.GET("/locations/:id/entries", h.entries)

	return h
}

func (h *Location) index(c *echo.Context) error {
	request := api.CreateRequest(c)

	var locations *location.Locations
	var t int
	var err error

	locations, t, err = h.repository.FindMany(request)
	if err != nil {
		h.auditlog.Warn("location index error: failed to find locations", "error", err.Error())
		return c.JSON(http.StatusNotFound, api.Error(err.Error()))
	}

	return c.JSON(http.StatusOK, api.Success(locations, request, t))
}

// statistics retrieves active location count statistics comparing the current and previous month.
func (h *Location) statistics(c *echo.Context) error {
	stats, err := h.repository.Statistics(time.Now())
	if err != nil {
		h.auditlog.Error("location statistics error: failed to load location statistics", "error", err.Error())
		return c.JSON(http.StatusInternalServerError, api.Error("failed to load location statistics"))
	}

	return c.JSON(http.StatusOK, api.Success(stats, api.CreateRequest(c)))
}

// show retrieves a location by ID, fetches the location from the database, and returns a JSON response.
func (h *Location) show(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("location show error: incorrect location", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect location"))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("location show error: location not found", "error", err.Error(), "location_id", id)
		return c.JSON(http.StatusNotFound, api.Error("location not found"))
	}

	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

func (h *Location) entries(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("location entries error: incorrect location", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect location"))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("location entries error: location not found", "error", err.Error(), "location_id", id)
		return c.JSON(http.StatusNotFound, api.Error("location not found"))
	}

	request := api.CreateRequest(c)

	var entries *entry.Entries
	var t int

	entries, t, err = h.entryRepository.FindManyByLocation(entity.Id, request)
	if err != nil {
		h.auditlog.Warn("location entries error: failed to find entries", "error", err.Error())
		return c.JSON(http.StatusNotFound, api.Error(err.Error()))
	}

	return c.JSON(http.StatusOK, api.Success(entries, request, t))
}

// create validates the request payload, assigns the authenticated user as creator, and persists a new location.
func (h *Location) create(c *echo.Context) error {
	request := &models.Location{}
	if err := c.Bind(request); err != nil {
		h.auditlog.Warn("location create error: incorrect location data", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect location data"))
	}

	if err := c.Validate(request); err != nil {
		h.auditlog.Warn("location create error: validation error", "error", err.Error())
		return c.JSON(http.StatusUnprocessableEntity, api.Errors("incorrect location data", err.Error()))
	}

	userID, err := v1.UserID(c)
	if err != nil {
		h.auditlog.Warn("location create error: invalid authentication token")
		return c.JSON(http.StatusUnauthorized, api.Error(v1.ErrorToken))
	}
	request.CreatedBy = &userID

	if existing, _ := h.repository.FindByName(request.Name); existing != nil {
		h.auditlog.Warn("location create error: location already exists", "name", request.Name)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("location already exists"))
	}

	entity, err := h.repository.Create(request)
	if err != nil {
		h.auditlog.Error("location create error: failed to create location", "error", err.Error(), "user_id", userID)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to create location"))
	}

	h.auditlog.Info("location created", "location_id", entity.Id, "user_id", userID)
	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

// update validates the payload and updates an existing location by ID.
func (h *Location) update(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("location update error: incorrect location", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect location"))
	}

	request := &models.Location{}
	if err := c.Bind(request); err != nil {
		h.auditlog.Warn("location update error: incorrect location data", "error", err.Error(), "location_id", id)
		return c.JSON(http.StatusBadRequest, api.Error("incorrect location data"))
	}

	if err := c.Validate(request); err != nil {
		h.auditlog.Warn("location update error: validation error", "error", err.Error(), "location_id", id)
		return c.JSON(http.StatusUnprocessableEntity, api.Errors("incorrect location data", err.Error()))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("location update error: location not found", "error", err.Error(), "location_id", id)
		return c.JSON(http.StatusNotFound, api.Error("location not found"))
	}

	if existing, _ := h.repository.FindByName(request.Name); existing != nil && existing.Id != entity.Id {
		h.auditlog.Warn("location update error: location already exists", "name", request.Name, "location_id", id)
		return c.JSON(http.StatusUnprocessableEntity, api.Error("location already exists"))
	}

	entity.Name = request.Name
	entity.Description = request.Description
	entity.Address = request.Address
	entity.UpdatedAt = new(time.Now())

	if err := h.repository.Update(entity); err != nil {
		h.auditlog.Error("location update error: failed to update location", "error", err.Error(), "location_id", id)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to update location"))
	}

	h.auditlog.Info("location updated", "location_id", entity.Id)
	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

// destroy soft-deletes a location by ID.
func (h *Location) destroy(c *echo.Context) error {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		h.auditlog.Warn("location destroy error: incorrect location", "error", err.Error())
		return c.JSON(http.StatusBadRequest, api.Error("incorrect location"))
	}

	entity, err := h.repository.Find(id)
	if err != nil {
		h.auditlog.Warn("location destroy error: location not found", "error", err.Error(), "location_id", id)
		return c.JSON(http.StatusNotFound, api.Error("location not found"))
	}

	entity.DeletedAt = new(time.Now())
	if err := h.repository.Update(entity); err != nil {
		h.auditlog.Error("location destroy error: failed to delete location", "error", err.Error(), "location_id", id)
		return c.JSON(http.StatusInternalServerError, api.Error("failed to delete location"))
	}

	h.auditlog.Info("location deleted", "location_id", entity.Id)
	return c.JSON(http.StatusOK, api.Success(entity, api.CreateRequest(c)))
}

// CreateLocation initializes the Location resource, sets up its repository dependencies, and maps HTTP endpoints.
func CreateLocation(g *echo.Group, d *sqlx.DB, l *slog.Logger) *Location {
	return (&Location{echo: g, database: d, auditlog: l}).initialize()
}
