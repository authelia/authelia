CREATE TABLE IF NOT EXISTS user_external_identity_links (
    id INTEGER NOT NULL PRIMARY KEY AUTOINCREMENT,
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    last_used_at TIMESTAMP NULL DEFAULT NULL,
    protocol VARCHAR(32) NOT NULL,
    type VARCHAR(32) NOT NULL,
    provider VARCHAR(32) NOT NULL,
    issuer VARCHAR(1024) NOT NULL,
    subject VARCHAR(256) NOT NULL,
    username VARCHAR(100) NOT NULL,
    remote_username VARCHAR(255) NULL DEFAULT NULL,
    email VARCHAR(255) NULL DEFAULT NULL,
    signature VARCHAR(128) NOT NULL
);

CREATE UNIQUE INDEX user_external_identity_links_subject_key ON user_external_identity_links (protocol, type, issuer, subject);
CREATE UNIQUE INDEX user_external_identity_links_provider_key ON user_external_identity_links (username, provider);
CREATE INDEX user_external_identity_links_username_idx ON user_external_identity_links (username);
