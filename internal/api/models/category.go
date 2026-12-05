package models

import (
	"github.com/google/uuid"
)

type Category struct {
	Name        string  `validate:"required,gte=3,lte=128" json:"name"`
	Description *string `json:"description"`
	Color       *string `validate:"omitempty,hexcolor,max=7" json:"color"`
	Icon        *string `validate:"omitempty,max=64" json:"icon"`

	CreatedBy *uuid.UUID `json:"-"`
}
