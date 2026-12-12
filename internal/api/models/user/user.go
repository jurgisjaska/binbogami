package user

// CreateUserRequest represents the payload for administrators to directly create a new user account.
type CreateUserRequest struct {
	Email    string  `validate:"required,email,lt=128" json:"email"`
	Name     string  `validate:"required,gte=3,lt=64" json:"name"`
	Surname  string  `validate:"required,gte=3,lt=64" json:"surname"`
	Position *string `validate:"omitempty,gte=3,lt=64" json:"position"`
	Role     *int    `validate:"omitempty,gte=1,lte=6" json:"role"`
}
