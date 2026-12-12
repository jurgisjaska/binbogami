package database

import (
	"fmt"

	"github.com/google/uuid"
)

type (
	Filter struct {
		Field string
		ID    uuid.UUID
	}
)

func (f *Filter) ToSql() string {
	return fmt.Sprintf("%s = '%s'", f.Field, f.ID)
}
