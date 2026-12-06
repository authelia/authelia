CREATE TABLE IF NOT EXISTS user_metadata (
    id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    username VARCHAR(100) NOT NULL,
    last_logged_in TIMESTAMP NULL DEFAULT NULL,
    last_password_change TIMESTAMP NULL DEFAULT NULL,
    user_created_at TIMESTAMP NULL DEFAULT NULL
);

CREATE UNIQUE INDEX user_metadata_username_key ON user_metadata (username);
