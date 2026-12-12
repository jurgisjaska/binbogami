package receipt

import (
	"fmt"
	"strings"
	"time"

	"github.com/Masterminds/squirrel"
	"github.com/google/uuid"
	"github.com/jmoiron/sqlx"
	"github.com/jurgisjaska/binbogami/internal/api"
	"github.com/jurgisjaska/binbogami/internal/database/user"
)

const (
	StatusPending    int = 0
	StatusProcessing int = 1
	StatusDone       int = 2
	StatusFailed     int = 3

	ProcessorOCR string = "ocr"
	ProcessorAI  string = "ai"
)

type (
	ReceiptRepository interface {
		Find(id uuid.UUID) (*Receipt, error)
		FindMany(request *api.Request) (*Receipts, int, error)
		Create(r *Receipt) error
		Update(r *Receipt) error
	}

	Receipt struct {
		ID          uuid.UUID  `db:"id" json:"id"`
		FilePath    string     `db:"file_path" json:"file_path"`
		FileName    string     `db:"file_name" json:"file_name"`
		MimeType    string     `db:"mime_type" json:"mime_type"`
		Processor   string     `db:"processor" json:"processor"`
		RawData     *string    `db:"raw_data" json:"raw_data"`
		Status      int        `db:"status" json:"status"`
		Error       *string    `db:"error" json:"error"`
		ProcessedAt *time.Time `db:"processed_at" json:"processed_at"`

		CreatedByID uuid.UUID  `db:"created_by" json:"-"`
		CreatedBy   *user.User `db:"created_by_user" json:"created_by"`

		CreatedAt time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt *time.Time `db:"updated_at" json:"updated_at"`
		DeletedAt *time.Time `db:"deleted_at" json:"deleted_at"`
	}

	Receipts []Receipt

	Repository struct {
		database *sqlx.DB
	}
)

var sortable = map[string]bool{
	"file_name":    true,
	"mime_type":    true,
	"processor":    true,
	"status":       true,
	"processed_at": true,
	"created_at":   true,
}

func selectColumns() []string {
	return append([]string{"r.*"}, user.SelectColumns("u", "created_by_user")...)
}

func selectClause() string {
	return strings.Join(selectColumns(), ", ")
}

// Find retrieves an active Receipt from the repository by its ID.
func (r *Repository) Find(id uuid.UUID) (*Receipt, error) {
	entity := &Receipt{}
	query := fmt.Sprintf(`
		SELECT %s
		FROM receipts AS r
		JOIN users AS u ON u.id = r.created_by
		WHERE r.id = ? AND r.deleted_at IS NULL
	`, selectClause())

	err := r.database.Get(entity, query, id)
	if err != nil {
		return nil, err
	}

	return entity, nil
}

// FindMany retrieves paginated active receipts along with the total matching count.
func (r *Repository) FindMany(request *api.Request) (*Receipts, int, error) {
	receipts := &Receipts{}
	base := squirrel.Select(selectColumns()...).
		From("receipts AS r").
		Join("users AS u ON u.id = r.created_by").
		Where("r.deleted_at IS NULL")

	if request.Search != "" {
		base = base.Where(squirrel.Like{"r.file_name": fmt.Sprintf("%%%s%%", request.Search)})
	}

	q := base
	if request.Sort != "" && sortable[request.Sort] {
		q = q.OrderBy(fmt.Sprintf("r.%s %s", request.Sort, request.Order))
	} else {
		q = q.OrderBy("r.created_at desc")
	}

	query, args, err := q.Limit(uint64(request.Limit)).Offset(uint64(request.Offset())).ToSql()
	if err != nil {
		return nil, 0, err
	}

	if err = r.database.Select(receipts, query, args...); err != nil {
		return nil, 0, err
	}

	countQuery, countArgs, err := base.RemoveColumns().Columns("COUNT(r.id)").ToSql()
	if err != nil {
		return nil, 0, err
	}

	var count int
	if err = r.database.Get(&count, countQuery, countArgs...); err != nil {
		return nil, 0, err
	}

	return receipts, count, nil
}

// Create persists a new Receipt entity in the database and hydrates its creator.
func (r *Repository) Create(entity *Receipt) error {
	if entity.ID == uuid.Nil {
		id, err := uuid.NewUUID()
		if err != nil {
			return err
		}
		entity.ID = id
	}

	if entity.Processor == "" {
		entity.Processor = ProcessorOCR
	}

	if entity.CreatedAt.IsZero() {
		entity.CreatedAt = time.Now()
	}

	_, err := r.database.NamedExec(`
		INSERT INTO receipts (id, file_path, file_name, mime_type, processor, raw_data, status, error, processed_at, created_by, created_at)
		VALUES (:id, :file_path, :file_name, :mime_type, :processor, :raw_data, :status, :error, :processed_at, :created_by, :created_at)
	`, entity)
	if err != nil {
		return err
	}

	created, err := r.Find(entity.ID)
	if err != nil {
		return err
	}

	*entity = *created
	return nil
}

// Update persists changes to an existing active Receipt in the database.
func (r *Repository) Update(entity *Receipt) error {
	_, err := r.database.NamedExec(`
		UPDATE receipts
		SET
			file_path = :file_path,
			file_name = :file_name,
			mime_type = :mime_type,
			processor = :processor,
			raw_data = :raw_data,
			status = :status,
			error = :error,
			processed_at = :processed_at,
			updated_at = :updated_at,
			deleted_at = :deleted_at
		WHERE id = :id AND deleted_at IS NULL
	`, entity)
	if err != nil {
		return err
	}

	return nil
}

// CreateReceipt creates a new instance of Repository with the specified database connection.
func CreateReceipt(d *sqlx.DB) *Repository {
	return &Repository{database: d}
}
