package database

import (
	"math"
	"time"
)

type (
	// Statistics holds active entity counts with current vs previous month comparison.
	Statistics struct {
		Total            int      `db:"total" json:"total"`
		CurrentMonth     int      `db:"current_month" json:"current_month"`
		PreviousMonth    int      `db:"previous_month" json:"previous_month"`
		Change           int      `db:"-" json:"change"`
		ChangePercentage *float64 `db:"-" json:"change_percentage"`
	}
)

// MonthWindow returns the half-open month boundaries
// [previousStart, currentStart) for the previous calendar month and
// [currentStart, nextStart) for the current calendar month.
func MonthWindow(now time.Time) (previousStart, currentStart, nextStart time.Time) {
	currentStart = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	previousStart = currentStart.AddDate(0, -1, 0)
	nextStart = currentStart.AddDate(0, 1, 0)
	return previousStart, currentStart, nextStart
}

// RoundAmount rounds a value to two decimal places and normalizes negative zero to zero.
func RoundAmount(v float64) float64 {
	rounded := math.Round(v*100) / 100
	if rounded == 0 {
		return 0
	}
	return rounded
}

// ComputeChange populates Change and ChangePercentage from CurrentMonth and PreviousMonth.
// When PreviousMonth is zero and CurrentMonth is non-zero, ChangePercentage is nil
// because percentage change from a zero baseline is undefined.
func (s *Statistics) ComputeChange() {
	s.Change = s.CurrentMonth - s.PreviousMonth
	if s.PreviousMonth == 0 {
		if s.CurrentMonth == 0 {
			zero := 0.0
			s.ChangePercentage = &zero
			return
		}
		s.ChangePercentage = nil
		return
	}

	pct := RoundAmount((float64(s.Change) / math.Abs(float64(s.PreviousMonth))) * 100)
	s.ChangePercentage = &pct
}
