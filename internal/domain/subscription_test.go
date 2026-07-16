package domain

import (
	"testing"
)

func TestMonthsInRange(t *testing.T) {
	start, _ := ParseMonth("01-2025")
	end, _ := ParseMonth("03-2025")
	from, _ := ParseMonth("02-2025")
	to, _ := ParseMonth("05-2025")

	months, err := MonthsInRange(start, &end, from, to)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if months != 2 {
		t.Fatalf("expected 2 months, got %d", months)
	}
}

func TestMonthsInRangeWithoutEndDate(t *testing.T) {
	start, _ := ParseMonth("11-2024")
	from, _ := ParseMonth("01-2025")
	to, _ := ParseMonth("03-2025")

	months, err := MonthsInRange(start, nil, from, to)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if months != 3 {
		t.Fatalf("expected 3 months, got %d", months)
	}
}
