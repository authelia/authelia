CREATE TABLE IF NOT EXISTS user_metadata (
    id INTEGER NOT NULL PRIMARY KEY AUTO_INCREMENT,
    username VARCHAR(100) COLLATE utf8mb4_bin NOT NULL,
    last_logged_in TIMESTAMP NULL DEFAULT NULL,
    last_password_change TIMESTAMP NULL DEFAULT NULL,
    user_created_at TIMESTAMP NULL DEFAULT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_520_ci;

CREATE UNIQUE INDEX user_metadata_username_key ON user_metadata (username);
