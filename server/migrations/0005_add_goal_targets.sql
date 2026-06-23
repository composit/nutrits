-- Migration: 0005_add_goal_targets
-- Description: Add optional numeric daily nutrition targets to users.

ALTER TABLE users ADD COLUMN IF NOT EXISTS target_calories  INTEGER;
ALTER TABLE users ADD COLUMN IF NOT EXISTS target_protein_g INTEGER;
ALTER TABLE users ADD COLUMN IF NOT EXISTS target_carbs_g   INTEGER;
ALTER TABLE users ADD COLUMN IF NOT EXISTS target_fat_g     INTEGER;
