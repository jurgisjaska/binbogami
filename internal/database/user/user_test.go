package user

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestIsValidRole(t *testing.T) {
	tests := []struct {
		name string
		role int
		want bool
	}{
		{name: "zero is invalid", role: 0, want: false},
		{name: "negative is invalid", role: -1, want: false},
		{name: "RoleDefault is valid", role: RoleDefault, want: true},
		{name: "RoleReadonly is valid", role: RoleReadonly, want: true},
		{name: "RoleBilling is valid", role: RoleBilling, want: true},
		{name: "RoleAdmin is valid", role: RoleAdmin, want: true},
		{name: "RoleManager is valid", role: RoleManager, want: true},
		{name: "RoleOwner is valid", role: RoleOwner, want: true},
		{name: "above RoleOwner is invalid", role: RoleOwner + 1, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, IsValidRole(tt.role))
		})
	}
}

func TestUserHasMinRole(t *testing.T) {
	tests := []struct {
		name    string
		user    *User
		minRole int
		want    bool
	}{
		{name: "nil user returns false", user: nil, minRole: RoleDefault, want: false},
		{name: "default user fails admin check", user: &User{Role: RoleDefault}, minRole: RoleAdmin, want: false},
		{name: "billing user fails admin check", user: &User{Role: RoleBilling}, minRole: RoleAdmin, want: false},
		{name: "admin passes admin check", user: &User{Role: RoleAdmin}, minRole: RoleAdmin, want: true},
		{name: "manager passes admin check", user: &User{Role: RoleManager}, minRole: RoleAdmin, want: true},
		{name: "owner passes admin check", user: &User{Role: RoleOwner}, minRole: RoleAdmin, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.user.HasMinRole(tt.minRole))
		})
	}
}

func TestUserCanAssignRole(t *testing.T) {
	tests := []struct {
		name       string
		actor      *User
		targetRole int
		want       bool
	}{
		{name: "nil actor cannot assign", actor: nil, targetRole: RoleDefault, want: false},
		{name: "default user cannot assign default", actor: &User{Role: RoleDefault}, targetRole: RoleDefault, want: false},
		{name: "readonly user cannot assign default", actor: &User{Role: RoleReadonly}, targetRole: RoleDefault, want: false},
		{name: "billing user cannot assign default", actor: &User{Role: RoleBilling}, targetRole: RoleDefault, want: false},

		{name: "admin can assign default", actor: &User{Role: RoleAdmin}, targetRole: RoleDefault, want: true},
		{name: "admin can assign readonly", actor: &User{Role: RoleAdmin}, targetRole: RoleReadonly, want: true},
		{name: "admin can assign billing", actor: &User{Role: RoleAdmin}, targetRole: RoleBilling, want: true},
		{name: "admin cannot assign admin", actor: &User{Role: RoleAdmin}, targetRole: RoleAdmin, want: false},
		{name: "admin cannot assign manager", actor: &User{Role: RoleAdmin}, targetRole: RoleManager, want: false},
		{name: "admin cannot assign owner", actor: &User{Role: RoleAdmin}, targetRole: RoleOwner, want: false},

		{name: "manager can assign default", actor: &User{Role: RoleManager}, targetRole: RoleDefault, want: true},
		{name: "manager can assign billing", actor: &User{Role: RoleManager}, targetRole: RoleBilling, want: true},
		{name: "manager can assign admin", actor: &User{Role: RoleManager}, targetRole: RoleAdmin, want: true},
		{name: "manager cannot assign manager", actor: &User{Role: RoleManager}, targetRole: RoleManager, want: false},
		{name: "manager cannot assign owner", actor: &User{Role: RoleManager}, targetRole: RoleOwner, want: false},

		{name: "owner can assign default", actor: &User{Role: RoleOwner}, targetRole: RoleDefault, want: true},
		{name: "owner can assign admin", actor: &User{Role: RoleOwner}, targetRole: RoleAdmin, want: true},
		{name: "owner can assign manager", actor: &User{Role: RoleOwner}, targetRole: RoleManager, want: true},
		{name: "owner can assign owner", actor: &User{Role: RoleOwner}, targetRole: RoleOwner, want: true},

		{name: "owner cannot assign invalid low role", actor: &User{Role: RoleOwner}, targetRole: 0, want: false},
		{name: "owner cannot assign invalid high role", actor: &User{Role: RoleOwner}, targetRole: 7, want: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, tt.actor.CanAssignRole(tt.targetRole))
		})
	}
}
