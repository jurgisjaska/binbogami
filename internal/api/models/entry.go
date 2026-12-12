package models

import (
	"github.com/google/uuid"
)

type Entry struct {
	BookID     uuid.UUID `validate:"required" json:"book_id"`
	CategoryID uuid.UUID `validate:"required" json:"category_id"`
	LocationID uuid.UUID `validate:"required" json:"location_id"`

	Amount      float64 `validate:"required" json:"amount"`
	Description *string `json:"description"`

	CreatedBy *uuid.UUID `json:"-"`
}
