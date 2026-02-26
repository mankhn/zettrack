-- Create users table
CREATE TABLE IF NOT EXISTS subscriptions (
    id SERIAL PRIMARY KEY,
    email VARCHAR(255) NOT NULL,
    prompt TEXT NOT NULL,
    frequency VARCHAR(7) UNIQUE NOT NULL,
    timezone VARCHAR(50) DEFAULT 'UTC',
    next_run_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
    last_run_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
);


-- Create index on email (lowercase)
CREATE UNIQUE INDEX IF NOT EXISTS idx_users_email ON subscriptions(LOWER(email));
