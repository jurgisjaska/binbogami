package category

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
	CategoryRepository interface {
		Find(id uuid.UUID) (*Category, error)
		FindByName(name string) (*Category, error)
		FindMany(request *api.Request) (*Categories, int, error)
		Statistics(now time.Time) (*database.Statistics, error)
		ByBook(book *book.Book, id *uuid.UUID) (*Category, error)
		Create(c *models.Category) (*Category, error)
		Update(c *Category) error
	}

	Category struct {
		Id          uuid.UUID `db:"id" json:"id"`
		Name        string    `db:"name" json:"name"`
		Description *string   `db:"description" json:"description"`
		Color       *string   `db:"color" json:"color"`
		Icon        *string   `db:"icon" json:"icon"`

		CreatedByID *uuid.UUID `db:"created_by" json:"-"`
		CreatedBy   *user.User `db:"created_by_user" json:"created_by,omitempty"`

		CreatedAt time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt *time.Time `db:"updated_at" json:"updated_at"`
		DeletedAt *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
	}

	Categories []Category

	// Repository is a struct that represents a repository for managing categories in the database.
	Repository struct {
		database *sqlx.DB
	}
)

var sortable = map[string]bool{
	"name":        true,
	"description": true,
	"created_at":  true,
}

// SelectColumns returns SQL select expressions for category fields
// aliased under the given sqlx struct tag prefix.
func SelectColumns(alias, prefix string) []string {
	fields := []string{
		"id",
		"name",
		"description",
		"color",
		"icon",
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
	return append([]string{"c.*"}, user.SelectColumns("u", "created_by_user")...)
}

func selectClause() string {
	return strings.Join(selectColumns(), ", ")
}

// Find retrieves a category by its ID.
func (r *Repository) Find(id uuid.UUID) (*Category, error) {
	c := &Category{}
	query := fmt.Sprintf(`
		SELECT %s
		FROM categories AS c
		JOIN users AS u ON u.id = c.created_by
		WHERE c.id = ? AND c.deleted_at IS NULL
	`, selectClause())

	err := r.database.Get(c, query, id)
	if err != nil {
		return nil, err
	}

	return c, nil
}

// FindByName retrieves a category by its name, including soft-deleted rows,
// matching the unique index on categories.name.
func (r *Repository) FindByName(name string) (*Category, error) {
	c := &Category{}
	query := fmt.Sprintf(`
		SELECT %s
		FROM categories AS c
		JOIN users AS u ON u.id = c.created_by
		WHERE c.name = ?
	`, selectClause())

	err := r.database.Get(c, query, name)
	if err != nil {
		return nil, err
	}

	return c, nil
}

func (r *Repository) FindMany(request *api.Request) (*Categories, int, error) {
	categories := &Categories{}
	base := squirrel.Select(selectColumns()...).
		From("categories AS c").
		Join("users AS u ON u.id = c.created_by").
		Where("c.deleted_at IS NULL")

	if request.Search != "" {
		base = base.Where(squirrel.Like{"c.name": fmt.Sprintf("%%%s%%", request.Search)})
	}

	q := base
	if request.Sort != "" && sortable[request.Sort] {
		q = q.OrderBy(fmt.Sprintf("c.%s %s", request.Sort, request.Order))
	}

	query, args, err := q.Limit(uint64(request.Limit)).Offset(uint64(request.Offset())).ToSql()
	if err != nil {
		return nil, 0, err
	}

	err = r.database.Select(categories, query, args...)
	if err != nil {
		return nil, 0, err
	}

	query, args, err = base.RemoveColumns().Columns("COUNT(c.id)").ToSql()
	if err != nil {
		return nil, 0, err
	}

	var count int
	err = r.database.Get(&count, query, args...)
	if err != nil {
		return nil, 0, err
	}

	return categories, count, nil
}

// Statistics returns total active categories and current vs previous month creation counts.
func (r *Repository) Statistics(now time.Time) (*database.Statistics, error) {
	previousStart, currentStart, nextStart := database.MonthWindow(now)

	query := `
		SELECT
			COUNT(*) AS total,
			COALESCE(SUM(CASE WHEN created_at >= ? AND created_at < ? THEN 1 ELSE 0 END), 0) AS current_month,
			COALESCE(SUM(CASE WHEN created_at >= ? AND created_at < ? THEN 1 ELSE 0 END), 0) AS previous_month
		FROM categories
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

// ByBook retrieves a category by a book and category ID.
func (r *Repository) ByBook(book *book.Book, id *uuid.UUID) (*Category, error) {
	query := fmt.Sprintf(`
		SELECT %s
		FROM categories AS c
		JOIN users AS u ON u.id = c.created_by
		JOIN books_categories AS bc ON bc.category_id = c.id
		JOIN books AS b ON b.id = bc.book_id
		WHERE
			b.id = ? AND c.id = ?
			AND c.deleted_at IS NULL
			AND bc.deleted_at IS NULL AND b.deleted_at IS NULL
	`, selectClause())

	category := &Category{}
	if err := r.database.Get(category, query, book.Id, id); err != nil {
		return nil, err
	}

	return category, nil
}

func (r *Repository) Create(c *models.Category) (*Category, error) {
	id, err := uuid.NewUUID()
	if err != nil {
		return nil, err
	}

	category := &Category{
		Id:          id,
		Name:        c.Name,
		Description: c.Description,
		Color:       c.Color,
		Icon:        c.Icon,
		CreatedByID: c.CreatedBy,
		CreatedAt:   time.Now(),
	}

	_, err = r.database.NamedExec(`
		INSERT INTO categories (id, name, description, color, icon, created_by, created_at)
		VALUES (:id, :name, :description, :color, :icon, :created_by, :created_at)
	`, category)

	if err != nil {
		return nil, err
	}

	return r.Find(id)
}

// Update persists changes to an existing category in the database.
func (r *Repository) Update(category *Category) error {
	_, err := r.database.NamedExec(`
		UPDATE categories
		SET
			name = :name,
			description = :description,
			color = :color,
			icon = :icon,
			updated_at = :updated_at,
			deleted_at = :deleted_at
		WHERE id = :id AND deleted_at IS NULL
	`, category)

	if err != nil {
		return err
	}

	return nil
}

// CreateCategory creates a new instance of Repository with the specified database connection.
func CreateCategory(d *sqlx.DB) *Repository {
	return &Repository{database: d}
}
