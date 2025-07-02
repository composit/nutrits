CREATE TABLE IF NOT EXISTS meals (
    id SERIAL PRIMARY KEY,
    correlation_id VARCHAR(36) NOT NULL,
    description TEXT NOT NULL,
    analysis TEXT NOT NULL,
    calories DECIMAL(10,2),
    protein_g DECIMAL(10,2),
    carbohydrates_g DECIMAL(10,2),
    fat_g DECIMAL(10,2),
    fiber_g DECIMAL(10,2),
    sugar_g DECIMAL(10,2),
    saturated_fat_g DECIMAL(10,2),
    sodium_mg DECIMAL(10,2),
    cholesterol_mg DECIMAL(10,2),
    vitamin_a_mcg DECIMAL(10,2),
    vitamin_c_mg DECIMAL(10,2),
    vitamin_d_mcg DECIMAL(10,2),
    calcium_mg DECIMAL(10,2),
    iron_mg DECIMAL(10,2),
    potassium_mg DECIMAL(10,2),
    eaten_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- Index on correlation_id for faster lookups
CREATE INDEX idx_meals_correlation_id ON meals(correlation_id);

-- Index on created_at for ordering queries
CREATE INDEX idx_meals_created_at ON meals(created_at DESC);

-- Index on eaten_at for time-based queries and sorting
CREATE INDEX idx_meals_eaten_at ON meals(eaten_at DESC);