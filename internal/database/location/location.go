package location

import (
	"fmt"
	"strings"
	"time"

	"github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/jurgisjaska/binbogami/internal/api"
	"github.com/jurgisjaska/binbogami/internal/api/models"
	"github.com/jurgisjaska/binbogami/internal/database"
	"github.com/jurgisjaska/binbogami/internal/database/book"
	"github.com/jurgisjaska/binbogami/internal/database/user"
)

type (
	LocationRepository interface {
		Find(id uuid.UUID) (*Location, error)
		FindByName(name string) (*Location, error)
		FindMany(request *api.Request) (*Locations, int, error)
		Statistics(now time.Time) (*database.Statistics, error)
		ByBook(book *book.Book, id *uuid.UUID) (*Location, error)
		Create(l *models.Location) (*Location, error)
		Update(l *Location) error
	}

	Location struct {
		Id          uuid.UUID `db:"id" json:"id"`
		Name        string    `db:"name" json:"name"`
		Description *string   `db:"description" json:"description"`
		Address     *string   `db:"address" json:"address"`

		CreatedByID *uuid.UUID `db:"created_by" json:"-"`
		CreatedBy   *user.User `db:"created_by_user" json:"created_by,omitempty"`

		CreatedAt time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt *time.Time `db:"updated_at" json:"updated_at"`
		DeletedAt *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
	}

	Locations []Location

	Repository struct {
		database *sqlx.DB
	}
)

var sortable = map[string]bool{
	"name":        true,
	"description": true,
	"address":     true,
	"created_at":  true,
}

// SelectColumns returns SQL select expressions for location fields
// aliased under the given sqlx struct tag prefix.
func SelectColumns(alias, prefix string) []string {
	fields := []string{
		"id",
		"name",
		"description",
		"address",
		"created_at",
		"updated_at",
	}

	columns := make([]string, len(fields))
	for i, field := range fields {
		columns[i] = fmt.Sprintf("%s.%s AS `%s.%s`", alias, field, prefix, field)
	}

	return columns
}

func selectColumns() []string {
	return append([]string{"l.*"}, user.SelectColumns("u", "created_by_user")...)
}

func selectClause() string {
	return strings.Join(selectColumns(), ", ")
}

// Find retrieves a Location from the repository by its ID.
func (r *Repository) Find(id uuid.UUID) (*Location, error) {
	l := &Location{}
	query := fmt.Sprintf(`
		SELECT %s
		FROM locations AS l
		JOIN users AS u ON u.id = l.created_by
		WHERE l.id = ? AND l.deleted_at IS NULL
	`, selectClause())

	err := r.database.Get(l, query, id)
	if err != nil {
		return nil, err
	}

	return l, nil
}

// FindByName retrieves a location by its name, including soft-deleted rows,
// matching the unique index on locations.name.
func (r *Repository) FindByName(name string) (*Location, error) {
	l := &Location{}
	query := fmt.Sprintf(`
		SELECT %s
		FROM locations AS l
		JOIN users AS u ON u.id = l.created_by
		WHERE l.name = ?
	`, selectClause())

	err := r.database.Get(l, query, name)
	if err != nil {
		return nil, err
	}

	return l, nil
}

func (r *Repository) FindMany(request *api.Request) (*Locations, int, error) {
	locations := &Locations{}
	base := squirrel.Select(selectColumns()...).
		From("locations AS l").
		Join("users AS u ON u.id = l.created_by").
		Where("l.deleted_at IS NULL")

	if request.Search != "" {
		base = base.Where(squirrel.Like{"l.name": fmt.Sprintf("%%%s%%", request.Search)})
	}

	q := base
	if request.Sort != "" && sortable[request.Sort] {
		q = q.OrderBy(fmt.Sprintf("l.%s %s", request.Sort, request.Order))
	}

	query, args, err := q.Limit(uint64(request.Limit)).Offset(uint64(request.Offset())).ToSql()
	if err != nil {
		return nil, 0, err
	}

	err = r.database.Select(locations, query, args...)
	if err != nil {
		return nil, 0, err
	}

	query, args, err = base.RemoveColumns().Columns("COUNT(l.id)").ToSql()
	if err != nil {
		return nil, 0, err
	}

	var count int
	err = r.database.Get(&count, query, args...)
	if err != nil {
		return nil, 0, err
	}

	return locations, count, nil
}

// Statistics returns total active locations and current vs previous month creation counts.
func (r *Repository) Statistics(now time.Time) (*database.Statistics, error) {
	previousStart, currentStart, nextStart := database.MonthWindow(now)

	query := `
		SELECT
			COUNT(*) AS total,
			COALESCE(SUM(CASE WHEN created_at >= ? AND created_at < ? THEN 1 ELSE 0 END), 0) AS current_month,
			COALESCE(SUM(CASE WHEN created_at >= ? AND created_at < ? THEN 1 ELSE 0 END), 0) AS previous_month
		FROM locations
		WHERE deleted_at IS NULL
	`

	stats := &database.Statistics{}
	err := r.database.Get(stats, query, currentStart, nextStart, previousStart, currentStart)
	if err != nil {
		return nil, err
	}

	stats.ComputeChange()
	return stats, nil
}

// ByBook retrieves a Location from the repository by the given CreateBook and Location IDs.
func (r *Repository) ByBook(book *book.Book, id *uuid.UUID) (*Location, error) {
	query := fmt.Sprintf(`
		SELECT %s
		FROM locations AS l
		JOIN users AS u ON u.id = l.created_by
		JOIN books_locations AS bl ON bl.location_id = l.id
		JOIN books AS b ON b.id = bl.book_id
		WHERE
			b.id = ? AND l.id = ?
			AND l.deleted_at IS NULL
			AND bl.deleted_at IS NULL AND b.deleted_at IS NULL
	`, selectClause())

	location := &Location{}
	if err := r.database.Get(location, query, book.Id, id); err != nil {
		return nil, err
	}

	return location, nil
}

func (r *Repository) Create(c *models.Location) (*Location, error) {
	id, err := uuid.NewUUID()
	if err != nil {
		return nil, err
	}

	location := &Location{
		Id:          id,
		Name:        c.Name,
		Description: c.Description,
		Address:     c.Address,
		CreatedByID: c.CreatedBy,
		CreatedAt:   time.Now(),
	}

	_, err = r.database.NamedExec(`
		INSERT INTO locations (id, name, description, address, created_by, created_at)
		VALUES (:id, :name, :description, :address, :created_by, :created_at)
	`, location)

	if err != nil {
		return nil, err
	}

	return r.Find(id)
}

// Update persists changes to an existing location in the database.
func (r *Repository) Update(location *Location) error {
	_, err := r.database.NamedExec(`
		UPDATE locations
		SET
			name = :name,
			description = :description,
			address = :address,
			updated_at = :updated_at,
			deleted_at = :deleted_at
		WHERE id = :id AND deleted_at IS NULL
	`, location)

	if err != nil {
		return err
	}

	return nil
}

// CreateLocation creates a new instance of Repository with the specified database connection.
func CreateLocation(d *sqlx.DB) *Repository {
	return &Repository{database: d}
}
