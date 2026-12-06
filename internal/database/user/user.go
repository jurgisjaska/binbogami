package user

import (
	"fmt"
	"time"

	"github.com/google/uuid"
)

const (
	RoleDefault int = iota + 1
	RoleReadonly
	RoleBilling
	RoleAdmin
	RoleManager
	RoleOwner
)

type (
	User struct {
		Id          uuid.UUID  `db:"id" json:"id"`
		Email       string     `db:"email" json:"email"`
		Name        string     `db:"name" json:"name"`
		Surname     string     `db:"surname" json:"surname"`
		Position    *string    `db:"position" json:"position"`
		Salt        string     `db:"salt" json:"-"`
		Password    string     `db:"password" json:"-"`
		Role        int        `db:"role" json:"role"`
		CreatedAt   time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt   *time.Time `db:"updated_at" json:"updated_at"`
		ConfirmedAt *time.Time `db:"confirmed_at" json:"confirmed_at"`
		DeletedAt   *time.Time `db:"deleted_at" json:"deleted_at"`
	}

	Users []User
)

// SelectColumns returns SQL select expressions for public user fields
// aliased under the given sqlx struct tag prefix.
func SelectColumns(alias, prefix string) []string {
	fields := []string{
		"id",
		"email",
		"name",
		"surname",
		"position",
		"role",
		"created_at",
		"updated_at",
		"confirmed_at",
		"deleted_at",
	}

	columns := make([]string, len(fields))
	for i, field := range fields {
		columns[i] = fmt.Sprintf("%s.%s AS `%s.%s`", alias, field, prefix, field)
	}

	return columns
}
