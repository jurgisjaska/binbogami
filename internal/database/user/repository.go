package user

import (
	"fmt"

	"github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/jurgisjaska/binbogami/internal/api"
)

type (
	// UserRepository defines the interface for managing user entities in the database.
	UserRepository interface {
		Find(id uuid.UUID) (*User, error)
		FindActive(id uuid.UUID) (*User, error)
		FindActiveByEmail(e string) (*User, error)
		FindNotDeletedByEmail(e string) (*User, error)
		FindByEmail(e string) (*User, error)
		FindMany(request *api.Request) (*Users, int, error)
		Create(u *User) error
		Update(u *User) error
		UpdatePassword(u *User) error
		Delete(u *User) error
	}

	Repository struct {
		database *sqlx.DB
	}
)

var sortable = map[string]bool{
	"email":      true,
	"name":       true,
	"surname":    true,
	"position":   true,
	"role":       true,
	"created_at": true,
}

// Find retrieves a User from the database by its UUID.
func (r *Repository) Find(id uuid.UUID) (*User, error) {
	user := &User{}
	err := r.database.Get(user, "SELECT * FROM users WHERE id = ? AND deleted_at IS NULL", id.String())
	if err != nil {
		return nil, err
	}

	return user, nil
}

func (r *Repository) FindActive(id uuid.UUID) (*User, error) {
	user := &User{}
	err := r.database.Get(
		user,
		"SELECT * FROM users WHERE id = ? AND deleted_at IS NULL AND confirmed_at IS NOT NULL",
		id.String(),
	)

	if err != nil {
		return nil, err
	}

	return user, nil
}

// FindActiveByEmail retrieves a user from the database based on their email address, ensuring they are active
// (not deleted and confirmed).
func (r *Repository) FindActiveByEmail(e string) (*User, error) {
	return r.findByEmail(e, "SELECT * FROM users WHERE email = ? AND deleted_at IS NULL AND confirmed_at IS NOT NULL")
}

// FindNotDeletedByEmail retrieves a user by their email address, ensuring the user has not been soft-deleted.
func (r *Repository) FindNotDeletedByEmail(e string) (*User, error) {
	return r.findByEmail(e, "SELECT * FROM users WHERE email = ? AND deleted_at IS NULL")
}

// FindByEmail retrieves a user from the database based on their email address.
func (r *Repository) FindByEmail(e string) (*User, error) {
	return r.findByEmail(e, "SELECT * FROM users WHERE email = ?")
}

// findByEmail is a private helper method to retrieve a user by their email address using a custom query.
func (r *Repository) findByEmail(e string, q string) (*User, error) {
	user := &User{}
	err := r.database.Get(user, q, e)
	if err != nil {
		return nil, err
	}

	return user, nil
}

// FindMany retrieves paginated non-deleted users along with the total matching count.
func (r *Repository) FindMany(request *api.Request) (*Users, int, error) {
	users := &Users{}
	base := squirrel.Select("*").From("users").Where("deleted_at IS NULL")

	if request.Search != "" {
		pattern := fmt.Sprintf("%%%s%%", request.Search)
		base = base.Where(squirrel.Or{
			squirrel.Like{"email": pattern},
			squirrel.Expr("CONCAT(name, ' ', surname) LIKE ?", pattern),
			squirrel.Like{"position": pattern},
		})
	}

	q := base
	if request.Sort != "" && sortable[request.Sort] {
		q = q.OrderBy(fmt.Sprintf("%s %s", request.Sort, request.Order))
	}

	query, args, err := q.Limit(uint64(request.Limit)).Offset(uint64(request.Offset())).ToSql()
	if err != nil {
		return nil, 0, err
	}

	if err = r.database.Select(users, query, args...); err != nil {
		return nil, 0, err
	}

	countQuery, countArgs, err := base.RemoveColumns().Columns("COUNT(id)").ToSql()
	if err != nil {
		return nil, 0, err
	}

	var count int
	if err = r.database.Get(&count, countQuery, countArgs...); err != nil {
		return nil, 0, err
	}

	return users, count, nil
}

// Create inserts a new user into the database.
func (r *Repository) Create(u *User) error {
	query := `
		INSERT INTO users (id, email, name, surname, position, salt, role, password, created_at, confirmed_at)
		VALUES (:id, :email, :name, :surname, :position, :salt, :role, :password, :created_at, :confirmed_at)
	`

	_, err := r.database.NamedExec(query, u)
	if err != nil {
		return err
	}

	return nil
}

// Update persists profile changes for an existing non-deleted user in the database.
func (r *Repository) Update(u *User) error {
	_, err := r.database.NamedExec(`
		UPDATE users
		SET
			name = :name,
			surname = :surname,
			position = :position,
			picture = :picture,
			updated_at = :updated_at
		WHERE id = :id AND deleted_at IS NULL
	`, u)
	if err != nil {
		return err
	}

	return nil
}

func (r *Repository) UpdatePassword(u *User) error {
	_, err := r.database.NamedExec(`UPDATE users SET password = :password WHERE id = :id`, u)
	if err != nil {
		return err
	}

	return nil
}

// Delete soft-deletes a non-deleted user in the database by setting deleted_at.
func (r *Repository) Delete(u *User) error {
	_, err := r.database.NamedExec(`
		UPDATE users
		SET deleted_at = :deleted_at
		WHERE id = :id AND deleted_at IS NULL
	`, u)
	if err != nil {
		return err
	}

	return nil
}

// CreateUser creates a new instance of the Repository with the specified SQL database connection.
func CreateUser(d *sqlx.DB) *Repository {
	return &Repository{database: d}
}
