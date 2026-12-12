package invitation

import (
	"fmt"
	"strings"
	"time"

	"github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/jurgisjaska/binbogami/internal/api"
)

const (
	// DefaultInvitationDuration is the validity window in hours for newly created invitations.
	DefaultInvitationDuration = 24

	// StatusAny matches invitations regardless of lifecycle status.
	StatusAny = "any"
	// StatusPending matches non-deleted, unaccepted, unexpired invitations.
	StatusPending = "pending"
	// StatusAccepted matches invitations that have been used to register a user.
	StatusAccepted = "accepted"
	// StatusExpired matches non-deleted, unaccepted invitations whose expiration time has passed.
	StatusExpired = "expired"
	// StatusRevoked matches soft-deleted invitations that were never accepted.
	StatusRevoked = "revoked"
)

type (
	// Invitation defines an entity of every invitation to join sent out by email.
	// ID is used as a unique key to ensure the invitation can only be used once.
	// ExpiredAt defines the invitation expiration. Every invitation is valid for 24 hours by default.
	Invitation struct {
		ID        *uuid.UUID `db:"id" json:"id"`
		Email     string     `db:"email" json:"email"`
		Role      *int       `db:"role" json:"role"`
		CreatedBy *uuid.UUID `db:"created_by" json:"created_by"`
		UserID    *uuid.UUID `db:"user_id" json:"user_id"`

		CreatedAt time.Time  `db:"created_at" json:"created_at"`
		OpenedAt  *time.Time `db:"opened_at" json:"opened_at"`
		DeletedAt *time.Time `db:"deleted_at" json:"deleted_at"`
		ExpiredAt time.Time  `db:"expired_at" json:"expired_at"`
	}

	Invitations []*Invitation

	// InvitationRepository defines the interface for managing invitation entities in the database.
	InvitationRepository interface {
		Find(id uuid.UUID) (*Invitation, error)
		FindActiveByEmail(email string) (*Invitation, error)
		FindMany(request *api.Request, status string) (*Invitations, int, error)
		Create(i *Invitation) error
		Update(i *Invitation) error
	}

	Repository struct {
		database *sqlx.DB
	}
)

var sortable = map[string]bool{
	"email":      true,
	"role":       true,
	"created_at": true,
	"opened_at":  true,
	"expired_at": true,
}

// Find retrieves an active invitation entity from the database by its UUID.
func (r *Repository) Find(id uuid.UUID) (*Invitation, error) {
	query := `
		SELECT * FROM invitations
		WHERE id = ? AND deleted_at IS NULL AND expired_at > CURRENT_TIMESTAMP()
	`

	inv := &Invitation{}
	if err := r.database.Get(inv, query, id); err != nil {
		return nil, err
	}

	return inv, nil
}

// FindActiveByEmail retrieves an active (non-deleted, unaccepted, unexpired) invitation by email address.
func (r *Repository) FindActiveByEmail(email string) (*Invitation, error) {
	query := `
		SELECT * FROM invitations
		WHERE email = ? AND deleted_at IS NULL AND user_id IS NULL AND expired_at > CURRENT_TIMESTAMP()
		LIMIT 1
	`

	inv := &Invitation{}
	if err := r.database.Get(inv, query, email); err != nil {
		return nil, err
	}

	return inv, nil
}

// FindMany retrieves paginated invitations filtered by optional status and email search, along with the total count.
func (r *Repository) FindMany(request *api.Request, status string) (*Invitations, int, error) {
	invitations := make(Invitations, 0)
	base := squirrel.Select("*").From("invitations")

	switch strings.ToLower(strings.TrimSpace(status)) {
	case StatusPending:
		base = base.Where("deleted_at IS NULL AND user_id IS NULL AND expired_at > CURRENT_TIMESTAMP()")
	case StatusAccepted:
		base = base.Where("user_id IS NOT NULL")
	case StatusExpired:
		base = base.Where("deleted_at IS NULL AND user_id IS NULL AND expired_at <= CURRENT_TIMESTAMP()")
	case StatusRevoked:
		base = base.Where("deleted_at IS NOT NULL AND user_id IS NULL")
	}

	if request.Search != "" {
		base = base.Where(squirrel.Like{"email": fmt.Sprintf("%%%s%%", request.Search)})
	}

	q := base
	if request.Sort != "" && sortable[request.Sort] {
		q = q.OrderBy(fmt.Sprintf("%s %s", request.Sort, request.Order))
	} else {
		q = q.OrderBy("created_at desc")
	}

	query, args, err := q.Limit(uint64(request.Limit)).Offset(uint64(request.Offset())).ToSql()
	if err != nil {
		return nil, 0, err
	}

	if err = r.database.Select(&invitations, query, args...); err != nil {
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

	return &invitations, count, nil
}

// Create inserts a new invitation record into the database.
func (r *Repository) Create(i *Invitation) error {
	query := `
		INSERT INTO invitations (id, email, role, created_by, created_at, expired_at)
		VALUES (:id, :email, :role, :created_by, :created_at, :expired_at)
	`

	_, err := r.database.NamedExec(query, i)
	if err != nil {
		return err
	}

	return nil
}

// Update updates an existing invitation record in the database with the provided invitation entity values.
func (r *Repository) Update(i *Invitation) error {
	query := `
		UPDATE invitations
		SET
			email = :email,
			role = :role,
			user_id = :user_id,
			opened_at = :opened_at,
			deleted_at = :deleted_at,
			expired_at = :expired_at
		WHERE id = :id
	`

	_, err := r.database.NamedExec(query, i)
	if err != nil {
		return err
	}

	return nil
}

// CreateInvitation creates a new instance of Repository with the specified SQL database connection.
func CreateInvitation(d *sqlx.DB) *Repository {
	return &Repository{database: d}
}
