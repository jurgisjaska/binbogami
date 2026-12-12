package user

// CreateInvitationRequest represents the payload for administrators to create and email a user invitation.
type CreateInvitationRequest struct {
	Email string `validate:"required,email,lt=128" json:"email"`
	Role  *int   `validate:"omitempty,gte=1,lte=6" json:"role"`
}
