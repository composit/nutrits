-- Users table for authentication
CREATE TABLE IF NOT EXISTS users (
    id SERIAL PRIMARY KEY,
    email VARCHAR(255) UNIQUE NOT NULL,
    password_hash VARCHAR(255) NOT NULL,
    first_name VARCHAR(100),
    last_name VARCHAR(100),
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS meals (
    id SERIAL PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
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
    raw_usda_data JSONB,
    eaten_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);

-- Indexes for users table
CREATE INDEX idx_users_email ON users(email);

-- Indexes for meals table
CREATE INDEX idx_meals_user_id ON meals(user_id);
CREATE INDEX idx_meals_correlation_id ON meals(correlation_id);
CREATE INDEX idx_meals_user_created_at ON meals(user_id, created_at DESC);
CREATE INDEX idx_meals_user_eaten_at ON meals(user_id, eaten_at DESC);

-- Development test user (password: password123)
-- Only inserted if not exists
INSERT INTO users (email, password_hash, first_name, last_name)
VALUES ('test@example.com', '$2a$10$eXorfdBGtoQQ6tpOzFltJ.ddRv0L.UKqezmdCB/Df7.9p2wxqd6iq', 'Test', 'User')
ON CONFLICT (email) DO NOTHING;