-- Migration: 0007_goal_targets_jsonb
-- Description: Replace the four fixed target_* columns with a single JSONB map
-- of nutrient_key -> integer daily target. Back-fills existing targets,
-- renaming carbs -> carbohydrates_g to match NutritionalData field names.

ALTER TABLE users ADD COLUMN IF NOT EXISTS target_nutrients JSONB NOT NULL DEFAULT '{}'::jsonb;

UPDATE users SET target_nutrients =
	  '{}'::jsonb
	|| CASE WHEN target_calories  IS NOT NULL THEN jsonb_build_object('calories', target_calories)        ELSE '{}'::jsonb END
	|| CASE WHEN target_protein_g IS NOT NULL THEN jsonb_build_object('protein_g', target_protein_g)      ELSE '{}'::jsonb END
	|| CASE WHEN target_carbs_g   IS NOT NULL THEN jsonb_build_object('carbohydrates_g', target_carbs_g)  ELSE '{}'::jsonb END
	|| CASE WHEN target_fat_g     IS NOT NULL THEN jsonb_build_object('fat_g', target_fat_g)              ELSE '{}'::jsonb END
WHERE target_calories  IS NOT NULL
   OR target_protein_g IS NOT NULL
   OR target_carbs_g   IS NOT NULL
   OR target_fat_g     IS NOT NULL;

ALTER TABLE users DROP COLUMN IF EXISTS target_calories;
ALTER TABLE users DROP COLUMN IF EXISTS target_protein_g;
ALTER TABLE users DROP COLUMN IF EXISTS target_carbs_g;
ALTER TABLE users DROP COLUMN IF EXISTS target_fat_g;
