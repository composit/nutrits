// Package async provides async event handling for Lambda invocations.
package async

import (
	"time"
)

// MealProcessEvent is the event payload for async meal processing.
type MealProcessEvent struct {
	Action        string    `json:"action"`
	MealID        int       `json:"meal_id"`
	UserID        int       `json:"user_id"`
	JobID         string    `json:"job_id,omitempty"`
	CorrelationID string    `json:"correlation_id"`
	Description   string    `json:"description"`
	EatenAt       time.Time `json:"eaten_at"`
}

// Action constants for async events.
const (
	ActionProcessMeal = "process_meal"
)
