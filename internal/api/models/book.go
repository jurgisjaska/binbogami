package models

import (
	"github.com/google/uuid"
)

type Book struct {
	Name        string  `validate:"required,gte=3,lte=128" json:"name"`
	Description *string `json:"description"`

	CreatedBy *uuid.UUID `json:"-"`
}
