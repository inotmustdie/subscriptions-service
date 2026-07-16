package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

const monthLayout = "01-2006"

var ErrInvalidMonth = errors.New("date must be in MM-YYYY format")

type Subscription struct {
	ID          uuid.UUID  `json:"id"`
	ServiceName string     `json:"service_name"`
	Price       int        `json:"price"`
	UserID      uuid.UUID  `json:"user_id"`
	StartDate   time.Time  `json:"-"`
	EndDate     *time.Time `json:"-"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type SubscriptionFilter struct {
	UserID      *uuid.UUID
	ServiceName string
	Limit       int
	Offset      int
}

type TotalCostFilter struct {
	UserID      *uuid.UUID
	ServiceName string
	From        time.Time
	To          time.Time
}

func ParseMonth(value string) (time.Time, error) {
	parsed, err := time.Parse(monthLayout, strings.TrimSpace(value))
	if err != nil {
		return time.Time{}, ErrInvalidMonth
	}

	return normalizeMonth(parsed), nil
}

func FormatMonth(value time.Time) string {
	return normalizeMonth(value).Format(monthLayout)
}

func ValidateSubscriptionFields(serviceName string, price int, userID uuid.UUID, startDate time.Time, endDate *time.Time) error {
	if strings.TrimSpace(serviceName) == "" {
		return errors.New("service_name is required")
	}

	if price <= 0 {
		return errors.New("price must be greater than 0")
	}

	if userID == uuid.Nil {
		return errors.New("user_id is required")
	}

	if startDate.IsZero() {
		return errors.New("start_date is required")
	}

	if endDate != nil && normalizeMonth(*endDate).Before(normalizeMonth(startDate)) {
		return errors.New("end_date cannot be earlier than start_date")
	}

	return nil
}

func NormalizeOptionalMonth(value *time.Time) *time.Time {
	if value == nil {
		return nil
	}

	normalized := normalizeMonth(*value)
	return &normalized
}

func NormalizeMonth(value time.Time) time.Time {
	return normalizeMonth(value)
}

func MonthsInRange(startDate time.Time, endDate *time.Time, from time.Time, to time.Time) (int, error) {
	start := normalizeMonth(startDate)
	rangeStart := normalizeMonth(from)
	rangeEnd := normalizeMonth(to)
	if rangeEnd.Before(rangeStart) {
		return 0, fmt.Errorf("to date cannot be earlier than from date")
	}

	activeEnd := rangeEnd
	if endDate != nil {
		activeEnd = normalizeMonth(*endDate)
	}

	overlapStart := maxMonth(start, rangeStart)
	overlapEnd := minMonth(activeEnd, rangeEnd)
	if overlapEnd.Before(overlapStart) {
		return 0, nil
	}

	return diffMonths(overlapStart, overlapEnd) + 1, nil
}

func normalizeMonth(value time.Time) time.Time {
	return time.Date(value.Year(), value.Month(), 1, 0, 0, 0, 0, time.UTC)
}

func diffMonths(from, to time.Time) int {
	return (to.Year()-from.Year())*12 + int(to.Month()-from.Month())
}

func minMonth(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}

	return b
}

func maxMonth(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}

	return b
}
