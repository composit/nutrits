-- Migration: 0003_add_meal_status
-- Description: Add status column to meals table for tracking analysis state

-- Add status column with default 'completed' for existing meals
ALTER TABLE meals ADD COLUMN status VARCHAR(20) NOT NULL DEFAULT 'completed';

-- Add constraint for valid status values
ALTER TABLE meals ADD CONSTRAINT meals_status_check
    CHECK (status IN ('pending', 'analyzing', 'completed', 'failed'));

-- Make analysis nullable for pending meals (it won't have analysis yet)
ALTER TABLE meals ALTER COLUMN analysis DROP NOT NULL;

-- Add error_message column for failed analyses
ALTER TABLE meals ADD COLUMN error_message TEXT;

-- Index for efficiently finding user's pending/failed meals
CREATE INDEX idx_meals_user_status ON meals(user_id, status)
    WHERE status IN ('pending', 'analyzing', 'failed');
