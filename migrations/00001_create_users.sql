-- +goose Up
CREATE TABLE IF NOT EXISTS users (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    username VARCHAR(50) NOT NULL,
    result BOOLEAN,
    entered_at TIMESTAMPTZ
);

-- +goose Down
DROP TABLE users;
