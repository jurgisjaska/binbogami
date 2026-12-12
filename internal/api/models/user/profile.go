package user

// UpdateProfileRequest represents the payload for editing the authenticated user's own profile.
type UpdateProfileRequest struct {
	Name     string  `validate:"required,gte=3,lt=64" json:"name"`
	Surname  string  `validate:"required,gte=3,lt=64" json:"surname"`
	Position *string `validate:"omitempty,gte=3,lt=64" json:"position"`
}
