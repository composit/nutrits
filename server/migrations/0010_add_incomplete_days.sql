-- Migration: 0010_add_incomplete_days
-- Description: Days the user has marked as incomplete (not every meal logged), so
-- chat analysis does not treat their totals as full-day intake. A row's presence
-- means the day is incomplete; day is the user's local calendar date.

CREATE TABLE IF NOT EXISTS incomplete_days (
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    day        DATE NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (user_id, day)
);
