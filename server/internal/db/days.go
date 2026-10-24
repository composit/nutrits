package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// dayLayout is the calendar-date format used for DATE parameters. Dates are
// passed as strings rather than time.Time so the session TimeZone can't shift
// them across a day boundary.
const dayLayout = "2006-01-02"

// DaysStore persists per-user, per-calendar-day flags (currently: incomplete days).
type DaysStore struct {
	db *sql.DB
}

// NewDaysStore creates a new DaysStore.
func NewDaysStore(db *sql.DB) *DaysStore { return &DaysStore{db: db} }

// ListIncomplete returns the user's incomplete days within [from, to], ordered by
// day. Only the calendar date of from/to is used. A zero from or to leaves that
// end of the range unbounded. Returned days are midnight UTC.
func (s *DaysStore) ListIncomplete(ctx context.Context, userID int, from, to time.Time) ([]time.Time, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT day FROM incomplete_days
		WHERE user_id = $1
		  AND ($2::date IS NULL OR day >= $2::date)
		  AND ($3::date IS NULL OR day <= $3::date)
		ORDER BY day`,
		userID, dateArg(ctx, from), dateArg(ctx, to))
	if err != nil {
		return nil, fmt.Errorf("failed to query incomplete days: %w", err)
	}
	defer rows.Close()

	days := []time.Time{}
	for rows.Next() {
		var d time.Time
		if err := rows.Scan(&d); err != nil {
			return nil, fmt.Errorf("failed to scan incomplete day: %w", err)
		}
		days = append(days, time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to iterate incomplete days: %w", err)
	}
	return days, nil
}

// SetIncomplete marks (incomplete=true) or unmarks the user's calendar day. Both
// directions are idempotent.
func (s *DaysStore) SetIncomplete(ctx context.Context, userID int, day time.Time, incomplete bool) error {
	query := `DELETE FROM incomplete_days WHERE user_id = $1 AND day = $2::date`
	if incomplete {
		query = `INSERT INTO incomplete_days (user_id, day) VALUES ($1, $2::date)
			ON CONFLICT (user_id, day) DO NOTHING`
	}
	if _, err := s.db.ExecContext(ctx, query, userID, day.Format(dayLayout)); err != nil {
		return fmt.Errorf("failed to set incomplete day: %w", err)
	}
	return nil
}

// dateArg converts t to a DATE query argument, mapping the zero time to NULL.
func dateArg(ctx context.Context, t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.Format(dayLayout)
}
