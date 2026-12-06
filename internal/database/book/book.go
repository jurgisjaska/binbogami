package book

import (
	"fmt"
	"strings"
	"time"

	"github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/jurgisjaska/binbogami/internal/api"
	"github.com/jurgisjaska/binbogami/internal/api/models"
	"github.com/jurgisjaska/binbogami/internal/database/user"
)

const (
	statusAny    string = "any"
	statusActive string = "active"
	statusClosed string = "closed"
)

type (
	BookRepository interface {
		Find(id uuid.UUID) (*Book, error)
		FindByName(name string) (*Book, error)
		FindMany(request *api.Request, status string) (*Books, int, error)
		Create(b *models.Book) (*Book, error)
		Update(b *Book) error
	}

	Book struct {
		Id          uuid.UUID `db:"id" json:"id"`
		Name        string    `db:"name" json:"name"`
		Description *string   `db:"description" json:"description"`

		CreatedByID *uuid.UUID `db:"created_by" json:"-"`
		CreatedBy   *user.User `db:"created_by_user" json:"created_by,omitempty"`

		CreatedAt time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt *time.Time `db:"updated_at" json:"updated_at"`
		DeletedAt *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
		ClosedAt  *time.Time `db:"closed_at" json:"closed_at"`
	}

	Books []Book

	Repository struct {
		database *sqlx.DB
	}
)

var sortable = map[string]bool{
	"name":        true,
	"description": true,
	"created_at":  true,
	"closed_at":   true,
}

// SelectColumns returns SQL select expressions for book fields
// aliased under the given sqlx struct tag prefix.
func SelectColumns(alias, prefix string) []string {
	fields := []string{
		"id",
		"name",
		"description",
		"created_at",
		"updated_at",
		"closed_at",
	}

	columns := make([]string, len(fields))
	for i, field := range fields {
		columns[i] = fmt.Sprintf("%s.%s AS `%s.%s`", alias, field, prefix, field)
	}

	return columns
}

func selectColumns() []string {
	return append([]string{"b.*"}, user.SelectColumns("u", "created_by_user")...)
}

func selectClause() string {
	return strings.Join(selectColumns(), ", ")
}

// Find retrieves a Book from the repository by its ID.
func (r *Repository) Find(id uuid.UUID) (*Book, error) {
	b := &Book{}
	query := fmt.Sprintf(`
		SELECT %s
		FROM books AS b
		JOIN users AS u ON u.id = b.created_by
		WHERE b.id = ? AND b.deleted_at IS NULL
	`, selectClause())

	err := r.database.Get(b, query, id)
	if err != nil {
		return nil, err
	}

	return b, nil
}

// FindByName retrieves a book by its name, including soft-deleted rows,
// matching the unique index on books.name.
func (r *Repository) FindByName(name string) (*Book, error) {
	b := &Book{}
	query := fmt.Sprintf(`
		SELECT %s
		FROM books AS b
		JOIN users AS u ON u.id = b.created_by
		WHERE b.name = ?
	`, selectClause())

	err := r.database.Get(b, query, name)
	if err != nil {
		return nil, err
	}

	return b, nil
}

// FindMany retrieves a list of books from the database based on the provided request and status.
func (r *Repository) FindMany(request *api.Request, status string) (*Books, int, error) {
	books := &Books{}
	base := squirrel.Select(selectColumns()...).
		From("books AS b").
		Join("users AS u ON u.id = b.created_by").
		Where("b.deleted_at IS NULL " + r.statusQuery(status))

	if request.Search != "" {
		base = base.Where(squirrel.Like{"b.name": fmt.Sprintf("%%%s%%", request.Search)})
	}

	q := base
	if request.Sort != "" && sortable[request.Sort] {
		q = q.OrderBy(fmt.Sprintf("b.%s %s", request.Sort, request.Order))
	}

	query, args, err := q.Limit(uint64(request.Limit)).Offset(uint64(request.Offset())).ToSql()
	if err != nil {
		return nil, 0, err
	}

	err = r.database.Select(books, query, args...)
	if err != nil {
		return nil, 0, err
	}

	query, args, err = base.RemoveColumns().Columns("COUNT(b.id)").ToSql()
	if err != nil {
		return nil, 0, err
	}

	var count int
	err = r.database.Get(&count, query, args...)
	if err != nil {
		return nil, 0, err
	}

	return books, count, nil
}

func (r *Repository) statusQuery(s string) string {
	switch s {
	case statusClosed:
		return " AND b.closed_at IS NOT NULL "
	case statusAny:
		return ""
	case statusActive:
		return " AND b.closed_at IS NULL "
	default:
		return " AND b.closed_at IS NULL "
	}
}

func (r *Repository) Create(b *models.Book) (*Book, error) {
	id, err := uuid.NewUUID()
	if err != nil {
		return nil, err
	}

	book := &Book{
		Id:          id,
		Name:        b.Name,
		Description: b.Description,
		CreatedByID: b.CreatedBy,
		CreatedAt:   time.Now(),
	}

	_, err = r.database.NamedExec(`
		INSERT INTO books (id, name, description, created_by, created_at)
		VALUES (:id, :name, :description, :created_by, :created_at)
	`, book)

	if err != nil {
		return nil, err
	}

	return r.Find(id)
}

// Update persists changes to an existing book in the database.
func (r *Repository) Update(book *Book) error {
	_, err := r.database.NamedExec(`
		UPDATE books
		SET
			name = :name,
			description = :description,
			updated_at = :updated_at,
			closed_at = :closed_at,
			deleted_at = :deleted_at
		WHERE id = :id AND deleted_at IS NULL
	`, book)

	if err != nil {
		return err
	}

	return nil
}

// CreateBook creates a new instance of Repository with the specified database connection.
func CreateBook(d *sqlx.DB) *Repository {
	return &Repository{database: d}
}
