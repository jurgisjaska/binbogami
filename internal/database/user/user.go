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
		ID          uuid.UUID  `db:"id" json:"id"`
		Email       string     `db:"email" json:"email"`
		Name        string     `db:"name" json:"name"`
		Surname     string     `db:"surname" json:"surname"`
		Position    *string    `db:"position" json:"position"`
		Picture     *string    `db:"picture" json:"picture"`
		Salt        string     `db:"salt" json:"-"`
		Password    string     `db:"password" json:"-"`
		Role        int        `db:"role" json:"role"`
		CreatedAt   time.Time  `db:"created_at" json:"created_at"`
		UpdatedAt   *time.Time `db:"updated_at" json:"updated_at"`
		ConfirmedAt *time.Time `db:"confirmed_at" json:"confirmed_at,omitempty"`
		DeletedAt   *time.Time `db:"deleted_at" json:"deleted_at,omitempty"`
	}

	Users []User
)

// IsValidRole reports whether role is one of the defined platform roles.
func IsValidRole(role int) bool {
	return role >= RoleDefault && role <= RoleOwner
}

// HasMinRole reports whether the user holds at least the given role level.
func (u *User) HasMinRole(minRole int) bool {
	return u != nil && u.Role >= minRole
}

// CanAssignRole reports whether the user is permitted to assign targetRole to another user.
// Only administrators and higher roles may assign roles:
// owners can assign any valid role (including RoleOwner), while other privileged roles
// can only assign roles strictly below their own.
func (u *User) CanAssignRole(targetRole int) bool {
	if u == nil || !IsValidRole(targetRole) || u.Role < RoleAdmin {
		return false
	}

	if u.Role == RoleOwner {
		return targetRole <= RoleOwner
	}

	return targetRole < u.Role
}

// SelectColumns returns SQL select expressions for public user fields
// aliased under the given sqlx struct tag prefix.
func SelectColumns(alias, prefix string) []string {
	fields := []string{
		"id",
		"email",
		"name",
		"surname",
		"position",
		"picture",
		"role",
		"created_at",
		"updated_at",
	}

	columns := make([]string, len(fields))
	for i, field := range fields {
		columns[i] = fmt.Sprintf("%s.%s AS `%s.%s`", alias, field, prefix, field)
	}

	return columns
}
