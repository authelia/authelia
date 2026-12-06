CREATE TABLE IF NOT EXISTS user_metadata (
    id SERIAL CONSTRAINT user_metadata_pkey PRIMARY KEY,
    username VARCHAR(100) NOT NULL,
    last_logged_in TIMESTAMP WITH TIME ZONE NULL DEFAULT NULL,
    last_password_change TIMESTAMP WITH TIME ZONE NULL DEFAULT NULL,
    user_created_at TIMESTAMP WITH TIME ZONE NULL DEFAULT NULL
);

CREATE UNIQUE INDEX user_metadata_username_key ON user_metadata (username);
