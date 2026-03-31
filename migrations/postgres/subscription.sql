-- Create users table
CREATE TABLE IF NOT EXISTS subscriptions (
    id SERIAL PRIMARY KEY,
    email VARCHAR(255) NOT NULL,
    url TEXT NOT NULL DEFAULT '',
    prompt TEXT NOT NULL,
    frequency VARCHAR(7) NOT NULL,
    timezone VARCHAR(50),
    next_run_at TIMESTAMP,
    last_run_at TIMESTAMP
);

-- Create index on email (lowercase)
CREATE INDEX IF NOT EXISTS idx_users_email ON subscriptions(LOWER(email));
