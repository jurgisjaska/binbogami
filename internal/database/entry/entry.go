package entry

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
	"github.com/jurgisjaska/binbogami/internal/database/category"
	"github.com/jurgisjaska/binbogami/internal/database/location"
	"github.com/jurgisjaska/binbogami/internal/database/user"
)

type (
	EntryRepository interface {
		Find(id uuid.UUID) (*Entry, error)
		FindMany(request *api.Request, filter *database.Filter) (*Entries, int, error)
		FindManyByBook(id uuid.UUID, request *api.Request) (*Entries, int, error)
		FindManyByCategory(id uuid.UUID, request *api.Request) (*Entries, int, error)
		FindManyByLocation(id uuid.UUID, request *api.Request) (*Entries, int, error)
		Create(e *models.Entry) (*Entry, error)
		Update(e *Entry) error
	}

	Entry struct {
		Id          uuid.UUID `db:"id" json:"id"`
		Amount      float64   `db:"amount" json:"amount"`
		Description *string   `db:"description" json:"description"`

		BookId      uuid.UUID          `db:"book_id" json:"-"`
		Book        *book.Book         `db:"book" json:"book"`
		CategoryId  uuid.UUID          `db:"category_id" json:"-"`
		Category    *category.Category `db:"category" json:"category"`
		LocationId  uuid.UUID          `db:"location_id" json:"-"`
		Location    *location.Location `db:"location" json:"location"`
		CreatedByID *uuid.UUID         `db:"created_by" json:"-"`
		CreatedBy   *user.User         `db:"created_by_user" json:"created_by"`

		CreatedAt time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt *time.Time `db:"updated_at" json:"updated_at"`
		DeletedAt *time.Time `db:"deleted_at" json:"deleted_at"`
	}

	Entries []Entry

	Repository struct {
		database *sqlx.DB
	}
)

var sortable = map[string]bool{
	"amount":      true,
	"description": true,
	"created_at":  true,
}

func selectColumns() []string {
	cols := []string{"e.*"}
	cols = append(cols, book.SelectColumns("b", "book")...)
	cols = append(cols, category.SelectColumns("c", "category")...)
	cols = append(cols, location.SelectColumns("l", "location")...)
	cols = append(cols, user.SelectColumns("u", "created_by_user")...)
	return cols
}

func selectClause() string {
	return strings.Join(selectColumns(), ", ")
}

// Find retrieves an entry by its ID.
func (r *Repository) Find(id uuid.UUID) (*Entry, error) {
	e := &Entry{}
	query := fmt.Sprintf(`
		SELECT %s
		FROM entries AS e
		JOIN books AS b ON b.id = e.book_id
		JOIN categories AS c ON c.id = e.category_id
		JOIN locations AS l ON l.id = e.location_id
		JOIN users AS u ON u.id = e.created_by
		WHERE e.id = ? AND e.deleted_at IS NULL
	`, selectClause())

	err := r.database.Get(e, query, id)
	if err != nil {
		return nil, err
	}

	return e, nil
}

func (r *Repository) FindMany(request *api.Request, filter *database.Filter) (*Entries, int, error) {
	entries := &Entries{}
	base := squirrel.Select(selectColumns()...).
		From("entries AS e").
		Join("books AS b ON b.id = e.book_id").
		Join("categories AS c ON c.id = e.category_id").
		Join("locations AS l ON l.id = e.location_id").
		Join("users AS u ON u.id = e.created_by").
		Where("e.deleted_at IS NULL")

	if request.Search != "" {
		base = base.Where(squirrel.Like{"e.description": fmt.Sprintf("%%%s%%", request.Search)})
	}

	if filter != nil {
		base = base.Where(filter.ToSql())
	}

	q := base
	if request.Sort != "" && sortable[request.Sort] {
		q = q.OrderBy(fmt.Sprintf("e.%s %s", request.Sort, request.Order))
	}

	query, args, err := q.Limit(uint64(request.Limit)).Offset(uint64(request.Offset())).ToSql()
	if err != nil {
		return nil, 0, err
	}

	err = r.database.Select(entries, query, args...)
	if err != nil {
		return nil, 0, err
	}

	query, args, err = base.RemoveColumns().Columns("COUNT(e.id)").ToSql()
	if err != nil {
		return nil, 0, err
	}

	var count int
	err = r.database.Get(&count, query, args...)
	if err != nil {
		return nil, 0, err
	}

	return entries, count, nil
}

func (r *Repository) FindManyByBook(id uuid.UUID, request *api.Request) (*Entries, int, error) {
	f := database.Filter{Field: "e.book_id", Id: id}
	return r.FindMany(request, &f)
}

func (r *Repository) FindManyByCategory(id uuid.UUID, request *api.Request) (*Entries, int, error) {
	f := database.Filter{Field: "e.category_id", Id: id}
	return r.FindMany(request, &f)
}

func (r *Repository) FindManyByLocation(id uuid.UUID, request *api.Request) (*Entries, int, error) {
	f := database.Filter{Field: "e.location_id", Id: id}
	return r.FindMany(request, &f)
}

func (r *Repository) Create(e *models.Entry) (*Entry, error) {
	id, err := uuid.NewUUID()
	if err != nil {
		return nil, err
	}

	entity := &Entry{
		Id:          id,
		Amount:      e.Amount,
		Description: e.Description,
		BookId:      e.BookId,
		CategoryId:  e.CategoryId,
		LocationId:  e.LocationId,
		CreatedByID: e.CreatedBy,
		CreatedAt:   time.Now(),
	}

	_, err = r.database.NamedExec(`
		INSERT INTO entries (id, amount, description, book_id, category_id, location_id, created_by, created_at)
		VALUES (:id, :amount, :description, :book_id, :category_id, :location_id, :created_by, :created_at)
	`, entity)

	if err != nil {
		return nil, err
	}

	return r.Find(id)
}

// Update persists changes to an existing entry in the database.
func (r *Repository) Update(entity *Entry) error {
	_, err := r.database.NamedExec(`
		UPDATE entries
		SET
			amount = :amount,
			description = :description,
			book_id = :book_id,
			category_id = :category_id,
			location_id = :location_id,
			updated_at = :updated_at,
			deleted_at = :deleted_at
		WHERE id = :id AND deleted_at IS NULL
	`, entity)

	if err != nil {
		return err
	}

	return nil
}

// CreateEntry creates a new instance of Repository with the specified database connection.
func CreateEntry(d *sqlx.DB) *Repository {
	return &Repository{database: d}
}
