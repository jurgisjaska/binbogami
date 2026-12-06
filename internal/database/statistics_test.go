package database

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMonthWindow(t *testing.T) {
	loc := time.FixedZone("SGC", 2*60*60)

	tests := []struct {
		name             string
		now              time.Time
		expectedPrevious time.Time
		expectedCurrent  time.Time
		expectedNext     time.Time
	}{
		{
			name:             "Mid-year date computes adjacent month boundaries",
			now:              time.Date(2026, time.June, 15, 14, 30, 45, 0, time.UTC),
			expectedPrevious: time.Date(2026, time.May, 1, 0, 0, 0, 0, time.UTC),
			expectedCurrent:  time.Date(2026, time.June, 1, 0, 0, 0, 0, time.UTC),
			expectedNext:     time.Date(2026, time.July, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			name:             "January 31 rolls back to previous year December without overflow",
			now:              time.Date(2026, time.January, 31, 23, 59, 59, 0, time.UTC),
			expectedPrevious: time.Date(2025, time.December, 1, 0, 0, 0, 0, time.UTC),
			expectedCurrent:  time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC),
			expectedNext:     time.Date(2026, time.February, 1, 0, 0, 0, 0, time.UTC),
		},
		{
			name:             "December date rolls forward to next year January",
			now:              time.Date(2026, time.December, 6, 16, 49, 45, 0, loc),
			expectedPrevious: time.Date(2026, time.November, 1, 0, 0, 0, 0, loc),
			expectedCurrent:  time.Date(2026, time.December, 1, 0, 0, 0, 0, loc),
			expectedNext:     time.Date(2027, time.January, 1, 0, 0, 0, 0, loc),
		},
		{
			name:             "March 31 rolls back cleanly to February 1 in leap year",
			now:              time.Date(2024, time.March, 31, 12, 0, 0, 0, time.UTC),
			expectedPrevious: time.Date(2024, time.February, 1, 0, 0, 0, 0, time.UTC),
			expectedCurrent:  time.Date(2024, time.March, 1, 0, 0, 0, 0, time.UTC),
			expectedNext:     time.Date(2024, time.April, 1, 0, 0, 0, 0, time.UTC),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prev, curr, next := MonthWindow(tt.now)
			assert.True(t, prev.Equal(tt.expectedPrevious), "previous start mismatch: got %v, want %v", prev, tt.expectedPrevious)
			assert.True(t, curr.Equal(tt.expectedCurrent), "current start mismatch: got %v, want %v", curr, tt.expectedCurrent)
			assert.True(t, next.Equal(tt.expectedNext), "next start mismatch: got %v, want %v", next, tt.expectedNext)
			assert.Equal(t, tt.now.Location(), curr.Location())
		})
	}
}

func TestRoundAmount(t *testing.T) {
	tests := []struct {
		name     string
		input    float64
		expected float64
	}{
		{name: "Rounds up to two decimals", input: 123.456, expected: 123.46},
		{name: "Rounds down to two decimals", input: 123.454, expected: 123.45},
		{name: "Eliminates float sum artifact", input: 0.1 + 0.2, expected: 0.3},
		{name: "Rounds negative value", input: -33.3333, expected: -33.33},
		{name: "Normalizes negative zero", input: -0.0001, expected: 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := RoundAmount(tt.input)
			assert.Equal(t, tt.expected, got)
			assert.False(t, math.Signbit(got) && got == 0, "should not produce -0.0")
		})
	}
}

func TestStatisticsComputeChange(t *testing.T) {
	ptr := func(v float64) *float64 { return &v }

	tests := []struct {
		name               string
		current            int
		previous           int
		expectedChange     int
		expectedPercentage *float64
	}{
		{
			name:               "Positive increase",
			current:            4,
			previous:           2,
			expectedChange:     2,
			expectedPercentage: ptr(100),
		},
		{
			name:               "Decrease rounds to two decimal places",
			current:            2,
			previous:           3,
			expectedChange:     -1,
			expectedPercentage: ptr(-33.33),
		},
		{
			name:               "Drop from positive to zero",
			current:            0,
			previous:           5,
			expectedChange:     -5,
			expectedPercentage: ptr(-100),
		},
		{
			name:               "Unchanged non-zero count",
			current:            3,
			previous:           3,
			expectedChange:     0,
			expectedPercentage: ptr(0),
		},
		{
			name:               "Zero in both periods",
			current:            0,
			previous:           0,
			expectedChange:     0,
			expectedPercentage: ptr(0),
		},
		{
			name:               "New creations from zero baseline has nil percentage",
			current:            3,
			previous:           0,
			expectedChange:     3,
			expectedPercentage: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := &Statistics{
				Total:         10,
				CurrentMonth:  tt.current,
				PreviousMonth: tt.previous,
			}
			s.ComputeChange()

			assert.Equal(t, tt.expectedChange, s.Change)
			if tt.expectedPercentage == nil {
				assert.Nil(t, s.ChangePercentage)
			} else {
				require.NotNil(t, s.ChangePercentage)
				assert.Equal(t, *tt.expectedPercentage, *s.ChangePercentage)
			}
		})
	}
}
