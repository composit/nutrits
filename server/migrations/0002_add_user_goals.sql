-- Migration: 0002_add_user_goals
-- Description: Add goals text field to users table for nutrition priorities

ALTER TABLE users ADD COLUMN IF NOT EXISTS goals TEXT;
