-- Migration: 0004_add_meal_image
-- Description: Add image_s3_key column to meals for storing reference to user-uploaded photos

ALTER TABLE meals ADD COLUMN image_s3_key TEXT;
