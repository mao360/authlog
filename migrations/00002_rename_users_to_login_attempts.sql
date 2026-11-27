-- +goose Up
ALTER TABLE users RENAME TO login_attempts;

-- +goose Down
ALTER TABLE login_attempts RENAME TO users;
