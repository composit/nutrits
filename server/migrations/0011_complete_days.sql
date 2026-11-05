-- Migration: 0011_complete_days
-- Description: Invert per-day flags: days are now incomplete by default and the
-- user marks the days on which every meal was logged. A row's presence means the
-- day is complete; day is the user's local calendar date. Existing incomplete
-- marks have no complete-day equivalent and are dropped.

CREATE TABLE IF NOT EXISTS complete_days (
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    day        DATE NOT NULL,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    PRIMARY KEY (user_id, day)
);

DROP TABLE IF EXISTS incomplete_days;
